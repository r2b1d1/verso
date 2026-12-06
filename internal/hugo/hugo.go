// Package hugo downloads one pinned release of Hugo, the static site
// generator, and of the Hugo themes mdtap supports, checks them against the
// checksums recorded here, and finds them again later. It never downloads
// without being told to; asking is the caller's job.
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
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Version is the Hugo release mdtap uses: the standard edition, whose archives
// are checked against the checksums below.
const Version = "0.171.1"

// release is one archive of the pinned version.
type release struct {
	file   string
	size   int64
	sha256 string
}

// From https://github.com/gohugoio/hugo/releases/download/v0.171.1/hugo_0.171.1_checksums.txt.
// A new version means new values here, checked by hand.
var releases = map[string]release{
	"linux/amd64":   {"hugo_0.171.1_linux-amd64.tar.gz", 21365731, "fafdf1a78bb49fcf477407e11cb5a4e746cb819aeb870e80253b9e3a6be3537f"},
	"linux/arm64":   {"hugo_0.171.1_linux-arm64.tar.gz", 19713911, "332a02cf1fb8c15717befab8d80b03d47041820c208f614c6c40e3c424067f6f"},
	"windows/amd64": {"hugo_0.171.1_windows-amd64.zip", 22668715, "5e53229dd0ef03b555647e2694d3e35b8c5abf494d5438f6fe031820201f58ae"},
	"windows/arm64": {"hugo_0.171.1_windows-arm64.zip", 20765749, "473a9565b8ae71eb0987395e52fc01b4ac475fc240fda8237e31875427d4c33f"},
}

const releaseURL = "https://github.com/gohugoio/hugo/releases/download/v" + Version + "/"

// maxBinary bounds the program unpacked from an archive.
const maxBinary = 256 << 20

var (
	ErrUnsupported  = errors.New("no Hugo download is known for this system")
	ErrNotInstalled = errors.New("Hugo is not downloaded yet")
	ErrChanged      = errors.New("the downloaded Hugo has changed since it was checked; delete its folder to download it again")
	ErrChecksum     = errors.New("the download does not match the expected checksum; nothing was installed")
)

// Download describes what Install would fetch, for the user to approve.
type Download struct {
	URL    string
	File   string
	Size   int64  // bytes
	Folder string // where the program goes
}

// Installer fetches and keeps Hugo in a folder of mdtap's data directory.
type Installer struct {
	DataDir string
	Client  *http.Client // nil for a default with a time limit

	platform string             // GOOS/GOARCH; tests choose
	base     string             // where archives are; tests use their own server
	releases map[string]release // tests use their own
	themes   map[string]theme   // tests use their own
	sass     map[string]release // tests use their own
}

// New returns an installer for this system, keeping Hugo under dataDir.
func New(dataDir string) *Installer {
	return &Installer{DataDir: dataDir, platform: runtime.GOOS + "/" + runtime.GOARCH, base: releaseURL, releases: releases, themes: themes, sass: sassReleases}
}

// Folder is where this version of Hugo is kept.
func (in *Installer) Folder() string {
	return filepath.Join(in.DataDir, "hugo", Version)
}

func (in *Installer) binary() string {
	name := "hugo"
	if strings.HasPrefix(in.platform, "windows/") {
		name += ".exe"
	}
	return filepath.Join(in.Folder(), name)
}

// checksumFile records the checksum of the unpacked program, so that a
// changed file is noticed before it runs.
func (in *Installer) checksumFile() string { return in.binary() + ".sha256" }

// Plan says what Install would download.
func (in *Installer) Plan() (Download, error) {
	r, ok := in.releases[in.platform]
	if !ok {
		return Download{}, fmt.Errorf("%w (%s)", ErrUnsupported, in.platform)
	}
	return Download{URL: in.base + r.file, File: r.file, Size: r.size, Folder: in.Folder()}, nil
}

// Find returns the path of the downloaded Hugo, after checking that it is the
// file that was installed.
func (in *Installer) Find() (string, error) {
	want, err := os.ReadFile(in.checksumFile())
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", err
	}
	got, err := fileChecksum(in.binary())
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotInstalled
	}
	if err != nil {
		return "", err
	}
	if got != strings.TrimSpace(string(want)) {
		return "", ErrChanged
	}
	return in.binary(), nil
}

// Install downloads the archive, checks its size and checksum, and unpacks
// the program. Call it only once the user has agreed to the download.
func (in *Installer) Install(ctx context.Context) (string, error) {
	plan, err := in.Plan()
	if err != nil {
		return "", err
	}
	r := in.releases[in.platform]
	archive, err := in.fetch(ctx, plan.URL, r.size)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != r.sha256 {
		return "", ErrChecksum
	}
	var program []byte
	if strings.HasSuffix(r.file, ".zip") {
		program, err = fromZip(archive, "hugo.exe")
	} else {
		program, err = fromTarGz(archive, "hugo")
	}
	if err != nil {
		return "", fmt.Errorf("unpacking %s: %w", r.file, err)
	}
	if err := in.write(program); err != nil {
		return "", err
	}
	return in.binary(), nil
}

// fetch downloads exactly size bytes over HTTPS.
func (in *Installer) fetch(ctx context.Context, address string, size int64) ([]byte, error) {
	client := in.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	// Redirects (GitHub sends downloads elsewhere) must stay on HTTPS.
	checked := *client
	checked.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" && !in.testing() {
			return errors.New("the download was redirected away from HTTPS")
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	if !strings.HasPrefix(address, "https://") && !in.testing() {
		return nil, errors.New("downloads must use HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	resp, err := checked.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", path.Base(address), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s from %s", path.Base(address), resp.Status, hostOf(address))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, size+1))
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", path.Base(address), err)
	}
	if int64(len(data)) != size {
		return nil, ErrChecksum
	}
	return data, nil
}

// testing reports whether the archives come from a test server, which may use HTTP.
func (in *Installer) testing() bool { return in.base != releaseURL }

func hostOf(address string) string {
	if u, err := url.Parse(address); err == nil {
		return u.Host
	}
	return "the server"
}

// write puts the program in its folder, private to the user, replacing what is
// there in one step, then records its checksum.
func (in *Installer) write(program []byte) error {
	if err := os.MkdirAll(in.Folder(), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(in.Folder(), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	if _, err := tmp.Write(program); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o700); err != nil {
		return err
	}
	// The checksum file goes last: without it, Find reports nothing installed.
	os.Remove(in.checksumFile())
	if err := os.Rename(tmp.Name(), in.binary()); err != nil {
		return err
	}
	sum := sha256.Sum256(program)
	return os.WriteFile(in.checksumFile(), []byte(hex.EncodeToString(sum[:])+"\n"), 0o600)
}

func fromTarGz(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s is not in the archive", name)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && h.Name == name {
			return readBounded(tr, h.Size)
		}
	}
}

func fromZip(archive []byte, name string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == name && f.Mode().IsRegular() {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return readBounded(rc, int64(f.UncompressedSize64))
		}
	}
	return nil, fmt.Errorf("%s is not in the archive", name)
}

func readBounded(r io.Reader, size int64) ([]byte, error) {
	if size <= 0 || size > maxBinary {
		return nil, errors.New("the program in the archive has an unexpected size")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxBinary+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != size {
		return nil, errors.New("the program in the archive has an unexpected size")
	}
	return data, nil
}

func fileChecksum(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Check runs "hugo version" and returns its first line, to show that the
// program works. No shell, a time limit, and an environment without Hugo's
// own settings.
func Check(ctx context.Context, program string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, "version")
	cmd.Env = environment()
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("running Hugo: %w", err)
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	if !strings.Contains(line, "v"+Version) {
		return "", fmt.Errorf("unexpected Hugo version: %q", line)
	}
	return line, nil
}

// Run runs Hugo with args in dir: no shell, a time limit, and an environment
// without Hugo's own settings, with the folders of path first on its PATH,
// such as Dart Sass's. Its output goes to stdout and stderr.
func Run(ctx context.Context, program, dir string, args []string, timeout time.Duration, stdout, stderr io.Writer, path ...string) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.Env = environment(path...)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("Hugo took longer than %s and was stopped", timeout)
	}
	return err
}

// environment passes on what a program needs to run, without the HUGO_
// variables that would change what Hugo reads or writes.
func environment(path ...string) []string {
	var env []string
	found := false
	for _, v := range os.Environ() {
		name, value, _ := strings.Cut(v, "=")
		switch {
		case strings.HasPrefix(strings.ToUpper(name), "HUGO"):
		case strings.EqualFold(name, "PATH") && len(path) > 0:
			found = true
			env = append(env, name+"="+strings.Join(append(slices.Clone(path), value), string(os.PathListSeparator)))
		default:
			env = append(env, v)
		}
	}
	if !found && len(path) > 0 {
		env = append(env, "PATH="+strings.Join(path, string(os.PathListSeparator)))
	}
	return env
}
