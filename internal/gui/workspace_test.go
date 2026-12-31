package gui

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

	"github.com/yetone/magpie/internal/testenv"
	"github.com/yetone/magpie/internal/workspace"
)

func TestWorkspaceRoutes(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	mux := http.NewServeMux()
	workspaceRoutes(mux)
	request := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/api/workspace"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w
	}
	post := func(body map[string]string, status int) workspace.Result {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := request("POST", "", string(b), status)
		var result workspace.Result
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	current := func() workspace.State {
		t.Helper()
		w := request("GET", "", "", http.StatusOK)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable workspace state")
		}
		var s workspace.State
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, body := range []string{
		"{\"op\":\"project\",\"project\":\"demo\",\"source\":\"mcp\"}",
		"{\"op\":\"project\",\"project\":\"demo\",\"unknown\":true}",
		"{\"op\":\"project\",\"project\":\"demo\"} {}",
		"{\"op\":\"project\",\"project\":\"demo\",\"attachmentId\":\"other.png\"}",
		"{\"op\":\"project\",\"project\":\"demo\",\"imageData\":\"private.png\"}",
	} {
		request("POST", "", body, http.StatusBadRequest)
	}
	if s := current(); len(s.Projects) != 0 || len(s.Tasks) != 0 {
		t.Fatal(s)
	}
	created := post(map[string]string{"op": "task", "project": "Example", "title": "Render", "stage": "developed"}, http.StatusOK)
	if created.ProjectID == "" || created.TaskID == "" || created.Stage != "developed" {
		t.Fatal(created)
	}
	cmd := map[string]string{"op": "verify", "check": "render", "taskId": created.TaskID, "eventId": "screenshot-1", "verdict": "pass", "imageData": "data:image/png;base64,dGVzdA=="}
	post(cmd, http.StatusBadRequest)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	cmd["imageData"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(img.Bytes())
	if got := post(cmd, http.StatusOK); got.Stage != "completed" || got.Duplicate {
		t.Fatal(got)
	}
	if retry := post(cmd, http.StatusOK); !retry.Duplicate {
		t.Fatal(retry)
	}
	cmd["taskId"] = "missing"
	post(cmd, http.StatusBadRequest)
	s := current()
	if len(s.Tasks) != 1 || len(s.Records) != 2 || len(s.Tasks[0].Checks) != 1 || s.Records[1].Source != "manual" {
		t.Fatal(s)
	}
	id := s.Records[1].AttachmentID
	if id == "" || s.Tasks[0].Checks[0].AttachmentID != id {
		t.Fatal(s.Records)
	}
	files, err := os.ReadDir(filepath.Join(workspace.WorkDir(), "evidence"))
	if err != nil || len(files) != 1 || files[0].Name() != id {
		t.Fatal("unreferenced image", files, err)
	}
	w := request("GET", "/evidence/"+id, "", http.StatusOK)
	if !bytes.Equal(w.Body.Bytes(), img.Bytes()) || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("invalid evidence response", w.Header())
	}
	before, err := os.ReadFile(filepath.Join(workspace.WorkDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var probe struct {
		OK        bool
		Steps     []struct{ OK bool }
		CheckedAt string
	}
	w = request("POST", "/mcp-selftest", "", 200)
	if json.Unmarshal(w.Body.Bytes(), &probe) != nil || !probe.OK || len(probe.Steps) < 3 || probe.CheckedAt == "" {
		t.Fatal(w.Body)
	}
	after, err := os.ReadFile(filepath.Join(workspace.WorkDir(), "state.json"))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("selftest changed workspace")
	}
	var status struct {
		Enabled, HubEnabled, InstructionApplied                    bool
		ServerName, HTTPEndpoint, StdioCommand, InstructionSnippet string
		StdioArgs                                                  []string
	}
	w = request("GET", "/mcp-status", "", 200)
	if json.Unmarshal(w.Body.Bytes(), &status) != nil || !status.Enabled || status.ServerName != "better-workspace" || !strings.HasSuffix(status.HTTPEndpoint, "/mcp/magpie/workspace") || strings.Join(status.StdioArgs, " ") != "mcp workspace" || status.StdioCommand == "" || status.InstructionApplied {
		t.Fatal(w.Body)
	}
	request("POST", "/mcp-setup", `{"enableHub":true}`, 400)
	for range 2 {
		w = request("POST", "/mcp-setup", `{"agents":[],"enableHub":true,"applyInstructions":true}`, 200)
		if json.Unmarshal(w.Body.Bytes(), &status) != nil || !status.HubEnabled || !status.InstructionApplied || !strings.Contains(status.InstructionSnippet, "workspace_track") {
			t.Fatal(w.Body)
		}
	}
	request("POST", "/sync", `{"runner":{}}`, 400)
	request("POST", "/sync", `null`, 400)
	post(map[string]string{"op": "delivery", "taskId": created.TaskID, "repo": "demo", "deliveryStatus": "pending"}, 200)
	w = request("POST", "/sync", `{"projectId":"`+created.ProjectID+`","taskId":"`+created.TaskID+`"}`, 200)
	var report workspace.SyncReport
	if json.Unmarshal(w.Body.Bytes(), &report) != nil || report.Synced != 1 || report.Updated != 0 || len(report.Warnings) != 1 || report.SyncedAt == "" || current().Deliveries[0].Status != "pending" {
		t.Fatal(w.Body)
	}
	request("GET", "/evidence/state.json", "", http.StatusNotFound)
	request("GET", "/evidence/..%2fstate.json", "", http.StatusNotFound)
}
