package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
)

func TestUpdateDisabled(t *testing.T) {
	sandboxHome(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Error(w, "unexpected update", http.StatusBadRequest)
	}))
	defer srv.Close()
	for _, name := range []string{"MAGPIE_UPDATE_FEED", "MAGPIE_NOTES_FEED", "MAGPIE_UPDATE_HOOK"} {
		t.Setenv(name, srv.URL)
	}
	s := settings.Load()
	s.UpdateMirror = "https://old-mirror.example/"
	s.UpdateSource = settings.UpdateSourceGitHub
	s.UpdateHook = srv.URL + "/hook"
	s.UpdateHookToken = "old-hook-secret"
	s.NoAutoUpdate, s.NoAutoDownload, s.AutoRestart = false, false, true
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(settings.Path())
	if err != nil {
		t.Fatal(err)
	}
	old := updates
	t.Cleanup(func() { updates = old })
	updates = &updater{state: "ready", latest: &update.Release{Version: "9999.99.99", URL: srv.URL}, staged: "old-payload"}
	updates.start()
	if updates.beginAsked() || updates.install(false) || updates.json().State != "disabled" || updates.json().Latest != "" {
		t.Fatal("an old update is still actionable")
	}
	if updates.updateAsked("9999.99.99").State != "off" {
		t.Fatal("remote check enabled")
	}
	if asset, _ := updates.PushAsset(); asset != "" || updates.TakePush(t.Context(), updates.latest) != update.ErrDisabled {
		t.Fatal("remote push enabled")
	}
	h := Handler(nil, nil)
	for _, route := range []string{
		"GET /api/update?fresh=1", "GET /api/update/notes", "POST /api/update/check", "POST /api/update/install",
		"POST /api/update/using", "POST /api/settings/update-mirror", "POST /api/settings/update-skip", "POST /api/settings/update-hook",
		"GET /api/settings", "GET /boot.js",
	} {
		method, path, _ := strings.Cut(route, " ")
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(`{"version":"9999.99.99","mirror":"https://new.example/","hook":""}`))
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s status %d", route, w.Code)
		}
		for _, leak := range []string{"old-mirror.example", "old-hook-secret", "9999.99.99", srv.URL, "usemagpie.ai", "github.com/yetone/magpie-releases"} {
			if strings.Contains(w.Body.String(), leak) {
				t.Fatalf("%s contained update data %s", route, leak)
			}
		}
		if path == "/boot.js" {
			if !strings.Contains(w.Body.String(), `"updateDisabled":true`) {
				t.Fatal("boot missing update policy")
			}
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if path == "/api/settings" {
			if got["noAutoUpdate"] != true || got["noAutoDownload"] != true || got["autoRestart"] == true || got["updateSource"] != nil || got["updateMirror"] != nil {
				t.Fatal("legacy update settings visible")
			}
			continue
		}
		mirrors, ok := got["mirrors"].([]any)
		if got["disabled"] != true || got["available"] != false || got["state"] != "disabled" || got["latest"] != nil || !ok || len(mirrors) != 0 {
			t.Fatalf("%s: %v", route, got)
		}
	}
	if state := stateSettings(s); state.UpdateMirror != "" || state.UpdateSource != "" || state.AutoRestart || !state.NoAutoUpdate || !state.NoAutoDownload {
		t.Fatal("polled state exposed old settings")
	}
	if after, err := os.ReadFile(settings.Path()); err != nil || !bytes.Equal(before, after) {
		t.Fatal("disabled actions wrote settings")
	}
	if hits.Load() != 0 {
		t.Fatalf("unexpected update requests: %d", hits.Load())
	}
}
