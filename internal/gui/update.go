package gui

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/update"
)

// The web host and settings follower share this controller. Neither starts
// an update on Better Workspace, even with settings from an older build.
type updater struct {
	mu     sync.Mutex
	state  string // checking | latest | found | downloading | ready | available | source | error | blocked
	latest *update.Release
	// behind: when the pill was dismissed, and whether a newer version is
	// urgent; a dismissed pill waits for it (update.Behind)
	behind update.Behind
	err    string
	bundle string // the .app to replace, "" when not in one or stuck
	stuck  string // why the .app or binary can't be replaced where it is (update.Stuck, exeStuck)
	exe    string // not in a .app: the binary to replace, "" when not writable
	exeDir string // not in a .app: the binary's folder, named when it is stuck there
	// stuck "package": the package manager that installed the binary,
	// which updates it instead (update.PackagedBy)
	packaged *update.Packaged
	self     os.FileInfo // exe (in a .app: bundleExe) as this process started from it
	retry    bool        // error: the download failed, and may be tried again
	mirror   string      // error: the mirror the failed download came through (#893)
	network  bool        // error: the network broke the download off (update.Network)
	staged   string
	// stagedFound: when the feed named staged's version the newest, at
	// the start of its download (updateNow); how far behind the newest it
	// can be is counted from it (givesWay)
	stagedFound time.Time
	// stagedIn: when staged's download came in (updateNow); with downloads
	// on a click it gives way to a newer version only freshAfter after it
	// (lapsed)
	stagedIn time.Time
	// passedBy: ready, a newer version out than staged, which the
	// restart doesn't go into (held, wait or keep); the version row offers
	// it (Moer on Discord: each update was two, into the one downloaded
	// and then into the newest)
	passedBy string
	// channel: the channel latest was found on, Settings' Stable or Daily
	// ("" every version); newest, the newest release on every version when
	// that is newer than this one and the channel has nothing newer
	// (ylspcm on X)
	channel string
	newest  string
	aside   string // Windows: where install moved the running exe, to put back
	// in a .app: its binary, where this process started from
	bundleExe string
	// a version this computer wouldn't start (Smart App Control, #894),
	// which the clock's checks don't download again; byClock, the check
	// under way is the clock's
	blocked *update.Blocked
	byClock bool
	// fetch: the check under way is a click on Download update, which
	// downloads what it finds whatever Settings' NoAutoDownload says; with
	// it on, any other check stops at found (#2296)
	fetch bool
	// clicked: the check under way is Settings' Check, which downloads
	// what it finds at once; one nobody clicked for downloads at most once
	// in update.FetchEvery (fetchOpen)
	clicked bool
	// keep: the check under way is the update dialog's, which leaves a
	// version downloaded and waiting as it is (freshen)
	keep bool
	// restarting: the check under way is a restart's (recheck), which
	// downloads a newer version in place of the one waiting, a restart
	// waiting for the gateway included; restartGot is the version such a
	// check downloaded, or found to be the newest, which a restart then
	// goes into without asking again
	restarting bool
	restartGot string
	// again: a check came while a download was under way (one download
	// at a time); once that one is in, the feed is asked again, as the
	// clock asks it: a click on Check among them is answered by the
	// download just in, which a newer version takes the place of only
	// when it gives way (givesWay)
	again   bool
	asked   time.Time // when the feed was last asked, by the clock or a click
	done    int64     // downloading: bytes so far, of total (0 when unknown)
	total   int64
	step    string     // downloading: the step under way (update.StepDownload, …)
	rate    []progMark // downloading: the last few seconds' progress, for its speed
	onReady func(version string)
	// the waiting update's notes follow the pages' language (freecss on
	// Discord): the one they last asked in, else the app's
	lang     string    // the pages' language, "" before one asked
	notesIn  string    // the language latest's notes are in
	relangAt time.Time // when they were last asked for in another
	// A restart asked for while the gateway is busy waits until it is idle
	// (#577): waiting since waitFrom, then whenIdle restarts, unless it ran
	// waitMost first (gaveUp). onWait tells the tray what it waits on.
	waiting  bool
	waitFrom time.Time
	// drainMost, with a wait `magpie update` armed: past it the restart
	// goes ahead whatever is in flight (restartDrain); 0 waits as long as
	// waitMost
	drainMost time.Duration
	waitGen   int
	gaveUp    bool
	whenIdle  func() bool
	onWait    func()
	loops     sync.WaitGroup // the waits going on
	// With Settings' AutoRestart, the clock has autoRestart run (the app's
	// or magpie web's restart) once a downloaded update is ready and the
	// gateway idle (#2096); autoSkip is the version whose wait the user
	// called off, which isn't restarted into by itself again.
	autoRestart func() bool
	autoSkip    string
	waitAsked   bool // the restart waiting was a click's
	waitNow     bool // and its Restart now: a busy gateway isn't waited for
	// installed: this process put an update in (install), and is leaving
	// for it; followed: it is restarting into one another magpie put in
	// (restartBeside). Either way what is on disk is no longer another's
	// for followReplaced to restart into.
	installed bool
	followed  bool
	// installRequests lets every window see a click still handled elsewhere.
	installRequests int
}

type updateJSON struct {
	State   string `json:"state"`
	Current string `json:"current"`
	Latest  string `json:"latest,omitempty"`
	Notes   string `json:"notes,omitempty"`
	URL     string `json:"url,omitempty"`
	Stuck   string `json:"stuck,omitempty"` // available: why it can't update itself
	// Run tells this run of magpie from the next, of the same version:
	// a page whose restart asked for no update reloads once it changes
	// (restart.go)
	Run int64 `json:"run,omitempty"`
	// available, stuck "not-writable": the folder magpie may not write to
	StuckDir string `json:"stuckDir,omitempty"`
	// available, stuck "package": the package manager that installed
	// magpie and updates it (pacman's magpie-bin from the AUR, say), and
	// the command that does
	Packaged *packagedJSON `json:"packaged,omitempty"`
	// available, stuck "container": the image of the version out, its
	// own tag (update.Image)
	Image string `json:"image,omitempty"`
	// available in a container with an update webhook set (Settings'
	// UpdateHook): Update asks it to update the container, so Stuck and
	// URL are left out (the header's Update asks it, not the release
	// page), and Hook says where it goes and how the last ask went
	Hook  *hookJSON `json:"hook,omitempty"`
	Retry bool      `json:"retry,omitempty"` // error: a click downloads it again
	// error: the download failed through this mirror (Settings' UpdateMirror),
	// and GitHub itself may do (#893)
	Mirror string `json:"mirror,omitempty"`
	// error: the network broke the download off, tried again already; the
	// row says so in the app's language instead of the raw error
	Network bool   `json:"network,omitempty"`
	Error   string `json:"error,omitempty"`
	// Channel: "stable" or "daily" when the answer is Settings' Stable or
	// Daily channel's; latest on it, Newest is the newest version out on
	// every version, when newer than this one: the channel's "up to date"
	// isn't the newest
	Channel string `json:"channel,omitempty"`
	Newest  string `json:"newest,omitempty"`
	// Ahead: latest on Stable or Daily, this version is newer than the
	// channel's (Latest). Nothing is installed until the channel passes
	// it, and "up to date on Daily" read as an update that never came
	// (realfxw on X: 0.1.4445 on Daily, whose pick was 0.1.4395, restarted
	// again and again)
	Ahead bool `json:"ahead,omitempty"`
	// PassedBy: ready, a newer version is out than the one downloaded
	// (Latest), which Restart to update doesn't go into (givesWay); a
	// Check, asked, downloads it
	PassedBy string `json:"passedBy,omitempty"`
	Done     int64  `json:"done,omitempty"` // downloading: bytes so far
	// downloading: the step under way, "" before the first
	// (update.StepDownload, StepRetry, StepVerify, StepUnpack,
	// StepSignature), and how fast the bytes came over the last seconds,
	// per second, left out while too little is known
	Step  string `json:"step,omitempty"`
	Speed int64  `json:"speed,omitempty"`
	// blocked: the version this computer wouldn't start, and why (#894)
	Blocked *update.Blocked `json:"blocked,omitempty"`

	// Quiet: a newer version is out but the header's pill was dismissed
	// less than update.Quiet ago, and none is urgent, so the pill stays out
	// (the Version row and Restart to update still offer it)
	Quiet bool  `json:"quiet,omitempty"`
	Total int64 `json:"total,omitempty"`
	// found: the size of the file Download update would fetch, in bytes
	// (0 when the feed doesn't say)
	Size int64 `json:"size,omitempty"`
	// ready: what the gateway this process serves has in flight, which a
	// restart would cut short; Waiting, the restart waits for it to end;
	// GaveUp, the last wait ran out with it still busy
	Busy    *gateway.Busy `json:"busy,omitempty"`
	Waiting bool          `json:"waiting,omitempty"`
	GaveUp  bool          `json:"gaveUp,omitempty"`
	// Handover, the restart hands the gateway to the new version
	// (handover.go): Busy is then the Claude subscription's turns alone,
	// every other request finishing as the new version takes the next
	Handover bool `json:"handover,omitempty"`
	// Using, a restart by itself waits for the user to stop using a
	// window (inUseAt)
	Using bool `json:"using,omitempty"`
	// Updating is a click still handled or downloading, shared by all windows.
	Updating bool `json:"updating,omitempty"`
}

var updates = &updater{}

// updateDue is whether the feed is asked by itself now, the last time it
// was asked at last: never with automatic updates off, otherwise once the
// settings' interval is up. The settings are read again each minute, so
// one changed (in Settings or the CLI) counts from the last check.
func updateDue(s settings.Settings, last, now time.Time) bool {
	return !s.NoAutoUpdate && now.Sub(last) >= time.Duration(s.UpdateEvery)*time.Minute
}

// StartWeb also calls start. Do not register gateway push handlers, watch
// the executable or schedule any background checks.
func (u *updater) start() {}

// fetchDue is whether a version already found is fetched by itself now,
// before the clock's next check: with downloads automatic nothing found
// waits for a click (canlee886 on X). A version said found while
// downloads were off is downloaded once they are on, and one whose
// download failed is tried again retryAfter after the last try, not six
// hours later with the header's Update offering it meanwhile. One found
// while the day since the last download runs (open false, fetchOpen)
// waits for it to end: asking the feed again every minute would find it
// held again.
func fetchDue(s settings.Settings, state string, retry, open bool, last, now time.Time) bool {
	if s.NoAutoUpdate || s.NoAutoDownload {
		return false
	}
	switch state {
	case "found":
		return open
	case "error":
		return retry && now.Sub(last) >= retryAfter
	}
	return false
}

// retryAfter is how long a failed download waits before it is tried
// again by itself.
const retryAfter = 30 * time.Minute

// updateNow is the clock fetchOpen reads; tests hold it.
var updateNow = time.Now

// fetchOpen is whether a download nobody clicked for may start (the
// clock's check, the Version row's, a channel or proxy changed): with
// downloads automatic one is downloaded by itself at most once in
// update.FetchEvery, the newest out then, and a check in between only
// says it is out ("found", xianhongtao on Discord: every release
// downloaded in full ate his traffic). An urgent release (urgent: the
// one found, or one between it and this version) is downloaded at once.
// last is update.FetchedAt, read outside u.mu.
func fetchOpen(urgent bool, last, now time.Time) bool {
	return urgent || update.FetchOpen(last, now)
}

// urgentOut is whether an urgent release newer than this one is known to
// be out. The caller holds u.mu.
func (u *updater) urgentOut() bool {
	return u.behind.Urgent != "" && update.Newer(u.behind.Urgent, Version)
}

// stagedFor is how long a version downloaded and waiting is restarted
// into as it is with newer ones out: the reporter's own bound (KaCli on
// Discord, "除非相差 > 3 天"), and the Stable channel's soak (update.Quiet).
const stagedFor = 72 * time.Hour

// givesWay is whether rel, newer than the version downloaded and waiting,
// is downloaded in its place, which is then gone until rel is in. It is
// when:
//   - rel is urgent, or a known urgent release is newer than the one
//     waiting (a security hole, a ban risk, lost data: the notes'
//     "**Urgent release:**" line, update.UrgentIn);
//   - the one waiting was the newest over stagedFor ago, so every release
//     since may be that much newer (the feed carries no release dates;
//     magpie's own clock bounds the gap from above), or the clock was set
//     back past it;
//   - the check is a click on Settings' Check, which asks for the newest.
//
// Otherwise the restart, the clock's check and a check queued behind a
// download leave the one waiting, and the new version's own first check
// finds the newer one. The caller holds u.mu.
func (u *updater) givesWay(rel *update.Release) bool {
	if u.clicked || update.UrgentIn(rel.Notes) {
		return true
	}
	if u.latest != nil && u.behind.Urgent != "" && update.Newer(u.behind.Urgent, u.latest.Version) {
		return true
	}
	now := updateNow()
	return u.stagedFound.IsZero() || now.Sub(u.stagedFound) >= stagedFor || now.Before(u.stagedFound)
}

// bundleOf and executable are update.Bundle and update.Executable; tests
// stand in for them.
var (
	bundleOf   = update.Bundle
	executable = update.Executable
)

// place takes what an update replaces on goos: the .app the binary is in,
// else the binary itself. On a Mac that is the terminal build too (gui
// false: magpie-cli-darwin, or `magpie web` from it), which has no .app to
// be in and which `magpie update` replaces the same way; before, its page
// only ever offered the release page. The app's own binary copied out of
// its .app isn't replaced by the terminal build.
func (u *updater) place(goos string, gui bool) {
	// a package's copy is its manager's to update, an app in Nix's store
	// as much as a binary: the bundle's own check would say "read-only"
	// and send the user to move it to Applications
	if exe, err := executable(); err == nil {
		if p := packagedBy(exe); p != nil {
			u.exeDir = filepath.Dir(exe)
			u.stuck, u.packaged = "package", p
			return
		}
	}
	if b := bundleOf(); b != "" {
		if u.stuck = update.Stuck(b); u.stuck == "" {
			u.bundle = b
			// what `magpie update` replacing the .app is told by
			// (replaced)
			if exe, err := executable(); err == nil {
				u.bundleExe = exe
				u.self, _ = os.Stat(exe)
			}
		}
	} else if goos != "darwin" || !gui {
		if exe, err := executable(); err == nil {
			u.placeExe(exe)
		}
	}
}

// placeExe takes exe as the binary an update replaces, or
// says why it can't be (stuck). A binary a package manager installed is
// left to it ("package"), even where magpie may write or ask for the
// administrator's password: replacing it under the manager is what made
// the two fight (shuhai on Discord, the AUR's magpie-bin).
func (u *updater) placeExe(exe string) {
	u.exeDir = filepath.Dir(exe)
	if p := packagedBy(exe); p != nil {
		u.stuck, u.packaged = "package", p
		return
	}
	if u.stuck = exeStuck(u.exeDir); u.stuck != "" {
		return
	}
	u.exe = exe
	u.self, _ = os.Stat(exe)
	update.RemoveOld(exe)       // what the last updates on Windows moved aside
	update.RemoveStaleNew(exe)  // what a magpie left running downloaded again
	update.EnsureCompanion(exe) // Windows: the magpie.com a terminal runs, of this version (#3737)
	u.blocked = update.ReadBlocked(Version)
}

// exeStuck says why the binary in dir can't be replaced, or "" when it
// can: "not-writable" when magpie may not write to dir and this system
// can't ask for the administrator's password. On Windows a magpie.exe kept
// at C:\ updated only by opening the release page, with nothing saying why
// (#1277). "container" is that in a container (the Docker image's /magpie,
// run as nonroot): there the new image is pulled, and "move it to a folder
// you can write to" was the wrong advice.
func exeStuck(dir string) string {
	if update.Writable(dir) || canElevate() {
		return ""
	}
	if inContainer() {
		return "container"
	}
	return "not-writable"
}

// canElevate is update.CanElevate, inContainer gateway.InContainer; tests
// stand in for them.
var (
	canElevate  = update.CanElevate
	inContainer = gateway.InContainer
	packagedBy  = update.PackagedBy
)

type packagedJSON struct {
	Manager string `json:"manager"` // as its users call it: pacman, apt, rpm, Homebrew, Nix
	Package string `json:"package,omitempty"`
	Command string `json:"command,omitempty"` // what updates it, "" when no one command does
}

// check is Settings' Check: it asks the feed and, when it can, stages
// the new version at once.
func (u *updater) check() {
	if u.beginAsked() {
		u.run()
	} else {
		u.supersede()
	}
}

func (*updater) beginAsked() bool { return false }

// supersede notes a check that came while a download is under way: one
// download runs at a time, and the one under way is finished rather than
// thrown away (a slow network would never finish one, with a release
// every few minutes); once it is in the feed is asked again, and a newer
// version out since is downloaded in its place only when it gives way
// (givesWay): a click on Check while the download came in is answered by
// it, and taking the newer one at once had a slow network download one
// release after another with nothing to restart into (KaCli on Discord).
func (u *updater) supersede() {
	u.mu.Lock()
	if u.state == "downloading" {
		u.again = true
	}
	u.mu.Unlock()
}

// checkByClock is check, by the clock rather than a click: a version this
// computer wouldn't start is left as it is.
func (u *updater) checkByClock() {
	if u.begin() {
		u.mu.Lock()
		u.byClock = true
		u.mu.Unlock()
		u.run()
	} else {
		u.supersede()
	}
}

// download is a click on Download update (or the header's Update) with a
// newer version found but not downloaded, Settings' NoAutoDownload on
// (#2296): a check that downloads what it finds. It reports whether one
// started.
func (u *updater) download() bool {
	if !u.begin() {
		return false
	}
	u.mu.Lock()
	u.fetch = true
	u.mu.Unlock()
	go u.run()
	return true
}

// recheck asks the feed before a restart. With nothing downloaded waiting
// (another magpie put it in), what it finds is downloaded and the restart
// goes into that once it is in. A version downloaded and waiting is
// restarted into as it is unless a newer one gives way to it (givesWay:
// urgent, or the one waiting found the newest over stagedFor ago). From
// char1es_lu on X until KaCli on Discord every newer one was downloaded
// in its place, and on a slow network a release came out while each came
// in: the restart downloaded again, and never went into the one on disk.
// It waits for the feed a little while (recheckTicks of recheckTick); a
// version that gives way is then downloading. asked is a click, which
// downloads what is found whatever Settings' NoAutoDownload says (coeo91
// on Discord).
//
// The feed isn't asked, and the one waiting is restarted into as it is
// (keepsStaged), when:
//   - a restart's own check downloaded it: the header's Update restarts
//     once a click's download is in, and asking again there found a newer
//     one, downloaded it, and never restarted (elis_pina on X, on Windows);
//   - downloads wait for a click (Settings' NoAutoDownload): the one
//     clicked for is what goes in, and nothing more is fetched
//     (sakamotokurome on X: "重启能不能跟更新分开"; iiiiiimone on X, whose
//     proxy is billed by traffic).
func (u *updater) recheck(asked bool) {
	if u.keepsStaged() {
		return
	}
	u.ask(asked, false)
}

// ask asks the feed and waits for it a little while (recheckTicks of
// recheckTick). fetch is a click's: what is found is downloaded whatever
// Settings' NoAutoDownload says. keep, a restart's, leaves a version
// downloaded and waiting as it is: a newer one found is not downloaded in
// its place. Without keep the check is a restart's (restarting).
func (u *updater) ask(fetch, keep bool) {
	if u.begin() {
		u.mu.Lock()
		u.fetch, u.keep, u.restarting = fetch, keep, !keep
		u.mu.Unlock()
		go u.run()
	}
	for range recheckTicks {
		if !u.asking() {
			return
		}
		time.Sleep(recheckTick)
	}
}

// keepsStaged is whether a restart goes into the version downloaded and
// waiting without asking the feed again (recheck): one a restart's own
// check downloaded, or any with downloads on a click.
func (u *updater) keepsStaged() bool {
	u.mu.Lock()
	waiting := u.state == "ready" && u.staged != ""
	own := waiting && u.latest != nil && u.latest.Version == u.restartGot
	u.mu.Unlock()
	return own || waiting && settings.Load().NoAutoDownload
}

// askedOver is whether the feed was last asked over d ago.
func (u *updater) askedOver(d time.Duration) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return time.Since(u.asked) >= d
}

// recheckTicks of recheckTick is how long recheck waits for the feed;
// tests shorten it.
var (
	recheckTicks = 50
	recheckTick  = 200 * time.Millisecond
)

// asking is whether the feed is being asked. The state then reads
// "ready" while an older download waits (jsonIn), which a restart doesn't
// go into: the answer may name a newer one.
func (u *updater) asking() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state == "checking"
}

// freshAfter is how long the feed's answer stays fresh for the dialog
// that shows the update before it is put in.
const freshAfter = 5 * time.Minute

// freshen asks the feed again when a version downloaded waits, or one
// is found (downloads on a click), and the feed was last asked over
// freshAfter ago (#910), for the notes. recheck leaves the one waiting,
// which is what the dialog then names and the restart goes into
// (canlee886, sakamotokurome on X), unless downloads are on a click and a
// newer one is out (lapsed): the dialog names that one, found, and its
// Restart to update downloads it. A found one is the newest the feed
// names, which the dialog asks about before anything is downloaded
// (噜噜噜~ on Discord).
func (u *updater) freshen() {
	u.mu.Lock()
	stale := (u.state == "ready" && u.staged != "" || u.state == "found") && time.Since(u.asked) >= freshAfter
	u.mu.Unlock()
	if stale {
		// the dialog asks for nothing to be downloaded; it names the one
		// waiting, which the restart goes into, and takes the notes the
		// feed has for it now (#649)
		u.ask(false, true)
	}
}

// An answer of "latest" is about the moment the feed was asked, and magpie
// releases many times a day: Settings' Version row said 已是最新 on
// v0.1.1402 with v0.1.1517 out (RickyWei on Discord, Windows), the answer
// of a check made while 1402 was the newest and never made again (automatic
// checks off, or once a day). So it is shown only while younger than
// freshAfter. When the Version row is drawn (GET /api/update?fresh=1) an
// older one is asked again, with automatic updates on; with them off the
// row says so, and its Check asks.

// latestStale is whether the state is a "latest" older than freshAfter.
// The caller holds u.mu.
func (u *updater) latestStale() bool {
	return u.state == "latest" && time.Since(u.asked) >= freshAfter
}

// refreshLatest asks the feed again when the Version row is drawn over a
// stale "latest", unless automatic updates are off. It doesn't wait for
// the answer: the row shows checking, and reads again.
func (u *updater) refreshLatest(s settings.Settings) {
	if s.NoAutoUpdate {
		return
	}
	u.mu.Lock()
	stale := u.latestStale()
	u.mu.Unlock()
	if stale && u.begin() {
		go u.run()
	}
}

func (*updater) begin() bool { return false }

// checkWait bounds asking the feed. The download after it has no total
// bound: a slow one still moving goes on, and one that stops sending is
// ended by update's stall timer, tried again a bounded number of times
// (#5572: an 83 MB download under ~140 KB/s failed at 10 minutes part
// way). A var for tests.
var checkWait = 10 * time.Minute

// Old callers (including the settings follower) have no release to
// check for or stage. Never swap a payload left by a previous run.
func (*updater) run()              {}
func (*updater) install(bool) bool { return false }

// assetSize is the size of rel's file this app downloads to update
// itself, 0 when the feed doesn't say.
func (u *updater) assetSize(rel *update.Release) int64 {
	if u.bundle != "" {
		return rel.Assets[update.AppAsset()].Size
	}
	return rel.Assets[update.BinaryAsset()].Size
}

// replaced is whether the binary, or the .app, was updated by another
// magpie since this one started (`magpie update` in a terminal), which
// runs on from where it was moved aside.
func (u *updater) replaced() bool {
	switch {
	case u.exe != "":
		return update.Replaced(u.exe, u.self)
	case u.bundle != "" && u.bundleExe != "":
		return update.Replaced(u.bundleExe, u.self)
	}
	return false
}

func (u *updater) json() updateJSON { return u.jsonIn("") }

func (*updater) jsonIn(string) updateJSON {
	return updateJSON{State: "disabled", Current: Version, Run: runStarted}
}

// hookJSON is the update webhook as the pages see it: its host, never its
// path, query or token, and its last ask for the version out (update.HookNow).
type hookJSON struct {
	Host string `json:"host"`
	// State: "sending", "sent" or "error", "" before an ask for latest
	State string `json:"state,omitempty"`
	// error: the HTTP status it answered (Code), or no answer in time
	// (Timeout), or why it couldn't be reached (Detail)
	Code    int    `json:"code,omitempty"`
	Timeout bool   `json:"timeout,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

func (*updater) quietAgain()   {}
func (*updater) unhush()       {}
func (*updater) inLang(string) {}

// Keep the old page's routes usable, regardless of a staged file, a
// previously reported release or the user's saved mirror and hook.
func updateRoutes(mux *http.ServeMux, _ Windows) {
	mux.HandleFunc("GET /api/update", updateDisabled)
	mux.HandleFunc("GET /api/update/notes", updateDisabled)
	mux.HandleFunc("POST /api/update/check", updateDisabled)
	mux.HandleFunc("POST /api/update/install", updateDisabled)
	mux.HandleFunc("POST /api/update/using", updateDisabled)
}

func updateDisabled(rw http.ResponseWriter, _ *http.Request) {
	rw.Header().Set("Cache-Control", "no-store")
	writeJSON(rw, map[string]any{
		"current": Version, "run": runStarted, "state": "disabled",
		"disabled": true, "available": false, "mirrors": []string{},
	})
}

// relaunchBinary is update.RelaunchBinary; tests stand in for it.
var relaunchBinary = update.RelaunchBinary

// restartFrom is restartToUpdate asked from w's page, on view: a browser
// on the app's page restarts the app, with its window up as it was, not
// opened on the tab the browser was on.
func restartFrom(w Windows, view string) bool {
	if a, ok := w.(appWebHost); ok {
		return restartToUpdate(false, mainShown(a.app), "")
	}
	return restartToUpdate(ownWeb(w), view != "" || mainShown(w), view)
}

// restartToUpdate installs the staged version and arranges for it to open
// once this process is gone; the caller then quits. magpie web runs on as
// the new version in its own place (Web.Wait) instead of opening the app.
// Off the Mac, the new one opens its window on view when window is set, and
// only the tray icon when not; the Mac's always opens its window.
func restartToUpdate(web, window bool, view string) bool {
	return restartInto(web, window, view, false)
}

// restartBySelf is the restart nobody clicked (Settings' AutoRestart,
// `magpie update` in a terminal, a Remote magpie's ask, another copy
// replacing this one's binary). The new version comes back as the user
// left this one: its main window open again if it was (StringKe on X: after
// an update only the menu bar icon was left), where and at the size it
// was, maximised if it was (placeMain), and behind the app the user is in,
// taking no focus (showQuietly), so it isn't put back over what they were
// doing (eating_dream on X); closed, the tray alone. open and minimised
// are the main window as it is now (mainAsLeft); bySelfWindow says what
// each system brings back.
func restartBySelf(open, minimised bool) bool {
	window, asMinimised := bySelfWindow(runtime.GOOS, open, minimised)
	return restartAs(false, window, "", true, asMinimised)
}

// bySelfWindow is what a restart by itself on goos asks the new version
// for: the window (window) and whether it goes back minimised. An open
// window is opened again. A minimised one goes back onto the taskbar on
// Windows, which can put it there without showing it (#3495); the Mac and
// Linux would have to show it to minimise it, so it stays closed there
// (#5926). On Linux nothing comes back: its quiet show still asks for
// focus (#6634), which is what eating_dream's restart did.
func bySelfWindow(goos string, open, minimised bool) (window, asMinimised bool) {
	switch {
	case goos == "linux":
		return false, false
	case open:
		return true, false
	case minimised && goos == "windows":
		return true, true
	}
	return false, false
}

// restartInto is restartToUpdate; bySelf, a restart nobody clicked, and
// the Mac's new one too opens only its menu bar icon when no window is
// asked for. The new one, by itself, also takes no focus
// (quiet_restart.go).
func restartInto(web, window bool, view string, bySelf bool) bool {
	return restartAs(web, window, view, bySelf, false)
}

// Normal restarts use restartSelfNow. Never restart into an update.
func restartAs(bool, bool, string, bool, bool) bool { return false }

// A normal restart can still fail during gateway handover.
func notRestarted(err error) {
	unmarkQuietRestart()
	updates.mu.Lock()
	updates.err = err.Error()
	updates.mu.Unlock()
}

// mainShown says whether the app's window is up, for a restart asked for
// from the panel to bring it back.
func mainShown(w Windows) bool {
	s, ok := w.(interface{ MainShown() bool })
	return ok && s.MainShown()
}

// progMark is how many bytes a download had at a moment.
type progMark struct {
	at   time.Time
	done int64
}

// rateSpan is how far back a download's speed looks.
const rateSpan = 5 * time.Second

// marked is marks with done at now added, at most one each quarter
// second, those older than rateSpan dropped but the newest of them, and
// all of them when done went back (a host that sent the whole file again).
func marked(marks []progMark, done int64, now time.Time) []progMark {
	if n := len(marks); n > 0 && done < marks[n-1].done {
		marks = nil
	}
	if n := len(marks); n > 0 && now.Sub(marks[n-1].at) < 250*time.Millisecond {
		return marks
	}
	i := 0
	for i+1 < len(marks) && now.Sub(marks[i+1].at) >= rateSpan {
		i++
	}
	return append(marks[i:], progMark{now, done})
}

// speedOf is the bytes a second a download came at over about the last
// rateSpan, done the bytes it has now: 0 while under a second is known.
// A stalled download's falls to 0 as the seconds pass without bytes.
func speedOf(marks []progMark, done int64, now time.Time) int64 {
	for _, m := range marks {
		if d := now.Sub(m.at); d <= rateSpan+time.Second {
			if d < time.Second || done < m.done {
				return 0
			}
			return int64(float64(done-m.done) / d.Seconds())
		}
	}
	return 0
}
