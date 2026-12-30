package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/filelock"
	"github.com/yetone/magpie/internal/steady"
)

// WorkDir follows the application's existing portable and installed profiles.
func WorkDir() string { return filepath.Join(appdir.Config(), "workspace") }

type document struct {
	Schema int `json:"schema"`
	State
}

func initial() State {
	return State{
		Projects: []Project{}, Tasks: []Task{}, Records: []Record{}, Deliveries: []Delivery{},
		Settings: Settings{
			Enabled: true, ExcludedDirectories: []string{}, ExcludedProjects: []string{},
			Permissions: defaultPermissions(),
			Templates: map[string][]string{
				"前端": {"构建检查", "页面渲染", "关键交互"},
				"后端": {"单元测试", "接口联调"},
				"文档": {"内容核对", "排版检查"},
			},
		},
	}
}

func stateFile() string { return filepath.Join(WorkDir(), "state.json") }

// Snapshot returns a detached revision, never a mutable cache. Readers can
// safely run concurrently with a writer because steady.WriteFile replaces the
// complete file atomically. Only a missing file is an empty workspace.
func Snapshot() (State, error) {
	data, err := steady.ReadFile(stateFile())
	if errors.Is(err, fs.ErrNotExist) {
		return initial(), nil
	}
	if err != nil {
		return State{}, err
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return State{}, fmt.Errorf("workspace: invalid state: %w", err)
	}
	if doc.Schema != 1 || doc.Projects == nil || doc.Tasks == nil || doc.Records == nil || doc.Deliveries == nil ||
		doc.Settings.Permissions == nil || !validPermissions(doc.Settings.Permissions) {
		return State{}, errors.New("workspace: incomplete or unsupported state")
	}
	return doc.State, nil
}

var writer sync.Mutex

// Apply serializes a read-modify-replace across GUI and gateway processes.
// Only the transport can assign the source. Queries expose a narrow view.
func Apply(cmd Command, agent bool) (Result, error) {
	if err := cmd.normalize(); err != nil {
		return Result{}, err
	}
	if cmd.Op == "query" {
		s, err := Snapshot()
		if err != nil {
			return Result{}, err
		}
		return s.query(cmd, agent)
	}
	writer.Lock()
	defer writer.Unlock()
	unlock, held := filelock.Lock(filepath.Join(WorkDir(), "state.lock"), filelock.Wait)
	if !held {
		return Result{}, errors.New("workspace: unable to lock state")
	}
	defer unlock()
	s, err := Snapshot()
	if err != nil {
		return Result{}, err
	}
	now := time.Now()
	if cmd.At != "" {
		t, err := time.Parse(time.RFC3339Nano, cmd.At)
		if err != nil || t.After(now.Add(time.Minute)) {
			return Result{}, errors.New("workspace: invalid milestone time")
		}
		now = t
	}
	cmd.At = now.UTC().Format(time.RFC3339Nano)
	result, err := s.apply(cmd, agent)
	if err != nil || result.Duplicate {
		return result, err
	}
	data, err := json.Marshal(document{Schema: 1, State: s})
	if err != nil {
		return Result{}, err
	}
	if err := steady.WriteFile(stateFile(), data, 0600); err != nil {
		return Result{}, err
	}
	return result, nil
}
