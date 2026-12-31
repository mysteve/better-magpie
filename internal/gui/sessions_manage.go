package gui

import (
	"errors"
	"net/http"
	"slices"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/sessions"
	"github.com/yetone/magpie/internal/usage"
)

// The Sessions page: every session of an agent, by folder, to pick up again
// or delete. A delete moves the session's files into magpie's trash, and a
// restore moves them back. Only the reader's Delete forever or Empty trash
// erases what is in the trash; nothing is erased by itself.

// listedGateway are the gateway sessions the session lists show: not those
// deleted here (sessions.DeleteGateway) and not used since.
func listedGateway(gs []usage.GatewayLast) []usage.GatewayLast {
	hidden := sessions.GatewayHidden()
	out := gs[:0:0]
	for _, g := range gs {
		if !hidden(g.Agent, g.ID, g.Last) {
			out = append(out, g)
		}
	}
	return out
}

func agentLooks() map[string]agent.Look {
	out := map[string]agent.Look{}
	for _, a := range looksAll() {
		out[a.ID] = a
	}
	return out
}

// looksAll are agent.Looks, then the clients the user named
// (namedClients) that no agent there is: what Sessions draws a session's
// agent by.
func looksAll() []agent.Look {
	known := agent.Looks()
	named := namedClients()
	if len(named) == 0 {
		return known
	}
	out := slices.Clone(known)
	for _, n := range named {
		if !slices.ContainsFunc(known, func(a agent.Look) bool { return a.ID == n.ID }) {
			out = append(out, n)
		}
	}
	return out
}

func sessionManageRoutes(mux *http.ServeMux, w Windows) {
	// speeds: each session's output speed now (gateway.Speeds), for the
	// page's curves while it is open. Not under /api/sessions, which
	// holds the session files' warm-up for a page that reads them: this
	// is asked every second and reads none.
	mux.HandleFunc("GET /api/speeds", func(rw http.ResponseWriter, r *http.Request) {
		sp := []gateway.Speed{}
		if gw := served.Load(); gw != nil {
			sp = append(sp, gw.Speeds()...)
		}
		writeJSON(rw, sp)
	})
}

// forgetStats has the Usage page's session stats read again: a session
// deleted or restored changes them.
func forgetStats() {
	statsMemo.Lock()
	statsMemo.m = nil
	statsMemo.Unlock()
}

type RefusedSession struct {
	ID     string `json:"id"`
	Error  string `json:"error"`
	Active bool   `json:"active"`
}

// DeletedSessions is what a delete did.
type DeletedSessions struct {
	Deleted []string         `json:"deleted"`
	Refused []RefusedSession `json:"refused"`
}

// deleteSessions moves the agent's sessions named to magpie's trash, one by
// one; one still being written is left, and said so. One seen only through
// the gateway has what magpie keeps of it moved there.
func deleteSessions(agentID string, ids []string) DeletedSessions {
	// the gateway sessions as listed: those with no native session
	native := sessions.NativeIDs(map[string]bool{agentID: true})[agentID]
	listed := map[string]usage.GatewayLast{}
	// every gateway session by its key, whose record a native
	// session's delete hides (sessions.DeleteSeen)
	seen := map[string]bool{}
	for _, g := range listedGateway(usage.GatewayLasts()) {
		seen[g.Agent+"|"+g.ID] = true
		if g.Agent == agentID && !native[g.ID] {
			listed[g.ID] = g
		}
	}
	out := DeletedSessions{Deleted: []string{}, Refused: []RefusedSession{}}
	for _, id := range ids {
		var err error
		if g, ok := listed[id]; ok {
			_, err = sessions.DeleteGateway(g.Agent, g.ID, g.ID, g.Last)
		} else if sessions.Forgettable(agentID) {
			// an uninstalled agent's rows of a database magpie only
			// reads: they leave the list, its files are not touched
			_, err = sessions.Forget(agentID, id)
		} else if !sessions.Deletable(agentID) {
			err = errors.New("magpie can't delete this agent's sessions")
		} else {
			_, err = sessions.DeleteSeen(agentID, id, func(key string) bool { return seen[key] })
		}
		if err != nil {
			out.Refused = append(out.Refused, RefusedSession{ID: id, Error: err.Error(), Active: errors.Is(err, sessions.ErrActive)})
			continue
		}
		out.Deleted = append(out.Deleted, id)
	}
	forgetStats()
	return out
}

// TrashAgentSessions moves every session magpie lists of the agent to its
// trash, as the Sessions page's delete does with each: its own sessions,
// and those seen only through the gateway. An agent's CLI uninstalled from
// magpie takes them along when the user asks (haha1897 on X).
func TrashAgentSessions(agentID string) DeletedSessions {
	var ids []string
	have := map[string]bool{}
	for _, m := range sessions.ListAgent(agentID) {
		if !have[m.ID] {
			have[m.ID] = true
			ids = append(ids, m.ID)
		}
	}
	native := sessions.NativeIDs(map[string]bool{agentID: true})[agentID]
	for _, g := range listedGateway(usage.GatewayLasts()) {
		if g.Agent == agentID && !native[g.ID] && !have[g.ID] {
			have[g.ID] = true
			ids = append(ids, g.ID)
		}
	}
	return deleteSessions(agentID, ids)
}
