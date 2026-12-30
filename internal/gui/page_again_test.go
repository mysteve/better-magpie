package gui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// What the Plugins and Usage pages read on every visit, up to 1 MB, is sent
// once while it is the same: asked with the tag of the answer the page has,
// it comes with no body, and whole once it changed.
func TestPageGoneBackToIsSentOnce(t *testing.T) {
	sandboxHome(t)
	t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
	now := time.Now().UTC().Truncate(time.Second)
	left := func(user string, n int, ago time.Duration) {
		t.Helper()
		seed := fmt.Sprintf(`{%q:{"5 hours":[{"at":%q,"left":%d}]}}`, "codex|"+user, now.Add(-ago).Format(time.RFC3339), n)
		if err := provider.MergeQuotaHistory([]byte(seed), now); err != nil {
			t.Fatal(err)
		}
	}
	left("a@x.com", 90, 3*time.Hour)
	left("b@x.com", 50, 3*time.Hour)

	mux := http.NewServeMux()
	pluginRoutes(mux, folderOnly{})
	usageRoutes(mux, folderOnly{})
	get := func(path, had string) *httptest.ResponseRecorder {
		t.Helper()
		return askedAgain(t, mux, path, had)
	}
	const history = "/api/usage/quotas/history?days=45"
	tags := map[string]string{}
	for _, path := range []string{"/api/plugins/listings", "/api/plugins/github?wait=1", history} {
		first := get(path, "")
		tag := first.Header().Get("X-Magpie-Tag")
		if tag == "" || first.Body.Len() == 0 {
			t.Fatalf("%s: the first answer has tag %q and %d bytes", path, tag, first.Body.Len())
		}
		tags[path] = tag
		if again := get(path, tag); again.Header().Get("X-Magpie-Same") != "1" || again.Body.Len() != 0 {
			t.Errorf("%s: asked with the answer's own tag, got same %q and %d bytes", path, again.Header().Get("X-Magpie-Same"), again.Body.Len())
		}
	}
	// a reading more: its account alone is sent again
	left("b@x.com", 40, time.Hour)
	wantRowsAgain(t, get(history, tags[history]), "accounts", `[0,1]`, "")
}

// askedAgain is path's answer, asked with the tag of one the page has.
func askedAgain(t *testing.T, mux http.Handler, path, had string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if had != "" {
		r.Header.Set("X-Magpie-Had", had)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return w
}

// wantRowsAgain holds w's list, key, to run, the rows the page has, and one
// row sent, with id when given.
func wantRowsAgain(t *testing.T, w *httptest.ResponseRecorder, key, run, id string) {
	t.Helper()
	var ans map[string]json.RawMessage
	var rows []json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &ans); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	json.Unmarshal(ans[key], &rows)
	if d := w.Header().Get("X-Magpie-Delta"); d != key || len(rows) != 2 || string(rows[0]) != run || rows[1][0] != '{' {
		t.Fatalf("one row changed: delta %q and %d rows, want %q with %s and the row: %s", d, len(rows), key, run, w.Body)
	}
	var row struct {
		ID string `json:"id"`
	}
	json.Unmarshal(rows[1], &row)
	if row.ID != id {
		t.Errorf("the row sent is %q's, want %q's", row.ID, id)
	}
}
