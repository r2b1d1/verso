// Command winicon draws the logo as the icon of the Windows executable. It
// writes one resource object per architecture, which "go build" links into the
// program on its own. Run it with "make icon" after changing the logo.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"github.com/tc-hib/winres"
)

// The sizes Windows asks for, from list views to large tiles at high DPI.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

func main() {
	logo := flag.String("logo", "web/public/logo.svg", "the SVG to draw")
	out := flag.String("out", ".", "the folder of the main package")
	flag.Parse()
	if err := run(*logo, *out); err != nil {
		fmt.Fprintln(os.Stderr, "winicon:", err)
		os.Exit(1)
	}
}

func run(logo, out string) error {
	svg, err := os.ReadFile(logo)
	if err != nil {
		return err
	}
	var images []image.Image
	for _, size := range sizes {
		img, err := draw(svg, size)
		if err != nil {
			return fmt.Errorf("%s: %w", logo, err)
		}
		images = append(images, img)
	}
	icon, err := winres.NewIconFromImages(images)
	if err != nil {
		return err
	}
	var resources winres.ResourceSet
	// Explorer shows the icon with the first name; "APP" is the usual one.
	if err := resources.SetIcon(winres.Name("APP"), icon); err != nil {
		return err
	}
	for _, arch := range []winres.Arch{winres.ArchAMD64, winres.ArchARM64} {
		var object bytes.Buffer
		if err := resources.WriteObject(&object, arch); err != nil {
			return err
		}
		// The name restricts the file to Windows builds of that architecture.
		name := filepath.Join(out, "rsrc_windows_"+string(arch)+".syso")
		if err := os.WriteFile(name, object.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// draw renders the SVG as a square picture, sharp at that size.
func draw(svg []byte, size int) (image.Image, error) {
	// Strict, so that a part of the logo is never left out silently.
	icon, err := oksvg.ReadIconStream(bytes.NewReader(svg), oksvg.StrictErrorMode)
	if err != nil {
		return nil, err
	}
	icon.SetTarget(0, 0, float64(size), float64(size))
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	scanner := rasterx.NewScannerGV(size, size, img, img.Bounds())
	icon.Draw(rasterx.NewDasher(size, size, scanner), 1)
	return img, nil
}
