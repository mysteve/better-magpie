package workspace

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/gitrepo"
	"github.com/yetone/magpie/internal/lazyre"
)

var (
	errScope       = errors.New("workspace: no accessible project or task for this scope")
	errDisabled    = errors.New("workspace: recording disabled or excluded")
	errConfirm     = errors.New("workspace: manual confirmation required")
	errDenied      = errors.New("workspace: operation not permitted")
	attachmentName = lazyre.New(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

func defaultPermissions() map[string]string {
	return map[string]string{
		"query": "allow", "create": "allow", "update": "allow", "verify": "allow", "attach": "allow",
		"develop": "allow", "pass": "allow", "manual": "ask", "merge": "ask", "delete": "ask", "share": "ask",
	}
}

func validPermissions(perms map[string]string) bool {
	defaults := defaultPermissions()
	for key, value := range perms {
		if defaults[key] == "" || (value != "allow" && value != "deny" && value != "ask") {
			return false
		}
	}
	return true
}

// Directory strings can be Windows or Unix, independent of the OS running the
// gateway. Treat them as labels only. Never walk, stat or open client paths.
func dirKey(raw string) string {
	dir := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	if dir == "" {
		return ""
	}
	if strings.HasPrefix(dir, "//") {
		return "/" + strings.ToLower(path.Clean(dir))
	}
	if len(dir) > 1 && dir[1] == ':' {
		return strings.ToLower(dir[:2] + path.Clean(dir[2:]))
	}
	return path.Clean(dir)
}
func containsDir(root, dir string) bool {
	root, dir = dirKey(root), dirKey(dir)
	return root != "" && (root == dir || strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/"))
}
func (s Settings) excluded(dir string) bool {
	for _, root := range s.ExcludedDirectories {
		if containsDir(root, dir) {
			return true
		}
	}
	return false
}

func (s State) permit(p *Project, cmd Command, action string) error {
	if !s.Settings.Enabled || s.Settings.excluded(cmd.Directory) {
		return errDisabled
	}
	mode := s.Settings.Permissions[action]
	if mode == "" {
		mode = defaultPermissions()[action]
	}
	if p != nil {
		if p.Archived || s.Settings.excluded(p.Directory) || slices.Contains(s.Settings.ExcludedProjects, p.ID) {
			return errDisabled
		}
		if value := p.Permissions[action]; value != "" {
			mode = value
		}
	}
	switch mode {
	case "allow":
		return nil
	case "ask":
		return errConfirm
	default:
		return errDenied
	}
}

func (s *State) configure(cfg *Settings) error {
	if cfg == nil || !validPermissions(cfg.Permissions) {
		return errors.New("workspace: invalid settings")
	}
	if cfg.Templates == nil {
		cfg.Templates = s.Settings.Templates
	}
	for name, items := range cfg.Templates {
		if strings.TrimSpace(name) == "" || len(items) == 0 || len(items) > 100 {
			return errors.New("workspace: invalid verification template")
		}
		for _, v := range items {
			if strings.TrimSpace(v) == "" {
				return errors.New("workspace: empty template item")
			}
		}
	}
	perms := defaultPermissions()
	for key, value := range cfg.Permissions {
		perms[key] = value
	}
	cfg.Permissions = perms
	if cfg.ExcludedDirectories == nil {
		cfg.ExcludedDirectories = []string{}
	}
	if cfg.ExcludedProjects == nil {
		cfg.ExcludedProjects = []string{}
	}
	s.Settings = *cfg
	return nil
}

func (cmd *Command) normalize() error {
	if cmd.Template != "" && cmd.Op != "task" && cmd.Op != "progress" {
		return errors.New("workspace: only task and progress accept a template")
	}
	if cmd.IncludeTemplates && cmd.Op != "query" {
		return errors.New("workspace: only query can include templates")
	}
	if cmd.Op != "verify" && (cmd.Verdict != "" || cmd.Check != "" || cmd.Evidence != "" || cmd.AttachmentID != "") {
		return errors.New("workspace: only verification accepts a check result or evidence")
	}
	for _, ptr := range []*string{&cmd.ProjectID, &cmd.Project, &cmd.Directory, &cmd.Group, &cmd.TaskID, &cmd.Title, &cmd.ParentID, &cmd.Feature, &cmd.Assistant, &cmd.SessionID, &cmd.EventID, &cmd.Check, &cmd.Repo, &cmd.Branch, &cmd.MRURL, &cmd.PipelineURL, &cmd.PipelineError, &cmd.MR, &cmd.Commit, &cmd.Version, &cmd.Environment} {
		*ptr = strings.TrimSpace(*ptr)
		if len(*ptr) > 2048 || strings.ContainsAny(*ptr, "\r\n\x00") {
			return errors.New("workspace: invalid identifier or label")
		}
	}
	for _, ptr := range []*string{&cmd.Summary, &cmd.Next, &cmd.Evidence} {
		*ptr = strings.TrimSpace(*ptr)
		if len(*ptr) > 16384 {
			return errors.New("workspace: milestone text too long")
		}
	}
	for _, date := range []string{cmd.PlanDate, cmd.DueDate} {
		if date != "" {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				return errors.New("workspace: dates must have format YYYY-MM-DD")
			}
		}
	}
	if cmd.AttachmentID != "" && (!attachmentName.MatchString(cmd.AttachmentID) || strings.Contains(cmd.AttachmentID, "..")) {
		return errors.New("workspace: invalid attachment identifier")
	}
	if len(cmd.Environments) > 100 || len(cmd.Checks) > 100 || len(cmd.Aliases) > 100 || len(cmd.Tags) > 100 {
		return errors.New("workspace: too many entries")
	}
	for _, list := range [][]string{cmd.Environments, cmd.Checks, cmd.Aliases, cmd.Tags} {
		for i := range list {
			list[i] = strings.TrimSpace(list[i])
			if list[i] == "" || len(list[i]) > 1024 {
				return errors.New("workspace: empty or oversized name")
			}
		}
	}
	if strings.Contains(cmd.Repo, "://") || strings.Contains(cmd.Repo, "@") {
		key := gitrepo.RemoteKey(cmd.Repo)
		if key == "" {
			return errors.New("workspace: invalid repository")
		}
		cmd.Repo = key
	}
	if strings.ContainsAny(cmd.Repo, "?#@") {
		return errors.New("workspace: provide repository names without credentials or query parameters")
	}
	switch cmd.DeliveryTemplate {
	case "", "personal", "team", "multi-env", "local", "none":
	default:
		return errors.New("workspace: invalid delivery template")
	}
	switch cmd.PipelineStatus {
	case "", "running", "passed", "failed", "unknown":
	default:
		return errors.New("workspace: invalid pipeline status")
	}
	switch cmd.SyncSource {
	case "", "local-git", "github", "gitlab", "manual", "mcp":
	default:
		return errors.New("workspace: invalid sync source")
	}
	if cmd.AheadCount < 0 {
		return errors.New("workspace: invalid ahead count")
	}
	if cmd.SyncedAt != "" {
		if _, err := time.Parse(time.RFC3339Nano, cmd.SyncedAt); err != nil {
			return errors.New("workspace: syncedAt must use RFC3339")
		}
	}
	for _, link := range []*string{&cmd.MR, &cmd.MRURL, &cmd.PipelineURL} {
		if *link == "" || link == &cmd.MR && !strings.Contains(*link, ":") {
			continue
		}
		u, err := url.Parse(*link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return errors.New("workspace: invalid delivery link")
		}
		u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
		*link = u.String()
	}
	return nil
}

func (c Command) patch(field string, old *string, newValue string) {
	if newValue != "" || slices.Contains(c.Clear, field) {
		*old = newValue
	}
}

func (s State) validateAgent(c Command, p *Project, creating bool) error {
	if c.DeliveryTemplate != "" || c.Environments != nil || c.SyncedAt != "" || c.SyncSource != "" || c.Settings != nil || c.Permissions != nil || c.Archived != nil || c.Pinned != nil || c.Favorite != nil ||
		c.Paused != nil || c.PlanDate != "" || c.DueDate != "" || len(c.Order) > 0 || len(c.Clear) > 0 || c.Stage == "cancelled" ||
		c.Group != "" || len(c.Aliases) > 0 || len(c.Tags) > 0 {
		return errDenied
	}
	var actions []string
	switch c.Op {
	case "task", "progress":
		if creating {
			actions = append(actions, "create")
		} else {
			actions = append(actions, "update")
		}
		if c.Stage == "developed" {
			actions = append(actions, "develop")
		}
		if len(c.Checks) > 0 || c.Template != "" {
			actions = append(actions, "verify")
		}
	case "verify":
		actions = append(actions, "verify")
		if c.Verdict == "pass" || c.Verdict == "skip" {
			actions = append(actions, "pass")
		}
	case "delivery":
		actions = append(actions, "update")
	default:
		return errDenied
	}
	if c.AttachmentID != "" {
		actions = append(actions, "attach")
	}
	for _, action := range actions {
		if err := s.permit(p, c, action); err != nil {
			return fmt.Errorf("%s: %w", action, err)
		}
	}
	return nil
}
