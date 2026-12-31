package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// Settings › Models › Speech (Hank on Discord): the speech-to-text and
// text-to-speech models picked there serve every route that names none,
// as Images' pick does for images.

// voices is two providers that each serve both APIs: a's first, so
// Automatic takes a's models, and b's the ones picked.
type voices struct {
	a, b struct {
		sp *speaker
		sc *scribe
	}
}

func voicesUp(t *testing.T) (*Server, *voices) {
	t.Helper()
	fresh(t)
	v := &voices{}
	for _, x := range []struct {
		id     string
		models []string
		sp     **speaker
		sc     **scribe
	}{
		{"a", []string{"tts-1", "whisper-1"}, &v.a.sp, &v.a.sc},
		{"b", []string{"gpt-4o-mini-tts", "gpt-4o-transcribe"}, &v.b.sp, &v.b.sc},
	} {
		sp, sc := &speaker{more: make(chan struct{})}, &scribe{}
		*x.sp, *x.sc = sp, sc
		up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/audio/speech" {
				sp.ServeHTTP(w, r)
				return
			}
			sc.ServeHTTP(w, r)
		}))
		t.Cleanup(up.Close)
		if err := provider.Save(provider.Provider{ID: x.id, Name: strings.ToUpper(x.id), Chat: up.URL + "/v1", Key: "key", Models: x.models}); err != nil {
			t.Fatal(err)
		}
	}
	return New(), v
}

func pickSpeech(t *testing.T, stt, tts string) {
	t.Helper()
	st := settings.Load()
	st.SpeechToText, st.TextToSpeech = stt, tts
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
}

// the model each speech or transcription body a vendor was sent names
func sentModels(t *testing.T, sp *speaker, sc *scribe) (speech, heard []string) {
	t.Helper()
	bodies, _ := sp.got()
	for _, b := range bodies {
		var v map[string]any
		json.Unmarshal(b, &v)
		s, _ := v["model"].(string)
		speech = append(speech, s)
	}
	forms, types := sc.got("/v1/audio/transcriptions")
	for i := range forms {
		vals, _ := formOf(t, types[i], forms[i])
		heard = append(heard, vals["model"])
	}
	return
}

func chatSpeak(s *Server) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/v1/audio/speech", strings.NewReader(`{"input":"Hi.","voice":"alloy"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:50001"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

func TestSpeechPickMissing(t *testing.T) {
	s, v := voicesUp(t)
	pickSpeech(t, "gone/whisper-9", "b/gpt-4o-mini-tts")
	if got := AudioMissing(catalog.ServesTranscription); got != "gone/whisper-9" {
		t.Fatalf("missing: %q", got)
	}
	if got := AudioModel(catalog.ServesTranscription); got != "a/whisper-1" {
		t.Fatalf("in its place: %q", got)
	}
	if got := AudioMissing(catalog.ServesSpeech); got != "" {
		t.Fatalf("b's is set up: %q", got)
	}
	// a pick of the other API's model isn't one of this API's
	if got := AudioMissingOf(catalog.ServesSpeech, "b/gpt-4o-transcribe"); got != "b/gpt-4o-transcribe" {
		t.Fatalf("a transcription model as text to speech: %q", got)
	}
	if err := provider.SetDisabledModels([]string{"b/gpt-4o-mini-tts"}); err != nil {
		t.Fatal(err)
	}
	if got := AudioMissing(catalog.ServesSpeech); got != "b/gpt-4o-mini-tts" {
		t.Fatalf("disabled: %q", got)
	}
	if w := chatSpeak(s); w.Code != 200 {
		t.Fatalf("read-aloud: %d %s", w.Code, w.Body)
	}
	if speech, _ := sentModels(t, v.a.sp, v.a.sc); strings.Join(speech, ",") != "tts-1" {
		t.Fatalf("Automatic's in its place was sent %v", speech)
	}
}

func TestSpeechPickGroup(t *testing.T) {
	s, v := voicesUp(t)
	if err := provider.SaveGroup(provider.Group{ID: "voices", Name: "Voices", Members: []string{"b/gpt-4o-mini-tts"}}); err != nil {
		t.Fatal(err)
	}
	if !AudioGroup(catalog.ServesSpeech, "group/voices") || AudioGroup(catalog.ServesTranscription, "group/voices") {
		t.Fatal("the group serves text to speech only")
	}
	pickSpeech(t, "group/voices", "group/voices")
	if AudioMissing(catalog.ServesSpeech) != "" || AudioMissing(catalog.ServesTranscription) != "group/voices" {
		t.Fatal("missing", AudioMissing(catalog.ServesSpeech), AudioMissing(catalog.ServesTranscription))
	}
	if w := chatSpeak(s); w.Code != 200 {
		t.Fatalf("read-aloud: %d %s", w.Code, w.Body)
	}
	if speech, _ := sentModels(t, v.b.sp, v.b.sc); strings.Join(speech, ",") != "gpt-4o-mini-tts" {
		t.Fatalf("the group's member was sent %v", speech)
	}
}

func chatHear(t *testing.T, s *Server) *httptest.ResponseRecorder {
	form, ctype := audioFormBody(t, "language", "de")
	code, _, body := postAudio(t, s, "/v1/audio/transcriptions", ctype, form)
	w := httptest.NewRecorder()
	w.WriteHeader(code)
	w.WriteString(body)
	return w
}
