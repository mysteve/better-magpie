package workspace

import (
	"errors"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", home)
}

func run(t *testing.T, cmd Command, agent bool) Result {
	t.Helper()
	r, err := Apply(cmd, agent)
	if err != nil {
		t.Fatalf("%s failed: %v", cmd.Op, err)
	}
	return r
}

func read(t *testing.T) State {
	t.Helper()
	s, err := Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLifecycle(t *testing.T) {
	isolate(t)
	create := Command{Op: "task", Directory: "C:\\Demo\\One", Title: "grading", Feature: "review", SessionID: "a", Assistant: "codex", Checks: []string{"build", "api"}}
	task := run(t, create, true)
	if got := run(t, create, true); got.TaskID != task.TaskID || !got.Duplicate {
		t.Fatal(got)
	}
	second := create
	second.SessionID = "b"
	if got := run(t, second, true); got.TaskID != task.TaskID || got.Duplicate {
		t.Fatal(got)
	}
	start := Command{Op: "progress", TaskID: task.TaskID, Stage: "developing", EventID: "start", SessionID: "b"}
	run(t, start, true)
	run(t, Command{Op: "progress", TaskID: task.TaskID, Stage: "developed"}, true)
	if got := run(t, start, true); !got.Duplicate || got.Stage != "developed" {
		t.Fatal(got)
	}
	if got := run(t, Command{Op: "progress", TaskID: task.TaskID, Stage: "verifying"}, true); got.Stage != "verifying" {
		t.Fatal(got)
	}

	verify := Command{Op: "verify", TaskID: task.TaskID, Check: "build", Verdict: "pass", Evidence: "build succeeded", AttachmentID: "build.png"}
	run(t, verify, true)
	verify.Check, verify.Verdict, verify.Evidence, verify.AttachmentID = "api", "fail", "HTTP 500", ""
	if got := run(t, verify, true); got.Stage != "fix" {
		t.Fatal(got)
	}
	verify.Verdict, verify.Evidence = "pass", "HTTP 200"
	if got := run(t, verify, true); got.Stage != "completed" {
		t.Fatal(got)
	}
	s := read(t)
	v := s.task(task.TaskID)
	if v.DevDone != 1 || v.DevTotal != 1 || v.VerifyDone != 2 || v.VerifyTotal != 2 || v.CompletedAt == "" {
		t.Fatal(v)
	}

	run(t, Command{Op: "progress", TaskID: task.TaskID, Stage: "developing", Checks: []string{"api"}}, true)
	if got := run(t, Command{Op: "progress", TaskID: task.TaskID, Stage: "developed"}, true); got.Stage != "recheck" {
		t.Fatal(got)
	}
	s = read(t)
	v = s.task(task.TaskID)
	if v.CompletedAt != "" || v.VerifyDone != 1 || v.Checks[0].Verdict != "pass" || v.Checks[1].Verdict != "recheck" {
		t.Fatal(v)
	}
	if len(s.Records) != 10 || s.Records[6].Verdict != "fail" || s.Records[7].VerifyDone != 2 || s.Records[7].Stage != "completed" {
		t.Fatal(s.Records)
	}
	lookup := run(t, Command{Op: "query", TaskID: v.ID}, true)
	if len(lookup.Tasks) != 1 || lookup.Tasks[0].Checks[0].AttachmentID != "" || lookup.Tasks[0].Checks[0].Evidence != "" {
		t.Fatal(lookup)
	}
	if v.Checks[0].AttachmentID != "build.png" || s.Records[5].AttachmentID != "build.png" {
		t.Fatal(v)
	}
}

func TestParentProgress(t *testing.T) {
	isolate(t)
	parent := run(t, Command{Op: "task", Directory: "/home/p", Title: "Grading", Checks: []string{"integration"}}, false)
	first := run(t, Command{Op: "task", ParentID: parent.TaskID, Title: "api", Stage: "developing", Checks: []string{"rpc"}}, true)
	if got := run(t, Command{Op: "query", TaskID: parent.TaskID}, true); got.Stage != "developing" {
		t.Fatal(got)
	}
	second := run(t, Command{Op: "task", ParentID: parent.TaskID, Title: "web", Stage: "blocked", Summary: "waiting for API"}, true)
	run(t, Command{Op: "progress", TaskID: first.TaskID, Stage: "developed"}, true)
	run(t, Command{Op: "verify", TaskID: first.TaskID, Check: "rpc", Verdict: "pass", Evidence: "server replied"}, true)
	s := read(t)
	p := s.task(parent.TaskID)
	if p.DevDone != 1 || p.DevTotal != 2 || p.VerifyDone != 1 || p.VerifyTotal != 2 || p.Stage != "developing" {
		t.Fatal(p)
	}
	run(t, Command{Op: "progress", TaskID: second.TaskID, Stage: "developed"}, true)
	run(t, Command{Op: "verify", TaskID: parent.TaskID, Check: "integration", Verdict: "pass"}, false)
	s = read(t)
	p = s.task(parent.TaskID)
	if p.Stage != "completed" || p.DevDone != 2 || p.DevTotal != 2 || p.VerifyDone != 2 {
		t.Fatal(p)
	}
	if _, err := Apply(Command{Op: "task", ParentID: first.TaskID, Title: "grandchild"}, true); err == nil {
		t.Fatal("nested subtask accepted")
	}
	run(t, Command{Op: "progress", TaskID: first.TaskID, Stage: "cancelled"}, false)
	s = read(t)
	if p = s.task(parent.TaskID); p.DevTotal != 1 || p.VerifyTotal != 1 || p.Stage != "completed" {
		t.Fatal(p)
	}
}

func TestCannotBypassVerification(t *testing.T) {
	isolate(t)
	id := run(t, Command{Op: "task", Directory: "/repo", Title: "Check", Checks: []string{"build"}}, true).TaskID
	for _, c := range []Command{
		{Op: "progress", Stage: "completed"},
		{Op: "progress", Stage: "verifying"},
		{Op: "progress", Stage: "cancelled"},
		{Op: "progress", Stage: "blocked"},
		{Op: "progress", Verdict: "pass", Evidence: "spoofed"},
		{Op: "verify", Check: "build", Verdict: "pass"},
		{Op: "verify", Check: "build", Verdict: "pass", AttachmentID: "../other.png"},
		{Op: "verify", Verdict: "skip", Evidence: "no time"},
		{Op: "plan", PlanDate: "2027-11-18"},
		{Op: "settings", Settings: &Settings{Enabled: true}},
	} {
		c.TaskID = id
		if _, err := Apply(c, true); err == nil {
			t.Fatalf("agent was permitted: %+v", c)
		}
	}
	run(t, Command{Op: "verify", TaskID: id, Check: "build", Verdict: "fail", Evidence: "missing css"}, false)
	for _, verdict := range []string{"pass", "recheck"} {
		_, err := Apply(Command{Op: "verify", TaskID: id, Check: "build", Verdict: verdict, Evidence: "ok"}, true)
		if !errors.Is(err, errConfirm) {
			t.Fatal(err)
		}
	}
	if s := read(t); len(s.Records) != 2 || s.Records[1].Source != "manual" {
		t.Fatal(s.Records)
	}
	task := run(t, Command{Op: "task", Directory: "/repo", Title: "Analysis", Stage: "developed"}, true)
	skip := Command{Op: "verify", TaskID: task.TaskID, Verdict: "skip"}
	if _, err := Apply(skip, true); err == nil {
		t.Fatal("missing reason")
	}
	skip.Evidence = "read-only analysis"
	if got := run(t, skip, true); got.Stage != "completed" {
		t.Fatal(got)
	}
	s := read(t)
	if got := run(t, Command{Op: "query", TaskID: task.TaskID}, true); len(got.Tasks) != 1 || got.Tasks[0].SkipReason != "" {
		t.Fatal(got)
	}
	if v := s.task(task.TaskID); v.VerifyTotal != 0 || v.SkipReason != skip.Evidence {
		t.Fatal(v)
	}
}
