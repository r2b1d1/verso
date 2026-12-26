// Package comments keeps the comments the user writes on the documents of one
// folder, for a person or an agent to read with "verso --comments". They live in
// verso's own data folder, on the machine verso runs on: nothing is added to the
// documents or their repository.
package comments

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/r2b1d1/verso/internal/datafile"
)

const (
	// Keep is how many comments a folder can have.
	Keep = 500
	// MaxText and MaxHeading bound the characters of a comment and of the
	// heading it is on.
	MaxText    = 4000
	MaxHeading = 300
	// maxFile bounds what is read back; Keep comments of MaxText fit.
	maxFile = 16 << 20
)

var (
	// ErrInvalid means the text is empty, or something is too long or not UTF-8.
	ErrInvalid = errors.New("invalid comment")
	// ErrFull means the folder has Keep comments already.
	ErrFull = errors.New("too many comments: resolve some first")
	// ErrNotFound means there is no comment with that id.
	ErrNotFound = errors.New("no such comment")
)

// Comment is one remark on a document, or on a heading of it.
type Comment struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Heading string    `json:"heading,omitempty"` // the heading's link name; "" for the whole document
	Title   string    `json:"title,omitempty"`   // the heading as it reads
	Text    string    `json:"text"`
	Created time.Time `json:"created"`
}

type document struct {
	Folder   string    `json:"folder"`
	Comments []Comment `json:"comments"` // the oldest first
}

// Store is the comments of one folder. A nil Store has none and takes none.
type Store struct {
	mu     sync.Mutex
	folder string
	file   string
}

// New returns the store of folder, kept in dataDir; nil without a data folder.
func New(dataDir, folder string) *Store {
	if dataDir == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(folder))
	return &Store{folder: folder, file: filepath.Join(dataDir, "comments", hex.EncodeToString(sum[:16])+".json")}
}

// read returns what is on disk each time, so that another process sees it. A
// file that cannot be understood is an error, never written over.
func (s *Store) read() ([]Comment, error) {
	f, err := os.Open(s.file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var doc document
	if err := json.NewDecoder(io.LimitReader(f, maxFile)).Decode(&doc); err != nil || doc.Folder != s.folder {
		return nil, errors.New("the comments file " + s.file + " cannot be read")
	}
	return doc.Comments, nil
}

func (s *Store) write(list []Comment) error {
	data, err := json.Marshal(document{Folder: s.folder, Comments: list})
	if err != nil {
		return err
	}
	return datafile.Write(s.file, data)
}

// Enabled reports whether comments can be kept.
func (s *Store) Enabled() bool { return s != nil }

// All returns the comments, the oldest first.
func (s *Store) All() ([]Comment, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func fits(text string, limit int) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= limit
}

// Add keeps a comment and returns it with its id and time. The caller checks the path.
func (s *Store) Add(c Comment) (Comment, error) {
	if s == nil {
		return Comment{}, ErrNotFound
	}
	c.Text = strings.TrimSpace(strings.ReplaceAll(c.Text, "\r\n", "\n"))
	if c.Text == "" || !fits(c.Text, MaxText) || !fits(c.Heading, MaxHeading) || !fits(c.Title, MaxHeading) {
		return Comment{}, ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.read()
	if err != nil {
		return Comment{}, err
	}
	if len(list) >= Keep {
		return Comment{}, ErrFull
	}
	c.ID, c.Created = rand.Text(), time.Now().UTC().Truncate(time.Second)
	if err := s.write(append(list, c)); err != nil {
		return Comment{}, err
	}
	return c, nil
}

// Remove resolves a comment: it is deleted.
func (s *Store) Remove(id string) error {
	if s == nil {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.read()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(c Comment) bool { return c.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	return s.write(slices.Delete(list, i, i+1))
}
