package workspace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type fixtureRunner struct {
	t                                             *testing.T
	dir, origin, dirty, ahead, up, remote, detail string
	fail                                          string
	err                                           error
	calls                                         []string
	during                                        func()
}

func (r *fixtureRunner) Run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	r.t.Helper()
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 10*time.Second || dir != r.dir {
		r.t.Fatalf("unbounded or wrong checkout: %s", dir)
	}
	if r.during != nil {
		f := r.during
		r.during = nil
		f()
	}
	key := name + " " + strings.Join(args, " ")
	r.calls = append(r.calls, key)
	if r.fail != "" && strings.HasPrefix(key, r.fail) {
		return nil, r.err
	}
	switch key {
	case "git status --porcelain":
		return []byte(r.dirty), nil
	case "git rev-parse --abbrev-ref HEAD":
		return []byte("feat/a\n"), nil
	case "git rev-parse --short HEAD":
		return []byte("abc1234\n"), nil
	case "git rev-list --count @{u}..HEAD":
		return []byte(r.ahead), nil
	case "git for-each-ref --format=%(upstream) refs/heads/feat/a":
		return []byte(r.up), nil
	case "git remote get-url origin":
		return []byte(r.origin), nil
	case "gh pr list --head feat/a --state all --limit 5 --json number,url,state,mergedAt,statusCheckRollup,headRefOid", "glab mr list --source-branch feat/a --all --output json":
		return []byte(r.remote), nil
	case "glab mr view 45 --output json":
		return []byte(r.detail), nil
	default:
		r.t.Fatalf("unexpected command %s", key)
		return nil, errors.New("unknown")
	}
}

func syncFixture(t *testing.T, template string) (Result, *fixtureRunner) {
	t.Helper()
	isolate(t)
	r := &fixtureRunner{t: t, dir: t.TempDir(), ahead: "0", remote: "[]", origin: "git@github.com:team/demo.git"}
	p := run(t, Command{Op: "project", Directory: r.dir, DeliveryTemplate: template, Repo: "demo", Environments: []string{"dev", "test"}}, false)
	task := run(t, Command{Op: "task", ProjectID: p.ProjectID, Title: "export"}, false)
	run(t, Command{Op: "delivery", TaskID: task.TaskID, Repo: "demo", DeliveryStatus: "pending", MR: "!1", PipelineStatus: "passed", Summary: "original"}, false)
	return task, r
}

func syncRun(t *testing.T, req SyncRequest) SyncReport {
	t.Helper()
	report, err := SyncDeliveries(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = time.Parse(time.RFC3339Nano, report.SyncedAt); err != nil {
		t.Fatal(err)
	}
	return report
}

func TestSyncLocal(t *testing.T) {
	for _, tc := range []struct {
		template, dirty, ahead, status string
		count                          int
	}{
		{"personal", " M test", "1", "uncommitted", 1},
		{"personal", "", "3", "unpushed", 3},
		{"personal", "", "0", "pushed", 0},
		{"personal", "", "no upstream", "unpushed", 0},
		{"local", "", "", "committed", 0},
		{"local", "?? new", "", "uncommitted", 0},
		{"none", "", "", "pending", 0},
	} {
		t.Run(tc.template+"-"+tc.status, func(t *testing.T) {
			task, r := syncFixture(t, tc.template)
			r.dirty, r.ahead = tc.dirty, tc.ahead
			if tc.ahead == "no upstream" {
				r.fail = "git rev-list"
				r.err = errors.New("no upstream")
			}
			req := SyncRequest{ProjectID: task.ProjectID, Runner: r}
			report := syncRun(t, req)
			if tc.template == "none" {
				if report.Synced != 0 || len(r.calls) != 0 {
					t.Fatal(report, r.calls)
				}
				return
			}
			if slices.Contains(r.calls, "git remote get-url origin") || tc.template == "local" && len(r.calls) != 3 {
				t.Fatal(r.calls)
			}
			s := read(t)
			d := s.Deliveries[len(s.Deliveries)-1]
			if report.Updated != 1 || report.Synced != 1 || len(report.Warnings) != 0 || d.Status != tc.status || d.Dirty != (tc.dirty != "") || d.AheadCount != tc.count || d.Commit != "abc1234" || d.SyncSource != "local-git" || d.SyncedAt != report.SyncedAt || d.MR != "" {
				t.Fatal(report, d)
			}
			again := syncRun(t, req)
			s = read(t)
			if again.Updated != 0 || len(s.Deliveries) != 2 || s.Deliveries[1].ID != d.ID || s.Deliveries[1].SyncedAt != again.SyncedAt || len(s.Records) != 2 {
				t.Fatal(again, s)
			}
		})
	}
}

func TestSyncRemote(t *testing.T) {
	for _, tc := range []struct {
		source, remote, status, pipeline, reason string
	}{
		{"github", `[{"number":120,"state":"MERGED"},{"number":123,"url":"https://github.com/team/demo/pull/123","state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS"},{"status":"IN_PROGRESS","detailsUrl":"https://example.com/run"}]}]`, "pending", "running", ""},
		{"github", `[{"number":123,"url":"https://github.com/team/demo/pull/123","state":"OPEN","statusCheckRollup":[{"context":"lint","state":"FAILURE","targetUrl":"https://example.com/run"},{"status":"QUEUED"},{"name":"api","conclusion":"FAILURE"}]}]`, "pending", "failed", "lint, api"},
		{"github", `[{"number":123,"url":"https://github.com/team/demo/pull/123","state":"MERGED","mergedAt":"2026-01-03T00:00:00Z","statusCheckRollup":[{"conclusion":"SUCCESS","detailsUrl":"https://example.com/run"}]}]`, "merged", "passed", ""},
		{"gitlab", `[{"iid":45,"state":"opened","web_url":"https://gitlab.towere.cc/team/demo/-/merge_requests/45","head_pipeline":{"status":"failed","web_url":"https://example.com/run","failure_reason":"script_failure"}}]`, "pending", "failed", "script_failure"},
		{"gitlab", `[{"iid":45,"state":"merged"}]`, "merged", "passed", ""},
	} {
		t.Run(tc.source+"-"+tc.pipeline, func(t *testing.T) {
			task, r := syncFixture(t, "multi-env")
			r.remote = tc.remote
			mr := "#123"
			if tc.source == "gitlab" {
				mr = "!45"
				r.origin = "ssh://git@gitlab.towere.cc:2222/team/demo.git"
				r.detail = `{"iid":45,"state":"merged","web_url":"https://gitlab.towere.cc/team/demo/-/merge_requests/45","head_pipeline":{"status":"success","web_url":"https://example.com/run"}}`
			}
			run(t, Command{Op: "delivery", Repo: "demo", TaskID: task.TaskID, Environment: "dev", Version: "v1", DeliveryStatus: "deployed"}, false)
			req := SyncRequest{TaskID: task.TaskID, Runner: r}
			report := syncRun(t, req)
			s := read(t)
			d := s.latest(task.TaskID, "demo", "")
			if report.Synced != 1 || report.Updated != 1 || len(report.Warnings) != 0 || d.Status != tc.status || d.PipelineStatus != tc.pipeline || d.PipelineError != tc.reason || d.MR != mr || d.MRURL == "" || d.PipelineURL != "https://example.com/run" || d.SyncSource != tc.source || s.Deliveries[1].Version != "v1" {
				t.Fatal(report, d)
			}
			if again := syncRun(t, req); again.Updated != 0 || len(read(t).Deliveries) != 3 {
				t.Fatal(again)
			}
		})
	}
}

func TestSyncKeepsKnownState(t *testing.T) {
	for _, failure := range []string{"gh", "glab", "git status", "git rev-list", "invalid JSON", "missing directory", "deadline", "git timeout"} {
		t.Run(failure, func(t *testing.T) {
			_, r := syncFixture(t, "team")
			r.dirty, r.ahead = " M x", "3"
			r.fail, r.err = failure, errors.New("secret in command output")
			switch failure {
			case "glab":
				r.origin = "https://gitlab.towere.cc/team/demo.git"
			case "gh":
				r.err = exec.ErrNotFound
			case "git rev-list":
				r.up = "refs/remotes/origin/feat/a"
			case "invalid JSON":
				r.remote = "null"
			case "missing directory":
				if err := os.Remove(r.dir); err != nil {
					t.Fatal(err)
				}
			case "git timeout":
				r.fail = "git rev-list"
				r.err = context.DeadlineExceeded
			case "deadline":
				r.fail = "gh"
				r.err = context.DeadlineExceeded
			}
			report := syncRun(t, SyncRequest{Runner: r})
			items := read(t).Deliveries
			d := items[0]
			if report.Updated != 0 || report.Synced != 1 || len(report.Warnings) != 1 || len(items) != 1 || d.Status != "pending" || d.Dirty || d.MR != "!1" || d.PipelineStatus != "passed" || d.SyncedAt != report.SyncedAt || d.SyncWarning == "" || strings.Contains(d.SyncWarning, "secret") {
				t.Fatal(report, items)
			}
		})
	}
}

func TestSyncFiltersAndConcurrentChange(t *testing.T) {
	task, r := syncFixture(t, "team")
	for _, req := range []SyncRequest{{ProjectID: "other", Runner: r}, {TaskID: "other", Runner: r}} {
		if got := syncRun(t, req); got.Synced != 0 || len(r.calls) != 0 {
			t.Fatal(got, r.calls)
		}
	}
	r.during = func() {
		run(t, Command{Op: "delivery", TaskID: task.TaskID, Repo: "demo", DeliveryStatus: "merged"}, true)
	}
	if got := syncRun(t, SyncRequest{Runner: r}); got.Updated != 0 || len(got.Warnings) != 1 || len(read(t).Deliveries) != 2 {
		t.Fatal(got)
	}
	other := run(t, Command{Op: "task", ProjectID: task.ProjectID, Title: "second"}, false)
	r.fail, r.err = "gh", exec.ErrNotFound
	got := syncRun(t, SyncRequest{TaskID: other.TaskID, Runner: r})
	s := read(t)
	if got.Updated != 1 || len(got.Warnings) != 1 || s.latest(other.TaskID, "demo", "").Status != "unknown" {
		t.Fatal(got)
	}
}

func TestSyncRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	task, r := syncFixture(t, "personal")
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = r.dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s %v", args, b, err)
		}
	}
	git("init", "-b", "feature")
	git("-c", "user.email=test@example.org", "-c", "user.name=Test", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "test")
	check := func(want string) {
		t.Helper()
		got := syncRun(t, SyncRequest{TaskID: task.TaskID})
		s := read(t)
		if d := s.latest(task.TaskID, "demo", ""); d.Status != want || len(got.Warnings) != 0 {
			t.Fatal(got, d)
		}
	}
	check("unpushed")
	git("branch", "base")
	git("branch", "--set-upstream-to=base")
	check("pushed")
	if err := os.WriteFile(filepath.Join(r.dir, "new"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	check("uncommitted")
}

func TestSyncOnlyPipelineChanged(t *testing.T) {
	task, r := syncFixture(t, "team")
	r.origin = "https://github.com/team/demo.git"
	req := SyncRequest{Runner: r}
	r.remote = `[{"number":5,"state":"OPEN","statusCheckRollup":[{"status":"QUEUED"}]}]`
	syncRun(t, req)
	r.remote = `[{"number":5,"state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS"}]}]`
	if got := syncRun(t, req); got.Updated != 1 {
		t.Fatal(got)
	}
	s := read(t)
	if len(s.Deliveries) != 3 || s.Deliveries[1].PipelineStatus != "running" || s.Deliveries[2].PipelineStatus != "passed" {
		t.Fatal(s)
	}
	r.remote = `[{"number":5,"state":"MERGED","headRefOid":"def4567"}]`
	syncRun(t, req)
	s = read(t)
	if d := s.latest(task.TaskID, "demo", ""); d.Status != "pushed" || d.MR != "" || d.PipelineStatus != "" {
		t.Fatal(d)
	}
}
