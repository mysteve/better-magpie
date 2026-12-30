package gateway

import ()

// what the Anthropic API streams of a search its model ran by itself, as
// Anthropic documents it and DeepSeek's Anthropic API answers (#669)
var deepSeekNativeStream = sse(
	`event: message_start`+"\n"+`data: {"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"deepseek-flash","content":[],"usage":{"input_tokens":4672,"output_tokens":1}}}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":0,"content_block":{"type":"server_tool_use","id":"call_00_x","name":"web_search","input":{}}}`,
	`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"query\":\"kangaroo orbit 7781\"}"}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":0}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":1,"content_block":{"type":"web_search_tool_result","tool_use_id":"call_00_x","content":[{"type":"web_search_result","title":"t","url":"https://example.com/","encrypted_content":"SEALED"}]}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":1}`,
	`event: content_block_start`+"\n"+`data: {"type":"content_block_start","index":2,"content_block":{"type":"text","text":""}}`,
	`event: content_block_delta`+"\n"+`data: {"type":"content_block_delta","index":2,"delta":{"type":"text_delta","text":"Found it."}}`,
	`event: content_block_stop`+"\n"+`data: {"type":"content_block_stop","index":2}`,
	`event: message_delta`+"\n"+`data: {"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":825,"server_tool_use":{"web_search_requests":1}}}`,
	`event: message_stop`+"\n"+`data: {"type":"message_stop"}`)

// two searches on a Responses API: each item comes added and done, and
// the end lists them again
var responsesNativeStream = sse(
	`data: {"type":"response.created","response":{"id":"r1","model":"deepseek-flash"}}`,
	`data: {"type":"response.output_item.added","output_index":0,"item":{"id":"ws_1","type":"web_search_call","status":"in_progress"}}`,
	`data: {"type":"response.output_item.done","output_index":0,"item":{"id":"ws_1","type":"web_search_call","status":"completed","action":{"type":"search","query":"kangaroo orbit 7781"}}}`,
	`data: {"type":"response.output_item.added","output_index":1,"item":{"id":"ws_2","type":"web_search_call","status":"in_progress"}}`,
	`data: {"type":"response.output_item.done","output_index":1,"item":{"id":"ws_2","type":"web_search_call","status":"completed","action":{"type":"search","query":"kangaroo orbit 7782"}}}`,
	`data: {"type":"response.output_text.delta","delta":"Found it."}`,
	`data: {"type":"response.completed","response":{"id":"r1","status":"completed","output":[{"id":"ws_1","type":"web_search_call","status":"completed"},{"id":"ws_2","type":"web_search_call","status":"completed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Found it."}]}],"usage":{"input_tokens":4000,"output_tokens":20}}}`)

const responsesNative = `{"id":"r1","object":"response","status":"completed","model":"deepseek-flash","output":[
	{"id":"ws_1","type":"web_search_call","status":"completed","action":{"type":"search","query":"kangaroo orbit 7781"}},
	{"id":"ws_2","type":"web_search_call","status":"completed","action":{"type":"search","query":"kangaroo orbit 7782"}},
	{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Found it."}]}],
	"usage":{"input_tokens":4000,"output_tokens":20}}`
