package gateway

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

var deepSeekWebToolsStream = sse(
	`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_ds1","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":100,"output_tokens":1}}}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"srvtoolu_ds_00_open","name":"deepseek_web_search","input":{"action":"open_page","url":"https://example.com/page"},"caller":{"type":"direct"},"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":1,"content_block":{"type":"server_tool_use","id":"srvtoolu_ds_01_search","name":"deepseek_web_search","input":{"action":"search","queries":["alpha query","beta query"]},"caller":{"type":"direct"},"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":1}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":2,"content_block":{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_ds_00_open","content":{"type":"web_fetch_result","url":"https://example.com/page","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":""},"title":"Example Page"},"published_at":null},"kind":"deep_search","signature":"SEALED_PAGE_SIG"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":2}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":3,"content_block":{"type":"web_search_tool_result","tool_use_id":"srvtoolu_ds_01_search","content":[{"type":"web_search_result","title":"Example Hit","url":"https://example.com/hit","encrypted_content":"SEALED_HIT","page_age":null}],"kind":"deep_search"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":3}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":4,"content_block":{"type":"server_tool_use","id":"srvtoolu_rl_00","name":"deepseek_read_url","input":{"action":"read_link","url":"https://example.com/pasted"},"caller":{"type":"direct"},"kind":"read_link"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":4}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":5,"content_block":{"type":"web_fetch_tool_result","tool_use_id":"srvtoolu_rl_00","content":{"type":"web_fetch_result","url":"https://example.com/pasted","content":{"type":"document","source":{"type":"text","media_type":"text/plain","data":""},"title":"Pasted"},"published_at":null},"kind":"read_link","signature":"SEALED_LINK_SIG"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":5}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":6,"content_block":{"type":"text","text":""}}`,
	`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":6,"delta":{"type":"text_delta","text":"Read it."}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":6}`,
	`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":42}}`,
	`event: message_stop`+"\n"+`data: {"type":"message_stop"}`)

func newDeepSeekFetchServer(t *testing.T, handler http.HandlerFunc, ps ...provider.Provider) *Server {
	t.Helper()
	fresh(t)
	up := httptest.NewServer(handler)
	t.Cleanup(up.Close)
	for _, p := range ps {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	s := New()
	addr := strings.TrimPrefix(up.URL, "http://")
	s.client = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}}
	return s
}

func dsPresetProvider(nativeFetch bool) provider.Provider {
	return provider.Provider{
		ID:          "ds",
		Preset:      "deepseek",
		Name:        "DeepSeek",
		Key:         "sk-ds-secret-1234",
		KeyName:     "DS Primary",
		Chat:        "http://api.deepseek.com/v1",
		Responses:   "http://api.deepseek.com/v1",
		Anthropic:   "http://api.deepseek.com/anthropic",
		Models:      []string{"deepseek-flash", "deepseek-v4-pro"},
		NativeFetch: nativeFetch,
	}
}
