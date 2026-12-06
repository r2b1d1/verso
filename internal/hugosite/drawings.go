package hugosite

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/r2b1d1/verso/internal/workspace"
	"github.com/yuin/goldmark/ast"
)

// Diagrams are drawn by the app, in the browser, and kept as SVG pictures in
// the project, so that the site shows pictures and any build, the app's or
// "verso --build", can use them.

// DrawingFolder is where the pictures are, in workspace.SiteFolder, each named
// by its key.
const DrawingFolder = "diagrams"

// drawingPath is where the pictures are, from the top of the project.
const drawingPath = workspace.SiteFolder + "/" + DrawingFolder

const (
	maxDrawings   = 1000
	MaxDrawingSVG = 4 << 20
)

// Drawing is a diagram that a page of the site shows.
type Drawing struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"` // mermaid or plantuml
	Source string `json:"source"`
	Path   string `json:"path"`  // the file its code is in, which PlantUML includes are relative to
	Drawn  bool   `json:"drawn"` // its picture is in the project
}

// codeKinds maps a code block language to the engine that draws it, as the
// app does (web/src/editor/diagrams.js).
var codeKinds = map[string]string{"mermaid": "mermaid", "plantuml": "plantuml", "puml": "plantuml"}

// fileKinds maps a diagram file extension to its engine (web/src/editor/files.js).
var fileKinds = map[string]string{".mmd": "mermaid", ".mermaid": "mermaid", ".puml": "plantuml", ".plantuml": "plantuml"}

// DrawingKey names the picture of a diagram by what is drawn. Trailing white
// space does not count. The hooks compute the same in Hugo.
func DrawingKey(kind, source string) string {
	sum := sha256.Sum256([]byte(kind + "\n" + strings.TrimRight(source, " \t\r\n")))
	return hex.EncodeToString(sum[:])
}

var drawingName = regexp.MustCompile(`^[0-9a-f]{64}\.svg$`)

// noteCodeDiagram records a diagram code block of the page src.
func (b *builder) noteCodeDiagram(src string, block *ast.FencedCodeBlock, source []byte) {
	kind := codeKinds[strings.ToLower(string(block.Language(source)))]
	if kind == "" {
		return
	}
	var code strings.Builder
	lines := block.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		code.Write(seg.Value(source))
	}
	b.addDrawing(kind, code.String(), src)
}

func (b *builder) addDrawing(kind, source, path string) {
	if strings.TrimSpace(source) == "" || len(b.drawings) >= maxDrawings {
		return
	}
	key := DrawingKey(kind, source)
	if slices.ContainsFunc(b.drawings, func(d Drawing) bool { return d.Key == key }) {
		return
	}
	b.drawings = append(b.drawings, Drawing{Key: key, Kind: kind, Source: source, Path: path})
}

// noteDiagramFiles records the diagram files that pages show as pictures.
func (b *builder) noteDiagramFiles() {
	for _, name := range slices.Sorted(maps.Keys(b.diagrams)) {
		kind := fileKinds[strings.ToLower(path.Ext(name))]
		file, err := b.ws.Read(name)
		if kind == "" || err != nil {
			continue
		}
		b.addDrawing(kind, file.Content, name)
	}
}

// Drawings lists the diagrams that the site of the site map m shows, and
// whether each has its picture in the project.
func Drawings(ws *workspace.Workspace, m *SiteMap) ([]Drawing, error) {
	b := newBuilder(ws, m, Options{})
	if err := b.collect(); err != nil {
		return nil, err
	}
	b.noteDiagramFiles()
	for i, d := range b.drawings {
		_, err := ws.ReadSiteFile(DrawingFolder+"/"+d.Key+".svg", MaxDrawingSVG)
		b.drawings[i].Drawn = err == nil
	}
	return b.drawings, nil
}

// SaveDrawing checks the picture of the diagram key and keeps it in the
// project. Only diagrams of the site are accepted.
func SaveDrawing(ws *workspace.Workspace, m *SiteMap, key string, svg []byte) error {
	list, err := Drawings(ws, m)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(list, func(d Drawing) bool { return d.Key == key }) {
		return ErrUnknownDrawing
	}
	if err := CheckSVG(svg); err != nil {
		return err
	}
	return ws.WriteSiteFile(DrawingFolder+"/"+key+".svg", svg)
}

// PruneDrawings removes the pictures of diagrams that the site no longer shows.
func PruneDrawings(ws *workspace.Workspace, m *SiteMap) error {
	list, err := Drawings(ws, m)
	if err != nil {
		return err
	}
	names, err := ws.SiteFiles(DrawingFolder)
	if err != nil {
		return err
	}
	for _, name := range names {
		key := strings.TrimSuffix(name, ".svg")
		if drawingName.MatchString(name) && !slices.ContainsFunc(list, func(d Drawing) bool { return d.Key == key }) {
			if err := ws.RemoveSiteFile(DrawingFolder + "/" + name); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyDrawings puts the pictures of the site's diagrams into Hugo's assets,
// where the hooks find them. One that is missing or fails the check shows as
// code, with a warning from the hook.
func (b *builder) copyDrawings(dir string) error {
	b.noteDiagramFiles()
	for _, d := range b.drawings {
		svg, err := b.ws.ReadSiteFile(DrawingFolder+"/"+d.Key+".svg", MaxDrawingSVG)
		if err != nil {
			continue
		}
		if err := CheckSVG(svg); err != nil {
			b.warn(workspace.SiteFolder+"/"+DrawingFolder+"/"+d.Key+".svg", "left out: %v", err)
			continue
		}
		if err := writeAsset(dir, "_verso/diagrams/"+d.Key+".svg", svg); err != nil {
			return err
		}
	}
	return nil
}

var (
	// ErrUnknownDrawing is returned for a picture of a diagram the site does not show.
	ErrUnknownDrawing = errors.New("the site shows no such diagram")
	// ErrBadSVG is returned for a picture that is not a plain SVG drawing.
	ErrBadSVG = errors.New("not a plain SVG drawing")
)

// refusedElements could run scripts or embed other documents when the
// picture is opened on its own.
var refusedElements = map[string]bool{"script": true, "foreignobject": true, "iframe": true, "object": true,
	"embed": true, "handler": true, "listener": true, "audio": true, "video": true}

var safeHref = regexp.MustCompile(`^(#|https?://|data:image/(png|jpeg|gif|webp)[;,])`)

// CheckSVG accepts a well-formed SVG drawing without scripts, event handlers,
// embedded documents or links other than to its own parts, the web or
// pictures. Pages show it with <img>, where nothing runs anyway; this keeps the
// file safe when it is opened on its own.
func CheckSVG(data []byte) error {
	if len(data) > MaxDrawingSVG {
		return fmt.Errorf("%w: larger than %d MiB", ErrBadSVG, MaxDrawingSVG>>20)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	root := true
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: %v", ErrBadSVG, err)
		}
		switch t := tok.(type) {
		case xml.Directive:
			return fmt.Errorf("%w: it has a document type", ErrBadSVG)
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if root && name != "svg" {
				return fmt.Errorf("%w: it is not an SVG drawing", ErrBadSVG)
			}
			root = false
			if refusedElements[name] {
				return fmt.Errorf("%w: it has a %s element", ErrBadSVG, t.Name.Local)
			}
			for _, a := range t.Attr {
				attr := strings.ToLower(a.Name.Local)
				value := strings.ToLower(strings.TrimSpace(a.Value))
				switch {
				case strings.HasPrefix(attr, "on"):
					return fmt.Errorf("%w: it has an event handler", ErrBadSVG)
				case attr == "href" && !safeHref.MatchString(value):
					return fmt.Errorf("%w: it links to %q", ErrBadSVG, a.Value)
				case attr == "attributename" && strings.HasSuffix(value, "href"):
					return fmt.Errorf("%w: it changes a link", ErrBadSVG)
				}
			}
		}
	}
	if root {
		return fmt.Errorf("%w: it is empty", ErrBadSVG)
	}
	return nil
}
