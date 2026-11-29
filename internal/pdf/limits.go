package pdf

import (
	"bytes"
	"errors"
)

// The markdown parser cannot be stopped, and for a few shapes of text its time
// or memory grows much faster than the text. They are refused before parsing.

// ErrTooComplex is returned for a document of such a shape.
var ErrTooComplex = errors.New("the document is too complex to export")

const (
	maxColumns = 60
	// maxCells bounds all tables together: every row gets a cell for each column.
	maxCells = 20_000
	// maxNesting bounds the quotes and lists that open on one line, maxOpened
	// those of the whole document.
	maxNesting = 100
	maxOpened  = 100_000
	// maxUnclosed bounds the link addresses left open between two blank lines.
	maxUnclosed = 500
	// maxDefinitions bounds the link definitions, maxBrackets the "[".
	maxDefinitions = 2000
	maxBrackets    = 100_000
	// maxBlockLines and maxBlockBytes bound the text between two blank lines,
	// which bounds the memory the parser takes.
	maxBlockLines = 10_000
	maxBlockBytes = 500_000
)

// delimiterColumns is the number of columns, if line can be the row under the
// header of a table, and else 0. It may count more than the parser would.
func delimiterColumns(line []byte) int {
	line = bytes.TrimLeft(line, " \t>")
	line = bytes.TrimRight(line, " \t\r")
	// Without a "|" or ":" it is a divider, or underlines a heading.
	if !bytes.ContainsRune(line, '-') || !bytes.ContainsAny(line, "|:") || len(bytes.Trim(line, "|:- \t")) > 0 {
		return 0
	}
	return bytes.Count(bytes.Trim(line, "|"), []byte("|")) + 1
}

// opened counts the quotes and list items that line begins with.
func opened(line []byte) int {
	count := 0
	for count <= maxNesting {
		line = bytes.TrimLeft(line, " \t")
		digits := 0
		for digits < len(line) && digits < 9 && line[digits] >= '0' && line[digits] <= '9' {
			digits++
		}
		switch {
		case len(line) > 0 && line[0] == '>':
			line = line[1:]
		case len(line) > 1 && bytes.IndexByte([]byte("-*+"), line[0]) >= 0 && (line[1] == ' ' || line[1] == '\t'):
			line = line[2:]
		case digits > 0 && len(line) > digits+1 && (line[digits] == '.' || line[digits] == ')') && line[digits+1] == ' ':
			line = line[digits+2:]
		default:
			return count
		}
		count++
	}
	return count
}

// checkShape returns ErrTooComplex for text that must not reach the parser.
func checkShape(source []byte) error {
	if bytes.Count(source, []byte("[")) > maxBrackets {
		return ErrTooComplex
	}
	columns, cells, unclosed, definitions := 0, 0, 0, 0
	lines, size := 0, 0 // of the block being read
	nested := 0
	for rest := source; len(rest) > 0; {
		var line []byte
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		// Before the next test: a line of nothing but ">" nests too.
		here := opened(line)
		nested += here
		if here > maxNesting || nested > maxOpened {
			return ErrTooComplex
		}
		if len(bytes.Trim(line, " \t\r>")) == 0 {
			columns, unclosed, lines, size = 0, 0, 0, 0
			continue
		}
		lines, size = lines+1, size+len(line)
		if lines > maxBlockLines || size > maxBlockBytes {
			return ErrTooComplex
		}
		if start := bytes.TrimLeft(line, " \t>"); len(start) > 0 && start[0] == '[' && bytes.Contains(start, []byte("]:")) {
			definitions++
		}
		unclosed = max(unclosed+bytes.Count(line, []byte("]("))-bytes.Count(line, []byte(")")), 0)
		if n := delimiterColumns(line); n > 0 {
			columns = max(columns, n)
			if columns > maxColumns {
				return ErrTooComplex
			}
		}
		cells += columns
		if cells > maxCells || unclosed > maxUnclosed || definitions > maxDefinitions {
			return ErrTooComplex
		}
	}
	return nil
}
