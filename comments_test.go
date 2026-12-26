package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/workspace"
)

func TestPrintComments(t *testing.T) {
	folder, data := t.TempDir(), t.TempDir()
	ws, err := workspace.Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	var out, info bytes.Buffer
	if err := printComments(folder, "", data, &out, &info); err != nil || out.Len() != 0 || !strings.Contains(info.String(), "No comments") {
		t.Fatalf("none: %v %q %q", err, out.String(), info.String())
	}
	store := comments.New(data, ws.Dir())
	store.Add(comments.Comment{Path: "plan.md", Heading: "risks", Title: "Risks", Text: "one\ntwo \x1b[2J\u202e end"})
	store.Add(comments.Comment{Path: "b.md", Text: "all of it"})
	if err := printComments(folder, "", data, &out, &info); err != nil {
		t.Fatal(err)
	}
	want := "plan.md, heading \"Risks\" (#risks)\n    one\n    two [2J end\nb.md\n    all of it\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

func TestCommentsFlag(t *testing.T) {
	if _, err := parse([]string{"--comments", "docs"}, &bytes.Buffer{}); err != nil {
		t.Error(err)
	}
	if _, err := parse([]string{"--comments", "--open"}, &bytes.Buffer{}); err == nil {
		t.Error("--open was taken with --comments")
	}
}
