package provider

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

const (
	week      = 7 * 24 * time.Hour
	fiveHours = 5 * time.Hour
)

func win(name string, span time.Duration, used float64, resets time.Time) QuotaWindow {
	w := QuotaWindow{Name: name, Used: used, Span: span}
	if !resets.IsZero() {
		w.ResetsAt = &resets
	}
	return w
}

func recordingProxy(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.URL.String())
		mu.Unlock()
		w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}
