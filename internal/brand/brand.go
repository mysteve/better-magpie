// Package brand supplies the product identity for user-facing surfaces and
// system registration so better-workspace can run cleanly alongside magpie.
package brand

const (
	// Name is the application's display name.
	Name = "better-workspace"
	// DirName is the per-user config/cache/log/install folder name.
	DirName = "better-workspace"
	// ExeName is the installed Windows executable name.
	ExeName = "better-workspace.exe"
	// InstancePrefix scopes the single-instance lock apart from magpie.
	InstancePrefix = "ai.betterworkspace.app.i"
	// ProductCode is the Windows Installed apps registry key name.
	ProductCode = "ai.betterworkspace.app"
	// Scheme is the custom URL protocol registered by better-workspace.
	Scheme = "better-workspace"
	// InstallKey is the per-user Windows registry key for install state.
	InstallKey = `Software\better-workspace`
)
