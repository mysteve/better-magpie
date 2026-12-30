package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

func extractFinalAnthropicUsage(t *testing.T, stream bool, raw string) (startUsageMap, finalUsageMap map[string]any) {
	t.Helper()
	if !stream {
		var msg struct {
			Usage map[string]any `json:"usage"`
		}
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			t.Fatalf("unmarshal whole message: %v\nraw: %s", err, raw)
		}
		return nil, msg.Usage
	}
	for _, line := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "data: ")
		if !ok {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Usage map[string]any `json:"usage"`
			} `json:"message"`
			Usage map[string]any `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			startUsageMap = ev.Message.Usage
		case "message_delta":
			finalUsageMap = ev.Usage
		}
	}
	if finalUsageMap == nil {
		t.Fatalf("missing message_delta usage in stream:\n%s", raw)
	}
	return startUsageMap, finalUsageMap
}
