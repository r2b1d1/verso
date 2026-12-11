package seen

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var (
	v1 = strings.Repeat("a", 64)
	v2 = strings.Repeat("b", 64)
)

func TestRemembersAVersionPerPath(t *testing.T) {
	data := t.TempDir()
	s := New(data, "/work/notes")
	if s.Get("a.md") != "" {
		t.Fatal("remembers before being told")
	}
	if err := s.Set("a.md", v1); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("sub/b.md", v2); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("a.md", v2); err != nil {
		t.Fatal(err)
	}
	if s.Get("a.md") != v2 || s.Get("sub/b.md") != v2 || s.Get("c.md") != "" {
		t.Fatal("wrong versions")
	}

	// A new store of the same folder, as after a restart, has the same memory.
	again := New(data, "/work/notes")
	if again.Get("a.md") != v2 || again.Get("sub/b.md") != v2 {
		t.Fatal("not kept")
	}
	// Another folder has its own.
	if New(data, "/work/other").Get("a.md") != "" {
		t.Fatal("folders share a memory")
	}
}

func TestForgetsTheOldest(t *testing.T) {
	s := New(t.TempDir(), "/w")
	for i := range Keep + 5 {
		if err := s.Set(string(rune('a'+i%26))+strings.Repeat("x", i/26)+".md", v1); err != nil {
			t.Fatal(err)
		}
	}
	if s.Get("a.md") != "" {
		t.Fatal("the oldest is still there")
	}
	again := New(filepath.Dir(filepath.Dir(s.file)), "/w")
	again.Get("x")
	if len(again.files) != Keep {
		t.Fatalf("kept %d files", len(again.files))
	}
}

func TestPrivateFileAndFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no owner-only modes")
	}
	data := t.TempDir()
	s := New(data, "/w")
	if err := s.Set("a.md", v1); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Stat(filepath.Dir(s.file))
	if err != nil || dir.Mode().Perm() != 0o700 {
		t.Fatalf("folder %v %v", dir, err)
	}
	file, err := os.Stat(s.file)
	if err != nil || file.Mode().Perm() != 0o600 {
		t.Fatalf("file %v %v", file, err)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(s.file), ".seen-*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestIgnoresWhatIsNotItsOwn(t *testing.T) {
	data := t.TempDir()
	s := New(data, "/w")
	if err := os.MkdirAll(filepath.Dir(s.file), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{
		"not json",
		`{"folder":"/another","files":[{"path":"a.md","version":"` + v1 + `"}]}`,
		`{"folder":"/w","files":[{"path":"a.md","version":"short"},{"path":"","version":"` + v1 + `"}]}`,
		strings.Repeat("x", 2<<20),
	} {
		if err := os.WriteFile(s.file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		fresh := New(data, "/w")
		if fresh.Get("a.md") != "" {
			t.Fatalf("believed %.40q", content)
		}
		// And it can still write.
		if err := fresh.Set("a.md", v1); err != nil || New(data, "/w").Get("a.md") != v1 {
			t.Fatalf("cannot write over %.40q: %v", content, err)
		}
	}
}

func TestWithoutADataFolderNothingIsRemembered(t *testing.T) {
	s := New("", "/w")
	if s != nil {
		t.Fatal("a store without a folder")
	}
	if err := s.Set("a.md", v1); err != nil || s.Get("a.md") != "" {
		t.Fatal("a nil store remembers")
	}
}

func TestValidVersion(t *testing.T) {
	for v, want := range map[string]bool{v1: true, "": false, "abc": false, strings.Repeat("A", 64): false, strings.Repeat("a", 65): false, strings.Repeat("g", 64): false} {
		if ValidVersion(v) != want {
			t.Errorf("ValidVersion(%q) = %v", v, !want)
		}
	}
}
