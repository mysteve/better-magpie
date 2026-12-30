package gui

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRetiredEndpoints(t *testing.T) {
	sandboxHome(t)
	h := Handler(nil, nil)
	for _, path := range []string{
		"/api/artifacts", "/api/artifacts/delete", "/api/sessions",
		"/api/sessions/restore", "/api/settings/search-all", "/api/settings/search-count",
		"/api/settings/page-reader", "/api/settings/search-fetch",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
			if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s returned %d", method, path, rec.Code)
			}
		}
	}
}
