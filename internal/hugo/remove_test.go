package hugo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveRefusesOtherFolders(t *testing.T) {
	data := t.TempDir()
	in := New(data)
	outside := t.TempDir()
	for name, folder := range map[string]string{
		"the data folder": data, "its parent": filepath.Dir(data), "the root": string(filepath.Separator),
		"another folder": filepath.Join(data, "keys"), "deeper": filepath.Join(data, "themes", "book", "abc"),
		"outside": outside, "the themes folder's parent": filepath.Join(data, "themes", ".."),
		"a themes folder elsewhere": filepath.Join(outside, "themes", "book"), "empty": "",
	} {
		if err := in.Remove(Installed{Folder: folder}); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("removed a folder outside")
	}
}

// A link in the themes folder is removed as a link: what it points to stays.
func TestRemoveDoesNotFollowLinks(t *testing.T) {
	data, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(data, "themes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(data, "themes", "book")); err != nil {
		t.Skip(err)
	}
	in := New(data)
	items, err := in.InstalledThemes("book")
	if err != nil || len(items) != 1 {
		t.Fatalf("%v %v", items, err)
	}
	if err := in.Remove(items[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Error("followed the link")
	}
	if _, err := os.Lstat(filepath.Join(data, "themes", "book")); err == nil {
		t.Error("link is still there")
	}
}

func TestInstalledThemesNames(t *testing.T) {
	in := New(t.TempDir())
	if _, err := in.InstalledThemes("../etc"); err == nil {
		t.Error("a path as a theme name")
	}
	if items, err := in.InstalledThemes(AllThemes); err != nil || len(items) != 0 {
		t.Errorf("empty: %v %v", items, err)
	}
	if items, err := in.InstalledHugo(); err != nil || len(items) != 0 {
		t.Errorf("no hugo: %v %v", items, err)
	}
}
