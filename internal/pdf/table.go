package pdf

import (
	extension "github.com/yuin/goldmark/extension/ast"
)

const (
	cellPad  = 5.0
	cellSize = 9.5
)

type cell struct {
	lines []textLine
	align align
}

func (w *writer) table(n *extension.Table, b box) {
	var rows [][][]span // rows of cells; pictures become their labels
	var aligns []align
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells [][]span
		for node := row.FirstChild(); node != nil && len(cells) < maxColumns; node = node.NextSibling() {
			s := style{size: cellSize, color: b.color, bold: row.Kind() == extension.KindTableHeader}
			var spans []span
			for _, p := range w.inline(node, s) {
				spans = append(spans, p.spans...)
				if p.image != nil {
					spans = append(spans, span{"[" + w.plain(p.image) + "]", s})
				}
			}
			cells = append(cells, spans)
			if len(rows) == 0 {
				a := alignAuto
				if c, ok := node.(*extension.TableCell); ok {
					a = map[extension.Alignment]align{extension.AlignLeft: alignLeft, extension.AlignCenter: alignCenter,
						extension.AlignRight: alignRight}[c.Alignment]
				}
				aligns = append(aligns, a)
			}
		}
		rows = append(rows, cells)
	}
	if len(aligns) == 0 {
		return
	}
	widths := w.columns(rows, len(aligns), b.width)

	layout := func(row [][]span) ([]cell, int) {
		cells := make([]cell, len(widths))
		most := 1
		for i := range cells {
			var spans []span
			if i < len(row) {
				spans = row[i]
			}
			cells[i] = cell{w.wrap(spans, max(widths[i]-2*cellPad, 1), cellSize), aligns[i]}
			most = max(most, len(cells[i].lines))
		}
		return cells, most
	}
	const height = cellSize * leading
	// draw writes the lines from first to end of a row.
	draw := func(cells []cell, entries []*elem, first, end int, shade bool) {
		h := float64(end-first)*height + 2*cellPad
		x := b.x
		for i, c := range cells {
			if shade {
				w.fill(x, w.y, widths[i], h, background)
			}
			w.within(entries[i], func() {
				for j := first; j < min(end, len(c.lines)); j++ {
					w.drawLine(c.lines[j], x+cellPad, w.y+cellPad+float64(j-first)*height, widths[i]-2*cellPad, c.align)
				}
			})
			w.line(x, w.y, x, w.y+h, 0.6, border)
			x += widths[i]
		}
		w.line(x, w.y, x, w.y+h, 0.6, border)
		w.line(b.x, w.y, x, w.y, 0.6, border)
		w.line(b.x, w.y+h, x, w.y+h, 0.6, border)
		w.advance(h)
	}

	// entry adds a row to the structure, and returns its cells.
	entry := func(kind string) []*elem {
		entries := make([]*elem, len(widths))
		w.in("TR", func() {
			for i := range entries {
				entries[i] = w.add(kind)
				if kind == "TH" {
					entries[i].attrs = "<</O /Table /Scope /Column>>"
				}
			}
		})
		return entries
	}
	header, headerLines := layout(rows[0])
	var headerEntries []*elem
	headerHeight := float64(headerLines)*height + 2*cellPad
	repeat := headerHeight < textHeight/3
	w.room(headerHeight + height + 2*cellPad)
	for r, row := range rows {
		if w.err != nil {
			return
		}
		cells, lines := header, headerLines
		var entries []*elem
		if r > 0 {
			cells, lines = layout(row)
			entries = entry("TD")
		} else {
			headerEntries = entry("TH")
			entries = headerEntries
		}
		for first := 0; first < lines && w.err == nil; {
			free := int((margin + textHeight - w.y - 2*cellPad) / height)
			fresh := int((textHeight - headerHeight - 2*cellPad) / height)
			// A row that fits on a page is not cut in two.
			if free < 1 || first == 0 && lines > free && lines <= fresh {
				w.newPage()
				if r > 0 && repeat {
					// Read once, where the table starts.
					w.tags.hidden = true
					draw(header, headerEntries, 0, headerLines, true)
					w.tags.hidden = false
				}
				free = max(int((margin+textHeight-w.y-2*cellPad)/height), 1)
			}
			end := min(first+free, lines)
			draw(cells, entries, first, end, r == 0 || r%2 == 0)
			first = end
		}
	}
}

// columns shares width between the columns by what they hold: each gets room
// for its longest word if it can, and the rest by how long its text is.
func (w *writer) columns(rows [][][]span, count int, width float64) []float64 {
	short := make([]float64, count) // the longest word
	long := make([]float64, count)  // the longest text on one line
	for _, row := range rows {
		if w.stopped() {
			break
		}
		for i := range min(count, len(row)) {
			chars, _ := w.prepare(row[i])
			word, all := 0.0, 0.0
			for _, ch := range chars {
				all += ch.width
				word += ch.width
				if ch.space || ch.soft || ch.brk {
					word = 0
				}
				short[i] = max(short[i], min(word, width/3))
			}
			long[i] = max(long[i], all)
		}
	}
	least, most := 0.0, 0.0
	for i := range count {
		short[i] += 2*cellPad + 1
		long[i] = max(long[i]+2*cellPad+1, short[i])
		least += short[i]
		most += long[i]
	}
	widths := make([]float64, count)
	for i := range count {
		switch {
		case most <= width:
			widths[i] = long[i] * width / most
		case least <= width:
			widths[i] = short[i] + (long[i]-short[i])*(width-least)/(most-least)
		default:
			widths[i] = short[i] * width / least
		}
	}
	return widths
}
