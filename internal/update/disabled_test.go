package update

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUpdateDisabled(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	for _, name := range []string{"MAGPIE_UPDATE_FEED", "MAGPIE_NOTES_FEED", "MAGPIE_UPDATE_HOOK"} {
		t.Setenv(name, server.URL)
	}
	ctx := WithMirror(t.Context(), server.URL)
	if Feed() != "" || Site != "" || NotesFeed() != "" || ReleasePage("1.0.0") != "" || Source() != "" || Mirror(ctx) != "" || UpdateHook().On() || fallsBack(ctx) || githubOnly() {
		t.Fatal("a release source is still active")
	}
	check := func(err error) {
		t.Helper()
		if !errors.Is(err, ErrDisabled) {
			t.Fatalf("expected ErrDisabled, got %v", err)
		}
	}
	_, err := Latest(ctx)
	check(err)
	_, err = LatestIn(ctx, "zh")
	check(err)
	_, err = LatestStable(ctx)
	check(err)
	_, err = LatestEvery(ctx, "en")
	check(err)
	_, err = NotesBetween(ctx, "1.0.0", "2.0.0", "en")
	check(err)
	_, err = NotesBack(ctx, "1.0.0", 10, "en")
	check(err)
	if _, show := ShowNotes("1.0.0", "2.0.0", true); show {
		t.Fatal("showed release notes")
	}
	hook := Hook{URL: server.URL}
	check(CallHook(ctx, hook, "2.0.0", "1.0.0"))
	if FireHook(hook, "2.0.0", "1.0.0", true) {
		t.Fatal("fired webhook")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "better-workspace.exe")
	staged := filepath.Join(dir, "payload")
	for _, path := range []string{exe, staged} {
		if err := os.WriteFile(path, []byte(path), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := Asset{URL: server.URL, SHA256: strings.Repeat("0", 64)}
	rel := &Release{Version: "2.0.0", Assets: map[string]Asset{BinaryAsset(): a, AppAsset(): a}}
	check(download(ctx, a, staged))
	_, err = Stage(ctx, rel, dir)
	check(err)
	_, err = StageBinary(ctx, rel)
	check(err)
	check(ReplaceBinary(ctx, rel))
	check(InstallBinary(staged, exe))
	check(Install(staged, exe))
	_, err = PushedRelease(PushMeta{}, "1.0.0", BinaryAsset())
	check(err)
	_, err = ReceivePushed(strings.NewReader("payload"), rel, BinaryAsset())
	check(err)
	_, _, err = ForPush(ctx, rel, BinaryAsset())
	check(err)
	for _, path := range []string{exe, staged} {
		if b, err := os.ReadFile(path); err != nil || string(b) != path {
			t.Fatal("update touched local files")
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("unexpected update requests: %d", hits.Load())
	}
	if p, err := Executable(); err != nil || p == "" {
		t.Fatalf("executable lookup failed: %v", err)
	}
}
