package library

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

// The files magpie makes for an app that keeps its own to its user are the
// user's alone on another drive too: Juggler's servers, whose headers and
// env hold keys, and bili's key store.
func TestAppsPrivateFilesAreTheUsersAlone(t *testing.T) {
	sandbox(t)
	d := testenv.OtherDrive(t)

	t.Setenv("JUGGLER_CONFIG_DIR", d)
	ok(t)(SaveServer("", Server{Name: "fs", Transport: "stdio", Command: "npx",
		Env: map[string]string{"TOKEN": "t"}, Agents: []string{"juggler"}}))
	servers := filepath.Join(d, "mcp.json")
	if !strings.Contains(read(t, servers), "TOKEN") {
		t.Fatalf("no server in %s", read(t, servers))
	}

	testenv.OnlyMine(t, servers)
}
