package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/r2b1d1/verso/internal/seen"
)

func readStatus(t *testing.T, f *fixture) statusReply {
	t.Helper()
	w := f.do("GET", "/api/status", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}
	var got statusReply
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestStatusMarksListedFilesOnly(t *testing.T) {
	f, _ := historyFixture(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.md", "edited again\n")
	write("new.md", "new\n")
	write("notes.txt", "not a document\n")
	if err := os.MkdirAll(filepath.Join(f.dir, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(".hidden/x.md", "in a skipped folder\n")

	got := readStatus(t, f)
	if got.Unknown || len(got.Files) != 2 || got.Files["a.md"] != "M" || got.Files["new.md"] != "?" {
		t.Fatalf("got %+v", got)
	}

	// Reused for a moment, so a page that asks often does not make git work each time.
	write("another.md", "x\n")
	if again := readStatus(t, f); len(again.Files) != 2 {
		t.Fatalf("not reused: %+v", again)
	}
	f.srv.status.mu.Lock()
	f.srv.status.at = time.Now().Add(-time.Minute)
	f.srv.status.mu.Unlock()
	if later := readStatus(t, f); len(later.Files) != 3 {
		t.Fatalf("not refreshed: %+v", later)
	}
}

func TestStatusNeedsSignIn(t *testing.T) {
	f, _ := historyFixture(t)
	cookie := f.cookie
	f.cookie = nil
	expect(t, "no session", f.do("GET", "/api/status", ""), http.StatusUnauthorized, "unauthorized")
	f.cookie = cookie
	expect(t, "write method", f.do("POST", "/api/status", ""), http.StatusNotFound, "not_found")
}

func TestStatusWithoutGitHasNothingToMark(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	got := readStatus(t, f)
	if got.Unknown || len(got.Files) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestStatusSaysWhichMarkedFilesWereSeen(t *testing.T) {
	data := t.TempDir()
	f, _ := historyFixtureWith(t, func(c *Config, dir string) { c.Seen = seen.New(data, dir) })
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(f.dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	version := func(name string) string {
		t.Helper()
		w := f.do("GET", "/api/file?path="+name, "")
		var file struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil || file.Version == "" {
			t.Fatalf("file: %d %s", w.Code, w.Body)
		}
		return file.Version
	}

	write("a.md", "edited\n")
	write("new.md", "new\n")
	if got := readStatus(t, f); len(got.Files) != 2 || len(got.Seen) != 0 {
		t.Fatalf("nothing is seen yet: %+v", got)
	}

	// Marking a version as seen is noticed at once, and only for that file.
	if w := f.do("PUT", "/api/seen", `{"path":"a.md","version":"`+version("a.md")+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	got := readStatus(t, f)
	if len(got.Files) != 2 || len(got.Seen) != 1 || got.Seen[0] != "a.md" {
		t.Fatalf("a.md was marked: %+v", got)
	}

	// A new change is not covered by what was seen.
	write("a.md", "edited again\n")
	f.srv.status.forget()
	if got := readStatus(t, f); len(got.Seen) != 0 || got.Files["a.md"] != "M" {
		t.Fatalf("changed again: %+v", got)
	}
}

func TestStatusDoesNotReadHugeFilesToTellIfSeen(t *testing.T) {
	data := t.TempDir()
	f, _ := historyFixtureWith(t, func(c *Config, dir string) { c.Seen = seen.New(data, dir) })
	big := strings.Repeat("x", maxCheckedSize+10)
	if err := os.WriteFile(filepath.Join(f.dir, "a.md"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if v, err := f.srv.ws.Version("a.md", maxCheckedSize); err == nil || v != "" {
		t.Fatalf("read a file over the limit: %q %v", v, err)
	}
	// Even if it was marked as seen, it is not listed: it cannot be checked.
	version, _ := f.srv.ws.Version("a.md", 1<<30)
	if err := f.srv.seen.Set("a.md", version); err != nil {
		t.Fatal(err)
	}
	if got := readStatus(t, f); len(got.Seen) != 0 || got.Files["a.md"] != "M" {
		t.Fatalf("got %+v", got)
	}
}
