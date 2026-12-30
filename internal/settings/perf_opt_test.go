package settings

import (
	"testing"
	"time"
)

func refClock(at string) (hour, min int, ok bool) {
	for _, layout := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(layout, at); err == nil {
			return t.Hour(), t.Minute(), true
		}
	}
	return 0, 0, false
}

func TestSharedDefaultTextSizeSwap(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	orig := DefaultTextSize
	t.Cleanup(func() { DefaultTextSize = orig })

	DefaultTextSize = func() int { return 14 }
	if got := Shared().TextSize; got != 14 {
		t.Fatalf("Shared().TextSize = %d, want 14", got)
	}
	DefaultTextSize = func() int { return 16 }
	if got := Shared().TextSize; got != 16 {
		t.Fatalf("after swap Shared().TextSize = %d, want 16", got)
	}
	if got := Load().TextSize; got != 16 {
		t.Fatalf("after swap Load().TextSize = %d, want 16", got)
	}
}

func TestSettingsCloneDeepCopy(t *testing.T) {
	b := true
	n := 3
	orig := Settings{
		Theme:            "dark",
		Lightweight:      &b,
		RefusalRetries:   &n,
		CardHide:         []string{"a", "b"},
		ModelNames:       map[string]string{"m1": "Model 1"},
		Visible:          map[string][]string{"claude": {"a", "b"}},
		ModelHeaders:     map[string]map[string]string{"m1": {"X-A": "1"}},
		RedactModelScore: map[string]float64{"SECRET": 0.8},
	}
	cp := orig.clone()
	*orig.Lightweight = false
	*orig.RefusalRetries = 99
	orig.CardHide[0] = "mut"
	orig.ModelNames["m1"] = "Mutated"
	orig.Visible["claude"][0] = "mut"
	orig.ModelHeaders["m1"]["X-A"] = "2"
	orig.RedactModelScore["SECRET"] = 0.1

	if !*cp.Lightweight || *cp.RefusalRetries != 3 {
		t.Fatalf("pointer fields aliased: lightweight=%v retries=%d", *cp.Lightweight, *cp.RefusalRetries)
	}
}
