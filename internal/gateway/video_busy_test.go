package gateway

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// wbBusy answers a WorkBuddy video's first status checks as WorkBuddy's
// edge answered SKULLVEK's (Kling-V3 and MiniMax-H3 on the China build):
// 429 "Too many requests.", with after as its Retry-After when set.
type wbBusy struct {
	*wbStudio
	after string

	mu   sync.Mutex
	left int
	at   []time.Time // when each status check came
}

func (b *wbBusy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v1/videos/tasks" {
		b.mu.Lock()
		b.at = append(b.at, time.Now())
		busy := b.left > 0
		b.left--
		b.mu.Unlock()
		if busy {
			if b.after != "" {
				w.Header().Set("Retry-After", b.after)
			}
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, "Too many requests.")
			return
		}
	}
	b.wbStudio.ServeHTTP(w, r)
}

func (b *wbBusy) checks() []time.Time {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]time.Time(nil), b.at...)
}

func wbBusyFilming(t *testing.T, left int, after string) (*wbBusy, *Server) {
	t.Helper()
	b := &wbBusy{wbStudio: wbFilming(nil), left: left, after: after}
	p := wbSignedIn(t, "workbuddy", b)
	if _, err := wbImageModelsOf(context.Background(), wbConfigClient, p, true); err != nil {
		t.Fatal(err)
	}
	was := videoBusyFirst
	videoBusyFirst = 50 * time.Millisecond
	t.Cleanup(func() { videoBusyFirst = was })
	return b, New()
}

// A 429 on a video's status check is not the video failing: the answer says
// it is still being made and when to ask again (Retry-After), the vendor
// isn't asked again before then however often the caller asks, the next
// answer after it is the video's, and no account is rested for it.
func TestVideoStatusCheckBusyIsStillMaking(t *testing.T) {
	b, s := wbBusyFilming(t, 2, "1")
	code, obj, raw, _ := request(t, s, http.MethodPost, "/v1/videos", "application/json", `{"model":"workbuddy/kling-video-v3","prompt":"a magpie lands"}`)
	if code != 200 {
		t.Fatalf("create: %d %s", code, raw)
	}
	id, _ := obj["id"].(string)
	restingUntil.Lock()
	before := len(restingUntil.m)
	restingUntil.Unlock()

	code, _, raw, h := request(t, s, http.MethodGet, "/v1/videos/"+id, "", "")
	if code != http.StatusTooManyRequests || h.Get("Retry-After") != "1" || !strings.Contains(string(raw), "Too many requests") || !strings.Contains(string(raw), "still being made") {
		t.Fatalf("busy: %d %v %s", code, h, raw)
	}
	// asked again at once, the vendor isn't
	code, _, raw, h = request(t, s, http.MethodGet, "/v1/videos/"+id, "", "")
	if n, _ := strconv.Atoi(h.Get("Retry-After")); code != http.StatusTooManyRequests || n < 1 || !strings.Contains(string(raw), "ask again in") {
		t.Fatalf("held: %d %v %s", code, h, raw)
	}
	if n := len(b.checks()); n != 1 {
		t.Fatalf("the vendor was asked %d times inside its Retry-After", n)
	}
	restingUntil.Lock()
	rested := len(restingUntil.m)
	restingUntil.Unlock()
	if rested != before || s.resting("workbuddy") {
		t.Fatalf("a busy status check rested %d", rested-before)
	}

	// asked until it answers: busy once more, then the video's own
	deadline := time.Now().Add(20 * time.Second)
	for code != 200 && time.Now().Before(deadline) {
		code, obj, raw, _ = request(t, s, http.MethodGet, "/v1/videos/"+id, "", "")
		time.Sleep(20 * time.Millisecond)
	}
	if code != 200 || obj["status"] != "in_progress" {
		t.Fatalf("after the wait: %d %s", code, raw)
	}
	at := b.checks()
	if len(at) != 3 {
		t.Fatalf("the vendor was asked %d times, not 3", len(at))
	}
	for i := 1; i < len(at); i++ {
		if d := at[i].Sub(at[i-1]); d < 900*time.Millisecond {
			t.Fatalf("asked again %v after a Retry-After of 1 s", d)
		}
	}
	code, obj, raw, _ = request(t, s, http.MethodGet, "/v1/videos/"+id, "", "")
	if code != 200 || obj["status"] != "completed" {
		t.Fatalf("done: %d %s", code, raw)
	}
}

// The gateway's own image server asks after a video no more often than
// WorkBuddy's CLI does (every 5 s), and the gateway grows a busy vendor's
// wait from there.
func TestVideoPollsNoFasterThanWorkBuddysCLI(t *testing.T) {
	if videoBusyFirst < 5*time.Second {
		t.Fatalf("a video is asked after every %v after a busy answer", videoBusyFirst)
	}
	var h videoHolds
	now := time.Now()
	var waits []time.Duration
	for range 6 {
		waits = append(waits, h.busy("v", 0, now))
	}
	if waits[0] != 5*time.Second || waits[1] != 10*time.Second || waits[5] != videoBusyMost {
		t.Fatalf("waits %v", waits)
	}
	if w := h.busy("v", 2*time.Minute, now); w != 2*time.Minute {
		t.Fatalf("the vendor's own wait is %v, not 2m", w)
	}
	h.answered("v")
	if w := h.busy("v", 0, now); w != 5*time.Second {
		t.Fatalf("after an answer the wait starts again at %v", w)
	}
}
