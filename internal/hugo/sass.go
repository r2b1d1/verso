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
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Dart Sass compiles the SCSS styles of themes such as Lotus Docs. Hugo no
// longer has a compiler of its own, so verso downloads this one, pinned like
// Hugo, and runs Hugo with it on its PATH.

// SassVersion is the Dart Sass release verso uses.
const SassVersion = "1.108.2"

// From the release's assets on GitHub (their SHA-256 digests), checked by hand.
var sassReleases = map[string]release{
	"linux/amd64":   {"dart-sass-1.108.2-linux-x64.tar.gz", 4438585, "32d2eb5b83cbc180fce9657ff3c57401a9006c59eccfe0bfdde0aa755a66d42f"},
	"linux/arm64":   {"dart-sass-1.108.2-linux-arm64.tar.gz", 4349671, "1c7a587c81467e8f7551d71e5d62845b53270033c5cc3d36aa8fa07330a5d2a9"},
	"windows/amd64": {"dart-sass-1.108.2-windows-x64.zip", 4807005, "8c9f35ac5a82090b36df59d3f411fe4403ce04332dff5abbfc633c91b5e3fe13"},
	"windows/arm64": {"dart-sass-1.108.2-windows-arm64.zip", 4676246, "dbf45de59a696d6a741f8edf25ec5e55fb49c1db8b24e64a42dd72976337fa9c"},
}

const sassURL = "https://github.com/sass/dart-sass/releases/download/" + SassVersion + "/"

const (
	maxSassFiles = 50
	maxSassBytes = 64 << 20
)

// SassFolder is where this version of Dart Sass is kept. Hugo finds its
// "sass" program there.
func (in *Installer) SassFolder() string {
	return filepath.Join(in.DataDir, "dart-sass", SassVersion)
}

func (in *Installer) sassChecksumFile() string { return in.SassFolder() + ".sha256" }

func (in *Installer) sassRelease() (release, string, error) {
	r, ok := in.sass[in.platform]
	if !ok {
		return release{}, "", fmt.Errorf("no Dart Sass download is known for this system (%s)", in.platform)
	}
	base := sassURL
	if in.testing() {
		base = in.base
	}
	return r, base + r.file, nil
}

// PlanSass says what InstallSass would download.
func (in *Installer) PlanSass() (Download, error) {
	r, address, err := in.sassRelease()
	if err != nil {
		return Download{}, err
	}
	return Download{URL: address, File: r.file, Size: r.size, Folder: in.SassFolder()}, nil
}

// FindSass returns the folder of the downloaded Dart Sass, after checking
// that its files are the ones that were installed.
func (in *Installer) FindSass() (string, error) {
	want, err := os.ReadFile(in.sassChecksumFile())
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", err
	}
	got, err := TreeChecksum(in.SassFolder())
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotInstalled
	}
	if err != nil || got != strings.TrimSpace(string(want)) {
		return "", ErrChanged
	}
	return in.SassFolder(), nil
}

// InstallSass downloads Dart Sass, checks its size and checksum, and unpacks
// it. Call it only once the user has agreed.
func (in *Installer) InstallSass(ctx context.Context) (string, error) {
	r, address, err := in.sassRelease()
	if err != nil {
		return "", err
	}
	archive, err := in.fetch(ctx, address, r.size)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != r.sha256 {
		return "", ErrChecksum
	}
	parent := filepath.Dir(in.SassFolder())
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp) // a no-op once renamed
	if strings.HasSuffix(r.file, ".zip") {
		err = unpackSassZip(archive, tmp)
	} else {
		err = unpackSassTar(archive, tmp)
	}
	if err != nil {
		return "", fmt.Errorf("unpacking %s: %w", r.file, err)
	}
	if _, err := os.Stat(filepath.Join(tmp, sassProgram(in.platform))); err != nil {
		return "", fmt.Errorf("unpacking %s: no %s in it", r.file, sassProgram(in.platform))
	}
	tree, err := TreeChecksum(tmp)
	if err != nil {
		return "", err
	}
	// The checksum file goes last: without it, FindSass reports nothing installed.
	os.Remove(in.sassChecksumFile())
	if err := os.RemoveAll(in.SassFolder()); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, in.SassFolder()); err != nil {
		return "", err
	}
	if err := os.WriteFile(in.sassChecksumFile(), []byte(tree+"\n"), 0o600); err != nil {
		return "", err
	}
	return in.SassFolder(), nil
}

// sassProgram is what Hugo runs.
func sassProgram(platform string) string {
	if strings.HasPrefix(platform, "windows/") {
		return "sass.bat"
	}
	return "sass"
}

// sassFiles writes the regular files under the archive's dart-sass folder into
// dir. Only the launcher and the Dart runtime may run.
type sassFiles struct {
	dir          string
	files, total int
}

func (s *sassFiles) add(name string, size int64, r io.Reader) error {
	rest, ok := strings.CutPrefix(name, "dart-sass/")
	if !ok || rest == "" || !fs.ValidPath(rest) || strings.Contains(rest, `\`) {
		return fmt.Errorf("unexpected name %q", name)
	}
	if s.files++; s.files > maxSassFiles {
		return errors.New("too many files")
	}
	if s.total += int(size); size < 0 || s.total > maxSassBytes {
		return errors.New("too large")
	}
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return fmt.Errorf("%s has an unexpected size", name)
	}
	mode := os.FileMode(0o600)
	switch rest {
	case "sass", "sass.bat", "src/dart", "src/dart.exe":
		mode = 0o700
	}
	file := filepath.Join(s.dir, filepath.FromSlash(rest))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, data, mode)
}

func unpackSassTar(archive []byte, dir string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	s := &sassFiles{dir: dir}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg {
			if err := s.add(h.Name, h.Size, tr); err != nil {
				return err
			}
		}
	}
}

func unpackSassZip(archive []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return err
	}
	s := &sassFiles{dir: dir}
	for _, f := range zr.File {
		if !f.Mode().IsRegular() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = s.add(f.Name, int64(f.UncompressedSize64), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
