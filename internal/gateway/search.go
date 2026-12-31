package gateway

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

const advisorRounds = 6

const heldAdvisorRounds = 5 * advisorRounds

func oneCallARound(p provider.Provider) bool {
	id := p.PluginProvider()
	return id == "agy-cli" || id == "agy-tui"
}

type searchForKey struct{}

// CallFor is the request a call magpie made on its own was made for: its
// agent, and the model that agent asked for.
type CallFor struct {
	Agent string `json:"agent"`
	Model string `json:"model"`
	// Unknown, on an image's description, is that the model was counted
	// text-only because nothing magpie knows says whether it sees images
	// (blindTo), not because its list or the user says it takes text only.
	// The Routing view says which, so a user whose model does see knows
	// to say so (#1287).
	Unknown bool `json:"unknown,omitempty"`
	// Missing, on an image's description, is the Image recognition model
	// the user picked in Settings that magpie can't find any more: the
	// model that described is the one magpie picks in its place
	// (VisionMissing), and the Routing view names both.
	Missing string `json:"missing,omitempty"`
	// MCP, on a web search or an image's description, is that the agent
	// called magpie's MCP server (SearchMCPPath, VisionMCPPath) itself, or
	// its search in Firecrawl's shape (FirecrawlSearchPath), for no model
	// of magpie's.
	MCP bool `json:"mcp,omitempty"`
	// Instead, on a web search, is the searcher asked first that failed
	// or found nothing (Why, NothingFound): the searcher that did search
	// was the next one magpie tried in its place, and the Routing view
	// says so. Picked is that the first was the one picked in Settings.
	// A fallback that said nothing read as magpie ignoring the pick
	// (Gearclickist on Discord: Grok picked, Codex's model searched).
	// NotSearched is that the first answered without searching at all
	// (errNotSearched), apart from searching and naming no page.
	Instead      string `json:"instead,omitempty"`
	Why          string `json:"why,omitempty"`
	NothingFound bool   `json:"nothingFound,omitempty"`
	NotSearched  bool   `json:"notSearched,omitempty"`
	Picked       bool   `json:"picked,omitempty"`
}

func searchesItself(p provider.Provider, proto provider.Protocol) bool {
	// a relay said to search (#359), and a plugin whose config hook says
	// its upstream does (#2027), on an API it has an address for: one with
	// only a Chat address is a plugin's (chatPluginSearches), never a
	// custom provider's. Another sign-in's Searches is never read.
	saidTo := saidToSearch(p) && (proto == provider.Anthropic || proto == provider.Responses) && p.Base(proto) != "" ||
		proto == provider.Chat && chatPluginSearches(p)
	if p.Account != nil {
		// Grok by its id: moved to its plugin, its account is the plugin's;
		// its plugin beside the built-in (grok-plugin) by the plugin's id.
		// Copilot's /responses runs web_search itself for every model it
		// serves there: gpt-5.3-codex, gpt-5.4-mini, gpt-6-luna, grok-4.7
		// and mai-code-1.1-flash each answered a request offering it with
		// web_search_call items and cited pages (2026-10-17, a real
		// account). Translated for magpie's search instead, Codex's every
		// turn on Copilot lost the relay (echo_ts on Discord).
		return (p.Account.Agent == "codex" || p.Account.Agent == "copilot" || p.ID == "grok" || p.PluginProvider() == "grok") && proto == provider.Responses ||
			p.IsPlugin() && saidTo
	}
	if saidTo {
		return true
	}
	return slices.Contains(searchHosts[proto], provider.HostOf(p.Base(proto)))
}

// saidToSearch is a provider said to search the web by itself: by the
// user (Searches, #359), or by the partner it was added from
// (provider.PresetSearches: CoreCode runs both web_search tools, and Joe
// asked for it to be on with nothing set). A plugin's Searches is its
// config hook's.
func saidToSearch(p provider.Provider) bool {
	return p.Searches || provider.PresetSearches(p)
}

// chatPluginSearches is whether p is a plugin provider whose only API is
// chat completions and whose config hook says its upstream runs a client's
// web search by itself (Cursor's, feature-detected via magpie.chatSearches).
func chatPluginSearches(p provider.Provider) bool {
	return p.IsPlugin() && p.Searches && p.Base(provider.Chat) != "" &&
		p.Base(provider.Anthropic) == "" && p.Base(provider.Responses) == "" &&
		p.Base(provider.Gemini) == "" && p.Base(provider.CodeAssist) == ""
}

// googleAccount is a Google sign-in, Gemini CLI's or Antigravity's, which
// asks Code Assist; a plugin's is left to the plugin.
func googleAccount(p provider.Provider) bool {
	return p.Account != nil && (p.Account.Agent == "gemini" || p.Account.Agent == "antigravity") && !p.IsPlugin()
}

// codeAssistSearches is whether model, on a Google sign-in, searches with
// Google by itself: Gemini runs googleSearch on Code Assist, but not beside
// function tools — Antigravity turns the two down together, 400 "Please
// enable tool_config.include_server_side_tool_invocations to use Built-in
// tools with Function calling", with that flag set in toolConfig too — so
// only a request that declares none (searchesFor). One that does is given
// magpie's search, which the account answers itself (ownSearcher, #757).
func codeAssistSearches(p provider.Provider, proto provider.Protocol, model string) bool {
	return proto == provider.CodeAssist && (googleAccount(p) || googlePlugin(p)) && searchModel(model)
}

// googlePlugin is a plugin whose models are spoken to on Code Assist
// (its npm @ai-sdk/google) at Google's own host: the Antigravity plugin's
// account asks daily-cloudcode-pa.googleapis.com, which runs googleSearch
// for Gemini as a built-in Google sign-in's Code Assist does. Left to
// magpie's search, a Gemini client's googleSearch never reached it, and
// the web_search function magpie offered in its place kept the client's
// URL context out too (daoche_wuzui on X). A plugin at another host is
// not known to.
func googlePlugin(p provider.Provider) bool {
	if !p.IsPlugin() || p.Base(provider.CodeAssist) == "" {
		return false
	}
	h := strings.ToLower(provider.HostOf(p.PluginAPI()))
	return h == "googleapis.com" || strings.HasSuffix(h, ".googleapis.com")
}

// geminiKeySearches is a provider asked with a key at Google AI Studio's
// Gemini API, the Google Gemini preset's beside its OpenAI-compatible one
// (provider.AIStudioGemini; cocoasoda on Discord): Gemini runs googleSearch
// there for a request that declares no function, as on Code Assist. One
// that does — Codex's every turn, Claude Code's — is given magpie's search,
// which the provider answers itself (searchesOwn), so the searches spend
// the user's own Gemini API credit. No other vendor's API is read as one.
func geminiKeySearches(p provider.Provider) bool {
	return p.Account == nil && !p.IsPlugin() && !p.IsVertex() && searchesItself(p, provider.Gemini)
}

// searchModel is a model Code Assist runs googleSearch for: Gemini's, not
// Claude's or GPT-OSS's on Antigravity, nor an image model.
func searchModel(model string) bool {
	l := strings.ToLower(model)
	return strings.Contains(l, "gemini") && !catalog.DrawsID(l)
}

// searchesFor is searchesItself for one request: a Google sign-in's Gemini
// searches by itself only for a request without function tools.
func searchesFor(p provider.Provider, proto provider.Protocol, model string, req *Request) bool {
	if proto == provider.Gemini && geminiKeySearches(p) {
		return searchModel(model) && (len(req.Tools) == 0 || req.ToolChoice == "none")
	}
	if searchesModel(p, proto, model) {
		return true
	}
	return codeAssistSearches(p, proto, model) && (len(req.Tools) == 0 || req.ToolChoice == "none")
}

// searchesModel is searchesItself for one model: a Remote magpie searches
// for the models its list says it does, on any API (search_remote.go), and
// a plugin's upstream for the models it marks (searchTool: the Command
// Code plan's, #1836), on their Anthropic or Responses API.
func searchesModel(p provider.Provider, proto provider.Protocol, model string) bool {
	return searchesItself(p, proto) || proto != provider.Gemini && remoteSearch(p, model) != "" || modelSearches(p, proto, model) ||
		provider.PluginSearchTool(p, proto, model)
}

// searchModels are the models a provider runs web_search for only for some
// of its models, by API: Command Code's Provider API passes the tool on to
// the model's vendor, and 12 of its 87 models search (M3chD09's run of all
// of them, #1590); the rest take the tool and don't search, or have it
// stripped, so they keep magpie's searcher. Its Claude models search on
// Messages only, the others on Responses only.
var searchModels = map[string]map[provider.Protocol][]string{
	"commandcode": {
		provider.Anthropic: {"claude-sonnet-5-5", "claude-haiku-5-5"},
		provider.Responses: {"gpt-6-luna", "gpt-5.6-sol", "gpt-5.6-luna",
			"meta/muse-spark-1.2", "meta/muse-spark-1.2-contributor", "meta/muse-spark-1.3", "meta/muse-spark-1.3-contributor",
			"xai/grok-4.5", "xai/grok-4.6", "xai/grok-4.7"},
	},
}

// searchModelsHosts are searchModels' providers by host, for one added by
// hand rather than from the preset.
var searchModelsHosts = map[string]string{"api.commandcode.ai": "commandcode"}

// modelSearches is whether a provider of searchModels searches by itself
// for model on proto. Command Code refuses every built-in tool under its
// zero-data-retention header (x-cmd-zdr: cmd_zdr_unsupported_tool), so a
// provider sent that header searches for none.
func modelSearches(p provider.Provider, proto provider.Protocol, model string) bool {
	if p.Account != nil || p.Base(proto) == "" {
		return false
	}
	id := p.Preset
	if _, ok := searchModels[id]; !ok {
		id = searchModelsHosts[provider.HostOf(p.Base(proto))]
	}
	for k, v := range p.Headers {
		if strings.EqualFold(k, "x-cmd-zdr") && strings.TrimSpace(v) != "" && v != "0" {
			return false
		}
	}
	return slices.Contains(searchModels[id][proto], model)
}

// modelSearchesAny is whether model of p searches by itself on one of
// p's APIs (modelSearches), where the gateway sends a search for it.
func modelSearchesAny(p provider.Provider, model string) bool {
	return slices.ContainsFunc(p.Speaks(), func(proto provider.Protocol) bool { return modelSearches(p, proto, model) })
}

// pluginSearches is whether p's plugin says model searches the web by
// itself when asked in plain words (m.searches, as catalog.Model's
// WebSearch "native"): the gateway asks it with no search tool, and takes
// what it says with the links in it (searchWith).
func pluginSearches(p provider.Provider, model string) bool {
	if !p.IsPlugin() {
		return false
	}
	i := slices.IndexFunc(p.Available(), func(m catalog.Model) bool { return m.ID == model })
	return i >= 0 && p.Available()[i].WebSearch == searchNative
}

// searchesAlone is whether model of p searches by itself where the rest
// of p's models don't: one of searchModels, or a plugin's it marks.
func searchesAlone(p provider.Provider, model string) bool {
	return modelSearchesAny(p, model) || pluginSearches(p, model)
}

// partSearcher is a provider of searchModels that searches by itself for
// those of its models alone, on no API for every model, or a plugin's
// that marks some of its models as ones that search (pluginSearches): one
// magpie may search with, with those models only (searchableModel).
// Command Code's searched for themselves but were left out of the
// searcher picker and magpie's own pick (01huadalang on Discord), and so
// was every plugin's, Trae's search model among them (01huadalang, 10-20).
func partSearcher(p provider.Provider) bool {
	if p.IsPlugin() {
		return slices.ContainsFunc(p.Available(), func(m catalog.Model) bool { return m.WebSearch == searchNative })
	}
	if p.Account != nil || slices.ContainsFunc([]provider.Protocol{provider.Anthropic, provider.Responses, provider.Chat}, func(proto provider.Protocol) bool { return searchesItself(p, proto) }) {
		return false
	}
	if _, ok := searchModels[p.Preset]; ok {
		return true
	}
	return slices.ContainsFunc(p.Speaks(), func(proto provider.Protocol) bool { return searchModelsHosts[provider.HostOf(p.Base(proto))] != "" })
}

// searchHosts are the APIs that search by themselves: OpenAI's, xAI's,
// DeepSeek's, Zhipu's, Z.ai's and Volcengine Ark's web_search tool
// (Zhipu's and Ark's on their Responses APIs only, DeepSeek's on its
// Responses and Anthropic APIs: their Chat APIs have no such tool; Ark's
// in the shape forArkSearch gives it), Anthropic's web_search_20250305 (DeepSeek's Anthropic
// API runs it too, answering web_search_tool_result blocks, #669),
// OpenRouter's web plugin, Gemini's googleSearch.
var searchHosts = map[provider.Protocol][]string{
	provider.Responses: {"api.openai.com", "api.x.ai", "api.deepseek.com", "open.bigmodel.cn", "api.z.ai", arkHost},
	provider.Anthropic: {"api.anthropic.com", "api.deepseek.com"},
	provider.Chat:      {"openrouter.ai"},
	provider.Gemini:    {"generativelanguage.googleapis.com"},
}

func askedOnlySearcher(p provider.Provider) bool {
	return p.IsPlugin() && provider.AskedOnly(p.PluginProvider())
}

func smallModel(p provider.Provider, keep func(catalog.Model) bool) string {
	id, _ := smallReady(p, keep, provider.Chat)
	return id
}

// smallReady is smallModel of the models routing would still find an
// account or key with allowance for, asked on from (spentModel), and
// ready true; else smallModel of them all, and ready false. A model out
// of its allowance is only picked when every other is (#1801: Image
// recognition kept describing with an account out of its allowance, each
// image refused 429), and so is one whose every account has to be signed
// in again (provider.SignInNeeded).
func smallReady(p provider.Provider, keep func(catalog.Model) bool, from provider.Protocol) (string, bool) {
	c, ready := smallReadyOf(p, smallCands(p, keep), from)
	return c.id, ready
}

// smallReadyOf is smallReady of cs, ranked as rankSmall ranks them: the
// first with allowance left, each asked in turn, else the first.
// spentModel weighs every account and key of the provider, and was asked
// of each of its models before one was picked: a quarter of
// AutoVision's allocations.
func smallReadyOf(p provider.Provider, cs []smallCand, from provider.Protocol) (smallCand, bool) {
	if len(cs) == 0 {
		return smallCand{}, false
	}
	now := time.Now()
	for _, c := range cs {
		if _, spent := spentModel(p, c.id, from, now); !spent {
			// every account of p signed out, none is asked: a Claude
			// sign-in Anthropic refused stayed Image recognition's first
			// pick, and each image failed on it (@freefcw on X)
			return c, !p.SignInNeeded()
		}
	}
	return cs[0], false
}

// smallCand is a model smallModel may pick, what it costs (input and
// output a million tokens, 1e9 when it has no price), and whether it is
// large: its name has none of a vendor's small-tier words (smallWords),
// as a provider's flagship has when the user enabled no small model on it.
type smallCand struct {
	id    string
	cost  float64
	large bool
}

// smallCands is the provider's models smallModel picks among, of those
// keep holds, in the order it picks them (rankSmall). What the user said
// of a model named in full (ImageOverride) is their word that the ID is
// the vendor's own, not one of the shapes guessed at below: their model
// stays in the pool though its ID carries a namespace colon (a relay's
// cn:deepseek-v4.1-flash, #4359) or one of the words, and keep has said
// whether it sees. Only their "it sees" lifts the guess: a "takes no
// images" says nothing of whether the ID is a vendor's model, and keeps
// the guess as it was. An ID that starts a group, a found group or, on a
// subscription, what magpie wrote into its agent, is magpie's own shape
// whatever the user said of it, and stays out.
func smallCands(p provider.Provider, keep func(catalog.Model) bool) []smallCand {
	return smallCandsOf(p, p.Exposed(), keep)
}

// smallCandsOf is smallCands of exposed, p.Exposed() as the caller read
// it.
func smallCandsOf(p provider.Provider, exposed []catalog.Model, keep func(catalog.Model) bool) []smallCand {
	var ms []catalog.Model
	s := provider.HeldSettings()
	for _, m := range exposed {
		if keep != nil && !keep(m) {
			continue
		}
		// a subscription's list can have what magpie wrote into its agent
		if strings.HasPrefix(m.ID, provider.GroupPrefix) || strings.HasPrefix(m.ID, provider.AutoPrefix) || (p.Account != nil && strings.Contains(m.ID, "/")) {
			continue
		}
		if sees, said := provider.ImageOverrideIn(s, p.ID, m.ID); !said || !sees {
			l := strings.ToLower(m.ID)
			if strings.ContainsAny(l, ":~") || slices.ContainsFunc([]string{"nano", "lite", "image", "audio", "tts", "embed", "free"}, func(w string) bool { return strings.Contains(l, w) }) {
				continue
			}
		}
		if m.ID == provider.CodexAutoReview {
			// Codex's reviewer, priced free for the reviews it runs, not
			// a model to ask anything else of
			continue
		}
		if m.Price == nil {
			// a subscription's list carries no prices: Codex's starts
			// with its flagship, gpt-6.1-sol, which every search and
			// every image was asked of while gpt-6-luna sat below it
			// (lucy_85908 on Discord). Its list price, as the Usage
			// page counts it, says which is the cheap one
			if pr, ok := p.ListPrice(m.ID); ok {
				m.Price = &pr
			}
		}
		ms = append(ms, m)
	}
	return rankSmall(ms)
}

// smallKept is the providers' smallCands, kept by provider.StampNow:
// AutoVision and the searcher's pick built every provider's list again
// each time they were asked, for every agent's list of models.
var smallKept stamped[smallKey, []smallCand]

// smallKey is what smallCands are of: a provider (an account's, by who is
// signed in) and which keep.
type smallKey struct {
	kind, id, agent, user, plan, home string
}

// keptSmallCands is smallCands, kept (smallKept); kind names keep, which
// must hold of a model by the model and the provider alone.
func keptSmallCands(p provider.Provider, kind string, keep func(catalog.Model) bool) []smallCand {
	k := smallKey{kind: kind, id: p.ID}
	if a := p.Account; a != nil {
		k.agent, k.user, k.plan, k.home = a.Agent, a.User, a.Plan, a.Home
	}
	// p is All's: its list as the catalog's entries read it this minute
	return smallKept.get(k, func() []smallCand { return smallCandsOf(p, p.KeptExposed(), keep) })
}

// smallWords name a vendor's small tier: GPT-6's is Luna, the list has
// no mini (#604).
var smallWords = []string{"haiku", "mini", "flash", "luna"}

// rankSmall is ms in the order smallModel picks them, each one's pick of
// those after it: on a router, a model of the big vendors first; then a
// small one; then the cheaper; then the one listed first.
func rankSmall(ms []catalog.Model) []smallCand {
	type ranked struct {
		smallCand
		router bool // of a vendor not big
	}
	rs := make([]ranked, len(ms))
	for i, m := range ms {
		v, _, ok := strings.Cut(m.ID, "/")
		// "gemini" has a "mini" in it, which made every Gemini small and
		// the first of them, a Pro, the one picked (#757)
		l := strings.ReplaceAll(strings.ToLower(m.ID), "gemini", "")
		cost := 1e9
		if m.Price != nil {
			cost = m.Price.Input + m.Price.Output
		}
		rs[i] = ranked{smallCand{m.ID, cost, !slices.ContainsFunc(smallWords, func(w string) bool { return strings.Contains(l, w) })},
			ok && !slices.Contains([]string{"anthropic", "openai", "google", "x-ai"}, v)}
	}
	slices.SortStableFunc(rs, func(a, b ranked) int {
		if c := falseFirst(a.router, b.router); c != 0 {
			return c
		}
		if c := falseFirst(a.large, b.large); c != 0 {
			return c
		}
		return cmp.Compare(a.cost, b.cost)
	})
	out := make([]smallCand, len(rs))
	for i, r := range rs {
		out[i] = r.smallCand
	}
	return out
}

// falseFirst orders false before true.
func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func freeToolName(tools []Tool, name, sep string) string {
	if !slices.ContainsFunc(tools, func(t Tool) bool { return t.Name == name }) {
		return name
	}
	taken := make(map[string]bool, len(tools))
	for i := range tools {
		taken[tools[i].Name] = true
	}
	for n := 2; ; n++ {
		if free := name + sep + strconv.Itoa(n); !taken[free] {
			return free
		}
	}
}

var errCantServe = errors.New("can't search now")

// cantServe is err, a searcher's own error, said to be errCantServe
// without changing what it says.
type cantServe struct{ error }

func (c cantServe) Unwrap() []error { return []error{c.error, errCantServe} }

type round func(ctx context.Context, req *Request) (<-chan Event, int, string)

// textCallRound is a round whose reply has the calls written into its
// text made calls (textCallSee), as the replies of the routes without a
// search have them (streamTranslated, forwardTranslated): every search
// route's every round passes here, whatever protocol the client asked
// on, and a model that writes its calls out had them reach the client
// as the text they were (#4562).
// The names are each round's own: a round can offer fewer tools than the
// first (advisorRounds).
func textCallRound(ask round) round {
	return func(ctx context.Context, req *Request) (<-chan Event, int, string) {
		names := textCallNames(req.Tools)
		in, status, msg := ask(ctx, req)
		if in == nil || names == nil {
			return in, status, msg
		}
		out := make(chan Event, 16)
		t := &textCallSee{names: names, see: func(ev Event) {
			select {
			case out <- ev:
			case <-ctx.Done():
			}
		}}
		go func() {
			defer close(out)
			defer brokeOn(ctx.Done(), "a reply with calls in its text", out)
			for ev := range in {
				select {
				case <-ctx.Done():
				default:
					t.event(ev)
				}
			}
			// a round that ended without its stop still hands on the
			// text held from a mark begun, as the routes without a
			// search do at their reply's end
			t.release()
		}()
		return out, status, msg
	}
}

func (s *Server) advisorReply(w http.ResponseWriter, r *http.Request, from provider.Protocol, p provider.Provider, req *Request, usage *Usage, ask round) (int, string) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	ctx = withAdviseFor(ctx, r.Header)
	q := *req
	q.Tools = slices.Clone(q.Tools)

	if q.Advisor != "" {
		withAdvisorTool(&q)
	}
	q.Messages = slices.Clone(q.Messages)
	ask = textCallRound(ask)
	first, status, msg := ask(ctx, &q)
	if first == nil {
		return writeError(w, from, status, msg), msg
	}
	events := make(chan Event, 16)
	go func() {
		defer close(events)
		defer brokeOn(ctx.Done(), "an advisor reply", events)
		s.advisorRounds(ctx, &q, oneCallARound(p), first, ask, events)
	}()
	req.toldTo(r, p)
	return relay(w, r, from, p.Name, req, events, usage, cancel, nil, func(string, string, bool) {})
}

// advisorRounds hands on the reply in, answering the searches and advisor
// calls it asks for and asking the model again, for at most advisorRounds
// rounds; a search asked for after them is answered searchLimitNote, and
// a reply that still asks ends the stream.
//
// A provider that hands its model's calls on one a round (held,
// oneCallARound) has heldAdvisorRounds. At the last, magpie's search tool
// is taken out, the note goes with that round's result, and the
// instructions gain searchSpentLine. Answered with the note alone, agy-cli
// held the rest of the batch: the next call was answered the note, the
// one after ended the stream, and the client had a turn with no text
// (#7264). With the tool gone alone, agy refused the held calls and the
// turn went quiet. Changed instructions end the held turn: the plugin
// starts a session with the history, every search beside its result, and
// the model answers from them. A model that asks once more is answered the
// note; asked again, the reply ends with an error, not with nothing.
func (s *Server) advisorRounds(ctx context.Context, q *Request, held bool, in <-chan Event, ask round, out chan<- Event) {
	rounds := advisorRounds
	if held {
		rounds = heldAdvisorRounds
	}
	send := func(ev Event) bool {
		select {
		case out <- ev:
			return true
		case <-ctx.Done():
			return false
		}
	}
	var before, this Usage
	started, said := false, false
	ours := func(name string) bool {
		return q.Advisor != "" && name == advisorTool
	}
	advised := 0 // the advisor's calls so far

	for n := 1; ; n++ {
		var col collector
		mine, theirs, gap := false, false, said
		var stop string
		for ev := range in {
			if ev.Kind == KAlive {
				// nothing of the reply: no part of what it collects
				if !send(ev) {
					return
				}
				continue
			}
			col.add(ev)
			switch ev.Kind {
			case KServerBlock:
				// kept in col for multi-round replay; never emitted to client
				continue
			case KStart:
				// a round's prompt is told, the rounds before billed as
				// the reply's Deferred (after)
				this = ev.Usage
				ev.Usage = ev.Usage.after(before, false)
				ev.Usage.restart = started
				if started {
					ev = Event{Kind: KUsage, Usage: ev.Usage}
				}
				started = true
			case KUsage:
				this.add(ev.Usage)
				ev.Usage = ev.Usage.carryUpdate(this, before)
			case KText:
				if gap && ev.Text != "" {
					// what it says after a search goes on from what it
					// said before it
					ev.Text = "\n\n" + strings.TrimLeft(ev.Text, "\n")
					gap = false
				}
				said = said || ev.Text != ""
			case KToolStart:
				mine = ours(ev.Name)
				theirs = theirs || !mine
				if mine {
					continue
				}
			case KToolArgs:
				if mine {
					continue
				}
			case KStop:
				stop = ev.Stop
				continue
			case KError:
				send(ev)
				return
			}
			if !send(ev) {
				return
			}
		}
		res := col.finish()
		var calls []Part
		var at []int // where in the reply each call is
		for i, p := range res.Parts {
			if p.Kind == ToolCall && ours(p.Name) {
				if p.ID == "" {

					res.Parts[i].ID = fmt.Sprintf("call_%s_%d_%d", advisorTool, n, i)
				}
				calls = append(calls, res.Parts[i])
				at = append(at, i)
			}
		}
		// a reply that calls the client's tools goes to the client: it
		// can't answer a search, and doesn't see the ones left out
		if len(calls) == 0 || theirs || n > rounds+1 {

			if stop == "" || (len(calls) > 0 && !theirs) {
				stop = "stop"
			}
			send(Event{Kind: KStop, Stop: stop})
			return
		}
		results := make([]Part, len(calls))
		searches := make([]Event, len(calls))

		for i, c := range calls {
			advised++
			results[i], searches[i] = s.adviceRound(ctx, q, res.Parts[:at[i]], c, advised)
			results[i] = lateMaskedResult(ctx, results[i])
		}
		if ctx.Err() != nil {
			return
		}
		for _, ev := range searches {
			if ev.Kind == KAdvice && !send(ev) {
				return
			}
		}
		q.Messages = append(q.Messages, Message{Role: "assistant", Parts: res.Parts}, Message{Role: "user", Parts: results})
		before, this = before.plus(this, false), Usage{}
		var status int
		var msg string
		if in, status, msg = ask(ctx, q); in == nil {
			send(Event{Kind: KError, Text: fmt.Sprintf("%s (%d)", msg, status)})
			return
		}
	}
}

// askTranslated is a round for a provider asked on to.
func (s *Server) askTranslated(p provider.Provider, to provider.Protocol, model string, in http.Header, reply http.Header) round {
	first := true
	var has replyKept // of every round: each is kept for the next
	return func(ctx context.Context, req *Request) (<-chan Event, int, string) {
		q := *req
		q.Stream = true
		res, actual, err := s.forwardTranslated(ctx, p, to, &q, model, in)
		if err != nil {
			return nil, 502, nameOnce(p, err.Error())
		}
		if res.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			res.Body.Close()
			if first {
				keepRetry(reply, res.Header, b)
			}
			return nil, res.StatusCode, providerError(p, res.Status, b)
		}
		first = false
		to = actual
		rd, sse := eventStream(res)
		if !sse {
			b, _ := io.ReadAll(io.LimitReader(rd, 1<<20))
			res.Body.Close()
			return nil, 502, p.Name + " " + didNotStream + ": " + provider.APIError(b, "unexpected reply")
		}
		events := make(chan Event, 16)
		// read here, on the request's goroutine: the reader below can
		// outlive the request (#5973)
		every, gap := keepaliveEvery, keepaliveGap
		go func() {
			defer close(events)
			defer res.Body.Close()
			defer brokeOn(ctx.Done(), "a reply's stream", events)
			dec := has.of(decoderFor(p, actual, q.Tools))
			send := func(ev Event) error {
				select {
				case events <- ev:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			var failed error
			told := time.Now() // when the reader was last sent anything
			// the reader hears that the reply goes on while the
			// provider says nothing at all, as streamTranslated's client
			// does (keepThroughSilence)
			var mu sync.Mutex
			heard, stopKeep := keepThroughSilence(every, &mu, func() {
				if failed == nil && time.Since(told) >= every/2 {
					failed = send(Event{Kind: KAlive})
					told = time.Now()
				}
			})
			// ended before events is closed, which it sends on, also where
			// the decoder panics
			stopKeep = sync.OnceFunc(stopKeep)
			defer stopKeep()
			err := readSSEAlive(rd, func(_, data string) error {
				mu.Lock()
				defer mu.Unlock()
				heard()
				if err := dec(data, func(ev Event) {
					if failed == nil {
						failed = send(ev)
						told = time.Now()
					}
				}); err != nil {
					return err
				}
				return failed
			}, func() {
				mu.Lock()
				defer mu.Unlock()
				heard()
				// a provider still queued or thinking — keepalives,
				// response.in_progress — is heard from with nothing to
				// translate: the reader hears that it goes on (#2316)
				if failed == nil && time.Since(told) >= gap {
					failed = send(Event{Kind: KAlive})
					told = time.Now()
				}
			})
			stopKeep()
			if err != nil && failed == nil && ctx.Err() == nil {
				send(Event{Kind: KError, Text: nameOnce(p, err.Error())})
			}
		}()
		return events, 0, ""
	}
}
