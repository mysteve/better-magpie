package gateway

import (
	"encoding/json"
)

// ccRelayReply is an Anthropic stream saying one word.
var ccRelayReply = sse(
	`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"msg_1","model":"m1","usage":{"input_tokens":5}}}`,
	`data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
	`data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"searched"}}`,
	`data: {"type":"content_block_stop","index":0}`,
	`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":2}}`,
	`data: {"type":"message_stop"}`)

// ccOnly refuses what a relay that serves only Claude Code refuses (#359:
// sub2api's claude_code_only groups): a request without Claude Code's
// metadata.user_id.
func ccOnly(body []byte) (int, string) {
	var q struct {
		Metadata struct {
			UserID string `json:"user_id"`
		} `json:"metadata"`
	}
	if json.Unmarshal(body, &q) != nil || q.Metadata.UserID == "" {
		return 403, `{"type":"error","error":{"type":"permission_error","message":"This group is restricted to the official Claude Code client."}}`
	}
	return 0, ""
}
