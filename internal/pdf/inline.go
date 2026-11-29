package pdf

import (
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
}

type textLine struct {
	chars  []char // in reading order, without trailing spaces
	width  float64
	height float64
	rtl    bool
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
		ch := char{level: level[i], style: styles[i], space: logical[i] == ' ', brk: logical[i] == '\n',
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
		for len(part) > 0 && part[len(part)-1].space {
			part = part[:len(part)-1]
		}
		line := textLine{chars: part, rtl: rtl, height: size * leading}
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

	for i := 0; i < len(order); {
		first := line.chars[order[i]]
		var run strings.Builder
		w := 0.0
		for ; i < len(order); i++ {
			ch := line.chars[order[i]]
			if *ch.style != *first.style || ch.face != first.face {
				// A character that draws nothing does not end a run.
				if ch.r != 0 {
					break
				}
				continue
			}
			if ch.r != 0 {
				run.WriteRune(ch.r)
				w += ch.width
			}
		}
		if run.Len() == 0 {
			continue
		}
		s := first.style
		top := textTop(y, line.height, s.size)
		if s.code {
			c.fill(x, top-s.size*0.22, w, s.size*1.35, background)
		}
		c.text(x, top, run.String(), first.face, s.size, s.color)
		if s.strike {
			c.line(x, top+s.size*0.46, x+w, top+s.size*0.46, 0.6, s.color)
		}
		switch {
		case strings.HasPrefix(s.link, "#"):
			c.pdf.AddInternalLink(s.link[1:], x, top-s.size*0.2, w, s.size*1.25)
		case s.link != "":
			c.pdf.AddExternalLink(s.link, x, top-s.size*0.2, w, s.size*1.25)
		}
		x += w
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
