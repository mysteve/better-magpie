package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"time"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/workspace"
)

type WorkspaceStep struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type WorkspaceProbe struct {
	OK        bool            `json:"ok"`
	Steps     []WorkspaceStep `json:"steps"`
	CheckedAt string          `json:"checkedAt"`
}

// CheckWorkspace exercises the local HTTP handler and on-disk state machine.
// Only these fixed requests can reach the temporary store.
func CheckWorkspace(ctx context.Context) WorkspaceProbe {
	p := WorkspaceProbe{CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	step := func(name string, ok bool, detail string) bool {
		p.Steps = append(p.Steps, WorkspaceStep{name, ok, detail})
		return ok
	}
	dir, err := appdir.MkdirTemp("", "workspace-probe-")
	if err != nil {
		step("隔离目录", false, err.Error())
		return p
	}
	defer os.RemoveAll(dir)
	track := workspace.IsolatedAgent(dir)
	sid := ""
	call := func(method string, params any, out any) bool {
		data, err := json.Marshal(map[string]any{"id": 1, "jsonrpc": "2.0", "method": method, "params": params})
		if err != nil {
			return false
		}
		r := httptest.NewRequestWithContext(ctx, "POST", "http://127.0.0.1"+WorkspaceMCPPath, bytes.NewReader(data))
		r.RemoteAddr = "127.0.0.1:12345"
		r.Header.Set("Content-Type", "application/json")
		if sid != "" {
			r.Header.Set("Mcp-Session-Id", sid)
		}
		w := httptest.NewRecorder()
		serveWorkspace(w, r, track)
		if method == "initialize" {
			sid = w.Header().Get("Mcp-Session-Id")
		}
		var reply mcpMessage
		return w.Code == 200 && json.Unmarshal(w.Body.Bytes(), &reply) == nil && len(reply.Error) == 0 && json.Unmarshal(reply.Result, out) == nil
	}
	var init struct {
		ServerInfo      struct{ Name string }
		ProtocolVersion string
	}
	if !step("MCP 协议初始化", call("initialize", map[string]string{"protocolVersion": mcpVersions[0]}, &init) && sid != "" && init.ServerInfo.Name == workspaceServerName && init.ProtocolVersion == mcpVersions[0], workspaceServerName+" · "+init.ProtocolVersion) {
		return p
	}
	var list struct {
		Tools []struct {
			Name        string
			InputSchema struct{ Properties map[string]json.RawMessage }
		}
	}
	if !step("工具列表与低 Token Schema", call("tools/list", struct{}{}, &list) && len(list.Tools) == 1 && list.Tools[0].Name == workspaceTool && list.Tools[0].InputSchema.Properties["at"] != nil, workspaceTool+" · at") {
		return p
	}
	invoke := func(c workspace.Command) workspace.Result {
		var result workspace.Result
		var text struct {
			IsError bool
			Content []struct{ Text string }
		}
		if call("tools/call", map[string]any{"name": workspaceTool, "arguments": c}, &text) && !text.IsError && len(text.Content) == 1 && json.Unmarshal([]byte(text.Content[0].Text), &result) == nil {
			return result
		}
		return workspace.Result{}
	}
	if !step("查询工作区", len(invoke(workspace.Command{Op: "query", Directory: dir, IncludeTemplates: true}).Templates) > 0, "query · includeTemplates") {
		return p
	}
	task := workspace.Command{Op: "task", Title: "probe", Directory: dir, EventID: "probe"}
	one, two := invoke(task), invoke(task)
	got := invoke(workspace.Command{Op: "query", Directory: dir})
	p.OK = step("隔离写入与重复事件去重", one.TaskID != "" && !one.Duplicate && two.TaskID == one.TaskID && two.Duplicate && len(got.Tasks) == 1 && got.Tasks[0].ID == one.TaskID && got.Templates == nil, "同一 eventId 写入两次，检查任务数和 duplicate")
	return p
}
