// Package pdf writes a markdown or diagram document as a PDF with real text.
// Diagrams cannot be drawn here: they come as pictures drawn by the browser.
package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode"

	"github.com/signintech/gopdf"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// ErrTooLong is returned for a document that would take too many pages.
var ErrTooLong = errTooLong

// Diagram is a drawing made by the browser.
type Diagram struct {
	PNG   []byte
	Width float64 // as shown on a screen, in CSS pixels
}

// Options describes one document.
type Options struct {
	Path     string // of the document, slash-separated
	Top      int    // parts at the start of Path that name its folder, which links cannot leave
	Content  string // markdown without frontmatter, or the code of a diagram file
	Diagrams map[string]Diagram
	// Image reads a picture of the folder that the document shows.
	Image func(path string) ([]byte, error)
	// Lang is the language of the text, such as "fr"; English when empty.
	Lang string
}

// Result is a finished PDF.
type Result struct {
	PDF     []byte
	Missing []rune // characters no font holds, shown as U+FFFD
}

var diagramKinds = map[string]string{"mermaid": "mermaid", "plantuml": "plantuml", "puml": "plantuml"}

var diagramExtensions = map[string]string{".mmd": "mermaid", ".mermaid": "mermaid", ".puml": "plantuml", ".plantuml": "plantuml"}

func diagramFile(name string) string { return diagramExtensions[strings.ToLower(path.Ext(name))] }

// DiagramKey names the drawing of a code block in Options.Diagrams.
func DiagramKey(kind, source string) string {
	return kind + "\n" + strings.TrimRight(source, "\n")
}

// FileKey names the drawing of a diagram file in Options.Diagrams.
func FileKey(path string) string { return "file\n" + path }

// localPath is the path in the folder that target, written in the document at
// doc, points to. It is "" for addresses elsewhere or outside the folder.
func localPath(doc string, top int, target string) string {
	if strings.HasPrefix(target, "//") {
		return ""
	}
	if u, err := url.Parse(target); err == nil && u.Scheme != "" {
		return ""
	}
	if cut := strings.IndexAny(target, "?#"); cut >= 0 {
		target = target[:cut]
	}
	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}
	parts := strings.Split(doc, "/")
	parts = parts[:len(parts)-1]
	floor := min(top, len(parts))
	if strings.HasPrefix(target, "/") {
		parts = parts[:floor]
	}
	for _, part := range strings.Split(target, "/") {
		switch part {
		case "..":
			if len(parts) == floor {
				return ""
			}
			parts = parts[:len(parts)-1]
		case "", ".":
		default:
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

// slug names a heading the way the app does, so that links to it work.
func slug(heading string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return '-'
		case unicode.IsLetter(r), unicode.IsNumber(r), r == '_', r == '-':
			return r
		}
		return -1
	}, strings.ToLower(strings.TrimSpace(heading)))
}

// Render writes the document as a PDF. It gives up when ctx ends, though not
// while the markdown is being parsed.
func Render(ctx context.Context, o Options) (result Result, err error) {
	// A fault in a library must not take the program down.
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pdf: %v", p)
		}
	}()
	if diagramFile(o.Path) == "" {
		if err := checkShape([]byte(o.Content)); err != nil {
			return Result{}, err
		}
	}
	c, err := newCanvas(ctx)
	if err != nil {
		return Result{}, err
	}
	name := strings.TrimSuffix(path.Base(o.Path), path.Ext(o.Path))
	c.pdf.SetInfo(gopdf.PdfInfo{Title: name, Creator: "verso"})
	whole := box{x: margin, width: textWidth, color: black}

	if kind := diagramFile(o.Path); kind != "" {
		w := &writer{canvas: c, options: o}
		if !w.drawing(FileKey(o.Path), whole, diagramText(kind, o.Content)) {
			w.note("This diagram could not be drawn.", whole)
			w.code(o.Content, whole)
		}
	} else {
		source := []byte(o.Content)
		root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
		w := &writer{canvas: c, source: source, options: o, anchors: map[ast.Node]string{}, linked: map[string]bool{}}
		used := map[string]int{}
		err := ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if h, ok := n.(*ast.Heading); ok && entering {
				name := slug(w.plain(h))
				count := used[name]
				used[name]++
				if count > 0 {
					name = fmt.Sprintf("%s-%d", name, count)
				}
				w.anchors[h], w.linked[name] = name, true
			}
			return ast.WalkContinue, nil
		})
		if err != nil {
			return Result{}, err
		}
		w.blocks(root, whole)
	}
	if c.stopped() {
		return Result{}, c.err
	}
	var out bytes.Buffer
	if _, err := c.pdf.WriteTo(&out); err != nil {
		return Result{}, errors.Join(errors.New("pdf: cannot write"), err)
	}
	for r := range c.missing {
		result.Missing = append(result.Missing, r)
	}
	if result.PDF, err = addTags(out.Bytes(), &c.tags, name, o.Lang); err != nil {
		return Result{}, err
	}
	return result, nil
}
