package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/gitrepo"
	"github.com/yetone/magpie/internal/proc"
)

type CmdRunner interface {
	Run(ctx context.Context, dir, name string, args ...string) ([]byte, error)
}

type SyncRequest struct {
	ProjectID string    `json:"projectId,omitempty"`
	TaskID    string    `json:"taskId,omitempty"`
	Runner    CmdRunner `json:"-"`
}

type SyncReport struct {
	Synced   int      `json:"synced"`
	Updated  int      `json:"updated"`
	Warnings []string `json:"warnings"`
	SyncedAt string   `json:"syncedAt"`
}

type localRunner struct{}

func (localRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	if runtime.GOOS == "windows" && name == "glab" {
		if _, err := exec.LookPath(name); err != nil {
			for _, root := range []string{appdir.Getenv("LOCALAPPDATA"), `C:\Users\76100\AppData\Local`} {
				if root == "" {
					continue
				}
				path := filepath.Join(root, "Programs", "glab", "glab.exe")
				if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
					name = path
					break
				}
			}
		}
	}
	cmd := proc.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	// The launcher may itself run inside a different repository.
	env := slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GH_REPO", "GITLAB_REPO":
			return true
		}
		return false
	})
	cmd.Env = append(env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GLAB_CHECK_UPDATE=false", "NO_PROMPT=1")
	return cmd.Output()
}

type checkout struct {
	ctx    context.Context
	dir    string
	runner CmdRunner
}

func (c checkout) run(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	out, err := c.runner.Run(ctx, c.dir, name, args...)
	// Never return the CLI output, which can include a credentialed origin.
	switch {
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return "", fmt.Errorf("%s 查询超时或已取消: %w", name, context.DeadlineExceeded)
	case errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist):
		return "", fmt.Errorf("未找到 %s", name)
	case err != nil:
		return "", fmt.Errorf("%s %s 查询失败，请检查仓库、登录状态和网络", name, args[0])
	}
	return strings.TrimSpace(string(out)), nil
}

type deliveryKey struct{ task, repo string }

// Only the latest code record for each linked task/repository is eligible.
// A deployment belongs to its environment and is never a Git observation.
func (s State) syncTargets(req SyncRequest) []Delivery {
	latest := map[deliveryKey]Delivery{}
	var keys []deliveryKey
	for _, d := range s.Deliveries {
		if d.Environment != "" || d.Status == "deployed" || d.Repo == "" || (req.ProjectID != "" && req.ProjectID != d.ProjectID) || (req.TaskID != "" && req.TaskID != d.TaskID) {
			continue
		}
		k := deliveryKey{d.TaskID, d.Repo}
		old, exists := latest[k]
		if !exists {
			keys = append(keys, k)
		}
		if !exists || cmpTime(d.At, old.At) >= 0 {
			latest[k] = d
		}
	}
	var out []Delivery
	for _, k := range keys {
		out = append(out, latest[k])
	}
	// A task explicitly requested by the user may start tracking the
	// repository already assigned to its project. Never infer this in bulk.
	if len(out) == 0 && req.TaskID != "" {
		if t := s.task(req.TaskID); t != nil && t.ParentID == "" && (req.ProjectID == "" || req.ProjectID == t.ProjectID) {
			if p := s.project(t.ProjectID); p != nil && p.Repo != "" {
				out = append(out, Delivery{TaskID: t.ID, ProjectID: p.ID, Repo: p.Repo, Status: "unknown"})
			}
		}
	}
	return out
}

type observation struct {
	before, after Delivery
	project       Project
}

func SyncDeliveries(ctx context.Context, req SyncRequest) (SyncReport, error) {
	report := SyncReport{Warnings: []string{}}
	dir := WorkDir()
	s, err := snapshot(dir)
	if err != nil {
		return report, err
	}
	if req.Runner == nil {
		req.Runner = localRunner{}
	}
	var pending []observation
	for _, d := range s.syncTargets(req) {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		p, t := s.project(d.ProjectID), s.task(d.TaskID)
		if p == nil || t == nil || t.ProjectID != p.ID || p.Archived || p.DeliveryTemplate == "none" {
			continue
		}
		path := p.Directory
		if filepath.IsAbs(d.Repo) {
			path = d.Repo
		}
		c := checkout{ctx, path, req.Runner}
		next := d
		next.SyncWarning = ""
		if err := c.inspect(&next, *p); err != nil {
			next = d
			next.SyncWarning = err.Error()
			report.Warnings = append(report.Warnings, d.Repo+" · "+next.SyncWarning)
		}
		pending = append(pending, observation{d, next, *p})
	}
	report.SyncedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if len(pending) == 0 || ctx.Err() != nil {
		return report, ctx.Err()
	}
	// Network and process waits must never hold the cross-process writer lock.
	err = update(dir, func(current *State) (bool, error) {
		for _, o := range pending {
			d, n := o.before, o.after
			p := current.project(d.ProjectID)
			last := current.latest(d.TaskID, d.Repo, "")
			if p == nil || p.Repo != o.project.Repo || p.Directory != o.project.Directory || p.DeliveryTemplate != o.project.DeliveryTemplate || p.Archived ||
				(last == nil && d.ID != "") || (last != nil && *last != d) {
				report.Warnings = append(report.Warnings, d.Repo+" · 同步期间记录已更新，已跳过")
				continue
			}
			report.Synced++
			n.SyncedAt = report.SyncedAt
			if last != nil {
				// Probe metadata alone never creates a new milestone.
				d.SyncedAt, d.SyncWarning, d.SyncSource = n.SyncedAt, n.SyncWarning, n.SyncSource
				if d == n {
					*last = n
					continue
				}
			}
			n.ID, n.At = uuid.NewString(), report.SyncedAt
			if cmpTime(n.At, d.At) < 0 {
				n.At = d.At
			}
			current.Deliveries = append(current.Deliveries, n)
			report.Updated++
		}
		return report.Synced > 0, ctx.Err()
	})
	return report, err
}

func (c checkout) inspect(d *Delivery, p Project) error {
	if !filepath.IsAbs(c.dir) || strings.HasPrefix(filepath.ToSlash(c.dir), "//") {
		return errors.New("缺少本机项目目录")
	}
	info, err := os.Stat(c.dir)
	if err != nil || !info.IsDir() {
		return errors.New("项目目录不存在或无法访问")
	}
	status, err := c.run("git", "status", "--porcelain")
	if err != nil {
		return err
	}
	branch, err := c.run("git", "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch == "" || branch == "HEAD" || strings.HasPrefix(branch, "-") || d.Branch != "" && d.Branch != branch {
		return errors.New("当前分支与交付分支不匹配或无法识别")
	}
	commit, err := c.run("git", "rev-parse", "--short", "HEAD")
	if err != nil {
		return err
	}
	if commit == "" {
		return errors.New("无法确认本地提交")
	}
	d.Dirty, d.Branch, d.Commit, d.SyncSource, d.AheadCount = status != "", branch, commit, "local-git", 0
	d.MR, d.MRURL, d.PipelineStatus, d.PipelineURL, d.PipelineError = "", "", "", "", ""
	d.Status = "committed"
	if p.DeliveryTemplate != "local" {
		ahead, err := c.run("git", "rev-list", "--count", "@{u}..HEAD")
		d.Status = "pushed"
		if errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if err != nil {
			// A failing rev-list alone is not evidence of an unpushed branch.
			up, check := c.run("git", "for-each-ref", "--format=%(upstream)", "refs/heads/"+branch)
			if check != nil || up != "" {
				return err
			}
			d.Status = "unpushed"
		} else {
			n, err := strconv.Atoi(ahead)
			if err != nil || n < 0 {
				return errors.New("无法确认领先提交数")
			}
			d.AheadCount = n
			if n > 0 {
				d.Status = "unpushed"
			}
		}
	}
	if d.Dirty {
		d.Status = "uncommitted"
	}
	if p.DeliveryTemplate == "local" || p.DeliveryTemplate == "personal" {
		return nil
	}
	origin, err := c.run("git", "remote", "get-url", "origin")
	if err != nil {
		remotes, check := c.run("git", "remote")
		if check == nil && remotes == "" {
			return nil
		}
		return err
	}
	key := gitrepo.RemoteKey(origin)
	host, _, _ := strings.Cut(key, "/")
	if key != "" && !filepath.IsAbs(d.Repo) && !strings.EqualFold(key, d.Repo) && !strings.HasSuffix(strings.ToLower(key), "/"+strings.ToLower(strings.TrimSuffix(d.Repo, ".git"))) {
		return errors.New("关联仓库与 origin 不一致")
	}
	switch {
	case host == "github.com" || strings.HasPrefix(host, "github."):
		return c.github(d)
	case host == "gitlab.com" || strings.HasPrefix(host, "gitlab.") || strings.Contains(host, ".gitlab."):
		return c.gitlab(d)
	}
	return nil
}
