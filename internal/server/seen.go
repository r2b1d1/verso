package server

import (
	"net/http"

	"github.com/r2b1d1/verso/internal/seen"
	"github.com/r2b1d1/verso/internal/workspace"
)

// getSeen says which version of a file the user marked as seen, "" if none.
func (s *Server) getSeen(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if err := s.docs.Verify(name); err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"version": s.seen.Get(name)})
}

// seenBase gives the text of the version the user last saw, found in the history
// of the file, so that what changed since can be shown even after a commit.
func (s *Server) seenBase(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if err := s.docs.Verify(name); err != nil {
		failWith(w, err)
		return
	}
	version := s.seen.Get(name)
	if version == "" {
		fail(w, http.StatusNotFound, "not_found")
		return
	}
	content, commit, err := s.repo.FindVersion(name, version, workspace.MaxFileSize)
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"content": content, "commit": commit})
}

// putSeen remembers that a version of a file was seen. Only a document that
// exists and a version that looks like one are taken: nothing else is kept.
func (s *Server) putSeen(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path    string `json:"path"`
		Version string `json:"version"`
	}
	if !decode(w, r, 8192, &in) {
		return
	}
	if err := s.docs.Verify(in.Path); err != nil {
		failWith(w, err)
		return
	}
	if !seen.ValidVersion(in.Version) {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	if err := s.seen.Set(in.Path, in.Version); err != nil {
		failWith(w, err) // logged; a full disk or a data folder that cannot be written
		return
	}
	s.status.forget()
	w.WriteHeader(http.StatusNoContent)
}
