package gateway

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/workspace"
)

// Use a real loopback connection so the gateway's route, session negotiation,
// JSON-RPC framing and persisted workspace are exercised together.
func TestWorkspaceMCPLifecycle(t *testing.T) {
	fresh(t)
	s := httptest.NewServer(lanGuard(New().Handler()))
	defer s.Close()
	const path = "/mcp/magpie/workspace"
	sid := ""
	request := func(method, params string) mcpReply {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"` + method + `","params":` + params + `}`
		req, err := http.NewRequest(http.MethodPost, s.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if sid != "" {
			req.Header.Set("Mcp-Session-Id", sid)
		}
		resp, err := s.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if method == "initialize" {
			sid = resp.Header.Get("Mcp-Session-Id")
		}
		var m mcpReply
		if err := json.NewDecoder(resp.Body).Decode(&m); err != nil || resp.StatusCode != http.StatusOK || m.Error != nil {
			t.Fatalf("%s: HTTP %d, %v, %v", method, resp.StatusCode, err, m.Error)
		}
		return m
	}
	init := request("initialize", `{"protocolVersion":"2025-06-18","clientInfo":{"name":"codex-mcp-client","version":"1"}}`)
	if init.Result.ServerInfo.Name != "better-workspace" || sid == "" {
		t.Fatalf("initialize: %+v, session=%q", init, sid)
	}
	tools := request("tools/list", "{}").Result.Tools
	if len(tools) != 1 || tools[0].Name != "workspace_track" {
		t.Fatalf("tools: %+v", tools)
	}
	t.Logf("%s%s initialize %s tools/list %s", s.URL, path, init.Result.ServerInfo.Name, tools[0].Name)
	dir := t.TempDir()
	meta, _ := json.Marshal(map[string]any{"threadId": "thread-test", HubRootsMeta: []string{fileURI(dir)}})
	call := func(args string) workspace.Result {
		t.Helper()
		p := `{"name":"workspace_track","arguments":` + args + `,"_meta":` + string(meta) + `}`
		m := request("tools/call", p)
		var reply workspace.Result
		if len(m.Result.Content) != 1 || m.Result.IsError || json.Unmarshal([]byte(m.Result.Content[0].Text), &reply) != nil {
			t.Fatalf("call %s: %+v", args, m.Result.Content)
		}
		t.Logf("%s => %s", args, m.Result.Content[0].Text)
		return reply
	}
	if _, err := workspace.Apply(workspace.Command{Op: "settings", Settings: &workspace.Settings{Enabled: true, Templates: map[string][]string{"Export": {"csv"}}}}, false); err != nil {
		t.Fatal(err)
	}
	if got := call(`{"op":"query","includeTemplates":true}`); len(got.Templates["Export"]) != 1 {
		t.Fatalf("missing template: %+v", got)
	}
	task := call(`{"op":"task","title":"Verify export","stage":"developing","template":"Export"}`)
	if task.TaskID == "" || task.ProjectID == "" {
		t.Fatalf("missing IDs: %+v", task)
	}
	id := `"taskId":"` + task.TaskID + `"`
	delta := `{"op":"progress",` + id + `,"stage":"developed","summary":"Export ready","template":"Export","checks":["CSV"],"eventId":"export-1"}`
	if call(delta).Stage != "developed" || !call(delta).Duplicate {
		t.Fatal("progress must be idempotent and still awaiting verification")
	}
	if call(`{"op":"verify",`+id+`,"check":"csv","verdict":"pass","evidence":"Exported 3 rows"}`).Stage != "completed" {
		t.Fatal("verification did not finish the task")
	}
	call(`{"op":"delivery",` + id + `,"repo":"demo","branch":"feat/export","deliveryStatus":"unpushed"}`)
	q := call(`{"op":"query",` + id + `}`)
	if q.Templates != nil || len(q.Tasks) != 1 || q.Tasks[0].Stage != "completed" || q.Tasks[0].ID != task.TaskID || len(q.Tasks[0].Checks) != 1 {
		t.Fatalf("scope: %+v", q)
	}
	state, err := workspace.Snapshot()
	if err != nil || len(state.Projects) != 1 || len(state.Deliveries) != 1 || len(state.Records) != 4 {
		t.Fatalf("state: %+v, %v", state, err)
	}
	for _, r := range state.Records {
		if r.Source != "mcp" || r.Assistant != "codex" || r.SessionID != "thread-test" || r.At == "" {
			t.Fatalf("record: %+v", r)
		}
	}
}

func TestWorkspaceMCPEvidence(t *testing.T) {
	fresh(t)
	h := lanGuard(New().Handler())
	dir := t.TempDir()
	call := func(args map[string]any, fail bool) workspace.Result {
		t.Helper()
		arg, _ := json.Marshal(args)
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"workspace_track","arguments":` + string(arg) + `}}`
		m := readMCP(t, mcpPostTo(h, WorkspaceMCPPath, "127.0.0.1:50000", body, MemoryCwdHeader, dir, MemoryClientHeader, "codex"))
		var result workspace.Result
		if m.Error != nil || m.Result.IsError != fail || len(m.Result.Content) != 1 || (!fail && json.Unmarshal([]byte(m.Result.Content[0].Text), &result) != nil) {
			t.Fatalf("unexpected tool result %+v", m)
		}
		return result
	}
	task := call(map[string]any{"op": "task", "title": "Screenshot", "stage": "developed", "checks": []string{"preview"}}, false)
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"op": "verify", "taskId": task.TaskID, "check": "preview", "verdict": "pass", "evidence": "Preview rendered", "eventId": "pic", "attachmentId": "untrusted.png"}
	call(args, true)
	delete(args, "attachmentId")
	args["imageData"] = "file:///tmp/invalid.png"
	call(args, true)
	args["imageData"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(pic.Bytes())
	if call(args, false).Stage != "completed" || !call(args, false).Duplicate {
		t.Fatal("screenshot missing or duplicate verification")
	}
	args["taskId"] = "unknown"
	call(args, true)
	entries, err := os.ReadDir(filepath.Join(workspace.WorkDir(), "evidence"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("unreferenced screenshots: %v %v", entries, err)
	}
	s, err := workspace.Snapshot()
	if err != nil || len(s.Records) != 2 || s.Records[1].AttachmentID != entries[0].Name() {
		t.Fatalf("missing screenshot in history: %+v %v", s.Records, err)
	}
}

func TestWorkspaceMCPRefusals(t *testing.T) {
	fresh(t)
	h := lanGuard(New().Handler())
	const path = "/mcp/magpie/workspace"
	const local = "127.0.0.1:50000"
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	keys, secrets := newCaller(t, "Narrow")
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: []string{"relay/m1"}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		addr string
		hdr  []string
	}{
		{"192.0.2.7:4000", nil},
		{local, []string{"Origin", "http://127.0.0.1:3425"}},
		{local, []string{"X-Forwarded-For", "192.0.2.7"}},
		{local, []string{RouterHeader, "relay"}},
		{local, []string{"Authorization", "Bearer " + secrets[0]}},
	} {
		if w := mcpPostTo(h, path, c.addr, list, c.hdr...); w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401 or 403", c.addr, w.Code)
		}
	}
	for _, args := range []string{
		`{"op":"query"}`, `{"op":"task","title":"No directory"}`, `{"op":"settings","settings":{"enabled":true}}`,
		`{"op":"task","title":"X","directory":"/a","planDate":"2027-01-01"}`,
		`{"op":"task","title":"X","directory":"/a","assistant":"spoof"}`,
		`{"op":"task","title":"X","directory":"/a","stage":"completed"}`,
	} {
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"workspace_track","arguments":` + args + `}}`
		m := readMCP(t, mcpPostTo(h, path, local, body))
		if m.Error == nil && !m.Result.IsError {
			t.Errorf("accepted %s", args)
		}
	}
	state, err := workspace.Snapshot()
	if err != nil || len(state.Records) != 0 || len(state.Projects) != 0 {
		t.Fatalf("refused calls changed state: %+v %v", state, err)
	}
}
