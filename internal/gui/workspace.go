package gui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/workspace"
)

func workspaceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspace", func(w http.ResponseWriter, r *http.Request) {
		s, err := workspace.Snapshot()
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSONSame(w, r, s)
	})
	mux.HandleFunc("POST /api/workspace", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			workspace.Command
			ImageData string `json:"imageData,omitempty"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			fail(w, err)
			return
		}
		if dec.Decode(new(any)) != io.EOF || req.AttachmentID != "" || req.ImageData != "" && req.Op != "verify" {
			fail(w, errors.New("workspace: invalid command or attachment"))
			return
		}
		if req.ImageData != "" {
			id, err := workspace.SaveEvidence(req.ImageData)
			if err != nil {
				fail(w, err)
				return
			}
			req.AttachmentID = id
		}
		result, err := workspace.Apply(req.Command, false)
		if err != nil || result.Duplicate {
			workspace.RemoveEvidence(req.AttachmentID)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, result)
	})
	mux.HandleFunc("GET /api/workspace/evidence/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		f, err := workspace.OpenEvidence(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "image/"+strings.Split(id, ".")[1])
		http.ServeContent(w, r, id, time.Time{}, f)
	})
}
