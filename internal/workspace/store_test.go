package workspace

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestConcurrentStorage(t *testing.T) {
	isolate(t)
	initial := read(t)
	if initial.Projects == nil || initial.Tasks == nil || initial.Deliveries == nil || initial.Records == nil || !initial.Settings.Enabled {
		t.Fatal(initial)
	}
	initial.Settings.Permissions["query"] = "deny"
	if read(t).Settings.Permissions["query"] != "allow" {
		t.Fatal("default permissions mutated")
	}

	const writers = 12
	failures := make(chan error, writers)
	for i := range writers {
		go func() {
			_, err := Apply(Command{Op: "task", Directory: "/projects/one", Title: fmt.Sprintf("task%d", i)}, true)
			if err == nil {
				_, err = Snapshot()
			}
			failures <- err
		}()
	}
	for range writers {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	s := read(t)
	if len(s.Projects) != 1 || len(s.Records) != writers || len(s.Tasks) != writers {
		t.Fatal(s)
	}
	if got := run(t, Command{Op: "query", Directory: "/projects/one"}, true); len(got.Tasks) != 8 {
		t.Fatal(got)
	}
	for _, broken := range []string{"{", "{}", "{\"schema\":999}"} {
		if err := os.WriteFile(stateFile(), []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Apply(Command{Op: "project", Project: "cannot overwrite"}, false); err == nil {
			t.Fatal("corrupted state overwritten")
		}
		if data, err := os.ReadFile(stateFile()); err != nil || string(data) != broken {
			t.Fatal(string(data), err)
		}
	}
}

func TestScope(t *testing.T) {
	isolate(t)
	p := run(t, Command{Op: "project", Project: "Library", Directory: "C:\\Projects\\Root", Aliases: []string{"books"}, Repo: "https://token@host/owner/library.git"}, false)
	if strings.Contains(read(t).Projects[0].Repo, "token") {
		t.Fatal("repository credentials persisted")
	}
	q := run(t, Command{Op: "project", Project: "Web", Directory: "C:\\Projects\\Root\\Web", Aliases: []string{"books"}}, false)
	c := Command{Op: "task", Directory: "c:/PROJECTS/root/web/submodule", Title: "upload", SessionID: "cli", Assistant: "codex"}
	task := run(t, c, true)
	if task.ProjectID != q.ProjectID {
		t.Fatal(task)
	}
	c.Title, c.Directory = "download", ""
	if got := run(t, c, true); got.TaskID == task.TaskID || got.ProjectID != q.ProjectID {
		t.Fatal(got)
	}
	c.SessionID, c.Project = "unlinked", "Web"
	if _, err := Apply(c, true); !errors.Is(err, errScope) {
		t.Fatal(err)
	}
	c.Directory, c.SessionID, c.Project = "C:/projects/other/books", "", ""
	other := run(t, c, true)
	if !other.Unclassified || other.ProjectID == p.ProjectID || other.ProjectID == q.ProjectID {
		t.Fatal(other)
	}
	if got := run(t, c, true); got.ProjectID != other.ProjectID || !got.Duplicate {
		t.Fatal(got)
	}
	if got := run(t, Command{Op: "query", Directory: "C:/projects/root/web"}, true); len(got.Tasks) != 2 || got.ProjectID != q.ProjectID {
		t.Fatal(got)
	}
	if got := run(t, Command{Op: "query", Project: "books"}, true); !got.Unclassified || len(got.Tasks) != 0 {
		t.Fatal(got)
	}
	if _, err := Apply(Command{Op: "progress", TaskID: task.TaskID, ProjectID: p.ProjectID, Stage: "developed"}, true); !errors.Is(err, errScope) {
		t.Fatal(err)
	}
	if got := run(t, Command{Op: "progress", TaskID: task.TaskID, Directory: "C:/Projects/Root", Stage: "developed"}, true); got.ProjectID != q.ProjectID {
		t.Fatal(got)
	}
	run(t, Command{Op: "project", ProjectID: other.ProjectID, Project: "Archive", Archived: new(true)}, false)
	if _, err := Apply(Command{Op: "query", TaskID: other.TaskID}, true); !errors.Is(err, errDisabled) {
		t.Fatal(err)
	}
}

func TestPermissionsAndExclusions(t *testing.T) {
	isolate(t)
	cfg := read(t).Settings
	cfg.ExcludedDirectories = []string{"C:\\Projects\\private", "/hidden"}
	cfg.Permissions["develop"] = "ask"
	cfg.Permissions["query"] = "deny"
	run(t, Command{Op: "settings", Settings: &cfg}, false)
	for _, dir := range []string{"c:\\projects\\private\\repo", "C:/projects/ok/../PRIVATE", "/hidden/sub"} {
		if _, err := Apply(Command{Op: "task", Title: "secret", Directory: dir}, true); !errors.Is(err, errDisabled) {
			t.Fatal(err)
		}
	}
	if len(read(t).Projects) != 0 {
		t.Fatal("excluded workspace recorded")
	}
	task := run(t, Command{Op: "task", Title: "test", Directory: "C:/Projects/PrivateTwo"}, true)
	if _, err := Apply(Command{Op: "query", TaskID: task.TaskID}, true); !errors.Is(err, errDenied) {
		t.Fatal(err)
	}
	dev := Command{Op: "progress", TaskID: task.TaskID, Stage: "developed"}
	if _, err := Apply(dev, true); !errors.Is(err, errConfirm) {
		t.Fatal(err)
	}
	run(t, Command{Op: "project", ProjectID: task.ProjectID, Permissions: map[string]string{"develop": "allow", "attach": "deny"}}, false)
	run(t, dev, true)
	v := Command{Op: "verify", TaskID: task.TaskID, Check: "test", Verdict: "pass", AttachmentID: "ok.png"}
	if _, err := Apply(v, true); !errors.Is(err, errDenied) {
		t.Fatal(err)
	}
	cfg.ExcludedProjects = []string{task.ProjectID}
	run(t, Command{Op: "settings", Settings: &cfg}, false)
	if _, err := Apply(dev, true); !errors.Is(err, errDisabled) {
		t.Fatal(err)
	}
	cfg.Enabled = false
	run(t, Command{Op: "settings", Settings: &cfg}, false)
	if _, err := Apply(Command{Op: "task", Directory: "/new", Title: "new"}, true); !errors.Is(err, errDisabled) {
		t.Fatal(err)
	}
	run(t, dev, false)
}

func TestManualPlanning(t *testing.T) {
	isolate(t)
	p := run(t, Command{Op: "project", Project: "P", Tags: []string{"tag"}, Group: "work", Directory: "/p", Pinned: new(true), Favorite: new(true)}, false)
	first := run(t, Command{Op: "task", ProjectID: p.ProjectID, Title: "A", Summary: "old", Feature: "core"}, false)
	middle := run(t, Command{Op: "task", ProjectID: p.ProjectID, Title: "B"}, false)
	last := run(t, Command{Op: "task", ProjectID: p.ProjectID, Title: "C"}, false)
	run(t, Command{Op: "plan", TaskID: first.TaskID, PlanDate: "2027-01-01", DueDate: "2027-01-02"}, false)
	run(t, Command{Op: "reorder", Order: []string{last.TaskID, first.TaskID}}, false)
	s := read(t)
	if s.Tasks[0].ID != last.TaskID || s.Tasks[1].ID != middle.TaskID || s.Tasks[2].ID != first.TaskID || s.Tasks[2].PlanDate != "2027-01-01" {
		t.Fatal(s.Tasks)
	}
	if _, err := Apply(Command{Op: "reorder", Order: []string{last.TaskID, last.TaskID}}, false); err == nil {
		t.Fatal("repeated task")
	}
	if _, err := Apply(Command{Op: "plan", TaskID: first.TaskID, PlanDate: "2027-02-29"}, false); err == nil {
		t.Fatal("invalid date")
	}
	run(t, Command{Op: "task", TaskID: first.TaskID, Title: "new", Clear: []string{"summary", "feature", "dueDate"}}, false)
	run(t, Command{Op: "plan", TaskID: first.TaskID}, false)
	run(t, Command{Op: "project", ProjectID: p.ProjectID, Clear: []string{"group", "directory"}, Tags: []string{}, Pinned: new(false)}, false)
	s = read(t)
	if item := s.task(first.TaskID); item.Title != "new" || item.PlanDate != "" || item.Summary != "" || item.Feature != "" || item.DueDate != "" {
		t.Fatal(item)
	}
	if item := s.project(p.ProjectID); item.Directory != "" || item.Pinned || !item.Favorite || item.Group != "" || len(item.Tags) != 0 {
		t.Fatal(item)
	}
}

func TestDeliveryAndOfflineMilestones(t *testing.T) {
	isolate(t)
	task := run(t, Command{Op: "task", Directory: "/project", Title: "feat", At: "2025-01-03T00:00:00Z", Stage: "developed"}, true)
	v := Command{Op: "verify", TaskID: task.TaskID, Check: "test", Verdict: "pass", Evidence: "ok", At: "2025-01-04T00:00:00Z"}
	run(t, v, true)
	run(t, Command{Op: "progress", TaskID: task.TaskID, Stage: "developing", Summary: "past", At: "2025-01-02T00:00:00Z"}, true)
	v.Verdict, v.At = "fail", "2025-01-03T09:00:00+08:00"
	run(t, v, true)
	d := Command{Op: "delivery", TaskID: task.TaskID, Repo: "api", DeliveryStatus: "deployed"}
	if _, err := Apply(d, true); err == nil {
		t.Fatal("deployment without version and environment")
	}
	d.DeliveryStatus = "unpushed"
	run(t, d, true)
	run(t, Command{Op: "reminder", Repo: "api", TaskID: task.TaskID, Paused: new(true)}, false)
	d.DeliveryStatus = "merged"
	run(t, d, true)
	d.DeliveryStatus, d.Environment, d.Commit = "deployed", "dev", "abcdef"
	run(t, d, true)
	d.Repo, d.DeliveryStatus, d.Environment = "web", "pending", ""
	run(t, d, true)
	s := read(t)
	if item := s.task(task.TaskID); item.Stage != "completed" || item.Summary != "" || item.CompletedAt != "2025-01-04T00:00:00Z" {
		t.Fatal(item)
	}
	if len(s.Deliveries) != 4 || !s.Deliveries[1].Paused || s.Deliveries[2].Paused || s.Deliveries[3].Paused {
		t.Fatal(s.Deliveries)
	}
	if r := s.Records[3]; r.VerifyDone != 0 || r.At != "2025-01-03T01:00:00Z" || r.Verdict != "fail" {
		t.Fatal(r)
	}
}

func TestDeliveryFields(t *testing.T) {
	isolate(t)
	p := run(t, Command{Op: "project", Project: "demo", DeliveryTemplate: "team", Environments: []string{"dev", "prod"}}, false)
	task := run(t, Command{Op: "task", ProjectID: p.ProjectID, Title: "export"}, false)
	if got := read(t).Projects[0]; got.DeliveryTemplate != "team" || strings.Join(got.Environments, ",") != "dev,prod" {
		t.Fatal(got)
	}
	run(t, Command{Op: "project", ProjectID: task.ProjectID, Clear: []string{"deliveryTemplate", "environments"}}, false)
	c := Command{Op: "delivery", TaskID: task.TaskID, Repo: "demo", MRURL: "https://example.com/mr?private=yes", PipelineStatus: "failed", PipelineError: "lint", PipelineURL: "https://example.com/test", DeliveryStatus: "pending", SyncedAt: "2025-01-01T12:00:00Z", Dirty: true, AheadCount: 2}
	run(t, c, false)
	run(t, Command{Op: "delivery", TaskID: task.TaskID, Repo: "demo", Clear: []string{"dirty", "aheadCount", "pipelineError", "syncedAt", "syncSource", "pipelineUrl"}}, false)
	s := read(t)
	d := s.latest(task.TaskID, "demo", "")
	if s.Projects[0].Environments != nil || s.Projects[0].DeliveryTemplate != "" || d.MRURL != "https://example.com/mr" || d.PipelineStatus != "failed" || d.PipelineError != "" || d.PipelineURL != "" || d.SyncedAt != "" || d.Dirty || d.AheadCount != 0 || d.SyncSource != "" {
		t.Fatal(s)
	}
	for _, bad := range []Command{{PipelineStatus: "ok"}, {MRURL: "javascript:x"}, {PipelineURL: "https://secret@example.com"}, {SyncSource: "self"}, {DeliveryTemplate: "bad"}, {AheadCount: -1}, {SyncedAt: "today"}} {
		if err := bad.normalize(); err == nil {
			t.Fatal(bad)
		}
	}
}
