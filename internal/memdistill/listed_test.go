package memdistill

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A conversation magpie lists but can't resume or delete (the Antigravity
// app's, Cursor's editor's, Hermes') is the user's conversation all the
// same, and read.
func TestReadOnlySessionsRead(t *testing.T) {
	sb := newSandbox(t)
	on(t, "")
	sb.session("ro", time.Hour, "ro: one", "two").ReadOnly = true
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: ro: one" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
}

// A WorkBuddy session as WorkBuddy writes it, each turn its context and
// the user's words in one block, is read with those words (bxgz233 on X:
// nothing of WorkBuddy's was read). The fixture is a real session's
// lines, sessions' testdata/workbuddy-one-block.
func TestWorkBuddySessionsRead(t *testing.T) {
	sb := newSandbox(t)
	list, read = listed, transcriptOf
	dir := t.TempDir()
	copyDir(t, filepath.Join("..", "sessions", "testdata", "workbuddy-one-block"), dir)
	t.Setenv("WORKBUDDY_CONFIG_DIR", dir)
	sb.at = time.UnixMilli(1791056357921).Add(2 * time.Hour)
	on(t, "")
	// a run before read it as having no turns and marked it done; that
	// mark is dropped, another agent's kept
	last := time.UnixMilli(1791056357921).Add(time.Hour)
	if _, err := change(func(s *State) {
		s.Done = map[string]time.Time{"workbuddy/ac189729-58d4-45b8-b973-667a852aa5cc": last, "claude/kept": last}
	}); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), "auto/m", sb.complete)
	if err != nil || res.Read != 1 || len(sb.asked) != 1 || sb.asked[0] != "auto/m User: 你好" {
		t.Fatalf("%+v %v %q", res, err, sb.asked)
	}
	st, _ := Load()
	if _, ok := st.Done["claude/kept"]; !ok || st.Reads != reads || len(st.Done) != 2 {
		t.Fatalf("state %+v", st)
	}
	// read again only once
	res, _ = Run(context.Background(), "auto/m", sb.complete)
	if res.Read != 0 || len(sb.asked) != 1 {
		t.Fatalf("read twice: %+v %q", res, sb.asked)
	}
}

func copyDir(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
