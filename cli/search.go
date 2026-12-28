package cli

import (
	"errors"
	"fmt"

	"github.com/dusnm/bib/parseref"
	"github.com/dusnm/bib/store"
)

// ErrNoMatches: a search found nothing.
var ErrNoMatches = errors.New("no matches")

// search returns the rows of the verses that match ref.Search in the first
// edition, within ref's book and ranges, with -A and -B verses of context
// around each. Other editions show the verses at the same positions.
func (a *app) search(ref parseref.Reference) ([]row, error) {
	re, err := compileSearch(ref.Search)
	if err != nil {
		return nil, err
	}

	// The scope: every book, one book, or passages of one book.
	type scope struct {
		bks    []*store.Book
		verses []store.Verse // of the first edition
	}

	var scopes []scope
	switch {
	case ref.Book == "":
		for idx := range a.editions[0].Books {
			b := &a.editions[0].Books[idx]
			bks, _ := a.book(b.OSISID)
			scopes = append(scopes, scope{bks, b.Verses})
		}
	case len(ref.Ranges) == 0:
		bks, err := a.book(ref.Book)
		if err != nil {
			return nil, err
		}

		scopes = append(scopes, scope{bks, bks[0].Verses})
	default:
		bks, err := a.book(ref.Book)
		if err != nil {
			return nil, err
		}

		for _, r := range ref.Ranges {
			from := store.Ref{Chapter: r.From.Chapter, Verse: r.From.Verse}
			to := store.Ref{Chapter: r.To.Chapter, Verse: r.To.Verse}
			if err := checkEnds(bks[0], from, to); err != nil {
				return nil, err
			}

			scopes = append(scopes, scope{bks, bks[0].Between(from, to)})
		}
	}

	var rows []row
	for _, sc := range scopes {
		// Mark the matches and their context, then emit the marked verses.
		show := make([]bool, len(sc.verses))
		found := false
		for idx := range sc.verses {
			if !sc.verses[idx].Matches(re) {
				continue
			}

			found = true
			for j := max(0, idx-a.opts.before); j <= min(len(sc.verses)-1, idx+a.opts.after); j++ {
				show[j] = true
			}
		}

		if !found {
			continue
		}

		context := a.opts.before > 0 || a.opts.after > 0
		prev := -2
		for idx, ok := range show {
			if !ok {
				continue
			}

			v := sc.verses[idx]
			per := make([][]store.Verse, len(sc.bks))
			for e, b := range sc.bks {
				if b == nil {
					continue
				}

				if e == 0 {
					per[e] = sc.verses[idx : idx+1]
				} else if other, err := b.Verse(store.Ref{Chapter: v.Chapter, Verse: v.Number}); err == nil {
					per[e] = []store.Verse{*other}
				}
			}

			r := a.rows(sc.bks, per)[0]
			r.match = re
			// Separate groups that are not next to each other, as grep does,
			// but only when there is context to tell apart.
			r.gap = context && len(rows) > 0 && prev != idx-1
			rows = append(rows, r)
			prev = idx
		}
	}

	if len(rows) == 0 {
		return nil, fmt.Errorf("%w for %q", ErrNoMatches, ref.Search)
	}

	return rows, nil
}
