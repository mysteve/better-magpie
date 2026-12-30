package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Anthropic's own search, streamed: its server tool's input is no call of
// the client's.
func TestAnthropicServerToolLeftOut(t *testing.T) {
	dec := decoder(provider.Anthropic)
	var got []string
	for _, d := range []string{
		`{"type":"message_start","message":{"id":"m","model":"x","usage":{"input_tokens":3}}}`,
		`{"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"s","name":"web_search"}}`,
		`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"go\"}"}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"s","content":[]}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}`,
		`{"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Go 1.27.1"}}`,
		`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":4}}`,
	} {
		dec(d, func(ev Event) {
			switch ev.Kind {
			case KToolStart, KToolArgs:
				got = append(got, "tool")
			case KText:
				got = append(got, ev.Text)
			}
		})
	}
	if strings.Join(got, "|") != "Go 1.27.1" {
		t.Fatalf("%q", got)
	}
}

// Claude Code with ENABLE_TOOL_SEARCH defers WebSearch and loads it by a
// ToolSearch whose result is a tool_reference: the model elsewhere is told
// the tool is there, and the placeholder that keeps deferring on is dropped.
func TestToolSearchReferenceIsTold(t *testing.T) {
	body := `{"model":"m","max_tokens":10,"tools":[
		{"name":"ToolSearch","input_schema":{"type":"object"}},
		{"name":"WebSearch","input_schema":{"type":"object"},"defer_loading":true},
		{"name":"DeferredToolPlaceholder","input_schema":{"type":"object"},"defer_loading":true}],
		"messages":[{"role":"user","content":"search"},
		{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"ToolSearch","input":{"query":"select:WebSearch"}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"tool_reference","tool_name":"WebSearch"}]}]}]}`
	r, err := parseAnthropic([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range r.Tools {
		names = append(names, tl.Name)
	}
	if strings.Join(names, ",") != "ToolSearch,WebSearch" {
		t.Fatalf("tools = %v", names)
	}
	if got := r.Messages[2].Parts[0].Text; !strings.Contains(got, "WebSearch is loaded") {
		t.Fatalf("tool result = %q", got)
	}
}

// DeepSeek's Responses API takes the hosted web_search tool (#512): a
// DeepSeek provider searches by itself there, and only there, so a request
// offering web search stays on /v1/responses rather than going to Chat
// without the tool.
func TestDeepSeekSearchesOnResponses(t *testing.T) {
	p, err := provider.FromPreset("deepseek")
	if err != nil {
		t.Fatal(err)
	}
	if !searchesItself(p, provider.Responses) {
		t.Error("DeepSeek doesn't search by itself on its Responses API")
	}
	// its Anthropic API searches too (TestDeepSeekNativeSearchResults)
	if searchesItself(p, provider.Chat) {
		t.Error("DeepSeek searches by itself on its Chat API")
	}
}

// Zhipu's and Z.ai's Responses APIs take the hosted web_search tool: a GLM
// provider searches by itself there, not on its other APIs.
func TestZhipuSearchesOnResponses(t *testing.T) {
	presets := map[string]string{
		"zhipu": "https://open.bigmodel.cn/api/v1",
		"zai":   "https://api.z.ai/api/v1",
	}
	for id, responses := range presets {
		p, err := provider.FromPreset(id)
		if err != nil {
			t.Fatal(err)
		}
		p.Responses = responses
		if !searchesItself(p, provider.Responses) {
			t.Errorf("%s doesn't search by itself on its Responses API", p.Name)
		}
		for _, proto := range []provider.Protocol{provider.Chat, provider.Anthropic} {
			if searchesItself(p, proto) {
				t.Errorf("%s searches by itself on %s", p.Name, proto)
			}
		}
	}
}

// Grok moved to its plugin searches by itself as the built-in did: it is
// known by its id, its account being the plugin's.
func TestMovedGrokSearchesItself(t *testing.T) {
	for _, agent := range []string{"grok", "plugin"} {
		p := provider.Provider{ID: "grok", Responses: "plugin://grok/v1", Account: &provider.Account{Agent: agent}}
		if !searchesItself(p, provider.Responses) {
			t.Errorf("Grok as %q's account doesn't search by itself", agent)
		}
		if searchesItself(p, provider.Chat) {
			t.Errorf("Grok as %q's account searches by itself on chat", agent)
		}
	}
	if searchesItself(provider.Provider{ID: "fakeco", Responses: "plugin://fakeco/v1", Account: &provider.Account{Agent: "plugin"}}, provider.Responses) {
		t.Error("another plugin's provider searches by itself")
	}
}
