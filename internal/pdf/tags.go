package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// A tagged PDF says what each piece of a page is, and in which order to read
// it, which screen readers need. The library that writes the file knows nothing
// of this, so the drawing leaves markers in the pages, and tag puts the
// structure into the finished file.

// markerBase is a line width no drawing uses: the widths from it on stand for
// the operators in tags.ops.
const markerBase = 1_000_000

// elem is a structure element, such as a paragraph or a table cell.
type elem struct {
	kind  string
	kids  []kid
	alt   string // what a figure shows
	attrs string // its attribute dictionary
	link  string // where a Link leads
	id    int    // of its object in the file
}

// kid is one thing in an element: another element, marked content of a page, or
// a link annotation.
type kid struct {
	elem       *elem
	page, mcid int
	annot      int // the number of the annotation from 1, or 0 for none
}

// tags is the structure of a document as it is drawn.
type tags struct {
	root   elem
	stack  []*elem
	ops    []string         // what each marker stands for
	pages  [][]*elem        // of each page, the element of each of its marked contents
	annots []*elem          // the Link of each annotation, in the order they were made
	links  map[string]*elem // the last Link to each address
	hidden bool             // what is drawn repeats something read already
}

func newTags() tags { return tags{root: elem{kind: "Document"}, links: map[string]*elem{}} }

// top is the element that content drawn now belongs to.
func (c *canvas) top() *elem {
	if n := len(c.tags.stack); n > 0 {
		return c.tags.stack[n-1]
	}
	return &c.tags.root
}

// add puts a new element of a kind into the current one.
func (c *canvas) add(kind string) *elem {
	e := &elem{kind: kind}
	parent := c.top()
	parent.kids = append(parent.kids, kid{elem: e})
	return e
}

// within draws with e as the current element.
func (c *canvas) within(e *elem, draw func()) {
	c.tags.stack = append(c.tags.stack, e)
	draw()
	c.tags.stack = c.tags.stack[:len(c.tags.stack)-1]
}

// in draws inside a new element of a kind.
func (c *canvas) in(kind string, draw func()) { c.within(c.add(kind), draw) }

// operator leaves a marker for op at this place of the page.
func (c *canvas) operator(op string) {
	c.pdf.SetLineWidth(float64(markerBase + len(c.tags.ops)))
	c.tags.ops = append(c.tags.ops, op)
}

// artifact draws what only decorates, which is not read.
func (c *canvas) artifact(draw func()) {
	c.operator("/Artifact BMC")
	draw()
	c.operator("EMC")
}

// marked draws content of e and returns its place, for the caller to put among
// the element's kids. actual, unless empty, is what is read instead of what was
// drawn. It reports false for content that is not read.
func (c *canvas) marked(e *elem, actual string, draw func()) (kid, bool) {
	page := c.pdf.GetNumberOfPages() - 1
	if c.tags.hidden || page < 0 {
		c.artifact(draw)
		return kid{}, false
	}
	for len(c.tags.pages) <= page {
		c.tags.pages = append(c.tags.pages, nil)
	}
	at := kid{page: page, mcid: len(c.tags.pages[page])}
	c.tags.pages[page] = append(c.tags.pages[page], e)
	properties := fmt.Sprintf("/MCID %d", at.mcid)
	if actual != "" {
		properties += " /ActualText " + pdfText(actual)
	}
	c.operator("/Span <<" + properties + ">> BDC")
	draw()
	c.operator("EMC")
	return at, true
}

// content draws content of the current element.
func (c *canvas) content(actual string, draw func()) {
	e := c.top()
	if at, read := c.marked(e, actual, draw); read {
		e.kids = append(e.kids, at)
	}
}

// linkElem is the Link that the next content leading to address belongs to: the
// one it goes on from, or a new one.
func (c *canvas) linkElem(address string) *elem {
	// A repeated table header leads where the first one did.
	if c.tags.hidden && c.tags.links[address] != nil {
		return c.tags.links[address]
	}
	parent := c.top()
	if n := len(parent.kids); n > 0 {
		if last := parent.kids[n-1].elem; last != nil && last.kind == "Link" && last.link == address {
			return last
		}
	}
	e := c.add("Link")
	e.link = address
	c.tags.links[address] = e
	return e
}

// annotated ties the link annotation just made to its element.
func (c *canvas) annotated(e *elem) {
	c.tags.annots = append(c.tags.annots, e)
	e.kids = append(e.kids, kid{page: c.pdf.GetNumberOfPages() - 1, annot: len(c.tags.annots)})
}

// pdfText is a text string of a PDF, in UTF-16.
func pdfText(s string) string {
	var b strings.Builder
	b.WriteString("<FEFF")
	for _, unit := range utf16.Encode([]rune(s)) {
		fmt.Fprintf(&b, "%04X", unit)
	}
	b.WriteString(">")
	return b.String()
}

// prune drops the elements that hold nothing. A table keeps its empty cells.
func prune(e *elem) {
	e.kids = slices.DeleteFunc(e.kids, func(k kid) bool {
		if k.elem == nil {
			return false
		}
		prune(k.elem)
		return len(k.elem.kids) == 0 && k.elem.kind != "TD" && k.elem.kind != "TH"
	})
}

var (
	marker    = regexp.MustCompile(`(?m)^(\d{7,})\.00 w\n`)
	pagesList = regexp.MustCompile(`/Kids \[([^\]]*)\]`)
	reference = regexp.MustCompile(`(\d+) 0 R`)
	contents  = regexp.MustCompile(`/Contents\s+(\d+) 0 R`)
	annotList = regexp.MustCompile(`/Annots \[([^\]]*)\]`)
	infoEntry = regexp.MustCompile(`/Info \d+ 0 R`)
	language  = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)
)

var errTag = errors.New("pdf: cannot tag the document")

// file is a written PDF, as the objects it is made of.
type file struct {
	objects [][]byte // the body of object i+1
	info    string   // the trailer's entry for the information dictionary
}

// parse splits a file as the library writes it, going by its table of objects.
func parse(data []byte) (file, error) {
	var f file
	at := bytes.LastIndex(data, []byte("startxref\n"))
	if at < 0 {
		return f, errTag
	}
	fields := strings.Fields(string(data[at:]))
	table, err := strconv.Atoi(fields[1])
	if err != nil || table > len(data) {
		return f, errTag
	}
	rows := strings.Split(string(data[table:at]), "\n")
	var offsets []int
	for _, row := range rows {
		if strings.HasSuffix(row, " n ") {
			offset, err := strconv.Atoi(row[:10])
			if err != nil || offset > table {
				return f, errTag
			}
			offsets = append(offsets, offset)
		}
	}
	for i, start := range offsets {
		end := table
		if i+1 < len(offsets) {
			end = offsets[i+1]
		}
		header := fmt.Sprintf("%d 0 obj\n", i+1)
		body, found := bytes.CutPrefix(data[start:end], []byte(header))
		body, closed := bytes.CutSuffix(body, []byte("endobj\n\n"))
		if !found || !closed {
			return f, errTag
		}
		f.objects = append(f.objects, body)
	}
	f.info = string(infoEntry.Find(data[at-min(at, 200) : at]))
	return f, nil
}

func (f *file) add(body string) int {
	f.objects = append(f.objects, []byte(body))
	return len(f.objects)
}

// object is the body of the object a number names.
func (f *file) object(number string) ([]byte, int, error) {
	n, err := strconv.Atoi(number)
	if err != nil || n < 1 || n > len(f.objects) {
		return nil, 0, errTag
	}
	return f.objects[n-1], n, nil
}

// insert puts entries into the dictionary of object n, after the first text.
func (f *file) insert(n int, after, entries string) error {
	body := f.objects[n-1]
	at := bytes.Index(body, []byte(after))
	if at < 0 {
		return errTag
	}
	at += len(after)
	f.objects[n-1] = slices.Concat(body[:at], []byte(entries), body[at:])
	return nil
}

func (f *file) bytes() []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n\n")
	offsets := make([]int, len(f.objects))
	for i, body := range f.objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n", i+1)
		out.Write(body)
		out.WriteString("endobj\n\n")
	}
	table := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(f.objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&out, "trailer\n<<\n/Size %d\n/Root 1 0 R\n%s\n>>\nstartxref\n%d\n%%%%EOF\n", len(f.objects)+1, f.info, table)
	return out.Bytes()
}

// rewrite replaces the markers in the content stream of object n.
func (f *file) rewrite(n int, ops []string) error {
	_, rest, found := bytes.Cut(f.objects[n-1], []byte("stream\n"))
	end := bytes.LastIndex(rest, []byte("endstream"))
	if !found || end < 0 {
		return errTag
	}
	// The newline before "endstream" is past the end of the compressed data.
	reader, err := zlib.NewReader(bytes.NewReader(rest[:end]))
	if err != nil {
		return errTag
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		return errTag
	}
	plain = marker.ReplaceAllFunc(plain, func(line []byte) []byte {
		width, err := strconv.Atoi(string(marker.FindSubmatch(line)[1]))
		if err != nil || width < markerBase || width-markerBase >= len(ops) {
			return line
		}
		return []byte(ops[width-markerBase] + "\n")
	})
	var packed bytes.Buffer
	writer := zlib.NewWriter(&packed)
	if _, err := writer.Write(plain); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	f.objects[n-1] = fmt.Appendf(nil, "<<\n/Filter/FlateDecode/Length %d\n>>\nstream\n%s\nendstream\n", packed.Len(), packed.Bytes())
	return nil
}

// addTags puts the structure t into the PDF in data.
func addTags(data []byte, t *tags, title, lang string) ([]byte, error) {
	f, err := parse(data)
	if err != nil || len(f.objects) < 2 {
		return nil, errTag
	}
	list := pagesList.FindSubmatch(f.objects[1])
	if list == nil {
		return nil, errTag
	}
	var pages []int  // their object numbers
	var annots []int // the object numbers of the annotations
	for _, ref := range reference.FindAllSubmatch(list[1], -1) {
		body, n, err := f.object(string(ref[1]))
		if err != nil {
			return nil, err
		}
		content := contents.FindSubmatch(body)
		if linked := annotList.FindSubmatch(body); linked != nil {
			for _, a := range reference.FindAllSubmatch(linked[1], -1) {
				_, number, err := f.object(string(a[1]))
				if err != nil {
					return nil, err
				}
				annots = append(annots, number)
			}
		}
		// A page with nothing on it has no content.
		if content != nil {
			_, stream, err := f.object(string(content[1]))
			if err != nil {
				return nil, err
			}
			if err := f.rewrite(stream, t.ops); err != nil {
				return nil, err
			}
		}
		if err := f.insert(n, "/Type /Page\n", fmt.Sprintf("  /StructParents %d\n  /Tabs /S\n", len(pages))); err != nil {
			return nil, err
		}
		pages = append(pages, n)
	}
	if len(annots) != len(t.annots) || len(t.pages) > len(pages) {
		return nil, errTag
	}

	prune(&t.root)
	// Every element gets its number first: parents and children name each other.
	rootID := f.add("")
	var elements []*elem
	var number func(*elem)
	number = func(e *elem) {
		e.id = f.add("")
		elements = append(elements, e)
		for _, k := range e.kids {
			if k.elem != nil {
				number(k.elem)
			}
		}
	}
	number(&t.root)

	parents := map[*elem]int{&t.root: rootID}
	for _, e := range elements {
		var kids strings.Builder
		for _, k := range e.kids {
			switch {
			case k.elem != nil:
				parents[k.elem] = e.id
				fmt.Fprintf(&kids, " %d 0 R", k.elem.id)
			case k.annot > 0:
				fmt.Fprintf(&kids, " <</Type /OBJR /Pg %d 0 R /Obj %d 0 R>>", pages[k.page], annots[k.annot-1])
			default:
				fmt.Fprintf(&kids, " <</Type /MCR /Pg %d 0 R /MCID %d>>", pages[k.page], k.mcid)
			}
		}
		entries := ""
		if e.alt != "" {
			entries += "/Alt " + pdfText(e.alt) + "\n"
		}
		if e.attrs != "" {
			entries += "/A " + e.attrs + "\n"
		}
		f.objects[e.id-1] = fmt.Appendf(nil, "<<\n/Type /StructElem\n/S /%s\n/P %d 0 R\n/K [%s]\n%s>>\n", e.kind, parents[e], kids.String(), entries)
	}

	// The parent tree finds the element of marked content and of annotations.
	var nums strings.Builder
	for i := range pages {
		fmt.Fprintf(&nums, " %d [", i)
		if i < len(t.pages) {
			for _, e := range t.pages[i] {
				fmt.Fprintf(&nums, " %d 0 R", e.id)
			}
		}
		nums.WriteString("]")
	}
	for i, e := range t.annots {
		key := len(pages) + i
		fmt.Fprintf(&nums, " %d %d 0 R", key, e.id)
		entries := fmt.Sprintf("/StructParent %d /Contents %s ", key, pdfText(e.link))
		// A link to a heading that was never drawn is left empty by the library.
		if len(bytes.TrimSpace(f.objects[annots[i]-1])) == 0 {
			f.objects[annots[i]-1] = []byte("<</Type /Annot /Subtype /Link /Rect [0 0 0 0] /Border [0 0 0]>>\n")
		}
		if err := f.insert(annots[i], "/Subtype /Link ", entries); err != nil {
			return nil, err
		}
	}
	tree := f.add(fmt.Sprintf("<<\n/Nums [%s]\n>>\n", nums.String()))
	f.objects[rootID-1] = fmt.Appendf(nil, "<<\n/Type /StructTreeRoot\n/K [%d 0 R]\n/ParentTree %d 0 R\n/ParentTreeNextKey %d\n>>\n",
		t.root.id, tree, len(pages)+len(annots))

	var escaped strings.Builder
	for _, r := range title {
		switch {
		case r == '&':
			escaped.WriteString("&amp;")
		case r == '<':
			escaped.WriteString("&lt;")
		case r == '>':
			escaped.WriteString("&gt;")
		case r >= ' ':
			escaped.WriteRune(r)
		}
	}
	xmp := `<?xpacket begin="` + "\ufeff" + `" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
		`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title><rdf:Alt><rdf:li xml:lang="x-default">` +
		escaped.String() + `</rdf:li></rdf:Alt></dc:title></rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="r"?>`
	metadata := f.add(fmt.Sprintf("<<\n/Type /Metadata /Subtype /XML /Length %d\n>>\nstream\n%s\nendstream\n", len(xmp), xmp))

	entries := fmt.Sprintf("  /MarkInfo <</Marked true>>\n  /StructTreeRoot %d 0 R\n  /ViewerPreferences <</DisplayDocTitle true>>\n  /Metadata %d 0 R\n",
		rootID, metadata)
	// Readers need a language to pronounce the text; unnamed, it is English.
	if !language.MatchString(lang) {
		lang = "en"
	}
	entries += "  /Lang (" + lang + ")\n"
	if err := f.insert(1, "/Type /Catalog\n", entries); err != nil {
		return nil, err
	}
	return f.bytes(), nil
}
