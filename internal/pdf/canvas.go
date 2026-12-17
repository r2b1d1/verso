package pdf

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"slices"

	"github.com/signintech/gopdf"
)

//go:embed fonts/*.ttf
var fontFiles embed.FS

// The faces, named like their files.
const (
	regular    = "DejaVuSans"
	bold       = "DejaVuSans-Bold"
	italic     = "DejaVuSans-Oblique"
	boldItalic = "DejaVuSans-BoldOblique"
	mono       = "DejaVuSansMono"
	monoBold   = "DejaVuSansMono-Bold"
)

// Sizes in points. Pages are A4.
const (
	margin     = 45.0
	pageWidth  = 595.28
	pageHeight = 841.89
	textWidth  = pageWidth - 2*margin
	textHeight = pageHeight - 2*margin
	maxPages   = 1000
)

type rgb struct{ r, g, b uint8 }

// GitHub's light colors, as in the app.
var (
	black      = rgb{0x1f, 0x23, 0x28}
	muted      = rgb{0x59, 0x63, 0x6e}
	blue       = rgb{0x09, 0x69, 0xda}
	border     = rgb{0xd1, 0xd9, 0xe0}
	background = rgb{0xf6, 0xf8, 0xfa}
)

type glyph struct {
	face string
	r    rune
}

// canvas is the paper: fonts, the place reached and what is drawn beside it.
type canvas struct {
	ctx     context.Context
	pdf     gopdf.GoPdf
	loaded  map[string]*loaded // pictures, each read and unpacked once
	pixels  int                // of those pictures together
	y       float64
	bars    []float64 // the left edges of the quotes around this place
	widths  map[glyph]float64
	known   map[glyph]bool
	missing map[rune]bool // characters no font holds
	err     error         // the first failure; drawing stops there
	tags    tags
}

var errTooLong = errors.New("the document is too long to export")

func newCanvas(ctx context.Context) (*canvas, error) {
	c := &canvas{ctx: ctx, loaded: map[string]*loaded{}, widths: map[glyph]float64{}, known: map[glyph]bool{}, missing: map[rune]bool{}, tags: newTags()}
	c.pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pageWidth, H: pageHeight}})
	for _, face := range []string{regular, bold, italic, boldItalic, mono, monoBold} {
		data, err := fontFiles.ReadFile("fonts/" + face + ".ttf")
		if err != nil {
			return nil, err
		}
		if err := c.pdf.AddTTFFontByReader(face, bytes.NewReader(data)); err != nil {
			return nil, err
		}
	}
	c.newPage()
	return c, c.err
}

func (c *canvas) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

// stopped reports whether drawing is over: it failed, or the time for it ran
// out or nobody waits for it anymore.
func (c *canvas) stopped() bool {
	if c.err == nil {
		c.err = c.ctx.Err()
	}
	return c.err != nil
}

func (c *canvas) newPage() {
	if c.stopped() {
		return
	}
	if c.pdf.GetNumberOfPages() >= maxPages {
		c.fail(errTooLong)
		return
	}
	c.pdf.AddPage()
	c.y = margin
}

// room starts a new page unless height still fits on this one.
func (c *canvas) room(height float64) {
	if c.y+height > margin+textHeight && c.y > margin {
		c.newPage()
	}
}

// advance moves down, drawing the bars of the quotes along the way.
func (c *canvas) advance(height float64) {
	for _, x := range c.bars {
		c.fill(x, c.y, 2.5, height, border)
	}
	c.y += height
}

// gap leaves space, which the top of a page does not need.
func (c *canvas) gap(height float64) {
	if c.y > margin && c.y+height <= margin+textHeight {
		c.advance(height)
	}
}

func (c *canvas) fill(x, y, w, h float64, color rgb) {
	c.artifact(func() {
		c.pdf.SetFillColor(color.r, color.g, color.b)
		c.pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
	})
}

func (c *canvas) line(x1, y1, x2, y2, width float64, color rgb) {
	c.artifact(func() { c.stroke(x1, y1, x2, y2, width, color) })
}

// stroke draws a line that the caller has marked.
func (c *canvas) stroke(x1, y1, x2, y2, width float64, color rgb) {
	c.pdf.SetStrokeColor(color.r, color.g, color.b)
	c.pdf.SetLineWidth(width)
	c.pdf.Line(x1, y1, x2, y2)
}

func (c *canvas) setFont(face string, size float64) {
	if err := c.pdf.SetFont(face, "", size); err != nil {
		c.fail(err)
	}
}

func (c *canvas) holds(face string, r rune) bool {
	key := glyph{face, r}
	held, ok := c.known[key]
	if !ok {
		c.setFont(face, 10)
		held, _ = c.pdf.IsCurrFontContainGlyph(r)
		c.known[key] = held
	}
	return held
}

// pick returns the face and character to draw r with, preferring face.
func (c *canvas) pick(face string, r rune) (string, rune) {
	for _, candidate := range slices.Compact([]string{face, regular, mono}) {
		if c.holds(candidate, r) {
			return candidate, r
		}
	}
	c.missing[r] = true
	return regular, '�'
}

func (c *canvas) width(face string, size float64, r rune) float64 {
	key := glyph{face, r}
	unit, ok := c.widths[key]
	if !ok {
		c.setFont(face, 100)
		w, err := c.pdf.MeasureTextWidth(string(r))
		if err != nil {
			c.fail(err)
		}
		unit = w / 100
		c.widths[key] = unit
	}
	return unit * size
}

// capHeight is the height of a capital letter as a part of the font size.
const capHeight = 0.73

// textTop is where text of a size starts in a line at y, so that all sizes in a
// line stand on one baseline.
func textTop(y, lineHeight, size float64) float64 {
	return y + lineHeight*0.72 - size*capHeight
}

// text writes s with its top left corner at x, y.
func (c *canvas) text(x, y float64, s, face string, size float64, color rgb) {
	c.setFont(face, size)
	c.pdf.SetTextColor(color.r, color.g, color.b)
	c.pdf.SetXY(x, y)
	if err := c.pdf.Cell(nil, s); err != nil {
		c.fail(err)
	}
}
