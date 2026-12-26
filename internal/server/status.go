package server

import (
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/r2b1d1/verso/internal/workspace"
)

// statusLife is how long a status is reused: pages ask often while files change,
// and git has to look at the whole folder each time.
const statusLife = 2 * time.Second

// statusCache shares one status between requests, and runs git once at a time.
type statusCache struct {
	mu    sync.Mutex
	at    time.Time
	files map[string]string
	seen  []string
	ok    bool
}

// gitStatus tells which listed files differ from the last commit. Without git,
// or outside a repository, there are none. When git cannot answer in time the
// answer is "unknown" and carries no files: marks that may be stale are worse than none.
func (s *Server) gitStatus(w http.ResponseWriter, _ *http.Request) {
	reply(w, http.StatusOK, s.status.get(s))
}

// maxChecked and maxCheckedSize bound the files read to tell which marked ones were seen.
const (
	maxChecked     = 200
	maxCheckedSize = 1 << 20
)

type statusReply struct {
	Files map[string]string `json:"files"`
	// Seen lists the marked files whose version on disk is the one the user marked as seen.
	Seen    []string `json:"seen,omitempty"`
	Unknown bool     `json:"unknown,omitempty"`
}

// forget makes the next status look again, such as after a version was marked as seen.
func (c *statusCache) forget() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func (c *statusCache) get(s *Server) statusReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < statusLife {
		return statusReply{Files: c.files, Seen: c.seen, Unknown: !c.ok}
	}
	began := time.Now()
	files, err := s.repo.Status()
	took := time.Since(began).Round(10 * time.Millisecond)
	c.at = time.Now()
	c.ok = err == nil
	c.files = map[string]string{}
	c.seen = nil
	if err != nil {
		if !s.repo.Available() {
			c.ok = true // nothing to mark, and nothing unknown
		} else {
			s.events.logf("git status gave no answer after %s (%v): no letters are shown until it does", took, err)
		}
		return statusReply{Files: c.files, Unknown: !c.ok}
	}
	if took > time.Second {
		s.events.logf("git status was slow: %s for %d files", took, len(files))
	}
	for path, mark := range files {
		if workspace.Listed(path) {
			c.files[path] = mark
		}
	}
	c.seen = s.seenAmong(c.files)
	s.changedSinceSeen(c.files)
	return statusReply{Files: c.files, Seen: c.seen}
}

// seenAmong lists the files whose version on disk is the one remembered as seen.
// It reads at most maxChecked files of at most maxCheckedSize each; the rest are not listed.
func (s *Server) seenAmong(files map[string]string) []string {
	if s.seen == nil || len(files) == 0 {
		return nil
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	var seen []string
	for _, name := range names[:min(len(names), maxChecked)] {
		remembered := s.seen.Get(name)
		if remembered == "" {
			continue
		}
		if v, err := s.docs.Version(name, maxCheckedSize); err == nil && v == remembered {
			seen = append(seen, name)
		}
	}
	return seen
}

// maxUnmarked bounds the remembered files read to find those changed since, though git shows them clean.
const maxUnmarked = 100

// changedSinceSeen adds M for remembered files that differ from the version the
// user saw, though git does not mark them: an agent committed them meanwhile.
func (s *Server) changedSinceSeen(files map[string]string) {
	checked := 0
	for _, e := range s.seen.All() {
		path, remembered := e[0], e[1]
		if _, marked := files[path]; marked || !workspace.Listed(path) {
			continue
		}
		if checked++; checked > maxUnmarked {
			return
		}
		if v, err := s.docs.Version(path, maxCheckedSize); err == nil && v != remembered {
			files[path] = "M"
		}
	}
}
