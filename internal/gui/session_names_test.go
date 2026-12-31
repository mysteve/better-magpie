package gui

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/sessions"
)

// The Routing page names a Claude Code session by the title in its own
// file, as the Sessions page does, not by its UUID (#1293). A session with
// no file here, or another agent's id, gets no name.
func TestSessionTitlesNameOtherAgents(t *testing.T) {
	sandboxHome(t)
	claude := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Cleanup(sessions.Reset)
	sessions.Reset()
	const id = "578bd3d1-834b-43fb-b40c-ed9d17ad7731"
	dir := filepath.Join(claude, "projects", "-work-app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		`{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":"把路由页的会话名显示出来"},"uuid":"u1","timestamp":"2026-10-08T10:00:01.000Z","cwd":"/work/app","sessionId":"` + id + `"}`,
		`{"parentUuid":"u1","isSidechain":false,"message":{"model":"claude-opus-5-5","id":"msg_1","type":"message","role":"assistant","content":[{"type":"text","text":"好"}],"usage":{"input_tokens":10,"output_tokens":5}},"requestId":"req_1","type":"assistant","uuid":"a1","timestamp":"2026-10-08T10:00:05.000Z","cwd":"/work/app","sessionId":"` + id + `"}`,
		`{"type":"ai-title","aiTitle":"路由会话名","sessionId":"` + id + `"}`,
	}
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	traceRoutes(mux)
	body := `{"ids":[],"routeIds":[],"sessions":["claude:` + id + `","claude:00000000-0000-0000-0000-000000000000","pi:` + id + `"]}`
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/gateway/session-titles", strings.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out struct {
		Titles map[string]string `json:"titles"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"claude:" + id: "路由会话名"}
	if len(out.Titles) != len(want) || out.Titles["claude:"+id] != want["claude:"+id] {
		t.Fatalf("titles = %v, want %v (body %s)", out.Titles, want, w.Body)
	}
}

// Orca's name is the one the user sees for a Codex chat it runs: both the
// name-only API and Routing's grouped refresh put a name the user gave in
// Orca before Codex's own thread name, and give one Orca made to a thread
// Codex never named. A thread Codex names keeps that name over one Orca
// made.
func TestSessionTitlesPreferOrcaForCodex(t *testing.T) {
	sandboxHome(t)
	codex := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", codex)
	t.Cleanup(sessions.Reset)
	sessions.Reset()
	const id, bare, both = "019b0001-aaaa-7bbb-8ccc-000000000003", "019b0001-aaaa-7bbb-8ccc-000000000004", "019b0001-aaaa-7bbb-8ccc-000000000005"
	index := `{"id":"` + id + `","thread_name":"Codex 自己的名字","updated_at":"2026-11-04T10:01:00Z"}` + "\n" +
		`{"id":"` + both + `","thread_name":"Codex 给的名字","updated_at":"2026-11-04T10:01:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(codex, "session_index.jsonl"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	path := sessions.OrcaTitleDBPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE agent_session_records (
			session_id TEXT PRIMARY KEY,
			record_json TEXT NOT NULL,
			adopted_native_id TEXT GENERATED ALWAYS AS (
				CASE WHEN json_valid(record_json) THEN COALESCE(
					json_extract(record_json,'$.providerHandleChain[#-1].handle.nativeId'),
					json_extract(record_json,'$.providerHandleChain[#-1].handle.sessionId'),
					json_extract(record_json,'$.providerHandleChain[#-1].handle.threadId')) END
			) VIRTUAL
		)`,
		`INSERT INTO agent_session_records (session_id, record_json) VALUES ('orca-1', '{"provider":"codex","providerHandleChain":[{"handle":{"transport":"codex-app-server","agent":"codex","nativeId":"` + id + `"}}],"conversationName":"在 Orca 里改的名字","conversationNameSource":"user","updatedAt":200}')`,
		`INSERT INTO agent_session_records (session_id, record_json) VALUES ('orca-2', '{"provider":"codex","providerHandleChain":[{"handle":{"transport":"codex-app-server","agent":"codex","nativeId":"` + bare + `"}}],"conversationName":"Orca 起的名字","updatedAt":200}')`,
		`INSERT INTO agent_session_records (session_id, record_json) VALUES ('orca-3', '{"provider":"codex","providerHandleChain":[{"handle":{"provider":"codex","threadId":"` + both + `"}}],"conversationName":"Orca 也起的名字","updatedAt":200}')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	traceRoutes(mux)
	ask := func(body string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/gateway/session-titles", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{id: "在 Orca 里改的名字", bare: "Orca 起的名字", both: "Codex 给的名字"}
	ids := `["` + id + `","` + bare + `","` + both + `"]`
	var legacy map[string]string
	ask(`{"ids":`+ids+`}`, &legacy)
	for k, w := range want {
		if legacy[k] != w {
			t.Errorf("name-only API: %s = %q, want %q", k, legacy[k], w)
		}
	}
	var grouped struct {
		Names map[string]string `json:"names"`
	}
	ask(`{"ids":`+ids+`,"groups":true,"routeIds":[]}`, &grouped)
	for k, w := range want {
		if grouped.Names[k] != w {
			t.Errorf("grouped API: %s = %q, want %q", k, grouped.Names[k], w)
		}
	}
}
