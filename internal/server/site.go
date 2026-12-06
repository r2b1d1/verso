package server

import (
	"bytes"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/r2b1d1/verso/internal/hugo"
	"github.com/r2b1d1/verso/internal/hugosite"
)

// The static site option: the app edits the site map, draws the diagrams of
// the site and asks for the build; verso keeps both in the project, downloads
// Hugo and the theme once the user agrees, and runs Hugo.

// buildTime bounds a build from the app, a first download included.
const buildTime = 20 * time.Minute

const maxSiteBody = 1 << 20

// siteMap answers with the site map, null without one, and what can go in it.
func (s *Server) siteMap(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"siteMap": nil, "themes": hugosite.ThemeNames(), "defaultTheme": hugosite.DefaultTheme,
		"available": s.installer != nil, "drafts": []string{}}
	// Documents a build leaves out, for the app to mark.
	if drafts, err := hugosite.Drafts(s.ws); err == nil {
		out["drafts"] = drafts
	}
	m, err := hugosite.ReadSiteMap(s.ws)
	switch {
	case errors.Is(err, hugosite.ErrNoSiteMap):
	case err != nil:
		// The user's own file: say what is wrong with it.
		out["problem"] = err.Error()
	default:
		out["siteMap"] = m
	}
	reply(w, http.StatusOK, out)
}

// saveSiteMap checks the site map and writes it into the project.
func (s *Server) saveSiteMap(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SiteMap *hugosite.SiteMap `json:"siteMap"`
	}
	if !decode(w, r, maxSiteBody, &in) {
		return
	}
	if in.SiteMap == nil {
		fail(w, http.StatusBadRequest, "bad_request")
		return
	}
	data, err := in.SiteMap.Marshal()
	if err != nil {
		failDetail(w, http.StatusUnprocessableEntity, "bad_site_map", err.Error())
		return
	}
	if err := s.ws.WriteSiteFile(hugosite.SiteMapFile, data); err != nil {
		failWith(w, err)
		return
	}
	s.siteMap(w, r)
}

// readSavedSiteMap answers for the handlers that need a saved site map.
func (s *Server) readSavedSiteMap(w http.ResponseWriter) (*hugosite.SiteMap, bool) {
	m, err := hugosite.ReadSiteMap(s.ws)
	switch {
	case errors.Is(err, hugosite.ErrNoSiteMap):
		fail(w, http.StatusNotFound, "no_site_map")
		return nil, false
	case err != nil:
		failDetail(w, http.StatusUnprocessableEntity, "bad_site_map", err.Error())
		return nil, false
	}
	return m, true
}

// drawings answers with the diagrams of the site, and whether each is drawn.
func (s *Server) drawings(w http.ResponseWriter, _ *http.Request) {
	m, ok := s.readSavedSiteMap(w)
	if !ok {
		return
	}
	list, err := hugosite.Drawings(s.ws, m)
	if err != nil {
		failDetail(w, http.StatusUnprocessableEntity, "bad_site_map", err.Error())
		return
	}
	if list == nil {
		list = []hugosite.Drawing{}
	}
	reply(w, http.StatusOK, map[string]any{"diagrams": list})
}

// saveDrawing keeps the picture of one diagram of the site.
func (s *Server) saveDrawing(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
		SVG string `json:"svg"`
	}
	if !decode(w, r, hugosite.MaxDrawingSVG+4096, &in) {
		return
	}
	m, ok := s.readSavedSiteMap(w)
	if !ok {
		return
	}
	err := hugosite.SaveDrawing(s.ws, m, in.Key, []byte(in.SVG))
	switch {
	case errors.Is(err, hugosite.ErrUnknownDrawing):
		fail(w, http.StatusNotFound, "not_found")
	case errors.Is(err, hugosite.ErrBadSVG):
		failDetail(w, http.StatusUnprocessableEntity, "bad_svg", err.Error())
	case err != nil:
		failWith(w, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// download is what a build would fetch first, for the user to agree to.
type download struct {
	What string `json:"what"`
	hugo.Download
}

// buildSite builds the site of the saved site map. Missing downloads are
// fetched only when the request says the user agreed to them; otherwise the
// answer lists them.
func (s *Server) buildSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AllowDownload bool `json:"allowDownload"`
	}
	if !decode(w, r, 1024, &in) {
		return
	}
	if s.installer == nil {
		fail(w, http.StatusServiceUnavailable, "site_unavailable")
		return
	}
	select {
	case s.building <- struct{}{}:
		defer func() { <-s.building }()
	default:
		fail(w, http.StatusServiceUnavailable, "site_busy")
		return
	}
	m, ok := s.readSavedSiteMap(w)
	if !ok {
		return
	}
	theme := m.Theme
	if theme == "" {
		theme = hugosite.DefaultTheme
	}

	var needed []download
	program, err := s.installer.Find()
	if errors.Is(err, hugo.ErrNotInstalled) {
		plan, perr := s.installer.Plan()
		if perr != nil {
			failDetail(w, http.StatusServiceUnavailable, "build_failed", perr.Error())
			return
		}
		needed = append(needed, download{"Hugo " + hugo.Version, plan})
	} else if err != nil {
		failDetail(w, http.StatusConflict, "build_failed", err.Error())
		return
	}
	if _, _, err := s.installer.FindTheme(theme); errors.Is(err, hugo.ErrNotInstalled) {
		plan, perr := s.installer.PlanTheme(theme)
		if perr != nil {
			failDetail(w, http.StatusUnprocessableEntity, "build_failed", perr.Error())
			return
		}
		needed = append(needed, download{"the Hugo theme " + theme, plan[0]})
		for _, extra := range plan[1:] {
			needed = append(needed, download{"a file the theme " + theme + " needs", extra})
		}
	} else if err != nil {
		failDetail(w, http.StatusConflict, "build_failed", err.Error())
		return
	}
	var sass string
	if hugosite.NeedsSass(theme) {
		sass, err = s.installer.FindSass()
		if errors.Is(err, hugo.ErrNotInstalled) {
			plan, perr := s.installer.PlanSass()
			if perr != nil {
				failDetail(w, http.StatusServiceUnavailable, "build_failed", perr.Error())
				return
			}
			needed = append(needed, download{"Dart Sass " + hugo.SassVersion + ", which the theme " + theme + " needs", plan})
		} else if err != nil {
			failDetail(w, http.StatusConflict, "build_failed", err.Error())
			return
		}
	}
	if len(needed) > 0 && !in.AllowDownload {
		reply(w, http.StatusConflict, map[string]any{"error": "download_needed", "downloads": needed})
		return
	}

	for _, d := range needed {
		s.events.logf("site: downloading %s (%s), as you agreed", d.What, d.URL)
	}
	// Downloading and building can take minutes.
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(buildTime))
	ctx := r.Context()
	// The theme's own files come with it.
	installed := map[string]bool{}
	for _, d := range needed {
		kind := "theme"
		switch {
		case strings.HasPrefix(d.What, "Hugo"):
			kind = "hugo"
		case strings.HasPrefix(d.What, "Dart Sass"):
			kind = "sass"
		}
		if installed[kind] {
			continue
		}
		installed[kind] = true
		switch kind {
		case "hugo":
			program, err = s.installer.Install(ctx)
		case "sass":
			sass, err = s.installer.InstallSass(ctx)
		default:
			_, err = s.installer.InstallTheme(ctx, theme)
		}
		if err != nil {
			failDetail(w, http.StatusBadGateway, "download_failed", err.Error())
			return
		}
	}

	s.events.logf("site: building with theme %s", theme)
	var warnings bytes.Buffer
	err = hugosite.Build(ctx, s.ws, m, hugosite.Options{Hugo: program, Themes: s.installer, Sass: sass, Warn: &warnings, Timeout: buildTime})
	lines := warningLines(warnings.String())
	if err != nil {
		s.events.logf("site: the build failed: %v", err)
		reply(w, http.StatusUnprocessableEntity, map[string]any{"error": "build_failed", "detail": err.Error(), "warnings": lines})
		return
	}
	if err := hugosite.PruneDrawings(s.ws, m); err != nil {
		lines = append(lines, "could not remove unused diagram pictures: "+err.Error())
	}
	out, _ := filepath.Rel(s.ws.Dir(), hugosite.OutFolder(s.ws, m, ""))
	s.events.logf("site: built in %s, %d warning(s)", out, len(lines))
	reply(w, http.StatusOK, map[string]any{"out": filepath.ToSlash(out), "warnings": lines})
}

// warningLines splits what the build printed, without verso's prefix.
func warningLines(text string) []string {
	lines := []string{}
	for line := range strings.Lines(text) {
		if line = strings.TrimSpace(strings.TrimPrefix(line, "verso: warning: ")); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// failDetail sends a stable error key and a message about the user's own
// files, such as what is wrong with the site map.
func failDetail(w http.ResponseWriter, status int, key, detail string) {
	reply(w, status, map[string]string{"error": key, "detail": detail})
}
