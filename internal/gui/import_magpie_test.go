package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/provider"
)

func TestImportMagpieAPI(t *testing.T) {
	home := sandboxHome(t)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	dir := t.TempDir()
	path := filepath.Join(dir, "providers.json")
	put := func(key string) {
		t.Helper()
		data := `{"providers":[{"id":"one","name":"One","chat":"https://user:privatepass@relay.example/v1?key=hiddenquery","key":"` + key + `","keys":[{"key":"secondarysecret"}],"headers":{"X-Key":"hiddenheader"},"models":["model"]},{"id":"two","name":"Two","chat":"https://two.example","key":"anothersecret"}]}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("originalsecret")
	if err := provider.Save(provider.Provider{ID: "one", Name: "Existing", Key: "localsecret", Chat: "https://local.example"}); err != nil {
		t.Fatal(err)
	}
	h := Handler(nil, nil)
	call := func(method, path, body string, out any) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		for _, s := range []string{"privatepass", "hiddenquery", "originalsecret", "reloadedsecret", "secondarysecret", "hiddenheader", "anothersecret", "localsecret"} {
			if strings.Contains(w.Body.String(), s) {
				t.Fatal("credential in import response")
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	preview := func(root string) provider.MagpiePreview {
		var out provider.MagpiePreview
		call("GET", "/api/import-magpie/preview?dir="+url.QueryEscape(root), "", &out)
		return out
	}
	for _, root := range []string{filepath.Join(home, "missing"), appdir.Config()} {
		p := preview(root)
		if p.Found || p.SourceDir != "" || p.Total != 0 || p.Importable != 0 || p.Duplicate != 0 || p.Items == nil || len(p.Items) != 0 {
			t.Fatalf("missing: %+v", p)
		}
	}
	p := preview(dir)
	if !p.Found || p.SourceDir != dir || p.Total != 2 || p.Importable != 2 || len(p.Items) != 2 || p.Items[0].Status != "conflict" ||
		p.Items[0].KeyMasked != provider.Mask("originalsecret") || p.Items[0].BaseURL != "https://relay.example/v1" || p.Items[1].Status != "new" {
		t.Fatalf("preview: %+v", p)
	}
	put("reloadedsecret")
	post := func(ids ...string) provider.MagpieResult {
		b, _ := json.Marshal(map[string]any{"dir": dir, "ids": ids})
		var out provider.MagpieResult
		call("POST", "/api/import-magpie", string(b), &out)
		return out
	}
	if r := post("one"); r.Imported != 1 || r.Skipped != 0 || len(r.Names) != 1 || r.Names[0] != "One" || r.SourceDir != dir {
		t.Fatalf("pick: %+v", r)
	}
	if _, err := provider.Find("two"); err == nil {
		t.Fatal("imported unselected provider")
	}
	if got, err := provider.Find("one-magpie"); err != nil || got.Key != "reloadedsecret" || !strings.Contains(got.Chat, "hiddenquery") {
		t.Fatal("missing reloaded provider")
	}
	if got, err := provider.Find("one"); err != nil || got.Key != "localsecret" {
		t.Fatal("overwrote existing provider")
	}
	if r := post(); r.Imported != 1 || r.Skipped != 1 {
		t.Fatalf("all: %+v", r)
	}
	if r := post(); r.Imported != 0 || r.Skipped != 2 || r.Names == nil {
		t.Fatalf("repeat: %+v", r)
	}
	if p := preview(dir); p.Duplicate != 2 || p.Importable != 0 || p.Items[0].Status != "duplicate" {
		t.Fatalf("repeat preview: %+v", p)
	}
}
