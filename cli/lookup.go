package cli

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"regexp/syntax"

	"github.com/dusnm/bib/fold"
	"github.com/dusnm/bib/parseref"
	"github.com/dusnm/bib/store"
)

// row is one verse position and its text in every selected edition. A nil
// entry in verses means the edition has no verse at that position.
type row struct {
	book    string // osis_id
	chapter int
	verse   int
	verses  []*store.Verse
	gap     bool           // print a "--" separator before this row (search context)
	match   *regexp.Regexp // highlight what it matches, for search results
}

// lookup prints every reference in input.
func (a *app) lookup(w io.Writer, input string) error {
	refs, err := parseref.ParseAll(input)
	if err != nil {
		return usageError{err}
	}

	var rows []row
	for _, ref := range refs {
		var got []row
		if ref.IsSearch {
			got, err = a.search(ref)
		} else {
			got, err = a.passage(ref)
		}

		if err != nil {
			return err
		}

		rows = append(rows, got...)
	}

	return a.render(w, rows)
}

// book resolves a book name in the first edition and returns the book in
// every edition, nil where an edition does not have it.
func (a *app) book(name string) ([]*store.Book, error) {
	first, err := a.resolver.Resolve(name)
	if err != nil {
		return nil, err
	}

	found := make([]*store.Book, len(a.editions))
	found[0] = first
	for idx, ed := range a.editions[1:] {
		if b, err := ed.Book(first.OSISID); err == nil {
			found[idx+1] = b
		}
	}

	return found, nil
}

// passage returns the rows of one reference.
func (a *app) passage(ref parseref.Reference) ([]row, error) {
	bks, err := a.book(ref.Book)
	if err != nil {
		return nil, err
	}

	if len(ref.Ranges) == 0 {
		return a.rows(bks, wholeBook(bks)), nil
	}

	var rows []row
	for _, r := range ref.Ranges {
		per, err := a.between(bks, r)
		if err != nil {
			return nil, err
		}

		rows = append(rows, a.rows(bks, per)...)
	}

	return rows, nil
}

func wholeBook(bks []*store.Book) [][]store.Verse {
	per := make([][]store.Verse, len(bks))
	for idx, b := range bks {
		if b != nil {
			per[idx] = b.Verses
		}
	}

	return per
}

// between returns, for every edition, the verses of r. With one edition both
// ends of r must exist. With several, editions may number verses differently,
// so it is enough for one edition to have something in the range.
func (a *app) between(bks []*store.Book, r parseref.Range) ([][]store.Verse, error) {
	from := store.Ref{Chapter: r.From.Chapter, Verse: r.From.Verse}
	to := store.Ref{Chapter: r.To.Chapter, Verse: r.To.Verse}

	per := make([][]store.Verse, len(bks))
	var firstErr error
	any := false
	for idx, b := range bks {
		if b == nil {
			continue
		}

		if err := checkEnds(b, from, to); err != nil {
			if firstErr == nil {
				firstErr = err
			}

			if len(bks) == 1 {
				return nil, err
			}
		}

		per[idx] = b.Between(from, to)
		any = any || len(per[idx]) > 0
	}

	if !any {
		if firstErr == nil {
			firstErr = fmt.Errorf("%w: %s", store.ErrUnknownVerse, formatRange(bks[0], r))
		}

		return nil, firstErr
	}

	return per, nil
}

// checkEnds checks that the chapters and verses named at both ends exist.
func checkEnds(b *store.Book, from, to store.Ref) error {
	for _, ref := range []store.Ref{from, to} {
		if ref.Verse == 0 {
			if _, err := b.Chapter(ref.Chapter); err != nil {
				return err
			}

			continue
		}

		if _, err := b.Verse(ref); err != nil {
			return err
		}
	}

	return nil
}

func formatRange(b *store.Book, r parseref.Range) string {
	pos := func(p parseref.Pos) string {
		if p.Verse == 0 {
			return fmt.Sprint(p.Chapter)
		}

		return fmt.Sprintf("%d:%d", p.Chapter, p.Verse)
	}

	if r.From == r.To {
		return fmt.Sprintf("%s %s", b.Name, pos(r.From))
	}

	return fmt.Sprintf("%s %s-%s", b.Name, pos(r.From), pos(r.To))
}

// rows lines up the verses of every edition by chapter and verse number.
// Each edition's verses are in order, so this is a merge.
func (a *app) rows(bks []*store.Book, per [][]store.Verse) []row {
	osis := ""
	for _, b := range bks {
		if b != nil {
			osis = b.OSISID
			break
		}
	}

	pos := make([]int, len(per))
	var rows []row
	for {
		// The smallest position not yet taken in any edition.
		best := -1
		var ch, v int
		for idx, vs := range per {
			if pos[idx] >= len(vs) {
				continue
			}

			cur := vs[pos[idx]]
			if best == -1 || cur.Chapter < ch || (cur.Chapter == ch && cur.Number < v) {
				best, ch, v = idx, cur.Chapter, cur.Number
			}
		}

		if best == -1 {
			return rows
		}

		r := row{book: osis, chapter: ch, verse: v, verses: make([]*store.Verse, len(per))}
		for idx, vs := range per {
			if pos[idx] < len(vs) && vs[pos[idx]].Chapter == ch && vs[pos[idx]].Number == v {
				r.verses[idx] = &vs[pos[idx]]
				pos[idx]++
			}
		}

		rows = append(rows, r)
	}
}

// compileSearch compiles a search pattern to match folded text.
func compileSearch(pattern string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(fold.Pattern(pattern))
	if err != nil {
		var syn *syntax.Error
		if errors.As(err, &syn) {
			return nil, usageError{fmt.Errorf("invalid search %q: %s", pattern, syn.Code)}
		}

		return nil, usageError{fmt.Errorf("invalid search %q: %w", pattern, err)}
	}

	return re, nil
}
