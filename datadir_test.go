package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoveOldDataDir(t *testing.T) {
	home := t.TempDir()
	write := func(name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	// Nothing to move.
	if err := moveOldDataDir(home, &out); err != nil || out.Len() != 0 {
		t.Fatalf("empty home: %v %q", err, out.String())
	}
	// The old folder moves, with what it holds.
	write(".mdtap/tls.pem")
	write(".mdtap/themes/book/v1/a.html")
	if err := moveOldDataDir(home, &out); err != nil || !strings.Contains(out.String(), "moved") {
		t.Fatalf("move: %v %q", err, out.String())
	}
	for _, name := range []string{".verso/tls.pem", ".verso/themes/book/v1/a.html"} {
		if _, err := os.Stat(filepath.Join(home, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, ".mdtap")); err == nil {
		t.Error("the old folder is still there")
	}
	// The new folder is never overwritten.
	write(".mdtap/other")
	out.Reset()
	if err := moveOldDataDir(home, &out); err != nil || out.Len() != 0 {
		t.Fatalf("both: %v %q", err, out.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".mdtap", "other")); err != nil {
		t.Error("touched the old folder while the new one exists")
	}
}

func TestOldDataDirLink(t *testing.T) {
	home, elsewhere := t.TempDir(), t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(home, ".mdtap")); err != nil {
		t.Skip(err)
	}
	var out bytes.Buffer
	if err := moveOldDataDir(home, &out); err != nil || out.Len() != 0 {
		t.Fatalf("%v %q", err, out.String())
	}
	if _, err := os.Lstat(filepath.Join(home, ".verso")); err == nil {
		t.Error("moved a link")
	}
}
