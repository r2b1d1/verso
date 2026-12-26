package folders

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/seen"
	"github.com/r2b1d1/verso/internal/workspace"
)

func TestNames(t *testing.T) {
	got := Names([]string{"/a/docs", "/b/docs", "/c/.claude", "/", "/d/node_modules"})
	want := []string{"docs", "docs (2)", "claude", "folder", "folder (2)"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func two(t *testing.T) (Set, []string) {
	t.Helper()
	data := t.TempDir()
	var set Set
	var dirs []string
	for _, name := range []string{"docs", "specs"} {
		dir := filepath.Join(t.TempDir(), name)
		os.MkdirAll(dir, 0o700)
		os.WriteFile(filepath.Join(dir, "a.md"), []byte(name+"\n"), 0o600)
		ws, err := workspace.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.Close() })
		dirs = append(dirs, dir)
		set = append(set, Folder{Name: name, Docs: ws, Seen: seen.New(data, dir), Comments: comments.New(data, dir)})
	}
	return set, dirs
}

func TestSet(t *testing.T) {
	set, dirs := two(t)
	tree, err := set.Tree()
	if err != nil || tree.Name != "docs, specs" || len(tree.Children) != 2 || tree.Children[1].Children[0].Path != "specs/a.md" {
		t.Fatalf("tree: %+v, %v", tree, err)
	}
	f, err := set.Read("specs/a.md")
	if err != nil || f.Path != "specs/a.md" || f.Content != "specs\n" {
		t.Fatalf("read: %+v, %v", f, err)
	}
	if _, err := set.Save("specs/a.md", "new\n", f.Version); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dirs[1], "a.md")); string(got) != "new\n" {
		t.Errorf("saved %q", got)
	}

	// No path reaches another folder or leaves its own.
	for _, name := range []string{"a.md", "other/a.md", "docs", "docs/../specs/a.md", "docs/../../a.md", "/docs/a.md", "docs//a.md"} {
		if _, err := set.Read(name); err == nil {
			t.Errorf("read %q", name)
		}
	}
	if _, err := set.Create("new.md"); !errors.Is(err, workspace.ErrBadName) {
		t.Errorf("create outside: %v", err)
	}
}

// Each folder keeps its own memory and comments, as when it is served alone.
func TestSeenAndComments(t *testing.T) {
	set, _ := two(t)
	memory := Seen{Folders: set}
	version := "c4d5e6f7c4d5e6f7c4d5e6f7c4d5e6f7c4d5e6f7c4d5e6f7c4d5e6f7c4d5e6f7"
	if err := memory.Set("specs/a.md", version); err != nil {
		t.Fatal(err)
	}
	if memory.Get("specs/a.md") != version || memory.Get("docs/a.md") != "" || set[1].Seen.Get("a.md") != version {
		t.Error("seen")
	}
	if all := memory.All(); len(all) != 1 || all[0][0] != "specs/a.md" {
		t.Errorf("all seen: %v", all)
	}

	notes := Comments{Folders: set}
	added, err := notes.Add(comments.Comment{Path: "specs/a.md", Text: "x"})
	if err != nil || added.Path != "specs/a.md" {
		t.Fatalf("add: %+v, %v", added, err)
	}
	if own, _ := set[1].Comments.All(); len(own) != 1 || own[0].Path != "a.md" {
		t.Errorf("in the folder: %+v", own)
	}
	if all, _ := notes.All(); len(all) != 1 || all[0].Path != "specs/a.md" {
		t.Errorf("all: %+v", all)
	}
	if err := notes.Remove(added.ID); err != nil {
		t.Fatal(err)
	}
	if err := notes.Remove(added.ID); !errors.Is(err, comments.ErrNotFound) {
		t.Errorf("twice: %v", err)
	}
}
