package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/testenv"
)

func besideFakePlugin(t *testing.T, id string, chatOnly bool, up http.Handler) string {
	t.Helper()
	bun := testenv.Bun(t)
	fresh(t)
	t.Setenv("MAGPIE_BUN", bun)
	t.Setenv("FAKE_ID", id)
	if chatOnly {
		t.Setenv("FAKE_CHAT_ONLY", "1")
		t.Setenv("FAKE_CHAT_SEARCHES", "1")
	} else {
		t.Setenv("FAKE_SEARCHES", "1")
	}
	t.Cleanup(plugin.Settle)
	testenv.FakeVendor(t, up)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("../plugin/testdata/fake/index.js")
	if _, err := plugin.Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.Providers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.APIKey(ctx, id, 0, nil, "k1", plugin.NewAccount); err != nil {
		t.Fatal(err)
	}
	return provider.PluginID(id)
}

func parseResponsesFinalAndEvents(t *testing.T, stream bool, raw string) (map[string]any, []map[string]any) {
	t.Helper()
	if !stream {
		var body map[string]any
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatalf("unmarshal responses json: %v\n%s", err, raw)
		}
		return body, nil
	}
	var events []map[string]any
	var final map[string]any
	for _, line := range strings.Split(raw, "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || strings.TrimSpace(data) == "" {
			continue
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatalf("unmarshal responses sse %q: %v", data, err)
		}
		events = append(events, ev)
		if ev["type"] == "response.completed" {
			final, _ = ev["response"].(map[string]any)
		}
	}
	if final == nil {
		t.Fatalf("no response.completed in stream:\n%s", raw)
	}
	return final, events
}
