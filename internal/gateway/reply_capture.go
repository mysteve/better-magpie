package gateway

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/redact"
	"github.com/yetone/magpie/internal/sessions"
)

const conversationBodyMax = 8 << 20

type conversationWriter struct {
	*captureResponseWriter
	status int
}

// Write keeps p in the spools alone. No one asks one of these for the text
// a capturedBody joins, which is when its pages go back: filling them took
// a page of 32 KiB, made anew and never given back, for every reply, and
// eight of a long one's.
func (w *conversationWriter) Write(p []byte) (int, error) { return w.pass(p) }

// writeWord is Write for a word (stream_word.go).
func (w *conversationWriter) writeWord(word streamWord) (int, error) { return w.pass(word.b) }

func (w *conversationWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func conversationParts(role string, parts []Part) []sessions.Part {
	var out []sessions.Part
	for _, p := range parts {
		q := sessions.Part{Role: role, Text: p.Text, Kind: string(p.Kind), Name: p.Name}
		switch p.Kind {
		case ToolCall:
			q.Kind, q.Text = "tool_use", string(redact.ScrubJSON(p.Args))
		case ToolResult:
			q.Role = "tool"
			if len(p.Images) > 0 {
				q.Text += "\n[image]"
			}
		case Image:
			q.Text = "[image]"
		case File:
			q.Kind, q.Text = "context", attachmentText(p)
		case Search:
			q.Kind, q.Name = "tool_use", "web_search"
			said := []string{q.Text}
			for _, h := range p.Hits {
				said = append(said, h.Title+" "+h.URL)
			}
			q.Text = strings.Join(said, "\n")
		}
		if q.Text != "" {
			out = append(out, q)
		}

	}
	return out
}
func conversationOutput(proto provider.Protocol, output []byte) ([]sessions.Part, bool) {
	t := struct {
		Output []sessions.Part
		Cut    bool
	}{Output: []sessions.Part{}}
	var err error
	trim := bytes.TrimSpace(output)
	if json.Valid(trim) {
		t.Output, err = conversationJSON(proto, trim)
		t.Cut = t.Cut || err != nil
	} else if bodyHas(trim, "data:") {
		var c collector
		var completedItems []json.RawMessage
		decode := decoder(proto)
		ended := false
		err = readSSE(bytes.NewReader(output), func(_ string, data string) error {
			if data == "[DONE]" {
				ended = true
				return nil
			}
			if !json.Valid([]byte(data)) {
				t.Cut = true
				return nil
			}
			if proto == provider.Responses {
				var e struct {
					Type     string          `json:"type"`
					Item     json.RawMessage `json:"item"`
					Response struct {
						Output []json.RawMessage `json:"output"`
					} `json:"response"`
				}
				_ = json.Unmarshal([]byte(data), &e)
				if e.Type == "response.output_item.done" {
					completedItems = append(completedItems, e.Item)
				}
				if e.Type == "response.completed" && len(e.Response.Output) > 0 {
					completedItems = e.Response.Output
				}
			}
			return decode(data, func(e Event) {
				if e.Kind == KStop {
					ended = true
				}
				c.add(e)
			})
		})
		t.Output = conversationParts("assistant", c.finish().Parts)
		if proto == provider.Responses && ended && len(completedItems) > 0 {
			b, _ := json.Marshal(map[string]any{"output": completedItems})
			if parts, e := conversationJSON(proto, b); e == nil {
				t.Output = parts
			} else {
				t.Cut = true
			}
		}
		t.Cut = t.Cut || err != nil || !ended
		if c.err != "" {
			t.Output = append(t.Output, sessions.Part{Role: "assistant", Kind: "context", Text: c.err})
		}
	} else if len(trim) > 0 {
		t.Cut = true
	}
	return t.Output, t.Cut
}

// Reuse the request readers for whole replies by placing the actual output in
// their message/input shape. The wire content, not a generated summary, is read.
func conversationJSON(proto provider.Protocol, body []byte) ([]sessions.Part, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	if e := raw["error"]; len(e) > 0 && string(e) != "null" {
		return []sessions.Part{{Role: "assistant", Kind: "context", Text: string(e)}}, nil
	}
	var request []byte
	switch proto {
	case provider.Chat:
		var choices []struct {
			Message json.RawMessage `json:"message"`
		}
		if err := json.Unmarshal(raw["choices"], &choices); err != nil {
			return nil, err
		}
		var messages []json.RawMessage
		for _, c := range choices {
			messages = append(messages, c.Message)
		}
		request, _ = json.Marshal(map[string]any{"messages": messages})
	case provider.Responses:
		request, _ = json.Marshal(map[string]any{"input": raw["output"]})
	case provider.Gemini:
		var c collector
		if err := decoder(proto)(string(body), c.add); err != nil {
			return nil, err
		}
		return conversationParts("assistant", c.finish().Parts), nil
	default:
		request, _ = json.Marshal(map[string]any{"messages": []any{map[string]any{"role": "assistant", "content": raw["content"]}}})
	}
	q, err := parse(proto, request)
	if err != nil {
		return nil, err
	}
	var parts []sessions.Part
	for _, m := range q.Messages {
		parts = append(parts, conversationParts("assistant", m.Parts)...)
	}
	if strings.TrimSpace(q.System) != "" {
		parts = append(parts, sessions.Part{Role: "assistant", Kind: "context", Text: q.System})
	}
	return parts, nil
}
