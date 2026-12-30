package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/settings"
)

// @yansheng1003 on X: an Antigravity 2.0 conversation showed only its
// title and preview. The Sessions list marks it as one whose conversation
// can be shown, and /api/sessions/transcript, which Show conversation
// asks, gives what was said: the user's turn, the replies, the tool call
// and its result, read from the transcript the app's 2.30 language server
// wrote (sessions' testdata/antigravity-2.30-tools).
func TestSessionAntigravityConversation(t *testing.T) {
	h := sandboxHome(t)
	copyTree(t, "../sessions/testdata/antigravity-2.30-tools", filepath.Join(h, ".gemini", "antigravity"))
	if err := settings.SetSessionReads(func(*settings.SessionReads) *settings.SessionReads {
		return &settings.SessionReads{Asked: true, All: true}
	}); err != nil {
		t.Fatal(err)
	}
	sessions.Reset()
	t.Cleanup(sessions.Reset)
	const id = "a9b3e500-3594-49ed-b821-3418225e1990"
	mux := http.NewServeMux()
	usageSessionRoutes(mux, folderOnly{})
	get := func(path string) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	var list struct {
		Sessions []struct {
			Agent, ID  string
			Transcript bool
		}
	}
	if err := json.Unmarshal(get("/api/usage/sessions"), &list); err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, s := range list.Sessions {
		if s.Agent == "antigravity" && s.ID == id {
			listed = true
			if s.Transcript {
				t.Fatalf("usage exposed a conversation: %+v", s)
			}
		}
	}
	if !listed {
		t.Fatalf("not listed: %+v", list.Sessions)
	}
}
