package update

// A magpie that uses another magpie, a Remote magpie provider (another
// computer's magpie, on its network or elsewhere), asks it for a release's
// file first, by the file's SHA-256, and goes on to its usual routes when
// that one hasn't the file, can't be reached, stops sending or sends bytes
// that aren't the file (KaCli on Discord: a slow network downloaded each
// version once per computer).
//
// The other magpie is trusted no more than a mirror (mirror.go): it gives
// bytes, nothing else. The release, its SHA256SUMS and their signature
// are still asked at the feed and checked against the key built in
// (signed.go), the GitHub build attestation of the signed checksum is
// checked as before (attest.go), the bytes are hashed against the signed
// checksum before anything is done with them, and on macOS the app must
// still be signed by the team that signed the one installed. Bytes that
// don't match are thrown away and the file is downloaded as usual.
//
// What a magpie serves (Offered) is only a file of its own whose SHA-256
// is the one asked for: the download it holds for its next restart (the
// macOS app's zip is kept beside the unpacked app until then), and on
// Windows and Linux the program it runs, which is a release's file as it
// came. It never fetches anything for the asker.

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/appdir"
)

// UpstreamPath is where a magpie's gateway serves a release's file it has,
// by the file's SHA-256 in hex after it.
const UpstreamPath = "/v1/magpie/update/"

// Upstream is another magpie this one uses: its address (the root, as
// http://host:port) and the gateway key it is called with.
type Upstream struct {
	Root string
	Key  string
}

// Upstreams lists the other magpies a download asks first, nil for none.
// internal/provider sets it: the Remote magpie providers switched on.
var Upstreams func() []Upstream

// upstreamsMax is how many of them a download asks at most.
const upstreamsMax = 3

// upstreamWait is how long one is waited for until it answers; a var for
// tests. A file under way goes on as long as bytes come (stallAfter).
var upstreamWait = 10 * time.Second

// upstreamMax bounds what is read from one when the feed gives no size.
const upstreamMax = 1 << 30

// Neither fetch a release from another instance nor serve this binary
// to a gateway peer.
func fromUpstream(context.Context, Asset, string) bool { return false }
func Offered(string) string                            { return "" }

// offerable are the files Offered may give: a var for tests.
var offerable = ownFiles

// ownFiles are the release's files this magpie has as they came: the
// macOS app's zip kept in its stage folder (Stage) until it is installed;
// else the download of the program's next build (stagedFiles, and the
// cache's update folder) and the program itself.
func ownFiles() []string {
	if b := Bundle(); b != "" {
		out := []string{filepath.Join(filepath.Dir(b), ".magpie-update", AppAsset())}
		if cache, err := appdir.SystemCache(); err == nil && cache != "" {
			out = append(out, filepath.Join(cache, "update", AppAsset()))
		}
		return out
	}
	exe, err := Executable()
	if err != nil {
		return nil
	}
	out := stagedFiles(exe)
	// where binaryStage puts it when magpie may not write beside exe
	if cache, err := stageCache(); err == nil && cache != "" {
		out = append(out, filepath.Join(cache, "update", filepath.Base(exe)+".new"))
	}
	return append(out, exe)
}

// offeredSums keeps each offerable file's hash while its size and time
// stay the same, so a request hashes the program once, not each time.
var offeredSums = struct {
	sync.Mutex
	m map[string]offeredSum
}{m: map[string]offeredSum{}}

type offeredSum struct {
	size int64
	mod  time.Time
	sum  string
}

// offeredHash is p's SHA-256, "" when it isn't a file.
func offeredHash(p string) string {
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	offeredSums.Lock()
	s, ok := offeredSums.m[p]
	offeredSums.Unlock()
	if ok && s.size == fi.Size() && s.mod.Equal(fi.ModTime()) {
		return s.sum
	}
	sum := fileHash(p)
	offeredSums.Lock()
	if len(offeredSums.m) >= 32 {
		clear(offeredSums.m)
	}
	offeredSums.m[p] = offeredSum{size: fi.Size(), mod: fi.ModTime(), sum: sum}
	offeredSums.Unlock()
	return sum
}
