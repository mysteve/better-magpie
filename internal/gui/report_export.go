package gui

import (
	"bufio"
	"bytes"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/lazyre"
)

const workspaceReportLimit = 72 << 20 // 64 MiB of screenshots plus text and container overhead.

var workspaceReportName = lazyre.New(`^better-workspace-(\d{4}-\d{2}-\d{2})-(\d{4}-\d{2}-\d{2})\.(md|zip|docx)$`)

// Only the desktop view uses this route. The browser must download its own
// files without writing anything on the machine serving the web app.
func workspaceReportRoutes(mux *http.ServeMux) {
	var writing sync.Mutex
	mux.HandleFunc("POST /api/workspace/report", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		parts := workspaceReportName.FindStringSubmatch(name)
		if parts == nil || parts[1] > parts[2] {
			fail(w, errors.New("workspace: invalid report filename"))
			return
		}
		for _, date := range parts[1:3] {
			if _, err := time.Parse(time.DateOnly, date); err != nil {
				fail(w, errors.New("workspace: invalid report date"))
				return
			}
		}
		if r.ContentLength > workspaceReportLimit {
			fail(w, &http.MaxBytesError{Limit: workspaceReportLimit})
			return
		}
		in := bufio.NewReader(http.MaxBytesReader(w, r.Body, workspaceReportLimit))
		signature, _ := in.Peek(4)
		if len(signature) == 0 || parts[3] != "md" && !bytes.Equal(signature, []byte("PK\x03\x04")) {
			fail(w, errors.New("workspace: empty or invalid report"))
			return
		}
		ext := "." + parts[3]
		// Serialize simultaneous exports so saveDownload chooses a new name.
		writing.Lock()
		path, err := saveDownload(downloads(), name[:len(name)-len(ext)], ext, in)
		writing.Unlock()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]string{"path": tilde(path)})
	})
}
