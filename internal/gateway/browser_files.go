package gateway

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

const BrowserFiles = "/mcp/magpie/browser/recordings/"
const recordingKeep = time.Hour
const recordingFilesMost = 256 << 20
const FilesMeta = "usemagpie.ai/files"

type recordingStore struct {
	mu     sync.Mutex
	files  map[string]*imageFile
	order  []string
	bytes  int
	secret []byte
}

// MadeFile is one file a tool result's FilesMeta names.
type MadeFile struct {
	URL    string `json:"url"`
	Inline bool   `json:"inline,omitempty"`
}

// withMeta is res with v under its _meta's key k.
func withMeta(res map[string]any, k string, v any) map[string]any {
	res["_meta"] = map[string]any{k: v}
	return res
}

type imageFile struct {
	path      string // the bytes, on disk: a kept image is never held in memory
	size      int
	mime, key string
	made      time.Time
	mem       []byte // only when the file couldn't be written
}

// imageFilesDir is the folder kept images are written to, emptied the first
// time it is used in a run (the store is lost at a restart, and so are its URLs).
var imageFilesDir = sync.OnceValue(func() string {
	d := filepath.Join(settings.Dir(), "browser-recordings")
	os.RemoveAll(d)
	return d
})

func (s *Server) keepRecording(img []byte, mt, key string) string {
	st := &s.recordings
	name := randomHex(16) + extOf(mt)
	made := time.Now()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.files == nil {
		st.files = map[string]*imageFile{}
	}
	if st.secret == nil {
		st.secret = make([]byte, 32)
		rand.Read(st.secret)
	}
	// on disk: images held for an hour in memory were up to 256 MB of the
	// process's, for as long as no new image pushed them out
	dir := imageFilesDir()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(dir, 0o700); err != nil || os.WriteFile(path, img, 0o600) != nil {
		path = ""
	}
	f := &imageFile{path: path, size: len(img), mime: mt, key: key, made: made}
	if path == "" {
		f.mem = img
	}
	st.files[name] = f
	at := name + "?" + imageTokenParam + "=" + imageFileToken(st.secret, name, key, made.Add(recordingKeep).Unix())
	st.order = append(st.order, name)
	st.bytes += len(img)
	for len(st.order) > 1 && (st.bytes > recordingFilesMost || time.Since(st.files[st.order[0]].made) > recordingKeep) {
		old := st.order[0]
		st.order = st.order[1:]
		st.drop(old)
	}
	// and gone at its hour even when no image follows it
	time.AfterFunc(recordingKeep+time.Minute, func() {
		st.mu.Lock()
		defer st.mu.Unlock()
		if f := st.files[name]; f != nil {
			st.order = slices.DeleteFunc(st.order, func(n string) bool { return n == name })
			st.drop(name)
		}
	})
	return at
}

// drop forgets the file name and removes its bytes; under st.mu.
func (st *recordingStore) drop(name string) {
	f := st.files[name]
	if f == nil {
		return
	}
	st.bytes -= f.size
	delete(st.files, name)
	if f.path != "" {
		os.Remove(f.path)
	}
}

// imageTokenParam is the query parameter of a file's URL that holds its
// token (imageFileToken).
const imageTokenParam = "t"

// imageFileToken is what opens the file name, made for key, until exp
// (Unix seconds), without a header (dhanyqaz on Discord: a model hands a
// person the URL, and a browser sends no key): "<exp>.<HMAC-SHA256 of
// name, exp and key under the store's secret>". It names neither the key
// nor its id, only proves the gateway handed the URL out; a token for one
// file, key or expiry is no other's.
func imageFileToken(secret []byte, name, key string, exp int64) string {
	m := hmac.New(sha256.New, secret)
	fmt.Fprintf(m, "magpie image file\x00%s\x00%d\x00%s", name, exp, key)
	return strconv.FormatInt(exp, 10) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// imageTokenAsked: r is a GET or HEAD of one of the image server's files
// with a token and no key, which lanGuard lets through to recordingFile
// for it to judge the token; anything else is judged as every request is.
func imageTokenAsked(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead || r.URL.RawPath != "" {
		return false
	}
	name, ok := strings.CutPrefix(r.URL.Path, BrowserFiles)
	return ok && name != "" && !strings.Contains(name, "/") && r.URL.Query().Get(imageTokenParam) != "" && len(callerKeys(r)) == 0
}

// tokenOpens: r's token is the one the gateway made for f, named name,
// and it hasn't expired; under st.mu.
func (st *recordingStore) tokenOpens(r *http.Request, name string, f *imageFile) bool {
	t := r.URL.Query().Get(imageTokenParam)
	exp, _, ok := strings.Cut(t, ".")
	if !ok || st.secret == nil {
		return false
	}
	n, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || time.Now().Unix() > n {
		return false
	}
	return hmac.Equal([]byte(t), []byte(imageFileToken(st.secret, name, f.key, n)))
}

// recordingFile serves an image the server made: to the key that had it
// made, guarded as the server is, or to whoever has the URL it was handed
// out at, with its token, within the hour. The token is the only thing
// that lets a request without that key in: the allow list, sharing and a
// web page's Origin are judged as for every request.
func (s *Server) recordingFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "GET an image here", http.StatusMethodNotAllowed)
		return
	}
	name := r.PathValue("name")
	st := &s.recordings
	st.mu.Lock()
	f := st.files[name]
	if f != nil && time.Since(f.made) > recordingKeep {
		f = nil
	}
	tokened := f != nil && st.tokenOpens(r, name, f)
	st.mu.Unlock()
	// the key that had it made is still on: revoking a key takes its
	// links with it (read outside the store's lock: it reads a file)
	tokened = tokened && (f.key == "" || access.On(f.key))
	if !local(r) && !sharedWith(r) && !(tokened && keyedFrom(r)) {
		if keyedFrom(r) && len(callerKeys(r)) == 0 {
			// lanGuard let a token through that opens nothing: refused
			// as a request without a key is
			writeError(w, provider.Chat, http.StatusUnauthorized, refusedKey(""))
			return
		}
		http.Error(w, "magpie's images are served to another machine only when magpie is shared on the local network and the request carries a gateway key (Authorization: Bearer <key>) or the link's own token", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && !corsAllowed(o) {
		http.Error(w, "magpie's images are served to agents, not web pages", http.StatusForbidden)
		return
	}
	// another key's image is as good as none: its name says nothing
	if f == nil || !tokened && f.key != access.Caller(r.Context()).KeyID {
		http.Error(w, "no such image: images are kept for an hour, and only for the key that had them made or the link they were handed out at", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", f.mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	if !onlyPixels(f.mime) {
		// a vendor's SVG, or anything not known to be pixels alone, runs
		// nothing opened on its own: script in it would be on the
		// gateway's own origin, which a local page may ask without a key
		// (as the GUI's SVG icons are served)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	// ranges, which a player asks a video in (Safari only plays an MP4
	// served so)
	if f.path == "" {
		http.ServeContent(w, r, "", f.made, bytes.NewReader(f.mem))
		return
	}
	file, err := os.Open(f.path)
	if err != nil {
		http.Error(w, "no such image", http.StatusNotFound)
		return
	}
	defer file.Close()
	http.ServeContent(w, r, "", f.made, file)
}

// requestBaseURL is the address the agent reaches the gateway at, for the
// URLs it is given.
func requestBaseURL(r *http.Request) string {
	if u := publicURL(); u != "" {
		return u
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func onlyPixels(mt string) bool {
	switch mt {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif",
		"image/bmp", "image/heic", "image/heif", "image/tiff", "image/x-icon",
		"video/mp4":
		return true
	}
	return false
}
