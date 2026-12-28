// Package fold makes text comparable regardless of case and diacritics, so
// that "korincanima" finds "Korinćanima" and "medjutim" finds "Međutim".
//
// Folding lowercases, drops combining marks and replaces letters with
// diacritics by their base letters. Serbian đ becomes "dj", the usual way of
// typing it without diacritics, and æ becomes "ae". Punctuation is kept, so a
// folded query can still be a regular expression.
package fold

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// replacements maps a lowercase letter to its folded form.
var replacements = map[rune]string{
	'š': "s", 'č': "c", 'ć': "c", 'ž': "z", 'đ': "dj",
	'æ': "ae", 'œ': "oe", 'ß': "ss",
	'á': "a", 'à': "a", 'â': "a", 'ä': "a", 'ã': "a", 'å': "a", 'ā': "a",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e", 'ē': "e",
	'í': "i", 'ì': "i", 'î': "i", 'ï': "i", 'ī': "i",
	'ó': "o", 'ò': "o", 'ô': "o", 'ö': "o", 'õ': "o", 'ō': "o",
	'ú': "u", 'ù': "u", 'û': "u", 'ü': "u", 'ū': "u",
	'ý': "y", 'ÿ': "y", 'ñ': "n", 'ç': "c",
	'ѐ': "е", 'ё': "е",
}

// rune returns the folded form of r: "" for a combining mark.
func foldRune(r rune) string {
	if unicode.Is(unicode.Mn, r) {
		return ""
	}

	r = unicode.ToLower(r)
	if rep, ok := replacements[r]; ok {
		return rep
	}

	return string(r)
}

// String returns s folded.
func String(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		b.WriteString(foldRune(r))
	}

	return b.String()
}

// WithOffsets returns s folded, and for every byte of the result the offset
// in s of the rune it came from, plus one last entry holding len(s). A match
// at folded[i:j] covers s[offsets[i]:offsets[j]] in the original.
func WithOffsets(s string) (string, []int) {
	var b strings.Builder
	b.Grow(len(s))
	offsets := make([]int, 0, len(s)+1)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		f := foldRune(r)
		b.WriteString(f)
		for range len(f) {
			offsets = append(offsets, i)
		}

		i += size
	}

	return b.String(), append(offsets, len(s))
}

// Pattern folds a regular expression the way String folds text, leaving
// whatever follows a backslash alone, so that \W, \S or \B keep their meaning.
func Pattern(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	escaped := false
	for _, r := range p {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped = false
		case r == '\\':
			b.WriteRune(r)
			escaped = true
		default:
			b.WriteString(foldRune(r))
		}
	}

	return b.String()
}
