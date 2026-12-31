package gui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/brand"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/shortcut"
)

func TestCoexistsWithMagpie(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	appdir.UseExecutable("")
	t.Cleanup(func() { appdir.UseExecutable("") })

	id := instanceID()
	if !strings.HasPrefix(id, brand.InstancePrefix) || strings.HasPrefix(id, "ai.usemagpie.") {
		t.Fatalf("instanceID collides with magpie: %q", id)
	}
	if cfg := appdir.Config(); filepath.Base(cfg) != brand.DirName {
		t.Fatalf("config dir = %q, want base %q", cfg, brand.DirName)
	}
	if cache := appdir.Cache(); filepath.Base(cache) != brand.DirName {
		t.Fatalf("cache dir = %q, want base %q", cache, brand.DirName)
	}
	if logs := appdir.Logs(); !strings.Contains(strings.ToLower(logs), brand.DirName) {
		t.Fatalf("logs dir = %q, want %q", logs, brand.DirName)
	}
	if settings.DefaultPort == 3425 || settings.DefaultPort != 3455 {
		t.Fatalf("DefaultPort = %d, want 3455 (separate from magpie's 3425)", settings.DefaultPort)
	}
	if appPageDefaultPort == 3430 || appPageDefaultPort != 3460 {
		t.Fatalf("appPageDefaultPort = %d, want 3460 (separate from magpie's 3430)", appPageDefaultPort)
	}
	if shortcut.ProductCode == "ai.usemagpie.magpie" || shortcut.ProductCode != brand.ProductCode {
		t.Fatalf("shortcut.ProductCode = %q, want %q", shortcut.ProductCode, brand.ProductCode)
	}
}
