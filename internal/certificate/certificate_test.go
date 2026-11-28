package certificate

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCreatedOnceAndReused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "mdtap")
	first, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := LoadOrCreate(dir)
	if err != nil || Fingerprint(first) != Fingerprint(second) {
		t.Fatalf("not reused: %v", err)
	}
	if len(Fingerprint(first)) != 32*3-1 {
		t.Errorf("fingerprint %q", Fingerprint(first))
	}

	leaf, err := x509.ParseCertificate(first.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	for _, name := range []string{"127.0.0.1", "localhost"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if leaf.IsCA || leaf.VerifyHostname("example.com") == nil {
		t.Error("certificate is too powerful")
	}

	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("files: %v", entries)
	}
	if runtime.GOOS != "windows" {
		file, _ := os.Stat(filepath.Join(dir, fileName))
		folder, _ := os.Stat(dir)
		if file.Mode().Perm() != 0o600 || folder.Mode().Perm() != 0o700 {
			t.Errorf("modes %v %v", file.Mode(), folder.Mode())
		}
	}
}

func TestUnusableOnesAreReplaced(t *testing.T) {
	expiring, err := generate(time.Now().Add(-lifetime + renewBefore/2))
	if err != nil {
		t.Fatal(err)
	}
	future, err := generate(time.Now().Add(48 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	good, err := generate(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		data []byte
		mode os.FileMode
	}{
		"garbage":            {[]byte("not a certificate"), 0o600},
		"empty":              {nil, 0o600},
		"expiring":           {expiring, 0o600},
		"not yet valid":      {future, 0o600},
		"readable by others": {good, 0o644},
	}
	for name, c := range cases {
		if runtime.GOOS == "windows" && c.mode != 0o600 {
			continue
		}
		dir := t.TempDir()
		path := filepath.Join(dir, fileName)
		os.WriteFile(path, c.data, c.mode)
		os.Chmod(path, c.mode)
		if _, ok := load(path, time.Now()); ok {
			t.Errorf("%s: accepted", name)
		}
		if _, err := LoadOrCreate(dir); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, ok := load(path, time.Now()); !ok {
			t.Errorf("%s: not replaced", name)
		}
	}
}

func TestUnwritableFolderFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	if _, err := LoadOrCreate(filepath.Join(file, "mdtap")); err == nil {
		t.Error("no error")
	}
}
