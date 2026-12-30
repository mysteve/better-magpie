package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// pickEfforts saves the levels picked in Settings for Image recognition's
// model and the searcher's.
func pickEfforts(t *testing.T, vision, searcher string) {
	t.Helper()
	st := settings.Load()
	st.VisionEffort = vision
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
}

// The reasoning level picked for Image recognition (MOMO on Discord) is
// what its model is asked at, fitted to the levels it has, with room to
// think in. Default is magpie's own, thinking off: no reasoning field for
// a model without none, whose lowest level thinks; before, it was asked
// at low and glm-5.4 spent the reply on it (#8878). The model's own
// requests, from an agent, are sent as they came.
func TestVisionEffortPicked(t *testing.T) {
	fresh(t)
	u := &eyeUp{}
	up := httptest.NewServer(u)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "probe", Name: "Probe", Chat: up.URL + "/v1", Key: "key", Models: []string{"eye"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("probe", up.URL+"/v1", []catalog.Model{
		{ID: "eye", Images: true, ImageInput: imageInputBool(true), Efforts: []string{"low", "medium", "high"}},
	}); err != nil {
		t.Fatal(err)
	}
	st := settings.Load()
	st.Vision = "probe/eye"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	s := New()
	h := lanGuard(s.Handler())
	if got := VisionEfforts(); !slices.Equal(got, []string{"low", "medium", "high"}) {
		t.Fatalf("the row is offered %q", got)
	}
	ask := func(img string) gjson.Result {
		t.Helper()
		m := readMCP(t, visionPost(h, "127.0.0.1:50000", analyzeCall("data:image/png;base64,"+img, "")))
		if m.Result.IsError {
			t.Fatalf("analyze_image: %+v", m)
		}
		sent := u.sent("eye")
		return gjson.Parse(sent[len(sent)-1])
	}

	// Default: thinking off, in the reply limit it always had
	if q := ask("aW1nMQ=="); q.Get("reasoning_effort").Exists() || q.Get("max_tokens").Int() != 4096 {
		t.Fatalf("default sent %s", q.Raw)
	}
	if VisionEffortNow() != "" {
		t.Fatalf("default shows %q", VisionEffortNow())
	}
	// picked: the level, with room for its thinking
	pickEfforts(t, "high", "")
	if q := ask("aW1nMg=="); q.Get("reasoning_effort").String() != "high" || q.Get("max_tokens").Int() != 4096+24000 {
		t.Fatalf("high sent %s", q.Raw)
	}
	// one the model hasn't is the nearest it has
	pickEfforts(t, "xhigh", "")
	if q := ask("aW1nMw=="); q.Get("reasoning_effort").String() != "high" {
		t.Fatalf("xhigh sent %s", q.Raw)
	}
	if VisionEffortNow() != "high" {
		t.Fatalf("xhigh shows %q", VisionEffortNow())
	}
	// an image read before at another level is read again at this one
	pickEfforts(t, "medium", "")
	if q := ask("aW1nMw=="); q.Get("reasoning_effort").String() != "medium" {
		t.Fatalf("medium sent %s", q.Raw)
	}
	// an agent's own request to the model is sent as it came
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, func() *http.Request {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"probe/eye","max_tokens":100,"messages":[{"role":"user","content":"hi"}]}`))
		r.RemoteAddr, r.Host = "127.0.0.1:50000", "127.0.0.1:3425"
		return r
	}())
	sent := u.sent("eye")
	if rec.Code != 200 || strings.Contains(sent[len(sent)-1], "reasoning_effort") {
		t.Fatalf("the agent's request: %d, sent %s", rec.Code, sent[len(sent)-1])
	}
}

// Image recognition on a Claude is asked to think with a budget under its
// reply limit, which the gateway fits from the level picked.
func TestVisionEffortOnAnthropic(t *testing.T) {
	fresh(t)
	var mu sync.Mutex
	var got []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":0}}}\n\n"+
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n"+
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"A red square.\"}}\n\n"+
			"event: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\n"+
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":1}}\n\n"+
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "ant", Name: "Anthropic", Anthropic: up.URL, Key: "key", Models: []string{"claude-sonnet-4-5"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("ant", up.URL, []catalog.Model{
		{ID: "claude-sonnet-4-5", Images: true, ImageInput: imageInputBool(true), Efforts: []string{"low", "medium", "high"}},
	}); err != nil {
		t.Fatal(err)
	}
	st := settings.Load()
	st.Vision, st.VisionEffort = "ant/claude-sonnet-4-5", "medium"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	s := New()
	if _, err := s.askVision(context.Background(), "ant/claude-sonnet-4-5", "data:image/png;base64,aGVsbG8="); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("sent %d", len(got))
	}
	q := gjson.Parse(got[0])
	if q.Get("thinking.type").String() != "enabled" || q.Get("thinking.budget_tokens").Int() != 10000 || q.Get("max_tokens").Int() <= 10000 {
		t.Fatalf("sent %s", got[0])
	}
}

// searchUp is a vendor's Messages API that answers a search, or its
// Responses API that turns it away, keeping each body it is sent.
type searchUp struct {
	mu     sync.Mutex
	bodies []string
}

func (u *searchUp) last() gjson.Result {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.bodies) == 0 {
		return gjson.Result{}
	}
	return gjson.Parse(u.bodies[len(u.bodies)-1])
}

func (u *searchUp) serve(models ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case strings.HasSuffix(r.URL.Path, "/models"):
			var ms []string
			for _, m := range models {
				ms = append(ms, `{"id":"`+m+`"}`)
			}
			io.WriteString(w, `{"data":[`+strings.Join(ms, ",")+`]}`)
			return
		}
		u.mu.Lock()
		u.bodies = append(u.bodies, string(b))
		u.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/responses") {
			http.Error(w, `{"error":{"message":"only kept"}}`, 400)
			return
		}
		io.WriteString(w, `{"id":"s","type":"message","role":"assistant","model":"m","content":[
			{"type":"server_tool_use","id":"srv","name":"web_search","input":{"query":"go"}},
			{"type":"web_search_tool_result","tool_use_id":"srv","content":[{"type":"web_search_result","title":"Go downloads","url":"https://go.dev/dl/"}]},
			{"type":"text","text":"The latest Go is 1.27.1."}],"stop_reason":"end_turn","usage":{"input_tokens":5,"output_tokens":5}}`)
	}
}
