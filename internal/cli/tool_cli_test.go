package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/gateway"
)

// a one-pixel PNG
func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// fakeTools is a gateway's MCP servers as `magpie tool` asks them: the
// test server's format_example and fixture_result, the lookup
// server's lookup_example, and every request it was sent.
type fakeTools struct {
	mu    sync.Mutex
	calls []string // "<path> <method> <tool> <arguments>"
	gets  []string // "<path> <Authorization>"
	// call answers a tools/call; nil answers with an empty text
	call func(name string, args map[string]any) map[string]any
	file []byte
}

func (f *fakeTools) toolCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if strings.Contains(c, " tools/call ") {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeTools) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+gateway.Token || r.Header.Get("User-Agent") != toolAgent {
		http.Error(w, "unauthorised", 401)
		return
	}
	if r.Method == http.MethodGet {
		f.mu.Lock()
		f.gets = append(f.gets, r.URL.Path)
		f.mu.Unlock()
		w.Write(f.file)
		return
	}
	var m struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	json.NewDecoder(r.Body).Decode(&m)
	args, _ := json.Marshal(m.Params.Arguments)
	f.mu.Lock()
	f.calls = append(f.calls, r.URL.Path+" "+m.Method+" "+m.Params.Name+" "+string(args))
	f.mu.Unlock()
	var result any
	switch {
	case m.Method == "tools/list" && r.URL.Path == gateway.MailboxMCPPath:
		result = map[string]any{"tools": []any{
			map[string]any{"name": "format_example", "description": "Formats an image description. More words here.", "inputSchema": map[string]any{
				"type": "object", "required": []string{"prompt"},
				"properties": map[string]any{
					"prompt":           map[string]any{"type": "string", "description": "What to draw"},
					"n":                map[string]any{"type": "integer", "minimum": 1, "maximum": 4},
					"quality":          map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "auto"}},
					"reference_images": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Images to edit: file paths or URLs"},
					"model":            map[string]any{"type": "string", "enum": []string{"art/gpt-image-1", "art/painter"}, "description": "The image model to use, as provider/model."},
				}}},
			map[string]any{"name": "fixture_result", "description": "Waits.", "inputSchema": map[string]any{
				"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": map[string]any{"type": "string"}}}},
		}}
	case m.Method == "tools/list" && r.URL.Path == gateway.MemoryMCPPath:
		result = map[string]any{"tools": []any{
			map[string]any{"name": "lookup_example", "description": "Searches the web.", "inputSchema": map[string]any{
				"type": "object", "required": []string{"query"},
				"properties": map[string]any{"query": map[string]any{"type": "string"}, "deep": map[string]any{"type": "boolean"}}}},
		}}
	case m.Method == "tools/list" && r.URL.Path == gateway.VisionMCPPath:
		result = map[string]any{"tools": []any{
			map[string]any{"name": "read_video", "description": "Shows you a video file.", "inputSchema": map[string]any{
				"type": "object", "required": []string{"path"},
				"properties": map[string]any{"path": map[string]any{"type": "string"}, "fps": map[string]any{"type": "number"}}}},
		}}
	case m.Method == "tools/list":
		result = map[string]any{"tools": []any{}}
	case m.Method == "tools/call" && f.call != nil:
		result = f.call(m.Params.Name, m.Params.Arguments)
	case m.Method == "tools/call":
		result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "done"}}}
	}
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": result})
}

// toolHere is a fake gateway magpie tool asks, and a folder of its own the
// command runs in.
func toolHere(t *testing.T) (*fakeTools, string) {
	t.Helper()
	f := &fakeTools{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("MAGPIE_GATEWAY", srv.URL)
	dir := t.TempDir()
	t.Chdir(dir)
	return f, dir
}

func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	return out
}

// magpie tools lists every server's tools, each with its parameters.
func TestToolsListsTheServersTools(t *testing.T) {
	toolHere(t)
	out, err := runOut(t, "tools")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"image", "format_example", "Formats an image description.", "--prompt <text> (required)", "--n <1-4>", "--quality <low|medium|high|auto>", "memory", "lookup_example", "--deep <true|false>"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "More words here") {
		t.Errorf("the list has more than a description's first sentence:\n%s", out)
	}
	out, err = runOut(t, "tools", "format_example")
	if err != nil || !strings.Contains(out, "More words here") || !strings.Contains(out, "magpie tool format_example <prompt>") {
		t.Fatalf("one tool: %v\n%s", err, out)
	}
	if _, err := runOut(t, "tools", "draw"); err == nil || !strings.Contains(err.Error(), `no tool called "draw"`) {
		t.Fatalf("an unknown tool: %v", err)
	}
}

// Parameters are read against the tool's schema: types, - and _ alike,
// lists given once per item, the words left over its prompt.
func TestToolReadsParameters(t *testing.T) {
	_, dir := toolHere(t)
	os.WriteFile(filepath.Join(dir, "ref.png"), tinyPNG(t), 0o644)
	tools, _, err := listTools(newToolGateway())
	if err != nil {
		t.Fatal(err)
	}
	img, _ := findTool(tools, "format_example")
	c, err := parseToolArgs(img, []string{"a", "magpie", "--n", "2", "--quality=high", "--reference-images", "ref.png", "--reference_images", "https://x/y.png", "-o", "out", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(c.args)
	want, _ := json.Marshal(map[string]any{"prompt": "a magpie", "n": 2, "quality": "high", "reference_images": []string{filepath.Join(dir, "ref.png"), "https://x/y.png"}})
	if string(got) != string(want) || c.output != "out" || !c.json {
		t.Fatalf("got %s %q %v, want %s", got, c.output, c.json, want)
	}
	search, _ := findTool(tools, "lookup_example")
	if c, err := parseToolArgs(search, []string{"--deep", "go", "news"}); err != nil || c.args["query"] != "go news" || c.args["deep"] != true {
		t.Fatalf("words are the query: %v %v", c.args, err)
	}
	if c, err := parseToolArgs(search, []string{"--", "-x", "y"}); err != nil || c.args["query"] != "-x y" {
		t.Fatalf("words after --: %v %v", c.args, err)
	}
}

// An unknown parameter, a missing required one or a bad value is refused
// before anything is called.
func TestToolRefusesWhatItDoesntKnowAndCallsNothing(t *testing.T) {
	f, dir := toolHere(t)
	for _, args := range [][]string{
		{"tool", "format_example", "--style", "vivid", "a magpie"},
		{"tool", "format_example", "--model", "art/nope", "a magpie"},
		{"tool", "format_example", "--n", "2"},
		{"tool", "format_example", "--n", "two", "a magpie"},
		{"tool", "format_example", "--quality", "ultra", "a magpie"},
		{"tool", "format_example", "--prompt", "a", "a magpie"},
		{"tool", "format_example", "--n", "1", "--n", "2", "a magpie"},
		{"tool", "format_example", "-x", "a magpie"},
		{"tool", "format_example", "a magpie", "-o"},
		{"tool", "draw", "a magpie"},
		{"tool"},
	} {
		_, err := runOut(t, args...)
		if err == nil {
			t.Errorf("magpie %s: no error", strings.Join(args, " "))
		}
	}
	if c := f.toolCalls(); len(c) != 0 {
		t.Fatalf("a refused call was made: %v", c)
	}
	if got := filesIn(t, dir); len(got) != 0 {
		t.Fatalf("a refused call wrote %v", got)
	}
	_, err := runOut(t, "tool", "format_example", "--style", "x", "a magpie")
	if err == nil || !strings.Contains(err.Error(), "takes no --style") || !strings.Contains(err.Error(), "--prompt") || !strings.Contains(err.Error(), "nothing was called") {
		t.Fatalf("an unknown parameter: %v", err)
	}
}

// --help prints the usage and asks the gateway nothing.
func TestToolHelpCallsNothing(t *testing.T) {
	f, dir := toolHere(t)
	for _, args := range [][]string{{"tool", "format_example", "a magpie", "--help"}, {"tool", "-h"}, {"tools", "--help"}, {"tool", "help"}} {
		out, err := runOut(t, args...)
		if err != nil || !strings.Contains(out, "magpie tool <name>") {
			t.Fatalf("magpie %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 0 || len(f.gets) != 0 || len(filesIn(t, dir)) != 0 {
		t.Fatalf("--help asked %v %v", f.calls, f.gets)
	}
}

// read_video's frames and sound are saved as what they are, numbered in
// the order they came, and what it says of them is printed.
func TestToolSavesAVideosFramesAndSound(t *testing.T) {
	f, dir := toolHere(t)
	jpg, wav := []byte("\xff\xd8\xff\xe0frame"), []byte("RIFF\x04\x00\x00\x00WAVEfmt sound")
	f.call = func(name string, args map[string]any) map[string]any {
		if name != "read_video" || args["path"] != "/v.mp4" || args["fps"] != 2.5 {
			t.Errorf("asked %s %v", name, args)
		}
		block := func(kind, mime string, b []byte) any {
			return map[string]any{"type": kind, "mimeType": mime, "data": base64.StdEncoding.EncodeToString(b)}
		}
		text := func(s string) any { return map[string]any{"type": "text", "text": s} }
		return map[string]any{"content": []any{text("The video is 8 s long"), text("Frame 1: 0.000 s"), block("image", "image/jpeg", jpg),
			text("Frame 2: 0.400 s"), block("image", "image/jpeg", jpg), text("Sound: 0.000 s to 8.000 s"), block("audio", "audio/wav", wav)}}
	}
	out, err := runOut(t, "tool", "read_video", "/v.mp4", "--fps", "2.5", "-o", "frames/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "The video is 8 s long") || !strings.Contains(out, "Frame 2: 0.400 s") {
		t.Errorf("printed %q", out)
	}
	saved := filesIn(t, filepath.Join(dir, "frames"))
	if len(saved) != 3 {
		t.Fatalf("saved %v", saved)
	}
	exts := map[string]int{}
	for _, n := range saved {
		b, err := os.ReadFile(filepath.Join(dir, "frames", n))
		if err != nil {
			t.Fatal(err)
		}
		exts[filepath.Ext(n)]++
		if want := map[string][]byte{".jpg": jpg, ".wav": wav}[filepath.Ext(n)]; !bytes.Equal(b, want) {
			t.Errorf("%s holds %q", n, b)
		}
	}
	if exts[".jpg"] != 2 || exts[".wav"] != 1 {
		t.Errorf("saved %v", saved)
	}
}

// A tool's error is the command's, and nothing is saved.
func TestToolErrorIsSaid(t *testing.T) {
	f, dir := toolHere(t)
	f.call = func(string, map[string]any) map[string]any {
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": "no image model is set"}}, "isError": true}
	}
	if _, err := runOut(t, "tool", "lookup_example", "go"); err == nil || err.Error() != "no image model is set" {
		t.Fatalf("err %v", err)
	}
	if len(filesIn(t, dir)) != 0 {
		t.Fatal("saved")
	}
}

// With no magpie running it says so, plainly.
func TestToolSaysMagpieIsntRunning(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("MAGPIE_GATEWAY", "http://"+addr)
	for _, args := range [][]string{{"tools"}, {"tool", "lookup_example", "go"}} {
		if _, err := runOut(t, args...); err == nil || !strings.Contains(err.Error(), "magpie isn't running at http://"+addr) {
			t.Fatalf("magpie %s: %v", strings.Join(args, " "), err)
		}
	}
}

// magpie tool asks the gateway with the key an agent at that address
// sends: the sharing key when MAGPIE_ADDR pins it beyond loopback, where
// the loopback token is refused with 401 (#8879), and the token on
// loopback.
func TestToolSendsTheSharingKeyBeyondLoopback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MAGPIE_ADDR", "192.0.2.1:3425") // the gateway pinned to that address
	if err := access.ConfigureLAN(true, false); err != nil {
		t.Fatal(err)
	}
	key := access.LANSecret()
	if key == "" {
		t.Fatal("no sharing key made")
	}
	var got string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		io.WriteString(w, `{}`)
	}))
	defer up.Close()
	to := strings.TrimPrefix(up.URL, "http://")
	client := &http.Client{Transport: toolTrip(func(r *http.Request) (*http.Response, error) {
		r.URL.Host = to
		return http.DefaultTransport.RoundTrip(r)
	})}
	for base, want := range map[string]string{
		"http://192.0.2.1:3425": "Bearer " + key, "http://127.0.0.1:3425": "Bearer " + gateway.Token,
		// MAGPIE_GATEWAY naming another computer: never this magpie's key
		"http://198.51.100.7:3425": "Bearer " + gateway.Token, "http://friend.example:3425": "Bearer " + gateway.Token,
	} {
		got = ""
		res, err := (&toolGateway{base: base, client: client}).do(http.MethodPost, gateway.VisionMCPPath, []byte(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got != want {
			t.Errorf("%s: sent %q, want %q", base, got, want)
		}
	}
}

type toolTrip func(*http.Request) (*http.Response, error)

func (f toolTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
