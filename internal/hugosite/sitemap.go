package hugosite

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"

	"github.com/r2b1d1/mdtap/internal/workspace"
	"go.yaml.in/yaml/v4"
)

// SiteMapFile is the site map, in workspace.SiteFolder.
const SiteMapFile = "site.yml"

// SiteMapPath is where the site map is, from the top of the folder.
const SiteMapPath = workspace.SiteFolder + "/" + SiteMapFile

const (
	maxSiteMapSize = 256 << 10
	maxEntries     = 5000
	maxDepth       = 8
	maxNameLength  = 200
	defaultOut     = workspace.SiteFolder + "/public"
)

// ErrNoSiteMap is returned when the folder has no site map.
var ErrNoSiteMap = errors.New("the folder has no site map (" + SiteMapPath + "); see \"Static site\" in the README")

// SiteMap says which documents make the site, in which order and sections.
//
//	title: My notes          # optional, default the folder name
//	base_url: https://me.github.io/notes/   # optional
//	out: site/public         # optional, a folder of the project
//	theme: book              # optional, see ThemeNames
//	pages:
//	  - README.md            # the first page is the home page
//	  - section: Guide
//	    pages:
//	      - guide/setup.md
type SiteMap struct {
	Title   string  `yaml:"title,omitempty" json:"title"`
	BaseURL string  `yaml:"base_url,omitempty" json:"baseURL"`
	Out     string  `yaml:"out,omitempty" json:"out"`
	Theme   string  `yaml:"theme,omitempty" json:"theme"`
	Pages   []Entry `yaml:"pages" json:"pages"`
}

// Entry is a page (Page) or a named section of pages (Section, Pages).
type Entry struct {
	Page    string  `json:"page,omitempty"`
	Section string  `json:"section,omitempty"`
	Pages   []Entry `json:"pages,omitempty"`
	line    int
}

// MarshalYAML writes a page as its path, and a section as a mapping.
func (e Entry) MarshalYAML() (any, error) {
	if e.Page != "" {
		return e.Page, nil
	}
	return struct {
		Section string  `yaml:"section"`
		Pages   []Entry `yaml:"pages"`
	}{e.Section, e.Pages}, nil
}

// Marshal writes the site map as the YAML of its file, after checking it.
func (m *SiteMap) Marshal() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("# The site map of mdtap's static site: the pages, in order. See \"Hugo\" in mdtap's README.\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	if _, err := ParseSiteMap(buf.Bytes()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Save checks the site map and writes it into the folder of ws.
func (m *SiteMap) Save(ws *workspace.Workspace) error {
	data, err := m.Marshal()
	if err != nil {
		return err
	}
	return ws.WriteSiteFile(SiteMapFile, data)
}

// UnmarshalYAML reads a path, or a mapping with "section" and "pages".
func (e *Entry) UnmarshalYAML(node *yaml.Node) error {
	e.line = node.Line
	switch node.Kind {
	case yaml.ScalarNode:
		e.Page = node.Value
		return nil
	case yaml.MappingNode:
		var s struct {
			Section string  `yaml:"section"`
			Pages   []Entry `yaml:"pages"`
		}
		if err := decodeStrict(node, &s); err != nil {
			return err
		}
		e.Section, e.Pages = s.Section, s.Pages
		return nil
	}
	return fmt.Errorf("line %d: an entry is a file path, or a section with pages", node.Line)
}

// decodeStrict decodes a node, refusing keys the target does not have.
func decodeStrict(node *yaml.Node, v any) error {
	data, err := yaml.Marshal(node)
	if err != nil {
		return err
	}
	return newDecoder(bytes.NewReader(data)).Decode(v)
}

func newDecoder(r io.Reader) *yaml.Decoder {
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	return d
}

// ReadSiteMap reads and checks the site map of the folder of ws.
func ReadSiteMap(ws *workspace.Workspace) (*SiteMap, error) {
	raw, err := ws.ReadSiteFile(SiteMapFile, maxSiteMapSize)
	if errors.Is(err, workspace.ErrNotFound) {
		return nil, ErrNoSiteMap
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", SiteMapPath, err)
	}
	m, err := ParseSiteMap(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", SiteMapPath, err)
	}
	return m, nil
}

// ParseSiteMap reads a site map and checks it.
func ParseSiteMap(raw []byte) (*SiteMap, error) {
	var m SiteMap
	if err := newDecoder(bytes.NewReader(raw)).Decode(&m); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the site map is empty")
		}
		return nil, err
	}
	if len(m.Title) > maxNameLength {
		return nil, errors.New("the title is too long")
	}
	if m.BaseURL != "" {
		base, err := ParseBaseURL(m.BaseURL)
		if err != nil {
			return nil, err
		}
		m.BaseURL = base
	}
	m.Out = strings.TrimSuffix(m.Out, "/")
	if m.Out == "" {
		m.Out = defaultOut
	}
	if err := checkOut(m.Out); err != nil {
		return nil, err
	}
	if m.Theme != "" {
		if err := checkTheme(m.Theme); err != nil {
			return nil, err
		}
	}
	if len(m.Pages) == 0 {
		return nil, errors.New("the site map has no pages")
	}
	seen := map[string]bool{}
	count := 0
	if err := checkEntries(m.Pages, 1, seen, &count); err != nil {
		return nil, err
	}
	if m.Pages[0].Page == "" {
		return nil, fmt.Errorf("line %d: the first entry is the home page, so it must be a page", m.Pages[0].line)
	}
	for p := range seen {
		if out := strings.TrimSuffix(m.Out, "/"); p == out || strings.HasPrefix(p, out+"/") {
			return nil, fmt.Errorf("%s is inside the output folder %s", p, m.Out)
		}
	}
	return &m, nil
}

func checkEntries(entries []Entry, depth int, seen map[string]bool, count *int) error {
	if depth > maxDepth {
		return fmt.Errorf("sections are nested more than %d deep", maxDepth)
	}
	for _, e := range entries {
		if *count++; *count > maxEntries {
			return fmt.Errorf("the site map has more than %d entries", maxEntries)
		}
		switch {
		case e.Page != "":
			if !isPagePath(e.Page) {
				return fmt.Errorf("line %d: %q is not a markdown file of the folder, such as guide/setup.md", e.line, e.Page)
			}
			// A page may be listed in several sections; the first is its own
			// address, the others publish a copy.
			seen[e.Page] = true
		case strings.TrimSpace(e.Section) == "" || len(e.Section) > maxNameLength:
			return fmt.Errorf("line %d: a section needs a name of up to %d characters", e.line, maxNameLength)
		case len(e.Pages) == 0:
			return fmt.Errorf("line %d: section %q has no pages", e.line, e.Section)
		default:
			if err := checkEntries(e.Pages, depth+1, seen, count); err != nil {
				return err
			}
		}
	}
	return nil
}

// isPagePath reports whether p is a clean slash path to a markdown file,
// inside the folder and not in a hidden folder.
func isPagePath(p string) bool {
	return path.Clean(p) == p && !path.IsAbs(p) && !strings.HasPrefix(p, "../") && p != ".." &&
		!strings.HasPrefix(p, ".") && !strings.Contains(p, "/.") && !strings.Contains(p, `\`) &&
		strings.EqualFold(path.Ext(p), ".md")
}

// checkOut checks the output folder named in a site map: a folder of the
// project, apart from the site map's own folder.
func checkOut(out string) error {
	if path.Clean(out) != strings.TrimSuffix(out, "/") || path.IsAbs(out) || out == "." || out == ".." ||
		strings.HasPrefix(out, "../") || strings.HasPrefix(out, ".") || strings.Contains(out, "/.") || strings.Contains(out, `\`) {
		return fmt.Errorf("out: %q must be a folder of the project, such as %s or docs", out, defaultOut)
	}
	if out == workspace.SiteFolder || out == drawingPath || strings.HasPrefix(out, drawingPath+"/") {
		return fmt.Errorf("out: %q holds the site map or the diagram pictures; use %s or another folder", out, defaultOut)
	}
	return nil
}

// ParseBaseURL checks the address a built site is served at, and ends it with "/".
func ParseBaseURL(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("invalid base URL %q: use an http or https address, such as https://example.github.io/docs/", raw)
	}
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}
	return u.String(), nil
}
