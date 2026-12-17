package pdf

import (
	"slices"
	"strings"
	"unicode"
)

// style is how a stretch of text looks and where it leads.
type style struct {
	bold, italic, strike, code bool
	size                       float64
	color                      rgb
	link                       string // a web address, or "#" and an anchor
}

func (s style) face() string {
	switch {
	case s.code && s.bold:
		return monoBold
	case s.code:
		return mono
	case s.bold && s.italic:
		return boldItalic
	case s.bold:
		return bold
	case s.italic:
		return italic
	}
	return regular
}

// span is text in one style; "\n" in it breaks the line.
type span struct {
	text  string
	style style
}

// char is one character ready to be placed.
type char struct {
	r     rune // the shaped character; zero draws nothing
	face  string
	width float64
	level int
	style *style
	space bool
	brk   bool
	soft  bool // a line may end after it, as after a hyphen
	src   rune // the character of the text it was made from
}

type textLine struct {
	chars  []char // in reading order, without trailing spaces
	width  float64
	height float64
	rtl    bool
	spaced bool // a space was left out at its end
}

const leading = 1.5

// maxParagraph bounds the characters laid out at once: some 40 pages of them.
const maxParagraph = 200_000

// prepare orders, shapes and measures the text of one paragraph.
func (c *canvas) prepare(spans []span) (chars []char, rtl bool) {
	var logical []rune
	var styles []*style
	for i := range spans {
		for _, r := range strings.ReplaceAll(spans[i].text, "\t", "    ") {
			// Controls and joiners show nothing.
			if r != '\n' && (unicode.IsControl(r) || r == '\ufe0f' || r == '\ufeff' || (r >= '\u200b' && r <= '\u200f')) {
				continue
			}
			if len(logical) == maxParagraph {
				c.fail(errTooLong)
				return nil, false
			}
			logical = append(logical, r)
			styles = append(styles, &spans[i].style)
		}
	}
	if c.stopped() {
		return nil, false
	}
	rtl = rightToLeft(logical)
	level := levels(logical, rtl)
	for i, r := range shape(logical) {
		ch := char{level: level[i], style: styles[i], src: logical[i], space: logical[i] == ' ', brk: logical[i] == '\n',
			soft: logical[i] == '-' && i > 0 && unicode.IsLetter(logical[i-1]) || logical[i] == '/'}
		if r != 0 && !ch.brk {
			if ch.level%2 == 1 {
				if m, ok := mirrored[r]; ok {
					r = m
				}
			}
			ch.face, ch.r = c.pick(ch.style.face(), r)
			ch.width = c.width(ch.face, ch.style.size, ch.r)
		}
		chars = append(chars, ch)
	}
	return chars, rtl
}

// wrap breaks a paragraph into lines of at most width, between words where it
// can. size is the height of an empty line.
func (c *canvas) wrap(spans []span, width, size float64) []textLine {
	chars, rtl := c.prepare(spans)
	var lines []textLine
	emit := func(part []char) {
		whole := len(part)
		for len(part) > 0 && part[len(part)-1].space {
			part = part[:len(part)-1]
		}
		line := textLine{chars: part, rtl: rtl, height: size * leading, spaced: len(part) < whole}
		for _, ch := range part {
			line.width += ch.width
			line.height = max(line.height, ch.style.size*leading)
		}
		lines = append(lines, line)
	}
	start, space, used := 0, -1, 0.0
	for i := 0; i < len(chars); i++ {
		if i%4096 == 0 && c.stopped() {
			break
		}
		ch := chars[i]
		if ch.brk {
			emit(chars[start:i])
			start, space, used = i+1, -1, 0
			continue
		}
		if !ch.space && used+ch.width > width && i > start {
			end := i
			if space >= start {
				end = space + 1
			}
			emit(chars[start:end])
			for end < len(chars) && chars[end].space {
				end++
			}
			start, space, used, i = end, -1, 0, end-1
			continue
		}
		if ch.space || ch.soft {
			space = i
		}
		used += ch.width
	}
	if start < len(chars) || len(lines) == 0 {
		emit(chars[start:])
	}
	return lines
}

type align int

const (
	alignAuto align = iota // by the direction of the text
	alignLeft
	alignCenter
	alignRight
)

// drawLine draws a line between x and x+width, at the height y.
func (c *canvas) drawLine(line textLine, x, y, width float64, a align) {
	switch {
	case a == alignRight, a == alignAuto && line.rtl:
		x += width - line.width
	case a == alignCenter:
		x += (width - line.width) / 2
	}
	order := make([]int, len(line.chars))
	for i, ch := range line.chars {
		order[i] = ch.level
	}
	order = visualOrder(order)

	type run struct {
		first, last int // of its characters, in reading order
		address     string
		e           *elem
		at          kid
		x, top, w   float64
		size        float64
	}
	var runs []run
	for i := 0; i < len(order); {
		start := order[i]
		first := line.chars[start]
		var text strings.Builder
		low, high := start, start
		w := 0.0
		changed := false // what is drawn is not what was written
		for ; i < len(order); i++ {
			ch := line.chars[order[i]]
			if *ch.style != *first.style || ch.face != first.face || ch.level != first.level {
				// A character that draws nothing does not end a run.
				if ch.r != 0 {
					break
				}
				continue
			}
			if ch.r != 0 {
				text.WriteRune(ch.r)
				w += ch.width
				low, high = min(low, order[i]), max(high, order[i])
				changed = changed || ch.r != ch.src
			}
		}
		if text.Len() == 0 {
			continue
		}
		// The letters joined into the last one are part of it.
		for high+1 < len(line.chars) && line.chars[high+1].r == 0 && !line.chars[high+1].brk {
			high++
		}
		actual := ""
		spaced := line.spaced && high == len(line.chars)-1
		// Right-to-left text is left as drawn: readers put it in order
		// themselves, and would turn a replacement around a second time.
		if (changed || spaced) && first.level%2 == 0 {
			var read strings.Builder
			for _, ch := range line.chars[low : high+1] {
				read.WriteRune(ch.src)
			}
			if spaced {
				read.WriteByte(' ')
			}
			actual = read.String()
		}
		s := first.style
		top := textTop(y, line.height, s.size)
		if s.code {
			c.fill(x, top-s.size*0.22, w, s.size*1.35, background)
		}
		r := run{first: low, last: high, address: s.link, x: x, top: top, w: w, size: s.size, e: c.top()}
		if r.address != "" {
			r.e = nil // its Link is chosen in reading order
		}
		var read bool
		r.at, read = c.marked(r.e, actual, func() { c.text(x, top, text.String(), first.face, s.size, s.color) })
		if read || r.address != "" {
			runs = append(runs, r)
		}
		if s.strike {
			c.line(x, top+s.size*0.46, x+w, top+s.size*0.46, 0.6, s.color)
		}
		x += w
	}
	// Drawn from left to right, listed in the order they are read.
	slices.SortFunc(runs, func(a, b run) int { return a.first - b.first })
	for _, r := range runs {
		e := c.top()
		if r.address != "" {
			e = c.linkElem(r.address)
		}
		if !c.tags.hidden {
			c.tags.pages[r.at.page][r.at.mcid] = e
			e.kids = append(e.kids, r.at)
		}
		switch {
		case strings.HasPrefix(r.address, "#"):
			c.pdf.AddInternalLink(r.address[1:], r.x, r.top-r.size*0.2, r.w, r.size*1.25)
			c.annotated(e)
		case r.address != "":
			c.pdf.AddExternalLink(r.address, r.x, r.top-r.size*0.2, r.w, r.size*1.25)
			c.annotated(e)
		}
	}
}

// paragraph writes text between x and x+width, going on to further pages.
func (c *canvas) paragraph(spans []span, x, width, size float64, a align) {
	for _, line := range c.wrap(spans, width, size) {
		c.room(line.height)
		if c.stopped() {
			return
		}
		c.drawLine(line, x, c.y, width, a)
		c.advance(line.height)
	}
}
