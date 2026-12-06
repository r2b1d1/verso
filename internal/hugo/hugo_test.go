package hugo

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
)

// fakeHugo prints a version line, like the real program.
const fakeHugo = "#!/bin/sh\necho 'hugo v" + Version + "-test linux/amd64 BuildDate=unknown'\n"

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(content))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	zw.Close()
	return buf.Bytes()
}

// installer serves archive under file from a test server, recorded with the
// checksum and size of want (the archive itself unless a test changes it).
func installer(t *testing.T, platform, file string, archive, want []byte) (*Installer, *int) {
	t.Helper()
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/"+file {
			http.NotFound(w, r)
			return
		}
		w.Write(archive)
	}))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(want)
	return &Installer{
		DataDir:  t.TempDir(),
		platform: platform,
		base:     srv.URL + "/",
		releases: map[string]release{platform: {file, int64(len(want)), hex.EncodeToString(sum[:])}},
	}, &requests
}

func TestInstallAndFind(t *testing.T) {
	archive := tarGz(t, map[string]string{"README.md": "readme", "hugo": fakeHugo, "LICENSE": "license"})
	in, requests := installer(t, "linux/amd64", "hugo_linux-amd64.tar.gz", archive, archive)

	if _, err := in.Find(); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("Find before Install: %v", err)
	}
	if *requests != 0 {
		t.Fatal("Find downloaded something")
	}
	program, err := in.Install(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(program)
	if string(data) != fakeHugo {
		t.Fatalf("installed %q", data)
	}
	if found, err := in.Find(); err != nil || found != program {
		t.Fatalf("Find = %q, %v", found, err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(program)
		if info.Mode().Perm() != 0o700 {
			t.Errorf("program mode %v", info.Mode().Perm())
		}
		if line, err := Check(context.Background(), program); err != nil || !strings.Contains(line, "v"+Version) {
			t.Errorf("Check = %q, %v", line, err)
		}
	}

	// A changed program is not run.
	os.WriteFile(program, []byte("#!/bin/sh\necho evil\n"), 0o700)
	if _, err := in.Find(); !errors.Is(err, ErrChanged) {
		t.Errorf("Find of a changed program: %v", err)
	}
}

func TestInstallZip(t *testing.T) {
	archive := zipped(t, map[string]string{"hugo.exe": "MZ fake", "LICENSE": "license"})
	in, _ := installer(t, "windows/amd64", "hugo_windows-amd64.zip", archive, archive)
	program, err := in.Install(context.Background())
	if err != nil || !strings.HasSuffix(program, "hugo.exe") {
		t.Fatalf("Install = %q, %v", program, err)
	}
}

func TestInstallRefusesWrongFiles(t *testing.T) {
	good := tarGz(t, map[string]string{"hugo": fakeHugo})
	tampered := tarGz(t, map[string]string{"hugo": "#!/bin/sh\necho evil\n"})
	cases := map[string]struct {
		served, recorded []byte
		file             string
		want             error
	}{
		"other content":  {tampered, good, "a.tar.gz", ErrChecksum},
		"shorter":        {good[:len(good)-10], good, "a.tar.gz", ErrChecksum},
		"longer":         {append(append([]byte{}, good...), 0), good, "a.tar.gz", ErrChecksum},
		"no program":     {tarGz(t, map[string]string{"hugo-other": "x"}), nil, "a.tar.gz", nil},
		"not an archive": {[]byte("not gzip"), nil, "a.tar.gz", nil},
	}
	for name, c := range cases {
		recorded := c.recorded
		if recorded == nil {
			recorded = c.served
		}
		in, _ := installer(t, "linux/amd64", c.file, c.served, recorded)
		_, err := in.Install(context.Background())
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: Install = %v", name, err)
		}
		if entries, _ := os.ReadDir(in.Folder()); len(entries) > 0 {
			t.Errorf("%s: left files behind: %v", name, entries)
		}
		if _, err := in.Find(); !errors.Is(err, ErrNotInstalled) {
			t.Errorf("%s: Find after a refused install: %v", name, err)
		}
	}
}

func TestInstallHTTPErrors(t *testing.T) {
	archive := tarGz(t, map[string]string{"hugo": fakeHugo})
	in, _ := installer(t, "linux/amd64", "a.tar.gz", archive, archive)
	in.releases["linux/amd64"] = release{"missing.tar.gz", 10, strings.Repeat("0", 64)}
	if _, err := in.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("a missing file: %v", err)
	}
}

func TestUnsupportedPlatform(t *testing.T) {
	in := New(t.TempDir())
	in.platform = "plan9/386"
	if _, err := in.Plan(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Plan: %v", err)
	}
	if _, err := in.Install(context.Background()); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Install: %v", err)
	}
}

func TestPinnedReleases(t *testing.T) {
	for platform, r := range releases {
		if !strings.Contains(r.file, Version) || len(r.sha256) != 64 || r.size < 1<<20 {
			t.Errorf("%s: %+v", platform, r)
		}
	}
	for name, th := range themes {
		if !strings.HasPrefix(th.url, "https://github.com/") || !strings.Contains(th.url, th.version) || len(th.sha256) != 64 || th.size < 1<<10 {
			t.Errorf("theme %s: %+v", name, th)
		}
	}
	plan, err := New(t.TempDir()).Plan()
	if err == nil && !strings.HasPrefix(plan.URL, "https://github.com/gohugoio/hugo/releases/download/v"+Version+"/") {
		t.Errorf("URL %s", plan.URL)
	}
}

func TestEnvironmentDropsHugoSettings(t *testing.T) {
	t.Setenv("HUGO_CACHEDIR", "/tmp/x")
	t.Setenv("HUGOxPARAMS", "x")
	for _, v := range environment() {
		if strings.HasPrefix(strings.ToUpper(v), "HUGO") {
			t.Errorf("kept %s", v)
		}
	}
}
