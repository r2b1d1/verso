package hugosite

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/r2b1d1/verso/internal/hugo"
	"github.com/r2b1d1/verso/internal/workspace"
	"github.com/yuin/goldmark/text"
)

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(file), 0o755)
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// themesDir is a downloaded theme, as hugo.Installer finds it.
type themesDir struct{ dir, sum string }

func (d themesDir) FindTheme(name string) (string, string, error) { return d.dir, d.sum, nil }

func fakeThemes(t *testing.T) themesDir {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"layouts/baseof.html": "<html>", "theme.toml": "name = 'x'"}
	// The files the themes' patches change, holding what they change.
	for _, theme := range siteThemes {
		for _, p := range theme.patches {
			for _, file := range p.files {
				files[file] += p.old + "\n"
			}
		}
	}
	write(t, dir, files)
	sum, err := hugo.TreeChecksum(dir)
	if err != nil {
		t.Fatal(err)
	}
	return themesDir{dir, sum}
}

func project(t *testing.T, files map[string]string) (*builder, string, *bytes.Buffer) {
	t.Helper()
	src := t.TempDir()
	write(t, src, files)
	ws, err := workspace.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	m, err := ReadSiteMap(ws)
	if err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer
	b := newBuilder(ws, m, Options{Warn: &warn, Themes: fakeThemes(t)})
	if err := b.collect(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := b.writeProject(dir); err != nil {
		t.Fatal(err)
	}
	return b, dir, &warn
}

func frontOf(t *testing.T, dir, name string) (map[string]any, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "content", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	head, body, _ := strings.Cut(string(data), "\n}\n")
	var front map[string]any
	if err := json.Unmarshal([]byte(head+"\n}"), &front); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return front, strings.TrimPrefix(body, "\n")
}

const siteMap = `title: Test
pages:
  - README.md
  - section: The guide
    pages:
      - guide/index.md
      - guide/README.md
      - guide/setup.md
  - notes/draft.md
  - notes/fr.lang.md
  - missing.md
  - section: Empty in the end
    pages:
      - notes/draft2.md
  - Zeta/Odd name/page.md
  - link-to-svg.md
`

func TestProject(t *testing.T) {
	b, dir, warn := project(t, map[string]string{
		"site/site.yml":         siteMap,
		"README.md":             "# Home\n\nSee [setup](guide/setup.md) and [unlisted](unlisted.md).\n",
		"guide/index.md":        "---\ntitle: x\n---\n# The guide\n",
		"guide/README.md":       "# Readme\n",
		"guide/setup.md":        "# Setup\n\n![logo](../img/logo.png) ![flow](flow.mmd)\n\n`{{< shortcode >}}` {{% x %}}\n",
		"guide/flow.mmd":        "graph TD; A-->B",
		"img/logo.png":          "\x89PNG",
		"img/unused.png":        "\x89PNG",
		"notes/draft.md":        "---\ndraft: true\n---\n# Draft\n",
		"notes/draft2.md":       "---\ndraft: true\n---\n# Draft\n",
		"notes/fr.lang.md":      "no title",
		"Zeta/Odd name/page.md": "# Deep",
		"unlisted.md":           "# Not in the map",
		"link-to-svg.md":        "[s](img/x.svg)",
	})
	for _, want := range []string{"notes/draft.md is left out: its frontmatter says draft: true", "missing.md is left out", "notes/draft2.md is left out"} {
		if !strings.Contains(warn.String(), want) {
			t.Errorf("no warning %q in %s", want, warn)
		}
	}
	if b.siteTitle != "Test" {
		t.Errorf("title %q", b.siteTitle)
	}
	cases := []struct{ file, title, url, source string }{
		{"_index.md", "Home", "/", "README.md"},
		{"d1/_index.md", "The guide", "", ""},
		{"d1/p1.md", "The guide", "/guide/", "guide/index.md"},
		{"d1/p2.md", "Readme", "/guide/README/", "guide/README.md"},
		{"d1/p3.md", "Setup", "/guide/setup/", "guide/setup.md"},
		{"p3.md", "fr.lang", "/notes/fr.lang/", "notes/fr.lang.md"},
		{"p6.md", "Deep", "/Zeta/Odd name/page/", "Zeta/Odd name/page.md"},
		{"p7.md", "link-to-svg", "/link-to-svg/", "link-to-svg.md"},
	}
	for _, c := range cases {
		front, _ := frontOf(t, dir, c.file)
		params := front["params"].(map[string]any)["verso"].(map[string]any)
		url, _ := front["url"].(string)
		if front["title"] != c.title || url != c.url || params["source"] != c.source {
			t.Errorf("%s: %v", c.file, front)
		}
	}
	// A section whose pages were all left out disappears.
	if _, err := os.Stat(filepath.Join(dir, "content", "d5")); err == nil {
		t.Error("empty section written")
	}
	_, body := frontOf(t, dir, "d1/p3.md")
	if !strings.Contains(body, "`{{</* shortcode */>}}` {{%/* x */%}}") {
		t.Errorf("shortcodes not escaped: %q", body)
	}
	// Only used pictures are copied.
	for _, name := range []string{"assets/img/logo.png", "assets/guide/flow.mmd"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	for _, name := range []string{"assets/img/unused.png", "assets/img/x.svg"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("copied %s", name)
		}
	}
	data, _ := os.ReadFile(filepath.Join(dir, "data", "verso.json"))
	var table struct {
		Pages, URLs map[string]string
		Drafts      map[string]bool
	}
	json.Unmarshal(data, &table)
	if table.Pages["guide/setup.md"] != "/d1/p3" || table.URLs["guide"] != "/d1/p1" || !table.Drafts["notes/draft.md"] ||
		!table.Drafts["unlisted.md"] || len(table.Pages) != 7 {
		t.Errorf("table %s", data)
	}
	// Previous and next follow the site map and skip sections.
	if p := b.bySrc["guide/index.md"]; p.prev.src != "README.md" || p.next.src != "guide/README.md" {
		t.Errorf("prev %v next %v", p.prev.src, p.next.src)
	}
	if p := b.bySrc["notes/fr.lang.md"]; p.prev.src != "guide/setup.md" || p.next.src != "Zeta/Odd name/page.md" {
		t.Errorf("prev %v next %v", p.prev.src, p.next.src)
	}
	if _, err := os.Stat(filepath.Join(dir, "layouts", "_markup", "render-link.html")); err != nil {
		t.Error("hooks not copied")
	}
	if _, err := os.Stat(filepath.Join(dir, "themes", "book", "layouts", "baseof.html")); err != nil {
		t.Error("theme not copied")
	}
	data, _ = os.ReadFile(filepath.Join(dir, "hugo.json"))
	if !strings.Contains(string(data), `"theme": "book"`) || !strings.Contains(string(data), `"BookSection": "*"`) {
		t.Errorf("config %s", data)
	}
}

func TestHomeTakesTheTopAddress(t *testing.T) {
	b, _, warn := project(t, map[string]string{
		"site/site.yml": "pages: [intro.md, README.md, a/README.md, a/index.md]\n",
		"intro.md":      "# Intro",
		"README.md":     "# Readme",
		"a/README.md":   "# A readme",
		"a/index.md":    "# A index",
	})
	want := map[string]string{"intro.md": "", "README.md": "README/", "a/README.md": "a/README/", "a/index.md": "a/"}
	for src, url := range want {
		if p := b.bySrc[src]; p == nil || p.url != url {
			t.Errorf("%s: %+v", src, p)
		}
	}
	if warn.Len() > 0 {
		t.Errorf("warnings: %s", warn)
	}
}

func TestEscapeShortcodes(t *testing.T) {
	cases := map[string]string{
		"a {{< x >}} b":         "a {{</* x */>}} b",
		"{{% p \"y\" %}}":       "{{%/* p \"y\" */%}}",
		"lone {{< here. {{% x":  "lone {{\u200b< here. {{\u200b% x",
		"{{<\nmulti\n>}}":       "{{</*\nmulti\n*/>}}",
		"plain {{ x }} and >}}": "plain {{ x }} and >}}",
	}
	for in, want := range cases {
		if got := escapeShortcodes(in); got != want {
			t.Errorf("escapeShortcodes(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrepareOut(t *testing.T) {
	src := t.TempDir()
	write(t, src, map[string]string{"notes/a.md": "# A", "site/public/old.html": "x", "theirs/keep.txt": "keep"})
	os.WriteFile(filepath.Join(src, "site", "public", marker), nil, 0o644)

	// Inside the project: new, or made by verso (replaced).
	for _, out := range []string{filepath.Join(src, "docs"), filepath.Join(src, "site", "public")} {
		root, err := prepareOut(src, out)
		if err != nil {
			t.Fatalf("%s: %v", out, err)
		}
		root.Close()
	}
	if _, err := os.Stat(filepath.Join(src, "site", "public", "old.html")); err == nil {
		t.Error("an earlier build was not replaced")
	}
	// Refused: the project, a folder around it, a folder of the user's own, the
	// site map's folder and the diagram pictures, even when empty.
	os.MkdirAll(filepath.Join(src, "site", "diagrams"), 0o755)
	for _, out := range []string{src, filepath.Dir(src), filepath.Join(src, "theirs"), filepath.Join(src, "notes"),
		filepath.Join(src, "site"), filepath.Join(src, "site", "diagrams"), filepath.Join(src, "site", "diagrams", "x")} {
		if root, err := prepareOut(src, out); err == nil {
			root.Close()
			t.Errorf("accepted %s", out)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(src, "theirs", "keep.txt")); string(data) != "keep" {
		t.Error("touched a folder of the user's own")
	}
}

func TestThemeCopyIsChecked(t *testing.T) {
	src := t.TempDir()
	write(t, src, map[string]string{"site/site.yml": "pages: [a.md]", "a.md": "# A"})
	ws, _ := workspace.Open(src)
	defer ws.Close()
	m, _ := ReadSiteMap(ws)
	themes := fakeThemes(t)
	themes.sum = strings.Repeat("0", 64) // the theme changed since FindTheme
	b := newBuilder(ws, m, Options{Themes: themes})
	if err := b.collect(); err != nil {
		t.Fatal(err)
	}
	if err := b.writeProject(t.TempDir()); !errors.Is(err, hugo.ErrChanged) {
		t.Errorf("writeProject = %v", err)
	}
}

func TestThemeNames(t *testing.T) {
	for _, name := range ThemeNames() {
		if !slices.Contains(hugo.ThemeNames(), name) {
			t.Errorf("%s has settings but no pinned download", name)
		}
	}
	if _, err := ParseSiteMap([]byte("theme: other\npages: [a.md]")); err == nil || !strings.Contains(err.Error(), "unknown theme") {
		t.Errorf("unknown theme: %v", err)
	}
	if m, err := ParseSiteMap([]byte("theme: book\npages: [a.md]")); err != nil || m.Theme != "book" {
		t.Errorf("book: %v", err)
	}
}

func TestLeadingTitleEnd(t *testing.T) {
	cases := map[string]string{
		"# Title\n\nText\n":       "\nText\n",
		"# Title ##\nText":        "Text",
		"Title\n=====\n\nText\n":  "\nText\n",
		"# Title":                 "",
		"Intro\n\n# Title\n":      "Intro\n\n# Title\n",
		"## Not top level\nText":  "## Not top level\nText",
		"#\nText":                 "#\nText",
		"   # Indented\nText":     "Text",
		"# A *rich* title\n\nB\n": "\nB\n",
	}
	for body, want := range cases {
		doc := markdown.Parser().Parse(text.NewReader([]byte(body)))
		if got := body[leadingTitleEnd(doc, []byte(body)):]; got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
}

func TestHextraSettings(t *testing.T) {
	files := map[string]string{
		"site/site.yml": "theme: hextra\npages:\n  - README.md\n  - section: Guide\n    pages: [a.md]\n",
		"README.md":     "# Home\n\nWelcome\n",
		"a.md":          "Intro first\n\n# A\n",
	}
	b, dir, _ := project(t, files)
	config := b.config()
	if config["cascade"] == nil || config["menus"] == nil {
		t.Errorf("config: %v", config)
	}
	params := config["params"].(map[string]any)
	if params["search"].(map[string]any)["flexsearch"].(map[string]any)["js"] != "_verso/flexsearch.bundle.min.js" {
		t.Errorf("search: %v", params["search"])
	}
	// Hextra shows the title, so the heading that opens a page goes; a later one stays.
	if front, body := frontOf(t, dir, "_index.md"); front["title"] != "Home" || strings.Contains(body, "# Home") || !strings.Contains(body, "Welcome") {
		t.Errorf("home: %v %q", front, body)
	}
	if _, body := frontOf(t, dir, "d1/p1.md"); !strings.Contains(body, "# A") {
		t.Errorf("a: %q", body)
	}
	if front, _ := frontOf(t, dir, "d1/_index.md"); front["params"].(map[string]any)["sidebar"] == nil {
		t.Errorf("section: %v", front)
	}

	// Book keeps the heading and has no such settings.
	files["site/site.yml"] = "pages:\n  - README.md\n  - section: Guide\n    pages: [a.md]\n"
	b, dir, _ = project(t, files)
	if config := b.config(); config["cascade"] != nil || config["menus"] != nil {
		t.Errorf("book config: %v", config)
	}
	if _, body := frontOf(t, dir, "_index.md"); !strings.Contains(body, "# Home") {
		t.Errorf("book home: %q", body)
	}
	if front, _ := frontOf(t, dir, "d1/_index.md"); front["params"].(map[string]any)["sidebar"] != nil {
		t.Errorf("book section: %v", front)
	}
}

func TestLotusSettings(t *testing.T) {
	files := map[string]string{
		"site/site.yml": "theme: lotusdocs\npages:\n  - README.md\n  - section: Guide\n    pages: [a.md]\n",
		"README.md":     "# Home\n\nWelcome\n",
		"a.md":          "# A\n\nText\n",
	}
	b, dir, _ := project(t, files)
	// Lotus builds its sidebar from the docs section only.
	if front, body := frontOf(t, dir, "docs/_index.md"); front["title"] != "Home" || front["url"] != "/" || strings.Contains(body, "# Home") {
		t.Errorf("home: %v %q", front, body)
	}
	if front, _ := frontOf(t, dir, "_index.md"); front["build"] == nil {
		t.Errorf("root: %v", front)
	}
	if _, err := os.Stat(filepath.Join(dir, "content", "docs", "d1", "p1.md")); err != nil {
		t.Error(err)
	}
	// Only Dart Sass may run, and it sees only the PATH.
	exec := b.config()["security"].(map[string]any)["exec"].(map[string]any)
	if allow := exec["allow"].([]string); len(allow) != 1 || !strings.Contains(allow[0], "sass") {
		t.Errorf("exec: %v", exec)
	}
	if !NeedsSass("lotusdocs") || NeedsSass("book") || NeedsSass("hextra") {
		t.Error("NeedsSass")
	}

	// The theme's modules move next to it, the meta tags naming its author go,
	// and a patch that no longer applies fails the build.
	theme := t.TempDir()
	themeFiles := map[string]string{"_modules/github.com/twbs/bootstrap/scss/a.scss": "a{}"}
	for _, p := range siteThemes["lotusdocs"].patches {
		for _, file := range p.files {
			themeFiles[file] += "<title>x</title>\n    " + p.old + "\n"
		}
	}
	write(t, theme, themeFiles)
	sum, err := hugo.TreeChecksum(theme)
	if err != nil {
		t.Fatal(err)
	}
	b.opts.Themes = themesDir{theme, sum}
	out := t.TempDir()
	if err := b.copyTheme(out); err != nil {
		t.Fatal(err)
	}
	head, _ := os.ReadFile(filepath.Join(out, "themes", "lotusdocs", "layouts", "partials", "docs", "head.html"))
	if strings.Contains(string(head), "Colin") || !strings.Contains(string(head), "<title>") {
		t.Errorf("head: %q", head)
	}
	if index, _ := os.ReadFile(filepath.Join(out, "themes", "lotusdocs", "layouts", "index.html")); !strings.Contains(string(index), "hugo.Data.landing") {
		t.Errorf("index: %q", index)
	}
	// verso's render hooks win over the theme's own for its docs pages.
	if _, err := os.Stat(filepath.Join(dir, "layouts", "docs", "_markup", "render-link.html")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(out, "themes", "github.com", "twbs", "bootstrap", "scss", "a.scss")); err != nil {
		t.Error(err)
	}
	// The installed theme is left as it was.
	if again, _ := hugo.TreeChecksum(theme); again != sum {
		t.Error("changed the installed theme")
	}
	write(t, theme, map[string]string{"layouts/docs/list.html": "changed upstream"})
	sum, _ = hugo.TreeChecksum(theme)
	b.opts.Themes = themesDir{theme, sum}
	if err := b.copyTheme(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no longer holds") {
		t.Errorf("stale patch: %v", err)
	}
}

// Both packages must agree on which themes need Dart Sass.
func TestNeedsSassAgrees(t *testing.T) {
	in := hugo.New(t.TempDir())
	for _, name := range ThemeNames() {
		if NeedsSass(name) != in.NeedsSass(name) {
			t.Errorf("%s: %v vs %v", name, NeedsSass(name), in.NeedsSass(name))
		}
	}
}

func TestPageInSeveralSections(t *testing.T) {
	b, dir, warn := project(t, map[string]string{
		"site/site.yml": `pages:
  - README.md
  - guide/setup.md
  - section: Getting started
    pages:
      - guide/setup.md
      - section: "Deep / inner!"
        pages:
          - guide/setup.md
          - README.md
          - draft.md
  - section: "Getting  started"
    pages:
      - guide/setup.md
  - draft.md
  - getting-started/guide/setup.md
`,
		"README.md":                      "# Home\n[setup](guide/setup.md)",
		"guide/setup.md":                 "# Setup\n",
		"draft.md":                       "---\ndraft: true\n---\n# Draft",
		"getting-started/guide/setup.md": "# Taken",
	})
	var got []string
	for _, p := range b.order {
		if !p.generated {
			got = append(got, p.url)
		}
	}
	// A listed file keeps its own address over a copy, even when listed later.
	want := []string{"", "guide/setup/", "getting-started/guide/setup-2/", "getting-started/deep-inner/guide/setup/", "getting-started/deep-inner/", "getting-started/guide/setup-3/", "getting-started/guide/setup/"}
	if !slices.Equal(got, want) {
		t.Errorf("addresses %q, want %q", got, want)
	}
	// The file's own page is the first listing; links go there.
	if b.bySrc["guide/setup.md"].url != "guide/setup/" || b.bySrc["guide/setup.md"].copyOf != nil {
		t.Errorf("own page %+v", b.bySrc["guide/setup.md"])
	}
	if got := strings.Count(warn.String(), "draft.md is left out"); got != 1 {
		t.Errorf("draft warned %d times: %s", got, warn)
	}
	copyPage := b.order[3]
	front, body := frontOf(t, dir, copyPage.content+".md")
	params := front["params"].(map[string]any)["verso"].(map[string]any)
	if front["url"] != "/getting-started/guide/setup-2/" || params["copyOf"] != hugoPath(b.bySrc["guide/setup.md"]) || body != "# Setup\n" {
		t.Errorf("copy %v %q", front, body)
	}
	if sm, _ := front["sitemap"].(map[string]any); sm["disable"] != true {
		t.Errorf("copy in the sitemap: %v", front)
	}
	if pages := b.table()["pages"].(map[string]string); pages["guide/setup.md"] != hugoPath(b.bySrc["guide/setup.md"]) {
		t.Errorf("links go to %q", pages["guide/setup.md"])
	}
}

func TestDrafts(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"a.md":         "---\ntitle: A\ndraft: true\n---\n# A",
		"b.md":         "+++\ndraft = true\n+++\n# B",
		"c/d.md":       "\xef\xbb\xbf---\r\ndraft: true\r\n---\r\n# D",
		"e.md":         "---\ndraft: false\n---\n# E",
		"f.md":         "# F\n\ndraft: true\n",
		"flow.mmd":     "---\ndraft: true\n---\ngraph TD; A-->B",
		".hidden/g.md": "---\ndraft: true\n---\n",
	})
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	got, err := Drafts(ws)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"a.md", "b.md", "c/d.md"}; !slices.Equal(got, want) {
		t.Errorf("drafts %q, want %q", got, want)
	}
}

// Every theme says that verso built the site, with a link to the project.
func TestFooterCredit(t *testing.T) {
	for _, theme := range ThemeNames() {
		b, dir, _ := project(t, map[string]string{
			"site/site.yml": "theme: " + theme + "\npages:\n  - README.md\n",
			"README.md":     "# Home\n",
		})
		params := b.config()["params"].(map[string]any)
		if params["versoURL"] != ProjectURL {
			t.Errorf("%s: versoURL %v", theme, params["versoURL"])
		}
		// Book and Hextra show the shared partial in a footer hook of their own.
		hook := map[string]string{"book": "docs/inject/footer.html", "hextra": "custom/footer.html"}[theme]
		if hook != "" {
			data, err := os.ReadFile(filepath.Join(dir, "layouts", "_partials", filepath.FromSlash(hook)))
			if err != nil || !strings.Contains(string(data), "verso-credit.html") {
				t.Errorf("%s: hook %s: %q %v", theme, hook, data, err)
			}
		}
		credit, err := os.ReadFile(filepath.Join(dir, "layouts", "_partials", "verso-credit.html"))
		if err != nil || !strings.Contains(string(credit), "Built by") || !strings.Contains(string(credit), "site.Params.versoURL") {
			t.Errorf("%s: credit %q %v", theme, credit, err)
		}
		// Lotus Docs and Hudocs print a setting of their own.
		want := "Built by [verso](" + ProjectURL + ")"
		if theme == "lotusdocs" {
			if got := params["footer"].(map[string]any)["copyright"]; got != want {
				t.Errorf("lotusdocs: copyright %v", got)
			}
		}
		if theme == "hudocs" && params["footer_copyright"] != want {
			t.Errorf("hudocs: copyright %v", params["footer_copyright"])
		}
	}
}

func TestHudocsSettings(t *testing.T) {
	b, dir, _ := project(t, map[string]string{
		"site/site.yml": "theme: hudocs\npages:\n  - README.md\n  - section: Guide\n    pages: [a.md]\n",
		"README.md":     "# Home\n",
		"a.md":          "# A\n",
	})
	params := b.config()["params"].(map[string]any)
	// Nothing that sends a page's address to an AI service, and one version of the docs.
	if params["docs_ai"] != false || params["docs_versions"] != false {
		t.Errorf("params: %v", params)
	}
	if !NeedsSass("hudocs") {
		t.Error("NeedsSass")
	}
	// Its pages are in its docs section; the site's own home page is not made.
	if _, err := os.Stat(filepath.Join(dir, "content", "docs", "_index.md")); err != nil {
		t.Error(err)
	}

	// Each patch applies to the files it names, and the icon list is read from the theme.
	theme := t.TempDir()
	themeFiles := map[string]string{}
	for _, p := range siteThemes["hudocs"].patches {
		for _, file := range p.files {
			themeFiles[file] += "<x>\n" + p.old + "\n"
		}
	}
	write(t, theme, themeFiles)
	sum, err := hugo.TreeChecksum(theme)
	if err != nil {
		t.Fatal(err)
	}
	b.opts.Themes = themesDir{theme, sum}
	out := t.TempDir()
	if err := b.copyTheme(out); err != nil {
		t.Fatal(err)
	}
	read := func(file string) string {
		data, err := os.ReadFile(filepath.Join(out, "themes", "hudocs", filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if icons := read("layouts/_partials/icons-data.html"); strings.Contains(icons, "unpkg") || !strings.Contains(icons, `resources.Get "_verso/icons.json"`) {
		t.Errorf("icons: %q", icons)
	}
	if bar := read("layouts/_partials/sidebar.html"); strings.Contains(bar, "{{ .Page.Permalink }}") || !strings.Contains(bar, "label for=") {
		t.Errorf("sidebar: %q", bar)
	}
	if search := read("layouts/_partials/search.html"); strings.Contains(search, "partialCached") {
		t.Errorf("search: %q", search)
	}
	if header := read("layouts/_partials/header.html"); !strings.Contains(header, `href="{{ "" | relLangURL }}"`) {
		t.Errorf("header: %q", header)
	}
	if footer := read("layouts/_partials/footer.html"); strings.Contains(footer, "edited") {
		t.Errorf("footer: %q", footer)
	}
	// A patch that no longer applies fails the build.
	write(t, theme, map[string]string{"layouts/_partials/styles.html": "changed upstream"})
	sum, _ = hugo.TreeChecksum(theme)
	b.opts.Themes = themesDir{theme, sum}
	if err := b.copyTheme(t.TempDir()); err == nil || !strings.Contains(err.Error(), "no longer holds") {
		t.Errorf("stale patch: %v", err)
	}
}

// Every theme has a copy button on code blocks: Hextra and Hudocs bring their own, and verso adds one for
// Book and Lotus Docs.
func TestCopyButton(t *testing.T) {
	_, dir, _ := project(t, map[string]string{
		"site/site.yml": "pages:\n  - README.md\n",
		"README.md":     "# Home\n",
	})
	script, err := os.ReadFile(filepath.Join(dir, "layouts", "_partials", "verso-copy.html"))
	if err != nil || !strings.Contains(string(script), "navigator.clipboard") || !strings.Contains(string(script), "Copy code") {
		t.Fatalf("copy partial: %v", err)
	}
	hook, err := os.ReadFile(filepath.Join(dir, "layouts", "_partials", "docs", "inject", "footer.html"))
	if err != nil || !strings.Contains(string(hook), "verso-copy.html") {
		t.Errorf("book hook: %q %v", hook, err)
	}
	found := false
	for _, p := range siteThemes["lotusdocs"].patches {
		found = found || strings.Contains(p.new, "verso-copy.html")
	}
	if !found {
		t.Error("no Lotus Docs patch adds the copy button")
	}
}

// Hextra and Hudocs style Hugo's highlight classes with their own CSS, so their
// code keeps the theme's look; Book and Lotus Docs have none, and get the colours in the code.
func TestHighlightClasses(t *testing.T) {
	want := map[string]bool{"book": true, "hextra": false, "hudocs": false, "lotusdocs": true} // noClasses
	for _, theme := range ThemeNames() {
		b, _, _ := project(t, map[string]string{
			"site/site.yml": "theme: " + theme + "\npages:\n  - README.md\n",
			"README.md":     "# Home\n",
		})
		highlight := b.config()["markup"].(map[string]any)["highlight"].(map[string]any)
		if got, ok := want[theme]; !ok || highlight["noClasses"] != got {
			t.Errorf("%s: noClasses %v, want %v", theme, highlight["noClasses"], got)
		}
	}
}

// Hextra and Hudocs copy with the clipboard API, which a page that is not
// secure lacks; both get a stand-in before their scripts run.
func TestClipboardStandIn(t *testing.T) {
	_, dir, _ := project(t, map[string]string{
		"site/site.yml": "pages:\n  - README.md\n",
		"README.md":     "# Home\n",
	})
	partials := filepath.Join(dir, "layouts", "_partials")
	script, err := os.ReadFile(filepath.Join(partials, "verso-clipboard.html"))
	if err != nil || !strings.Contains(string(script), "execCommand") || !strings.Contains(string(script), "if (navigator.clipboard) return") {
		t.Fatalf("stand-in: %v", err)
	}
	hook, err := os.ReadFile(filepath.Join(partials, "custom", "footer.html"))
	if err != nil || !strings.Contains(string(hook), "verso-clipboard.html") {
		t.Errorf("hextra hook: %q %v", hook, err)
	}
	found := false
	for _, p := range siteThemes["hudocs"].patches {
		found = found || strings.Contains(p.new, "verso-clipboard.html")
	}
	if !found {
		t.Error("no Hudocs patch adds the stand-in")
	}
}

// A home page that cannot be published says why, even when nothing was
// warned about before (the diagrams are listed from a silent read).
func TestHomePageErrorSaysWhy(t *testing.T) {
	src := t.TempDir()
	write(t, src, map[string]string{"site/site.yml": "pages:\n  - gone.md\n"})
	ws, err := workspace.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	m, err := ReadSiteMap(ws)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Drawings(ws, m)
	if err == nil || !strings.Contains(err.Error(), "gone.md") || !strings.Contains(err.Error(), "cannot be read") || strings.Contains(err.Error(), "see above") {
		t.Errorf("error: %v", err)
	}
}

// A folder made by a build of the old name, mdtap, is still replaced.
func TestOldBuildMarker(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "site")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, ".mdtap-site"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "index.html"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !madeByBuild(out) {
		t.Error("an old build's folder is refused")
	}
	if madeByBuild(dir) {
		t.Error("a folder without a marker is accepted")
	}
}

func TestTitleBesidePicture(t *testing.T) {
	b, _, _ := project(t, map[string]string{
		"site/site.yml": "pages:\n  - README.md\n",
		"README.md":     "# <img src=\"logo.svg\" alt=\"\"> Home\n",
	})
	if got := b.bySrc["README.md"].title; got != "Home" {
		t.Errorf("title %q", got)
	}
}
