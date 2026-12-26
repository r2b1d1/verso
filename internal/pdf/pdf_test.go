package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestShape(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"\u0628", "\ufe8f"},                         // alone
		{"\u0628\u0628\u0628", "\ufe91\ufe92\ufe90"}, // start, middle, end
		{"\u062f\u0628", "\ufea9\ufe8f"},             // dal does not join what follows
		{"\u0644\u0627", "\ufefb\x00"},               // lam alef
		{"\u0628\u0644\u0623", "\ufe91\ufef8\x00"},   // after a letter
		{"\u0644\u064e\u0625", "\ufef9\u064e\x00"},   // with a vowel between
		{"\u0628\u064e\u0628", "\ufe91\u064e\ufe90"}, // a vowel does not break a word
		{"\u0628\u0621", "\ufe8f\ufe80"},             // hamza joins nothing
		{"\u0628\u0640", "\ufe91\u0640"},             // tatweel
		{"\u0628 \u0628", "\ufe8f \ufe8f"},
		{"\u064a\u0646", "\ufef3\ufee6"},
		{"abc", "abc"},
	} {
		if got := string(shape([]rune(c.text))); got != c.want {
			t.Errorf("shape(%+q) = %+q, want %+q", c.text, got, c.want)
		}
	}
}

// visual applies the ordering to text in which capitals stand for Arabic.
func visual(text string) string {
	runes := []rune(text)
	for i, r := range runes {
		if r >= 'A' && r <= 'Z' {
			runes[i] = '\u05d0' + r - 'A' // Hebrew: right to left, never shaped
		}
	}
	level := levels(runes, rightToLeft(runes))
	var out []rune
	for _, i := range visualOrder(level) {
		r := runes[i]
		if r >= '\u05d0' && r <= '\u05ea' {
			r = 'A' + r - '\u05d0'
		} else if m, ok := mirrored[r]; ok && level[i]%2 == 1 {
			r = m
		}
		out = append(out, r)
	}
	return string(out)
}

func TestOrder(t *testing.T) {
	for text, want := range map[string]string{
		"plain text 12.":    "plain text 12.",
		"say ABC DEF now":   "say FED CBA now",
		"ABC DEF":           "FED CBA",
		"ABC 2025 DEF":      "FED 2025 CBA",
		"ABC verso DEF.":    ".FED verso CBA",
		"ABC 3.5 DEF":       "FED 3.5 CBA",
		"ABC (DEF) GHI":     "IHG (FED) CBA",
		"ABC new tool DEF":  "FED new tool CBA",
		"x (ABC) y":         "x (CBA) y",
		"total: 10% of ABC": "total: 10% of CBA",
		"ABC 10 20":         "20 10 CBA",
		"":                  "",
	} {
		if got := visual(text); got != want {
			t.Errorf("%q is seen as %q, want %q", text, got, want)
		}
	}
}

func TestLocalPath(t *testing.T) {
	for target, want := range map[string]string{
		"b.png": "a/b.png", "../b.png": "b.png", "/c/d.png": "c/d.png", "x%20y.png?v=1#f": "a/x y.png",
		"../../b.png": "", "%2e%2e/%2e%2e/etc/passwd": "", "https://x/y.png": "", "//x/y.png": "", "data:image/png;base64,AA": "", "file:///etc/passwd": "",
	} {
		if got := localPath("a/doc.md", 0, target); got != want {
			t.Errorf("localPath(%q) = %q, want %q", target, got, want)
		}
	}
}

// With several folders a link stays in the folder of its document.
func TestLocalPathStaysInItsFolder(t *testing.T) {
	for target, want := range map[string]string{
		"b.png": "docs/a/b.png", "../b.png": "docs/b.png", "/c.png": "docs/c.png",
		"../../b.png": "", "../../specs/b.png": "",
	} {
		if got := localPath("docs/a/doc.md", 1, target); got != want {
			t.Errorf("localPath(%q) = %q, want %q", target, got, want)
		}
	}
}

func TestDecode(t *testing.T) {
	for in, want := range map[string]string{
		`a &amp; b`: "a & b", `\*x\*`: "*x*", `\&amp;`: "&amp;", `C:\Users`: `C:\Users`, `&#65;&#x42; &nope; & c`: "AB &nope; & c",
	} {
		if got := decode(in); got != want {
			t.Errorf("decode(%q) = %q, want %q", in, got, want)
		}
	}
}

func drawing(w, h int) []byte {
	var out bytes.Buffer
	png.Encode(&out, image.NewNRGBA(image.Rect(0, 0, w, h)))
	return out.Bytes()
}

// words returns the text of a PDF, where the tool to read it is installed.
func words(t *testing.T, data []byte) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	name := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(name, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", "-enc", "UTF-8", name, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

const sample = "# Title\n\nSome **bold** R&amp;D text ![d](flow.mmd).\n\n[jump](#title) [web](https://example.com) [file](other.md)\n\n" +
	"| a | b |\n|---|--:|\n| cellone | celltwo |\n\n- item\n- [x] done\n\n> quoted\n\n```go\ncodeline()\n```\n\n```mermaid\nA-->B\n```\n\n<p>inside html</p>\n<script>hidden()</script>\n"

func TestRenderText(t *testing.T) {
	result, err := Render(context.Background(), Options{Path: "n/doc.md", Content: sample, Diagrams: map[string]Diagram{
		DiagramKey("mermaid", "A-->B"): {PNG: drawing(40, 20), Width: 40},
		FileKey("n/flow.mmd"):          {PNG: drawing(30, 30)},
	}})
	if err != nil || !bytes.HasPrefix(result.PDF, []byte("%PDF-")) || len(result.Missing) != 0 {
		t.Fatalf("render: %v, missing %q", err, string(result.Missing))
	}
	if n := bytes.Count(result.PDF, []byte("/Subtype /Image")); n < 2 {
		t.Errorf("%d pictures, want the two diagrams", n)
	}
	text := words(t, result.PDF)
	for _, want := range []string{"Title", "Some bold R&D text", "cellone", "celltwo", "item", "done", "quoted", "codeline()", "inside html", "jump web file"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing from:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"hidden()", "A-->B", "could not be drawn"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%q should not be in:\n%s", unwanted, text)
		}
	}
}

func TestRenderWithoutDrawings(t *testing.T) {
	for _, diagrams := range []map[string]Diagram{nil, {DiagramKey("mermaid", "A-->B"): {PNG: []byte("not a picture")}}} {
		result, err := Render(context.Background(), Options{Path: "doc.md", Content: "```mermaid\nA-->B\n```\n\n![gone](no.png)\n", Diagrams: diagrams,
			Image: func(string) ([]byte, error) { return nil, os.ErrNotExist }})
		if err != nil {
			t.Fatal(err)
		}
		text := words(t, result.PDF)
		for _, want := range []string{"could not be drawn", "A-->B", "[Picture: gone]"} {
			if !strings.Contains(text, want) {
				t.Errorf("%q is missing from:\n%s", want, text)
			}
		}
	}
}

func TestRenderNeverFetchesElsewhere(t *testing.T) {
	var asked []string
	_, err := Render(context.Background(), Options{Path: "a/doc.md", Content: "![r](https://example.com/x.png) ![u](../../x.png) ![f](file:///etc/passwd) ![ok](x.png)\n",
		Image: func(p string) ([]byte, error) { asked = append(asked, p); return nil, os.ErrNotExist }})
	if err != nil || !slices.Equal(asked, []string{"a/x.png"}) {
		t.Errorf("read %q, %v", asked, err)
	}
}

func TestRenderReportsMissingCharacters(t *testing.T) {
	result, err := Render(context.Background(), Options{Path: "doc.md", Content: "\u4e2d \u4e2d\u6587 ok \u0645\u0631\u062d\u0628\u0627\n"})
	slices.Sort(result.Missing)
	if err != nil || string(result.Missing) != "\u4e2d\u6587" {
		t.Errorf("missing %q, %v", string(result.Missing), err)
	}
}

func TestRenderHostileInput(t *testing.T) {
	huge := drawing(1, 1)
	// A header that promises a vast picture.
	copy(huge[16:24], []byte{0, 1, 0x86, 0xa0, 0, 1, 0x86, 0xa0})
	for name, content := range map[string]string{
		"empty":       "",
		"deep quotes": strings.Repeat(">", 5000) + " x",
		"deep lists":  strings.Repeat("- ", 3000) + "x",
		"deep marks":  strings.Repeat("**a ", 3000) + strings.Repeat(" b**", 3000),
		"wide table":  strings.Repeat("|x", 500) + "|\n" + strings.Repeat("|-", 500) + "|\n" + strings.Repeat("|y", 500) + "|\n",
		"long word":   strings.Repeat("w", 100_000),
		"controls":    "a\x00\x01\u200f\u202e b\t",
		"odd table":   "| |\n|-|\n",
		"heading":     "#\n\n## \n",
		"bomb":        "```mermaid\nx\n```\n",
	} {
		_, err := Render(context.Background(), Options{Path: "doc.md", Content: content, Diagrams: map[string]Diagram{DiagramKey("mermaid", "x"): {PNG: huge}}})
		if err != nil && !errors.Is(err, ErrTooComplex) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Render(context.Background(), Options{Path: "doc.md", Content: strings.Repeat("---\n\n", 100_000)}); !errors.Is(err, ErrTooLong) {
		t.Errorf("a very long document: %v", err)
	}
}

func TestRenderDiagramFile(t *testing.T) {
	result, err := Render(context.Background(), Options{Path: "f.puml", Content: "A -> B", Diagrams: map[string]Diagram{FileKey("f.puml"): {PNG: drawing(50, 50)}}})
	if err != nil || !bytes.Contains(result.PDF, []byte("/Subtype /Image")) {
		t.Fatal("no picture", err)
	}
}

// table has a header of columns cells and rows rows that name only one.
func table(columns, rows int) string {
	return strings.Repeat("|x", columns) + "|\n" + strings.Repeat("|-", columns) + "|\n" + strings.Repeat("|y|\n", rows)
}

func TestShapesTheParserMustNotSee(t *testing.T) {
	for name, content := range map[string]string{
		"wide table of many rows": table(5000, 5000),
		"too many columns":        table(maxColumns+1, 1),
		"too many cells":          table(maxColumns, maxCells/maxColumns+2),
		"many tables":             strings.Repeat(table(50, 50)+"\n", 10),
		"table in a quote":        "> " + strings.ReplaceAll(table(100, 3), "\n", "\n> "),
		"table without edges":     "a" + strings.Repeat("|a", 100) + "\n-" + strings.Repeat("|-", 100) + "\n",
		"colons only":             "a\n" + strings.Repeat(":-|", 100) + "\n",
		"quotes on a line":        strings.Repeat(">", 200_000),
		"lists on a line":         strings.Repeat("- ", 100_000) + "x",
		"numbers on a line":       strings.Repeat("1. ", 100_000) + "x",
		"links left open":         strings.Repeat("[a](", 50_000),
		"link definitions":        strings.Repeat("[a]: b\n", 100_000),
		"brackets":                strings.Repeat("[", maxBrackets+1),
		"many nested lines":       strings.Repeat(strings.Repeat("> ", 99)+"x\n\n", 1100),
		"lines without a break":   strings.Repeat("a\n", maxBlockLines+1),
		"a vast paragraph":        strings.Repeat("a ", maxBlockBytes),
		"links open over lines":   strings.Repeat("[a](\n", 50_000),
	} {
		start := time.Now()
		_, err := Render(context.Background(), Options{Path: "doc.md", Content: content})
		if !errors.Is(err, ErrTooComplex) || time.Since(start) > 2*time.Second {
			t.Errorf("%s: %v after %v", name, err, time.Since(start))
		}
	}
	for name, content := range map[string]string{
		"large table":     table(10, 1500),
		"many dividers":   strings.Repeat("text\n\n---\n\n", 30_000)[:200_000],
		"list of links":   strings.Repeat("- [a](b.md) (c)\n", 5000),
		"deep but usual":  strings.Repeat("> ", 20) + "- - - x",
		"headings of old": strings.Repeat("Title\n---\n\n", 3000),
	} {
		if _, err := Render(context.Background(), Options{Path: "doc.md", Content: content}); errors.Is(err, ErrTooComplex) {
			t.Errorf("%s is refused", name)
		}
	}
	// The code of a diagram file is not markdown.
	if _, err := Render(context.Background(), Options{Path: "f.puml", Content: table(100, 3)}); err != nil {
		t.Error(err)
	}
}

func TestPicturesAreReadOnce(t *testing.T) {
	reads := 0
	data := drawing(2000, 2000)
	content := strings.Repeat("![p](p.png) ![d](f.mmd)\n\n", 200)
	start := time.Now()
	result, err := Render(context.Background(), Options{Path: "doc.md", Content: content,
		Diagrams: map[string]Diagram{FileKey("f.mmd"): {PNG: data}},
		Image:    func(string) ([]byte, error) { reads++; return data, nil }})
	if err != nil || reads != 1 || time.Since(start) > 10*time.Second {
		t.Fatalf("%v, %d reads in %v", err, reads, time.Since(start))
	}
	if n := bytes.Count(result.PDF, []byte("/Subtype /Image")); n > 4 {
		t.Errorf("the PDF holds %d pictures", n)
	}
}

func TestPixelsAreBounded(t *testing.T) {
	var content strings.Builder
	for i := range 10 {
		fmt.Fprintf(&content, "![p%d](%d.png)\n\n", i, i)
	}
	data := drawing(5000, 5000) // 25 million pixels
	result, err := Render(context.Background(), Options{Path: "doc.md", Content: content.String(),
		Image: func(string) ([]byte, error) { return data, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if text := words(t, result.PDF); strings.Count(text, "[Picture:") != 10-maxAllPixels/(5000*5000) {
		t.Errorf("shown as text:\n%s", text)
	}
}

func TestRenderStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Render(ctx, Options{Path: "doc.md", Content: "x"}); !errors.Is(err, context.Canceled) {
		t.Errorf("after cancel: %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Render(ctx, Options{Path: "doc.md", Content: strings.Repeat("word and **more** words here\n\n", 100_000)})
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrTooLong) || time.Since(start) > 3*time.Second {
		t.Errorf("after the deadline: %v after %v", err, time.Since(start))
	}
}
