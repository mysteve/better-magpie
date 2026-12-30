package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/sessions"
)

// fakeGeminiNpm is Gemini CLI installed by a fake npm in a temporary
// prefix, its link on PATH: npm records what it was asked and prints
// out; with ok it removes the link, else it fails. Nothing real is run.
func fakeGeminiNpm(t *testing.T, ok bool, out string) (prefix, ran string) {
	t.Helper()
	tmp, _ := filepath.EvalSymlinks(t.TempDir())
	prefix, ran = filepath.Join(tmp, "node"), filepath.Join(tmp, "ran")
	bin := filepath.Join(prefix, "bin", "gemini")
	js := filepath.Join(prefix, "lib/node_modules/@google/gemini-cli/bundle/gemini.js")
	end := "rm -f '" + bin + "'\n"
	if !ok {
		end = "exit 1\n"
	}
	for p, body := range map[string]string{
		js:                                  "#!/bin/sh\necho 0.60.0\n",
		filepath.Join(prefix, "bin", "npm"): "#!/bin/sh\necho \"$@\" > '" + ran + "'\nprintf '%s\\n' '" + out + "'\n" + end,
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../lib/node_modules/@google/gemini-cli/bundle/gemini.js", bin); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(prefix, "bin")+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
	agent.Rescan()
	t.Cleanup(agent.Rescan)
	return prefix, ran
}

// POST /api/agents/uninstall/{id}: refused to a page served to another
// computer; from the app it runs the manager's uninstall, moves the
// agent's sessions to the trash only when asked, and a failed run answers
// with what the command printed.
func TestAgentUninstallRoute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a shell script as npm")
	}
	sandboxHome(t)
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	post := func(h http.Handler, body string) (*httptest.ResponseRecorder, map[string]any) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/agents/uninstall/gemini", strings.NewReader(body)))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec, out
	}

	_, ran := fakeGeminiNpm(t, true, "removed 1 package")
	if rec, _ := post(webPageHandler(t, webHost{}, nil), `{"sessions":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("from a browser: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("npm ran for a browser")
	}

	prefix, ran := fakeGeminiNpm(t, true, "removed 1 package")
	rec, out := post(Handler(nil, nil), `{"sessions":false}`)
	if rec.Code != 200 || out["command"] != "npm uninstall -g --prefix "+prefix+" @google/gemini-cli" || out["output"] != "removed 1 package" {
		t.Fatalf("uninstall: %d %s", rec.Code, rec.Body)
	}
	if _, asked := out["trashed"]; asked {
		t.Errorf("sessions trashed unasked: %s", rec.Body)
	}
	if b, _ := os.ReadFile(ran); strings.TrimSpace(string(b)) != "uninstall -g --prefix "+prefix+" @google/gemini-cli" {
		t.Errorf("npm was asked %q", b)
	}

	fakeGeminiNpm(t, true, "removed 1 package")
	if rec, out := post(Handler(nil, nil), `{"sessions":true}`); rec.Code != 200 || out["trashed"] == nil {
		t.Fatalf("with its sessions: %d %s", rec.Code, rec.Body)
	}

	fakeGeminiNpm(t, false, "npm ERR! code EACCES")
	rec, out = post(Handler(nil, nil), `{"sessions":true}`)
	if rec.Code != http.StatusBadRequest || out["code"] != "uninstall_failed" || out["output"] != "npm ERR! code EACCES" || out["trashed"] != nil {
		t.Fatalf("failed: %d %s", rec.Code, rec.Body)
	}
}
