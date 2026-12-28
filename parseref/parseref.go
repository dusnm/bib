// Package parseref parses what the user types into a book name, the passages
// they want from it and an optional search. It knows nothing about books: the
// book is returned as typed, and resolving it is package books' job.
//
// The grammar follows layeh/kjv. Whitespace around ":", "-", "," and "/" is
// allowed, and a space may stand for the ":" after the book.
//
//	<Book>                        the whole book
//	<Book> <Ch>, <Book>:<Ch>      a chapter
//	<Book> <Ch>-<Ch>              chapters
//	<Book> <Ch>:<V>[,<V>]...      verses, e.g. John 3:16,18
//	<Book> <Ch>:<V>-<V>           a range of verses, e.g. Gen 1:1-3
//	<Book> <Ch>:<V>-<Ch>:<V>      a range across chapters, e.g. Gen 1:31-2:3
//	/<search>                     search every book
//	<Book>/<search>               search one book
//	<Book> <Ch>/<search>          search the passages given
//
// The items of a verse list may be ranges too (John 3:16-18,21). Book names
// may contain spaces and digits (1 Cor, Song of Solomon, Pesma nad pesmama).
//
// Chapter and verse numbers are taken as given; whether they exist is for the
// caller to check, since books may start at a chapter other than 1 or number
// their verses across chapters.
//
// Errors wrap ErrEmpty or ErrSyntax and quote the input, e.g.
// `invalid reference: "Gen 1:x": expected a number after ":"`.
package parseref

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Sentinel errors.
var (
	// ErrEmpty: there is nothing to look up.
	ErrEmpty = errors.New("empty reference")

	// ErrSyntax: the input does not follow the grammar.
	ErrSyntax = errors.New("invalid reference")
)

// maxDigits bounds chapter and verse numbers; no book comes close.
const maxDigits = 4

// Pos is a position in a book. A Verse of 0 means the whole chapter: in a
// range's From its start, in its To its end.
type Pos struct {
	Chapter int
	Verse   int
}

// Range is a passage from one position to another, both included.
type Range struct {
	From Pos
	To   Pos
}

// Reference is one parsed reference.
type Reference struct {
	// Book is the book as typed, with surrounding whitespace removed. It is
	// empty for a search of every book.
	Book string

	// Ranges are the passages asked for, in the order given. No ranges means
	// the whole book.
	Ranges []Range

	// Search is the text after "/", or "" when this is not a search.
	Search string

	// IsSearch is true when the input had a "/", even with nothing after it.
	IsSearch bool
}

// ParseAll parses one reference, or several separated by ";". A reference
// after the first may leave out the book to mean the previous one:
// "John 3:16; 4:1" is John 3:16 and John 4:1.
func ParseAll(input string) ([]Reference, error) {
	if strings.TrimSpace(input) == "" {
		return nil, ErrEmpty
	}

	var refs []Reference
	for part := range strings.SplitSeq(input, ";") {
		ref, err := parse(part)
		if err != nil {
			return nil, err
		}

		if ref.Book == "" && !ref.IsSearch {
			if len(refs) == 0 || refs[len(refs)-1].Book == "" {
				return nil, syntaxError(part, "missing book")
			}

			ref.Book = refs[len(refs)-1].Book
		}

		refs = append(refs, ref)
	}

	return refs, nil
}

func syntaxError(input, problem string) error {
	return fmt.Errorf("%w: %q: %s", ErrSyntax, strings.TrimSpace(input), problem)
}

// parse parses one reference, allowing the book to be missing.
func parse(input string) (Reference, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return Reference{}, ErrEmpty
	}

	var ref Reference
	loc := input
	if before, after, ok := strings.Cut(input, "/"); ok {
		loc = strings.TrimSpace(before)
		ref.Search = strings.TrimSpace(after)
		ref.IsSearch = true
		if ref.Search == "" {
			return Reference{}, syntaxError(input, `nothing to search for after "/"`)
		}
	}

	if loc == "" {
		return ref, nil
	}

	// A locator on its own, with no book: "4:1" in "John 3:16; 4:1".
	if isDigit(rune(loc[0])) {
		if ranges, err := parseLocator(loc); err == nil {
			ref.Ranges = ranges
			return ref, nil
		}
	}

	book, locator := splitBook(loc)
	if strings.ContainsAny(book, ":-,") {
		return Reference{}, syntaxError(input, fmt.Sprintf("%q is not a book or a chapter", book))
	}

	ref.Book = book
	if locator == "" {
		return ref, nil
	}

	ranges, err := parseLocator(locator)
	if err != nil {
		return Reference{}, syntaxError(input, err.Error())
	}

	ref.Ranges = ranges
	return ref, nil
}

// splitBook splits loc where the book ends: at the first space or ":" that is
// followed, after any more spaces or colons, by a digit. "1 Cor 13:4" splits
// into "1 Cor" and "13:4"; the space after "1" is followed by "Cor".
func splitBook(loc string) (book, locator string) {
	for i, r := range loc {
		if i == 0 || !(unicode.IsSpace(r) || r == ':') {
			continue
		}

		rest := strings.TrimLeftFunc(loc[i:], func(r rune) bool {
			return unicode.IsSpace(r) || r == ':'
		})
		if rest != "" && isDigit(rune(rest[0])) {
			return strings.TrimSpace(loc[:i]), rest
		}
	}

	return loc, ""
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// scanner reads a locator such as "3:16-18,21".
type scanner struct {
	s   string
	pos int
}

func (sc *scanner) skipSpace() {
	for sc.pos < len(sc.s) && (sc.s[sc.pos] == ' ' || sc.s[sc.pos] == '\t') {
		sc.pos++
	}
}

// peek returns the next non-space byte, or 0 at the end.
func (sc *scanner) peek() byte {
	sc.skipSpace()
	if sc.pos == len(sc.s) {
		return 0
	}

	return sc.s[sc.pos]
}

// accept consumes c if it comes next.
func (sc *scanner) accept(c byte) bool {
	if sc.peek() == c {
		sc.pos++
		return true
	}

	return false
}

// number reads a chapter or verse number; what names it in errors.
func (sc *scanner) number(what, after string) (int, error) {
	sc.skipSpace()
	start := sc.pos
	for sc.pos < len(sc.s) && isDigit(rune(sc.s[sc.pos])) {
		sc.pos++
	}

	digits := sc.s[start:sc.pos]
	switch {
	case digits == "" && after == "":
		return 0, fmt.Errorf("expected a %s number", what)
	case digits == "":
		return 0, fmt.Errorf("expected a %s number after %q", what, after)
	case len(digits) > maxDigits:
		return 0, fmt.Errorf("%s number %s is too large", what, digits)
	}

	n := 0
	for _, d := range digits {
		n = n*10 + int(d-'0')
	}

	if n == 0 {
		return 0, fmt.Errorf("there is no %s 0", what)
	}

	return n, nil
}

func less(a, b Pos) bool {
	return a.Chapter < b.Chapter || (a.Chapter == b.Chapter && a.Verse < b.Verse)
}

// parseLocator parses everything after the book.
func parseLocator(s string) ([]Range, error) {
	sc := &scanner{s: s}
	ch, err := sc.number("chapter", "")
	if err != nil {
		return nil, err
	}

	var ranges []Range
	switch {
	case sc.accept('-'):
		// Chapters, possibly ending at a verse: 1-2, 1-2:3.
		to := Pos{}
		if to.Chapter, err = sc.number("chapter", "-"); err != nil {
			return nil, err
		}

		if sc.accept(':') {
			if to.Verse, err = sc.number("verse", ":"); err != nil {
				return nil, err
			}
		}

		if to.Chapter < ch {
			return nil, fmt.Errorf("chapter %d comes after chapter %d", ch, to.Chapter)
		}

		ranges = append(ranges, Range{Pos{ch, 0}, to})
	case sc.accept(':'):
		after := ":"
		for {
			from := Pos{Chapter: ch}
			if from.Verse, err = sc.number("verse", after); err != nil {
				return nil, err
			}

			to := from
			if sc.accept('-') {
				n, err := sc.number("verse", "-")
				if err != nil {
					return nil, err
				}

				to.Verse = n
				if sc.accept(':') {
					// The number after "-" was a chapter: 1:31-2:3.
					to.Chapter = n
					if to.Verse, err = sc.number("verse", ":"); err != nil {
						return nil, err
					}

					ch = to.Chapter
				}

				if less(to, from) {
					return nil, fmt.Errorf(
						"%d:%d comes after %d:%d",
						from.Chapter, from.Verse, to.Chapter, to.Verse,
					)
				}
			}

			ranges = append(ranges, Range{from, to})
			if !sc.accept(',') {
				break
			}

			after = ","
		}
	default:
		ranges = append(ranges, Range{Pos{ch, 0}, Pos{ch, 0}})
	}

	if c := sc.peek(); c != 0 {
		return nil, fmt.Errorf("unexpected %q", sc.s[sc.pos:])
	}

	return ranges, nil
}
