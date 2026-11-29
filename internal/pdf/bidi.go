package pdf

import "unicode"

// Text that runs right to left is put in the order it is seen in. This follows
// the Unicode bidirectional algorithm (UAX #9) for plain text, without its
// explicit embedding controls and bracket pairs.

type class int

const (
	neutral class = iota
	left
	right
	number
	separator  // such as the point in 3.5
	terminator // such as % after a number
	mark
)

func classOf(r rune) class {
	switch {
	case unicode.Is(unicode.Mn, r):
		return mark
	case unicode.IsDigit(r):
		return number
	case unicode.In(r, unicode.Arabic, unicode.Hebrew) && (unicode.IsLetter(r) || unicode.Is(unicode.Mc, r)),
		r == '\u200f':
		return right
	case unicode.IsLetter(r), r == '\u200e':
		return left
	}
	switch r {
	case '.', ',', ':', '/', '+', '-', '٫', '٬':
		return separator
	case '%', '$', '#', '°', '€', '£', '٪':
		return terminator
	}
	return neutral
}

// rightToLeft reports the direction of a paragraph: that of its first letter.
func rightToLeft(text []rune) bool {
	for _, r := range text {
		switch classOf(r) {
		case left:
			return false
		case right:
			return true
		}
	}
	return false
}

// levels gives each rune its embedding level: odd runs right to left.
func levels(text []rune, rtl bool) []int {
	base := left
	if rtl {
		base = right
	}
	classes := make([]class, len(text))
	previous := base
	for i, r := range text {
		classes[i] = classOf(r)
		if classes[i] == mark {
			classes[i] = previous
		}
		previous = classes[i]
	}
	// Separators and signs that belong to a number.
	for i := 1; i+1 < len(classes); i++ {
		if classes[i] == separator && classes[i-1] == number && classes[i+1] == number {
			classes[i] = number
		}
	}
	for i := 1; i < len(classes); i++ {
		if classes[i] == terminator && classes[i-1] == number {
			classes[i] = number
		}
	}
	for i := len(classes) - 2; i >= 0; i-- {
		if classes[i] == terminator && classes[i+1] == number {
			classes[i] = number
		}
	}
	// A number in left to right text is part of it.
	strong := base
	for i, c := range classes {
		switch c {
		case left, right:
			strong = c
		case number:
			if strong == left {
				classes[i] = left
			}
		case separator, terminator:
			classes[i] = neutral
		}
	}
	// What has no direction takes that of both sides, or else the paragraph's.
	side := func(c class) class {
		if c == number {
			return right
		}
		return c
	}
	for i := 0; i < len(classes); {
		if classes[i] != neutral {
			i++
			continue
		}
		end := i
		for end < len(classes) && classes[end] == neutral {
			end++
		}
		before, after := base, base
		if i > 0 {
			before = side(classes[i-1])
		}
		if end < len(classes) {
			after = side(classes[end])
		}
		if before != after {
			before = base
		}
		for ; i < end; i++ {
			classes[i] = before
		}
	}
	result := make([]int, len(text))
	for i, c := range classes {
		switch {
		case c == right:
			result[i] = 1
		case c == number, c == left && rtl:
			result[i] = 2
		}
	}
	return result
}

// visualOrder returns the positions of one line from left to right.
func visualOrder(levels []int) []int {
	order := make([]int, len(levels))
	highest := 0
	for i, level := range levels {
		order[i] = i
		highest = max(highest, level)
	}
	for level := highest; level > 0; level-- {
		for i := 0; i < len(order); {
			if levels[order[i]] < level {
				i++
				continue
			}
			end := i
			for end < len(order) && levels[order[end]] >= level {
				end++
			}
			for a, b := i, end-1; a < b; a, b = a+1, b-1 {
				order[a], order[b] = order[b], order[a]
			}
			i = end
		}
	}
	return order
}

var mirrored = map[rune]rune{
	'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '<': '>', '>': '<',
	'«': '»', '»': '«', '‹': '›', '›': '‹',
}
