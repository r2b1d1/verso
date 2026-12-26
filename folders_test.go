package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSeveralDirectories(t *testing.T) {
	o, err := parse([]string{"docs", "--open", "specs"}, io.Discard)
	if err != nil || o.dir != "docs" || len(o.more) != 1 || o.more[0] != "specs" {
		t.Fatalf("%+v, %v", o, err)
	}
	for _, args := range [][]string{{"--build", "a", "b"}, {"--pick", "a", "b"}, {"a", ""}, {"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}} {
		if _, err := parse(args, io.Discard); err == nil {
			t.Errorf("%v was taken", args)
		}
	}
}

func TestOverlappingFoldersAreRefused(t *testing.T) {
	root := t.TempDir()
	inner, other := filepath.Join(root, "a", "b"), filepath.Join(root, "c")
	os.MkdirAll(inner, 0o700)
	os.MkdirAll(other, 0o700)
	a := filepath.Join(root, "a")
	for _, dirs := range [][]string{{a, a}, {a, inner}, {inner, a}, {other, root}} {
		if _, err := openFolders(dirs); err == nil {
			t.Errorf("%v was taken", dirs)
		}
	}
	spaces, err := openFolders([]string{a, other})
	if err != nil || len(spaces) != 2 {
		t.Fatal(err)
	}
	for _, ws := range spaces {
		ws.Close()
	}
}
