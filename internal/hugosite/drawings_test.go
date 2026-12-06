package hugosite

import (
	"errors"
	"strings"
	"testing"

	"github.com/r2b1d1/mdtap/internal/workspace"
)

func TestDrawings(t *testing.T) {
	src := t.TempDir()
	write(t, src, map[string]string{
		"site/site.yml": "pages: [README.md, b.md]",
		"README.md":     "# Home\n\n```mermaid\ngraph TD; A-->B\n```\n\n```puml\nA -> B\n```\n\n![f](flow.mmd)\n\n```go\nx\n```\n",
		"b.md":          "```mermaid\ngraph TD; A-->B\n\n```\n", // the same diagram
		"flow.mmd":      "graph LR; X-->Y",
		"unlisted.md":   "```mermaid\ngraph TD; Z\n```",
	})
	ws, _ := workspace.Open(src)
	defer ws.Close()
	m, _ := ReadSiteMap(ws)
	list, err := Drawings(ws, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 || list[0].Kind != "mermaid" || list[1].Kind != "plantuml" || list[2].Path != "flow.mmd" || list[0].Path != "README.md" {
		t.Fatalf("%+v", list)
	}
	if list[0].Key != DrawingKey("mermaid", "graph TD; A-->B") || list[0].Drawn {
		t.Errorf("key or drawn: %+v", list[0])
	}

	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="1" height="1"/></svg>`)
	if err := SaveDrawing(ws, m, list[0].Key, svg); err != nil {
		t.Fatal(err)
	}
	if err := SaveDrawing(ws, m, DrawingKey("mermaid", "graph TD; Z"), svg); !errors.Is(err, ErrUnknownDrawing) {
		t.Errorf("unlisted diagram: %v", err)
	}
	if err := SaveDrawing(ws, m, list[1].Key, []byte(`<svg><script>alert(1)</script></svg>`)); !errors.Is(err, ErrBadSVG) {
		t.Errorf("script: %v", err)
	}
	if list, _ = Drawings(ws, m); !list[0].Drawn || list[1].Drawn {
		t.Errorf("drawn: %+v", list)
	}

	// A picture the site no longer needs is removed; others stay.
	ws.WriteSiteFile(DrawingFolder+"/"+strings.Repeat("a", 64)+".svg", svg)
	ws.WriteSiteFile(DrawingFolder+"/notes.txt", []byte("mine"))
	if err := PruneDrawings(ws, m); err != nil {
		t.Fatal(err)
	}
	names, _ := ws.SiteFiles(DrawingFolder)
	if len(names) != 2 || !strings.HasPrefix(names[0], list[0].Key) && !strings.HasPrefix(names[1], list[0].Key) {
		t.Errorf("after prune: %v", names)
	}
}

func TestCheckSVG(t *testing.T) {
	good := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><g><text>a &lt; b</text></g></svg>`,
		`<?xml version="1.0"?><!-- PlantUML --><svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink"><a xlink:href="https://example.com"><text>x</text></a><use href="#a"/><image href="data:image/png;base64,AAAA"/><style>.a{fill:red}</style></svg>`,
	}
	for _, s := range good {
		if err := CheckSVG([]byte(s)); err != nil {
			t.Errorf("refused %s: %v", s, err)
		}
	}
	bad := []string{
		``,
		`<html/>`,
		`<svg><script>x</script></svg>`,
		`<svg><SCRIPT>x</SCRIPT></svg>`,
		`<svg onload="x"/>`,
		`<svg><g onClick="x"/></svg>`,
		`<svg><foreignObject><div/></foreignObject></svg>`,
		`<svg><a href="javascript:alert(1)"><text>x</text></a></svg>`,
		`<svg><a xlink:href=" JavaScript:x"/></svg>`,
		`<svg><image href="data:image/svg+xml,&lt;svg/&gt;"/></svg>`,
		`<svg><set attributeName="href" to="javascript:x"/></svg>`,
		`<!DOCTYPE svg [<!ENTITY x "y">]><svg>&x;</svg>`,
		`<svg><g></svg>`,
		`<svg><iframe/></svg>`,
	}
	for _, s := range bad {
		if err := CheckSVG([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
