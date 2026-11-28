package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func disk(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func open(t *testing.T, dir string) *Workspace {
	t.Helper()
	w, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w
}

func flatten(nodes []*Node) (out []string) {
	for _, n := range nodes {
		out = append(out, n.Path)
		out = append(out, flatten(n.Children)...)
	}
	return out
}

func TestOpenRejects(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "a")
	for _, bad := range []string{filepath.Join(dir, "missing"), filepath.Join(dir, "a.md")} {
		if _, err := Open(bad); err == nil {
			t.Errorf("Open(%q) succeeded", bad)
		}
	}
}

func TestTree(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"b.md", "A.MD", ".hidden.md", "notes.txt", "docs/z.md", "docs/deep/y.md",
		"empty/readme.txt", ".git/x.md", "node_modules/pkg/x.md",
	} {
		write(t, dir, name, "x")
	}
	tree, err := open(t, dir).Tree()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(flatten(tree.Children), " ")
	want := "docs docs/deep docs/deep/y.md docs/z.md .hidden.md A.MD b.md"
	if got != want || tree.Truncated || tree.Name != filepath.Base(dir) {
		t.Errorf("tree = %q (name %q, truncated %v), want %q", got, tree.Name, tree.Truncated, want)
	}
}

func TestTreeTruncates(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a/deep.md", "b.md", "c.md"} {
		write(t, dir, name, "x")
	}
	w := open(t, dir)
	tree, err := w.tree(2, 100)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(flatten(tree.Children), " "); got != "b.md c.md" || !tree.Truncated {
		t.Errorf("file budget: %q truncated=%v", got, tree.Truncated)
	}
	if tree, _ = w.tree(100, 1); !tree.Truncated {
		t.Error("entry budget did not truncate")
	}
}

func TestPathsAreConfined(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	write(t, parent, "outside.md", "secret")
	write(t, dir, "in.md", "x")
	write(t, dir, ".git/hidden.md", "x")
	write(t, dir, "node_modules/m.md", "x")
	write(t, dir, "sub/s.md", "x")
	write(t, dir, "script.sh", "x")
	w := open(t, dir)

	bad := []string{
		"", ".", "../outside.md", "sub/../../outside.md", "/etc/passwd.md", filepath.Join(parent, "outside.md"),
		`..\outside.md`, "./in.md", "sub//s.md", ".git/hidden.md", "node_modules/m.md", "script.sh", "sub",
		"in.md\x00", "in.md/x.md",
	}
	for _, name := range bad {
		if _, err := w.Read(name); err == nil {
			t.Errorf("Read(%q) succeeded", name)
		}
		if _, err := w.Save(name, "pwn", version([]byte("x"))); err == nil {
			t.Errorf("Save(%q) succeeded", name)
		}
	}
	if disk(t, parent, "outside.md") != "secret" || disk(t, dir, "script.sh") != "x" {
		t.Error("a protected file changed")
	}
}

func TestSymlinksAreRefused(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	write(t, parent, "out/secret.md", "secret")
	write(t, dir, "real/r.md", "x")
	links := map[string]string{
		"escape.md":  filepath.Join(parent, "out", "secret.md"),
		"escapedir":  filepath.Join(parent, "out"),
		"inside.md":  filepath.Join("real", "r.md"),
		"insidedir":  "real",
		"escape.png": filepath.Join(parent, "out", "secret.md"),
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	w := open(t, dir)
	for _, name := range []string{"escape.md", "escapedir/secret.md", "inside.md", "insidedir/r.md"} {
		if _, err := w.Read(name); err == nil {
			t.Errorf("Read(%q) followed a symlink", name)
		}
		if _, err := w.Save(name, "pwn", version([]byte("secret"))); err == nil {
			t.Errorf("Save(%q) followed a symlink", name)
		}
	}
	if _, err := w.Asset("escape.png"); err == nil {
		t.Error("Asset followed a symlink")
	}
	tree, err := w.Tree()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(flatten(tree.Children), " "); got != "real real/r.md" {
		t.Errorf("tree = %q", got)
	}
	if disk(t, parent, "out/secret.md") != "secret" {
		t.Error("file outside changed")
	}
}

func TestSaveKeepsStyle(t *testing.T) {
	const mark = "\ufeff"
	cases := []struct {
		name, old, read, edit, want string
	}{
		{"lf", "a\nb\n", "a\nb\n", "a\nc", "a\nc\n"},
		{"crlf", "a\r\nb\r\n", "a\nb\n", "a\nc\n", "a\r\nc\r\n"},
		{"bom", mark + "a\n", "a\n", "b\n", mark + "b\n"},
		{"no final newline", "a\nb", "a\nb", "a\nc\n\n", "a\nc"},
		{"mixed, mostly lf", "a\r\nb\nc\n", "a\nb\nc\n", "d\ne\n", "d\ne\n"},
		{"was empty", "", "", "a\n", "a\n"},
		{"emptied", "a\n", "a\n", "", ""},
		{"crlf input", "a\n", "a\n", "b\r\n", "b\n"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		write(t, dir, "f.md", c.old)
		w := open(t, dir)
		f, err := w.Read("f.md")
		if err != nil || f.Content != c.read {
			t.Errorf("%s: read %q, %v", c.name, f.Content, err)
			continue
		}
		saved, err := w.Save("f.md", c.edit, f.Version)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := disk(t, dir, "f.md"); got != c.want {
			t.Errorf("%s: disk %q, want %q", c.name, got, c.want)
		}
		if saved.Version != version([]byte(c.want)) {
			t.Errorf("%s: wrong new version", c.name)
		}
	}
}

func TestSaveConflictAndUnchanged(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "f.md", "one\n")
	w := open(t, dir)
	f, _ := w.Read("f.md")

	before, _ := os.Stat(filepath.Join(dir, "f.md"))
	if _, err := w.Save("f.md", "one\n", f.Version); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(filepath.Join(dir, "f.md"))
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Error("unchanged content was rewritten")
	}

	write(t, dir, "f.md", "external\n")
	if _, err := w.Save("f.md", "mine\n", f.Version); !errors.Is(err, ErrConflict) {
		t.Errorf("err = %v, want conflict", err)
	}
	if disk(t, dir, "f.md") != "external\n" {
		t.Error("conflicting save wrote")
	}
	if _, err := w.Save("missing.md", "x", f.Version); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want not found", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.md")); err == nil {
		t.Error("save created a file")
	}
}

func TestSaveModeAndReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permissions")
	}
	dir := t.TempDir()
	write(t, dir, "f.md", "a\n")
	full := filepath.Join(dir, "f.md")
	w := open(t, dir)

	os.Chmod(full, 0o660)
	f, _ := w.Read("f.md")
	f, err := w.Save("f.md", "b\n", f.Version)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(full); info.Mode().Perm() != 0o660 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
	os.Chmod(full, 0o444)
	if _, err := w.Save("f.md", "c\n", f.Version); !errors.Is(err, ErrReadOnly) {
		t.Errorf("err = %v, want read-only", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

func TestLimitsAndEncoding(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "big.md", strings.Repeat("a", MaxFileSize+1))
	write(t, dir, "latin1.md", "caf\xe9")
	write(t, dir, "ok.md", "a\r\nb\r\n")
	w := open(t, dir)

	if _, err := w.Read("big.md"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big: %v", err)
	}
	if _, err := w.Read("latin1.md"); !errors.Is(err, ErrNotUTF8) {
		t.Errorf("latin1: %v", err)
	}
	f, _ := w.Read("ok.md")
	if _, err := w.Save("ok.md", strings.Repeat("a", MaxFileSize+1), f.Version); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big save: %v", err)
	}
	// Fits as LF but not once converted to CRLF.
	if _, err := w.Save("ok.md", strings.Repeat("\n", MaxFileSize/2+1), f.Version); !errors.Is(err, ErrTooLarge) {
		t.Errorf("big after conversion: %v", err)
	}
	if _, err := w.Save("ok.md", "\xff", f.Version); !errors.Is(err, ErrNotUTF8) {
		t.Errorf("bad encoding save: %v", err)
	}
}

func TestAsset(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "img/a.PNG", "png")
	write(t, dir, "page.html", "<script>")
	w := open(t, dir)
	a, err := w.Asset("img/a.PNG")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.ContentType != "image/png" {
		t.Errorf("type = %s", a.ContentType)
	}
	if _, err := w.Asset("page.html"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("html: %v", err)
	}
	if _, err := w.Asset("../x.png"); !errors.Is(err, ErrForbidden) {
		t.Errorf("traversal: %v", err)
	}
}
