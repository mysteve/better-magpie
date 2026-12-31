package library

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/workspace"
)

func TestWorkspaceMCPInLibrary(t *testing.T) {
	h := hubSandbox(t)
	write(t, filepath.Join(h, ".claude.json"), `{"mcpServers":{}}`)
	srv := httptest.NewServer(gateway.New().Handler())
	defer srv.Close()
	t.Setenv("MAGPIE_GATEWAY", srv.URL)
	was := selfExe
	selfExe = func() (string, error) { return stableMagpie, nil }
	t.Cleanup(func() { selfExe = was })

	const name = "better-workspace"
	const tool = "workspace_track"
	list, err := MarketServers("")
	if err != nil || !slices.ContainsFunc(list, func(m MarketServer) bool { return m.ID == name && m.OptIn }) {
		t.Fatalf("missing opt-in server: %v", err)
	}
	ok(t)(InstallServer(name, nil, []string{"claude"}))
	ok(t)(SetMCPHub(true))
	l, err := load()
	if err != nil {
		t.Fatal(err)
	}
	s := l.server(name)
	if s == nil || strings.Join(s.Agents, ",") != "claude" || strings.Join(s.Args, " ") != "mcp workspace" || !wantsCaller(s, tool) || !hereOnly(s) {
		t.Fatalf("installed as %+v", s)
	}
	if _, pooled := specOf(s); pooled {
		t.Fatal("a pooled process would attach the router's directory")
	}
	hub := theHub{}
	for _, v := range []gateway.HubVisitor{{Away: true, Key: "remote", Memory: true}, {Held: true}} {
		ctx := gateway.WithHubVisitor(t.Context(), v)
		if len(hub.Tools(ctx, "claude")) != 0 {
			t.Fatal("restricted visitor saw workspace")
		}
		if _, err := hub.Call(ctx, "claude", name, tool, json.RawMessage(`{"op":"query"}`)); err == nil {
			t.Fatal("restricted visitor called workspace")
		}
	}
	ts := hub.Tools(t.Context(), "claude")
	if len(ts) != 1 || !ts[0].Workspace || ts[0].Tool != tool || !ts[0].Roots {
		t.Fatalf("unexpected tools: %v", hubNames(ts))
	}
	caller := gateway.HubCaller{Roots: []string{"file:///work/export"}, Client: "codex-mcp-client", Session: "demo-thread"}
	ctx := gateway.WithHubCaller(t.Context(), caller)
	res, err := hub.Call(ctx, "claude", name, tool, json.RawMessage(`{"op":"task","title":"Export","stage":"analysis"}`))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("router via stdio: %s", hubText(t, res))
	state, err := workspace.Snapshot()
	if err != nil || len(state.Projects) != 1 || state.Projects[0].Name != "export" || len(state.Records) != 1 || state.Records[0].Assistant != "codex" || state.Records[0].SessionID != "demo-thread" {
		t.Fatalf("wrong workspace or caller: %+v %v", state, err)
	}
}

func TestWorkspaceDistribution(t *testing.T) {
	h := hubSandbox(t)
	write(t, filepath.Join(h, ".claude.json"), `{"mcpServers":{}}`)
	write(t, filepath.Join(h, ".codex", "config.toml"), "")
	was := selfExe
	selfExe = func() (string, error) { return stableMagpie, nil }
	t.Cleanup(func() { selfExe = was })
	if err := SetupWorkspaceMCP(WorkspaceSetup{Agents: []string{"codex"}}); err != nil {
		t.Fatal(err)
	}
	direct, err := ReadWorkspaceMCP(true)
	if err != nil || direct.HubEnabled || direct.InstructionApplied || !slices.ContainsFunc(direct.Agents, func(a WorkspaceAgent) bool { return a.ID == "codex" && a.MCPConnected }) {
		t.Fatal(direct, err)
	}
	old := "personal rules"
	ok(t)(SaveInstructions(InstructionsChange{Shared: &old, Agents: []string{"codex"}}))
	req := WorkspaceSetup{Agents: []string{"claude", "claude"}, ApplyInstructions: true, EnableHub: true}
	if err := SetupWorkspaceMCP(req); err != nil {
		t.Fatal(err)
	}
	write(t, setPath(workspaceName), "keep\n"+guideBegin+"\nold\n"+guideEnd+"\nkeep too")
	for range 2 {
		if err := SetupWorkspaceMCP(req); err != nil {
			t.Fatal(err)
		}
	}
	status, err := ReadWorkspaceMCP(true)
	if err != nil || !status.InstructionApplied || !status.HubEnabled || status.StdioCommand != stableMagpie {
		t.Fatal(status, err)
	}
	found := false
	for _, a := range status.Agents {
		if a.ID == "claude" {
			found = true
		}
		if a.MCPConnected != (a.ID == "claude") || a.InstructionSynced != (a.ID == "claude") {
			t.Errorf("unexpected distribution: %+v", a)
		}
	}
	if !found || setText(setPath(workspaceName)) != "keep\n"+workspaceGuide+"\nkeep too" || setText(setPath(defaultSet)) != old {
		t.Fatal(status, setText(setPath(workspaceName)))
	}
	if err := SetupWorkspaceMCP(WorkspaceSetup{Agents: []string{"missing"}}); err == nil {
		t.Fatal("accepted missing agent")
	}
	l, err := load()
	if err != nil || !slices.Equal(l.server(workspaceName).Agents, []string{"claude"}) {
		t.Fatal(l, err)
	}
}
