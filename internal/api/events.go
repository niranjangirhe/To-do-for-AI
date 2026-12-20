package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/niranjangirhe/To-do-for-AI/internal/core"
)

// heartbeat keeps idle connections (and proxies) from timing out.
var heartbeat = 25 * time.Second

// events streams change events to a browser with Server-Sent Events.
// If a client falls behind, the stream is closed; the browser reconnects
// on its own and the page refetches, so nothing is silently missed.
func (a *api) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "internal", "", "streaming not supported")
		return
	}
	// The server has no write timeout, but clear any deadline just in case.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})

	ch := make(chan core.Event, 64)
	overflow := make(chan struct{}, 1)
	unsub := a.svc.OnChange(func(e core.Event) {
		select {
		case ch <- e:
		default:
			select {
			case overflow <- struct{}{}:
			default:
			}
		}
	})
	defer unsub()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 2000\n: connected\n\n")
	flusher.Flush()

	tick := time.NewTicker(heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-overflow:
			return
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		case e := <-ch:
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "event: change\ndata: %s\n\n", b)
			flusher.Flush()
		}
	}
}
