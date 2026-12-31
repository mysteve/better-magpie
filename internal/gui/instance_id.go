package gui

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/yetone/magpie/internal/brand"
	"github.com/yetone/magpie/internal/settings"
)

// instanceID is the single instance's id, the config dir's.
func instanceID() string {
	sum := sha256.Sum256([]byte(settings.Dir()))
	return brand.InstancePrefix + hex.EncodeToString(sum[:6])
}
