package server

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/r2b1d1/verso/internal/watch"
	"github.com/r2b1d1/verso/internal/workspace"
)

func withChanges(t *testing.T) (*fixture, *watch.Watcher) {
	t.Helper()
	var w *watch.Watcher
	f := setupWith(t, func(c *Config, dir string) {
		w = watch.New(watch.Config{Dir: dir, Document: workspace.Listed, SkipDir: workspace.SkipsDir})
		c.Changes = w
	})
	t.Cleanup(w.Close)
	return f, w
}

// open connects to the stream on a real listener, as the browser does.
func (f *fixture) open(t *testing.T, edit ...func(*http.Request)) *http.Response {
	t.Helper()
	ts := httptest.NewServer(f.h)
	t.Cleanup(ts.Close)
	req, _ := http.NewRequest("GET", ts.URL+"/api/changes", nil)
	req.Host = host
	if f.cookie != nil {
		req.AddCookie(f.cookie)
	}
	for _, e := range edit {
		e(req)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// event reads the next event: its name and data.
func event(t *testing.T, r *bufio.Reader) (string, string) {
	t.Helper()
	got := make(chan [2]string, 1)
	go func() {
		var name, data string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				got <- [2]string{"error", err.Error()}
				return
			}
			line = strings.TrimRight(line, "\n")
			switch {
			case line == "" && name != "":
				got <- [2]string{name, data}
				return
			case strings.HasPrefix(line, "event: "):
				name = line[7:]
			case strings.HasPrefix(line, "data: "):
				data = line[6:]
			}
		}
	}()
	select {
	case e := <-got:
		return e[0], e[1]
	case <-time.After(3 * time.Second):
		t.Fatal("no event")
		return "", ""
	}
}

func TestChangesNeedSignIn(t *testing.T) {
	f, _ := withChanges(t)
	expect(t, "no cookie", f.do("GET", "/api/changes", ""), 401, "unauthorized")
	f.signIn()
	expect(t, "another site", f.do("GET", "/api/changes", "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }), 403, "forbidden")
	expect(t, "another host", f.do("GET", "/api/changes", "", func(r *http.Request) { r.Host = "evil.test" }), 403, "forbidden")
}

func TestChangesOffWithoutWatcher(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	expect(t, "no watcher", f.do("GET", "/api/changes", ""), 404, "not_found")
}

func TestChangesStream(t *testing.T) {
	f, w := withChanges(t)
	f.signIn()
	res := f.open(t)
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("got %d %v", res.StatusCode, res.Header)
	}
	r := bufio.NewReader(res.Body)
	if name, data := event(t, r); name != "ready" || data != `{"mode":"watch"}` {
		t.Fatalf("got %s %s", name, data)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "new.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if name, data := event(t, r); name != "change" || data != `{"paths":["new.md"]}` {
		t.Fatalf("got %s %s", name, data)
	}
	// Not listed: nothing is said about it, nor about its content.
	if err := os.WriteFile(filepath.Join(f.dir, "secret.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "b.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if name, data := event(t, r); name != "change" || data != `{"paths":["b.md"]}` {
		t.Fatalf("got %s %s", name, data)
	}
	// The stream ends when the watcher closes, so a shutdown is not held up.
	w.Close()
	if name, _ := event(t, r); name != "error" {
		t.Fatalf("stream still open: %s", name)
	}
}

func TestChangesStopWhenThePageLeaves(t *testing.T) {
	f, w := withChanges(t)
	f.signIn()
	res := f.open(t)
	event(t, bufio.NewReader(res.Body))
	if w.Mode() != "watch" {
		t.Fatalf("mode %q", w.Mode())
	}
	res.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for w.Mode() != "" {
		if time.Now().After(deadline) {
			t.Fatal("still watching with nobody listening")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestChangesBusy(t *testing.T) {
	f, w := withChanges(t)
	f.signIn()
	for {
		if _, err := w.Subscribe(); err != nil {
			break
		}
	}
	expect(t, "too many", f.do("GET", "/api/changes", ""), 503, "busy")
}

// lockedBuffer is a log the test can read while the server writes to it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestChangesAreLogged(t *testing.T) {
	var log lockedBuffer
	var w *watch.Watcher
	f := setupWith(t, func(c *Config, dir string) {
		c.Log = &log
		w = watch.New(watch.Config{Dir: dir, Document: workspace.Listed, SkipDir: workspace.SkipsDir, Log: Logf(&log)})
		c.Changes = w
	})
	t.Cleanup(w.Close)
	f.signIn()

	// Refused: the log says why.
	cookie := f.cookie
	f.cookie = nil
	f.do("GET", "/api/changes", "")
	f.cookie = cookie
	if got := log.String(); !strings.Contains(got, "GET /api/changes refused: 401") || !strings.Contains(got, "not signed in") {
		t.Fatalf("refusal not logged:\n%s", got)
	}

	res := f.open(t)
	r := bufio.NewReader(res.Body)
	event(t, r)
	if err := os.WriteFile(filepath.Join(f.dir, "a.md"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	event(t, r)
	got := log.String()
	for _, want := range []string{"watching " + f.dir + " with system notifications", "a page listens for changes (watch, 1 listening)", "changed: a.md (told 1 listening)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "changed\n") || strings.Contains(got, "hello") {
		t.Fatalf("file content in the log:\n%s", got)
	}

	res.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(log.String(), "a page stopped listening after") {
		if time.Now().After(deadline) {
			t.Fatalf("leaving not logged:\n%s", log.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := log.String(); !strings.Contains(got, "stopped watching "+f.dir+": no page is listening") {
		t.Fatalf("stop not logged:\n%s", got)
	}
}
