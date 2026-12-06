package hugo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// theme is one pinned source archive of a Hugo theme, and any files it would
// otherwise fetch from the network while building.
type theme struct {
	version string // the commit or tag, which names its folder
	url     string
	size    int64
	sha256  string
	extras  []extra
	modules []module
	sass    bool // its styles need Dart Sass
}

// module is one pinned source archive of a Hugo module that a theme imports.
// It is kept in the theme's ModuleFolder under its import path, which is where
// Hugo looks for it in a project's themes folder, so nothing is fetched.
type module struct {
	path   string // the import path, such as github.com/twbs/bootstrap
	url    string
	size   int64
	sha256 string
	root   string   // the folder of the archive that is the module, "" for all of it
	keep   []string // what is kept of that folder: folders and files
}

// ModuleFolder is the folder of an installed theme that holds the modules it
// imports, each under its import path.
const ModuleFolder = "_modules"

// extra is one pinned file that goes into the theme's folder.
type extra struct {
	url    string
	size   int64
	sha256 string
	file   string // where it goes in the theme, such as assets/_verso/x.js
}

// Themes are the Hugo themes verso can build sites with, each pinned to one
// version whose archive is checked against the size and checksum here. A new
// version means new values here, checked by hand.
var themes = map[string]theme{
	// Book after v13: v13 itself needs Dart Sass, a separate program.
	"book": {"fb4c9f48c5a3b37005b9cca573347ff8dcef95de",
		"https://github.com/alex-shpak/hugo-book/archive/fb4c9f48c5a3b37005b9cca573347ff8dcef95de.tar.gz",
		bookSize, bookSHA256, nil, nil, false},
	// Hextra fetches FlexSearch, its search engine, from a CDN while building
	// unless it is given a local copy, which verso pins and adds.
	"hextra": {"adf732f8d97cb8e149d4aba232a449d41cd9e38c",
		"https://github.com/imfing/hextra/archive/adf732f8d97cb8e149d4aba232a449d41cd9e38c.tar.gz",
		hextraSize, hextraSHA256, []extra{{
			"https://cdn.jsdelivr.net/npm/flexsearch@0.8.143/dist/flexsearch.bundle.min.js",
			flexSearchSize, flexSearchSHA256, "assets/_verso/flexsearch.bundle.min.js",
		}}, nil, false},
	// Hudocs fetches the list of its icons from unpkg while building, which
	// verso pins and adds; its styles need Dart Sass.
	"hudocs": {"862214b69b3d84ba4b974c9989c85d25b873c758",
		"https://github.com/zkreations/hudocs/archive/862214b69b3d84ba4b974c9989c85d25b873c758.tar.gz",
		hudocsSize, hudocsSHA256, []extra{{
			"https://cdn.jsdelivr.net/npm/meteor-icons@4.5.0/exports/icons.json",
			meteorIconsSize, meteorIconsSHA256, "assets/_verso/icons.json",
		}}, nil, true},
	// Lotus Docs styles itself with Bootstrap's SCSS, through Hugo modules.
	"lotusdocs": {"60929ec9a86a8955a4651be8042ebdd013bb53ca",
		"https://github.com/colinwilson/lotusdocs/archive/60929ec9a86a8955a4651be8042ebdd013bb53ca.tar.gz",
		lotusSize, lotusSHA256, nil, []module{
			{"github.com/gohugoio/hugo-mod-bootstrap-scss/v5",
				"https://github.com/gohugoio/hugo-mod-bootstrap-scss/archive/65c073a5941a7c76d90ad4d67bf152cad50abd1c.tar.gz",
				bootstrapModSize, bootstrapModSHA256, "", []string{"assets", "config.toml", "LICENSE"}},
			{"github.com/twbs/bootstrap",
				"https://github.com/twbs/bootstrap/archive/25aa8cc0b32f0d1a54be575347e6d84b70b1acd7.tar.gz",
				bootstrapSize, bootstrapSHA256, "", []string{"scss", "js/dist", "js/src", "js/index.esm.js", "js/index.umd.js", "LICENSE"}},
			{"github.com/gohugoio/hugo-mod-jslibs-dist/popperjs/v2",
				"https://github.com/gohugoio/hugo-mod-jslibs-dist/archive/02b6116825341c309c1ceef951f4ec3566728397.tar.gz",
				popperSize, popperSHA256, "popperjs", []string{"config.toml", "package"}},
		}, true},
}

// ThemeNames lists the themes verso knows, sorted.
func ThemeNames() []string {
	return slices.Sorted(func(yield func(string) bool) {
		for name := range themes {
			if !yield(name) {
				return
			}
		}
	})
}

// What is kept of a theme archive: what Hugo reads, and the licence.
var (
	themeFolders = map[string]bool{"layouts": true, "assets": true, "static": true, "i18n": true, "data": true, "archetypes": true, "config": true}
	themeFiles   = map[string]bool{"theme.toml": true, "hugo.toml": true, "hugo.yaml": true, "hugo.json": true, "config.toml": true, "LICENSE": true, "LICENSE.md": true}
)

const (
	maxThemeFiles = 5000
	maxThemeBytes = 64 << 20
)

// ErrUnknownTheme is returned for a theme verso does not know.
var ErrUnknownTheme = errors.New("unknown theme")

func (in *Installer) theme(name string) (theme, error) {
	t, ok := in.themes[name]
	if !ok {
		return theme{}, fmt.Errorf("%w %q: choose one of %s", ErrUnknownTheme, name, strings.Join(ThemeNames(), ", "))
	}
	return t, nil
}

// ThemeFolder is where a theme is kept.
func (in *Installer) ThemeFolder(name string) string {
	t := in.themes[name]
	return filepath.Join(in.DataDir, "themes", name, t.version)
}

func (in *Installer) themeChecksumFile(name string) string {
	return in.ThemeFolder(name) + ".sha256"
}

// PlanTheme says what InstallTheme would download: the theme's archive, then
// any files it needs.
func (in *Installer) PlanTheme(name string) ([]Download, error) {
	t, err := in.theme(name)
	if err != nil {
		return nil, err
	}
	plan := []Download{{URL: t.url, File: path.Base(t.url), Size: t.size, Folder: in.ThemeFolder(name)}}
	for _, m := range t.modules {
		plan = append(plan, Download{URL: m.url, File: path.Base(m.url), Size: m.size, Folder: in.ThemeFolder(name)})
	}
	for _, e := range t.extras {
		plan = append(plan, Download{URL: e.url, File: path.Base(e.url), Size: e.size, Folder: in.ThemeFolder(name)})
	}
	return plan, nil
}

// NeedsSass reports whether a theme's styles need Dart Sass.
func (in *Installer) NeedsSass(name string) bool {
	return in.themes[name].sass
}

// FindTheme returns the folder of a downloaded theme and the checksum of its
// files, after checking that they are the files that were installed. Check a
// copy against the checksum with TreeChecksum.
func (in *Installer) FindTheme(name string) (string, string, error) {
	if _, err := in.theme(name); err != nil {
		return "", "", err
	}
	want, err := os.ReadFile(in.themeChecksumFile(name))
	if errors.Is(err, os.ErrNotExist) {
		return "", "", ErrNotInstalled
	}
	if err != nil {
		return "", "", err
	}
	got, err := TreeChecksum(in.ThemeFolder(name))
	if errors.Is(err, os.ErrNotExist) {
		return "", "", ErrNotInstalled
	}
	if err != nil {
		return "", "", fmt.Errorf("%w (%v)", ErrChanged, err)
	}
	if got != strings.TrimSpace(string(want)) {
		return "", "", ErrChanged
	}
	// A theme installed by an older version may lack a file that this one
	// expects, such as one under another name: download it again, after asking.
	for _, e := range in.themes[name].extras {
		if _, err := os.Stat(filepath.Join(in.ThemeFolder(name), filepath.FromSlash(e.file))); err != nil {
			return "", "", ErrNotInstalled
		}
	}
	return in.ThemeFolder(name), got, nil
}

// InstallTheme downloads a theme's archive, checks its size and checksum, and
// unpacks what Hugo needs of it. Call it only once the user has agreed.
func (in *Installer) InstallTheme(ctx context.Context, name string) (string, error) {
	t, err := in.theme(name)
	if err != nil {
		return "", err
	}
	archive, err := in.fetch(ctx, t.url, t.size)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != t.sha256 {
		return "", ErrChecksum
	}
	parent := filepath.Dir(in.ThemeFolder(name))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp) // a no-op once renamed
	if err := unpackTheme(archive, tmp); err != nil {
		return "", fmt.Errorf("unpacking %s: %w", path.Base(t.url), err)
	}
	for _, m := range t.modules {
		if err := in.addModule(ctx, tmp, m); err != nil {
			return "", err
		}
	}
	for _, e := range t.extras {
		if err := in.addExtra(ctx, tmp, e); err != nil {
			return "", err
		}
	}
	tree, err := TreeChecksum(tmp)
	if err != nil {
		return "", err
	}
	// The checksum file goes last: without it, FindTheme reports nothing installed.
	os.Remove(in.themeChecksumFile(name))
	if err := os.RemoveAll(in.ThemeFolder(name)); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, in.ThemeFolder(name)); err != nil {
		return "", err
	}
	if err := os.WriteFile(in.themeChecksumFile(name), []byte(tree+"\n"), 0o600); err != nil {
		return "", err
	}
	return in.ThemeFolder(name), nil
}

// addModule downloads one module a theme imports, checks it and unpacks what
// Hugo uses of it into the theme's module folder.
func (in *Installer) addModule(ctx context.Context, dir string, m module) error {
	archive, err := in.fetch(ctx, m.url, m.size)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != m.sha256 {
		return ErrChecksum
	}
	if !fs.ValidPath(m.path) || strings.HasPrefix(m.path, ".") {
		return fmt.Errorf("unexpected module path %q", m.path)
	}
	into := filepath.Join(dir, ModuleFolder, filepath.FromSlash(m.path))
	keep := func(name string) bool {
		rest, ok := strings.CutPrefix(name, m.root)
		if m.root != "" && (!ok || !strings.HasPrefix(rest, "/")) {
			return false
		}
		rest = strings.TrimPrefix(rest, "/")
		return slices.ContainsFunc(m.keep, func(k string) bool { return rest == k || strings.HasPrefix(rest, k+"/") })
	}
	rename := func(name string) string { return strings.TrimPrefix(strings.TrimPrefix(name, m.root), "/") }
	if err := unpack(archive, into, keep, rename); err != nil {
		return fmt.Errorf("unpacking %s: %w", path.Base(m.url), err)
	}
	return nil
}

// addExtra downloads one file a theme needs, checks it and puts it in dir.
func (in *Installer) addExtra(ctx context.Context, dir string, e extra) error {
	data, err := in.fetch(ctx, e.url, e.size)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != e.sha256 {
		return ErrChecksum
	}
	file := filepath.Join(dir, filepath.FromSlash(e.file))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

// unpackTheme writes the files of a GitHub source archive that Hugo reads into
// dir, without the archive's top folder. Links and other special entries are
// skipped; names that would leave dir are refused.
func unpackTheme(archive []byte, dir string) error {
	keep := func(name string) bool {
		top, _, inFolder := strings.Cut(name, "/")
		return inFolder && themeFolders[top] || !inFolder && themeFiles[name]
	}
	return unpack(archive, dir, keep, func(name string) string { return name })
}

// unpack writes the regular files of a GitHub source archive that keep
// accepts into dir, without the archive's top folder and named by rename.
func unpack(archive []byte, dir string, keep func(string) bool, rename func(string) string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	files, total := 0, int64(0)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		_, name, ok := strings.Cut(h.Name, "/")
		if !ok || !fs.ValidPath(name) || strings.Contains(name, `\`) {
			return fmt.Errorf("unexpected name %q", h.Name)
		}
		if !keep(name) {
			continue
		}
		if name = rename(name); !fs.ValidPath(name) {
			return fmt.Errorf("unexpected name %q", h.Name)
		}
		if files++; files > maxThemeFiles {
			return errors.New("the theme has too many files")
		}
		if total += h.Size; h.Size < 0 || total > maxThemeBytes {
			return errors.New("the theme is too large")
		}
		data, err := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if err != nil {
			return err
		}
		if int64(len(data)) != h.Size {
			return fmt.Errorf("%s has an unexpected size", name)
		}
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(file, data, 0o600); err != nil {
			return err
		}
	}
	if files == 0 {
		return errors.New("no theme files in the archive")
	}
	return nil
}

// TreeChecksum sums the names and contents of the files under dir, so that a
// changed, added or removed file is noticed. Anything but folders and regular
// files is refused.
func TreeChecksum(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", p)
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		sum, err := fileChecksum(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%s\n", filepath.ToSlash(rel), sum)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
