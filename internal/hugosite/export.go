// Package hugosite builds a static documentation website from the markdown
// files of a folder with Hugo. A site map, kept in the folder, chooses the
// pages and their order; verso writes a Hugo project, with its own layout, in
// a temporary folder and runs Hugo on it.
package hugosite

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/r2b1d1/verso/internal/workspace"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Options says how to build. Out, BaseURL and Theme override the site map's.
type Options struct {
	Hugo    string // the Hugo program
	Theme   string // the theme's name; "" for the site map's
	Themes  Themes // finds the downloaded themes
	Sass    string // the folder of Dart Sass, for themes that need it
	Out     string // the folder to write the site to; "" for the site map's, in the project
	BaseURL string // where the site is served, ending in "/"; "" for the site map's
	Strict  bool   // warnings fail the build
	Warn    io.Writer
	Timeout time.Duration // for Hugo; 0 for 5 minutes
}

// marker is written into the output folder, so that a later build may replace
// what is there, and nothing else.
const marker = ".verso-site"

// legacyMarker is what builds wrote when the program was called mdtap.
const legacyMarker = ".mdtap-site"

const (
	maxPictures     = 10_000
	maxPictureBytes = 1 << 30
)

// ErrWarnings is returned by a strict build that printed warnings.
var ErrWarnings = errors.New("the build has warnings (see above)")

// projectFiles holds what verso adds to every Hugo project: the render hooks that
// resolve links and pictures as the app does, and show diagrams as code.
//
//go:embed all:project
var projectFiles embed.FS

// page is a published document, or the generated page of a section.
type page struct {
	src       string // path in the folder; "" for a section
	url       string // folder on the site, "" for the home page, else ending in "/"
	title     string
	titleEnd  int    // where a heading that opens the body and gives the title ends; 0 without one
	body      string // markdown without frontmatter
	content   string // path in Hugo's content folder, without ".md": "p3", "d1/p4", "d1" or "" for the home page
	weight    int
	generated bool   // a section of the site map, which has no page of its own
	folder    bool   // written as its folder's _index.md: the home page or a section
	copyOf    *page  // the page of a file the site map lists again
	urlDir    string // for a copy: the address of its sections, ending in "/" or ""
	prev      *page
	next      *page
}

type builder struct {
	ws        *workspace.Workspace
	opts      Options
	siteMap   *SiteMap
	siteTitle string
	theme     string
	listed    map[string]bool // the pages of the site map
	bySrc     map[string]*page
	byURL     map[string]*page
	order     []*page // every page and section, in site map order
	copies    []*page // pages of files listed again, given an address last
	pictures  map[string]bool
	drafts    map[string]bool // documents left out
	diagrams  map[string]bool // diagram files shown in pages
	drawings  []Drawing       // diagrams shown in pages, code blocks and files
	warned    int
	why       string // why the last page could not be read, for an error that has no warning to show
}

func newBuilder(ws *workspace.Workspace, m *SiteMap, opts Options) *builder {
	if opts.Warn == nil {
		opts.Warn = io.Discard
	}
	opts.BaseURL = cmp.Or(opts.BaseURL, m.BaseURL)
	opts.Theme = cmp.Or(opts.Theme, m.Theme, DefaultTheme)
	return &builder{ws: ws, opts: opts, siteMap: m, theme: opts.Theme, listed: map[string]bool{}, bySrc: map[string]*page{}, byURL: map[string]*page{},
		pictures: map[string]bool{}, drafts: map[string]bool{}, diagrams: map[string]bool{}}
}

// Build writes the site that the site map m describes, for the folder of ws,
// with the Hugo program in opts.
func Build(ctx context.Context, ws *workspace.Workspace, m *SiteMap, opts Options) error {
	b := newBuilder(ws, m, opts)
	if err := checkTheme(b.theme); err != nil {
		return err
	}
	if err := b.collect(); err != nil {
		return err
	}
	project, err := os.MkdirTemp("", "verso-hugo-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(project)
	if err := b.writeProject(project); err != nil {
		return err
	}
	if b.opts.Strict && b.warned > 0 {
		return ErrWarnings
	}

	root, err := prepareOut(ws.Dir(), OutFolder(ws, m, opts.Out))
	if err != nil {
		return err
	}
	out := root.Name()
	root.Close()
	return b.run(ctx, project, out)
}

// OutFolder is where the site goes: the folder given, else the site map's
// folder of the project.
func OutFolder(ws *workspace.Workspace, m *SiteMap, out string) string {
	if out != "" {
		return out
	}
	return filepath.Join(ws.Dir(), filepath.FromSlash(m.Out))
}

// collect reads the pages of the site map and puts them in its order. The
// first page is the home page.
func (b *builder) collect() error {
	b.siteTitle = cmp.Or(b.siteMap.Title, filepath.Base(b.ws.Dir()))
	listPages(b.siteMap.Pages, b.listed)
	home := b.siteMap.Pages[0].Page
	p := b.read(home, true)
	if p == nil {
		return fmt.Errorf("the home page %s cannot be published: %s (it is the first page of %s; fix it, or list another page first)", home, b.why, SiteMapPath)
	}
	root := siteThemes[b.theme].contentRoot
	p.content, p.folder, p.weight = root, true, 1
	b.order = append(b.order, p)
	weight := 1
	b.place(b.siteMap.Pages[1:], root, "", &weight)
	b.addressCopies()
	b.link()
	return b.noteUnlisted()
}

func listPages(entries []Entry, into map[string]bool) {
	for _, e := range entries {
		if e.Page != "" {
			into[e.Page] = true
		}
		listPages(e.Pages, into)
	}
}

// place gives the pages and sections of entries their place in the Hugo
// project, inside dir, and their weight. Content files get neutral names (d1,
// p2), so that no folder or file name can mean something to Hugo; each page
// sets its own address. urlDir is the address of the sections, for copies.
// It reports whether anything was placed.
func (b *builder) place(entries []Entry, dir, urlDir string, weight *int) bool {
	placed := false
	for i, e := range entries {
		if e.Page != "" {
			var p *page
			switch first := b.bySrc[e.Page]; {
			case b.drafts[e.Page]:
				continue // left out, and said so, the first time
			case first != nil:
				// Listed again, in this or another section: a copy, whose
				// address is chosen once every first listing has its own.
				p = &page{src: first.src, body: first.body, title: first.title, titleEnd: first.titleEnd, copyOf: first, urlDir: urlDir}
				b.copies = append(b.copies, p)
			default:
				if p = b.read(e.Page, false); p == nil {
					continue
				}
			}
			*weight++
			p.content, p.weight = path.Join(dir, fmt.Sprintf("p%d", i+1)), *weight
			b.order = append(b.order, p)
			placed = true
			continue
		}
		*weight++
		s := &page{title: e.Section, generated: true, folder: true, content: path.Join(dir, fmt.Sprintf("d%d", i+1)), weight: *weight}
		at := len(b.order)
		b.order = append(b.order, s)
		if !b.place(e.Pages, s.content, urlDir+slug(e.Section, i+1)+"/", weight) {
			// Every page of the section was left out.
			b.order = slices.Delete(b.order, at, at+1)
			continue
		}
		placed = true
	}
	return placed
}

// addressCopies gives each copy a free address: the file's own address under
// those of its sections, such as writing/guide/setup/, else with -2, -3 added.
func (b *builder) addressCopies() {
	for _, p := range b.copies {
		base := strings.TrimSuffix(p.urlDir+b.naturalURL(p.src), "/")
		p.url = base + "/"
		for n := 2; b.byURL[p.url] != nil; n++ {
			p.url = fmt.Sprintf("%s-%d/", base, n)
		}
		b.byURL[p.url] = p
	}
}

// slug is the address of a section: its name in lower case letters, digits
// and dashes, else "section-n" for its place.
func slug(name string, place int) string {
	var s strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if dash && s.Len() > 0 {
				s.WriteByte('-')
			}
			s.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if s.Len() == 0 {
		return fmt.Sprintf("section-%d", place)
	}
	return s.String()
}

func (b *builder) warn(src, format string, args ...any) {
	b.warned++
	fmt.Fprintf(b.opts.Warn, "verso: warning: %s: %s\n", src, fmt.Sprintf(format, args...))
}

// read loads a page of the site map, or returns nil for a draft or a file
// that cannot be read.
func (b *builder) read(src string, isHome bool) *page {
	file, err := b.ws.Read(src)
	if err != nil {
		b.why = fmt.Sprintf("the file cannot be read (%v)", err)
		b.warn(SiteMapPath, "%s is left out: %v", src, err)
		b.drafts[src] = true
		return nil
	}
	front, body := splitFront(file.Content)
	if isDraft(front) {
		b.why = "its frontmatter says draft: true"
		b.warn(SiteMapPath, "%s is left out: its frontmatter says draft: true", src)
		b.drafts[src] = true
		return nil
	}
	p := &page{src: src, body: body}
	switch {
	case isHome:
		p.url = ""
	case b.byURL[b.naturalURL(src)] == nil:
		p.url = b.naturalURL(src)
	case b.byURL[pageURL(src, false)] == nil:
		// The address of its folder is taken, such as by the home page.
		p.url = pageURL(src, false)
	default:
		b.why = fmt.Sprintf("%s is published at the same address", b.byURL[pageURL(src, false)].src)
		b.warn(SiteMapPath, "%s is left out: %s is published at the same address", src, b.byURL[pageURL(src, false)].src)
		b.drafts[src] = true
		return nil
	}
	doc := markdown.Parser().Parse(text.NewReader([]byte(body)))
	p.title = firstTitle(doc, []byte(body))
	p.titleEnd = leadingTitleEnd(doc, []byte(body))
	if p.title == "" {
		p.title = strings.TrimSuffix(path.Base(src), path.Ext(src))
	}
	b.collectFiles(src, doc, []byte(body))
	b.bySrc[src] = p
	b.byURL[p.url] = p
	return p
}

// naturalURL is where a page goes: index.md, or README.md when the site map
// has no index.md beside it, is the page of its folder.
func (b *builder) naturalURL(src string) string {
	name := path.Base(src)
	isIndex := strings.EqualFold(name, "index.md") ||
		strings.EqualFold(name, "readme.md") && !b.listed[path.Join(path.Dir(src), "index.md")]
	return pageURL(src, isIndex)
}

// noteUnlisted records the documents of the folder that the site map leaves
// out, so that a link to one says that it is not published.
func (b *builder) noteUnlisted() error {
	tree, err := b.ws.Tree()
	if err != nil {
		return err
	}
	var walk func([]*workspace.Node)
	walk = func(nodes []*workspace.Node) {
		for _, n := range nodes {
			if n.Dir {
				walk(n.Children)
			} else if b.bySrc[n.Path] == nil && strings.EqualFold(path.Ext(n.Name), ".md") {
				b.drafts[n.Path] = true
			}
		}
	}
	walk(tree.Children)
	return nil
}

// link sets previous and next between the published pages, in site map order.
func (b *builder) link() {
	var prev *page
	for _, p := range b.order {
		if p.generated {
			continue
		}
		if prev != nil {
			prev.next, p.prev = p, prev
		}
		prev = p
	}
}

// hugoPath is how Hugo's templates find a page.
func hugoPath(p *page) string {
	return "/" + p.content
}

// markdown parses as Hugo does, to find titles, pictures and diagrams.
var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// firstTitle returns the text of the first top-level heading, or "".
func firstTitle(doc ast.Node, source []byte) string {
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if h, ok := n.(*ast.Heading); ok && h.Level == 1 {
			return strings.TrimSpace(plainText(h, source))
		}
	}
	return ""
}

// leadingTitleEnd returns where the body's first block ends when it is a
// top-level heading, for themes that show the title themselves; else 0.
func leadingTitleEnd(doc ast.Node, source []byte) int {
	h, ok := doc.FirstChild().(*ast.Heading)
	if !ok || h.Level != 1 || h.Lines().Len() == 0 {
		return 0
	}
	end := h.Lines().At(h.Lines().Len() - 1).Stop
	lineEnd := func(i int) int {
		if n := bytes.IndexByte(source[i:], '\n'); n >= 0 {
			return i + n + 1
		}
		return len(source)
	}
	end = lineEnd(end - 1) // the rest of its last line, such as closing #s
	start := h.Lines().At(0).Start
	lineStart := bytes.LastIndexByte(source[:start], '\n') + 1
	if !bytes.HasPrefix(bytes.TrimLeft(source[lineStart:start], " "), []byte("#")) && end < len(source) {
		end = lineEnd(end) // a heading underlined with ===
	}
	return end
}

// plainText returns the text inside a node, without markup.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(source))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.CodeSpan:
			for g := t.FirstChild(); g != nil; g = g.NextSibling() {
				if s, ok := g.(*ast.Text); ok {
					b.Write(s.Segment.Value(source))
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// pictureTypes are the pictures a site can show, as in the app.
var pictureTypes = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true}

// diagramTypes are diagram files that a page can show as a picture (web/src/editor/files.js).
var diagramTypes = map[string]bool{".mmd": true, ".mermaid": true, ".puml": true, ".plantuml": true}

// collectFiles notes the pictures and diagram files a document shows or links
// to, so that only those go into the Hugo project. A linked SVG is left out:
// opened on its own, it is a document of the site, able to run scripts.
func (b *builder) collectFiles(src string, doc ast.Node, source []byte) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dest string
		isImage := false
		switch t := n.(type) {
		case *ast.Image:
			dest, isImage = string(t.Destination), true
		case *ast.Link:
			dest = string(t.Destination)
		case *ast.FencedCodeBlock:
			b.noteCodeDiagram(src, t, source)
			return ast.WalkSkipChildren, nil
		default:
			return ast.WalkContinue, nil
		}
		local := localPath(src, dest)
		ext := strings.ToLower(path.Ext(local))
		switch {
		case local == "":
		case isImage && diagramTypes[ext]:
			b.diagrams[local] = true
		case pictureTypes[ext] && (isImage || ext != ".svg"):
			b.pictures[local] = true
		}
		return ast.WalkContinue, nil
	})
}

// writeProject writes the Hugo project: configuration, theme, hooks, content,
// the pictures pages use, and the table that the link hooks look pages up in.
func (b *builder) writeProject(dir string) error {
	if err := os.CopyFS(dir, mustSub(projectFiles, "project")); err != nil {
		return err
	}
	if t := siteThemes[b.theme].hookType; t != "" {
		hooks := filepath.Join(dir, "layouts", t, "_markup")
		if err := os.CopyFS(hooks, mustSub(projectFiles, "project/layouts/_markup")); err != nil {
			return err
		}
	}
	if err := b.copyTheme(dir); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(dir, "hugo.json"), b.config()); err != nil {
		return err
	}
	for _, p := range b.order {
		if err := b.writePage(dir, p); err != nil {
			return err
		}
	}
	if root := siteThemes[b.theme].contentRoot; root != "" {
		// The pages are in a section; the site's own home page is not made.
		home := map[string]any{"title": b.siteTitle, "build": map[string]any{"render": "never"}, "sitemap": map[string]any{"disable": true}}
		head, err := json.MarshalIndent(home, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "content", "_index.md"), append(head, '\n'), 0o600); err != nil {
			return err
		}
	}
	if err := b.copyFiles(dir); err != nil {
		return err
	}
	if err := b.copyDrawings(dir); err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, "data", "verso.json"), b.table())
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// config is hugo.json. Hugo may run nothing and fetch nothing; the markdown
// dialect follows the app: no raw HTML, no typographer.
func (b *builder) config() map[string]any {
	none := []string{"none"}
	// A sitemap needs full addresses, so only with a base URL.
	kinds := []string{"taxonomy", "term", "rss"}
	if b.opts.BaseURL == "" {
		kinds = append(kinds, "sitemap")
	}
	// The theme's params, and where the footer's credit line points.
	params := maps.Clone(siteThemes[b.theme].params)
	params["versoURL"] = ProjectURL
	config := map[string]any{
		"baseURL":    cmp.Or(b.opts.BaseURL, "/"),
		"title":      b.siteTitle,
		"theme":      b.theme,
		"params":     params,
		"locale":     "en",
		"ignoreLogs": []string{"warning-goldmark-raw-html"}, // left out as in the app
		// Without a base URL, relative links work from any folder; with one,
		// Hugo's relative links would repeat its path, so links start with it.
		"relativeURLs":       b.opts.BaseURL == "",
		"disablePathToLower": true,
		"disableKinds":       kinds,
		"enableRobotsTXT":    false,
		"enableEmoji":        false,
		"markup": map[string]any{
			"goldmark": map[string]any{
				"renderer":   map[string]any{"unsafe": false},
				"extensions": map[string]any{"typographer": map[string]any{"disable": true}},
				"parser": map[string]any{
					"wrapStandAloneImageWithinParagraph": false,
					"attribute":                          map[string]any{"block": false, "title": false},
				},
			},
			"highlight": map[string]any{"codeFences": true, "noClasses": !siteThemes[b.theme].highlightClasses},
		},
		"security": map[string]any{
			"exec":  map[string]any{"allow": none, "osEnv": none},
			"funcs": map[string]any{"getenv": none},
			"http":  map[string]any{"methods": none, "urls": none},
		},
		"privacy": map[string]any{"disqus": map[string]any{"disable": true}, "googleAnalytics": map[string]any{"disable": true},
			"instagram": map[string]any{"disable": true}, "vimeo": map[string]any{"disable": true},
			"x": map[string]any{"disable": true}, "youtube": map[string]any{"disable": true}},
	}
	maps.Copy(config, siteThemes[b.theme].config)
	if siteThemes[b.theme].sass {
		// Hugo may run Dart Sass, and nothing else; its launcher needs PATH.
		config["security"].(map[string]any)["exec"] = map[string]any{
			"allow": []string{"^(dart-)?sass(-embedded)?$"}, "osEnv": []string{"(?i)^(PATH|PATHEXT|SYSTEMROOT)$"}}
	}
	if menus := siteThemes[b.theme].menus; menus != nil {
		config["menus"] = map[string]any{"main": menus}
	}
	return config
}

// writePage writes one content file: JSON frontmatter that verso makes, and
// the body with Hugo's shortcode markers made literal.
func (b *builder) writePage(dir string, p *page) error {
	name := p.content + "/_index.md"
	if p.content == "" {
		name = "_index.md"
	} else if !p.folder {
		name = p.content + ".md"
	}
	params := map[string]any{"source": p.src, "generated": p.generated}
	if p.prev != nil {
		params["prev"] = hugoPath(p.prev)
	}
	if p.next != nil {
		params["next"] = hugoPath(p.next)
	}
	pageParams := map[string]any{"verso": params}
	if p.generated {
		maps.Copy(pageParams, siteThemes[b.theme].section)
	}
	front := map[string]any{
		"title":  p.title,
		"weight": p.weight,
		"params": pageParams,
	}
	if p.generated {
		// A section groups pages in the menu; it has no page of its own.
		front["build"] = map[string]any{"render": "never"}
		front["sitemap"] = map[string]any{"disable": true}
	} else {
		front["url"] = "/" + p.url
	}
	if p.copyOf != nil {
		// The same text as the file's own page, which search engines are
		// sent to.
		front["sitemap"] = map[string]any{"disable": true}
		params["copyOf"] = hugoPath(p.copyOf)
		if b.opts.BaseURL != "" {
			pageParams["canonical"] = b.opts.BaseURL + p.copyOf.url // where themes such as Hextra read it
		}
	}
	body := p.body
	if siteThemes[b.theme].showsTitle {
		body = body[p.titleEnd:]
	}
	head, err := json.MarshalIndent(front, "", "  ")
	if err != nil {
		return err
	}
	file := filepath.Join(dir, "content", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, append(append(head, "\n\n"...), escapeShortcodes(body)...), 0o600)
}

// shortcodeMarks finds Hugo's shortcode markers: a whole shortcode, or an
// opening mark alone.
var shortcodeMarks = regexp.MustCompile(`(?s)\{\{<(.*?)>\}\}|\{\{%(.*?)%\}\}|\{\{[<%]`)

// escapeShortcodes makes Hugo show shortcode markers as written: a page may
// contain "{{<" as text, and must not be able to call Hugo's functions. A
// whole shortcode takes Hugo's escaped form; an opening mark alone gets a
// zero-width space, which Hugo does not read as a mark.
func escapeShortcodes(body string) string {
	return shortcodeMarks.ReplaceAllStringFunc(body, func(m string) string {
		switch {
		case len(m) == 3:
			return m[:2] + "\u200b" + m[2:]
		case m[2] == '<':
			return "{{</*" + m[3:len(m)-3] + "*/>}}"
		default:
			return "{{%/*" + m[3:len(m)-3] + "*/%}}"
		}
	})
}

// table is data/verso.json, which the link and picture hooks use to find
// pages by their path in the folder.
func (b *builder) table() map[string]any {
	pages := map[string]string{}
	urls := map[string]string{}
	for _, p := range b.order {
		if p.generated {
			continue
		}
		if p.copyOf == nil {
			// Links to a file go to its own page, not to a copy.
			pages[p.src] = hugoPath(p)
		}
		urls[strings.TrimSuffix(p.url, "/")] = hugoPath(p)
	}
	return map[string]any{"pages": pages, "urls": urls, "drafts": b.drafts}
}

// copyFiles puts the pictures and diagram files that pages use into Hugo's
// assets folder; Hugo publishes those its hooks ask for.
func (b *builder) copyFiles(dir string) error {
	if len(b.pictures) > maxPictures {
		return fmt.Errorf("the pages use more than %d pictures", maxPictures)
	}
	var total int64
	for _, name := range slices.Sorted(maps.Keys(b.pictures)) {
		n, err := b.copyPicture(dir, name)
		if err != nil {
			// The hook reports it where it is used.
			continue
		}
		if total += n; total > maxPictureBytes {
			return errors.New("the pictures of the pages are larger than 1 GiB in all")
		}
	}
	for _, name := range slices.Sorted(maps.Keys(b.diagrams)) {
		file, err := b.ws.Read(name)
		if err != nil {
			continue
		}
		if err := writeAsset(dir, name, []byte(file.Content)); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) copyPicture(dir, name string) (int64, error) {
	a, err := b.ws.Asset(name)
	if err != nil {
		return 0, err
	}
	defer a.Close()
	data, err := io.ReadAll(io.LimitReader(a, workspace.MaxAssetSize+1))
	if err != nil {
		return 0, err
	}
	return int64(len(data)), writeAsset(dir, name, data)
}

func writeAsset(dir, name string, data []byte) error {
	file := filepath.Join(dir, "assets", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}

func writeJSON(file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, data, 0o600)
}
