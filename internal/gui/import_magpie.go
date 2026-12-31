package gui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/yetone/magpie/internal/provider"
)

func importMagpieRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/import-magpie/preview", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "no-store")
		out, err := provider.PreviewMagpie(r.URL.Query().Get("dir"))
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
	mux.HandleFunc("POST /api/import-magpie", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Dir string   `json:"dir"`
			IDs []string `json:"ids"`
		}
		if r.ContentLength != 0 {
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
				fail(rw, errors.New("invalid Magpie import request"))
				return
			}
		}
		out, err := provider.ImportMagpie(in.Dir, in.IDs)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, out)
	})
}
