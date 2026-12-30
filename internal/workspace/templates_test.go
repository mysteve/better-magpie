package workspace

import (
	"errors"
	"slices"
	"testing"
)

func TestVerificationTemplates(t *testing.T) {
	isolate(t)
	cfg := read(t).Settings
	cfg.Templates = map[string][]string{"API": {" Unit ", "Integration"}, "release": {"unit", "Smoke"}}
	run(t, Command{Op: "settings", Settings: &cfg}, false)
	query := Command{Op: "query", Directory: "/app"}
	if got := run(t, query, true); got.Templates != nil {
		t.Fatal("ordinary query returned templates")
	}
	query.IncludeTemplates = true
	if got := run(t, query, true); !slices.Equal(got.Templates["API"], cfg.Templates["API"]) {
		t.Fatalf("missing templates before first task: %+v", got)
	}
	task := run(t, Command{Op: "task", Directory: query.Directory, Title: "Export", Template: "API", Checks: []string{"unit", "CSV"}}, true)
	run(t, Command{Op: "progress", TaskID: task.TaskID, Template: "release", Checks: []string{"smoke", "CSV"}}, true)
	got := run(t, query, true)
	if len(got.Templates) != 2 || len(got.Tasks) != 1 {
		t.Fatalf("query: %+v", got)
	}
	var names []string
	for _, check := range got.Tasks[0].Checks {
		names = append(names, check.Name)
	}
	if !slices.Equal(names, []string{"Unit", "Integration", "CSV", "Smoke"}) {
		t.Fatalf("merged requirements: %v", names)
	}
	if _, err := Apply(Command{Op: "progress", TaskID: task.TaskID, Template: "missing"}, true); err == nil || len(read(t).Records) != 2 {
		t.Fatal("accepted unknown template")
	}
	run(t, Command{Op: "project", ProjectID: task.ProjectID, Permissions: map[string]string{"query": "deny", "verify": "ask"}}, false)
	if got, err := Apply(query, true); !errors.Is(err, errDenied) || got.Templates != nil {
		t.Fatalf("project restriction: %+v %v", got, err)
	}
	if _, err := Apply(Command{Op: "progress", TaskID: task.TaskID, Template: "release"}, true); !errors.Is(err, errConfirm) {
		t.Fatalf("template bypassed verification permissions: %v", err)
	}
	cfg.Permissions["query"] = "deny"
	run(t, Command{Op: "settings", Settings: &cfg}, false)
	query.Directory = "/another"
	if got, err := Apply(query, true); !errors.Is(err, errDenied) || got.Templates != nil {
		t.Fatalf("global restriction: %+v %v", got, err)
	}
}
