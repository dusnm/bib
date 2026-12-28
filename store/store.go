// Package store holds the editions in memory and answers reference lookups.
//
// The structure is edition → books → chapters → verses, all kept in the order
// of the TSV files (which is book order, then chapter, then verse). A book's
// verses are stored once, in Book.Verses; each Chapter.Verses is a sub-slice of
// it, so a passage that crosses chapters can be a sub-slice too, with no
// copying.
//
// Chapter and verse numbers are the ones in the data and are not assumed to
// start at 1 or to be continuous: the Acts of John starts at chapter 18, the
// Gospel of Peter numbers its verses across chapters (chapter 2 starts at
// verse 3), and the BSB leaves out some verses (there is no Matt 17:21). Look
// verses up by number, never by index.
//
// A Store is read-only once New or Load returns, so any number of goroutines
// may read it at the same time without locking. Callers must not modify the
// slices it hands out.
//
// Lookup errors wrap one of the sentinel errors below and follow the message
// style of package validate: say what was asked for, quoting what the caller
// passed in, e.g. `chapter not found: book "Gen", chapter 51` or
// `edition not loaded: edition "nsp"`.
package store

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/dusnm/bib/fold"
	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/validate"
)

// Sentinel errors, one per kind of failed lookup.
var (
	ErrUnknownEdition   = errors.New("unknown edition")
	ErrEditionNotLoaded = errors.New("edition not loaded")
	ErrUnknownBook      = errors.New("unknown book")
	ErrUnknownChapter   = errors.New("chapter not found")
	ErrUnknownVerse     = errors.New("verse not found")
)

// Ref is a position within one book: a chapter and a verse.
type Ref struct {
	Chapter int
	Verse   int
}

// Verse is one verse of a book.
type Verse struct {
	Chapter int
	Number  int
	Text    string

	// folded is Text lowercased and without diacritics, for searching.
	folded string
}

// Chapter is one chapter of a book. Verses is a sub-slice of the book's
// Verses, in verse order.
type Chapter struct {
	Number int
	Verses []Verse
}

// Book is one book of an edition.
type Book struct {
	OSISID    string
	Name      string
	ShortCode string
	Order     int

	// Verses holds every verse of the book, in order.
	Verses []Verse

	// Chapters holds the book's chapters in order. Each one's Verses is a
	// sub-slice of Verses above.
	Chapters []Chapter
}

// Edition is one loaded edition and its books, in book order.
type Edition struct {
	// Manifest is the edition's entry in manifest.json: name, language,
	// sources and licences.
	Manifest *manifest.Edition

	// Books holds the edition's books in book order.
	Books []Book
}

// Store holds the loaded editions.
type Store struct {
	m        *manifest.Manifest
	editions []*Edition
}

// New builds a store from a manifest and already loaded rows. rows maps an
// edition code to that edition's rows, in file order; only the editions in
// rows are loaded, and every key of rows must be an edition in m
// (ErrUnknownEdition otherwise).
//
// New does not validate the rows: it expects data that package validate
// accepts. Load validates before calling it.
func New(m *manifest.Manifest, rows map[string][]manifest.Row) (*Store, error) {
	s := &Store{m: m}
	for code := range rows {
		if _, ok := m.Edition(code); !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownEdition, code)
		}
	}

	// Keep the editions in manifest order, whatever the map's order.
	for idx := range m.Editions {
		ed := &m.Editions[idx]
		edRows, ok := rows[ed.Code]
		if !ok {
			continue
		}

		s.editions = append(s.editions, newEdition(ed, edRows))
	}

	return s, nil
}

// newEdition groups rows, which are in book, chapter and verse order, into
// books and chapters. Every book's verses go into one slice, and its chapters
// are sub-slices of that.
func newEdition(m *manifest.Edition, rows []manifest.Row) *Edition {
	ed := &Edition{Manifest: m}
	for start := 0; start < len(rows); {
		end := start
		for end < len(rows) && rows[end].OSISID == rows[start].OSISID {
			end++
		}

		ed.Books = append(ed.Books, newBook(rows[start:end]))
		start = end
	}

	return ed
}

// newBook builds one book from its rows, which all share an osis_id.
func newBook(rows []manifest.Row) Book {
	first := rows[0]
	book := Book{
		OSISID:    first.OSISID,
		Name:      first.BookName,
		ShortCode: first.BookShortCode,
		Order:     first.BookOrder,
		Verses:    make([]Verse, len(rows)),
	}

	for idx, row := range rows {
		book.Verses[idx] = Verse{
			Chapter: row.Chapter,
			Number:  row.Verse,
			Text:    row.Text,
			folded:  fold.String(row.Text),
		}
	}

	for start := 0; start < len(book.Verses); {
		end := start
		for end < len(book.Verses) && book.Verses[end].Chapter == book.Verses[start].Chapter {
			end++
		}

		book.Chapters = append(book.Chapters, Chapter{
			Number: book.Verses[start].Chapter,
			// The full slice expression caps the capacity, so an append to a
			// chapter can never overwrite the next chapter's verses.
			Verses: book.Verses[start:end:end],
		})
		start = end
	}

	return book
}

// Load reads the manifest and the named editions from fsys, validates them
// and builds a store. With no codes it loads every edition in the manifest;
// the CLI loads only the editions it is asked for.
//
// An unknown code is ErrUnknownEdition. The loaded editions are validated as a
// set with validate.Validate, on a manifest that lists only those editions, so
// that checks across editions (book order, names within a language) run among
// the loaded ones. A validation failure is returned as is, so errors.Is works
// with the validate sentinel errors.
func Load(fsys fs.FS, codes ...string) (*Store, error) {
	m, err := manifest.LoadManifest(fsys)
	if err != nil {
		return nil, err
	}

	if len(codes) == 0 {
		for _, ed := range m.Editions {
			codes = append(codes, ed.Code)
		}
	}

	// Validate on a manifest that lists only the loaded editions, so that the
	// checks across editions run among those.
	loaded := &manifest.Manifest{Headers: m.Headers}
	rows := make(map[string][]manifest.Row)
	for _, code := range codes {
		ed, ok := m.Edition(code)
		if !ok {
			return nil, fmt.Errorf(
				"%w: %q",
				ErrUnknownEdition,
				code,
			)
		}

		edRows, err := manifest.LoadRows(fsys, m, ed.Code)
		if err != nil {
			return nil, err
		}

		if _, dup := rows[ed.Code]; dup {
			continue
		}

		rows[ed.Code] = edRows
		loaded.Editions = append(loaded.Editions, *ed)
	}

	if err = validate.Validate(fsys, loaded, rows); err != nil {
		return nil, err
	}

	return New(m, rows)
}

// Edition returns the loaded edition with the given code. A code that is not
// in the manifest is ErrUnknownEdition; one that is in the manifest but was not
// loaded is ErrEditionNotLoaded.
func (s *Store) Edition(code string) (*Edition, error) {
	for _, ed := range s.editions {
		if ed.Manifest.Code == code {
			return ed, nil
		}
	}

	if _, ok := s.m.Edition(code); ok {
		return nil, fmt.Errorf("%w: edition %q", ErrEditionNotLoaded, code)
	}

	return nil, fmt.Errorf("%w: edition %q", ErrUnknownEdition, code)
}

// Book returns the book with the given osis_id, e.g. "Gen", or
// ErrUnknownBook. The match is exact; resolving what a user types (names,
// prefixes, diacritics) is package books' job.
func (e *Edition) Book(osisID string) (*Book, error) {
	for idx := range e.Books {
		if e.Books[idx].OSISID == osisID {
			return &e.Books[idx], nil
		}
	}

	return nil, fmt.Errorf("%w: book %q", ErrUnknownBook, osisID)
}

func chapterNotFound(book string, chapter int) error {
	return fmt.Errorf("%w: book %q, chapter %d", ErrUnknownChapter, book, chapter)
}

// Chapter returns the chapter with the given number, or ErrUnknownChapter.
func (b *Book) Chapter(number int) (*Chapter, error) {
	for idx := range b.Chapters {
		if b.Chapters[idx].Number == number {
			return &b.Chapters[idx], nil
		}
	}

	return nil, chapterNotFound(b.OSISID, number)
}

// index returns the position of the verse at ref in b.Verses.
func (b *Book) index(ref Ref) (int, error) {
	if _, err := b.Chapter(ref.Chapter); err != nil {
		return 0, err
	}

	for idx, v := range b.Verses {
		if v.Chapter == ref.Chapter && v.Number == ref.Verse {
			return idx, nil
		}
	}

	return 0, fmt.Errorf(
		"%w: book %q, chapter %d, verse %d",
		ErrUnknownVerse, b.OSISID, ref.Chapter, ref.Verse,
	)
}

// Verse returns the verse at ref, or ErrUnknownChapter or ErrUnknownVerse.
func (b *Book) Verse(ref Ref) (*Verse, error) {
	idx, err := b.index(ref)
	if err != nil {
		return nil, err
	}

	return &b.Verses[idx], nil
}

// Between returns the verses whose chapter and verse numbers lie between from
// and to, both included, whether or not the ends exist. A verse number of 0
// in from means the start of its chapter; in to, the end of its chapter. It is
// for comparing editions whose versification differs, where an end that one
// edition has may be missing in another. The result may be empty.
func (b *Book) Between(from, to Ref) []Verse {
	after := func(v Verse, r Ref) bool {
		return v.Chapter > r.Chapter || (v.Chapter == r.Chapter && r.Verse != 0 && v.Number > r.Verse)
	}
	before := func(v Verse, r Ref) bool {
		return v.Chapter < r.Chapter || (v.Chapter == r.Chapter && v.Number < r.Verse)
	}

	i := 0
	for i < len(b.Verses) && before(b.Verses[i], from) {
		i++
	}

	j := i
	for j < len(b.Verses) && !after(b.Verses[j], to) {
		j++
	}

	return b.Verses[i:j:j]
}
