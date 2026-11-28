package workspace

import (
	"cmp"
	"io/fs"
	"path"
	"slices"
	"strings"
)

const (
	maxTreeFiles   = 5000
	maxTreeEntries = 100_000
)

// Node is a folder or a markdown file in the tree.
type Node struct {
	Name     string  `json:"name"`
	Path     string  `json:"path"`
	Dir      bool    `json:"dir"`
	Children []*Node `json:"children,omitempty"`
}

// Tree lists the markdown files of the folder.
type Tree struct {
	Name      string  `json:"name"`
	Truncated bool    `json:"truncated"`
	Children  []*Node `json:"children"`
}

type walker struct {
	fsys           fs.FS
	files, entries int // remaining budget
	truncated      bool
}

// Tree walks the folder. Unreadable subfolders are left out.
func (w *Workspace) Tree() (Tree, error) {
	return w.tree(maxTreeFiles, maxTreeEntries)
}

func (w *Workspace) tree(files, entries int) (Tree, error) {
	walk := &walker{fsys: w.root.FS(), files: files, entries: entries}
	top, err := fs.ReadDir(walk.fsys, ".")
	if err != nil {
		return Tree{}, mapError(err)
	}
	children := walk.nodes(".", top)
	return Tree{Name: path.Base(strings.ReplaceAll(w.dir, `\`, "/")), Truncated: walk.truncated, Children: children}, nil
}

func (walk *walker) nodes(dir string, entries []fs.DirEntry) []*Node {
	nodes := []*Node{}
	// Files first, so a deep subfolder cannot use up the budget before them.
	slices.SortStableFunc(entries, func(a, b fs.DirEntry) int {
		if a.IsDir() != b.IsDir() {
			if a.IsDir() {
				return 1
			}
			return -1
		}
		return compareNames(a.Name(), b.Name())
	})
	for _, entry := range entries {
		if walk.entries == 0 {
			walk.truncated = true
			break
		}
		walk.entries--
		name := entry.Name()
		full := path.Join(dir, name)
		// Names with a backslash cannot be opened through the API.
		if strings.Contains(name, `\`) || !fs.ValidPath(full) {
			continue
		}
		switch {
		case entry.IsDir() && !skippedDir(name):
			sub, err := fs.ReadDir(walk.fsys, full)
			if err != nil {
				continue
			}
			if children := walk.nodes(full, sub); len(children) > 0 {
				nodes = append(nodes, &Node{Name: name, Path: full, Dir: true, Children: children})
			}
		case entry.Type().IsRegular() && isMarkdown(name):
			if walk.files == 0 {
				walk.truncated = true
				continue
			}
			walk.files--
			nodes = append(nodes, &Node{Name: name, Path: full})
		}
	}
	slices.SortStableFunc(nodes, func(a, b *Node) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return compareNames(a.Name, b.Name)
	})
	return nodes
}

func compareNames(a, b string) int {
	return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
}
