package update

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// Hook is the update webhook a magpie in a container calls in place of
// replacing itself (Settings' UpdateHook; Sunwuyuan on Discord): Watchtower's
// /v1/update, a Portainer or Dokploy redeploy webhook, or the user's own
// script, which pulls the new image and recreates the container. URL and
// Token are secrets: only Host is ever said or logged.
type Hook struct {
	URL, Token string
	// Env: the hook is MAGPIE_UPDATE_HOOK's, Settings naming none
	Env bool
}

// Ignore both environment and stored hooks, including on headless servers.
func UpdateHook() Hook              { return Hook{} }
func HookOf(settings.Settings) Hook { return Hook{} }

// On is whether a hook is set.
func (h Hook) On() bool { return h.URL != "" }

// Host is what may be said of the hook: its host and port, never its
// login, path or query, which may hold its key.
func (h Hook) Host() string {
	u, err := url.Parse(h.URL)
	if err != nil {
		return ""
	}
	return u.Host
}

// hookWait is how long the hook is waited for. Watchtower's /v1/update
// answers once it has pulled the image and recreated the containers, this
// one among them, so its answer may never come: the container is gone
// first.
var hookWait = 3 * time.Minute

// HookError is a hook that failed: Code its HTTP status when it answered,
// Timeout when it didn't in hookWait, else Detail is why it couldn't be
// reached. None names the hook's path, query or token.
type HookError struct {
	Host    string
	Code    int
	Timeout bool
	Detail  string
}

func (e *HookError) Error() string {
	switch {
	case e.Code != 0:
		return fmt.Sprintf("the update webhook at %s answered %d %s", e.Host, e.Code, http.StatusText(e.Code))
	case e.Timeout:
		return fmt.Sprintf("the update webhook at %s didn't answer in %s; the update may still be under way there", e.Host, hookWait)
	}
	return fmt.Sprintf("couldn't reach the update webhook at %s: %s", e.Host, e.Detail)
}

func CallHook(context.Context, Hook, string, string) error { return ErrDisabled }

// HookState is the last call of the hook, which every page shows: State is
// "sending", "sent" or "error" (Err), for Version, at At.
type HookState struct {
	Version string
	State   string
	Err     *HookError
	At      time.Time
}

var hookNow struct {
	sync.Mutex
	HookState
}

// HookNow is the last call of the hook this process made.
func HookNow() HookState {
	hookNow.Lock()
	defer hookNow.Unlock()
	return hookNow.HookState
}

// hookAgain is how long a failed call waits before one nobody clicked
// (FireHook's again false) tries it again.
const hookAgain = 30 * time.Minute

func FireHook(Hook, string, string, bool) bool { return false }
