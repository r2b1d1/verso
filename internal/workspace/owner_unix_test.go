//go:build unix

package workspace

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestSaveKeepsGroup(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "f.md", "a\n")
	full := filepath.Join(dir, "f.md")

	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	other := -1
	for _, g := range groups {
		if g != os.Getegid() && os.Chown(full, -1, g) == nil {
			other = g
			break
		}
	}
	if other < 0 {
		t.Skip("no second group to give the file to")
	}
	os.Chmod(full, 0o660)
	w := open(t, dir)
	f, _ := w.Read("f.md")
	if _, err := w.Save("f.md", "b\n", f.Version); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(full)
	if got := int(info.Sys().(*syscall.Stat_t).Gid); got != other || info.Mode().Perm() != 0o660 {
		t.Errorf("group %d mode %v, want %d 0660", got, info.Mode().Perm(), other)
	}
}
