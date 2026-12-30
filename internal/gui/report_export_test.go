package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceReportDownload(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := filepath.Join(home, "Downloads")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if downloads() != dir {
		t.Fatalf("downloads directory outside sandbox: %s", downloads())
	}
	mux := http.NewServeMux()
	workspaceReportRoutes(mux)
	save := func(name, data string, length int64) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/workspace/report?name="+url.QueryEscape(name), strings.NewReader(data))
		if length > 0 {
			req.ContentLength = length
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	const base = "better-workspace-2026-01-01-2026-12-30"
	for _, name := range []string{"../" + base + ".md", base + ".zip.exe", "test.md", base + ".md/../x.md", base + ".doc", base + ".MD", "better-workspace-2026-02-31-2026-03-12.md", "better-workspace-2026-02-01-2026-01-01.md"} {
		if got := save(name, "# Report", 0); got.Code == 200 {
			t.Errorf("accepted %q", name)
		}
	}
	if save(base+".md", "", 0).Code == 200 || save(base+".docx", "invalid", 0).Code == 200 ||
		save(base+".zip", "PK\x03\x04", workspaceReportLimit+1).Code == 200 {
		t.Fatal("accepted an empty, invalid or oversized report")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("rejected export left files: %v %v", files, err)
	}
	for i, ext := range []string{".md", ".md", ".docx", ".zip"} {
		body := "PK\x03\x04test"
		name := base + ext
		if ext == ".md" {
			body = "# 汇报"
		}
		if i == 1 {
			name = base + "-2.md"
			body = "# Another report"
		}
		rec := save(base+ext, body, 0)
		var out struct{ Path string }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || filepath.Base(out.Path) != name {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != body {
			t.Fatalf("wrong bytes saved for %s: %q %v", name, got, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(dir, base+".md")); err != nil || string(got) != "# 汇报" {
		t.Fatal("first report was replaced")
	}
}
