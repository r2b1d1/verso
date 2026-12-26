package comments

import (
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestStore(t *testing.T) {
	data := t.TempDir()
	s := New(data, "/work/a")
	c, err := s.Add(Comment{Path: "a.md", Heading: "risks", Title: "Risks", Text: "  too vague\r\nsay more  "})
	if err != nil || c.ID == "" || c.Text != "too vague\nsay more" {
		t.Fatalf("add: %+v, %v", c, err)
	}
	// Another process sees it; another folder does not.
	if list, _ := New(data, "/work/a").All(); len(list) != 1 || list[0] != c {
		t.Errorf("all: %+v", list)
	}
	if list, _ := New(data, "/work/b").All(); len(list) != 0 {
		t.Errorf("other folder: %+v", list)
	}
	if info, err := os.Stat(s.file); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("file: %v, %v", info, err)
	}
	if err := s.Remove("nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove unknown: %v", err)
	}
	if err := s.Remove(c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.All(); len(list) != 0 {
		t.Errorf("after remove: %+v", list)
	}
}

func TestRefusals(t *testing.T) {
	s := New(t.TempDir(), "/work")
	for name, c := range map[string]Comment{
		"empty":        {Text: " \n "},
		"long":         {Text: strings.Repeat("a", MaxText+1)},
		"long heading": {Text: "a", Heading: strings.Repeat("a", MaxHeading+1)},
		"not UTF-8":    {Text: "a\xff"},
	} {
		if _, err := s.Add(c); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for range Keep {
		if _, err := s.Add(Comment{Path: "a.md", Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(Comment{Path: "a.md", Text: "x"}); !errors.Is(err, ErrFull) {
		t.Errorf("full: %v", err)
	}
}

func TestADamagedFileIsNotWrittenOver(t *testing.T) {
	s := New(t.TempDir(), "/work")
	if _, err := s.Add(Comment{Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.file, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add(Comment{Text: "y"}); err == nil {
		t.Error("added over a damaged file")
	}
	if got, _ := os.ReadFile(s.file); string(got) != "{broken" {
		t.Errorf("file = %s", got)
	}
}

func TestNoDataFolder(t *testing.T) {
	s := New("", "/work")
	if list, err := s.All(); s != nil || list != nil || err != nil {
		t.Errorf("%v %v %v", s, list, err)
	}
	if _, err := s.Add(Comment{Text: "x"}); err == nil {
		t.Error("added without a data folder")
	}
}
