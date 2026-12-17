package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif" // formats a document may show
	_ "image/jpeg"
	"image/png"

	"github.com/signintech/gopdf"
	_ "golang.org/x/image/webp"
)

// Bounds of the memory and time that pictures take once unpacked.
const (
	maxPixels    = 40 << 20  // of one picture
	maxAllPixels = 120 << 20 // of all pictures of a document
)

// loaded is a picture ready to be placed, any number of times.
type loaded struct {
	holder        gopdf.ImageHolder
	width, height int // in pixels
	err           error
}

// load reads and unpacks the picture named key the first time it is asked for.
func (c *canvas) load(key string, read func() ([]byte, error)) *loaded {
	p, ok := c.loaded[key]
	if !ok {
		p = c.unpack(read)
		c.loaded[key] = p
	}
	return p
}

func (c *canvas) unpack(read func() ([]byte, error)) *loaded {
	failed := func(err error) *loaded { return &loaded{err: err} }
	if c.stopped() {
		return failed(c.err)
	}
	data, err := read()
	if err != nil {
		return failed(err)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return failed(err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxPixels/config.Height ||
		config.Width*config.Height > maxAllPixels-c.pixels {
		return failed(errors.New("the picture is too large"))
	}
	c.pixels += config.Width * config.Height
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return failed(err)
	}
	// One plain kind of PNG on white: the library reads few others.
	bounds := source.Bounds()
	flat := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), source, bounds.Min, draw.Over)
	var out bytes.Buffer
	if err := png.Encode(&out, flat); err != nil {
		return failed(err)
	}
	holder, err := gopdf.ImageHolderByBytes(out.Bytes())
	if err != nil {
		return failed(err)
	}
	return &loaded{holder: holder, width: bounds.Dx(), height: bounds.Dy()}
}

// size is the size in points of the picture in a column of width. shown is its
// width on a screen in CSS pixels, or 0 for its own size.
func (p *loaded) size(shown, width float64) (w, h float64) {
	if shown <= 0 {
		shown = float64(p.width)
	}
	w = min(shown*0.75, width) // a CSS pixel is three quarters of a point
	h = w * float64(p.height) / float64(p.width)
	if h > textHeight {
		w, h = w*textHeight/h, textHeight
	}
	return w, h
}

// picture draws a picture between x and x+width, sized as size says.
func (c *canvas) picture(p *loaded, shown, x, width float64, alt string) error {
	if p.err != nil {
		return p.err
	}
	w, h := p.size(shown, width)
	c.room(h)
	if c.stopped() {
		return c.err
	}
	left := x + (width-w)/2
	var err error
	figure := c.add("Figure")
	figure.alt = alt
	figure.attrs = fmt.Sprintf("<</O /Layout /BBox [%.2f %.2f %.2f %.2f]>>", left, pageHeight-c.y-h, left+w, pageHeight-c.y)
	c.within(figure, func() {
		c.content("", func() { err = c.pdf.ImageByHolder(p.holder, left, c.y, &gopdf.Rect{W: w, H: h}) })
	})
	if err != nil {
		return err
	}
	c.advance(h)
	return nil
}
