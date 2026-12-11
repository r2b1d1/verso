package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2b1d1/verso/internal/seen"
)

var seenV1 = strings.Repeat("c", 64)

func withSeen(t *testing.T) (*fixture, string) {
	t.Helper()
	data := t.TempDir()
	f := setupWith(t, func(c *Config, dir string) { c.Seen = seen.New(data, dir) })
	f.signIn()
	return f, data
}

func TestSeenIsRemembered(t *testing.T) {
	f, data := withSeen(t)
	w := f.do("GET", "/api/seen?path=a.md", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"version":""}` {
		t.Fatalf("before: %d %s", w.Code, w.Body)
	}
	if w := f.do("PUT", "/api/seen", `{"path":"a.md","version":"`+seenV1+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	w = f.do("GET", "/api/seen?path=a.md", "")
	if !strings.Contains(w.Body.String(), seenV1) {
		t.Fatalf("after: %s", w.Body)
	}
	// It is in the data folder, not anywhere in the served folder, and holds no text.
	files, _ := filepath.Glob(filepath.Join(data, "seen", "*.json"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	raw, _ := os.ReadFile(files[0])
	if strings.Contains(string(raw), "hello") {
		t.Fatalf("text in the memory: %s", raw)
	}
	if left, _ := filepath.Glob(filepath.Join(f.dir, "*", "*.json")); len(left) != 0 {
		t.Fatalf("in the served folder: %v", left)
	}
}

func TestSeenRefusals(t *testing.T) {
	f, _ := withSeen(t)
	put := func(body string) *httptest.ResponseRecorder { return f.do("PUT", "/api/seen", body) }
	expect(t, "outside the folder", f.do("GET", "/api/seen?path=../a.md", ""), http.StatusForbidden, "forbidden")
	expect(t, "not a document", f.do("GET", "/api/seen?path=s.txt", ""), http.StatusUnsupportedMediaType, "unsupported_type")
	expect(t, "missing file", f.do("GET", "/api/seen?path=none.md", ""), http.StatusNotFound, "not_found")
	expect(t, "put outside", put(`{"path":"../a.md","version":"`+seenV1+`"}`), http.StatusForbidden, "forbidden")
	expect(t, "put missing", put(`{"path":"none.md","version":"`+seenV1+`"}`), http.StatusNotFound, "not_found")
	expect(t, "short version", put(`{"path":"a.md","version":"abc"}`), http.StatusBadRequest, "bad_request")
	expect(t, "upper case", put(`{"path":"a.md","version":"`+strings.ToUpper(seenV1)+`"}`), http.StatusBadRequest, "bad_request")
	expect(t, "extra field", put(`{"path":"a.md","version":"`+seenV1+`","x":1}`), http.StatusBadRequest, "bad_request")
	expect(t, "too big", put(`{"path":"a.md","version":"`+strings.Repeat("c", 9000)+`"}`), http.StatusRequestEntityTooLarge, "too_large")
	expect(t, "not from the page", f.do("PUT", "/api/seen", `{"path":"a.md","version":"`+seenV1+`"}`, func(r *http.Request) { r.Header.Del(writeHeader) }), http.StatusForbidden, "forbidden")
	expect(t, "another method", f.do("DELETE", "/api/seen", ""), http.StatusNotFound, "not_found")

	cookie := f.cookie
	f.cookie = nil
	expect(t, "no session (get)", f.do("GET", "/api/seen?path=a.md", ""), http.StatusUnauthorized, "unauthorized")
	expect(t, "no session (put)", put(`{"path":"a.md","version":"`+seenV1+`"}`), http.StatusUnauthorized, "unauthorized")
	f.cookie = cookie
}

func TestSeenWithoutADataFolderRemembersNothing(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	if w := f.do("PUT", "/api/seen", `{"path":"a.md","version":"`+seenV1+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	w := f.do("GET", "/api/seen?path=a.md", "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"version":""}` {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
}

func hashOf(s string) string {
	h := sha256.Sum256([]byte(s))

	return hex.EncodeToString(h[:])
}

func TestSeenBaseIsFoundInTheHistory(t *testing.T) {
	data := t.TempDir()
	f, _ := historyFixtureWith(t, func(c *Config, dir string) { c.Seen = seen.New(data, dir) })
	read := func() string {
		w := f.do("GET", "/api/file?path=a.md", "")
		var file struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil {
			t.Fatal(err)
		}

		return file.Version
	}

	// Nothing remembered: nothing to give.
	expect(t, "nothing seen", f.do("GET", "/api/seen/base?path=a.md", ""), http.StatusNotFound, "not_found")

	// The committed version is marked as seen, then the file is rewritten and committed by someone else.
	committed := read()
	if w := f.do("PUT", "/api/seen", `{"path":"a.md","version":"`+committed+`"}`); w.Code != http.StatusNoContent {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "a.md"), []byte("rewritten\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-a", "-m", "agent")
	cmd.Dir = f.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v %s", err, out)
	}

	w := f.do("GET", "/api/seen/base?path=a.md", "")
	var base struct{ Content, Commit string }
	if err := json.Unmarshal(w.Body.Bytes(), &base); err != nil || w.Code != http.StatusOK || base.Content != "changed\n" || len(base.Commit) != 40 {
		t.Fatalf("base: %d %s", w.Code, w.Body)
	}
	if hashOf(base.Content) != committed {
		t.Fatalf("not the seen version")
	}

	// Git shows the file clean, yet it is flagged because it differs from what was seen.
	f.srv.status.forget()
	got := readStatus(t, f)
	if got.Files["a.md"] != "M" || len(got.Seen) != 0 {
		t.Fatalf("status: %+v", got)
	}

	// Refusals.
	expect(t, "outside", f.do("GET", "/api/seen/base?path=../a.md", ""), http.StatusForbidden, "forbidden")
	cookie := f.cookie
	f.cookie = nil
	expect(t, "no session", f.do("GET", "/api/seen/base?path=a.md", ""), http.StatusUnauthorized, "unauthorized")
	f.cookie = cookie
}
