package store_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/store"
)

// A small data set with the awkward cases of the real one:
//
//   - aaa: Genesis 1:1-3 and 2:1-2, then Exodus 1:1, 1:3 and 2:1 (Exod 1:2 is
//     missing, like Matt 17:21 in the BSB).
//   - apo: the Acts of John, starting at chapter 18, and the Gospel of Peter,
//     whose chapter 2 starts at verse 3.
//   - zzz is in the manifest but never loaded.
func newFixture(t *testing.T) *store.Store {
	t.Helper()

	en := manifest.Language{Code: "en", Name: "English"}
	m := &manifest.Manifest{Editions: []manifest.Edition{
		{Code: "aaa", Name: "English Bible", Language: en, File: "aaa.tsv"},
		{Code: "apo", Name: "Apocrypha", Language: en, File: "apo.tsv"},
		{Code: "zzz", Name: "Not loaded", Language: en, File: "zzz.tsv"},
	}}

	row := func(line int, osisID, name, code string, order, chapter, verse int) manifest.Row {
		return manifest.Row{
			Line: line, OSISID: osisID, BookName: name, BookShortCode: code, BookOrder: order,
			Chapter: chapter, Verse: verse, Text: fmt.Sprintf("%s %d:%d", osisID, chapter, verse),
		}
	}

	rows := map[string][]manifest.Row{
		"aaa": {
			row(1, "Gen", "Genesis", "Gn", 1, 1, 1),
			row(2, "Gen", "Genesis", "Gn", 1, 1, 2),
			row(3, "Gen", "Genesis", "Gn", 1, 1, 3),
			row(4, "Gen", "Genesis", "Gn", 1, 2, 1),
			row(5, "Gen", "Genesis", "Gn", 1, 2, 2),
			row(6, "Exod", "Exodus", "Ex", 2, 1, 1),
			row(7, "Exod", "Exodus", "Ex", 2, 1, 3),
			row(8, "Exod", "Exodus", "Ex", 2, 2, 1),
		},
		"apo": {
			row(1, "ActsJohn", "Acts of John", "AJn", 1, 18, 1),
			row(2, "ActsJohn", "Acts of John", "AJn", 1, 18, 2),
			row(3, "ActsJohn", "Acts of John", "AJn", 1, 19, 1),
			row(4, "GosPet", "Gospel of Peter", "GPet", 2, 1, 1),
			row(5, "GosPet", "Gospel of Peter", "GPet", 2, 1, 2),
			row(6, "GosPet", "Gospel of Peter", "GPet", 2, 2, 3),
			row(7, "GosPet", "Gospel of Peter", "GPet", 2, 2, 4),
		},
	}

	s, err := store.New(m, rows)
	require.NoError(t, err)
	require.NotNil(t, s)

	return s
}

func edition(t *testing.T, s *store.Store, code string) *store.Edition {
	t.Helper()

	ed, err := s.Edition(code)
	require.NoError(t, err)
	require.NotNil(t, ed)

	return ed
}

func book(t *testing.T, s *store.Store, code, osisID string) *store.Book {
	t.Helper()

	b, err := edition(t, s, code).Book(osisID)
	require.NoError(t, err)
	require.NotNil(t, b)

	return b
}

func ref(chapter, verse int) store.Ref {
	return store.Ref{Chapter: chapter, Verse: verse}
}

// refs lists the chapter:verse of each verse, to compare results briefly.
func refs(verses []store.Verse) []string {
	out := make([]string, len(verses))
	for i, v := range verses {
		out[i] = fmt.Sprintf("%d:%d", v.Chapter, v.Number)
	}

	return out
}

func TestNewUnknownEdition(t *testing.T) {
	m := &manifest.Manifest{Editions: []manifest.Edition{{Code: "aaa", File: "aaa.tsv"}}}

	_, err := store.New(m, map[string][]manifest.Row{"bbb": nil})

	require.ErrorIs(t, err, store.ErrUnknownEdition)
	require.Contains(t, err.Error(), `"bbb"`)
}

func TestEdition(t *testing.T) {
	s := newFixture(t)

	ed := edition(t, s, "aaa")
	require.Equal(t, "English Bible", ed.Manifest.Name)

	_, err := s.Edition("zzz")
	require.ErrorIs(t, err, store.ErrEditionNotLoaded)
	require.Contains(t, err.Error(), `"zzz"`)

	_, err = s.Edition("nope")
	require.ErrorIs(t, err, store.ErrUnknownEdition)
	require.Contains(t, err.Error(), `"nope"`)
}

func TestBookStructure(t *testing.T) {
	s := newFixture(t)
	ed := edition(t, s, "aaa")

	var ids []string
	for _, b := range ed.Books {
		ids = append(ids, b.OSISID)
	}
	require.Equal(t, []string{"Gen", "Exod"}, ids, "books in book order")

	gen := book(t, s, "aaa", "Gen")
	require.Equal(t, "Genesis", gen.Name)
	require.Equal(t, "Gn", gen.ShortCode)
	require.Equal(t, 1, gen.Order)
	require.Equal(t, []string{"1:1", "1:2", "1:3", "2:1", "2:2"}, refs(gen.Verses))
	require.Equal(t, "Gen 1:1", gen.Verses[0].Text)

	require.Len(t, gen.Chapters, 2)
	require.Equal(t, 1, gen.Chapters[0].Number)
	require.Equal(t, []string{"1:1", "1:2", "1:3"}, refs(gen.Chapters[0].Verses))
	require.Equal(t, 2, gen.Chapters[1].Number)
	require.Equal(t, []string{"2:1", "2:2"}, refs(gen.Chapters[1].Verses))

	// A chapter's verses are a window onto the book's, not a copy.
	require.Same(t, &gen.Verses[3], &gen.Chapters[1].Verses[0])
}

func TestBookLookup(t *testing.T) {
	s := newFixture(t)
	ed := edition(t, s, "aaa")

	b, err := ed.Book("Exod")
	require.NoError(t, err)
	require.Equal(t, "Exodus", b.Name)

	for _, id := range []string{"Lev", "gen", "Gen ", ""} {
		_, err := ed.Book(id)
		require.ErrorIs(t, err, store.ErrUnknownBook, "Book(%q): the match is exact", id)
		require.Contains(t, err.Error(), fmt.Sprintf("%q", id))
	}
}

func TestChapter(t *testing.T) {
	s := newFixture(t)
	acts := book(t, s, "apo", "ActsJohn")

	ch, err := acts.Chapter(18)
	require.NoError(t, err)
	require.Equal(t, []string{"18:1", "18:2"}, refs(ch.Verses))

	for _, n := range []int{1, 17, 20, 0, -1} {
		_, err := acts.Chapter(n)
		require.ErrorIs(t, err, store.ErrUnknownChapter, "chapter %d", n)
		require.Contains(t, err.Error(), `"ActsJohn"`)
		require.Contains(t, err.Error(), fmt.Sprint(n))
	}
}

func TestVerse(t *testing.T) {
	s := newFixture(t)
	pet := book(t, s, "apo", "GosPet")

	v, err := pet.Verse(store.Ref{Chapter: 2, Verse: 3})
	require.NoError(t, err)
	require.Equal(t, "GosPet 2:3", v.Text)

	_, err = pet.Verse(store.Ref{Chapter: 2, Verse: 1})
	require.ErrorIs(t, err, store.ErrUnknownVerse, "chapter 2 starts at verse 3")
	require.Contains(t, err.Error(), `"GosPet"`)

	_, err = pet.Verse(store.Ref{Chapter: 3, Verse: 1})
	require.ErrorIs(t, err, store.ErrUnknownChapter)

	exod := book(t, s, "aaa", "Exod")
	_, err = exod.Verse(store.Ref{Chapter: 1, Verse: 2})
	require.ErrorIs(t, err, store.ErrUnknownVerse, "Exod 1:2 is missing from the data")
}

func TestBetween(t *testing.T) {
	s := newFixture(t)
	gen := book(t, s, "aaa", "Gen")
	exod := book(t, s, "aaa", "Exod")
	pet := book(t, s, "apo", "GosPet")
	acts := book(t, s, "apo", "ActsJohn")

	tests := []struct {
		name     string
		book     *store.Book
		from, to store.Ref
		want     []string
	}{
		{"one verse", gen, ref(1, 2), ref(1, 2), []string{"1:2"}},
		{"within a chapter", gen, ref(1, 1), ref(1, 3), []string{"1:1", "1:2", "1:3"}},
		{"across chapters", gen, ref(1, 3), ref(2, 1), []string{"1:3", "2:1"}},
		{"a whole chapter", gen, ref(2, 0), ref(2, 0), []string{"2:1", "2:2"}},
		{"whole chapters", gen, ref(1, 0), ref(2, 0), []string{"1:1", "1:2", "1:3", "2:1", "2:2"}},
		{"from a chapter's start to a verse", gen, ref(1, 0), ref(2, 1), []string{"1:1", "1:2", "1:3", "2:1"}},
		{"over a missing verse", exod, ref(1, 1), ref(1, 3), []string{"1:1", "1:3"}},
		{"ends that do not exist", exod, ref(1, 2), ref(1, 9), []string{"1:3"}},
		{"verses numbered across chapters", pet, ref(1, 2), ref(2, 3), []string{"1:2", "2:3"}},
		{"a book starting at chapter 18", acts, ref(1, 0), ref(18, 0), []string{"18:1", "18:2"}},
		{"nothing in range", gen, ref(3, 0), ref(4, 0), []string{}},
		{"backwards", gen, ref(2, 1), ref(1, 3), []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, refs(tt.book.Between(tt.from, tt.to)))
		})
	}
}

func TestBetweenIsASubSlice(t *testing.T) {
	s := newFixture(t)
	gen := book(t, s, "aaa", "Gen")

	got := gen.Between(ref(1, 3), ref(2, 1))
	require.Same(t, &gen.Verses[2], &got[0], "Between should not copy verses")
	require.Equal(t, len(got), cap(got), "an append must not overwrite the book's verses")
}

// Run with the race detector (task test:race): a store must be safe to read
// from many goroutines at once.
func TestConcurrentReads(t *testing.T) {
	s := newFixture(t)

	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for range 100 {
				ed, err := s.Edition("aaa")
				if err != nil {
					t.Error(err)
					return
				}

				gen, err := ed.Book("Gen")
				if err != nil {
					t.Error(err)
					return
				}

				if got := gen.Between(ref(1, 1), ref(2, 2)); len(got) != 5 {
					t.Errorf("Between: got %d verses, want 5", len(got))
					return
				}

				if _, err := gen.Verse(ref(2, 2)); err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}

	wg.Wait()
}
