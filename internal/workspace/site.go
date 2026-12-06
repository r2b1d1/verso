package workspace

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
)

// SiteFolder holds what the static site option keeps in the project: its site
// map, the pictures of its diagrams and, by default, the built site. What can
// be reused by any project, such as Hugo and its themes, is kept in mdtap's
// own folder in the home directory instead.
const SiteFolder = "site"

// siteName checks a name inside SiteFolder: it may be in a subfolder, but not
// a hidden one, and must stay inside.
func siteName(name string) (string, error) {
	if name == "" || !fs.ValidPath(name) || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") ||
		strings.ContainsAny(name, "\\\x00") || len(name) > maxPathLength {
		return "", ErrForbidden
	}
	return SiteFolder + "/" + name, nil
}

// ReadSiteFile reads a file of SiteFolder, such as "site.yml", with the
// checks of opening a document.
func (w *Workspace) ReadSiteFile(name string, limit int64) ([]byte, error) {
	full, err := siteName(name)
	if err != nil {
		return nil, err
	}
	raw, _, err := w.readText(full, limit)
	return raw, err
}

// WriteSiteFile writes a file of SiteFolder, making its folders, and replaces
// it in one step. Nothing in the way may be a link or another kind of file.
func (w *Workspace) WriteSiteFile(name string, data []byte) error {
	full, err := siteName(name)
	if err != nil {
		return err
	}
	w.save.Lock()
	defer w.save.Unlock()

	parts := strings.Split(full, "/")
	for i := range parts[:len(parts)-1] {
		dir := strings.Join(parts[:i+1], "/")
		info, err := w.root.Lstat(dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := w.root.Mkdir(dir, 0o755); err != nil {
				return mapError(err)
			}
		case err != nil:
			return mapError(err)
		case !info.IsDir():
			return ErrForbidden
		}
	}
	if info, err := w.root.Lstat(full); err == nil && !info.Mode().IsRegular() {
		return ErrForbidden
	}
	var suffix [8]byte
	rand.Read(suffix[:])
	tmp := path.Join(path.Dir(full), ".mdtap-"+hex.EncodeToString(suffix[:])+".tmp")
	f, err := w.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return mapError(err)
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = w.root.Rename(tmp, full)
	}
	if err != nil {
		w.root.Remove(tmp)
		return mapError(err)
	}
	return nil
}

// SiteFiles lists the regular files directly in a folder of SiteFolder, or
// nothing when it does not exist.
func (w *Workspace) SiteFiles(dir string) ([]string, error) {
	full, err := siteName(dir)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(full, "/")
	for i := range parts {
		info, err := w.root.Lstat(strings.Join(parts[:i+1], "/"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, mapError(err)
		}
		if !info.IsDir() {
			return nil, ErrForbidden
		}
	}
	entries, err := fs.ReadDir(w.root.FS(), full)
	if err != nil {
		return nil, mapError(err)
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// RemoveSiteFile deletes a file of SiteFolder.
func (w *Workspace) RemoveSiteFile(name string) error {
	full, err := siteName(name)
	if err != nil {
		return err
	}
	w.save.Lock()
	defer w.save.Unlock()
	if _, err := w.check(full); err != nil {
		return err
	}
	return mapError(w.root.Remove(full))
}
