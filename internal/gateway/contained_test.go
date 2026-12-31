package gateway

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A panic in a goroutine the gateway starts ended magpie, every request in
// flight with it. Each of these broke the test program itself (#11727).

func TestLoopPanicEndsThatLoop(t *testing.T) {
	keepLog(t)
	var l loops
	ran := make(chan struct{})
	l.Go("a loop", func() { panic("broken at once") })
	l.Go("another", func() { close(ran) })
	select {
	case <-ran:
	case <-time.After(20 * time.Second):
		t.Fatal("the other loop never ran")
	}
	if still := l.end(); len(still) != 0 {
		t.Fatalf("still running: %q", still)
	}
}

func TestLookAtReplyPanicLetsItEnd(t *testing.T) {
	keepLog(t)
	began := make(chan struct{})
	end := onceIn(0, func(<-chan struct{}) { close(began); panic("broken at once") })
	<-began
	over := make(chan struct{})
	go func() { end(); close(over) }()
	select {
	case <-over:
	case <-time.After(20 * time.Second):
		t.Fatal("the reply waits for a look that broke")
	}
}

func TestKeepThroughSilencePanicLetsItEnd(t *testing.T) {
	keepLog(t)
	var mu sync.Mutex
	began := make(chan struct{})
	_, stop := keepThroughSilence(time.Millisecond, &mu, func() { close(began); panic("broken at once") })
	<-began
	over := make(chan struct{})
	go func() { stop(); mu.Lock(); mu.Unlock(); close(over) }()
	select {
	case <-over:
	case <-time.After(20 * time.Second):
		t.Fatal("the reply waits for its keeping alive, which broke")
	}
}

func TestImageRefitPanicLeavesThatImage(t *testing.T) {
	keepLog(t)
	jobs := []fitJob{
		{url: "data:image/png;base64,AAAA", key: [32]byte{1}, refit: func(string, imageLimits) fitEntry { panic("broken at once") }},
		{url: "data:image/png;base64,BBBB", key: [32]byte{2}, refit: func(string, imageLimits) fitEntry { return fitEntry{data: []byte("made")} }},
	}
	made := map[[32]byte]*fitEntry{{1}: {}, {2}: {}}
	over := make(chan struct{})
	go func() { fitBatch(t.Context(), jobs, []int{0, 1}, made); close(over) }()
	select {
	case <-over:
	case <-time.After(20 * time.Second):
		t.Fatal("the request waits for an image that broke")
	}
	if made[[32]byte{1}].data != nil || string(made[[32]byte{2}].data) != "made" {
		t.Fatalf("made %q and %q", made[[32]byte{1}].data, made[[32]byte{2}].data)
	}
}

func TestBrokenSaysNothingOfAWorkThatHeld(t *testing.T) {
	said := keepLog(t)
	mine := errors.New("mine")
	if err := unbroken("a", func() error { return mine }); err != mine {
		t.Fatalf("got %v", err)
	}
	if err := unbroken("a", func() error { return nil }); err != nil {
		t.Fatalf("got %v", err)
	}
	if err := unbroken("a", func() error { panic("b") }); err != errBroke {
		t.Fatalf("got %v", err)
	}
	if n := strings.Count(said.String(), " panicked: "); n != 1 {
		t.Fatalf("%d panics said, want 1", n)
	}
}

// A schema's "type" may be a list: "string or null" in two branches that
// name one property was compared as a value, which panics on a list.
func TestCopilotShapesTypeListInTwoBranches(t *testing.T) {
	in := `{"type":"object","properties":{"f":{"anyOf":[
		{"type":"object","properties":{"id":{"type":["string","null"],"enum":["a"]}},"required":["id"]},
		{"type":"object","properties":{"id":{"type":["string","null"],"enum":["b"]}},"required":["id"]}]}}}`
	body := `{"model":"gemini-4-neon","tools":[{"type":"function","function":{"name":"t","parameters":` + in + `}}]}`
	got := string(copilotGeminiToolShapes(provider.Provider{Account: &provider.Account{Agent: "copilot"}}, provider.Chat, []byte(body)))
	if !json.Valid([]byte(got)) || !strings.Contains(got, `"a"`) || !strings.Contains(got, `"b"`) {
		t.Fatalf("shaped as %s", got)
	}
}

// Two nested tools whose names are objects were compared as map keys are.
func TestNestedToolsWithAnObjectName(t *testing.T) {
	name := func(n string) map[string]any { return map[string]any{"name": map[string]any{"n": n}} }
	space := func(tools ...any) map[string]any {
		return map[string]any{"type": "namespace", "name": "s", "tools": tools}
	}
	tools := []any{space(name("a"), map[string]any{"name": "a"}, "a", nil)}
	have := toolsByName(tools)
	tools = addTool(tools, have, space(name("a"), name("b"), map[string]any{"name": "a"}, map[string]any{"name": "b"}, "b"))
	got, _ := marshalPlain(tools)
	want := `[{"name":"s","tools":[{"name":{"n":"a"}},{"name":"a"},"a",null,{"name":{"n":"b"}},{"name":"b"}],"type":"namespace"}]`
	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
