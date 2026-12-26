package pdf

import (
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	extension "github.com/yuin/goldmark/extension/ast"
)

const (
	bodySize = 10.5
	codeSize = 9.0
	indent   = 18.0
	maxDepth = 30 // of lists and quotes inside each other
)

var headingSizes = [...]float64{20, 16, 13.5, 12, 11, 10}

// box is the column that blocks are laid out in.
type box struct {
	x, width float64
	color    rgb
	depth    int
}

func (b box) inside(offset float64) box {
	b.x += offset
	b.width = max(b.width-offset, 40)
	b.depth++
	return b
}

func (b box) style() style { return style{size: bodySize, color: b.color} }

type writer struct {
	*canvas
	source  []byte
	options Options
	anchors map[ast.Node]string // of headings
	linked  map[string]bool     // the anchors that exist
	levels  []int               // of the headings that the next one is under
}

func (w *writer) blocks(parent ast.Node, b box) {
	for node := parent.FirstChild(); node != nil && !w.stopped(); node = node.NextSibling() {
		w.block(node, b)
	}
}

func (w *writer) block(node ast.Node, b box) {
	if node.PreviousSibling() != nil {
		spacing := 7.0
		if _, tight := node.(*ast.TextBlock); tight || node.Kind() == ast.KindList && node.Parent().Kind() == ast.KindListItem {
			spacing = 1
		}
		w.gap(spacing)
	}
	switch n := node.(type) {
	case *ast.Heading:
		w.heading(n, b)
	case *ast.Paragraph, *ast.TextBlock:
		w.in("P", func() { w.flow(w.inline(n, b.style()), b, alignAuto) })
	case *ast.List:
		w.in("L", func() { w.list(n, b) })
	case *ast.Blockquote:
		if b.depth >= maxDepth {
			return
		}
		w.bars = append(w.bars, b.x)
		inner := b.inside(14)
		inner.color = muted
		w.in("BlockQuote", func() { w.blocks(n, inner) })
		w.bars = w.bars[:len(w.bars)-1]
	case *ast.FencedCodeBlock:
		w.fence(string(n.Language(w.source)), w.lines(n), b)
	case *ast.CodeBlock:
		w.code(w.lines(n), b)
	case *ast.ThematicBreak:
		w.room(10)
		w.line(b.x, w.y+5, b.x+b.width, w.y+5, 0.8, border)
		w.advance(10)
	case *ast.HTMLBlock:
		text := w.lines(n)
		if n.HasClosure() {
			text += string(n.ClosureLine.Value(w.source))
		}
		if plain := stripHTML(text); plain != "" {
			w.in("P", func() { w.paragraph([]span{{plain, b.style()}}, b.x, b.width, bodySize, alignAuto) })
		}
	case *extension.Table:
		w.in("Table", func() { w.table(n, b) })
	default:
		w.blocks(n, b)
	}
}

func (w *writer) lines(n ast.Node) string {
	var text strings.Builder
	for i := range n.Lines().Len() {
		segment := n.Lines().At(i)
		text.Write(segment.Value(w.source))
	}
	return text.String()
}

func (w *writer) heading(n *ast.Heading, b box) {
	s := b.style()
	s.bold = true
	s.size = headingSizes[min(max(n.Level, 1), 6)-1]
	if n.Level >= 6 {
		s.color = muted
	}
	w.gap(s.size * 0.45)
	// A heading stays with the text or the drawing it introduces.
	w.room(s.size*leading + max(3*bodySize*leading, w.drawingHeight(n.NextSibling(), b.width)))
	if w.err != nil {
		return
	}
	w.pdf.SetXY(b.x, w.y+s.size)
	w.pdf.SetAnchor(w.anchors[n])
	w.pdf.SetXY(b.x, w.y)
	w.pdf.AddOutline(w.plain(n))
	w.in("H"+strconv.Itoa(w.headingDepth(n.Level)), func() { w.flow(w.inline(n, s), b, alignAuto) })
}

// headingDepth is the level a heading is tagged with: how deep it is among the
// headings above it, as tags may not start below the first level or skip one.
func (w *writer) headingDepth(level int) int {
	for len(w.levels) > 0 && w.levels[len(w.levels)-1] >= level {
		w.levels = w.levels[:len(w.levels)-1]
	}
	w.levels = append(w.levels, level)
	return len(w.levels)
}

func (w *writer) list(n *ast.List, b box) {
	if b.depth >= maxDepth {
		return
	}
	number := n.Start
	for item := n.FirstChild(); item != nil && !w.stopped(); item = item.NextSibling() {
		if item != n.FirstChild() {
			if n.IsTight {
				w.gap(1)
			} else {
				w.gap(6)
			}
		}
		marker := []string{"•", "◦", "▪"}[min(b.depth, 2)]
		if n.IsOrdered() {
			marker = strconv.Itoa(number) + "."
			number++
		}
		size := indent
		for _, r := range marker {
			size = max(size, float64(len(marker))*w.width(regular, bodySize, r)+6)
		}
		rtl := w.rightToLeft(item)
		inner := b.inside(size)
		if rtl {
			inner.x = b.x
		}

		w.room(bodySize * leading)
		if w.err != nil {
			return
		}
		x := b.x
		if rtl {
			x = b.x + b.width - size
		}
		top := textTop(w.y, bodySize*leading, bodySize)
		entry := w.add("LI")
		w.within(entry, func() {
			w.in("Lbl", func() {
				if box := checkbox(item); box != nil {
					w.checkbox(x+2, top-0.3, box.IsChecked)
					return
				}
				if rtl {
					width := 0.0
					for _, r := range marker {
						width += w.width(regular, bodySize, r)
					}
					x = b.x + b.width - width
				}
				w.content("", func() { w.text(x, top, marker, regular, bodySize, b.color) })
			})
			if item.FirstChild() == nil {
				w.advance(bodySize * leading)
			}
			w.in("LBody", func() { w.blocks(item, inner) })
		})
	}
}

func checkbox(item ast.Node) *extension.TaskCheckBox {
	if first := item.FirstChild(); first != nil {
		box, _ := first.FirstChild().(*extension.TaskCheckBox)
		return box
	}
	return nil
}

func (w *writer) checkbox(x, y float64, checked bool) {
	const side = 8.0
	state := "Not done: "
	if checked {
		state = "Done: "
	}
	w.content(state, func() {
		for _, edge := range [][4]float64{{0, 0, 1, 0}, {1, 0, 1, 1}, {1, 1, 0, 1}, {0, 1, 0, 0}} {
			w.stroke(x+edge[0]*side, y+edge[1]*side, x+edge[2]*side, y+edge[3]*side, 0.7, muted)
		}
		if checked {
			w.stroke(x+1.5, y+4.2, x+3.3, y+6.2, 1.2, black)
			w.stroke(x+3.3, y+6.2, x+6.7, y+1.8, 1.2, black)
		}
	})
}

// drawingHeight is the height node takes if it is a diagram with a drawing,
// and 0 otherwise.
func (w *writer) drawingHeight(node ast.Node, width float64) float64 {
	fence, ok := node.(*ast.FencedCodeBlock)
	if !ok {
		return 0
	}
	kind := diagramKinds[strings.ToLower(string(fence.Language(w.source)))]
	key := DiagramKey(kind, w.lines(fence))
	d, ok := w.options.Diagrams[key]
	if !ok {
		return 0
	}
	p := w.load("drawing "+key, func() ([]byte, error) { return d.PNG, nil })
	if p.err != nil {
		return 0
	}
	_, h := p.size(d.Width, width)
	// A heading and a page-high drawing cannot share a page.
	if h > textHeight*0.85 {
		return 0
	}
	return h + 10
}

// drawing draws the browser's picture of key, if there is a usable one.
func (w *writer) drawing(key string, b box, alt string) bool {
	d, ok := w.options.Diagrams[key]
	if !ok {
		return false
	}
	p := w.load("drawing "+key, func() ([]byte, error) { return d.PNG, nil })
	return w.picture(p, d.Width, b.x, b.width, alt) == nil
}

// diagramText stands for a drawing that cannot be seen: its code, which names
// what it shows.
func diagramText(kind, code string) string {
	name := map[string]string{"mermaid": "Mermaid", "plantuml": "PlantUML"}[kind]
	runes := []rune(strings.TrimSpace(code))
	return name + " diagram. Its code: " + string(runes[:min(len(runes), 2000)])
}

// fence draws a diagram, or else shows the code.
func (w *writer) fence(language, text string, b box) {
	kind := diagramKinds[strings.ToLower(language)]
	if kind == "" {
		w.code(text, b)
		return
	}
	if w.drawing(DiagramKey(kind, text), b, diagramText(kind, text)) {
		return
	}
	w.note("This diagram could not be drawn.", b)
	w.code(text, b)
}

func (w *writer) note(text string, b box) {
	s := b.style()
	s.italic, s.color = true, muted
	w.in("P", func() { w.paragraph([]span{{text, s}}, b.x, b.width, bodySize, alignAuto) })
}

// code shows text as it is, on a grey ground; long lines wrap.
func (w *writer) code(text string, b box) {
	w.in("P", func() { w.in("Code", func() { w.codeLines(text, b) }) })
}

func (w *writer) codeLines(text string, b box) {
	const pad = 8.0
	s := style{code: true, size: codeSize, color: b.color}
	height := codeSize * leading
	band := func(h float64) {
		w.fill(b.x, w.y, b.width, h, background)
		w.advance(h)
	}
	w.room(pad + height)
	band(pad)
	for _, source := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if w.stopped() {
			return
		}
		chars, _ := w.prepare([]span{{source, s}})
		for first := true; (first || len(chars) > 0) && !w.stopped(); first = false {
			end, used := 0, 0.0
			for end < len(chars) && (end == 0 || used+chars[end].width <= b.width-2*pad) {
				used += chars[end].width
				end++
			}
			w.room(height)
			w.fill(b.x, w.y, b.width, height, background)
			// Code is read from the left, whatever it holds.
			part := textLine{chars: chars[:end], width: used, height: height}
			for i := range part.chars {
				plain := *part.chars[i].style
				plain.code = false // the ground is drawn already
				part.chars[i].style = &plain
				if i > 0 && *part.chars[i-1].style == plain {
					part.chars[i].style = part.chars[i-1].style
				}
			}
			w.drawLine(part, b.x+pad, w.y, b.width-2*pad, alignLeft)
			w.advance(height)
			chars = chars[end:]
		}
	}
	if w.y+pad <= margin+textHeight {
		band(pad)
	}
}

// piece is a run of text, or a picture between two runs.
type piece struct {
	spans []span
	image *ast.Image
}

// flow writes the pieces of a block; pictures stand on lines of their own.
func (w *writer) flow(pieces []piece, b box, a align) {
	for _, p := range pieces {
		if p.image != nil {
			w.image(p.image, b)
			continue
		}
		blank := true
		for _, s := range p.spans {
			blank = blank && strings.TrimSpace(s.text) == ""
		}
		if !blank {
			w.paragraph(p.spans, b.x, b.width, p.spans[0].style.size, a)
		}
	}
}

func (w *writer) image(n *ast.Image, b box) {
	target := string(n.Destination)
	local := localPath(w.options.Path, w.options.Top, target)
	alt := w.plain(n)
	if alt == "" {
		alt = "Picture: " + target
	}
	// Pictures from elsewhere are not fetched.
	if local != "" {
		// The browser draws what cannot be drawn here: diagram files and SVG.
		if _, ok := w.options.Diagrams[FileKey(local)]; ok {
			if w.drawing(FileKey(local), b, alt) {
				return
			}
		} else if diagramFile(local) == "" && w.options.Image != nil {
			p := w.load("file "+local, func() ([]byte, error) { return w.options.Image(local) })
			if w.picture(p, 0, b.x, b.width, alt) == nil {
				return
			}
		}
	}
	label := w.plain(n)
	if label == "" {
		label = target
	}
	w.note("[Picture: "+label+"]", b)
}

// inline collects the text of a block with its styles.
func (w *writer) inline(parent ast.Node, base style) []piece {
	pieces := []piece{{}}
	add := func(text string, s style) {
		last := &pieces[len(pieces)-1]
		if last.image != nil {
			pieces = append(pieces, piece{})
			last = &pieces[len(pieces)-1]
		}
		// Not joined to the span before: that takes ever longer in a long text.
		if text != "" {
			last.spans = append(last.spans, span{text, s})
		}
	}
	var walk func(ast.Node, style, int)
	walk = func(node ast.Node, s style, depth int) {
		for child := node.FirstChild(); child != nil && depth < 100; child = child.NextSibling() {
			s := s
			switch n := child.(type) {
			case *ast.Text:
				value := string(n.Segment.Value(w.source))
				if !n.IsRaw() {
					value = decode(value)
				}
				add(value, s)
				if n.HardLineBreak() {
					add("\n", s)
				} else if n.SoftLineBreak() {
					add(" ", s)
				}
			case *ast.String:
				add(string(n.Value), s)
			case *ast.CodeSpan:
				s.code, s.size = true, s.size*0.9
				var code strings.Builder
				for t := n.FirstChild(); t != nil; t = t.NextSibling() {
					if text, ok := t.(*ast.Text); ok {
						code.Write(text.Segment.Value(w.source))
					}
				}
				add(strings.ReplaceAll(code.String(), "\n", " "), s)
			case *ast.Emphasis:
				if n.Level >= 2 {
					s.bold = true
				} else {
					s.italic = true
				}
				walk(n, s, depth+1)
			case *extension.Strikethrough:
				s.strike = true
				walk(n, s, depth+1)
			case *ast.Link:
				if link := w.address(string(n.Destination)); link != "" {
					s.link, s.color = link, blue
				}
				walk(n, s, depth+1)
			case *ast.AutoLink:
				target := string(n.URL(w.source))
				if n.AutoLinkType == ast.AutoLinkEmail {
					target = "mailto:" + strings.TrimPrefix(target, "mailto:")
				} else if strings.HasPrefix(strings.ToLower(target), "www.") {
					target = "http://" + target
				}
				if link := w.address(target); link != "" {
					s.link, s.color = link, blue
				}
				add(string(n.Label(w.source)), s)
			case *ast.Image:
				pieces = append(pieces, piece{image: n})
			case *ast.RawHTML:
				var raw strings.Builder
				for i := range n.Segments.Len() {
					segment := n.Segments.At(i)
					raw.Write(segment.Value(w.source))
				}
				if lineBreak.MatchString(raw.String()) {
					add("\n", s)
				}
			case *extension.TaskCheckBox:
				// The list draws the box.
			default:
				walk(n, s, depth+1)
			}
		}
	}
	walk(parent, base, 0)
	return pieces
}

// rightToLeft reports the direction of the first letter under node.
func (w *writer) rightToLeft(node ast.Node) bool {
	rtl := false
	// The walk cannot fail: the function returns no error.
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if text, ok := n.(*ast.Text); ok && entering {
			for _, r := range string(text.Segment.Value(w.source)) {
				if c := classOf(r); c == left || c == right {
					rtl = c == right
					return ast.WalkStop, nil
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return rtl
}

// plain is the text of a node without any style.
func (w *writer) plain(node ast.Node) string {
	var text strings.Builder
	for _, p := range w.inline(node, style{}) {
		for _, s := range p.spans {
			text.WriteString(s.text)
		}
	}
	return text.String()
}

// address is where a link leads from inside the PDF, or "" for nowhere: other
// documents cannot be reached from it.
func (w *writer) address(target string) string {
	lower := strings.ToLower(target)
	switch {
	case strings.HasPrefix(target, "#"):
		name, err := url.PathUnescape(target[1:])
		if err != nil {
			name = target[1:]
		}
		if name = strings.TrimPrefix(name, "user-content-"); w.linked[name] {
			return "#" + name
		}
	case strings.HasPrefix(lower, "http:"), strings.HasPrefix(lower, "https:"), strings.HasPrefix(lower, "mailto:"):
		return decode(target)
	case strings.HasPrefix(target, "//"):
		return "https:" + decode(target)
	}
	return ""
}

var entity = regexp.MustCompile(`^&(#\d{1,7}|#[xX][0-9a-fA-F]{1,6}|[a-zA-Z][a-zA-Z0-9]{1,31});`)

// decode resolves backslash escapes and character references.
func decode(s string) string {
	if !strings.ContainsAny(s, `\&`) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && s[i+1] < 0x80 && (unicode.IsPunct(rune(s[i+1])) || unicode.IsSymbol(rune(s[i+1]))) {
			i++
		} else if s[i] == '&' {
			if found := entity.FindString(s[i:]); found != "" {
				out.WriteString(html.UnescapeString(found))
				i += len(found) - 1
				continue
			}
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

var (
	lineBreak = regexp.MustCompile(`(?i)^<br\s*/?>$`)
	hidden    = regexp.MustCompile(`(?is)<!--.*?-->|<script\b.*?</script\s*>|<style\b.*?</style\s*>`)
	breaking  = regexp.MustCompile(`(?i)<(br|/p|/div|/li|/tr|/h[1-6]|/summary)\b[^>]*>`)
	tag       = regexp.MustCompile(`(?s)<[a-zA-Z/!?][^>]*>`)
	blank     = regexp.MustCompile(`[ \t]*\n\s*`)
)

// stripHTML keeps the words of a block of HTML; its layout is not reproduced.
func stripHTML(s string) string {
	s = hidden.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = breaking.ReplaceAllString(s, "\n")
	s = html.UnescapeString(tag.ReplaceAllString(s, ""))
	return strings.TrimSpace(blank.ReplaceAllString(s, "\n"))
}
