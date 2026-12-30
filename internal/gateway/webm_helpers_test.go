package gateway

import (
	"os"
	"path/filepath"
	"testing"
)

func chromeWebM(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "opus", "chrome-recorder.webm"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}
