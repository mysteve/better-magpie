package gateway

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/testenv"
)

func startFakeClaudeBridge(t *testing.T, script string) (*Server, *httptest.Server, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a shell script stands in for Claude Code")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("the script makes its MCP calls with curl")
	}
	fresh(t)
	home := os.Getenv("HOME")
	_ = os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	_ = os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"sf@example.com","accountUuid":"u-sf"}}`), 0o600)
	_ = os.WriteFile(filepath.Join(home, ".claude", ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"tok-sf","expiresAt":9999999999999}}`), 0o600)
	dir := t.TempDir()
	testenv.Program(t, filepath.Join(dir, "claude"), script)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	runsEndWithTest(t, dir)
	provider.ForgetAccounts()
	t.Cleanup(provider.ForgetAccounts)

	s := New()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(s.subscription.abortAll)
	t.Setenv("MAGPIE_ADDR", srv.Listener.Addr().String())
	return s, srv, dir
}
