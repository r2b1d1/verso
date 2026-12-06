package hugo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Installed is something mdtap downloaded and keeps in its data folder.
type Installed struct {
	Label  string // what it is, such as "Hugo 0.171.1"
	Folder string
	Size   int64 // bytes on disk
}

// AllThemes names every downloaded theme to InstalledThemes.
const AllThemes = "all"

// InstalledHugo lists the downloaded Hugo and Dart Sass, the program that the
// styles of some themes need; each only if it is there.
func (in *Installer) InstalledHugo() ([]Installed, error) {
	var found []Installed
	for _, c := range []struct{ label, folder string }{
		{"Hugo", "hugo"},
		{"Dart Sass", "dart-sass"},
	} {
		folder := filepath.Join(in.DataDir, c.folder)
		item, ok, err := installed(c.label+versions(folder), folder)
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, item)
		}
	}
	return found, nil
}

// InstalledThemes lists the downloaded theme with the name, or every one for
// AllThemes, each only if it is there. A name mdtap does not know is refused.
func (in *Installer) InstalledThemes(name string) ([]Installed, error) {
	root := filepath.Join(in.DataDir, "themes")
	names := []string{name}
	if name == AllThemes {
		names = nil
		entries, err := os.ReadDir(root)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
	} else if _, err := in.theme(name); err != nil {
		return nil, err
	}
	var found []Installed
	for _, n := range names {
		item, ok, err := installed("the theme "+n, filepath.Join(root, n))
		if err != nil {
			return nil, err
		}
		if ok {
			found = append(found, item)
		}
	}
	return found, nil
}

// versions names the versions in a folder, as " 0.171.1".
func versions(folder string) string {
	entries, _ := os.ReadDir(folder)
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " " + strings.Join(names, ", ")
}

// installed describes a folder, if it is there. A link is not followed: removing
// it removes the link only.
func installed(label, folder string) (Installed, bool, error) {
	if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) {
		return Installed{}, false, nil
	} else if err != nil {
		return Installed{}, false, err
	}
	var total int64
	err := filepath.WalkDir(folder, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	if err != nil {
		return Installed{}, false, err
	}
	return Installed{Label: label, Folder: folder, Size: total}, true, nil
}

// Remove deletes what InstalledHugo or InstalledThemes listed, with the
// checksums kept inside it, so that nothing looks installed. It refuses any
// folder that is not Hugo's, Dart Sass's, the themes' or one theme's, directly
// in the data folder.
func (in *Installer) Remove(item Installed) error {
	dir, name := filepath.Split(filepath.Clean(item.Folder))
	dir = filepath.Clean(dir)
	own := dir == filepath.Clean(in.DataDir) && slices.Contains([]string{"hugo", "dart-sass", "themes"}, name)
	theme := dir == filepath.Join(in.DataDir, "themes") && name != "" && name != "." && name != ".."
	if !own && !theme {
		return fmt.Errorf("refusing to remove %s: mdtap did not download it", item.Folder)
	}
	return os.RemoveAll(item.Folder)
}
