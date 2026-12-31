//go:build windows && !nogui

package gui

import (
	"bytes"
	"image/png"
	"testing"
)

func TestAppIconForWindowsUsesMultiSizeICO(t *testing.T) {
	if !bytes.Equal(appIconFor(), winTrayIcon) {
		t.Fatalf("appIconFor() on Windows did not return winTrayIcon")
	}
}

func TestPickICOEntrySelectsExactOrNextLargerSize(t *testing.T) {
	cases := []struct {
		desired int
		want    int
	}{
		{16, 16},
		{20, 20},
		{32, 32},
		{40, 40},
		{48, 48},
		{64, 64},
		{128, 128},
		{256, 256},
		{36, 40}, // prefers smallest entry >= desired over upscaling 32
	}
	for _, tc := range cases {
		raw := pickICOEntry(winTrayIcon, tc.desired)
		if len(raw) == 0 {
			t.Fatalf("pickICOEntry(%d) returned empty", tc.desired)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("pickICOEntry(%d) decode: %v", tc.desired, err)
		}
		if cfg.Width != tc.want || cfg.Height != tc.want {
			t.Errorf("pickICOEntry(%d) = %dx%d, want %dx%d", tc.desired, cfg.Width, cfg.Height, tc.want, tc.want)
		}
	}
}
