package main

import (
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"

	"github.com/r2b1d1/verso/internal/comments"
	"github.com/r2b1d1/verso/internal/workspace"
)

// printComments writes the open comments of a folder, for a person or an agent
// to read. It changes nothing.
func printComments(dir, prefix, dataDir string, stdout, stderr io.Writer) error {
	ws, err := workspace.Open(dir)
	if err != nil {
		return fmt.Errorf("cannot open the folder %s: %w", dir, err)
	}
	defer ws.Close()
	list, err := comments.New(dataDir, ws.Dir()).All()
	if err != nil {
		return err
	}
	if len(list) == 0 {
		fmt.Fprintln(stderr, "No comments on the files of", ws.Dir())
		return nil
	}
	for _, c := range list {
		where := plain(path.Join(prefix, c.Path), false)
		if c.Heading != "" {
			where += fmt.Sprintf(", heading %q (#%s)", c.Title, plain(c.Heading, false))
		}
		fmt.Fprintln(stdout, where)
		for _, line := range strings.Split(plain(c.Text, true), "\n") {
			fmt.Fprintln(stdout, "    "+line)
		}
	}
	return nil
}

// plain drops what a terminal would obey or hide, such as escape sequences.
func plain(s string, lines bool) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || (lines && r == '\n') || (unicode.IsGraphic(r) && !unicode.Is(unicode.Cf, r)) {
			return r
		}
		return -1
	}, s)
}
