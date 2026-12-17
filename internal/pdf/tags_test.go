package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func tagged(t *testing.T, o Options) string {
	t.Helper()
	result, err := Render(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return string(result.PDF)
}

// streams are the unpacked page contents of a PDF.
func streams(t *testing.T, data string) []string {
	t.Helper()
	var all []string
	for _, m := range regexp.MustCompile(`(?s)/Filter/FlateDecode/Length (\d+)\n>>\nstream\n`).FindAllStringSubmatchIndex(data, -1) {
		length, _ := strconv.Atoi(data[m[2]:m[3]])
		r, err := zlib.NewReader(strings.NewReader(data[m[1] : m[1]+length]))
		if err != nil {
			continue
		}
		plain, err := io.ReadAll(r)
		if err == nil && bytes.Contains(plain, []byte("BDC")) {
			all = append(all, string(plain))
		}
	}
	return all
}

const taggedDocument = `# Title

A [link with **bold**](https://example.com) and ~~struck~~ ` + "`code`" + `.

- [x] done
- [ ] open
  1. nested

> quoted

| Name | Value |
|---|---|
| a |  |

---

![A logo](logo.png)

` + "```go\nfunc main() {}\n```" + `

[back](#title)
`

func TestTaggedStructure(t *testing.T) {
	data := tagged(t, Options{Path: "a.md", Content: taggedDocument, Lang: "en-GB",
		Image: func(string) ([]byte, error) { return drawing(40, 20), nil }})
	for _, want := range []string{
		"/MarkInfo <</Marked true>>", "/StructTreeRoot ", "/ParentTree ", "/DisplayDocTitle true", "/Lang (en-GB)",
		"/S /Document", "/S /H1", "/S /P", "/S /L\n", "/S /LI", "/S /Lbl", "/S /LBody", "/S /BlockQuote", "/S /Table", "/S /TR", "/S /TH", "/S /TD",
		"/S /Figure", "/Alt " + pdfText("A logo"), "/Scope /Column", "/S /Code", "/S /Link", "/Type /OBJR", "/StructParent ", "/Tabs /S",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q", want)
		}
	}
	// One link written in two styles is one element, with two places to click.
	if n := strings.Count(data, "/S /Link"); n != 2 {
		t.Errorf("%d links, want 2", n)
	}
	// Everything drawn is either read or marked as decoration.
	operator := regexp.MustCompile(`(?m)( BT$|^BT$| re f$| l S$| Do$| TJ$)`)
	pages := streams(t, data)
	if len(pages) == 0 {
		t.Fatal("no marked pages")
	}
	for _, page := range pages {
		open := 0
		for _, line := range strings.Split(page, "\n") {
			switch {
			case strings.HasSuffix(line, " BDC"), strings.HasSuffix(line, " BMC"):
				open++
			case line == "EMC":
				open--
			case operator.MatchString(line) && open != 1:
				t.Fatalf("drawn outside marked content, or twice inside: %q", line)
			}
		}
		if open != 0 || marker.MatchString(page) {
			t.Fatalf("unbalanced or left over markers (%d)", open)
		}
	}
}

func TestTaggedLanguage(t *testing.T) {
	for _, lang := range []string{"", "x) /Evil (", "english language"} {
		data := tagged(t, Options{Path: "a.md", Content: "text", Lang: lang})
		if !strings.Contains(data, "/Lang (en)") || strings.Count(data, "/Lang ") != 1 {
			t.Errorf("%q: the language is not English", lang)
		}
	}
}

// TestTaggedReading checks with Poppler, when it is installed, that the
// structure is read in order: across pages, styles and both directions.
func TestTaggedReading(t *testing.T) {
	tool, err := exec.LookPath("pdfinfo")
	if err != nil {
		t.Skip("pdfinfo is not installed")
	}
	rows := strings.Repeat("| row | value |\n", 80)
	content := "# Heading\n\nfirst *second* third\n\nمرحبا بالعالم\n\n" + strings.Repeat("wrapped words ", 30) + "\n\n| Column | Other |\n|---|---|\n" + rows
	name := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(name, []byte(tagged(t, Options{Path: "a.md", Content: content})), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(tool, "-struct-text", name).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text := string(out)
	if strings.Contains(text, "Error") || strings.Contains(text, "Warning") {
		t.Fatalf("Poppler complains:\n%s", text)
	}
	at := 0
	for _, want := range []string{"H1", "Heading", "first ", "second", "third", "wrapped", "Table", "Column", "row"} {
		i := strings.Index(text[at:], want)
		if i < 0 {
			t.Fatalf("%q is missing or out of order:\n%s", want, text[:min(len(text), 3000)])
		}
		at += i
	}
	// Arabic still copies as it was written.
	data := tagged(t, Options{Path: "a.md", Content: "مرحبا بالعالم"})
	if got := words(t, []byte(data)); !strings.Contains(got, "\ufee3\ufeae\ufea3\ufe92\ufe8e") /* the shaped letters, in order */ {
		t.Errorf("Arabic reads %q", got)
	}
	// The header repeated on the second page is read once.
	if n := strings.Count(text, `"Column"`); n != 1 {
		t.Errorf("the header is read %d times", n)
	}
}

// A heading nested deeper than is drawn has no place to jump to.
func TestTaggedLinkToAHeadingNotDrawn(t *testing.T) {
	tagged(t, Options{Path: "a.md", Content: "[go](#deep)\n\n" + strings.Repeat("> ", maxDepth+2) + "# Deep\n"})
}

func TestTaggedHeadingLevels(t *testing.T) {
	data := tagged(t, Options{Path: "a.md", Content: "## a\n\n#### b\n\n### c\n\n## d\n\n# e\n"})
	var got []string
	for _, m := range regexp.MustCompile(`/S /(H\d)`).FindAllStringSubmatch(data, -1) {
		got = append(got, m[1])
	}
	if want := "H1 H2 H2 H1 H1"; strings.Join(got, " ") != want {
		t.Errorf("headings are tagged %v, want %s", got, want)
	}
}
