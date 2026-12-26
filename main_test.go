package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/r2b1d1/verso/internal/hugo"
)

func TestParse(t *testing.T) {
	ok := []struct {
		args []string
		want options
	}{
		{nil, options{dir: ".", port: 63827}},
		{[]string{"docs"}, options{dir: "docs", dirGiven: true, port: 63827}},
		{[]string{"--port", "8080", "docs"}, options{dir: "docs", dirGiven: true, port: 8080, portGiven: true}},
		{[]string{"docs", "--port=0"}, options{dir: "docs", dirGiven: true, portGiven: true}},
		{[]string{"docs", "--open", "--remote-images"}, options{dir: "docs", dirGiven: true, port: 63827, open: true, openGiven: true, remoteImages: true}},
		{[]string{"--open=false"}, options{dir: ".", port: 63827, openGiven: true}},
		{[]string{"--", "-odd"}, options{dir: "-odd", dirGiven: true, port: 63827}},
		{[]string{"--pick"}, options{dir: ".", port: 63827, pick: true}},
		{[]string{"--version"}, options{dir: ".", port: 63827, version: true}},
		{[]string{"--http", "--public-url", "https://Notes.test/"}, options{dir: ".", port: 63827, plainHTTP: true, publicURL: "https://notes.test"}},
		{[]string{"--install-hugo"}, options{dir: ".", port: 63827, installHugo: true}},
		{[]string{"--install-hugo", "--allow-download"}, options{dir: ".", port: 63827, installHugo: true, allowDL: true}},
		{[]string{"--remove-hugo"}, options{dir: ".", port: 63827, removeHugo: true}},
		{[]string{"--remove-theme", "hextra", "--yes"}, options{dir: ".", port: 63827, removeTheme: "hextra", yes: true}},
		{[]string{"--remove-hugo", "--remove-theme=all"}, options{dir: ".", port: 63827, removeHugo: true, removeTheme: "all"}},
		{[]string{"--quiet"}, options{dir: ".", port: 63827, quiet: true}},
		{[]string{"--completion", "bash"}, options{dir: ".", port: 63827, completion: "bash"}},
		{[]string{"--build", "--quiet", "docs"}, options{dir: "docs", dirGiven: true, port: 63827, build: true, quiet: true}},
		{[]string{"--build", "docs"}, options{dir: "docs", dirGiven: true, port: 63827, build: true}},
		{[]string{"--build", "--theme", "book"}, options{dir: ".", port: 63827, build: true, theme: "book"}},
		{[]string{"--build", "--browser", "none"}, options{dir: ".", port: 63827, build: true, browser: "none"}},
		{[]string{"--build", "--allow-download", "--out", "public", "--strict", "--base-url", "https://me.github.io/docs", "docs"},
			options{dir: "docs", dirGiven: true, port: 63827, build: true, allowDL: true, out: "public", strict: true, baseURL: "https://me.github.io/docs/"}},
	}
	for _, c := range ok {
		got, err := parse(c.args, io.Discard)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("parse(%q) = %+v, %v", c.args, got, err)
		}
	}
	for _, args := range [][]string{{"a", ""}, {"--port", "70000"}, {"--port", "-1"}, {"--nope"}, {"a", "--nope"}, {""}, {"--no-open"}, {"--public-url", "notes.test"}, {"--public-url", "https://notes.test/sub"},
		{"--allow-download"}, {"--install-hugo", "--open"}, {"--install-hugo", "--port", "1"}, {"--install-hugo", "docs"}, {"--install-hugo", "--build"},
		{"--build", "--port", "80"}, {"--build", "--open"}, {"--build", "--http"}, {"--out", "x"}, {"--strict"}, {"--base-url", "https://x/"},
		{"--build", "--base-url", "ftp://x/"}, {"--build", "--theme", "nope"}, {"--theme", "book"}, {"--browser", "none"}, {"--build", "--base-url", "docs/"}, {"--build", "--base-url", "https://u:p@x/"},
		{"--remove-theme"}, {"--remove-theme", ""}, {"--remove-theme", "nope"}, {"--remove-theme", "../themes"}, {"--yes"}, {"--remove-hugo", "--build"}, {"--remove-hugo", "docs"},
		{"--remove-hugo", "--install-hugo"}, {"--remove-hugo", "--port", "1"}, {"--remove-theme", "book", "--theme", "book"}, {"--remove-hugo", "--allow-download"}, {"--install-hugo", "--quiet"}, {"--completion"}, {"--completion", ""}, {"--completion", "tcsh"}, {"--completion", "bash", "--build"}, {"--completion", "bash", "docs"}, {"--version", "--completion", "bash"}, {"--remove-hugo", "--quiet"}} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("parse(%q) succeeded", args)
		}
	}
}

func TestNeedsPicker(t *testing.T) {
	cases := []struct {
		name        string
		o           options
		ownsConsole bool
		want        bool
	}{
		{"terminal, no directory", options{}, false, false},
		{"double click", options{}, true, true},
		{"folder dropped on the exe", options{dirGiven: true}, true, false},
		{"asked for", options{pick: true}, false, true},
		{"asked for with a start folder", options{pick: true, dirGiven: true}, false, true},
	}
	for _, c := range cases {
		if got := needsPicker(c.o, c.ownsConsole); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestRunExplainsABusyPort(t *testing.T) {
	busy, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	o := options{dir: t.TempDir(), port: uint(busy.Addr().(*net.TCPAddr).Port), portGiven: true}

	err = run(context.Background(), o, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "--port") {
		t.Errorf("err = %v", err)
	}
}

// freePort returns a port that nothing listens on right now.
func freePort(t *testing.T) uint {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return uint(l.Addr().(*net.TCPAddr).Port)
}

func TestDefaultPortGivesWayToTheNextFreeOne(t *testing.T) {
	start := freePort(t)
	busy, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(start))))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()

	var info bytes.Buffer
	listener, err := listen(options{port: start}, &info)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	got := uint(listener.Addr().(*net.TCPAddr).Port)
	if got <= start || got >= start+maxPortTries {
		t.Errorf("port %d, want one just above %d", got, start)
	}
	if want := fmt.Sprintf("Port %d is in use; using %d\n", start, got); info.String() != want {
		t.Errorf("said %q, want %q", info.String(), want)
	}

	// With the start free, nothing is said.
	busy.Close()
	listener2, err := listen(options{port: start}, &info)
	if err != nil {
		t.Fatal(err)
	}
	defer listener2.Close()
	if info.String() != fmt.Sprintf("Port %d is in use; using %d\n", start, got) {
		t.Errorf("said more: %q", info.String())
	}
}

func TestChosenPortIsNotMoved(t *testing.T) {
	start := freePort(t)
	busy, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(start))))
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	for name, o := range map[string]options{
		"--port":       {port: start, portGiven: true},
		"--public-url": {port: start, publicURL: "https://notes.example.com"},
	} {
		if l, err := listen(o, io.Discard); err == nil {
			l.Close()
			t.Errorf("%s: used a port that is taken", name)
		} else if !strings.Contains(err.Error(), "--port") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// Port 0 is any free port.
	l, err := listen(options{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
}

func TestPortsRunOut(t *testing.T) {
	last, err := net.Listen("tcp4", "127.0.0.1:65535")
	if err != nil {
		t.Skip("port 65535 is not free here")
	}
	defer last.Close()
	_, err = listen(options{port: 65535}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "ports 65535 to 65535 are all in use") {
		t.Errorf("err = %v", err)
	}
}

func TestPortTaken(t *testing.T) {
	if !portTaken(&net.OpError{Err: &os.SyscallError{Syscall: "bind", Err: syscall.EADDRINUSE}}) {
		t.Error("EADDRINUSE is not taken")
	}
	if portTaken(errors.New("other")) || portTaken(&os.SyscallError{Syscall: "bind", Err: syscall.EINVAL}) {
		t.Error("another error counts as taken")
	}
}

func TestShouldOpen(t *testing.T) {
	cases := []struct {
		name        string
		o           options
		ownsConsole bool
		want        bool
	}{
		{"terminal", options{}, false, false},
		{"terminal with --open", options{open: true, openGiven: true}, false, true},
		{"double click", options{}, true, true},
		{"shortcut with --open=false", options{openGiven: true}, true, false},
	}
	for _, c := range cases {
		if got := shouldOpen(c.o, c.ownsConsole); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// output collects what run prints while it is still running.
type output struct {
	mu   sync.Mutex
	text strings.Builder
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.text.String()
}

// serve starts run and returns the launch address it printed.
func serve(t *testing.T, o options) (address string, stdout, stderr *output) {
	t.Helper()
	stdout, stderr = &output{}, &output{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, o, stdout, stderr) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		text := stdout.String()
		if _, after, ok := strings.Cut(text, "#code="); ok && strings.HasSuffix(after, "\n") {
			lines := strings.Split(strings.TrimSpace(text), "\n")
			return lines[len(lines)-1], stdout, stderr
		}
	}
	t.Fatalf("no address: %q %q", stdout, stderr)
	return "", nil, nil
}

func TestServesHTTPSByDefault(t *testing.T) {
	o := options{dir: t.TempDir(), dataDir: t.TempDir()}
	address, stdout, stderr := serve(t, o)
	base, _, _ := strings.Cut(address, "/#")
	if !strings.HasPrefix(base, "https://127.0.0.1:") || !strings.Contains(stdout.String(), "SHA-256 ") {
		t.Fatalf("output: %s", stdout)
	}

	// An unknown certificate is refused, quietly on our side.
	if _, err := http.Get(base); err == nil {
		t.Error("certificate was trusted without being added")
	}
	pem, err := os.ReadFile(filepath.Join(o.dataDir, "tls.pem"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	defer client.CloseIdleConnections()
	response, err := client.Get(base)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 || response.TLS == nil {
		t.Errorf("status %d", response.StatusCode)
	}
	if plain, err := http.Get("http" + strings.TrimPrefix(base, "https")); err == nil {
		plain.Body.Close()
		if plain.StatusCode != 400 {
			t.Errorf("plain HTTP answered %d", plain.StatusCode)
		}
	}
	if got := stderr.String(); strings.Contains(got, "handshake") {
		t.Errorf("noise: %s", got)
	}
}

func TestPlainHTTPBehindAProxy(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "unused")
	address, stdout, stderr := serve(t, options{dir: t.TempDir(), dataDir: dataDir, plainHTTP: true, publicURL: "http://notes.test"})
	if !strings.HasPrefix(address, "http://notes.test/#code=") || strings.Contains(stdout.String(), "SHA-256") {
		t.Errorf("output: %s", stdout)
	}
	if !strings.Contains(stderr.String(), "unencrypted") {
		t.Errorf("no warning: %q", stderr)
	}
	if _, err := os.Stat(dataDir); err == nil {
		t.Error("a certificate was made")
	}
}

func TestPrepareDataDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows

	dir, err := prepareDataDir()
	if err != nil || dir != filepath.Join(home, ".verso") {
		t.Fatalf("%q, %v", dir, err)
	}
	kept := filepath.Join(dir, "keep")
	os.WriteFile(kept, []byte("x"), 0o600)
	os.Chmod(dir, 0o755)

	if _, err := prepareDataDir(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(kept); string(b) != "x" {
		t.Error("existing content changed")
	}
	if info, _ := os.Stat(dir); runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Errorf("mode %v", info.Mode())
	}

	t.Setenv("HOME", kept)
	t.Setenv("USERPROFILE", kept)
	if _, err := prepareDataDir(); err == nil {
		t.Error("no error for an unusable home")
	}
}

func TestInstallHugoAsksFirst(t *testing.T) {
	cases := []struct {
		name        string
		allow       bool
		interactive bool
		answer      string
		want        error
	}{
		{"declined", false, true, "n\n", errDeclined},
		{"no answer", false, true, "", errDeclined},
		{"something else", false, true, "sure\n", errDeclined},
		{"no terminal", false, false, "y\n", nil},
	}
	for _, c := range cases {
		in := hugo.New(t.TempDir())
		if _, err := in.Plan(); err != nil {
			t.Skip(err)
		}
		var out bytes.Buffer
		_, err := installHugo(context.Background(), in, c.allow, c.interactive, strings.NewReader(c.answer), &out)
		if c.want != nil && !errors.Is(err, c.want) || c.want == nil && (err == nil || !strings.Contains(err.Error(), "--allow-download")) {
			t.Errorf("%s: %v", c.name, err)
		}
		if !strings.Contains(out.String(), "github.com/gohugoio/hugo/releases/download/") || !strings.Contains(out.String(), " MB)") {
			t.Errorf("%s: the download is not described:\n%s", c.name, out.String())
		}
		if entries, _ := os.ReadDir(in.Folder()); len(entries) > 0 {
			t.Errorf("%s: something was downloaded", c.name)
		}
	}
	for answer, want := range map[string]bool{"y\n": true, "YES\n": true, " yes \n": true, "n\n": false, "": false, "yess\n": false} {
		if agreed(strings.NewReader(answer)) != want {
			t.Errorf("agreed(%q) != %v", answer, want)
		}
	}
}

func TestFileSize(t *testing.T) {
	for bytes, want := range map[int64]string{46087: "47 kB", 999_999: "1000 kB", 1_349_243: "1.3 MB", 21_365_731: "21.4 MB"} {
		if got := fileSize(bytes); got != want {
			t.Errorf("%d: %q, want %q", bytes, got, want)
		}
	}
}

// fakeDownloads makes the folders that downloads leave in a data folder.
func fakeDownloads(t *testing.T) (*hugo.Installer, string) {
	t.Helper()
	dir := t.TempDir()
	for name, size := range map[string]int{
		"hugo/0.171.1/hugo":        2_000_000,
		"hugo/0.171.1/hugo.sha256": 10,
		"dart-sass/1.108.2/sass":   1_500_000,
		"dart-sass/1.108.2.sha256": 10,
		"themes/book/abc/a.html":   1000,
		"themes/book/abc.sha256":   10,
		"themes/hextra/def/b.html": 2000,
		"themes/odd/ghi/c.html":    3000,
		"tls.pem":                  100,
	} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, make([]byte, size), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return hugo.New(dir), dir
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestRemoveHugo(t *testing.T) {
	in, dir := fakeDownloads(t)
	var out bytes.Buffer
	// Declined, or no answer: nothing goes.
	for _, answer := range []string{"n\n", ""} {
		out.Reset()
		if err := removeDownloads(options{removeHugo: true}, in, true, strings.NewReader(answer), &out); err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(dir, "hugo")) || !exists(filepath.Join(dir, "dart-sass")) || !strings.Contains(out.String(), "Nothing was removed") {
			t.Errorf("declined %q:\n%s", answer, out.String())
		}
	}
	// It says what and how much, then removes Hugo and Dart Sass, and nothing else.
	out.Reset()
	if err := removeDownloads(options{removeHugo: true}, in, true, strings.NewReader("y\n"), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Hugo 0.171.1 (2.0 MB)", "Dart Sass 1.108.2 (1.5 MB)", "Removed Hugo 0.171.1.", "Removed Dart Sass 1.108.2.", "3.5 MB freed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	if exists(filepath.Join(dir, "hugo")) || exists(filepath.Join(dir, "dart-sass")) {
		t.Error("still there")
	}
	if !exists(filepath.Join(dir, "themes", "book")) || !exists(filepath.Join(dir, "tls.pem")) {
		t.Error("removed more than Hugo and Dart Sass")
	}
	// Nothing left: it says so and succeeds.
	out.Reset()
	if err := removeDownloads(options{removeHugo: true}, in, false, strings.NewReader(""), &out); err != nil || !strings.Contains(out.String(), "nothing to remove") {
		t.Errorf("again: %v %q", err, out.String())
	}
}

func TestRemoveTheme(t *testing.T) {
	in, dir := fakeDownloads(t)
	var out bytes.Buffer
	// One theme; the others stay.
	if err := removeDownloads(options{removeTheme: "book", yes: true}, in, false, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "themes", "book")) || !exists(filepath.Join(dir, "themes", "hextra")) || !exists(filepath.Join(dir, "hugo")) {
		t.Errorf("one theme:\n%s", out.String())
	}
	// A theme that is not there.
	out.Reset()
	if err := removeDownloads(options{removeTheme: "hudocs", yes: true}, in, false, strings.NewReader(""), &out); err != nil || !strings.Contains(out.String(), "hudocs is not downloaded") {
		t.Errorf("absent: %v %q", err, out.String())
	}
	// Both options at once, then all themes, including a folder left by another version.
	out.Reset()
	if err := removeDownloads(options{removeHugo: true, removeTheme: "all", yes: true}, in, false, strings.NewReader(""), &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hugo", "dart-sass", "themes/hextra", "themes/odd"} {
		if exists(filepath.Join(dir, filepath.FromSlash(name))) {
			t.Errorf("%s is still there", name)
		}
	}
	if !exists(filepath.Join(dir, "tls.pem")) {
		t.Error("removed verso's key")
	}
	if err := removeDownloads(options{removeTheme: "nope", yes: true}, in, false, strings.NewReader(""), &out); err == nil {
		t.Error("an unknown theme")
	}
}

func TestRemoveNeedsAnAnswer(t *testing.T) {
	in, dir := fakeDownloads(t)
	var out bytes.Buffer
	err := removeDownloads(options{removeHugo: true, removeTheme: "all"}, in, false, strings.NewReader("y\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("no terminal: %v", err)
	}
	if !exists(filepath.Join(dir, "hugo")) || !exists(filepath.Join(dir, "themes", "book")) {
		t.Error("removed without asking")
	}
	// A data folder that does not exist is not created.
	missing := filepath.Join(t.TempDir(), "none")
	if err := removeDownloads(options{removeHugo: true, removeTheme: "all", yes: true}, hugo.New(missing), false, strings.NewReader(""), &out); err != nil || exists(missing) {
		t.Errorf("missing folder: %v %v", err, exists(missing))
	}
}
