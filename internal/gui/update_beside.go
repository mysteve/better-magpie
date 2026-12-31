package gui

import (
	"context"
	"time"

	"github.com/yetone/magpie/internal/gateway"
)

// restartBeside answers the gateway's RestartPath: `magpie update`, run in
// a terminal (gaubeebangeel on X: an agent this gateway serves, at 4am),
// put version in where this magpie runs from. Before, the app ran on as
// the old version until someone quit and reopened it, which cut what the
// agents had in flight. It now restarts into it as Settings' AutoRestart
// does: at once when the restart cuts nothing short (on a Mac or Linux it
// hands the gateway over, so the agent's own requests go on), else once
// that is done (waitIdle). A magpie that wasn't the one replaced (another
// copy) stays as it is.
func (u *updater) restartBeside(version string) gateway.RestartReply {
	return u.restartBesideWith(version, false, false)
}

// restartBesideAsked is restartBeside for the ask of `magpie update`: a
// wait is bounded by restartDrain, where the app's own look at the disk
// (followReplaced) waits as long as Settings' AutoRestart does.
func (u *updater) restartBesideAsked(version string) gateway.RestartReply {
	return u.restartBesideWith(version, false, true)
}

// restartBesideNow is restartBeside for `magpie update --force`: it
// restarts at once, whatever is in flight and whether or not a window is
// in use.
func (u *updater) restartBesideNow(version string) gateway.RestartReply {
	return u.restartBesideWith(version, true, false)
}

func (*updater) restartBesideWith(string, bool, bool) gateway.RestartReply {
	return gateway.RestartReply{State: "unsupported"}
}

// replacedTick is how often followReplaced looks at what is on disk; tests
// shorten it.
var replacedTick = 5 * time.Second

func (*updater) followReplaced(context.Context) {}
