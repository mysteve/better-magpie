package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/provider"
)

// DeepSeek's own Anthropic API runs Anthropic's standard web_search_20250305
// as a plain search that never opens a page. When the DeepSeek provider's own
// switch (provider.Provider.NativeFetch, "Web fetch in native search", default
// off, completely independent of global settings.SearchFetch) is on, eligible
// deepseek-flash search turns read pages using DeepSeek's own capabilities:
//
//  1. Client-tool-free turns with thinking enabled swap web_search* for
//     DeepSeek's native web tools (deepseek_web_search and deepseek_read_url),
//     which search, open pages, and read pasted links on DeepSeek's side. Both
//     are declared together matching DeepSeek's official Messages example
//     (type + name), and never alongside web_search_20250305, other server
//     tools (DeepSeek rejects mixing them with 400), or any client tool.
//  2. Turns with client tools (top-level or deferred tool_addition definitions
//     promoted by withoutDeferredTools) or with thinking off stay on standard
//     web_search_20250305 and leave relay so searchReply can offer web_fetch
//     backed solely by DeepSeek's Fetch API (POST /v1/tools/fetch with the
//     provider's own key). DeepSeek turns never use magpie's own fetch or
//     settings.PageReader and never fall back to them on error.
//
// Root cause (measured directly against api.deepseek.com on deepseek-flash):
// DeepSeek's native web tools never appear in the model's function list.
// Asking deepseek-flash directly to list its tools (3 runs each): native web
// tools alone -> "no tools"; native + get_time -> only get_time; native + a
// Kelivo assistant's 8 local tools -> only those 8; standard
// web_search_20250305 + get_time -> web_search and get_time. Without client
// tools and with thinking on, DeepSeek runs chat search mode and searches
// reliably (12/12 across 3 prompts; 20/20 with page opens; 16/16 each across
// 4 prompts with output_config.effort omitted, low, high, and max). With
// thinking off and no client tools, native web tools searched 10/10 but opened
// 0/4 found pages (DeepSeek docs: non-thinking only reads pasted links),
// whereas standard web_search_20250305 + web_fetch opened 4/4 (10/10 overall).
// With any client tool, native web tools mostly stop searching (3 prompts x 4
// = 12 runs each: 0/12 baseline + get_time, 0/12 thinking without budget /
// adaptive / tool_choice auto / English / Chat / Responses / client tool first
// / omitting name, 1/7/5/9 of 12 with effort low/medium/high/max, 7/12 and
// 9/12 with system prompt), whereas standard web_search_20250305 + web_fetch
// backed by DeepSeek Fetch API succeeded 40/40 (and 20/20 plain search, 8/8
// Kelivo turn 2, 6/6 native-turn-1 -> client-tool-turn-2, 111/111 Fetch API).
//
// Only top-level "tools" is spliced on swapped turns; output_config and
// every other byte of the request stay untouched.
//
// See https://api-docs.deepseek.com/guides/web_tools/,
// https://api-docs.deepseek.com/guides/search/, and
// https://api-docs.deepseek.com/guides/anthropic_api/.

var (
	deepseekWebSearchTool = json.RawMessage(`{"type":"deepseek_web_search","name":"deepseek_web_search"}`)
	deepseekReadURLTool   = json.RawMessage(`{"type":"deepseek_read_url","name":"deepseek_read_url"}`)
)

// isDeepSeekOwnAnthropic reports whether p targets DeepSeek's own Anthropic
// API directly (not an account sign-in, not a plugin, host == api.deepseek.com).
func isDeepSeekOwnAnthropic(p provider.Provider, to provider.Protocol) bool {
	return to == provider.Anthropic && p.DeepSeekOwnAnthropic()
}

// isServerBlock is a block an upstream's own server tool wrote
// (ServerBlock): only DeepSeek's own Anthropic API gets one back
// (Request.serverBlocks).
func isServerBlock(p Part) bool { return p.Kind == ServerBlock }

// deepseekWebToolsModel reports whether p serves model on DeepSeek's own
// Anthropic API with DeepSeek's native web tools (deepseek_web_search and
// deepseek_read_url). Only deepseek-flash and deepseek-v4.1-flash* support
// them; deepseek-v4-pro returns 400:
// "The server-side tool calls (deepseek_web_search, deepseek_read_url) and
// the title generation feature are unavailable for model deepseek-v4-pro.
// Please use deepseek-flash instead."
func deepseekWebToolsModel(p provider.Provider, to provider.Protocol, model string) bool {
	if !isDeepSeekOwnAnthropic(p, to) {
		return false
	}
	base := strings.ToLower(model[strings.LastIndexByte(model, '/')+1:])
	return base == "deepseek-flash" || strings.HasPrefix(base, "deepseek-v4.1-flash")
}

// deepseekWebToolsRefused is the unfit key remembering a provider+model whose
// upstream rejected deepseek_web_search / deepseek_read_url with 400 so later
// turns stay on web_search_20250305.
func deepseekWebToolsRefused(model string) string { return "deepseek_web_tools\x00" + model }

// deepseekWebToolsRefusal reports whether a 400 error body from DeepSeek
// refused the swapped native web tools by naming deepseek_web_search or
// deepseek_read_url. Generic "tools:" errors without those names (such as a
// broken client tool schema) do not match, avoiding unnecessary retries or
// false markUnfit.
func deepseekWebToolsRefusal(status int, errBody []byte) bool {
	return status == http.StatusBadRequest &&
		(bodyHas(errBody, "deepseek_web_search") || bodyHas(errBody, "deepseek_read_url"))
}

// anthropicThinkingOn reports whether an Anthropic Messages body has thinking
// enabled (type "enabled" or "adaptive").
func anthropicThinkingOn(body []byte) (on bool, ok bool) {
	rawThink, foundThink, ok := topMember(body, "thinking")
	if !ok {
		return false, false
	}
	if !foundThink || len(rawThink) == 0 || isJSONNull(rawThink) {
		return false, true
	}
	var th struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(rawThink, &th) == nil && (th.Type == "enabled" || th.Type == "adaptive") {
		return true, true
	}
	return false, true
}

type deepseekToolsScan struct {
	hasClientTools bool
	hasClientFetch bool
}

// scanDeepSeekAnthropicTools inspects an Anthropic Messages body's tools,
// tool_choice, and deferred tool_addition blocks (promoted by
// withoutDeferredTools in forwardOnce). Returns ok=false if the request is
// ineligible for DeepSeek native web tools and DeepSeek Fetch API web_fetch
// (no web_search* server tool, domain-scoped search, non-auto tool_choice,
// another server tool alongside web_search, or invalid JSON).
func scanDeepSeekAnthropicTools(body []byte) (deepseekToolsScan, bool) {
	var scan deepseekToolsScan
	if !bodyHas(body, "web_search") {
		return scan, false
	}
	rawTools, foundTools, ok := topMember(body, "tools")
	if !ok || !foundTools || len(rawTools) == 0 || isJSONNull(rawTools) {
		return scan, false
	}
	// Only an omitted/null or auto tool_choice allows DeepSeek's server tools;
	// none, any, or a forced specific tool must stay untouched.
	if rawTC, foundTC, ok := topMember(body, "tool_choice"); !ok {
		return scan, false
	} else if foundTC && len(rawTC) > 0 && !isJSONNull(rawTC) {
		var tc struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(rawTC, &tc) != nil || tc.Type != "auto" {
			return scan, false
		}
	}
	var tools []json.RawMessage
	if json.Unmarshal(rawTools, &tools) != nil || len(tools) == 0 {
		return scan, false
	}
	hasWebSearch := false
	for _, raw := range tools {
		var tl struct {
			Type           string          `json:"type"`
			Name           string          `json:"name"`
			InputSchema    json.RawMessage `json:"input_schema"`
			AllowedDomains []string        `json:"allowed_domains"`
			BlockedDomains []string        `json:"blocked_domains"`
		}
		if json.Unmarshal(raw, &tl) != nil {
			return scan, false
		}
		hasSchema := len(tl.InputSchema) > 0 && !isJSONNull(tl.InputSchema)
		isServer := tl.Type != "" && tl.Type != "custom" && !hasSchema
		if isServer {
			if strings.HasPrefix(tl.Type, "web_search") {
				if len(tl.AllowedDomains) > 0 || len(tl.BlockedDomains) > 0 {
					return scan, false
				}
				hasWebSearch = true
				continue
			}
			// DeepSeek refuses mixing deepseek_web_search / deepseek_read_url
			// with other server tools, and we must not duplicate existing ones.
			return scan, false
		}
		if isClientFetchToolName(tl.Name) {
			scan.hasClientFetch = true
		}
		scan.hasClientTools = true
	}
	if !hasWebSearch {
		return scan, false
	}
	if hasDeferredTools(body) {
		for _, t := range gjson.GetBytes(withoutDeferredTools(body), "tools").Array() {
			typ := t.Get("type").String()
			schema := t.Get("input_schema")
			if typ != "" && typ != "custom" && (!schema.Exists() || schema.Type == gjson.Null) {
				continue
			}
			if isClientFetchToolName(t.Get("name").String()) {
				scan.hasClientFetch = true
			}
			scan.hasClientTools = true
		}
	}
	return scan, true
}

// withDeepSeekWebTools swaps Anthropic's web_search* server tool in an
// Anthropic Messages body for DeepSeek's deepseek_web_search and
// deepseek_read_url when p.NativeFetch is on and all conditions hold (no
// client tools top-level or deferred, and thinking enabled/adaptive). Only
// the top-level "tools" field is spliced so every other byte of body
// (including output_config) stays untouched. Returns (body, false) byte-for-
// byte unchanged when no swap applies. Called after magpie's thinking
// adjustments on both passthrough and translated (buildAnthropic) routes.
func withDeepSeekWebTools(ctx context.Context, p provider.Provider, to provider.Protocol, model string, body []byte) ([]byte, bool) {
	if !p.NativeFetch || !deepseekWebToolsModel(p, to, model) {
		return body, false
	}
	scan, ok := scanDeepSeekAnthropicTools(body)
	if !ok || scan.hasClientTools {
		return body, false
	}
	// Without thinking, DeepSeek's native web tools do not open pages found by
	// search; leave thinking-off turns on standard web_search_20250305 so the
	// DeepSeek Fetch API web_fetch path handles page reading.
	thinkingOn, ok := anthropicThinkingOn(body)
	if !ok || !thinkingOn {
		return body, false
	}
	encTools, err := marshalPlain([]json.RawMessage{deepseekWebSearchTool, deepseekReadURLTool})
	if err != nil {
		return body, false
	}
	return withTopValue(body, "tools", encTools), true
}

// deepseekReplayedCardsOut removes client tool_use blocks (excluding
// advisorTool) whose id starts with "srvtoolu_", along with their paired
// tool_result blocks (and any message left empty), on requests to DeepSeek's
// own Anthropic API. Native server blocks (server_tool_use,
// web_search_tool_result, web_fetch_tool_result) are kept unchanged because
// DeepSeek accepts them when replayed by official Anthropic clients (3/3).
//
// Relay clients such as Kelivo (1.3.9) replay previous-turn DeepSeek server
// cards as client tool_use/tool_result pairs named search_web / web_fetch with
// their original srvtoolu_ds_* ids. DeepSeek rejects srvtoolu_* client ids
// with 400, and merely renaming srvtoolu_ -> toolu_ breaks turn 2 whenever
// client tools are present: live testing on deepseek-flash (thinking on, no
// effort, one client tool) showed 0/8 native web tool use and 5/8 calls to
// undeclared search_web/web_fetch when keeping renamed pairs, versus 7/7
// native web tool use and 0 undeclared calls when dropping the pairs (matching
// ownCardsOut's "The pair is nothing, as the card it was is").
//
// Runs after ownCardsOut (which strips magpie's own cards for every provider;
// since both drop srvtoolu_ pairs, their order commutes on DeepSeek) and
// applies regardless of p.NativeFetch because history may still carry
// replayed srvtoolu_ pairs after the switch is turned off.
func deepseekReplayedCardsOut(p provider.Provider, to provider.Protocol, body []byte) []byte {
	if !isDeepSeekOwnAnthropic(p, to) {
		return body
	}
	gone := map[string]bool{}
	return dropSrvBlocks(body, func(bl srvBlock) bool {
		switch bl.Type {
		case "tool_use":
			if bl.Name == advisorTool || !strings.HasPrefix(bl.ID, srvtoolPrefix) {
				return false
			}
			gone[bl.ID] = true
			return true
		case "tool_result":
			return gone[bl.ToolUseID]
		}
		return false
	})
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func isClientFetchToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "webfetch", "web_fetch", "fetch_url", "read_url":
		return true
	}
	return false
}
