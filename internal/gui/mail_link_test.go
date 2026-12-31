package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
)

func TestAppOpensNoMailLink(t *testing.T) {
	sandboxHome(t)
	w := &importWindows{}
	mux := http.NewServeMux()
	providerRoutes(mux, w)
	for _, link := range []string{
		"mailto:example@example.invalid",
		"mailto:someone@example.com",
		"mailto:yetoneful@gmail.com",
		"mailto:example@example.invalid" + "&body=hello",
		"MAILTO:yetoneful@gmail.com?subject=Sponsoring%20magpie",
	} {
		w.opened = ""
		body, _ := json.Marshal(map[string]string{"url": link})
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/open", strings.NewReader(string(body))))
		if w.opened == link {
			t.Errorf("%s: opened %q", link, w.opened)
		}
	}

}
