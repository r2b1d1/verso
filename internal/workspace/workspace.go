// Package workspace gives confined access to the documents of one folder:
// markdown files and diagram sources.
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
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// MaxFileSize is the largest document that can be read or saved.
	MaxFileSize = 5 << 20
	// MaxIncludeSize is the largest file that can be included in a diagram.
	MaxIncludeSize = 200 << 10
	// MaxAssetSize is the largest image that can be served.
	MaxAssetSize = 20 << 20
	// maxPathLength bounds the path of a new file.
	maxPathLength = 1024
)

var (
	ErrForbidden   = errors.New("path not allowed")
	ErrNotFound    = errors.New("not found")
	ErrExists      = errors.New("file already exists")
	ErrBadName     = errors.New("file name not allowed")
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

// documentTypes are the files that can be listed, read and changed.
var documentTypes = map[string]bool{
	".md":       true,
	".mmd":      true,
	".mermaid":  true,
	".puml":     true,
	".plantuml": true,
}

// includeTypes are the files a PlantUML diagram may include. Those that are not
// documents can be read this way only.
var includeTypes = map[string]bool{
	".puml":     true,
	".plantuml": true,
	".iuml":     true,
	".pu":       true,
}

var assetTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
}

// File is a document as the editor sees it.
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

	beforeReplace func() // lets a test change the file at the last moment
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

// Verify applies the checks of opening a document, without reading it, and
// returns the error that opening it would.
func (w *Workspace) Verify(name string) error {
	if !isDocument(name) {
		return ErrUnsupported
	}
	_, err := w.check(name)
	return err
}

// Read returns a document.
func (w *Workspace) Read(name string) (File, error) {
	raw, _, err := w.load(name)
	if err != nil {
		return File{}, err
	}
	return toFile(name, raw), nil
}

// Version returns the version of a document, the one Read gives, without a limit
// of its own beyond max bytes: a larger file answers ErrTooLarge.
func (w *Workspace) Version(name string, max int64) (string, error) {
	if !isDocument(name) {
		return "", ErrUnsupported
	}
	raw, _, err := w.readText(name, min(max, MaxFileSize))
	if err != nil {
		return "", err
	}
	return version(raw), nil
}

// Head returns the start of a document, up to limit bytes, as text: enough
// to read its frontmatter. The checks are those of Read.
func (w *Workspace) Head(name string, limit int64) (string, error) {
	if !isDocument(name) {
		return "", ErrUnsupported
	}
	f, _, err := w.openRegular(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return "", err
	}
	return toFile(name, raw).Content, nil
}

// Include returns a file for a PlantUML diagram to include.
func (w *Workspace) Include(name string) (File, error) {
	if !includeTypes[strings.ToLower(path.Ext(name))] {
		return File{}, ErrUnsupported
	}
	raw, _, err := w.readText(name, MaxIncludeSize)
	if err != nil {
		return File{}, err
	}
	return toFile(name, raw), nil
}

// Save replaces an existing document, provided it still has baseVersion.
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
	// Writing takes a moment; look again right before replacing the file, so
	// that a change made meanwhile by another program is not overwritten.
	unchanged := func() error {
		now, _, err := w.load(name)
		if err != nil {
			return err
		}
		if version(now) != baseVersion {
			return ErrConflict
		}
		return nil
	}
	if err := w.writeAtomic(name, data, info, unchanged); err != nil {
		return File{}, err
	}
	return toFile(name, data), nil
}

// Create makes a new, empty document, with any folders it needs. It never
// touches a file that already exists.
func (w *Workspace) Create(name string) (File, error) {
	if !isDocument(name) {
		return File{}, ErrUnsupported
	}
	if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) || len(name) > maxPathLength {
		return File{}, ErrBadName
	}
	parts := strings.Split(name, "/")
	// Check every part before making anything.
	for i, part := range parts {
		if !portable(part) {
			return File{}, ErrBadName
		}
		if i < len(parts)-1 && skippedDir(part) {
			return File{}, ErrForbidden
		}
	}

	w.save.Lock()
	defer w.save.Unlock()

	for i := range parts[:len(parts)-1] {
		dir := strings.Join(parts[:i+1], "/")
		info, err := w.root.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := w.root.Mkdir(dir, 0o755); err != nil {
				return File{}, mapError(err)
			}
		case err != nil:
			return File{}, mapError(err)
		case !info.IsDir(): // a file or a symlink is in the way
			return File{}, ErrForbidden
		}
	}
	// O_EXCL fails on anything already there, a symlink included.
	f, err := w.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return File{}, ErrExists
	}
	if err != nil {
		return File{}, mapError(err)
	}
	if err := f.Close(); err != nil {
		return File{}, err
	}
	return toFile(name, nil), nil
}

// Delete permanently removes a document, provided it still has baseVersion.
// Folders are left in place.
func (w *Workspace) Delete(name, baseVersion string) error {
	w.save.Lock()
	defer w.save.Unlock()

	old, info, err := w.load(name)
	if err != nil {
		return err
	}
	if version(old) != baseVersion {
		return ErrConflict
	}
	if info.Mode().Perm()&0o222 == 0 {
		return ErrReadOnly
	}
	return mapError(w.root.Remove(name))
}

// windowsDevices are names that Windows treats as devices, with or without an extension.
var windowsDevices = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)

// portable reports whether part can name a new file on Linux and Windows alike.
func portable(part string) bool {
	if part == "" || len(part) > 200 || (isDocument(part) && part == path.Ext(part)) ||
		strings.HasPrefix(part, " ") || strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") ||
		windowsDevices.MatchString(strings.TrimRight(strings.SplitN(part, ".", 2)[0], " ")) {
		return false
	}
	return !strings.ContainsFunc(part, func(r rune) bool {
		return r < ' ' || r == 0x7f || strings.ContainsRune(`<>:"\|?*`, r)
	})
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

func isDocument(name string) bool {
	return documentTypes[strings.ToLower(path.Ext(name))]
}

func skippedDir(name string) bool {
	return strings.HasPrefix(name, ".") || strings.EqualFold(name, "node_modules")
}

// SkipsDir reports whether the tree leaves out a folder, with all it holds.
func SkipsDir(name string) bool { return skippedDir(name) }

// Listed reports whether the tree can list the slash-separated path rel: a
// document that is not inside a skipped folder.
func Listed(rel string) bool {
	if !fs.ValidPath(rel) || strings.Contains(rel, `\`) || !isDocument(rel) {
		return false
	}
	parts := strings.Split(rel, "/")
	for _, dir := range parts[:len(parts)-1] {
		if skippedDir(dir) {
			return false
		}
	}
	return true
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
	if !isDocument(name) {
		return nil, nil, ErrUnsupported
	}
	return w.readText(name, MaxFileSize)
}

// readText reads a file of any name; the caller decides which names may be read.
func (w *Workspace) readText(name string, limit int64) ([]byte, fs.FileInfo, error) {
	f, info, err := w.openRegular(name)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(raw)) > limit {
		return nil, nil, ErrTooLarge
	}
	if !utf8.Valid(raw) {
		return nil, nil, ErrNotUTF8
	}
	return raw, info, nil
}

// writeAtomic replaces name, described by old, with data, if check still passes.
// The new file has the old one's permissions and, where allowed, its owner. Hard
// links, access control lists and extended attributes are not carried over.
func (w *Workspace) writeAtomic(name string, data []byte, old fs.FileInfo, check func() error) (err error) {
	perm := old.Mode().Perm()
	var suffix [8]byte
	rand.Read(suffix[:])
	tmp := path.Join(path.Dir(name), ".verso-"+hex.EncodeToString(suffix[:])+".tmp")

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
	// Before the mode, because changing the owner can clear mode bits.
	keepOwner(w.root, tmp, old)
	// The mode given to OpenFile was narrowed by the umask.
	if err = w.root.Chmod(tmp, perm); err != nil {
		return err
	}
	if w.beforeReplace != nil {
		w.beforeReplace()
	}
	if err = check(); err != nil {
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
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return ErrNotFound
	case errors.Is(err, fs.ErrPermission):
		return ErrForbidden
	}
	return err
}
