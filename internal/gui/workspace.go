package gui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/gitrepo"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/uncpath"
	"github.com/yetone/magpie/internal/workspace"
)

func workspaceRequest(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		fail(w, err)
		return false
	}
	if dec.Decode(new(any)) != io.EOF {
		fail(w, errors.New("workspace: expected a single request"))
		return false
	}
	return true
}

type workspaceFolder struct {
	Directory string `json:"directory"`
	Exists    bool   `json:"exists"`
	Name      string `json:"name"`
	Repo      string `json:"repo"`
	HasGit    bool   `json:"hasGit"`
}

// Git keeps a linked worktree's config in its common directory. Resolve
// both pointers relative to the file containing them, without running git.
func workspaceGitPath(file, prefix string) string {
	fi, err := os.Lstat(file)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 64<<10 {
		return ""
	}
	b, err := os.ReadFile(file)
	to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), prefix)
	to = strings.TrimSpace(to)
	if err != nil || !ok || to == "" || uncpath.LedAway(to, file) != "" {
		return ""
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(filepath.Dir(file), to)
	}
	return to
}

func probeWorkspaceFolder(dir string) workspaceFolder {
	v := workspaceFolder{Directory: dir}
	if dir == "" || uncpath.Refusal(dir) != "" {
		return v
	}
	v.Name = filepath.Base(dir)
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return v
	}
	v.Exists = true
	git := filepath.Join(dir, ".git")
	fi, err = os.Lstat(git)
	if err != nil {
		return v
	}
	if !fi.IsDir() {
		git = workspaceGitPath(git, "gitdir:")
		if fi, err = os.Stat(git); err != nil || !fi.IsDir() {
			return v
		}
	}
	v.HasGit = true
	if common := workspaceGitPath(filepath.Join(git, "commondir"), ""); common != "" {
		git = common
	}
	config := filepath.Join(git, "config")
	if fi, err = os.Lstat(config); err != nil || !fi.Mode().IsRegular() || fi.Size() > 1<<20 {
		return v
	}
	remote, err := gitrepo.OriginOnly(config)
	if err != nil {
		return v
	}
	// Never copy credentials or query parameters into a project draft.
	remote, _, _ = strings.Cut(remote, "?")
	remote, _, _ = strings.Cut(remote, "#")
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return v
		}
		if u.Scheme != "ssh" || u.User.Username() != "git" {
			u.User = nil
		} else {
			u.User = url.User("git")
		}
		remote = u.String()
	}
	v.Repo = remote
	return v
}

func workspaceRoutes(mux *http.ServeMux, host Windows) {
	mux.HandleFunc("POST /api/workspace/folder", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Choose    bool   `json:"choose"`
			Directory string `json:"directory"`
		}
		if !workspaceRequest(w, r, &req) {
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		dir := strings.TrimSpace(req.Directory)
		if req.Choose {
			if host == nil || isWeb(host) {
				writeJSON(w, map[string]bool{"unsupported": true})
				return
			}
			var err error
			dir, err = host.ChooseFolder("选择项目目录")
			// Wails on Windows returns its internal cfd.ErrorCancelled. Other
			// hosts return an empty selection without an error.
			if errors.Is(err, context.Canceled) || err != nil && err.Error() == "cancelled by user" || err == nil && dir == "" {
				writeJSON(w, map[string]bool{"cancelled": true})
				return
			}
			if err != nil {
				fail(w, err)
				return
			}
		}
		writeJSON(w, probeWorkspaceFolder(dir))
	})
	status := func(w http.ResponseWriter, r *http.Request) {
		state, err := workspace.Snapshot()
		if err != nil {
			fail(w, err)
			return
		}
		v, err := library.ReadWorkspaceMCP(state.Settings.Enabled)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, v)
	}
	mux.HandleFunc("GET /api/workspace/mcp-status", status)
	mux.HandleFunc("POST /api/workspace/mcp-setup", func(w http.ResponseWriter, r *http.Request) {
		var req library.WorkspaceSetup
		if !workspaceRequest(w, r, &req) {
			return
		}
		if err := library.SetupWorkspaceMCP(req); err != nil {
			fail(w, err)
			return
		}
		status(w, r)
	})
	mux.HandleFunc("POST /api/workspace/mcp-selftest", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, gateway.CheckWorkspace(r.Context()))
	})
	mux.HandleFunc("POST /api/workspace/sync", func(w http.ResponseWriter, r *http.Request) {
		var req *workspace.SyncRequest
		if !workspaceRequest(w, r, &req) {
			return
		}
		if req == nil {
			fail(w, errors.New("workspace: expected sync filters"))
			return
		}
		report, err := workspace.SyncDeliveries(r.Context(), *req)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, report)
	})
	mux.HandleFunc("GET /api/workspace", func(w http.ResponseWriter, r *http.Request) {
		s, err := workspace.Snapshot()
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSONSame(w, r, s)
	})
	mux.HandleFunc("POST /api/workspace", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			workspace.Command
			ImageData string `json:"imageData,omitempty"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			fail(w, err)
			return
		}
		if dec.Decode(new(any)) != io.EOF || req.AttachmentID != "" || req.ImageData != "" && req.Op != "verify" {
			fail(w, errors.New("workspace: invalid command or attachment"))
			return
		}
		if req.ImageData != "" {
			id, err := workspace.SaveEvidence(req.ImageData)
			if err != nil {
				fail(w, err)
				return
			}
			req.AttachmentID = id
		}
		result, err := workspace.Apply(req.Command, false)
		if err != nil || result.Duplicate {
			workspace.RemoveEvidence(req.AttachmentID)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, result)
	})
	mux.HandleFunc("GET /api/workspace/evidence/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		f, err := workspace.OpenEvidence(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "image/"+strings.Split(id, ".")[1])
		http.ServeContent(w, r, id, time.Time{}, f)
	})
}
