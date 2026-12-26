package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/r2b1d1/verso/internal/history"
	"github.com/r2b1d1/verso/internal/workspace"
)

const host = "127.0.0.1:4000"

type fixture struct {
	t      *testing.T
	dir    string
	srv    *Server
	h      http.Handler
	cookie *http.Cookie
}

func setup(t *testing.T, remoteImages bool) *fixture {
	t.Helper()
	return setupWith(t, nil, remoteImages)
}

// setupWith lets a test change the configuration, and the folder, before the server starts.
func setupWith(t *testing.T, edit func(*Config, string), remoteImages ...bool) *fixture {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{"a.md": "hello\n", "i.svg": "<svg/>", "s.txt": "secret"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	config := Config{Workspace: ws, UI: fstest.MapFS{}, Origin: "http://" + host, Port: "4000", RemoteImages: len(remoteImages) > 0 && remoteImages[0]}
	if edit != nil {
		edit(&config, dir)
	}
	srv, err := New(config)
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{t: t, dir: dir, srv: srv, h: srv.Handler()}
}

// do sends a request as our own page would; edit can break it.
func (f *fixture) do(method, target, body string, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+target, strings.NewReader(body))
	if method != http.MethodGet {
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set(writeHeader, "1")
		r.Header.Set("Content-Type", "application/json")
	}
	if f.cookie != nil {
		r.AddCookie(f.cookie)
	}
	for _, e := range edit {
		e(r)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func (f *fixture) signIn() {
	f.t.Helper()
	_, code, ok := strings.Cut(f.srv.LaunchURL(), "#code=")
	if !ok || code == "" {
		f.t.Fatal("no launch code")
	}
	w := f.do("POST", "/api/session", `{"code":"`+code+`"}`)
	if w.Code != http.StatusNoContent || len(w.Result().Cookies()) != 1 {
		f.t.Fatalf("sign in: %d %s", w.Code, w.Body)
	}
	f.cookie = w.Result().Cookies()[0]
}

func expect(t *testing.T, what string, w *httptest.ResponseRecorder, status int, key string) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != status || body.Error != key {
		t.Errorf("%s: got %d %q, want %d %q", what, w.Code, body.Error, status, key)
	}
}

func TestSignIn(t *testing.T) {
	f := setup(t, false)
	_, code, _ := strings.Cut(f.srv.LaunchURL(), "#code=")
	expect(t, "wrong code", f.do("POST", "/api/session", `{"code":"nope"}`), 401, "unauthorized")
	expect(t, "empty code", f.do("POST", "/api/session", `{"code":""}`), 401, "unauthorized")
	f.signIn()
	if !f.cookie.HttpOnly || f.cookie.SameSite != http.SameSiteStrictMode || f.cookie.Name != "verso_4000" {
		t.Errorf("cookie = %+v", f.cookie)
	}
	expect(t, "reused code", f.do("POST", "/api/session", `{"code":"`+code+`"}`), 401, "unauthorized")
	expect(t, "empty code after use", f.do("POST", "/api/session", `{"code":""}`), 401, "unauthorized")
}

func TestNeedsCookie(t *testing.T) {
	f := setup(t, false)
	for _, c := range [][2]string{{"GET", "/api/tree"}, {"GET", "/api/file?path=a.md"}, {"PUT", "/api/file"}, {"POST", "/api/file"}, {"DELETE", "/api/file"}, {"GET", "/api/asset?path=i.svg"}, {"GET", "/api/include?path=a.puml"}} {
		expect(t, "no cookie "+c[1], f.do(c[0], c[1], "{}"), 401, "unauthorized")
		f.cookie = &http.Cookie{Name: "verso_4000", Value: "forged"}
		expect(t, "forged cookie "+c[1], f.do(c[0], c[1], "{}"), 401, "unauthorized")
		f.cookie = nil
	}
}

func TestForeignRequests(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	save := `{"path":"a.md","content":"pwn","baseVersion":"x"}`
	set := func(k, v string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set(k, v) }
	}
	for _, bad := range []string{"evil.example:4000", "localhost:4000", "127.0.0.1:4001"} {
		rehost := func(r *http.Request) { r.Host = bad }
		expect(t, "host "+bad, f.do("GET", "/api/tree", "", rehost), 403, "forbidden")
		expect(t, "host on UI "+bad, f.do("GET", "/", "", rehost), 403, "forbidden")
	}
	for what, edit := range map[string]func(*http.Request){
		"foreign origin": set("Origin", "http://evil.example"),
		"other port":     set("Origin", "http://127.0.0.1:4001"),
		"no origin":      func(r *http.Request) { r.Header.Del("Origin") },
		"no header":      func(r *http.Request) { r.Header.Del(writeHeader) },
		"form post":      set("Content-Type", "text/plain"),
		"cross-site":     set("Sec-Fetch-Site", "cross-site"),
		"same-site":      set("Sec-Fetch-Site", "same-site"),
	} {
		expect(t, what, f.do("PUT", "/api/file", save, edit), 403, "forbidden")
	}
	for _, method := range []string{"POST", "DELETE"} {
		expect(t, "foreign "+method, f.do(method, "/api/file", `{"path":"a.md"}`, set("Origin", "http://evil.example")), 403, "forbidden")
		expect(t, "plain "+method, f.do(method, "/api/file", `{"path":"a.md"}`, func(r *http.Request) { r.Header.Del(writeHeader) }), 403, "forbidden")
	}
	if _, err := os.Stat(filepath.Join(f.dir, "a.md")); err != nil {
		t.Error("a foreign request deleted a file")
	}
	expect(t, "same-site read", f.do("GET", "/api/asset?path=i.svg", "", set("Sec-Fetch-Site", "same-site")), 403, "forbidden")
}

func TestPublicAddress(t *testing.T) {
	f := setup(t, false)
	srv, err := New(Config{Workspace: f.srv.ws, UI: fstest.MapFS{}, Origin: "https://Notes.Example.com:443/", Port: "4000"})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, f.h = srv, srv.Handler()
	if !strings.HasPrefix(srv.LaunchURL(), "https://notes.example.com/#code=") {
		t.Errorf("launch address %s", srv.LaunchURL())
	}
	// What a proxy forwards: the public Host and the browser's Origin.
	public := func(r *http.Request) {
		r.Host = "notes.example.com"
		if r.Method != http.MethodGet {
			r.Header.Set("Origin", "https://notes.example.com")
		}
	}
	_, code, _ := strings.Cut(srv.LaunchURL(), "#code=")
	w := f.do("POST", "/api/session", `{"code":"`+code+`"}`, public)
	if w.Code != 204 || !w.Result().Cookies()[0].Secure {
		t.Fatalf("sign in: %d %v", w.Code, w.Result().Cookies())
	}
	f.cookie = w.Result().Cookies()[0]
	expect(t, "public host", f.do("GET", "/api/tree", "", public), 200, "")
	expect(t, "local host", f.do("GET", "/api/tree", ""), 403, "forbidden")
	expect(t, "plain http origin", f.do("PUT", "/api/file", "{}", public, func(r *http.Request) {
		r.Header.Set("Origin", "http://notes.example.com")
	}), 403, "forbidden")
}

func TestParseOrigin(t *testing.T) {
	for in, want := range map[string]string{
		"https://notes.example.com":      "https://notes.example.com",
		"HTTPS://Notes.Example.com/":     "https://notes.example.com",
		"https://notes.example.com:443":  "https://notes.example.com",
		"http://notes.example.com:80":    "http://notes.example.com",
		"https://notes.example.com:8443": "https://notes.example.com:8443",
		"http://notes.example.com:443":   "http://notes.example.com:443",
		"http://127.0.0.1:63827":         "http://127.0.0.1:63827",
		"https://[::1]:8443":             "https://[::1]:8443",
	} {
		if got, err := ParseOrigin(in); err != nil || got != want {
			t.Errorf("ParseOrigin(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "notes.example.com", "ftp://x", "https://", "https://:443", "https://u:p@x.test",
		"https://x.test/verso", "https://x.test?a=1", "https://x.test#a", "https://*.test", "https://x y"} {
		if got, err := ParseOrigin(in); err == nil {
			t.Errorf("ParseOrigin(%q) = %q", in, got)
		}
	}
}

func TestReadSave(t *testing.T) {
	f := setup(t, false)
	f.signIn()

	var file workspace.File
	w := f.do("GET", "/api/file?path=a.md", "")
	if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil || file.Content != "hello\n" {
		t.Fatalf("read: %d %s", w.Code, w.Body)
	}
	put := func(body string) *httptest.ResponseRecorder { return f.do("PUT", "/api/file", body) }
	v := `"baseVersion":"` + file.Version + `"`

	expect(t, "no content", put(`{"path":"a.md",`+v+`}`), 400, "bad_request")
	expect(t, "unknown field", put(`{"path":"a.md","content":"x","create":true,`+v+`}`), 400, "bad_request")
	expect(t, "trailing data", put(`{"path":"a.md","content":"x",`+v+`}{}`), 400, "bad_request")
	expect(t, "not json", put(`nope`), 400, "bad_request")
	expect(t, "oversize body", put(`{"content":"`+strings.Repeat("a", maxBody)+`"}`), 413, "too_large")
	expect(t, "oversize file", put(`{"path":"a.md","content":"`+strings.Repeat("a", workspace.MaxFileSize+1)+`",`+v+`}`), 413, "too_large")
	expect(t, "not markdown", put(`{"path":"s.txt","content":"x",`+v+`}`), 415, "unsupported_type")
	expect(t, "traversal", put(`{"path":"../a.md","content":"x",`+v+`}`), 403, "forbidden")
	expect(t, "new file", put(`{"path":"new.md","content":"x",`+v+`}`), 404, "not_found")
	expect(t, "stale", put(`{"path":"a.md","content":"x","baseVersion":"old"}`), 409, "conflict")

	expect(t, "save", put(`{"path":"a.md","content":"bye\n",`+v+`}`), 200, "")
	if b, _ := os.ReadFile(filepath.Join(f.dir, "a.md")); string(b) != "bye\n" {
		t.Errorf("disk = %q", b)
	}
	expect(t, "tree", f.do("GET", "/api/tree", ""), 200, "")
	expect(t, "unknown route", f.do("GET", "/api/nothing", ""), 404, "not_found")
}

func TestCreateAndDelete(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	post := func(body string) *httptest.ResponseRecorder { return f.do("POST", "/api/file", body) }
	del := func(body string) *httptest.ResponseRecorder { return f.do("DELETE", "/api/file", body) }

	expect(t, "exists", post(`{"path":"a.md"}`), 409, "exists")
	expect(t, "bad name", post(`{"path":"a?.md"}`), 400, "bad_name")
	expect(t, "traversal", post(`{"path":"../x.md"}`), 400, "bad_name")
	expect(t, "other type", post(`{"path":"x.sh"}`), 415, "unsupported_type")
	expect(t, "with content", post(`{"path":"n.md","content":"x"}`), 400, "bad_request")
	w := post(`{"path":"new/n.md"}`)
	var file workspace.File
	if err := json.Unmarshal(w.Body.Bytes(), &file); err != nil || w.Code != 201 || file.Path != "new/n.md" {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}

	expect(t, "stale", del(`{"path":"new/n.md","baseVersion":"old"}`), 409, "conflict")
	expect(t, "no version", del(`{"path":"new/n.md"}`), 409, "conflict")
	expect(t, "delete other type", del(`{"path":"s.txt","baseVersion":"x"}`), 415, "unsupported_type")
	expect(t, "delete outside", del(`{"path":"../a.md","baseVersion":"x"}`), 403, "forbidden")
	expect(t, "delete", del(`{"path":"new/n.md","baseVersion":"`+file.Version+`"}`), 204, "")
	expect(t, "gone", del(`{"path":"new/n.md","baseVersion":"`+file.Version+`"}`), 404, "not_found")
	expect(t, "oversize", post(`{"path":"`+strings.Repeat("a", 9000)+`.md"}`), 413, "too_large")
}

func TestAssetsAndHeaders(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	w := f.do("GET", "/api/asset?path=i.svg", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" ||
		!strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("asset: %d %v", w.Code, w.Header())
	}
	expect(t, "text asset", f.do("GET", "/api/asset?path=s.txt", ""), 415, "unsupported_type")
	if script := f.do("GET", "/", "").Header().Get("Content-Security-Policy"); !strings.Contains(script, "script-src 'self' 'wasm-unsafe-eval';") ||
		strings.Contains(script, "'unsafe-eval'") {
		t.Errorf("script policy: %q", script)
	}

	page := f.do("GET", "/", "")
	csp := page.Header().Get("Content-Security-Policy")
	if !strings.Contains(page.Body.String(), "UI not built") || !strings.Contains(csp, "img-src 'self' data:;") ||
		page.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("page: %q %s", csp, page.Body)
	}
	remote := setup(t, true).do("GET", "/", "")
	if csp := remote.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: https: http:;") {
		t.Errorf("remote images: %q", csp)
	}
}

func TestIncludeRequests(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	foreign := func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }

	expect(t, "missing", f.do("GET", "/api/include?path=gone.iuml", ""), 404, "not_found")
	expect(t, "other type", f.do("GET", "/api/include?path=s.txt", ""), 415, "unsupported_type")
	expect(t, "outside", f.do("GET", "/api/include?path=../x.iuml", ""), 403, "forbidden")
	expect(t, "same-site", f.do("GET", "/api/include?path=gone.iuml", "", foreign), 403, "forbidden")
}

func TestExportPDF(t *testing.T) {
	f := setup(t, false)
	body := `{"path":"a.md","content":"# hi \u4e2d","diagrams":[]}`
	expect(t, "no cookie", f.do("POST", "/api/pdf", body), 401, "unauthorized")
	f.signIn()
	w := f.do("POST", "/api/pdf", body)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF-") ||
		w.Header().Get("X-Verso-Missing") != "1" || w.Header().Get("Content-Disposition") != "attachment" {
		t.Fatalf("export: %d %v", w.Code, w.Header())
	}
	expect(t, "other origin", f.do("POST", "/api/pdf", body, func(r *http.Request) { r.Header.Set("Origin", "http://evil") }), 403, "forbidden")
	expect(t, "no header", f.do("POST", "/api/pdf", body, func(r *http.Request) { r.Header.Del(writeHeader) }), 403, "forbidden")
	for path, want := range map[string]string{"../a.md": "forbidden", "none.md": "not_found", "s.txt": "unsupported_type"} {
		w := f.do("POST", "/api/pdf", `{"path":"`+path+`","content":"x"}`)
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	expect(t, "no content", f.do("POST", "/api/pdf", `{"path":"a.md"}`), 400, "bad_request")
	expect(t, "unknown field", f.do("POST", "/api/pdf", `{"path":"a.md","content":"x","url":"http://x"}`), 400, "bad_request")
	big := `{"path":"a.md","content":"` + strings.Repeat("x", workspace.MaxFileSize+1) + `"}`
	expect(t, "large content", f.do("POST", "/api/pdf", big), 413, "too_large")
	many := `{"path":"a.md","content":"x","diagrams":[` + strings.Repeat(`{},`, maxDiagrams) + `{}]}`
	expect(t, "many diagrams", f.do("POST", "/api/pdf", many), 400, "bad_request")
	long := `{"path":"a.md","content":"` + strings.Repeat(`---\n\n`, 100_000) + `"}`
	expect(t, "too many pages", f.do("POST", "/api/pdf", long), 413, "pdf_too_long")
	wide := `{"path":"a.md","content":"` + strings.Repeat("|x", 5000) + `|\n` + strings.Repeat("|-", 5000) + `|\n` + strings.Repeat(`|y|\n`, 2000) + `"}`
	expect(t, "wide table", f.do("POST", "/api/pdf", wide), 422, "pdf_too_complex")
	expect(t, "after it", f.do("POST", "/api/pdf", body), 200, "")
}

func TestExportNeverStalls(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	f.srv.exportTime = 300 * time.Millisecond
	body := `{"path":"a.md","content":"hi"}`

	// Another export holds the turn: this one gives up in time.
	f.srv.exporting <- struct{}{}
	start := time.Now()
	expect(t, "busy", f.do("POST", "/api/pdf", body), 503, "pdf_busy")
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("waited %v", d)
	}
	// A browser that goes away stops waiting at once.
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	f.srv.exportTime = time.Minute
	start = time.Now()
	f.do("POST", "/api/pdf", body, func(r *http.Request) { *r = *r.WithContext(gone) })
	if d := time.Since(start); d > time.Second {
		t.Errorf("waited %v for a browser that left", d)
	}
	<-f.srv.exporting

	f.srv.exportTime = time.Millisecond
	long := `{"path":"a.md","content":"` + strings.Repeat(`some words here\n\n`, 20_000) + `"}`
	expect(t, "out of time", f.do("POST", "/api/pdf", long), 503, "pdf_timeout")
	// The turn is free again soon, and the next export works.
	f.srv.exportTime = exportTime
	expect(t, "after it", f.do("POST", "/api/pdf", body), 200, "")
}

func TestPicturesAreBounded(t *testing.T) {
	f := setup(t, false)
	const size = workspace.MaxAssetSize
	if err := os.WriteFile(filepath.Join(f.dir, "big.svg"), make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dir, "over.svg"), make([]byte, size+1), 0o644); err != nil {
		t.Fatal(err)
	}

	read := f.srv.pictures()
	if data, err := read("i.svg"); err != nil || string(data) != "<svg/>" {
		t.Fatalf("a small picture: %q, %v", data, err)
	}
	if _, err := read("over.svg"); !errors.Is(err, workspace.ErrTooLarge) {
		t.Errorf("a picture over the limit for one: %v", err)
	}
	if _, err := read("s.txt"); !errors.Is(err, workspace.ErrUnsupported) {
		t.Errorf("a file that is not a picture: %v", err)
	}
	if _, err := read("../x.svg"); !errors.Is(err, workspace.ErrForbidden) {
		t.Errorf("a picture outside the folder: %v", err)
	}

	// The pictures of one document share a total; one that no longer fits is refused,
	// and a smaller one still fits.
	read = f.srv.pictures()
	for i := 0; i < maxPictures/size; i++ {
		if data, err := read("big.svg"); err != nil || len(data) != size {
			t.Fatalf("picture %d: %d bytes, %v", i, len(data), err)
		}
	}
	if _, err := read("i.svg"); !errors.Is(err, workspace.ErrTooLarge) {
		t.Errorf("past the total: %v", err)
	}
}

// historyFixture is a folder in a git repository with two versions of a.md.
func historyFixture(t *testing.T) (*fixture, string) {
	return historyFixtureWith(t, nil)
}

// historyFixtureWith lets a test add to the configuration.
func historyFixtureWith(t *testing.T, more func(*Config, string)) (*fixture, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	f := setupWith(t, func(c *Config, dir string) {
		git := func(args ...string) {
			full := append([]string{"-c", "user.name=T", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
			cmd := exec.Command("git", full...)
			cmd.Dir = dir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		git("init", "-q")
		git("add", "a.md")
		git("commit", "-q", "-m", "First")
		if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("changed\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git("commit", "-q", "-a", "-m", "Second")
		c.History = history.New(dir)
		if more != nil {
			more(c, dir)
		}
	})
	f.signIn()
	w := f.do("GET", "/api/history?path=a.md", "")
	var got struct {
		Commits []history.Commit `json:"commits"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Commits) != 2 {
		t.Fatalf("history: %d %s", w.Code, w.Body)
	}
	return f, got.Commits[1].Hash
}

func TestHistory(t *testing.T) {
	f, first := historyFixture(t)

	w := f.do("GET", "/api/tree", "")
	if !strings.Contains(w.Body.String(), `"history":true`) {
		t.Fatalf("tree does not offer the history: %s", w.Body)
	}

	w = f.do("GET", "/api/history/version?path=a.md&rev="+first, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"content":"hello\n"`) {
		t.Fatalf("version: %d %s", w.Code, w.Body)
	}

	// HEAD is the last commit, which the page compares the file on disk with.
	w = f.do("GET", "/api/history/version?path=a.md&rev=HEAD", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"content":"changed\n"`) {
		t.Fatalf("head: %d %s", w.Code, w.Body)
	}
	expect(t, "not committed", f.do("GET", "/api/history/version?path=i.svg&rev=HEAD", ""), http.StatusUnsupportedMediaType, "unsupported_type")
}

func TestHistoryRefusals(t *testing.T) {
	f, first := historyFixture(t)
	expect(t, "outside the folder", f.do("GET", "/api/history?path=../a.md", ""), http.StatusForbidden, "forbidden")
	expect(t, "not a document", f.do("GET", "/api/history?path=s.txt", ""), http.StatusUnsupportedMediaType, "unsupported_type")
	expect(t, "missing file", f.do("GET", "/api/history?path=none.md", ""), http.StatusNotFound, "not_found")
	expect(t, "branch name", f.do("GET", "/api/history/version?path=a.md&rev=master", ""), http.StatusBadRequest, "bad_request")
	expect(t, "expression", f.do("GET", "/api/history/version?path=a.md&rev=HEAD~1", ""), http.StatusBadRequest, "bad_request")
	expect(t, "option as id", f.do("GET", "/api/history/version?path=a.md&rev=--help", ""), http.StatusBadRequest, "bad_request")
	expect(t, "path of another place", f.do("GET", "/api/history/version?path=../a.md&rev="+first, ""), http.StatusForbidden, "forbidden")
	expect(t, "write method", f.do("POST", "/api/history?path=a.md", ""), http.StatusNotFound, "not_found")

	f.cookie = nil
	expect(t, "no session", f.do("GET", "/api/history?path=a.md", ""), http.StatusUnauthorized, "unauthorized")
}

func TestNoHistoryWithoutGit(t *testing.T) {
	f := setup(t, false)
	f.signIn()
	w := f.do("GET", "/api/tree", "")
	if !strings.Contains(w.Body.String(), `"history":false`) {
		t.Fatalf("tree: %s", w.Body)
	}
	expect(t, "history", f.do("GET", "/api/history?path=a.md", ""), http.StatusNotFound, "not_found")
}

func TestEventLog(t *testing.T) {
	var log strings.Builder
	f := setupWith(t, func(c *Config, _ string) { c.Log = &log })
	_, code, _ := strings.Cut(f.srv.LaunchURL(), "#code=")
	f.do("POST", "/api/session", `{"code":"nope"}`)
	f.signIn()
	f.do("GET", "/api/file?path=a.md", "")
	f.do("GET", "/api/file?path=gone.md", "")
	f.do("GET", "/api/tree", "")
	f.do("PUT", "/api/file?path=a.md", `{"content":"x"}`, func(r *http.Request) { r.Header.Del(writeHeader) })
	f.do("GET", "/api/tree", "", func(r *http.Request) { r.Host = "evil.example" })
	out := log.String()
	for _, want := range []string{"a sign-in was refused", "a browser signed in", "GET /api/file a.md → 200", "gone.md → 404", "a change must come from verso's own page", "evil.example"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/api/tree →") {
		t.Errorf("a routine request was logged:\n%s", out)
	}
	// Neither the launch code nor the session cookie is ever written.
	if strings.Contains(out, code) || strings.Contains(out, f.cookie.Value) {
		t.Errorf("a secret was logged:\n%s", out)
	}
	// Without a log, the server says nothing and works the same.
	quiet := setup(t, false)
	quiet.signIn()
	expect(t, "quiet", quiet.do("GET", "/api/file?path=gone.md", ""), 404, "not_found")
}

func TestLaunchURLForNamesTheFile(t *testing.T) {
	s := &Server{origin: "https://127.0.0.1:1", auth: &auth{code: "C"}}
	got := s.LaunchURLFor("docs/my plan&x.md", "risks")
	want := "https://127.0.0.1:1/#code=C&file=docs%2Fmy+plan%26x.md&heading=risks"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := s.LaunchURLFor("", ""); got != "https://127.0.0.1:1/#code=C" {
		t.Errorf("got %s", got)
	}
}
