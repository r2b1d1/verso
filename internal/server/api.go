// Package server exposes a workspace to the web UI.
package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/r2b1d1/mdtap/internal/history"
	"github.com/r2b1d1/mdtap/internal/workspace"
)

// JSON escaping can grow a file up to six times.
const maxBody = 6*workspace.MaxFileSize + 4096

// Config describes one server.
type Config struct {
	Workspace    *workspace.Workspace
	History      *history.Repo // nil when git is not installed
	UI           fs.FS         // built web UI
	Origin       string        // the address browsers use, as ParseOrigin returns it
	Port         string        // the port listened on, which keeps cookie names apart
	RemoteImages bool
}

// Server handles the API and the web UI.
type Server struct {
	ws           *workspace.Workspace
	repo         *history.Repo
	ui           fs.FS
	origin       string
	host         string // the only Host header accepted
	remoteImages bool
	auth         *auth
	exporting    chan struct{} // holds one while a PDF is made
	exportTime   time.Duration
}

// New returns a server with a fresh launch code and session.
func New(c Config) (*Server, error) {
	origin, err := ParseOrigin(c.Origin)
	if err != nil {
		return nil, err
	}
	scheme, host, _ := strings.Cut(origin, "://")
	return &Server{
		ws:           c.Workspace,
		repo:         c.History,
		ui:           c.UI,
		origin:       origin,
		host:         host,
		remoteImages: c.RemoteImages,
		auth:         newAuth("mdtap_"+c.Port, scheme == "https"),
		exporting:    make(chan struct{}, 1),
		exportTime:   exportTime,
	}, nil
}

// LaunchURL is the one-time address that signs a browser in.
func (s *Server) LaunchURL() string {
	return s.origin + "/#code=" + s.auth.launchCode()
}

// Handler returns the whole site.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/session", s.session)
	mux.HandleFunc("GET /api/tree", s.authed(s.tree))
	mux.HandleFunc("GET /api/file", s.authed(s.readFile))
	mux.HandleFunc("PUT /api/file", s.authed(s.saveFile))
	mux.HandleFunc("POST /api/file", s.authed(s.createFile))
	mux.HandleFunc("DELETE /api/file", s.authed(s.deleteFile))
	mux.HandleFunc("GET /api/asset", s.authed(s.asset))
	mux.HandleFunc("GET /api/include", s.authed(s.include))
	mux.HandleFunc("GET /api/history", s.authed(s.history))
	mux.HandleFunc("GET /api/history/version", s.authed(s.historyVersion))
	mux.HandleFunc("POST /api/pdf", s.authed(s.exportPDF))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "not_found")
	})
	mux.Handle("/", s.uiHandler())
	return s.guard(mux)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, 4096, &in) {
		return
	}
	if !s.auth.redeem(in.Code) {
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	http.SetCookie(w, s.auth.sessionCookie())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) tree(w http.ResponseWriter, _ *http.Request) {
	tree, err := s.ws.Tree()
	if err != nil {
		failWith(w, err)
		return
	}
	// The menu offers the history only where git can give it.
	reply(w, http.StatusOK, struct {
		workspace.Tree
		History bool `json:"history"`
	}{tree, s.repo.Available()})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if err := s.ws.Verify(name); err != nil {
		failWith(w, err)
		return
	}
	commits, err := s.repo.Log(name)
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]any{"path": name, "commits": commits})
}

func (s *Server) historyVersion(w http.ResponseWriter, r *http.Request) {
	name, hash := r.URL.Query().Get("path"), r.URL.Query().Get("rev")
	if err := s.ws.Verify(name); err != nil {
		failWith(w, err)
		return
	}
	content, err := s.repo.Show(name, hash, workspace.MaxFileSize)
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, map[string]string{"path": name, "rev": hash, "content": content})
}

func (s *Server) readFile(w http.ResponseWriter, r *http.Request) {
	file, err := s.ws.Read(r.URL.Query().Get("path"))
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, file)
}

func (s *Server) saveFile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path        string  `json:"path"`
		Content     *string `json:"content"` // a missing field must not empty the file
		BaseVersion string  `json:"baseVersion"`
	}
	if !decode(w, r, maxBody, &in) {
		return
	}
	if in.Content == nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	file, err := s.ws.Save(in.Path, *in.Content, in.BaseVersion)
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, file)
}

func (s *Server) createFile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if !decode(w, r, 8192, &in) {
		return
	}
	file, err := s.ws.Create(in.Path)
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusCreated, file)
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path        string `json:"path"`
		BaseVersion string `json:"baseVersion"`
	}
	if !decode(w, r, 8192, &in) {
		return
	}
	if err := s.ws.Delete(in.Path, in.BaseVersion); err != nil {
		failWith(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) include(w http.ResponseWriter, r *http.Request) {
	file, err := s.ws.Include(r.URL.Query().Get("path"))
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, file)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	a, err := s.ws.Asset(r.URL.Query().Get("path"))
	if err != nil {
		failWith(w, err)
		return
	}
	defer a.Close()
	// An SVG opened directly must not run scripts in our origin.
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Content-Type", a.ContentType)
	http.ServeContent(w, r, "", a.Info.ModTime(), a)
}

// decode reads exactly one JSON object of at most limit bytes.
func decode(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(into)
	if err == nil {
		if _, err = dec.Token(); err == io.EOF {
			return true
		}
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		fail(w, http.StatusRequestEntityTooLarge, "too_large")
		return false
	}
	fail(w, http.StatusBadRequest, "bad_request")
	return false
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) // a failure means the client went away
}

// fail sends a stable error key; the UI turns it into text.
func fail(w http.ResponseWriter, status int, key string) {
	reply(w, status, map[string]string{"error": key})
}

var apiErrors = []struct {
	err    error
	status int
	key    string
}{
	{workspace.ErrForbidden, http.StatusForbidden, "forbidden"},
	{workspace.ErrNotFound, http.StatusNotFound, "not_found"},
	{workspace.ErrConflict, http.StatusConflict, "conflict"},
	{workspace.ErrExists, http.StatusConflict, "exists"},
	{workspace.ErrBadName, http.StatusBadRequest, "bad_name"},
	{workspace.ErrReadOnly, http.StatusForbidden, "read_only"},
	{workspace.ErrTooLarge, http.StatusRequestEntityTooLarge, "too_large"},
	{workspace.ErrNotUTF8, http.StatusUnsupportedMediaType, "not_utf8"},
	{workspace.ErrUnsupported, http.StatusUnsupportedMediaType, "unsupported_type"},
	{history.ErrBadRevision, http.StatusBadRequest, "bad_request"},
	{history.ErrNotFound, http.StatusNotFound, "not_found"},
	{history.ErrTooLarge, http.StatusRequestEntityTooLarge, "too_large"},
	{history.ErrNotUTF8, http.StatusUnsupportedMediaType, "not_utf8"},
}

func failWith(w http.ResponseWriter, err error) {
	for _, e := range apiErrors {
		if errors.Is(err, e.err) {
			fail(w, e.status, e.key)
			return
		}
	}
	log.Print(err) // unexpected, such as a full disk
	fail(w, http.StatusInternalServerError, "internal")
}
