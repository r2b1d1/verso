package pdf

import "unicode"

// A PDF draws characters as they are given, so Arabic letters must be replaced
// by the Unicode "presentation form" of their place in the word.

// joining is the first presentation form of a letter and how many it has, in
// the order isolated, final, initial, medial. One form joins nothing, two join
// the letter before, four join both.
type joining struct {
	first rune
	forms int
}

var letters = map[rune]joining{
	// Persian and Urdu letters that Arabic fonts commonly hold.
	'پ': {0xfb56, 4}, 'چ': {0xfb7a, 4}, 'ژ': {0xfb8a, 2},
	'ک': {0xfb8e, 4}, 'گ': {0xfb92, 4}, 'ی': {0xfbfc, 4},
}

func init() {
	// The forms of the Arabic letters follow each other from U+FE80.
	next := rune(0xfe80)
	add := func(from rune, counts ...int) {
		for i, forms := range counts {
			letters[from+rune(i)] = joining{next, forms}
			next += rune(forms)
		}
	}
	add('ء', 1, 2, 2, 2, 2, 4, 2, 4, 2, 4, 4, 4, 4, 4, 2, 2, 2, 2, 4, 4, 4, 4, 4, 4, 4, 4) // hamza to ghain
	add('ف', 4, 4, 4, 4, 4, 4, 4, 2, 2, 4)                                                 // feh to yeh
}

// lamAlef maps the alef after a lam to the isolated form of their ligature.
var lamAlef = map[rune]rune{'آ': 0xfef5, 'أ': 0xfef7, 'إ': 0xfef9, 'ا': 0xfefb}

const (
	lam     = 'ل'
	tatweel = 'ـ' // stretches a joint, joining on both sides
)

// Vowel marks sit on a letter without breaking the word.
func transparent(r rune) bool { return unicode.Is(unicode.Mn, r) }

// shape returns text in presentation forms, rune for rune. A zero marks a rune
// that became part of a ligature.
func shape(text []rune) []rune {
	out := append([]rune(nil), text...)
	neighbour := func(i, step int) int {
		for i += step; i >= 0 && i < len(text); i += step {
			if !transparent(text[i]) {
				return i
			}
		}
		return -1
	}
	joinsNext := false // whether the letter before reaches this one
	for i := 0; i < len(text); i++ {
		r := text[i]
		if transparent(r) {
			continue
		}
		letter, ok := letters[r]
		if !ok {
			joinsNext = r == tatweel
			continue
		}
		before := joinsNext && letter.forms > 1
		after := neighbour(i, 1)
		if r == lam && after >= 0 {
			if ligature, ok := lamAlef[text[after]]; ok {
				if before {
					ligature++
				}
				out[i], out[after] = ligature, 0
				joinsNext = false
				i = after
				continue
			}
		}
		reaches := false
		if letter.forms == 4 && after >= 0 {
			next, ok := letters[text[after]]
			reaches = text[after] == tatweel || (ok && next.forms > 1)
		}
		form := 0
		switch {
		case before && reaches:
			form = 3
		case before:
			form = 1
		case reaches:
			form = 2
		}
		out[i] = letter.first + rune(form)
		joinsNext = reaches
	}
	return out
}
