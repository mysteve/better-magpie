package workspace

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/yetone/magpie/internal/lazyre"
)

const MaxImageBytes = 8 << 20

var imageName = lazyre.New("^[0-9a-f-]{36}[.](png|jpeg)$")

// SaveEvidence archives the original bytes. There is no file path or URL
// supplied by the agent, so a screenshot never grants local read access.
func SaveEvidence(dataURL string) (string, error) {
	prefix, payload, ok := strings.Cut(dataURL, ",")
	bad := errors.New("workspace: expected a PNG or JPEG screenshot up to 8 MiB")
	if !ok || len(payload) > base64.StdEncoding.EncodedLen(MaxImageBytes) {
		return "", bad
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(raw) > MaxImageBytes {
		return "", bad
	}
	info, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") || prefix != "data:image/"+format+";base64" ||
		info.Width <= 0 || info.Height <= 0 || int64(info.Width)*int64(info.Height) > 32_000_000 {
		return "", bad
	}
	if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
		return "", bad
	}
	dir := filepath.Join(WorkDir(), "evidence")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	name := uuid.NewString() + "." + format
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	_, err = f.Write(raw)
	closeErr := f.Close()
	if err = errors.Join(err, closeErr); err != nil {
		RemoveEvidence(name)
		return "", err
	}
	return name, nil
}

func OpenEvidence(id string) (*os.File, error) {
	if !imageName.MatchString(id) {
		return nil, os.ErrNotExist
	}
	return os.OpenInRoot(filepath.Join(WorkDir(), "evidence"), id)
}

// RemoveEvidence rolls back an upload when no record was written.
func RemoveEvidence(id string) {
	if imageName.MatchString(id) {
		_ = os.Remove(filepath.Join(WorkDir(), "evidence", id))
	}
}
