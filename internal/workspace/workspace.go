// Package workspace gives confined access to the markdown files of one folder.
package workspace

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// MaxFileSize is the largest markdown file that can be read or saved.
	MaxFileSize = 5 << 20
	// MaxAssetSize is the largest image that can be served.
	MaxAssetSize = 20 << 20
)

var (
	ErrForbidden   = errors.New("path not allowed")
	ErrNotFound    = errors.New("not found")
	ErrConflict    = errors.New("file changed on disk")
	ErrReadOnly    = errors.New("file is read-only")
	ErrTooLarge    = errors.New("file too large")
	ErrNotUTF8     = errors.New("file is not valid UTF-8")
	ErrUnsupported = errors.New("unsupported file type")
)

var (
	bom  = []byte{0xEF, 0xBB, 0xBF}
	crlf = []byte("\r\n")
	lf   = []byte("\n")
)

var assetTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
}

// File is a markdown file as the editor sees it.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"` // LF line endings, no BOM
	Version string `json:"version"` // SHA-256 of the bytes on disk
}

// Asset is an open image file. The caller closes it.
type Asset struct {
	*os.File
	Info        fs.FileInfo
	ContentType string
}

// Workspace is a folder opened for editing. All paths given to it are
// slash-separated and relative to that folder.
type Workspace struct {
	root *os.Root
	dir  string
	save sync.Mutex // makes the version check and the write one step
}

// Open opens dir, which must be an existing directory.
func Open(dir string) (*Workspace, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	return &Workspace{root: root, dir: abs}, nil
}

// Dir returns the absolute path of the folder.
func (w *Workspace) Dir() string { return w.dir }

// Close releases the folder.
func (w *Workspace) Close() error { return w.root.Close() }

// Read returns a markdown file.
func (w *Workspace) Read(name string) (File, error) {
	raw, _, err := w.load(name)
	if err != nil {
		return File{}, err
	}
	return toFile(name, raw), nil
}

// Save replaces an existing markdown file, provided it still has baseVersion.
func (w *Workspace) Save(name, content, baseVersion string) (File, error) {
	if !utf8.ValidString(content) {
		return File{}, ErrNotUTF8
	}
	if len(content) > MaxFileSize {
		return File{}, ErrTooLarge
	}

	w.save.Lock()
	defer w.save.Unlock()

	old, info, err := w.load(name)
	if err != nil {
		return File{}, err
	}
	if version(old) != baseVersion {
		return File{}, ErrConflict
	}
	data := matchStyle(content, old)
	if len(data) > MaxFileSize {
		return File{}, ErrTooLarge
	}
	if bytes.Equal(data, old) {
		return toFile(name, old), nil
	}
	if info.Mode().Perm()&0o222 == 0 {
		return File{}, ErrReadOnly
	}
	if err := w.writeAtomic(name, data, info.Mode().Perm()); err != nil {
		return File{}, err
	}
	return toFile(name, data), nil
}

// Asset opens an image referenced by a markdown file.
func (w *Workspace) Asset(name string) (*Asset, error) {
	contentType, ok := assetTypes[strings.ToLower(path.Ext(name))]
	if !ok {
		return nil, ErrUnsupported
	}
	f, info, err := w.openRegular(name)
	if err != nil {
		return nil, err
	}
	if info.Size() > MaxAssetSize {
		f.Close()
		return nil, ErrTooLarge
	}
	return &Asset{File: f, Info: info, ContentType: contentType}, nil
}

func isMarkdown(name string) bool {
	return strings.EqualFold(path.Ext(name), ".md")
}

func skippedDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "node_modules")
}

// check rejects names that leave the folder, pass through a skipped folder or
// a symlink, and returns the info of the final element.
func (w *Workspace) check(name string) (fs.FileInfo, error) {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\\x00") ||
		!filepath.IsLocal(filepath.FromSlash(name)) {
		return nil, ErrForbidden
	}
	parts := strings.Split(name, "/")
	var info fs.FileInfo
	for i := range parts {
		isDir := i < len(parts)-1
		if isDir && skippedDir(parts[i]) {
			return nil, ErrForbidden
		}
		var err error
		info, err = w.root.Lstat(strings.Join(parts[:i+1], "/"))
		if err != nil {
			return nil, mapError(err)
		}
		if isDir && !info.IsDir() {
			return nil, ErrForbidden
		}
	}
	if !info.Mode().IsRegular() {
		return nil, ErrForbidden
	}
	return info, nil
}

func (w *Workspace) openRegular(name string) (*os.File, fs.FileInfo, error) {
	before, err := w.check(name)
	if err != nil {
		return nil, nil, err
	}
	f, err := w.root.Open(name)
	if err != nil {
		return nil, nil, mapError(err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	// The file must still be the one that passed the checks.
	if !os.SameFile(before, info) {
		f.Close()
		return nil, nil, ErrForbidden
	}
	return f, info, nil
}

func (w *Workspace) load(name string) ([]byte, fs.FileInfo, error) {
	if !isMarkdown(name) {
		return nil, nil, ErrUnsupported
	}
	f, info, err := w.openRegular(name)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > MaxFileSize {
		return nil, nil, ErrTooLarge
	}
	if !utf8.Valid(raw) {
		return nil, nil, ErrNotUTF8
	}
	return raw, info, nil
}

func (w *Workspace) writeAtomic(name string, data []byte, perm fs.FileMode) (err error) {
	var suffix [8]byte
	rand.Read(suffix[:])
	tmp := path.Join(path.Dir(name), ".mdtap-"+hex.EncodeToString(suffix[:])+".tmp")

	f, err := w.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return mapError(err)
	}
	defer func() {
		if err != nil {
			f.Close()
			w.root.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	// The mode given to OpenFile was narrowed by the umask.
	if err = w.root.Chmod(tmp, perm); err != nil {
		return err
	}
	if err = w.root.Rename(tmp, name); err != nil {
		return mapError(err)
	}
	return nil
}

func toFile(name string, raw []byte) File {
	text := bytes.ReplaceAll(bytes.TrimPrefix(raw, bom), crlf, lf)
	return File{Path: name, Content: string(text), Version: version(raw)}
}

func version(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// matchStyle encodes content the way old was encoded.
func matchStyle(content string, old []byte) []byte {
	text := bytes.ReplaceAll([]byte(content), crlf, lf)
	body := bytes.TrimPrefix(old, bom)
	if len(body) > 0 {
		if !bytes.HasSuffix(body, lf) {
			text = bytes.TrimRight(text, "\n")
		} else if len(text) > 0 && !bytes.HasSuffix(text, lf) {
			text = append(text, '\n')
		}
	}
	windows := bytes.Count(body, crlf)
	if windows > bytes.Count(body, lf)-windows {
		text = bytes.ReplaceAll(text, lf, crlf)
	}
	if bytes.HasPrefix(old, bom) {
		text = append(bytes.Clone(bom), bytes.TrimPrefix(text, bom)...)
	}
	return text
}

func mapError(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ErrNotFound
	case errors.Is(err, fs.ErrPermission):
		return ErrForbidden
	}
	return err
}
