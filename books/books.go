// Package books turns what the user types into a book of an edition.
//
// A book can be named by its osis_id (Gen), its short code in the edition's
// language (Post), its full name (Postanje), one of its aliases from
// aliases.json (1. Mojsijeva, Song of Songs), or an unambiguous prefix of any
// of these. Case, diacritics, spaces and periods are ignored, so "1 kor",
// "1Kor" and "1. Korincanima" all name 1 Corinthians in nsp.
//
// An exact match wins over a prefix: "Jud" is Jude in dk, where it is Jude's
// short code, even though it is also a prefix of Judges. A prefix that fits
// several books is ErrAmbiguousBook, naming them.
package books

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"unicode"

	"github.com/dusnm/bib/fold"
	"github.com/dusnm/bib/store"
)

// AliasesFile is the name of the aliases file at the root of the data file
// system.
const AliasesFile = "aliases.json"

// Sentinel errors.
var (
	// ErrUnknownBook is store's, so errors.Is works across both packages.
	ErrUnknownBook = store.ErrUnknownBook

	// ErrAmbiguousBook: a prefix fits more than one book.
	ErrAmbiguousBook = errors.New("ambiguous book")

	// ErrInvalidAliases: aliases.json is not a JSON object of string lists.
	ErrInvalidAliases = errors.New("invalid aliases")
)

// Aliases maps an osis_id to other names for the book, in any language.
type Aliases map[string][]string

// LoadAliases reads AliasesFile from fsys.
func LoadAliases(fsys fs.FS) (Aliases, error) {
	b, err := fs.ReadFile(fsys, AliasesFile)
	if err != nil {
		return nil, err
	}

	var a Aliases
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, fmt.Errorf("%w: %s: invalid JSON", ErrInvalidAliases, AliasesFile)
	}

	return a, nil
}

// Key normalizes a name for matching: folded, with everything but letters
// and digits removed.
func Key(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}

		return -1
	}, fold.String(name))
}

// entry is one name of one book.
type entry struct {
	key  string
	book *store.Book
}

// Resolver resolves book names within one edition.
type Resolver struct {
	edition *store.Edition
	entries []entry
}

// NewResolver builds a resolver for ed. Aliases of books the edition does not
// have are ignored.
func NewResolver(ed *store.Edition, aliases Aliases) *Resolver {
	r := &Resolver{edition: ed}
	for idx := range ed.Books {
		b := &ed.Books[idx]
		names := append([]string{b.OSISID, b.ShortCode, b.Name}, aliases[b.OSISID]...)
		for _, name := range names {
			if k := Key(name); k != "" {
				r.entries = append(r.entries, entry{k, b})
			}
		}
	}

	return r
}

// Resolve returns the book that name names, or ErrUnknownBook or
// ErrAmbiguousBook.
func (r *Resolver) Resolve(name string) (*store.Book, error) {
	key := Key(name)
	code := r.edition.Manifest.Code
	if key == "" {
		return nil, fmt.Errorf("%w: %q in %s", ErrUnknownBook, name, code)
	}

	if found := r.match(func(k string) bool { return k == key }); len(found) == 1 {
		return found[0], nil
	} else if len(found) > 1 {
		return nil, ambiguous(name, code, found)
	}

	found := r.match(func(k string) bool { return strings.HasPrefix(k, key) })
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("%w: %q in %s", ErrUnknownBook, name, code)
	case 1:
		return found[0], nil
	default:
		return nil, ambiguous(name, code, found)
	}
}

// match returns the books with a name for which ok is true, in book order.
func (r *Resolver) match(ok func(key string) bool) []*store.Book {
	var found []*store.Book
	for _, e := range r.entries {
		if ok(e.key) && !slices.Contains(found, e.book) {
			found = append(found, e.book)
		}
	}

	return found
}

func ambiguous(name, code string, found []*store.Book) error {
	names := make([]string, len(found))
	for idx, b := range found {
		names[idx] = fmt.Sprintf("%s (%s)", b.Name, b.ShortCode)
	}

	return fmt.Errorf(
		"%w: %q in %s could be %s",
		ErrAmbiguousBook, name, code, strings.Join(names, ", "),
	)
}
