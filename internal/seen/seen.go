// Package seen remembers, for one served folder, the version of each file the
// user marked as seen, so a file does not show its changes again when it is
// reopened. It lives in verso's own data folder, on the machine verso runs on,
// not in the browser: it holds only paths and versions (hashes), never text.
package seen

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Keep is how many files are remembered; the oldest are forgotten.
const Keep = 300

// maxFile bounds what is read back, so a changed file cannot use up memory.
const maxFile = 1 << 20

var versionPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// ValidVersion reports whether v is a file version: a SHA-256 in hexadecimal.
func ValidVersion(v string) bool { return versionPattern.MatchString(v) }

type entry struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

type document struct {
	Folder string  `json:"folder"`
	Files  []entry `json:"files"` // the oldest first
}

// Store is the memory of one folder. A nil Store remembers nothing.
type Store struct {
	mu     sync.Mutex
	folder string
	file   string
	loaded bool
	files  []entry
}

// New returns the store of folder, kept in dataDir; nil without a data folder.
func New(dataDir, folder string) *Store {
	if dataDir == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(folder))
	return &Store{
		folder: folder,
		file:   filepath.Join(dataDir, "seen", hex.EncodeToString(sum[:16])+".json"),
	}
}

func (s *Store) load() {
	if s.loaded {
		return
	}
	s.loaded = true
	f, err := os.Open(s.file)
	if err != nil {
		return
	}
	defer f.Close()
	var doc document
	// Unreadable or too large: start again, it is only a convenience.
	if json.NewDecoder(io.LimitReader(f, maxFile)).Decode(&doc) != nil || doc.Folder != s.folder {
		return
	}
	for _, e := range doc.Files {
		if e.Path != "" && ValidVersion(e.Version) {
			s.files = append(s.files, e)
		}
	}
	if len(s.files) > Keep {
		s.files = s.files[len(s.files)-Keep:]
	}
}

// Get returns the version of path marked as seen, or "".
func (s *Store) Get(path string) string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	for _, e := range s.files {
		if e.Path == path {
			return e.Version
		}
	}
	return ""
}

// All returns the remembered files and versions, the oldest first.
func (s *Store) All() [][2]string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	all := make([][2]string, len(s.files))
	for i, e := range s.files {
		all[i] = [2]string{e.Path, e.Version}
	}
	return all
}

// Set remembers that version of path was seen. The caller checks both.
func (s *Store) Set(path, version string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	kept := s.files[:0:0]
	for _, e := range s.files {
		if e.Path != path {
			kept = append(kept, e)
		}
	}
	kept = append(kept, entry{path, version})
	if len(kept) > Keep {
		kept = kept[len(kept)-Keep:]
	}
	if err := s.write(kept); err != nil {
		return err
	}
	s.files = kept
	return nil
}

// write replaces the file in one step, readable by its owner only.
func (s *Store) write(files []entry) error {
	if err := os.MkdirAll(filepath.Dir(s.file), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(document{Folder: s.folder, Files: files})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.file), ".seen-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && !isUnsupported(err) {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.file)
}
