package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// heartbeat keeps proxies and the browser from closing a quiet stream.
const heartbeat = 25 * time.Second

// streamChanges tells the page, as server-sent events, which documents
// changed on disk. It carries paths only: the page asks for content through
// the usual calls, so everything it can learn is checked as always.
//
//	event: ready   data: {"mode":"watch"}   sent first, and again after a reconnection: look at everything
//	event: change  data: {"paths":["a.md"]} or {"all":true}
func (s *Server) streamChanges(w http.ResponseWriter, r *http.Request) {
	sub, err := s.changes.Subscribe()
	if err != nil {
		because(r, err.Error())
		fail(w, http.StatusServiceUnavailable, "busy")
		return
	}
	opened := time.Now()
	s.events.logf("a page listens for changes (%s, %d listening)", s.changes.Mode(), s.changes.Listeners())
	defer func() {
		sub.Close()
		s.events.logf("a page stopped listening after %s (%d left)", time.Since(opened).Round(time.Second), s.changes.Listeners())
	}()

	// A stream lives longer than the server's timeouts for ordinary requests.
	rc := http.NewResponseController(w)
	rc.SetWriteDeadline(time.Time{})
	rc.SetReadDeadline(time.Time{})

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	mode, _ := json.Marshal(map[string]string{"mode": s.changes.Mode()})
	if _, err := fmt.Fprintf(w, "retry: 3000\nevent: ready\ndata: %s\n\n", mode); err != nil || rc.Flush() != nil {
		return
	}

	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		var out string
		select {
		case <-r.Context().Done():
			return
		case <-sub.Done():
			return
		case <-beat.C:
			out = ": \n\n"
		case <-sub.C():
			change := sub.Take()
			body, _ := json.Marshal(change)
			out = "event: change\ndata: " + string(body) + "\n\n"
		}
		if _, err := fmt.Fprint(w, out); err != nil || rc.Flush() != nil {
			return
		}
	}
}
