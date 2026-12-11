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
		"art/f.mmd", "art/g.MERMAID", "art/h.puml", "art/i.plantuml", "art/no.uml",
		"empty/readme.txt", ".git/x.md", "node_modules/pkg/x.md",
	} {
		write(t, dir, name, "x")
	}
	tree, err := open(t, dir).Tree()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(flatten(tree.Children), " ")
	want := "art art/f.mmd art/g.MERMAID art/h.puml art/i.plantuml docs docs/deep docs/deep/y.md docs/z.md .hidden.md A.MD b.md"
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

func TestSaveNoticesALastMomentChange(t *testing.T) {
	for name, meanwhile := range map[string]func(t *testing.T, dir string){
		"changed": func(t *testing.T, dir string) { write(t, dir, "f.md", "theirs\n") },
		"deleted": func(_ *testing.T, dir string) { os.Remove(filepath.Join(dir, "f.md")) },
	} {
		dir := t.TempDir()
		write(t, dir, "f.md", "old\n")
		w := open(t, dir)
		f, _ := w.Read("f.md")
		w.beforeReplace = func() { meanwhile(t, dir) }

		_, err := w.Save("f.md", "mine\n", f.Version)
		entries, _ := os.ReadDir(dir)
		switch name {
		case "changed":
			if !errors.Is(err, ErrConflict) || disk(t, dir, "f.md") != "theirs\n" || len(entries) != 1 {
				t.Errorf("%s: %v %v", name, err, entries)
			}
		case "deleted":
			if !errors.Is(err, ErrNotFound) || len(entries) != 0 {
				t.Errorf("%s: %v %v", name, err, entries)
			}
		}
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

func TestInclude(t *testing.T) {
	dir := t.TempDir()
	const stored = "\ufeffx\r\n"
	for _, name := range []string{"a.puml", "b.PLANTUML", "lib/c.iuml", "d.Pu", "e.md", "f.txt", ".git/g.iuml", "node_modules/h.pu"} {
		write(t, dir, name, stored)
	}
	write(t, dir, "bad.iuml", "\xff")
	write(t, dir, "big.iuml", strings.Repeat("x", MaxIncludeSize+1))
	write(t, dir, "edge.iuml", strings.Repeat("x", MaxIncludeSize))
	w := open(t, dir)

	for _, name := range []string{"a.puml", "b.PLANTUML", "lib/c.iuml", "d.Pu"} {
		if f, err := w.Include(name); err != nil || f.Content != "x\n" {
			t.Errorf("Include(%q) = %+v, %v", name, f, err)
		}
	}
	for name, want := range map[string]error{
		"e.md": ErrUnsupported, "f.txt": ErrUnsupported, "../x.iuml": ErrForbidden, "/etc/x.pu": ErrForbidden,
		".git/g.iuml": ErrForbidden, "node_modules/h.pu": ErrForbidden, "gone.iuml": ErrNotFound,
		"bad.iuml": ErrNotUTF8, "big.iuml": ErrTooLarge,
	} {
		if _, err := w.Include(name); !errors.Is(err, want) {
			t.Errorf("Include(%q) = %v, want %v", name, err, want)
		}
	}

	if _, err := w.Include("edge.iuml"); err != nil {
		t.Errorf("a file of the largest size: %v", err)
	}

	// Being included does not make a file a document.
	if _, err := w.Read("lib/c.iuml"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("read: %v", err)
	}
	if _, err := w.Save("lib/c.iuml", "y", version([]byte(stored))); !errors.Is(err, ErrUnsupported) {
		t.Errorf("save: %v", err)
	}
	if err := w.Delete("lib/c.iuml", version([]byte(stored))); !errors.Is(err, ErrUnsupported) {
		t.Errorf("delete: %v", err)
	}
}

func TestIncludeRefusesSymlinks(t *testing.T) {
	outside, dir := t.TempDir(), t.TempDir()
	write(t, outside, "secret.txt", "secret")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "link.iuml")); err != nil {
		t.Skip("cannot make symlinks:", err)
	}
	if _, err := open(t, dir).Include("link.iuml"); !errors.Is(err, ErrForbidden) {
		t.Errorf("symlink: %v", err)
	}
}

func TestCreate(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "keep")
	w := open(t, dir)

	for _, name := range []string{"new.md", "x/y/deep.MD", "with space é.md", ".hidden.md"} {
		f, err := w.Create(name)
		if err != nil || f.Path != name || f.Content != "" {
			t.Errorf("Create(%q) = %+v, %v", name, f, err)
			continue
		}
		if disk(t, dir, name) != "" {
			t.Errorf("%q is not empty", name)
		}
		if saved, err := w.Save(name, "hi\n", f.Version); err != nil || saved.Content != "hi\n" {
			t.Errorf("save new %q: %v", name, err)
		}
	}
	if _, err := w.Create("a.md"); !errors.Is(err, ErrExists) || disk(t, dir, "a.md") != "keep" {
		t.Errorf("existing file: %v", err)
	}
	if _, err := w.Create("x.sh"); !errors.Is(err, ErrUnsupported) {
		t.Errorf("type: %v", err)
	}
	for _, name := range []string{
		"", "../out.md", "/abs.md", "a//b.md", "./x.md", "x/../../out.md", `a\b.md`, ".md", "dir/.md", "a?.md", "a:b.md",
		"a*.md", `a".md`, "a|.md", "a<.md", "line\nbreak.md", " lead.md", "trail /x.md", "dot./x.md",
		"CON.md", "nul.puml", "Aux.v2.md", "d/COM1.md", "lpt9 .md", "con/x.md", ".git/x.md", "node_modules/x.md", "a.md/x.md", strings.Repeat("a", 300) + ".md", strings.Repeat("d/", 600) + "x.md",
	} {
		if _, err := w.Create(name); err == nil {
			t.Errorf("Create(%q) succeeded", name)
		}
	}
	// Names that only look like Windows devices are fine.
	for _, name := range []string{"console.md", "com10.md", "null.md", "lpt.md", "sub/conf.md"} {
		if _, err := w.Create(name); err != nil {
			t.Errorf("Create(%q): %v", name, err)
		}
	}
	for _, left := range []string{".git", "node_modules", "trail ", "dot.", "d"} {
		if _, err := os.Stat(filepath.Join(dir, left)); err == nil {
			t.Errorf("folder %q was made for a refused file", left)
		}
	}
}

func TestDiagramFiles(t *testing.T) {
	dir := t.TempDir()
	w := open(t, dir)
	for _, name := range []string{"f.mmd", "d/g.mermaid", "h.PUML", "i.plantuml"} {
		f, err := w.Create(name)
		if err != nil {
			t.Errorf("Create(%q): %v", name, err)
			continue
		}
		if f, err = w.Save(name, "a -> b\n", f.Version); err != nil {
			t.Errorf("Save(%q): %v", name, err)
		}
		if read, err := w.Read(name); err != nil || read.Content != "a -> b\n" {
			t.Errorf("Read(%q): %q %v", name, read.Content, err)
		}
		if err := w.Delete(name, f.Version); err != nil {
			t.Errorf("Delete(%q): %v", name, err)
		}
	}
	for _, name := range []string{".mmd", "d/.puml", ".plantuml"} {
		if _, err := w.Create(name); !errors.Is(err, ErrBadName) {
			t.Errorf("Create(%q) = %v", name, err)
		}
	}
}

func TestDelete(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "sub/f.md", "one")
	write(t, dir, "ro.md", "ro")
	write(t, dir, "s.txt", "x")
	w := open(t, dir)

	f, _ := w.Read("sub/f.md")
	write(t, dir, "sub/f.md", "changed")
	if err := w.Delete("sub/f.md", f.Version); !errors.Is(err, ErrConflict) || disk(t, dir, "sub/f.md") != "changed" {
		t.Errorf("changed file: %v", err)
	}
	for _, name := range []string{"s.txt", "sub", "../x.md", "missing.md", ""} {
		if err := w.Delete(name, version([]byte("x"))); err == nil {
			t.Errorf("Delete(%q) succeeded", name)
		}
	}
	if runtime.GOOS != "windows" {
		os.Chmod(filepath.Join(dir, "ro.md"), 0o444)
		if err := w.Delete("ro.md", version([]byte("ro"))); !errors.Is(err, ErrReadOnly) {
			t.Errorf("read-only: %v", err)
		}
	}
	if err := w.Delete("sub/f.md", version([]byte("changed"))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub", "f.md")); !errors.Is(err, os.ErrNotExist) {
		t.Error("file still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); err != nil {
		t.Error("folder was removed")
	}
}

func TestCreateAndDeleteRefuseSymlinks(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	write(t, parent, "out/secret.md", "secret")
	write(t, dir, "in.md", "x")
	for name, target := range map[string]string{
		"escapedir":   filepath.Join(parent, "out"),
		"link.md":     filepath.Join(parent, "out", "secret.md"),
		"dangling.md": filepath.Join(parent, "out", "made.md"),
	} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	w := open(t, dir)
	for _, name := range []string{"escapedir/new.md", "escapedir/sub/new.md", "link.md", "dangling.md"} {
		if _, err := w.Create(name); err == nil {
			t.Errorf("Create(%q) succeeded", name)
		}
	}
	for _, name := range []string{"link.md", "escapedir/secret.md"} {
		if err := w.Delete(name, version([]byte("secret"))); err == nil {
			t.Errorf("Delete(%q) succeeded", name)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(parent, "out"))
	if len(entries) != 1 || disk(t, parent, "out/secret.md") != "secret" {
		t.Errorf("outside changed: %v", entries)
	}
}

func TestReadSiteFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "site", "diagrams"), 0o755)
	os.MkdirAll(filepath.Join(dir, "site", ".hidden"), 0o755)
	os.WriteFile(filepath.Join(dir, "site", "site.yml"), []byte("pages: []\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "site", "diagrams", "a.svg"), []byte("<svg/>"), 0o644)
	os.WriteFile(filepath.Join(dir, "site", ".hidden", "x"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "secret"), []byte("s"), 0o644)
	ws, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if raw, err := ws.ReadSiteFile("site.yml", 1024); err != nil || string(raw) != "pages: []\n" {
		t.Errorf("site.yml: %q, %v", raw, err)
	}
	if _, err := ws.ReadSiteFile("diagrams/a.svg", 1024); err != nil {
		t.Errorf("diagram: %v", err)
	}
	if _, err := ws.ReadSiteFile("site.yml", 3); !errors.Is(err, ErrTooLarge) {
		t.Errorf("limit: %v", err)
	}
	for _, name := range []string{"../../secret", ".hidden/x", "", "/site.yml", "a/../../secret"} {
		if _, err := ws.ReadSiteFile(name, 1024); err == nil {
			t.Errorf("read %q", name)
		}
	}
	if runtime.GOOS != "windows" {
		os.Symlink(filepath.Join(dir, "secret"), filepath.Join(dir, "site", "link.yml"))
		if _, err := ws.ReadSiteFile("link.yml", 1024); err == nil {
			t.Error("followed a symlink")
		}
	}
}

func TestWriteSiteFiles(t *testing.T) {
	dir := t.TempDir()
	ws, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if names, err := ws.SiteFiles("diagrams"); err != nil || names != nil {
		t.Errorf("before: %v, %v", names, err)
	}
	if err := ws.WriteSiteFile("site.yml", []byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := ws.WriteSiteFile("diagrams/k.svg", []byte("<svg/>")); err != nil {
		t.Fatal(err)
	}
	if err := ws.WriteSiteFile("site.yml", []byte("b")); err != nil {
		t.Fatal(err)
	}
	if raw, _ := ws.ReadSiteFile("site.yml", 10); string(raw) != "b" {
		t.Errorf("site.yml = %q", raw)
	}
	if names, err := ws.SiteFiles("diagrams"); err != nil || len(names) != 1 || names[0] != "k.svg" {
		t.Errorf("SiteFiles = %v, %v", names, err)
	}
	if err := ws.RemoveSiteFile("diagrams/k.svg"); err != nil {
		t.Fatal(err)
	}
	if names, _ := ws.SiteFiles("diagrams"); len(names) != 0 {
		t.Errorf("after remove: %v", names)
	}
	for _, name := range []string{"../x", "../../x.md", ".hidden", "a/.b", ""} {
		if err := ws.WriteSiteFile(name, []byte("x")); err == nil {
			t.Errorf("wrote %q", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "x.md")); err == nil {
		t.Error("wrote outside the site folder")
	}
	if runtime.GOOS != "windows" {
		// A link in the way is refused, not followed.
		outside := t.TempDir()
		os.Symlink(outside, filepath.Join(dir, "site", "linked"))
		if err := ws.WriteSiteFile("linked/x", []byte("x")); err == nil {
			t.Error("wrote through a link")
		}
		os.Symlink(filepath.Join(outside, "f"), filepath.Join(dir, "site", "f.yml"))
		if err := ws.WriteSiteFile("f.yml", []byte("x")); err == nil {
			t.Error("replaced a link")
		}
		if entries, _ := os.ReadDir(outside); len(entries) > 0 {
			t.Errorf("wrote outside: %v", entries)
		}
		if _, err := ws.SiteFiles("linked"); err == nil {
			t.Error("listed through a link")
		}
	}
}

func TestListedMatchesTheTree(t *testing.T) {
	for rel, want := range map[string]bool{
		"a.md": true, "d/a.MD": true, "d/e/x.mmd": true, "x.puml": true,
		"a.txt": false, "d/.hidden/a.md": false, ".git/a.md": false, "node_modules/a.md": false,
		"Node_Modules/a.md": false, "a\\b.md": false, "../a.md": false, "/a.md": false, "": false, "d//a.md": false,
	} {
		if got := Listed(rel); got != want {
			t.Errorf("Listed(%q) = %v, want %v", rel, got, want)
		}
	}
}
