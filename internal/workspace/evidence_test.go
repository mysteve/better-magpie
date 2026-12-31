package workspace

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exampleScreenshot(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var b bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&b, img, nil)
	} else {
		err = png.Encode(&b, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestEvidenceOriginalsAndRemoval(t *testing.T) {
	isolate(t)
	for _, format := range []string{"png", "jpeg"} {
		raw := exampleScreenshot(t, format)
		id, err := SaveEvidence("data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(raw))
		if err != nil || !strings.HasSuffix(id, "."+format) {
			t.Fatal(id, err)
		}
		f, err := OpenEvidence(id)
		if err != nil {
			t.Fatal(err)
		}
		saved, err := io.ReadAll(f)
		f.Close()
		if err != nil || !bytes.Equal(saved, raw) {
			t.Fatal("original changed", err)
		}
		for _, bad := range []string{"../" + id, "./" + id, "..\\" + id, filepath.Join(WorkDir(), "evidence", id)} {
			if f, err := OpenEvidence(bad); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected open", f, err)
			}
			RemoveEvidence(bad)
		}
		if _, err := os.Stat(filepath.Join(WorkDir(), "evidence", id)); err != nil {
			t.Fatal(err)
		}
		RemoveEvidence(id)
		if _, err := OpenEvidence(id); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("still readable", err)
		}
	}
}

func TestEvidenceRejectsMalformedImages(t *testing.T) {
	isolate(t)
	const prefix = "data:image/png;base64,"
	raw := exampleScreenshot(t, "png")
	enc := base64.StdEncoding.EncodeToString
	header := bytes.Clone(raw)
	// Valid IHDR checksum but an image much too large to decode safely.
	binary.BigEndian.PutUint32(header[16:20], 8000)
	binary.BigEndian.PutUint32(header[20:24], 6000)
	binary.BigEndian.PutUint32(header[29:33], crc32.ChecksumIEEE(header[12:29]))
	for i, bad := range []string{"", "C:/private.png", "https://example.invalid/picture.png",
		prefix + "!", prefix + enc([]byte("not a png")), prefix + enc(raw[:33]),
		prefix + enc(header), "data:image/jpeg;base64," + enc(raw),
		prefix + strings.Repeat("A", base64.StdEncoding.EncodedLen(MaxImageBytes)+1)} {
		if id, err := SaveEvidence(bad); err == nil || id != "" {
			t.Fatalf("invalid image %d saved: %q", i, id)
		}
	}
	if _, err := os.Stat(filepath.Join(WorkDir(), "evidence")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected upload", err)
	}
}
