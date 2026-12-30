package sessions

// Gateway conversations are a separate, opt-in local store, not native agent
// files or the usage ledger. IDs are hashed before they become path components.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

const gatewayTurnMax = 1 << 20

// gatewaySessionMax is the default store limit (256 MiB), kept for quota tests.
// A session's own day file follows settings.GatewayKeepBytes() rather than
// staying capped at this default when the user raises or removes the limit.
const gatewaySessionMax = 256 << 20

// gatewayCutoff is the oldest a recorded turn may be at now, as the user
// set (settings.GatewayKeepDays); the zero time when they are kept for
// ever.
func gatewayCutoff(now time.Time) time.Time { return now.Add(-7 * 24 * time.Hour) }

// gatewayDayGone says whether a day's folder (its UTC date) is all
// before cutoff.
func gatewayDayGone(day string, cutoff time.Time) bool {
	if cutoff.IsZero() {
		return false
	}
	date, err := time.Parse(time.DateOnly, day)
	return err == nil && !date.Add(24*time.Hour).After(cutoff)
}

// gatewayDays are the day folders of root that may hold turns after
// cutoff, newest first.
func gatewayDays(root string, cutoff time.Time) ([]string, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var days []string
	for _, e := range entries {
		if _, err := time.Parse(time.DateOnly, e.Name()); err == nil && e.IsDir() && !gatewayDayGone(e.Name(), cutoff) {
			days = append(days, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	return days, nil
}

var gatewayMu sync.Mutex

// GatewayTurn is one captured client-facing exchange. Input may include replayed
// history; Output is only this request's reply. It is not a native session.
// Kind is what a call the agent made for itself is (a compaction, a title,
// a guardian review, a subagent's turn…), "" for a turn the user asked:
// recorded since the search of what the user typed (SearchGatewayTyped).
type GatewayTurn struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Time    time.Time `json:"time"`
	Model   string    `json:"model"`
	Status  int       `json:"status"`
	Kind    string    `json:"kind,omitempty"`
	Input   []Part    `json:"input"`
	Output  []Part    `json:"output"`
	Cut     bool      `json:"cut,omitempty"`
	// History counts non-system parts retained before the new question
	// when the input budget cut the replayed history short.
	History int `json:"history,omitempty"`
}

func gatewayDir() string { return filepath.Join(settings.Dir(), "gateway-conversations") }

func gatewayIdentity(agent, id string) string {
	b, _ := json.Marshal([]string{agent, id})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// gatewayPartBudget is what each direction of a turn keeps, so history
// cannot crowd out the reply.
const gatewayPartBudget = 64 << 10

// HasGatewayConversations says whether any gateway conversation text is kept,
// so the Sessions page offers to delete it only when there is something to
// delete. A folder that can't be read counts as holding some: the reader can
// still ask to clear it.
func HasGatewayConversations() bool {
	if paths, _ := gatewayTrashFiles(); len(paths) > 0 {
		return true
	}
	errFound := errors.New("found")
	err := filepath.WalkDir(gatewayDir(), func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			return errFound
		}
		return nil
	})
	return err != nil && !errors.Is(err, os.ErrNotExist)
}

// gatewayHistoryMatch reports whether kept is a prefix of previous, allowing
// the final retained history part to be a budget-truncated prefix of the full
// part recorded earlier.
func gatewayHistoryMatch(kept, previous []Part) bool {
	if len(kept) == 0 || len(kept) > len(previous) {
		return false
	}
	if !slices.Equal(kept[:len(kept)-1], previous[:len(kept)-1]) {
		return false
	}
	a, b := kept[len(kept)-1], previous[len(kept)-1]
	if a == b {
		return true
	}
	if a.Cut <= b.Cut || !strings.HasPrefix(b.Text, a.Text) {
		return false
	}
	a.Text, a.Cut = b.Text, b.Cut
	return a == b
}

// gatewayEach tells fn each turn recorded of agent's session id since
// cutoff, file by file newest day first, until fn returns false; cut when a
// file ended on a line not yet whole. gatewayMu is held.
func gatewayEach(agent, id string, cutoff time.Time, fn func(GatewayTurn) bool) (cut bool, err error) {
	return gatewayEachOrder(agent, id, cutoff, true, fn)
}

// gatewayEachOrder streams recorded turns for agent/id since cutoff either
// newest day first (newestFirst) or chronologically (oldest day first, with
// any legacy per-turn .json files merged in timestamp order with turns.jsonl).
// gatewayMu is held.
func gatewayEachOrder(agent, id string, cutoff time.Time, newestFirst bool, fn func(GatewayTurn) bool) (cut bool, err error) {
	days, err := gatewayDays(gatewayDir(), cutoff)
	if err != nil {
		return false, err
	}
	if !newestFirst {
		slices.Reverse(days)
	}
	more := true
	keep := func(turn GatewayTurn) {
		if more && turn.Agent == agent && turn.Session == id && !turn.Time.Before(cutoff) {
			more = fn(turn)
		}
	}
	ident := gatewayIdentity(agent, id)
	for _, day := range days {
		if !more {
			break
		}
		dir := filepath.Join(gatewayDir(), day, ident)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return cut, err
		}
		var legacyPaths []string
		var jsonlPath string
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			switch {
			case e.Name() == "turns.jsonl":
				jsonlPath = filepath.Join(dir, e.Name())
			case strings.HasSuffix(e.Name(), ".json"):
				legacyPaths = append(legacyPaths, filepath.Join(dir, e.Name()))
			}
		}
		var legacy []GatewayTurn
		for _, path := range legacyPaths {
			f, err := os.Open(path)
			if err != nil {
				return cut, err
			}
			data, err := io.ReadAll(io.LimitReader(f, gatewayTurnMax+1))
			f.Close()
			var turn GatewayTurn
			if err == nil && (len(data) > gatewayTurnMax || json.Unmarshal(data, &turn) != nil) {
				err = errors.New("unreadable gateway conversation")
			}
			if err != nil {
				return cut, err
			}
			if turn.Agent == agent && turn.Session == id && !turn.Time.Before(cutoff) {
				legacy = append(legacy, turn)
			}
		}
		if !newestFirst && len(legacy) > 1 {
			sort.SliceStable(legacy, func(i, j int) bool { return legacy[i].Time.Before(legacy[j].Time) })
		}
		li := 0
		if jsonlPath != "" {
			f, err := os.Open(jsonlPath)
			if err != nil {
				return cut, err
			}
			info, err := f.Stat()
			if err != nil {
				f.Close()
				return cut, err
			}
			end, err := gatewayCompleteSize(f, info.Size())
			if err != nil {
				f.Close()
				return cut, err
			}
			cut = cut || end != info.Size()
			scan := bufio.NewScanner(io.LimitReader(f, end))
			scan.Buffer(make([]byte, 64<<10), gatewayTurnMax+1)
			for more && scan.Scan() {
				var turn GatewayTurn
				if json.Unmarshal(scan.Bytes(), &turn) != nil {
					f.Close()
					return cut, errors.New("unreadable gateway conversation")
				}
				if !newestFirst {
					for more && li < len(legacy) && !turn.Time.Before(legacy[li].Time) {
						keep(legacy[li])
						li++
					}
				}
				keep(turn)
			}
			err = scan.Err()
			f.Close()
			if err != nil {
				return cut, err
			}
		}
		for more && li < len(legacy) {
			keep(legacy[li])
			li++
		}
	}
	return cut, nil
}

// readGatewayParts streams every part recorded of agent's session id in
// chronological order, deduplicating replayed history prefixes, until fn
// returns false. It does not drop older turns or cap total characters, so
// pagination, search, turn counting and Markdown export all read the whole
// recorded conversation.
func readGatewayParts(agent, id string, fn func(in bool, p Part) bool) (captured int, cut bool, err error) {
	if agent == "" || id == "" {
		return 0, false, errors.New("no such session")
	}
	cutoff := gatewayCutoff(time.Now())
	gatewayMu.Lock()
	defer gatewayMu.Unlock()
	var previous, system []Part
	fileCut, err := gatewayEachOrder(agent, id, cutoff, false, func(turn GatewayTurn) bool {
		captured++
		cut = cut || turn.Cut
		// Context is kept independently because it is repeated before every
		// request's conversation, rather than being a new conversational turn.
		var context, input []Part
		for _, p := range turn.Input {
			if p.Role == "system" {
				context = append(context, p)
			} else {
				input = append(input, p)
			}
		}
		if !slices.Equal(context, system) {
			for _, p := range context {
				if !fn(true, p) {
					return false
				}
			}
			system = context
		}
		fresh := input
		matched := false
		if len(previous) > 0 && len(input) >= len(previous) && slices.Equal(input[:len(previous)], previous) {
			fresh = input[len(previous):]
			matched = true
		} else if n := turn.History; n > 0 && n <= len(input) && gatewayHistoryMatch(input[:n], previous) {
			fresh = input[n:]
			matched = true
		}
		for _, p := range fresh {
			// a turn WorkBuddy (or Cursor) sends as its context and the
			// user's words in one block, as in its own files (wbTyped)
			parts := []Part{p}
			if p.Role == "user" && p.Kind == "text" && strings.HasPrefix(strings.TrimSpace(p.Text), "<") {
				if split, ok := wbSplit(p.Text); ok {
					parts = split
				}
			}
			for _, p := range parts {
				if !fn(true, p) {
					return false
				}
			}
		}
		for _, p := range turn.Output {
			if !fn(false, p) {
				return false
			}
		}
		if matched {
			previous = append(append(previous, fresh...), turn.Output...)
		} else {
			previous = append(slices.Clone(input), turn.Output...)
		}
		return true
	})
	return captured, cut || fileCut, err
}

// GatewayTranscript reads captured exchanges in chronological order. Remove
// only matching history prefixes, never equal text found elsewhere in a chat.
func GatewayTranscript(agent, id string) (Transcript, error) {
	return GatewayTranscriptAfter(agent, id, 0)
}

// GatewayTranscriptAfter is GatewayTranscript from the part after the
// first after it keeps, numbered as TranscriptAfter numbers a file's
// parts, and From says after: the rest of a session whose read stopped
// at transcriptMax. Tail says that read stopped there, so a read from
// Next gives more; Cut is also true when a recorded part or partial line
// was clipped on disk.
func GatewayTranscriptAfter(agent, id string, after int) (Transcript, error) {
	out := Transcript{Parts: []Part{}, Source: "gateway", From: max(0, after)}
	i := 0
	captured, cut, err := readGatewayParts(agent, id, func(in bool, p Part) bool {
		if _, ok := keep(p); !ok {
			return true
		}
		i++
		if i <= after {
			return true
		}
		if !out.add(in, p) {
			out.Tail = true
			return false
		}
		return true
	})
	out.Captured = captured
	out.Cut = out.Cut || cut
	return out, err
}

// GatewayTranscriptAt is TranscriptAt for a session magpie's gateway recorded,
// starting near the first part matching needle when it falls past transcriptMax.
func GatewayTranscriptAt(agent, id, needle string) (Transcript, error) {
	if needle == "" {
		return GatewayTranscript(agent, id)
	}
	at, saidAt, n, size, sizeAt, saidSize := -1, -1, 0, 0, 0, 0
	if _, _, err := readGatewayParts(agent, id, func(_ bool, p Part) bool {
		p, ok := keep(p)
		if !ok {
			return true
		}
		if searched(p) {
			if _, hit := hitIn(p, needle); hit {
				if at < 0 {
					at, sizeAt = n, size
				}
				if said(p) && saidAt < 0 {
					saidAt, saidSize = n, size
				}
			}
		}
		n++
		size += len(p.Text)
		return saidAt < 0
	}); err != nil {
		return Transcript{Parts: []Part{}, Source: "gateway"}, err
	}
	if saidAt >= 0 {
		at, sizeAt = saidAt, saidSize
	}
	if at < 0 || sizeAt < transcriptMax {
		return GatewayTranscript(agent, id)
	}
	return GatewayTranscriptAfter(agent, id, max(0, at-transcriptLead))
}

// GatewayTurnsOf counts user turns across the whole recorded gateway session,
// and those among the first before parts kept (mirroring TurnsOf).
func GatewayTurnsOf(agent, id string, before int) (all, inBefore int, err error) {
	i := 0
	_, _, err = readGatewayParts(agent, id, func(_ bool, p Part) bool {
		p, ok := keep(p)
		if !ok {
			return true
		}
		if turn(p) {
			all++
			if i < before {
				inBefore++
			}
		}
		i++
		return true
	})
	return all, inBefore, err
}

// GatewayCounted fills Turns and TurnsBefore when t holds only part of a
// recorded gateway session (it stopped at Tail or starts past From).
func GatewayCounted(agent, id string, t Transcript) (Transcript, error) {
	if !t.Tail && t.From <= 0 {
		return t, nil
	}
	all, before, err := GatewayTurnsOf(agent, id, t.From)
	if err != nil {
		return t, err
	}
	t.Turns, t.TurnsBefore = all, before
	return t, nil
}

func gatewayCompleteSize(f *os.File, size int64) (int64, error) {
	if size == 0 {
		return 0, nil
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], size-1); err != nil {
		return 0, err
	}
	if last[0] == '\n' {
		return size, nil
	}
	n := min(size, int64(gatewayTurnMax+1))
	tail := make([]byte, int(n))
	if _, err := f.ReadAt(tail, size-n); err != nil {
		return 0, err
	}
	if i := bytes.LastIndexByte(tail, '\n'); i >= 0 {
		return size - n + int64(i) + 1, nil
	}
	if n == size {
		return 0, nil
	}
	return 0, errors.New("unreadable gateway conversation")
}

func gatewayAsked(parts []Part) []int {
	var asked []int
	said := false
	for i := len(parts) - 1; i >= 0 && parts[i].Role == "user"; i-- {
		if parts[i].Kind == "text" {
			asked = append(asked, i)
			said = said || strings.TrimSpace(parts[i].Text) != ""
		}
	}
	if !said {
		return nil
	}
	return asked
}
