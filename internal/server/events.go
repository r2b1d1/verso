package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// events writes what the server does, one line each, for the person who runs
// it. It never writes the launch code, a cookie or a request body.
type events struct {
	mu  sync.Mutex
	out io.Writer
}

func (e *events) logf(format string, args ...any) {
	if e == nil || e.out == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	fmt.Fprintf(e.out, "%s %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// Logf returns a function that writes lines like the server's own to out, one
// each, for parts of verso that report what they do. With a nil out it says nothing.
func Logf(out io.Writer) func(format string, args ...any) {
	if out == nil {
		return func(string, ...any) {}
	}
	e := &events{out: out}

	return e.logf
}

// recorder notes the status of a response, and the error code of a failed one,
// without changing what is sent.
type recorder struct {
	http.ResponseWriter
	status int
	body   []byte
	why    string // set by because: the cause of a refusal
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	if r.status >= 400 && len(r.body) < 300 {
		r.body = append(r.body, p[:min(len(p), 300-len(r.body))]...)
	}
	return r.ResponseWriter.Write(p)
}

// Unwrap lets http.ResponseController reach the connection, such as to extend a deadline.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

type whyKey struct{}

// because records, for the line the server writes about r, why it was refused.
func because(r *http.Request, why string) {
	if slot, ok := r.Context().Value(whyKey{}).(*string); ok {
		*slot = why
	}
}

// quietPaths are asked for all the time and say nothing a person needs.
var quietPaths = map[string]bool{"/api/tree": true, "/api/asset": true, "/api/changes": true, "/api/status": true, "/api/seen": true}

// logging says what the app asks of the server: changes, and anything refused or failed.
func (s *Server) logging(next http.Handler) http.Handler {
	if s.events == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || quietPaths[r.URL.Path] {
			// Still say when something outside the app is refused.
			rec := &recorder{ResponseWriter: w}
			next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), whyKey{}, &rec.why)))
			if rec.status >= 400 && r.URL.Path != "/favicon.ico" {
				s.events.logf("%s %s refused: %d %s", r.Method, r.URL.Path, rec.status, reason(rec))
			}
			return
		}
		start := time.Now()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), whyKey{}, &rec.why)))
		line := fmt.Sprintf("%s %s → %d", r.Method, r.URL.Path, rec.status)
		if file := r.URL.Query().Get("path"); file != "" {
			line = fmt.Sprintf("%s %s %s → %d", r.Method, r.URL.Path, file, rec.status)
		}
		switch {
		case r.URL.Path == "/api/session" && rec.status < 400:
			line = "a browser signed in"
		case r.URL.Path == "/api/session":
			line = "a sign-in was refused: " + reason(rec)
		case rec.status >= 400:
			line += " " + reason(rec)
		}
		if d := time.Since(start); d > time.Second {
			line += fmt.Sprintf(" (%s)", d.Round(100*time.Millisecond))
		}
		s.events.logf("%s", line)
	})
}

// reason is the error code, and detail if any, a failed response carried.
func reason(r *recorder) string {
	if r.why != "" {
		return r.why
	}
	text := strings.TrimSpace(string(r.body))
	if text == "" {
		return http.StatusText(r.status)
	}
	return text
}
