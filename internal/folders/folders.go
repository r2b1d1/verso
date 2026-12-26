// Package folders serves several folders as one tree: each is an entry at the
// top of it, and the first part of a path names it. Every folder keeps its own
// checks, git history, memory of what was seen and comments, as when it is
// served alone.
package folders

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/history"
	"github.com/r2b1d1/verso/internal/watch"
	"github.com/r2b1d1/verso/internal/workspace"
)

// Max is how many folders can be served together.
const Max = 10

// Folder is what verso keeps of one folder.
type Folder struct {
	Name    string // its entry in the tree, from Names
	Docs    *workspace.Workspace
	History *history.Repo // may be nil
	Seen    interface {
		Get(name string) string
		Set(name, version string) error
		All() [][2]string
	}
	Comments *comments.Store
	Changes  *watch.Watcher
}

// Set is several folders served as one.
type Set []Folder

// Names gives each folder an entry name: the last part of its path, numbered
// when another ends the same way. A name the tree would not list is changed.
func Names(dirs []string) []string {
	names := make([]string, len(dirs))
	taken := map[string]bool{}
	for i, dir := range dirs {
		base := strings.TrimLeft(filepath.Base(dir), ".")
		if base == "" || strings.ContainsAny(base, `/\`) || workspace.SkipsDir(base) {
			base = "folder"
		}
		name := base
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s (%d)", base, n)
		}
		taken[name], names[i] = true, name
	}
	return names
}

// split finds the folder a path is in, and the path within it.
func (s Set) split(name string) (Folder, string, bool) {
	first, rest, ok := strings.Cut(name, "/")
	for _, f := range s {
		if ok && f.Name == first {
			return f, rest, true
		}
	}
	return Folder{}, "", false
}

// Tree lists every folder. One that cannot be read is left empty, so that it
// does not keep the others from being served.
func (s Set) Tree() (workspace.Tree, error) {
	tree := workspace.Tree{Children: []*workspace.Node{}}
	var names []string
	var failed error
	read := 0
	for _, f := range s {
		t, err := f.Docs.Tree()
		if err != nil {
			failed = err
		} else {
			read++
		}
		below(f.Name, t.Children)
		tree.Truncated = tree.Truncated || t.Truncated
		if t.Children == nil {
			t.Children = []*workspace.Node{}
		}
		tree.Children = append(tree.Children, &workspace.Node{Name: f.Name, Path: f.Name, Dir: true, Children: t.Children})
		names = append(names, f.Name)
	}
	if read == 0 && failed != nil {
		return workspace.Tree{}, failed
	}
	tree.Name = strings.Join(names, ", ")
	return tree, nil
}

// below puts the paths of nodes under key.
func below(key string, nodes []*workspace.Node) {
	for _, n := range nodes {
		n.Path = key + "/" + n.Path
		below(key, n.Children)
	}
}

// named gives a file back the path it was asked for by.
func named(f workspace.File, name string, err error) (workspace.File, error) {
	if err != nil {
		return workspace.File{}, err
	}
	f.Path = name
	return f, nil
}

func (s Set) Read(name string) (workspace.File, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.File{}, workspace.ErrNotFound
	}
	file, err := f.Docs.Read(rest)
	return named(file, name, err)
}

func (s Set) Include(name string) (workspace.File, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.File{}, workspace.ErrNotFound
	}
	file, err := f.Docs.Include(rest)
	return named(file, name, err)
}

func (s Set) Save(name, content, baseVersion string) (workspace.File, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.File{}, workspace.ErrNotFound
	}
	file, err := f.Docs.Save(rest, content, baseVersion)
	return named(file, name, err)
}

// Create makes a file in one of the folders; a path outside them is a bad name.
func (s Set) Create(name string) (workspace.File, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.File{}, workspace.ErrBadName
	}
	file, err := f.Docs.Create(rest)
	return named(file, name, err)
}

func (s Set) Delete(name, baseVersion string) error {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.ErrNotFound
	}
	return f.Docs.Delete(rest, baseVersion)
}

func (s Set) Asset(name string) (*workspace.Asset, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return nil, workspace.ErrNotFound
	}
	return f.Docs.Asset(rest)
}

func (s Set) Verify(name string) error {
	f, rest, ok := s.split(name)
	if !ok {
		return workspace.ErrNotFound
	}
	return f.Docs.Verify(rest)
}

func (s Set) Version(name string, max int64) (string, error) {
	f, rest, ok := s.split(name)
	if !ok {
		return "", workspace.ErrNotFound
	}
	return f.Docs.Version(rest, max)
}

// History is the git history of the folders.
type History struct{ Set Set }

// Available reports whether any folder has a history.
func (h History) Available() bool {
	for _, f := range h.Set {
		if f.History.Available() {
			return true
		}
	}
	return false
}

// Status joins what git says about each folder. When one cannot answer the
// whole answer is unknown, as marks that may be stale are worse than none.
func (h History) Status() (map[string]string, error) {
	all := map[string]string{}
	for _, f := range h.Set {
		if !f.History.Available() {
			continue
		}
		files, err := f.History.Status()
		if err != nil {
			return nil, err
		}
		for name, mark := range files {
			all[f.Name+"/"+name] = mark
		}
	}
	return all, nil
}

func (h History) Log(name string) ([]history.Commit, error) {
	f, rest, ok := h.Set.split(name)
	if !ok {
		return nil, history.ErrNotFound
	}
	return f.History.Log(rest)
}

func (h History) Show(name, hash string, limit int64) (string, error) {
	f, rest, ok := h.Set.split(name)
	if !ok {
		return "", history.ErrNotFound
	}
	return f.History.Show(rest, hash, limit)
}

func (h History) FindVersion(name, version string, limit int64) (string, string, error) {
	f, rest, ok := h.Set.split(name)
	if !ok {
		return "", "", history.ErrNotFound
	}
	return f.History.FindVersion(rest, version, limit)
}

// Seen is what was seen of the files of the folders.
type Seen struct{ Folders Set }

func (s Seen) Get(name string) string {
	f, rest, ok := s.Folders.split(name)
	if !ok {
		return ""
	}
	return f.Seen.Get(rest)
}

func (s Seen) Set(name, version string) error {
	f, rest, ok := s.Folders.split(name)
	if !ok {
		return workspace.ErrNotFound
	}
	return f.Seen.Set(rest, version)
}

func (s Seen) All() [][2]string {
	var all [][2]string
	for _, f := range s.Folders {
		for _, e := range f.Seen.All() {
			all = append(all, [2]string{f.Name + "/" + e[0], e[1]})
		}
	}
	return all
}

// Comments are the comments on the files of the folders.
type Comments struct{ Folders Set }

// Enabled reports whether comments can be kept.
func (c Comments) Enabled() bool { return len(c.Folders) > 0 && c.Folders[0].Comments.Enabled() }

func (c Comments) All() ([]comments.Comment, error) {
	var all []comments.Comment
	for _, f := range c.Folders {
		list, err := f.Comments.All()
		if err != nil {
			return nil, err
		}
		for _, one := range list {
			one.Path = f.Name + "/" + one.Path
			all = append(all, one)
		}
	}
	return all, nil
}

func (c Comments) Add(one comments.Comment) (comments.Comment, error) {
	f, rest, ok := c.Folders.split(one.Path)
	if !ok {
		return comments.Comment{}, comments.ErrNotFound
	}
	name := one.Path
	one.Path = rest
	added, err := f.Comments.Add(one)
	if err != nil {
		return comments.Comment{}, err
	}
	added.Path = name
	return added, nil
}

// Remove resolves a comment of whichever folder has it.
func (c Comments) Remove(id string) error {
	for _, f := range c.Folders {
		if err := f.Comments.Remove(id); !errors.Is(err, comments.ErrNotFound) {
			return err
		}
	}
	return comments.ErrNotFound
}

// Changes listens to all the folders at once.
type Changes struct{ Set Set }

func (c Changes) Subscribe() (*watch.Subscription, error) {
	parts := map[string]*watch.Watcher{}
	for _, f := range c.Set {
		parts[f.Name] = f.Changes
	}
	return watch.Join(parts)
}

// Mode is "poll" when any folder is polled.
func (c Changes) Mode() string {
	mode := ""
	for _, f := range c.Set {
		switch f.Changes.Mode() {
		case "poll":
			return "poll"
		case "watch":
			mode = "watch"
		}
	}
	return mode
}

// Listeners is the most any folder has.
func (c Changes) Listeners() int {
	n := 0
	for _, f := range c.Set {
		n = max(n, f.Changes.Listeners())
	}
	return n
}
