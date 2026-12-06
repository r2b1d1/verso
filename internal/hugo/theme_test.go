package hugo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type entry struct {
	name, body string
	kind       byte
}

func sourceArchive(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		kind := e.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: kind}
		if kind != tar.TypeReg {
			h.Size, h.Linkname = 0, "/etc/passwd"
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(e.body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func themeInstaller(t *testing.T, archive []byte) *Installer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/extra.js" {
			w.Write([]byte(extraBody))
			return
		}
		w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(archive)
	return &Installer{DataDir: t.TempDir(), base: srv.URL + "/",
		themes: map[string]theme{"book": {"abc", srv.URL + "/book.tar.gz", int64(len(archive)), hex.EncodeToString(sum[:]), nil, nil, false}}}
}

const extraBody = "var FlexSearch = {}"

func TestInstallThemeExtras(t *testing.T) {
	in := themeInstaller(t, sourceArchive(t, []entry{{name: "top/theme.toml", body: "x"}}))
	sum := sha256.Sum256([]byte(extraBody))
	book := in.themes["book"]
	book.extras = []extra{{in.base + "extra.js", int64(len(extraBody)), hex.EncodeToString(sum[:]), "assets/_verso/extra.js"}}
	in.themes["book"] = book
	plan, err := in.PlanTheme("book")
	if err != nil || len(plan) != 2 || plan[1].File != "extra.js" || plan[1].Size != int64(len(extraBody)) {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	dir, err := in.InstallTheme(context.Background(), "book")
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "assets", "_verso", "extra.js")); string(data) != extraBody {
		t.Errorf("extra: %q", data)
	}
	if _, _, err := in.FindTheme("book"); err != nil {
		t.Errorf("FindTheme: %v", err)
	}
	// A theme installed with the file under another name, as an older version
	// did, counts as not installed: it is downloaded again.
	book.extras = []extra{{in.base + "extra.js", int64(len(extraBody)), hex.EncodeToString(sum[:]), "assets/_other/extra.js"}}
	in.themes["book"] = book
	if _, _, err := in.FindTheme("book"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("FindTheme with a file missing: %v", err)
	}
	if dir, err = in.InstallTheme(context.Background(), "book"); err != nil {
		t.Fatalf("installing again: %v", err)
	}
	if _, _, err := in.FindTheme("book"); err != nil {
		t.Errorf("FindTheme after installing again: %v", err)
	}
	// An extra that differs from its pin installs nothing.
	in2 := themeInstaller(t, sourceArchive(t, []entry{{name: "top/theme.toml", body: "x"}}))
	book = in2.themes["book"]
	book.extras = []extra{{in2.base + "extra.js", int64(len(extraBody)), string(bytes.Repeat([]byte("0"), 64)), "assets/x.js"}}
	in2.themes["book"] = book
	if _, err := in2.InstallTheme(context.Background(), "book"); !errors.Is(err, ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
	if _, _, err := in2.FindTheme("book"); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("FindTheme after a bad extra: %v", err)
	}
}

func TestInstallTheme(t *testing.T) {
	archive := sourceArchive(t, []entry{
		{name: "hugo-book-abc/layouts/baseof.html", body: "<html>"},
		{name: "hugo-book-abc/assets/book.css", body: "body{}"},
		{name: "hugo-book-abc/theme.toml", body: "name = 'Book'"},
		{name: "hugo-book-abc/LICENSE", body: "MIT"},
		{name: "hugo-book-abc/exampleSite/content/x.md", body: "left out"},
		{name: "hugo-book-abc/CLAUDE.md", body: "left out"},
		{name: "hugo-book-abc/layouts/link.html", kind: tar.TypeSymlink},
	})
	in := themeInstaller(t, archive)
	if _, _, err := in.FindTheme("book"); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("FindTheme before install: %v", err)
	}
	dir, err := in.InstallTheme(context.Background(), "book")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"layouts/baseof.html", "assets/book.css", "theme.toml", "LICENSE"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	for _, name := range []string{"exampleSite", "CLAUDE.md", "layouts/link.html"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			t.Errorf("kept %s", name)
		}
	}
	found, sum, err := in.FindTheme("book")
	if err != nil || found != dir || len(sum) != 64 {
		t.Fatalf("FindTheme = %q, %q, %v", found, sum, err)
	}
	if copySum, _ := TreeChecksum(dir); copySum != sum {
		t.Error("TreeChecksum differs from FindTheme's")
	}
	// A changed, added or removed file is noticed.
	for _, change := range []func(){
		func() { os.WriteFile(filepath.Join(dir, "assets", "book.css"), []byte("evil"), 0o600) },
		func() { os.WriteFile(filepath.Join(dir, "layouts", "new.html"), []byte("x"), 0o600) },
		func() { os.Remove(filepath.Join(dir, "LICENSE")) },
	} {
		if _, err := in.InstallTheme(context.Background(), "book"); err != nil {
			t.Fatal(err)
		}
		change()
		if _, _, err := in.FindTheme("book"); !errors.Is(err, ErrChanged) {
			t.Errorf("FindTheme after a change: %v", err)
		}
	}
	if _, _, err := in.FindTheme("other"); !errors.Is(err, ErrUnknownTheme) {
		t.Errorf("unknown theme: %v", err)
	}
}

func TestInstallThemeRefusesBadArchives(t *testing.T) {
	cases := map[string][]entry{
		"leaves the folder": {{name: "top/layouts/../../../evil.html", body: "x"}},
		"no top folder":     {{name: "theme.toml", body: "x"}},
		"nothing useful":    {{name: "top/README.md", body: "x"}},
	}
	for name, entries := range cases {
		in := themeInstaller(t, sourceArchive(t, entries))
		if _, err := in.InstallTheme(context.Background(), "book"); err == nil {
			t.Errorf("%s: installed", name)
		}
		if _, _, err := in.FindTheme("book"); !errors.Is(err, ErrNotInstalled) {
			t.Errorf("%s: FindTheme = %v", name, err)
		}
		if leftovers, _ := filepath.Glob(filepath.Join(in.DataDir, "themes", "book", "*")); len(leftovers) > 0 {
			t.Errorf("%s: left %v", name, leftovers)
		}
	}
	// Another archive than the pinned one.
	in := themeInstaller(t, sourceArchive(t, []entry{{name: "top/theme.toml", body: "x"}}))
	in.themes["book"] = theme{"abc", in.themes["book"].url, in.themes["book"].size, string(bytes.Repeat([]byte("0"), 64)), nil, nil, false}
	if _, err := in.InstallTheme(context.Background(), "book"); !errors.Is(err, ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
}
