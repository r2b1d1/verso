package hugosite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/r2b1d1/verso/internal/hugo"
)

// ProjectURL is where verso lives; the footer of every site links to it.
const ProjectURL = "https://github.com/r2b1d1/verso"

// DefaultTheme is used when neither the site map nor the command names one.
const DefaultTheme = "book"

// Themes finds a downloaded theme: its folder and the checksum of its files.
// *hugo.Installer is one.
type Themes interface {
	FindTheme(name string) (dir, sum string, err error)
}

// siteTheme is how verso sets a supported theme up for its sites: every page in
// the menu, in the site map's order, with search, and nothing fetched while
// building or by the browser beyond the site itself.
type siteTheme struct {
	params     map[string]any   // the theme's params
	config     map[string]any   // more top-level settings of hugo.json
	menus      []map[string]any // the main menu
	section    map[string]any   // more params of a section, which has no page of its own
	showsTitle bool             // the theme shows the title above the page, so a heading that opens it is dropped
	// highlightClasses is set for a theme whose own CSS styles Hugo's highlight
	// classes, so that code keeps the theme's look; others get the colours in
	// the code itself.
	highlightClasses bool
	// contentRoot is the section the pages go in, for a theme that only makes
	// its menu from one, such as Lotus Docs' "docs"; "" for the top.
	contentRoot string
	sass        bool // its styles need Dart Sass, which Hugo may then run
	// hookType is a page type for which the theme has render hooks of its
	// own, which win over verso's unless verso's are copied there too.
	hookType string
	patches  []patch // made to the theme's files in each build
}

// patch changes text in some of the theme's files, as copied into a build:
// such as metadata that names the theme's author as the author of every
// page, or a call that the Hugo verso uses no longer has. Each file must hold
// the old text, so that a patch that no longer applies fails the build.
type patch struct {
	files    []string // in the theme
	old, new string
}

var siteThemes = map[string]siteTheme{
	"book": {params: map[string]any{
		"BookSection":       "*",
		"BookTheme":         "auto",
		"BookToC":           true,
		"BookSearch":        true,
		"BookComments":      false,
		"BookServiceWorker": false,
		"BookDateFormat":    "2006-01-02",
	}},
	"hextra": {
		params: map[string]any{
			// FlexSearch comes with the theme (see internal/hugo), not from a CDN.
			"search": map[string]any{"enable": true, "type": "flexsearch",
				"flexsearch": map[string]any{"js": "_verso/flexsearch.bundle.min.js"}},
			"icons":              map[string]any{"remote": map[string]any{"enable": false}},
			"page":               map[string]any{"contextMenu": map[string]any{"enable": false}, "displayPagination": true},
			"editURL":            map[string]any{"enable": false},
			"comments":           map[string]any{"enable": false},
			"theme":              map[string]any{"default": "system", "displayToggle": true},
			"displayUpdatedDate": false,
			// The title only: the logo would be Hextra's, or a picture of the
			// site's own that happens to have its address.
			"navbar": map[string]any{"displayTitle": true, "displayLogo": false},
		},
		// The search box, in the navigation bar.
		// A section has no page, so it stays open instead of being a link.
		section: map[string]any{"sidebar": map[string]any{"open": true}},
		menus:   []map[string]any{{"name": "Search", "weight": 1, "params": map[string]any{"type": "search"}}},
		// Every page, the home page included, is documentation with the sidebar.
		config:           map[string]any{"cascade": []map[string]any{{"type": "docs"}}},
		showsTitle:       true,
		highlightClasses: true,
	},
	"hudocs": {
		params: map[string]any{
			// Nothing that sends a page's address to an AI service, no versions to switch between.
			"docs_ai":          false,
			"docs_versions":    false,
			"docs_pagination":  true,
			"footer_copyright": "Built by [verso](" + ProjectURL + ")",
		},
		showsTitle:       true,
		highlightClasses: true,
		contentRoot:      "docs",
		sass:             true,
		patches:          hudocsPatches(),
	},
	"lotusdocs": {
		params: map[string]any{
			"docs": map[string]any{
				"pathName": "docs", "darkMode": true, "toc": true, "tocMobile": true, "scrollSpy": true,
				"breadcrumbs": true, "backToTop": true, "sidebarIcons": false, "titleIcon": false,
				"descriptions": false, "navDesc": false, "lastMod": false, "editPage": false,
				// Hugo highlights code, as for the other themes.
				"prism": false,
			},
			"flexsearch": map[string]any{"enabled": true},
			// Lotus Docs prints this, as markdown, in the footer of each page.
			"footer":   map[string]any{"copyright": "Built by [verso](" + ProjectURL + ")"},
			"feedback": map[string]any{"enabled": false},
			// None: the theme warns about each of them when there is no list.
			"social": map[string]any{},
		},
		showsTitle:  true,
		contentRoot: "docs",
		hookType:    "docs",
		sass:        true,
		patches:     lotusPatches(),
	},
}

// hudocsPatches reads the icon list that verso pins instead of fetching it,
// makes the sidebar's links relative so that the site works from any folder, and
// drops the "edited" date, which would be the build's.
func hudocsPatches() []patch {
	return []patch{
		{[]string{"layouts/_partials/icons-data.html"},
			"{{- $url := \"https://unpkg.com/meteor-icons@4/exports/icons.json\" -}}\n{{- with resources.GetRemote $url -}}",
			"{{- with resources.Get \"_verso/icons.json\" -}}"},
		{[]string{"layouts/_partials/sidebar.html"}, `href="{{ .Page.Permalink }}"`, `href="{{ .Page.RelPermalink }}"`},
		// A section has no page of its own, so its name opens and closes it
		// instead of being a link.
		{[]string{"layouts/_partials/sidebar.html"}, `  <a href="{{ .Page.RelPermalink }}" data-name="{{ $title }}"`,
			`  {{ if .Page.IsSection }}<label for="tree-{{ md5 .Page }}" data-name="{{ $title }}" class="tree-link has-icon{{ if $isSub }} subtree-link{{ end }} level-{{ $level }}-link">{{ $title }}</label>{{ else }}<a href="{{ .Page.RelPermalink }}" data-name="{{ $title }}"`},
		{[]string{"layouts/_partials/sidebar.html"}, "  </a>\n{{ end }}", "  </a>{{ end }}\n{{ end }}"},
		// The search files are named in a JSON block, which Hugo's relative links
		// leave alone: without an address, name them from the page, and not once
		// for the whole section.
		{[]string{"layouts/_partials/search.html"}, `{{- partialCached "search-config" (dict "docsContext" $docsContext "page" $) $cacheKey -}}`,
			`{{- partial "search-config" (dict "docsContext" $docsContext "page" $) -}}`},
		{[]string{"layouts/_partials/search-config.html"}, `{{- $page := .page -}}`,
			`{{- $page := .page -}}
{{- $relative := eq (string site.BaseURL) "/" -}}
{{- $depth := 0 -}}
{{- if ne $page.RelPermalink "/" }}{{ $depth = len (split (strings.Trim $page.RelPermalink "/") "/") }}{{ end -}}
{{- $up := strings.Repeat $depth "../" | default "./" -}}`},
		{[]string{"layouts/_partials/search-config.html"},
			`dict "indexUrl" $index.RelPermalink "flexsearchUrl" $flexSearch.RelPermalink "searchUrl" $searchJS.RelPermalink`,
			`dict "indexUrl" (cond $relative (printf "%s%s" $up (strings.TrimPrefix "/" $index.RelPermalink)) $index.RelPermalink) "flexsearchUrl" (cond $relative (printf "%s%s" $up (strings.TrimPrefix "/" $flexSearch.RelPermalink)) $flexSearch.RelPermalink) "searchUrl" (cond $relative (printf "%s%s" $up (strings.TrimPrefix "/" $searchJS.RelPermalink)) $searchJS.RelPermalink)`},
		// Dart Sass warns about the theme's Sass features on every build.
		{[]string{"layouts/_partials/styles.html"}, `| css.Sass |`, `| css.Sass (dict "silenceDeprecations" ` + sassQuiet + `) |`},
		// "/" is the root of the host, not of a site served below it.
		{[]string{"layouts/_partials/header.html"}, `href='{{ "/" | relLangURL }}'`, `href="{{ "" | relLangURL }}"`},
		// Its copy button is only added when the page has a clipboard API.
		{[]string{"layouts/_partials/scripts.html"}, "{{- $options := dict", `{{ partial "verso-clipboard.html" . }}{{- $options := dict`},
		{[]string{"layouts/_partials/footer.html"}, `<div class="footer-item">{{ i18n "edited" }}: {{ $lastmod }}</div>`, ""},
	}
}

// lotusPatches brings Lotus Docs up to the Hugo and Dart Sass that verso uses,
// and takes out the meta tags that name its author on every page.
func lotusPatches() []patch {
	docsHead := []string{"layouts/partials/docs/head.html"}
	heads := []string{"layouts/partials/head.html", "layouts/partials/docs/head.html"}
	patches := []patch{
		// Hugo 0.156 removed .Site.Data.
		{[]string{"layouts/index.html", "layouts/_default/baseof.html", "layouts/partials/landing/image_compare.html",
			"layouts/partials/landing/image_text.html", "layouts/partials/landing/feature_grid.html",
			"layouts/partials/landing/hero.html"}, ".Site.Data.landing", "hugo.Data.landing"},
		{[]string{"layouts/docs/baseof.html"}, ".IsNode", "(not .IsPage)"},
		// A section's page lists the pages in it, but leaves out its own text:
		// the home page's, for one.
		// Lotus Docs has a copy button only with Prism, which verso leaves off: Hugo
		// highlights code, as for the other themes. verso adds its own.
		{[]string{"layouts/docs/baseof.html"}, "</body>", `{{ partial "verso-copy.html" . }}</body>`},
		{[]string{"layouts/docs/list.html"}, `{{ define "main" }}`, `{{ define "main" }}<div class="content">{{ .Content }}</div>`},
		{[]string{"layouts/docs/baseof.html", "layouts/_default/baseof.html"}, "site.LanguageCode", "site.Language.Locale"},
		// Bootstrap 5 and the theme use Sass features that Dart Sass now
		// warns about on every build, hundreds of times.
		// The theme means to leave the source map out of production builds,
		// but its production settings are lost to a := in an if; the map
		// names the build's temporary folder.
		{heads, `dict "enableSourceMap" true`, `dict "enableSourceMap" false "silenceDeprecations" ` + sassQuiet},
		{heads, `dict "enableSourceMap" false "outputStyle" "compressed"`,
			`dict "enableSourceMap" false "outputStyle" "compressed" "silenceDeprecations" ` + sassQuiet},
	}
	for _, meta := range []string{
		`<meta name="keywords" content="Documentation, Hugo, Hugo Theme, Bootstrap" />`,
		`<meta name="author" content="Colin Wilson - Lotus Labs" />`,
		`<meta name="email" content="support@aigis.uk" />`,
		`<meta name="website" content="https://lotusdocs.dev" />`,
		`<meta name="Version" content="v0.1.0" />`,
	} {
		patches = append(patches, patch{docsHead, meta, ""})
	}
	return patches
}

const sassQuiet = `(slice "import" "global-builtin" "color-functions" "if-function")`

// NeedsSass reports whether sites with the theme need Dart Sass.
func NeedsSass(theme string) bool { return siteThemes[theme].sass }

// ThemeNames lists the themes a site can use.
func ThemeNames() []string {
	return slices.Sorted(func(yield func(string) bool) {
		for name := range siteThemes {
			if !yield(name) {
				return
			}
		}
	})
}

// checkTheme refuses a theme verso cannot build with.
func checkTheme(name string) error {
	if _, ok := siteThemes[name]; !ok {
		return fmt.Errorf("unknown theme %q: choose one of %s", name, strings.Join(ThemeNames(), ", "))
	}
	return nil
}

// copyTheme puts the downloaded theme into the project, and checks that the
// copy is the theme as it was installed.
func (b *builder) copyTheme(dir string) error {
	if b.opts.Themes == nil {
		return errors.New("no themes to build with")
	}
	src, sum, err := b.opts.Themes.FindTheme(b.theme)
	if err != nil {
		return fmt.Errorf("theme %s: %w", b.theme, err)
	}
	dst := filepath.Join(dir, "themes", b.theme)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if err := os.CopyFS(dst, os.DirFS(src)); err != nil {
		return fmt.Errorf("theme %s: %w", b.theme, err)
	}
	copied, err := hugo.TreeChecksum(dst)
	if err != nil {
		return err
	}
	if copied != sum {
		return fmt.Errorf("theme %s: %w", b.theme, hugo.ErrChanged)
	}
	// The modules it imports go where Hugo finds them by import path.
	modules := filepath.Join(dst, hugo.ModuleFolder)
	entries, err := os.ReadDir(modules)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, e := range entries {
		if err := os.Rename(filepath.Join(modules, e.Name()), filepath.Join(dir, "themes", e.Name())); err != nil {
			return fmt.Errorf("theme %s: %w", b.theme, err)
		}
	}
	for _, p := range siteThemes[b.theme].patches {
		for _, file := range p.files {
			if err := applyPatch(filepath.Join(dst, filepath.FromSlash(file)), p.old, p.new); err != nil {
				return fmt.Errorf("theme %s: %w", b.theme, err)
			}
		}
	}
	return nil
}

// applyPatch replaces every old with new in a file.
func applyPatch(file, old, new string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if !strings.Contains(string(data), old) {
		return fmt.Errorf("%s no longer holds %q", filepath.Base(file), old)
	}
	return os.WriteFile(file, []byte(strings.ReplaceAll(string(data), old, new)), 0o600)
}
