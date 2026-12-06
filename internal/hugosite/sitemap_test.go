package hugosite

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/r2b1d1/mdtap/internal/workspace"
)

func TestParseSiteMap(t *testing.T) {
	m, err := ParseSiteMap([]byte(`title: Notes
base_url: https://me.github.io/notes
out: docs/
pages:
  - README.md
  - section: Guide
    pages:
      - guide/setup.md
      - section: Deeper
        pages: [guide/deep/x.md]
`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "Notes" || m.BaseURL != "https://me.github.io/notes/" || m.Out != "docs" || len(m.Pages) != 2 ||
		m.Pages[1].Section != "Guide" || m.Pages[1].Pages[1].Pages[0].Page != "guide/deep/x.md" {
		t.Errorf("%+v", m)
	}
	if m, _ := ParseSiteMap([]byte("pages: [a.md]")); m.Out != "site/public" {
		t.Errorf("default out %q", m.Out)
	}

	deep := "pages:\n  - a.md\n"
	indent := "  "
	for range maxDepth + 1 {
		deep += indent + "- section: s\n" + indent + "  pages:\n"
		indent += "    "
	}
	deep += indent + "- b.md\n"

	bad := map[string]string{
		"":                                     "empty",
		"pages: []":                            "no pages",
		"title: x":                             "no pages",
		"pages: [a.md]\nextra: 1":              "extra",
		"pages: [a.txt]":                       "not a markdown file",
		"pages: [../a.md]":                     "not a markdown file",
		"pages: [/a.md]":                       "not a markdown file",
		"pages: [.mdtap/a.md]":                 "not a markdown file",
		"pages: [b/../a.md]":                   "not a markdown file",
		`pages: ['a\b.md']`:                    "not a markdown file",
		"pages: [{section: S, pages: [a.md]}]": "home page",
		"pages: [a.md, {section: '', pages: [b.md]}]":       "needs a name",
		"pages: [a.md, {section: S}]":                       "no pages",
		"pages: [a.md, {section: S, pages: [b.md], x: 1}]":  "x",
		"pages: [a.md, [b.md]]":                             "an entry is a file path",
		"base_url: ftp://x\npages: [a.md]":                  "base URL",
		"out: ../x\npages: [a.md]":                          "out",
		"out: .\npages: [a.md]":                             "out",
		"out: .mdtap\npages: [a.md]":                        "out",
		"out: /tmp/x\npages: [a.md]":                        "out",
		"out: site/public\npages: [a.md, site/public/b.md]": "inside the output folder",
		"out: site\npages: [a.md]":                          "holds the site map",
		"out: site/diagrams\npages: [a.md]":                 "holds the site map",
		"out: site/diagrams/x\npages: [a.md]":               "holds the site map",
		deep:                                                "nested",
	}
	for in, want := range bad {
		_, err := ParseSiteMap([]byte(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseSiteMap(%q) = %v, want %q", in, err, want)
		}
	}
}

func TestReadSiteMapMissing(t *testing.T) {
	dir := t.TempDir()
	ws, _ := workspace.Open(dir)
	defer ws.Close()
	if _, err := ReadSiteMap(ws); !errors.Is(err, ErrNoSiteMap) {
		t.Errorf("no site map: %v", err)
	}
	os.MkdirAll(filepath.Join(dir, "site"), 0o755)
	os.WriteFile(filepath.Join(dir, "site", "site.yml"), []byte("pages: [x.txt]"), 0o644)
	if _, err := ReadSiteMap(ws); err == nil || !strings.Contains(err.Error(), SiteMapPath) {
		t.Errorf("bad site map: %v", err)
	}
}

func TestSiteMapRoundTrip(t *testing.T) {
	in := &SiteMap{Title: "T", Theme: "book", Out: "docs", Pages: []Entry{
		{Page: "README.md"}, {Section: "Guide", Pages: []Entry{{Page: "a.md"}, {Section: "Deep", Pages: []Entry{{Page: "b/c.md"}}}}},
	}}
	data, err := in.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	out, err := ParseSiteMap(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if out.Title != "T" || out.Out != "docs" || out.Pages[1].Pages[1].Pages[0].Page != "b/c.md" {
		t.Errorf("%+v\n%s", out, data)
	}
	if _, err := (&SiteMap{Pages: []Entry{{Page: "../x.md"}}}).Marshal(); err == nil {
		t.Error("marshalled a bad site map")
	}
}
