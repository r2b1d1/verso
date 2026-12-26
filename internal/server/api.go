// Package server exposes a workspace to the web UI.
package server

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/history"
	"github.com/r2b1d1/verso/internal/hugo"
	"github.com/r2b1d1/verso/internal/seen"
	"github.com/r2b1d1/verso/internal/watch"
	"github.com/r2b1d1/verso/internal/workspace"
)

// JSON escaping can grow a file up to six times.
const maxBody = 6*workspace.MaxFileSize + 4096

// Documents is what the API reads and changes: one folder
// (*workspace.Workspace), or several under one tree.
type Documents interface {
	Tree() (workspace.Tree, error)
	Read(name string) (workspace.File, error)
	Save(name, content, baseVersion string) (workspace.File, error)
	Create(name string) (workspace.File, error)
	Delete(name, baseVersion string) error
	Include(name string) (workspace.File, error)
	Asset(name string) (*workspace.Asset, error)
	Verify(name string) error
	Version(name string, max int64) (string, error)
}

// History is what git says about the documents.
type History interface {
	Available() bool
	Status() (map[string]string, error)
	Log(name string) ([]history.Commit, error)
	Show(name, hash string, limit int64) (string, error)
	FindVersion(name, version string, limit int64) (string, string, error)
}

// Seen remembers the version of each file the user last saw.
type Seen interface {
	Get(name string) string
	Set(name, version string) error
	All() [][2]string
}

// Comments keeps what the user writes on the documents.
type Comments interface {
	Enabled() bool
	All() ([]comments.Comment, error)
	Add(c comments.Comment) (comments.Comment, error)
	Remove(id string) error
}

// Changes is the source of the stream of changes made to the files.
type Changes interface {
	Subscribe() (*watch.Subscription, error)
	Mode() string
	Listeners() int
}

// Config describes one server.
type Config struct {
	Workspace *workspace.Workspace
	// Folders, when set, is served instead of Workspace: several folders, the
	// first part of every path naming one. There is no static site then.
	Folders      Documents
	History      History // nil when git is not installed
	UI           fs.FS   // built web UI
	Origin       string  // the address browsers use, as ParseOrigin returns it
	Port         string  // the port listened on, which keeps cookie names apart
	RemoteImages bool
	Seen         Seen     // nil remembers nothing
	Comments     Comments // nil takes no comments
	Changes      Changes  // nil turns off the stream of changes made outside verso
	DataDir      string   // verso's own folder, where Hugo and themes are kept; "" turns the static site option off
	// Drawn makes a drawing server: what "verso --build" opens in a headless
	// browser to draw the site's diagrams. It can only read the diagrams of
	// the saved site map and what they include, and save their pictures; it
	// is called once, with what the page reports.
	Drawn func(DrawReport)
	// Log, if set, receives a line for each change the app makes, and for each
	// request that is refused or fails.
	Log io.Writer
}

// DrawReport is what the drawing page reports at the end.
type DrawReport struct {
	Drawn  int `json:"drawn"`
	Failed []struct {
		Kind   string `json:"kind"`
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"failed"`
	Error string `json:"error"` // why it could not draw at all
}

// Server handles the API and the web UI.
type Server struct {
	ws           *workspace.Workspace // the folder of the static site; nil with several folders
	docs         Documents
	top          int // parts at the start of a path that name the folder
	repo         History
	ui           fs.FS
	origin       string
	host         string // the only Host header accepted
	remoteImages bool
	auth         *auth
	exporting    chan struct{} // holds one while a PDF is made
	exportTime   time.Duration
	installer    *hugo.Installer // nil without a data folder
	building     chan struct{}   // holds one while a site is built
	drawn        func(DrawReport)
	reported     sync.Once
	events       *events // nil when nothing is to be said
	changes      Changes
	status       statusCache
	seen         Seen
	comments     Comments
}

// New returns a server with a fresh launch code and session.
func New(c Config) (*Server, error) {
	origin, err := ParseOrigin(c.Origin)
	if err != nil {
		return nil, err
	}
	scheme, host, _ := strings.Cut(origin, "://")
	var installer *hugo.Installer
	if c.DataDir != "" {
		installer = hugo.New(c.DataDir)
	}
	var ev *events
	if c.Log != nil {
		ev = &events{out: c.Log}
	}
	var docs Documents = c.Workspace
	top := 0
	if c.Folders != nil {
		docs, top = c.Folders, 1
	}
	// What is left out does nothing.
	if c.History == nil {
		c.History = (*history.Repo)(nil)
	}
	if c.Seen == nil {
		c.Seen = (*seen.Store)(nil)
	}
	if c.Comments == nil {
		c.Comments = (*comments.Store)(nil)
	}
	return &Server{
		docs:         docs,
		top:          top,
		events:       ev,
		changes:      c.Changes,
		seen:         c.Seen,
		comments:     c.Comments,
		installer:    installer,
		building:     make(chan struct{}, 1),
		ws:           c.Workspace,
		repo:         c.History,
		ui:           c.UI,
		origin:       origin,
		host:         host,
		remoteImages: c.RemoteImages,
		auth:         newAuth("verso_"+c.Port, scheme == "https"),
		exporting:    make(chan struct{}, 1),
		exportTime:   exportTime,
		drawn:        c.Drawn,
	}, nil
}

// LaunchURL is the one-time address that signs a browser in.
func (s *Server) LaunchURL() string {
	return s.LaunchURLAt("/")
}

// LaunchURLAt is the one-time address that signs a browser in on the page at path.
func (s *Server) LaunchURLAt(path string) string {
	return s.origin + path + "#code=" + s.auth.launchCode()
}

// LaunchURLFor is LaunchURL with a file to show first, at a heading of it; both
// may be empty.
func (s *Server) LaunchURLFor(file, heading string) string {
	address := s.LaunchURL()
	if file != "" {
		address += "&" + url.Values{"file": {file}}.Encode()
		if heading != "" {
			address += "&" + url.Values{"heading": {heading}}.Encode()
		}
	}
	return address
}

// Handler returns the whole site.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/session", s.session)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		fail(w, http.StatusNotFound, "not_found")
	})
	mux.Handle("/", s.uiHandler())
	if s.drawn != nil {
		// Only what drawing the diagrams needs: nothing writes a file of the
		// project, the pictures of site/diagrams aside.
		mux.HandleFunc("GET /api/include", s.authed(s.include))
		mux.HandleFunc("GET /api/site/diagrams", s.authed(s.drawings))
		mux.HandleFunc("PUT /api/site/diagram", s.authed(s.saveDrawing))
		mux.HandleFunc("POST /api/site/drawn", s.authed(s.reportDrawn))
		return s.logging(s.guard(mux))
	}
	mux.HandleFunc("GET /api/tree", s.authed(s.tree))
	mux.HandleFunc("GET /api/file", s.authed(s.readFile))
	mux.HandleFunc("PUT /api/file", s.authed(s.saveFile))
	mux.HandleFunc("POST /api/file", s.authed(s.createFile))
	mux.HandleFunc("DELETE /api/file", s.authed(s.deleteFile))
	mux.HandleFunc("GET /api/asset", s.authed(s.asset))
	if s.changes != nil {
		mux.HandleFunc("GET /api/changes", s.authed(s.streamChanges))
	}
	mux.HandleFunc("GET /api/include", s.authed(s.include))
	mux.HandleFunc("GET /api/status", s.authed(s.gitStatus))
	mux.HandleFunc("GET /api/seen", s.authed(s.getSeen))
	mux.HandleFunc("GET /api/seen/base", s.authed(s.seenBase))
	mux.HandleFunc("PUT /api/seen", s.authed(s.putSeen))
	mux.HandleFunc("GET /api/comments", s.authed(s.getComments))
	mux.HandleFunc("POST /api/comments", s.authed(s.addComment))
	mux.HandleFunc("DELETE /api/comments", s.authed(s.resolveComment))
	mux.HandleFunc("GET /api/history", s.authed(s.history))
	mux.HandleFunc("GET /api/history/version", s.authed(s.historyVersion))
	mux.HandleFunc("POST /api/pdf", s.authed(s.exportPDF))
	// The static site is that of one folder.
	if s.ws != nil {
		mux.HandleFunc("GET /api/site", s.authed(s.siteMap))
		mux.HandleFunc("PUT /api/site", s.authed(s.saveSiteMap))
		mux.HandleFunc("GET /api/site/diagrams", s.authed(s.drawings))
		mux.HandleFunc("PUT /api/site/diagram", s.authed(s.saveDrawing))
		mux.HandleFunc("POST /api/site/build", s.authed(s.buildSite))
	}
	return s.logging(s.guard(mux))
}

// reportDrawn passes on, once, what the drawing page reports.
func (s *Server) reportDrawn(w http.ResponseWriter, r *http.Request) {
	var in DrawReport
	if !decode(w, r, 1<<20, &in) {
		return
	}
	s.reported.Do(func() { s.drawn(in) })
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, 4096, &in) {
		return
	}
	if !s.auth.redeem(in.Code) {
		because(r, "the launch code is wrong or was already used; restart verso, or open its printed address")
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	http.SetCookie(w, s.auth.sessionCookie())
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) tree(w http.ResponseWriter, _ *http.Request) {
	tree, err := s.docs.Tree()
	if err != nil {
		failWith(w, err)
		return
	}
	// The menu offers the history only where git can give it.
	reply(w, http.StatusOK, struct {
		workspace.Tree
		History bool `json:"history"`
		// Folders says that each entry at the top is one of several folders.
		Folders bool `json:"folders,omitempty"`
	}{tree, s.repo.Available(), s.top > 0})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("path")
	if err := s.docs.Verify(name); err != nil {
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
	if err := s.docs.Verify(name); err != nil {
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
	file, err := s.docs.Read(r.URL.Query().Get("path"))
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
	file, err := s.docs.Save(in.Path, *in.Content, in.BaseVersion)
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
	file, err := s.docs.Create(in.Path)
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
	if err := s.docs.Delete(in.Path, in.BaseVersion); err != nil {
		failWith(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) include(w http.ResponseWriter, r *http.Request) {
	file, err := s.docs.Include(r.URL.Query().Get("path"))
	if err != nil {
		failWith(w, err)
		return
	}
	reply(w, http.StatusOK, file)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	a, err := s.docs.Asset(r.URL.Query().Get("path"))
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
