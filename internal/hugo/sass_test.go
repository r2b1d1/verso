package hugo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sassInstaller serves archive as the Dart Sass download for platform.
func sassInstaller(t *testing.T, platform, file string, archive []byte) *Installer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(archive) }))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(archive)
	return &Installer{DataDir: t.TempDir(), platform: platform, base: srv.URL + "/",
		sass: map[string]release{platform: {file, int64(len(archive)), hex.EncodeToString(sum[:])}}}
}

func TestInstallSass(t *testing.T) {
	in := sassInstaller(t, "linux/amd64", "sass.tar.gz", tarGz(t, map[string]string{
		"dart-sass/sass":              "#!/bin/sh\n",
		"dart-sass/src/dart":          "binary",
		"dart-sass/src/sass.snapshot": "snapshot",
	}))
	if _, err := in.FindSass(); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("FindSass before install: %v", err)
	}
	plan, err := in.PlanSass()
	if err != nil || plan.File != "sass.tar.gz" || plan.Folder != in.SassFolder() {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	dir, err := in.InstallSass(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"sass": 0o700, "src/dart": 0o700, "src/sass.snapshot": 0o600} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", name, info, err)
		}
	}
	if found, err := in.FindSass(); err != nil || found != dir {
		t.Errorf("FindSass: %q, %v", found, err)
	}
	// A changed file is noticed.
	os.WriteFile(filepath.Join(dir, "sass"), []byte("#!/bin/sh\nevil\n"), 0o700)
	if _, err := in.FindSass(); !errors.Is(err, ErrChanged) {
		t.Errorf("FindSass after a change: %v", err)
	}
}

func TestInstallSassZip(t *testing.T) {
	in := sassInstaller(t, "windows/amd64", "sass.zip", zipped(t, map[string]string{
		"dart-sass/sass.bat":     "@echo off",
		"dart-sass/src/dart.exe": "binary",
	}))
	dir, err := in.InstallSass(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sass.bat")); err != nil {
		t.Error(err)
	}
}

func TestInstallSassRefusesBadArchives(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"outside the folder": {"dart-sass/sass": "x", "other/file": "x"},
		"escaping":           {"dart-sass/sass": "x", "dart-sass/../../evil": "x"},
		"no program":         {"dart-sass/src/dart": "x"},
	} {
		in := sassInstaller(t, "linux/amd64", "sass.tar.gz", tarGz(t, files))
		if _, err := in.InstallSass(context.Background()); err == nil {
			t.Errorf("%s: installed", name)
		}
		if _, err := in.FindSass(); !errors.Is(err, ErrNotInstalled) {
			t.Errorf("%s: FindSass: %v", name, err)
		}
	}
	// An archive that differs from its pin is refused before unpacking.
	in := sassInstaller(t, "linux/amd64", "sass.tar.gz", tarGz(t, map[string]string{"dart-sass/sass": "x"}))
	r := in.sass["linux/amd64"]
	r.sha256 = strings.Repeat("0", 64)
	in.sass["linux/amd64"] = r
	if _, err := in.InstallSass(context.Background()); !errors.Is(err, ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
	in.platform = "plan9/amd64"
	if _, err := in.PlanSass(); err == nil {
		t.Error("planned for an unknown system")
	}
}

func TestPinnedSass(t *testing.T) {
	for platform, r := range sassReleases {
		if !strings.Contains(r.file, SassVersion) || r.size <= 0 || len(r.sha256) != 64 {
			t.Errorf("%s: %+v", platform, r)
		}
	}
}

func TestInstallThemeModules(t *testing.T) {
	themeArchive := sourceArchive(t, []entry{{name: "top/theme.toml", body: "x"}})
	moduleArchive := sourceArchive(t, []entry{
		{name: "lib-abc/popperjs/package/dist/popper.js", body: "popper"},
		{name: "lib-abc/popperjs/config.toml", body: "cfg"},
		{name: "lib-abc/popperjs/README.md", body: "left out"},
		{name: "lib-abc/other/package/x.js", body: "left out"},
		{name: "lib-abc/popperjsx/package/y.js", body: "left out"},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/module.tar.gz" {
			w.Write(moduleArchive)
			return
		}
		w.Write(themeArchive)
	}))
	t.Cleanup(srv.Close)
	ts, ms := sha256.Sum256(themeArchive), sha256.Sum256(moduleArchive)
	m := module{"github.com/example/popperjs/v2", srv.URL + "/module.tar.gz", int64(len(moduleArchive)), hex.EncodeToString(ms[:]), "popperjs", []string{"package", "config.toml"}}
	in := &Installer{DataDir: t.TempDir(), base: srv.URL + "/", themes: map[string]theme{
		"book": {"abc", srv.URL + "/book.tar.gz", int64(len(themeArchive)), hex.EncodeToString(ts[:]), nil, []module{m}, true},
	}}
	plan, err := in.PlanTheme("book")
	if err != nil || len(plan) != 2 || plan[1].File != "module.tar.gz" {
		t.Fatalf("plan: %+v, %v", plan, err)
	}
	if !in.NeedsSass("book") || in.NeedsSass("other") {
		t.Error("NeedsSass")
	}
	dir, err := in.InstallTheme(context.Background(), "book")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	root := filepath.Join(dir, ModuleFolder)
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			got = append(got, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(got)
	want := []string{"github.com/example/popperjs/v2/config.toml", "github.com/example/popperjs/v2/package/dist/popper.js"}
	if !slices.Equal(got, want) {
		t.Errorf("module files: %q", got)
	}
	// A module path that would leave the folder is refused.
	m.path = "../escape"
	in.themes["book"] = theme{"abc", srv.URL + "/book.tar.gz", int64(len(themeArchive)), hex.EncodeToString(ts[:]), nil, []module{m}, true}
	if _, err := in.InstallTheme(context.Background(), "book"); err == nil {
		t.Error("installed a module outside the theme")
	}
}

func TestEnvironmentPutsFoldersFirst(t *testing.T) {
	t.Setenv("PATH", "/usr/bin")
	var path string
	for _, v := range environment("/opt/sass") {
		if p, ok := strings.CutPrefix(v, "PATH="); ok {
			path = p
		}
	}
	if path != "/opt/sass"+string(os.PathListSeparator)+"/usr/bin" {
		t.Errorf("PATH=%q", path)
	}
}
