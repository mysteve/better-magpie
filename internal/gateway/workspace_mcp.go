package gateway

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/workspace"
)

const (
	WorkspaceMCPPath    = "/mcp/magpie/workspace"
	workspaceServerName = "better-workspace"
	workspaceTool       = "workspace_track"
)

// The local stdio bridge and local HTTP clients use the same permission
// checks. A browser or another router must never gain access via loopback.
func (s *Server) workspaceMCP(w http.ResponseWriter, r *http.Request) {
	if !local(r) || !loopbackHost(r.Host) || hubFromPage(r) || r.Header.Get(RouterHeader) != "" {
		http.Error(w, "Workspace is available to local agents only", http.StatusForbidden)
		return
	}
	if refuseHeld(w, r, "A restricted gateway key cannot access local work records") {
		return
	}
	serveMCP(w, r, "Better Workspace", workspaceServerName, 12<<20, workspaceMCPCall)
}

// One compact tool for clients that have opted in. Use the same property
// names to reject UI-only fields before decoding the shared command.
var workspaceProperties = func() map[string]map[string]any {
	props := map[string]map[string]any{}
	for _, k := range strings.Fields("projectId project directory taskId parentId title feature summary next sessionId eventId check evidence imageData repo branch commit mr environment version") {
		props[k] = map[string]any{"type": "string"}
	}
	props["checks"] = map[string]any{"type": "array", "items": map[string]string{"type": "string"}}
	props["template"] = map[string]any{"type": "string", "description": "task/progress: template name, merged with checks"}
	props["includeTemplates"] = map[string]any{"type": "boolean", "description": "query: request available verification templates when needed"}
	for k, words := range map[string]string{
		"op":             "query task progress verify delivery",
		"stage":          "planned analysis developing developed verifying blocked",
		"verdict":        "pending pass fail recheck skip",
		"deliveryStatus": "unknown uncommitted unpushed pushed pending merged deployed failed",
	} {
		props[k] = map[string]any{"type": "string", "enum": strings.Fields(words)}
	}
	return props
}()

func workspaceMCPCall(r *http.Request, m mcpMessage) (any, map[string]any) {
	switch m.Method {
	case "initialize":
		rememberMemoryClient(r, m)
		return map[string]any{
			"protocolVersion": mcpVersion(m),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": workspaceServerName, "title": "Better Workspace", "version": Version},
			"instructions":    "Track substantive project work at start, milestones, blockers, verification and handoff. Skip chat, unchanged work and opt-outs. Reuse taskId across sessions. Never infer test success or send secrets.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": []any{map[string]any{
			"name":        workspaceTool,
			"description": "Query by directory (auto if known), project or taskId. task starts/resumes title with optional parentId and checks. Then use taskId for progress (stage, summary, next), verify (check, verdict, evidence, optional PNG/JPEG data URL in imageData), delivery (repo, deliveryStatus). Reuse eventId on retries.",
			"inputSchema": map[string]any{"type": "object", "properties": workspaceProperties, "required": []string{"op"}, "additionalProperties": false},
		}}}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Meta      json.RawMessage `json:"_meta"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.Name != workspaceTool {
			return nil, map[string]any{"code": -32602, "message": "expected workspace_track"}
		}
		return workspaceTrack(r, p.Arguments, p.Meta), nil
	}
	return nil, map[string]any{"code": -32601, "message": "method not found"}
}

func workspaceTrack(r *http.Request, args, rawMeta json.RawMessage) any {
	var fields map[string]json.RawMessage
	var cmd workspace.Command
	if json.Unmarshal(args, &fields) != nil || json.Unmarshal(args, &cmd) != nil || cmd.Op == "" {
		return toolResult("Expected workspace arguments including op", true)
	}
	for key, raw := range fields {
		prop, ok := workspaceProperties[key]
		if !ok {
			return toolResult("Unsupported workspace field", true)
		}
		if allowed, ok := prop["enum"].([]string); ok {
			var value string
			if json.Unmarshal(raw, &value) != nil || !slices.Contains(allowed, value) {
				return toolResult("Invalid workspace "+key, true)
			}
		}
	}
	var meta struct {
		hubCallMeta
		Roots *[]string `json:"magpie/roots"`
	}
	if len(rawMeta) > 0 && json.Unmarshal(rawMeta, &meta) != nil {
		return toolResult("Invalid workspace metadata", true)
	}
	// A router's own working directory and connection are shared across
	// clients. An explicit empty roots list must never fall back to them.
	agent, dir := mailboxCallerOf(r, rawMeta)
	cmd.Assistant = agent
	if cmd.SessionID == "" {
		cmd.SessionID = boundedSession(meta.ThreadID)
		if cmd.SessionID == "" {
			cmd.SessionID = boundedSession(meta.Session)
		}
		if cmd.SessionID == "" && meta.Roots == nil {
			cmd.SessionID = boundedSession(r.Header.Get("Mcp-Session-Id"))
		}
	}
	if cmd.Directory == "" {
		if meta.Roots != nil && len(*meta.Roots) != 1 {
			dir = ""
		}
		if meta.Roots == nil && len(meta.Turn.Workspaces) != 0 {
			dir = workspaceTurnDir(meta.hubCallMeta)
		}
		cmd.Directory = dir
	}
	if raw, ok := fields["imageData"]; ok {
		var data string
		if cmd.Op != "verify" || json.Unmarshal(raw, &data) != nil {
			return toolResult("Only verify accepts a screenshot data URL", true)
		}
		id, err := workspace.SaveEvidence(data)
		if err != nil {
			return toolResult("Expected a PNG or JPEG data URL up to 8 MiB and 32 megapixels", true)
		}
		cmd.AttachmentID = id
	}
	result, err := workspace.Apply(cmd, true)
	if cmd.AttachmentID != "" && (err != nil || result.Duplicate) {
		workspace.RemoveEvidence(cmd.AttachmentID)
	}
	if err != nil {
		return toolResult(err.Error(), true)
	}
	b, _ := json.Marshal(result)
	return toolResult(string(b), false)
}

// A client's current turn identifies the project more accurately than a
// long-lived bridge's starting directory. Never guess between multiple roots.
func workspaceTurnDir(meta hubCallMeta) string {
	if len(meta.Turn.Workspaces) == 1 {
		for dir := range meta.Turn.Workspaces {
			if filepath.IsAbs(dir) {
				return dir
			}
		}
	}
	return ""
}
