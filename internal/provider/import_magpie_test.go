package provider

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
)

func magpieFixture(t *testing.T, dir, data string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "providers.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestImportMagpie(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	const raw = `{"providers":[
		{"id":"example","name":"Example","chat":"https://relay.example/v1","key":"sk-secret-primary","keys":[{"key":"sk-secret-extra","name":"second"}],"models":["m1","m2"],"headers":{"X-Auth":"private-header"},"preset":"openai"},
		{"id":"second","name":"Second","anthropic":"https://second.example","key":"sk-second"},
		{"id":"codex","models":["pick-only"]}
	],"order":["second","example"]}`
	path := magpieFixture(t, dir, raw)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	local := Provider{ID: "example", Name: "Original", Chat: "https://local.example", Key: "local-secret"}
	if err := Save(local); err != nil {
		t.Fatal(err)
	}
	local.ID = "example-magpie"
	if err := Save(local); err != nil {
		t.Fatal(err)
	}
	preview, err := PreviewMagpie(dir)
	if err != nil || !preview.Found || preview.Total != 2 || preview.Importable != 2 || preview.Duplicate != 0 ||
		preview.Items[0].Status != "new" || preview.Items[1].Status != "conflict" || preview.Items[1].ModelsCount != 2 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	b, _ := json.Marshal(preview)
	for _, secret := range []string{"sk-secret-primary", "sk-secret-extra", "private-header", "local-secret"} {
		if bytes.Contains(b, []byte(secret)) {
			t.Fatal("preview exposed secret")
		}
	}
	got, err := ImportMagpie(dir, nil)
	if err != nil || got.Imported != 2 || got.Skipped != 0 || !reflect.DeepEqual(got.Names, []string{"Second", "Example"}) {
		t.Fatalf("import: %+v %v", got, err)
	}
	p, err := Find("example-magpie-2")
	if err != nil || p.Key != "sk-secret-primary" || len(p.Keys) != 1 || p.Keys[0].Key != "sk-secret-extra" || p.Headers["X-Auth"] != "private-header" ||
		p.Preset != "openai" || p.Chat != "https://relay.example/v1" || !reflect.DeepEqual(p.Models, []string{"m1", "m2"}) {
		t.Fatalf("missing imported configuration: %v", err)
	}
	for _, id := range []string{"example", "example-magpie"} {
		if p, err := Find(id); err != nil || p.Key != "local-secret" {
			t.Fatal("existing provider changed")
		}
	}
	again, err := ImportMagpie(dir, []string{})
	if err != nil || again.Imported != 0 || again.Skipped != 2 || again.Names == nil {
		t.Fatalf("repeat: %+v %v", again, err)
	}
	f, err := read()
	if err != nil || len(f.Providers) != 4 || f.Providers[2].ID != "second" {
		t.Fatal("unexpected stored order or duplicates")
	}
	after, err := os.Stat(path)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("source rewritten")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != raw {
		t.Fatal("source changed")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("unexpected source side effects")
	}
}

func TestMagpieDiscovery(t *testing.T) {
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "local"))
	check := func(dir, want string) {
		t.Helper()
		got, err := PreviewMagpie(dir)
		if err != nil || got.SourceDir != want || got.Found != (want != "") || got.Items == nil {
			t.Fatalf("preview: %+v %v", got, err)
		}
	}
	check("", "")
	for _, dir := range []string{
		filepath.Join(home, "local", "Programs", "magpie", "data"),
		filepath.Join(home, ".config", "magpie"),
		filepath.Join(home, "xdg", "magpie"),
	} {
		magpieFixture(t, dir, `{"providers":[]}`)
		check("", dir)
	}
	check(t.TempDir(), "")
	check(filepath.Join(home, "missing"), "")
	magpieFixture(t, appdir.Config(), `{"providers":[{"id":"local","key":"local","chat":"https://local.example"}]}`)
	check(appdir.Config(), "")
	if out, err := ImportMagpie(appdir.Config(), nil); err != nil || out.Imported != 0 {
		t.Fatal("self import")
	}
	alias := t.TempDir()
	if err := os.Link(Path(), filepath.Join(alias, "providers.json")); err == nil {
		check(alias, "")
	}
}

func TestImportMagpieUnreadable(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	magpieFixture(t, dir, `{"providers": [`)
	if _, err := PreviewMagpie(dir); err == nil {
		t.Fatal("accepted malformed input")
	}
	magpieFixture(t, dir, `{"providers":[{"id":"one","key":"secret","chat":"https://one.example"}]}`)
	magpieFixture(t, appdir.Config(), "broken")
	if _, err := ImportMagpie(dir, nil); err == nil {
		t.Fatal("overwrote unreadable destination")
	}
	if b, err := os.ReadFile(Path()); err != nil || string(b) != "broken" {
		t.Fatal("lost destination")
	}
}

func TestImportMagpieExistingAndChanged(t *testing.T) {
	isolate(t)
	p := Provider{ID: "vendor", Name: "Vendor", Key: "k", Chat: "https://vendor.example/v1",
		Headers: map[string]string{"X-Tenant": "local"}, Models: []string{"model"}}
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	data, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	magpieFixture(t, dir, string(data))
	if got, err := PreviewMagpie(dir); err != nil || got.Duplicate != 1 || got.Items[0].Status != "duplicate" {
		t.Fatalf("identical: %+v %v", got, err)
	}
	changed := bytes.Replace(data, []byte(`"local"`), []byte(`"other"`), 1)
	magpieFixture(t, dir, string(changed))
	if got, err := ImportMagpie(dir, nil); err != nil || got.Imported != 1 {
		t.Fatalf("changed header: %+v %v", got, err)
	}
	for id, tenant := range map[string]string{"vendor": "local", "vendor-magpie": "other"} {
		if q, err := Find(id); err != nil || q.Headers["X-Tenant"] != tenant {
			t.Fatalf("wrong tenant for %s", id)
		}
	}
}
