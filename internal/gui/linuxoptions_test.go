//go:build !nogui

package gui

import "testing"

// GTK makes the program name the window's Wayland app_id and X11 WM_CLASS.
// Left unset, both were the executable's name (magpie-linux-amd64 run as
// downloaded), which no desktop entry names, and the dock drew a gear (#2626).
func TestLinuxWindowNamedAsItsEntry(t *testing.T) {
	o := linuxOptions()
	if o.ApplicationID != "org.wails.magpie" {
		t.Fatalf("display name changed the GTK application ID to %q", o.ApplicationID)
	}
	if o.ProgramName != programName || programName != "magpie" {
		t.Fatalf("ProgramName = %q (programName %q), want the entry's StartupWMClass, magpie", o.ProgramName, programName)
	}
	if !o.DisableQuitOnLastWindowClosed {
		t.Fatal("magpie quits when its last window closes; the tray should stay")
	}
}
