package gateway

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/uncpath"
)

// onWindows has the tools judge a path as they do on Windows.
func onWindows(t *testing.T) {
	was := uncpath.GOOS
	uncpath.GOOS = "windows"
	t.Cleanup(func() { uncpath.GOOS = was })
}

// The browser opens the files it uploads as the user, on Windows even
// where magpie runs in WSL: whatever this computer is, they are judged
// before the extension has them, and as the extension reads them.
func TestBrowserUploadOnAStrangersComputer(t *testing.T) {
	fresh(t)
	s := New()
	srv := httptest.NewServer(lanGuard(s.Handler()))
	t.Cleanup(srv.Close)
	calls := make(chan map[string]any, 8)
	fakeExtension(t, srv.URL, func(_, _, tool string, args map[string]any) any {
		calls <- args
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": "Chose 1 file"}}}
	})
	browserConnected(t, s)
	h := lanGuard(s.Handler())
	call := func(args map[string]any) (string, bool) {
		t.Helper()
		m := readMCP(t, mcpPostTo(h, BrowserMCPPath, "127.0.0.1:50000", imageToolCall("browser_upload", args)))
		if m.Error != nil || len(m.Result.Content) == 0 {
			t.Fatalf("%+v", m)
		}
		return m.Result.Content[0].Text, m.Result.IsError
	}
	const far = `\\evil.example\share\x.png`
	here := filepath.Join(os.TempDir(), "x.png")
	for _, args := range []map[string]any{
		{"ref": "e1", "paths": []any{here, far}},
		{"ref": "e1", "paths": []any{far}, "Paths": []any{here}},
		{"ref": "e1", "paths": []any{[]any{far}}},
	} {
		if said, isErr := call(args); !isErr {
			t.Errorf("%v: %s", args, said)
		}
	}
	if len(calls) != 0 {
		t.Errorf("the extension was handed %v", <-calls)
	}
	if said, isErr := call(map[string]any{"ref": "e1", "paths": []any{here}}); isErr {
		t.Errorf("a file here: %s", said)
	}
}

// An address the browser is given opens a file on another computer as a
// path does: every way there is judged before the extension has it.
func TestBrowserAddressOnAStrangersComputer(t *testing.T) {
	fresh(t)
	s := New()
	srv := httptest.NewServer(lanGuard(s.Handler()))
	t.Cleanup(srv.Close)
	calls := make(chan map[string]any, 16)
	fakeExtension(t, srv.URL, func(_, _, tool string, args map[string]any) any {
		if args["url"] != nil {
			calls <- args
		}
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": "Opened"}}}
	})
	browserConnected(t, s)
	h := lanGuard(s.Handler())
	call := func(tool string, args map[string]any) (string, bool) {
		t.Helper()
		m := readMCP(t, mcpPostTo(h, BrowserMCPPath, "127.0.0.1:50000", imageToolCall(tool, args)))
		if m.Error != nil || len(m.Result.Content) == 0 {
			t.Fatalf("%+v", m)
		}
		return m.Result.Content[0].Text, m.Result.IsError
	}
	const far = "file://evil.example/share/x.html"
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"browser_navigate", map[string]any{"url": far}},
		{"browser_navigate", map[string]any{"url": []any{far}}},
		{"browser_navigate", map[string]any{"url": far, "Url": "https://example.com"}},
		{"browser_tabs", map[string]any{"action": "new", "url": far}},
		{"browser", map[string]any{"action": "navigate", "url": far}},
		{"browser", map[string]any{"action": "tab_new", "url": far}},
	} {
		if said, isErr := call(c.tool, c.args); !isErr {
			t.Errorf("%s %v: %s", c.tool, c.args, said)
		}
	}
	for len(calls) > 0 {
		t.Errorf("the extension was handed %v", <-calls)
	}
	for _, url := range []string{"https://example.com", "file:///C:/Users/me/a.html"} {
		if said, isErr := call("browser_navigate", map[string]any{"url": url}); isErr {
			t.Errorf("%s: %s", url, said)
		}
	}
	if len(calls) != 2 {
		t.Errorf("the extension was handed %d addresses, not 2", len(calls))
	}
}
