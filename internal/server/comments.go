package server

import (
	"errors"
	"net/http"

	"github.com/r2b1d1/verso/internal/comments"
)

// getComments lists the comments on one document. "enabled" is false when there
// is nowhere to keep any.
func (s *Server) getComments(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if err := s.docs.Verify(name); err != nil {
		failWith(w, err)
		return
	}
	all, err := s.comments.All()
	if err != nil {
		failWith(w, err)
		return
	}
	list := []comments.Comment{}
	for _, c := range all {
		if c.Path == name {
			list = append(list, c)
		}
	}
	reply(w, http.StatusOK, map[string]any{"comments": list, "enabled": s.comments.Enabled()})
}

// addComment keeps a comment on a document that exists.
func (s *Server) addComment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path    string `json:"path"`
		Heading string `json:"heading"`
		Title   string `json:"title"`
		Text    string `json:"text"`
	}
	if !decode(w, r, 32<<10, &in) {
		return
	}
	if err := s.docs.Verify(in.Path); err != nil {
		failWith(w, err)
		return
	}
	c, err := s.comments.Add(comments.Comment{Path: in.Path, Heading: in.Heading, Title: in.Title, Text: in.Text})
	if err != nil {
		failComment(w, err)
		return
	}
	reply(w, http.StatusCreated, c)
}

// resolveComment deletes a comment of this folder.
func (s *Server) resolveComment(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, 1024, &in) {
		return
	}
	if err := s.comments.Remove(in.ID); err != nil {
		failComment(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func failComment(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, comments.ErrInvalid):
		fail(w, http.StatusBadRequest, "bad_request")
	case errors.Is(err, comments.ErrFull):
		fail(w, http.StatusConflict, "too_many_comments")
	case errors.Is(err, comments.ErrNotFound):
		fail(w, http.StatusNotFound, "not_found")
	default:
		failWith(w, err)
	}
}
