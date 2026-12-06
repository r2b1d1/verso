package hugosite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/r2b1d1/verso/internal/workspace"
)

// prepareOut checks the output folder and returns it, emptied, for writing. It
// must be new, empty or made by an earlier build, and must not hold the source.
func prepareOut(source, out string) (*os.Root, error) {
	if out == "" {
		return nil, errors.New("no output folder")
	}
	outAbs, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	src, err := filepath.EvalSymlinks(source)
	if err != nil {
		return nil, err
	}
	resolved, err := resolveExisting(outAbs)
	if err != nil {
		return nil, err
	}
	// It may be a folder of the project, such as site/public or docs, but not the
	// project itself or a folder around it.
	if within(src, resolved) {
		return nil, fmt.Errorf("the output folder %s must not be %s or contain it", outAbs, src)
	}
	// Nor the folder of the site map, or the pictures of the diagrams.
	site := filepath.Join(src, filepath.FromSlash(workspace.SiteFolder))
	if resolved == site || within(resolved, filepath.Join(site, DrawingFolder)) {
		return nil, fmt.Errorf("the output folder %s holds the site map or the diagram pictures; choose another folder", outAbs)
	}

	entries, err := os.ReadDir(outAbs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(outAbs, 0o755); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case len(entries) > 0:
		if !madeByBuild(outAbs) {
			return nil, fmt.Errorf("%s is not empty and was not made by verso; choose another folder (out in the site map, or --out)", outAbs)
		}
		// An earlier build: replace it, so that removed pages disappear.
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(outAbs, e.Name())); err != nil {
				return nil, err
			}
		}
	}
	root, err := os.OpenRoot(outAbs)
	if err != nil {
		return nil, err
	}
	if err := root.WriteFile(marker, []byte("This folder was made by verso --build and is replaced by the next build.\n"), 0o644); err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

// resolveExisting resolves the symlinks of the longest existing part of p.
func resolveExisting(p string) (string, error) {
	var rest []string
	for {
		resolved, err := filepath.EvalSymlinks(p)
		if err == nil {
			return filepath.Join(append([]string{resolved}, rest...)...), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(p)
		if parent == p {
			return "", err
		}
		rest = append([]string{filepath.Base(p)}, rest...)
		p = parent
	}
}

// within reports whether p is dir or inside it.
func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && filepath.IsLocal(rel) || rel == "."
}

// madeByBuild reports whether dir holds the marker of an earlier build,
// including one made when the program was called mdtap.
func madeByBuild(dir string) bool {
	for _, name := range []string{marker, legacyMarker} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}
