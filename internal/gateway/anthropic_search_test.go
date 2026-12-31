package gateway

import (
	"reflect"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

var anthropicSearchChunks = []string{
	`{"type":"message_start","message":{"id":"msg_search","model":"m1","usage":{"input_tokens":12}}}`,
	`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Checking."}}`,
	`{"type":"content_block_stop","index":0}`,
	`{"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srv_first","name":"web_search","input":{}}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"Go "}}`,
	`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"releases\"}"}}`,
	`{"type":"content_block_stop","index":1}`,
	`{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"srv_first","content":[{"type":"web_search_result","title":"Go releases","url":"https://go.dev/dl/","page_age":"December 1, 2026","encrypted_content":"UPSTREAM-SEALED"}]}}`,
	`{"type":"content_block_stop","index":2}`,
	`{"type":"content_block_start","index":3,"content_block":{"type":"server_tool_use","id":"srv_second","name":"web_search","input":{"query":"Go security"}}}`,
	`{"type":"content_block_stop","index":3}`,
	`{"type":"content_block_start","index":4,"content_block":{"type":"web_search_tool_result","tool_use_id":"srv_second","content":[]}}`,
	`{"type":"content_block_stop","index":4}`,
	`{"type":"content_block_start","index":5,"content_block":{"type":"text","text":"Found the release notes."}}`,
	`{"type":"content_block_stop","index":5}`,
	`{"type":"content_block_start","index":6,"content_block":{"type":"tool_use","id":"call_read","name":"read_file","input":{}}}`,
	`{"type":"content_block_delta","index":6,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"README.md\"}"}}`,
	`{"type":"content_block_stop","index":6}`,
	`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":8,"server_tool_use":{"web_search_requests":2}}}`,
	`{"type":"message_stop"}`,
}

func TestAnthropicSearchDecoded(t *testing.T) {
	decode := decoder(provider.Anthropic)
	var searches []Event
	for _, chunk := range anthropicSearchChunks {
		if err := decode(chunk, func(ev Event) {
			if ev.Kind == KSearch {
				searches = append(searches, ev)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	want := []Event{
		{Kind: KSearch, Text: "Go releases", Hits: []Hit{{Title: "Go releases", URL: "https://go.dev/dl/", PageAge: "December 1, 2026"}}},
		{Kind: KSearch, Text: "Go security", Hits: []Hit{}},
	}
	if !reflect.DeepEqual(searches, want) {
		t.Fatalf("Anthropic searches lost their queries or pages: got %+v, want %+v", searches, want)
	}
}

func TestAnthropicSearchMatchedByID(t *testing.T) {
	decode := decoder(provider.Anthropic)
	var searches []Event
	for _, chunk := range []string{
		`{"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"first","name":"web_search","input":{"query":"first query"}}}`,
		`{"type":"content_block_stop","index":0}`,
		`{"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"second","name":"web_search","input":{"query":"second query"}}}`,
		`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"second query\"}"}}`,
		`{"type":"content_block_stop","index":1}`,
		`{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"second","content":[{"type":"web_search_result","title":"Second","url":"https://example.com/second","page_age":null}]}}`,
		`{"type":"content_block_start","index":3,"content_block":{"type":"web_search_tool_result","tool_use_id":"first","content":[{"type":"web_search_result","title":"First","url":"https://example.com/first"}]}}`,
		`{"type":"content_block_start","index":4,"content_block":{"type":"web_search_tool_result","tool_use_id":"first","content":[]}}`,
	} {
		if err := decode(chunk, func(ev Event) {
			if ev.Kind == KSearch {
				searches = append(searches, ev)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	want := []Event{
		{Kind: KSearch, Text: "second query", Hits: []Hit{{Title: "Second", URL: "https://example.com/second"}}},
		{Kind: KSearch, Text: "first query", Hits: []Hit{{Title: "First", URL: "https://example.com/first"}}},
	}
	if !reflect.DeepEqual(searches, want) {
		t.Fatalf("search results paired with another call or repeated: got %+v, want %+v", searches, want)
	}
}

func TestAnthropicSearchNotInvented(t *testing.T) {
	for _, c := range []struct {
		name, tool, input, result string
	}{
		{"another server tool", "code_execution", `{"query":"not a search"}`, `[]`},
		{"error result", "web_search", `{"query":"denied"}`, `{"type":"web_search_tool_result_error","error_code":"max_uses_exceeded"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			decode := decoder(provider.Anthropic)
			for _, chunk := range []string{
				`{"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"server_call","name":"` + c.tool + `","input":` + c.input + `}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"server_call","content":` + c.result + `}}`,
				`{"type":"content_block_start","index":2,"content_block":{"type":"web_search_tool_result","tool_use_id":"unknown","content":[]}}`,
			} {
				if err := decode(chunk, func(ev Event) {
					if ev.Kind == KSearch || ev.Kind == KToolStart || ev.Kind == KToolArgs {
						t.Errorf("a completed search or client tool call was invented: %+v", ev)
					}
				}); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
