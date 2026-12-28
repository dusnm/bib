package validate_test

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/validate"
)

// fixture is a small, valid data set: two English editions (a Bible and an
// apocrypha) and one Serbian Bible. Each test changes one thing in a fresh copy.
type fixture struct {
	fs   fstest.MapFS
	m    *manifest.Manifest
	rows map[string][]manifest.Row
}

func (f fixture) ed(code string) *manifest.Edition {
	for i := range f.m.Editions {
		if f.m.Editions[i].Code == code {
			return &f.m.Editions[i]
		}
	}
	panic("no edition " + code)
}

func newFixture() fixture {
	en := manifest.Language{Code: "en", Name: "English"}
	sr := manifest.Language{Code: "sr", Name: "Srpski"}

	return fixture{
		fs: fstest.MapFS{
			"licenses/Unlicense.txt":    {Data: []byte("Unlicense")},
			"licenses/CC-BY-SA-4.0.txt": {Data: []byte("CC BY-SA 4.0")},
			"sources/a.txt":             {Data: []byte("evidence a")},
			"sources/b.txt":             {Data: []byte("evidence b")},
			"sources/c.txt":             {Data: []byte("evidence c")},
		},
		m: &manifest.Manifest{
			Headers: []string{
				"osis_id", "book_name", "book_short_code", "book_order",
				"chapter_number", "verse_number", "verse_text",
			},
			Editions: []manifest.Edition{
				{
					Code: "aaa", Name: "English Bible", Language: en, File: "aaa.tsv", Rows: 3,
					Sources: []manifest.Source{{
						Title:    "A",
						URL:      "https://example.com/a",
						License:  manifest.License{Code: "Unlicense", File: "licenses/Unlicense.txt"},
						Evidence: []string{"sources/a.txt"},
					}},
				},
				{
					Code: "bbb", Name: "Srpska Biblija", Language: sr, File: "bbb.tsv", Rows: 3,
					Sources: []manifest.Source{{
						Title:    "B",
						URL:      "https://example.com/b",
						License:  manifest.License{Code: "CC-BY-SA-4.0", File: "licenses/CC-BY-SA-4.0.txt"},
						Evidence: []string{"sources/b.txt"},
					}},
				},
				{
					Code: "apo", Name: "Apocrypha", Language: en, File: "apo.tsv", Rows: 2,
					Sources: []manifest.Source{
						{
							Books:    []string{"GosThom"},
							Title:    "Gospel of Thomas",
							URL:      "https://example.com/thomas",
							License:  manifest.License{Code: "public-domain"},
							Evidence: []string{"sources/c.txt"},
						},
						{
							Books:    []string{"GosPet"},
							Title:    "Gospel of Peter",
							URL:      "https://example.com/peter",
							License:  manifest.License{Code: "public-domain"},
							Evidence: []string{"sources/c.txt"},
						},
					},
				},
			},
		},
		// Line skips a number in each edition, as it would after a verse
		// spanning two lines, so checks must report Row.Line and not the
		// row's index.
		rows: map[string][]manifest.Row{
			"aaa": {
				{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1, Text: "In the beginning."},
				{Line: 2, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 2, Text: "And the earth."},
				{Line: 4, OSISID: "Exod", BookName: "Exodus", BookShortCode: "Exod", BookOrder: 2, Chapter: 1, Verse: 1, Text: "Now these are the names."},
			},
			"bbb": {
				{Line: 1, OSISID: "Gen", BookName: "Postanje", BookShortCode: "Post", BookOrder: 1, Chapter: 1, Verse: 1, Text: "U početku."},
				{Line: 2, OSISID: "Gen", BookName: "Postanje", BookShortCode: "Post", BookOrder: 1, Chapter: 1, Verse: 2, Text: "Zemlja."},
				{Line: 4, OSISID: "Exod", BookName: "Izlazak", BookShortCode: "Izl", BookOrder: 2, Chapter: 1, Verse: 1, Text: "Ovo su imena."},
			},
			"apo": {
				{Line: 1, OSISID: "GosThom", BookName: "Gospel of Thomas", BookShortCode: "GosThom", BookOrder: 1, Chapter: 1, Verse: 1, Text: "These are the hidden sayings."},
				{Line: 3, OSISID: "GosPet", BookName: "Gospel of Peter", BookShortCode: "GosPet", BookOrder: 2, Chapter: 1, Verse: 1, Text: "But of the Jews."},
			},
		},
	}
}

// Checks, as functions of the fixture, so test cases can name which one should
// report the problem.
var (
	checkEditions = func(f fixture) error { return validate.CheckEditions(f.m) }
	checkNames    = func(f fixture) error { return validate.CheckBookNames(f.m, f.rows) }
	checkOrder    = func(f fixture) error { return validate.CheckBookOrder(f.m, f.rows) }
	checkRows     = func(code string) func(fixture) error {
		return func(f fixture) error { return validate.CheckRows(f.ed(code), f.rows[code]) }
	}
	checkSources = func(code string) func(fixture) error {
		return func(f fixture) error { return validate.CheckSources(f.fs, f.ed(code), f.rows[code]) }
	}
)

func TestValidFixture(t *testing.T) {
	f := newFixture()

	require.NoError(t, validate.Validate(f.fs, f.m, f.rows))
	require.NoError(t, validate.CheckEditions(f.m))
	require.NoError(t, validate.CheckBookNames(f.m, f.rows))
	require.NoError(t, validate.CheckBookOrder(f.m, f.rows))

	for _, ed := range f.m.Editions {
		require.NoError(t, validate.CheckRows(f.ed(ed.Code), f.rows[ed.Code]), ed.Code)
		require.NoError(t, validate.CheckSources(f.fs, f.ed(ed.Code), f.rows[ed.Code]), ed.Code)
	}
}

func TestProblems(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(f fixture)
		check    func(f fixture) error // the specific check that must report it
		want     error
		contains []string // TSV problems name the file and line, manifest problems the edition and book
	}{
		// Editions
		{
			name:     "duplicate edition code",
			mutate:   func(f fixture) { f.ed("apo").Code = "aaa" },
			check:    checkEditions,
			want:     validate.ErrDuplicateEdition,
			contains: []string{"aaa"},
		},

		// Rows
		{
			name:     "empty verse text",
			mutate:   func(f fixture) { f.rows["aaa"][1].Text = "" },
			check:    checkRows("aaa"),
			want:     validate.ErrEmptyField,
			contains: []string{"aaa.tsv", "line 2", "verse_text"},
		},
		{
			name:     "empty short code",
			mutate:   func(f fixture) { f.rows["aaa"][2].BookShortCode = "" },
			check:    checkRows("aaa"),
			want:     validate.ErrEmptyField,
			contains: []string{"aaa.tsv", "line 4", "book_short_code"},
		},
		{
			name:     "empty osis_id",
			mutate:   func(f fixture) { f.rows["bbb"][2].OSISID = "" },
			check:    checkRows("bbb"),
			want:     validate.ErrEmptyField,
			contains: []string{"bbb.tsv", "line 4", "osis_id"},
		},
		{
			name:     "chapter zero",
			mutate:   func(f fixture) { f.rows["aaa"][2].Chapter = 0 },
			check:    checkRows("aaa"),
			want:     validate.ErrNonPositiveNumber,
			contains: []string{"aaa.tsv", "line 4", "chapter_number"},
		},
		{
			name:     "negative verse",
			mutate:   func(f fixture) { f.rows["apo"][0].Verse = -1 },
			check:    checkRows("apo"),
			want:     validate.ErrNonPositiveNumber,
			contains: []string{"apo.tsv", "line 1", "verse_number"},
		},
		{
			name: "book order zero",
			mutate: func(f fixture) {
				f.rows["aaa"][0].BookOrder = 0
				f.rows["aaa"][1].BookOrder = 0
			},
			check:    checkRows("aaa"),
			want:     validate.ErrNonPositiveNumber,
			contains: []string{"aaa.tsv", "line 1", "line 2", "book_order"},
		},
		{
			name:     "duplicate verse",
			mutate:   func(f fixture) { f.rows["aaa"][1].Verse = 1 },
			check:    checkRows("aaa"),
			want:     validate.ErrDuplicateVerse,
			contains: []string{"aaa.tsv", "line 2", "line 1"},
		},
		{
			name:     "book name differs between rows",
			mutate:   func(f fixture) { f.rows["aaa"][1].BookName = "Genesis II" },
			check:    checkRows("aaa"),
			want:     validate.ErrInconsistentBook,
			contains: []string{"aaa.tsv", "line 2"},
		},
		{
			name:     "short code differs between rows",
			mutate:   func(f fixture) { f.rows["bbb"][1].BookShortCode = "1Mo" },
			check:    checkRows("bbb"),
			want:     validate.ErrInconsistentBook,
			contains: []string{"bbb.tsv", "line 2"},
		},
		{
			name:     "book order differs between rows",
			mutate:   func(f fixture) { f.rows["aaa"][1].BookOrder = 3 },
			check:    checkRows("aaa"),
			want:     validate.ErrInconsistentBook,
			contains: []string{"aaa.tsv", "line 2"},
		},
		{
			name:     "two books share a book order",
			mutate:   func(f fixture) { f.rows["apo"][1].BookOrder = 1 },
			check:    checkRows("apo"),
			want:     validate.ErrDuplicateBookOrder,
			contains: []string{"apo.tsv", "line 3"},
		},
		{
			name:     "manifest row count too high",
			mutate:   func(f fixture) { f.ed("aaa").Rows = 4 },
			check:    checkRows("aaa"),
			want:     validate.ErrRowCountMismatch,
			contains: []string{"aaa"},
		},
		{
			name:     "manifest row count too low",
			mutate:   func(f fixture) { f.ed("apo").Rows = 1 },
			check:    checkRows("apo"),
			want:     validate.ErrRowCountMismatch,
			contains: []string{"apo"},
		},

		// Names and codes within a language
		{
			name: "two books share a short code in one edition",
			mutate: func(f fixture) {
				f.rows["aaa"][2].BookShortCode = "Gen"
			},
			check:    checkNames,
			want:     validate.ErrDuplicateShortCode,
			contains: []string{"Gen", "aaa.tsv", "line 1", "line 4"},
		},
		{
			name: "two books share a short code across editions of one language",
			mutate: func(f fixture) {
				f.rows["apo"][0].BookShortCode = "Exod"
			},
			check:    checkNames,
			want:     validate.ErrDuplicateShortCode,
			contains: []string{"Exod", "aaa.tsv", "line 4", "apo.tsv", "line 1"},
		},
		{
			name: "two books share a name across editions of one language",
			mutate: func(f fixture) {
				f.rows["apo"][1].BookName = "Exodus"
			},
			check:    checkNames,
			want:     validate.ErrDuplicateBookName,
			contains: []string{"Exodus", "aaa.tsv", "line 4", "apo.tsv", "line 3"},
		},

		// Book order across editions
		{
			name: "book order differs between editions",
			mutate: func(f fixture) {
				f.rows["bbb"][0].BookOrder = 3
				f.rows["bbb"][1].BookOrder = 3
			},
			check:    checkOrder,
			want:     validate.ErrBookOrderMismatch,
			contains: []string{"Gen", "aaa.tsv", "bbb.tsv", "line 1"},
		},

		// Sources and licences
		{
			name:     "book without a source",
			mutate:   func(f fixture) { f.ed("apo").Sources = f.ed("apo").Sources[:1] },
			check:    checkSources("apo"),
			want:     validate.ErrUncoveredBook,
			contains: []string{"apo", "GosPet"},
		},
		{
			name: "book covered by a whole-edition source and a book source",
			mutate: func(f fixture) {
				ed := f.ed("aaa")
				ed.Sources = append(ed.Sources, manifest.Source{
					Books: []string{"Gen"}, Title: "Extra", URL: "https://example.com/x",
					License:  manifest.License{Code: "public-domain"},
					Evidence: []string{"sources/a.txt"},
				})
			},
			check:    checkSources("aaa"),
			want:     validate.ErrBookCoveredTwice,
			contains: []string{"aaa", "Gen"},
		},
		{
			name:     "book named by two sources",
			mutate:   func(f fixture) { f.ed("apo").Sources[1].Books = []string{"GosPet", "GosThom"} },
			check:    checkSources("apo"),
			want:     validate.ErrBookCoveredTwice,
			contains: []string{"apo", "GosThom"},
		},
		{
			name: "source names a book that is not in the edition",
			mutate: func(f fixture) {
				f.ed("apo").Sources[0].Books = append(f.ed("apo").Sources[0].Books, "GosNic")
			},
			check:    checkSources("apo"),
			want:     validate.ErrUnknownSourceBook,
			contains: []string{"apo", "GosNic"},
		},
		{
			name:     "unknown licence code",
			mutate:   func(f fixture) { f.ed("bbb").Sources[0].License.Code = "CC-BY-4.0" },
			check:    checkSources("bbb"),
			want:     validate.ErrUnknownLicense,
			contains: []string{"bbb", "CC-BY-4.0"},
		},
		{
			name:     "licence file not in the file system",
			mutate:   func(f fixture) { delete(f.fs, "licenses/CC-BY-SA-4.0.txt") },
			check:    checkSources("bbb"),
			want:     validate.ErrMissingLicenseFile,
			contains: []string{"bbb", "licenses/CC-BY-SA-4.0.txt"},
		},
		{
			name:     "licence without a file",
			mutate:   func(f fixture) { f.ed("aaa").Sources[0].License.File = "" },
			check:    checkSources("aaa"),
			want:     validate.ErrMissingLicenseFile,
			contains: []string{"aaa", "Unlicense"},
		},
		{
			name:     "evidence file not in the file system",
			mutate:   func(f fixture) { f.ed("apo").Sources[1].Evidence = []string{"sources/missing.txt"} },
			check:    checkSources("apo"),
			want:     validate.ErrMissingEvidence,
			contains: []string{"apo", "sources/missing.txt"},
		},
		{
			name:     "no evidence listed",
			mutate:   func(f fixture) { f.ed("bbb").Sources[0].Evidence = nil },
			check:    checkSources("bbb"),
			want:     validate.ErrMissingEvidence,
			contains: []string{"bbb"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			tt.mutate(f)

			err := tt.check(f)
			require.ErrorIs(t, err, tt.want)
			for _, s := range tt.contains {
				require.Contains(t, err.Error(), s)
			}

			require.ErrorIs(t, validate.Validate(f.fs, f.m, f.rows), tt.want, "Validate must report it too")
		})
	}
}

func TestValidateMissingRows(t *testing.T) {
	f := newFixture()
	delete(f.rows, "bbb")

	err := validate.Validate(f.fs, f.m, f.rows)
	require.ErrorIs(t, err, validate.ErrMissingRows)
	require.Contains(t, err.Error(), "bbb")
}

func TestValidateReportsEveryProblem(t *testing.T) {
	f := newFixture()
	f.rows["aaa"][1].Verse = 1                         // duplicate verse in aaa
	f.ed("bbb").Sources[0].License.Code = "CC-BY-4.0"  // unknown licence in bbb
	f.rows["apo"][0].BookShortCode = "Exod"            // short code clash in English
	f.ed("apo").Sources[1].Evidence = []string{"nope"} // missing evidence in apo

	err := validate.Validate(f.fs, f.m, f.rows)
	for _, want := range []error{
		validate.ErrDuplicateVerse,
		validate.ErrUnknownLicense,
		validate.ErrDuplicateShortCode,
		validate.ErrMissingEvidence,
	} {
		require.ErrorIs(t, err, want)
	}
}

func TestCheckRowsReportsEveryBadRow(t *testing.T) {
	f := newFixture()
	f.rows["aaa"][0].Chapter = 0
	f.rows["aaa"][2].Chapter = -2

	err := validate.CheckRows(f.ed("aaa"), f.rows["aaa"])
	require.ErrorIs(t, err, validate.ErrNonPositiveNumber)

	joined, ok := err.(interface{ Unwrap() []error })
	require.True(t, ok, "CheckRows should return an errors.Join of one error per problem")

	count := 0
	for _, e := range joined.Unwrap() {
		if errors.Is(e, validate.ErrNonPositiveNumber) {
			count++
		}
	}
	require.Equal(t, 2, count, "one error per bad row")
	require.Contains(t, err.Error(), "line 1")
	require.Contains(t, err.Error(), "line 4")
}

func TestAllowedSharing(t *testing.T) {
	t.Run("same short code in different languages", func(t *testing.T) {
		f := newFixture()
		f.rows["bbb"][0].BookShortCode = "Gen" // English Gen is also "Gen"
		f.rows["bbb"][1].BookShortCode = "Gen"
		require.NoError(t, validate.Validate(f.fs, f.m, f.rows))
	})

	t.Run("same name in different languages", func(t *testing.T) {
		f := newFixture()
		f.rows["bbb"][2].BookName = "Exodus"
		require.NoError(t, validate.Validate(f.fs, f.m, f.rows))
	})

	t.Run("same book in two editions of one language", func(t *testing.T) {
		f := newFixture()
		f.m.Editions = append(f.m.Editions, manifest.Edition{
			Code: "ccc", Name: "Another English Bible", Language: manifest.Language{Code: "en", Name: "English"},
			File: "ccc.tsv", Rows: 1,
			Sources: []manifest.Source{{
				Title: "C", URL: "https://example.com/c",
				License:  manifest.License{Code: "public-domain"},
				Evidence: []string{"sources/c.txt"},
			}},
		})
		f.rows["ccc"] = []manifest.Row{
			{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1, Text: "In the beginning."},
		}
		require.NoError(t, validate.Validate(f.fs, f.m, f.rows))
	})

	t.Run("books that do not start at chapter or verse 1", func(t *testing.T) {
		f := newFixture()
		f.rows["apo"][0].Chapter = 18 // Acts of John starts at 18
		f.rows["apo"][1].Verse = 3    // Gospel of Peter numbers verses across chapters
		require.NoError(t, validate.Validate(f.fs, f.m, f.rows))
	})
}

// Two editions of one language with the same book names, where the second
// gives Exodus the short code "Gen". Every row of the second edition's Exodus
// finds its name already used by the same book in the first edition, so a
// check that stops at the name lookup never reaches the short code. This once
// passed unreported.
func TestShortCodeClashInSecondEditionWithSameNames(t *testing.T) {
	en := manifest.Language{Code: "en", Name: "English"}
	m := &manifest.Manifest{Editions: []manifest.Edition{
		{Code: "kjv", File: "kjv.tsv", Language: en},
		{Code: "bsb", File: "bsb.tsv", Language: en},
	}}
	rows := map[string][]manifest.Row{
		"kjv": {
			{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1, Text: "a"},
			{Line: 2, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 2, Text: "b"},
			{Line: 3, OSISID: "Exod", BookName: "Exodus", BookShortCode: "Exod", BookOrder: 2, Chapter: 1, Verse: 1, Text: "c"},
			{Line: 4, OSISID: "Exod", BookName: "Exodus", BookShortCode: "Exod", BookOrder: 2, Chapter: 1, Verse: 2, Text: "d"},
		},
		"bsb": {
			{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1, Text: "a"},
			{Line: 2, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 2, Text: "b"},
			{Line: 3, OSISID: "Exod", BookName: "Exodus", BookShortCode: "Gen", BookOrder: 2, Chapter: 1, Verse: 1, Text: "c"},
			{Line: 4, OSISID: "Exod", BookName: "Exodus", BookShortCode: "Gen", BookOrder: 2, Chapter: 1, Verse: 2, Text: "d"},
		},
	}

	err := validate.CheckBookNames(m, rows)

	require.ErrorIs(t, err, validate.ErrDuplicateShortCode)
	require.NotErrorIs(t, err, validate.ErrDuplicateBookName, "the names are shared by the same books, so they are fine")
	for _, s := range []string{`"Gen"`, `"Exod"`, "bsb.tsv", "line 3", "kjv.tsv", "line 1"} {
		require.Contains(t, err.Error(), s)
	}
}

// A clash is reported once per book, not once per verse of the book.
func TestCheckBookNamesReportsEachClashOnce(t *testing.T) {
	f := newFixture()
	// Give Exodus Genesis's name and code, and three verses instead of one.
	exod := f.rows["aaa"][2]
	exod.BookName, exod.BookShortCode = "Genesis", "Gen"
	f.rows["aaa"] = []manifest.Row{f.rows["aaa"][0], f.rows["aaa"][1], exod, exod, exod}
	f.rows["aaa"][3].Line, f.rows["aaa"][3].Verse = 5, 2
	f.rows["aaa"][4].Line, f.rows["aaa"][4].Verse = 6, 3

	err := validate.CheckBookNames(f.m, f.rows)
	require.Error(t, err)

	joined, ok := err.(interface{ Unwrap() []error })
	require.True(t, ok, "CheckBookNames should return its errors joined")

	var names, codes int
	for _, e := range joined.Unwrap() {
		switch {
		case errors.Is(e, validate.ErrDuplicateBookName):
			names++
		case errors.Is(e, validate.ErrDuplicateShortCode):
			codes++
		}
	}
	require.Equal(t, 1, names, "one name clash, however many verses the book has")
	require.Equal(t, 1, codes, "one short-code clash, however many verses the book has")
	require.Len(t, joined.Unwrap(), 2)
}
