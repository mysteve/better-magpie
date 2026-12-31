// Package stats provides the community catalog and explicit likes.
package stats

import (
	"crypto/rand"
	"encoding/hex"
	"github.com/yetone/magpie/internal/settings"
	"os"
	"path/filepath"
	"strings"
)

// InstallID is installID: what a like on usemagpie.ai is counted by.
func InstallID() (string, error) { return installID() }

// installID is this computer's id, made up the first time: random, tied to
// nothing about it or the user.
func installID() (string, error) {
	p := filepath.Join(settings.Dir(), "install-id")
	if b, err := os.ReadFile(p); err == nil {
		if id := strings.TrimSpace(string(b)); len(id) == 32 {
			return id, nil
		}
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	return id, os.WriteFile(p, []byte(id+"\n"), 0o644)
}
