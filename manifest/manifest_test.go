package manifest_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/manifest"
)

var headers = []string{
	"osis_id", "book_name", "book_short_code", "book_order",
	"chapter_number", "verse_number", "verse_text",
}

const manifestJSON = `{
  "headers": [ "osis_id", "book_name", "book_short_code", "book_order", "chapter_number", "verse_number", "verse_text" ],
  "editions": [
    {
      "code": "nta",
      "name": "New Testament Apocrypha",
      "language": { "code": "en", "name": "English" },
      "file": "nta.tsv",
      "rows": 1,
      "notes": "Some notes.",
      "sources": [
        {
          "books": [ "GosThom" ],
          "title": "The Gospel of Thomas",
          "translator": "Samuel Zinner",
          "publisher": "Other Gospels",
          "url": "https://othergospels.com/thomas/",
          "license": { "code": "public-domain" },
          "evidence": [ "sources/othergospels.txt" ],
          "attribution": "Zinner, Samuel. The Gospel of Thomas.",
          "note": "Sayings as verses of chapter 1."
        }
      ]
    },
    {
      "code": "nsp",
      "name": "Novi srpski prevod",
      "language": { "code": "sr", "name": "Srpski" },
      "file": "nsp.tsv",
      "rows": 1,
      "sources": [
        {
          "title": "Biblica® Novi srpski prevod, slobodna prava™",
          "url": "https://ebible.org/srponstl/",
          "license": { "code": "CC-BY-SA-4.0", "file": "licenses/CC-BY-SA-4.0.txt" },
          "evidence": [ "sources/ebible-srponstl.txt" ],
          "attribution": "Line one\nLine two"
        }
      ]
    }
  ]
}`

func TestParseManifest(t *testing.T) {
	assert := require.New(t)

	got, err := manifest.ParseManifest(strings.NewReader(manifestJSON))
	assert.NoError(err)

	want := &manifest.Manifest{
		Headers: headers,
		Editions: []manifest.Edition{
			{
				Code:     "nta",
				Name:     "New Testament Apocrypha",
				Language: manifest.Language{Code: "en", Name: "English"},
				File:     "nta.tsv",
				Rows:     1,
				Notes:    "Some notes.",
				Sources: []manifest.Source{{
					Books:       []string{"GosThom"},
					Title:       "The Gospel of Thomas",
					Translator:  "Samuel Zinner",
					Publisher:   "Other Gospels",
					URL:         "https://othergospels.com/thomas/",
					License:     manifest.License{Code: "public-domain"},
					Evidence:    []string{"sources/othergospels.txt"},
					Attribution: "Zinner, Samuel. The Gospel of Thomas.",
					Note:        "Sayings as verses of chapter 1.",
				}},
			},
			{
				Code:     "nsp",
				Name:     "Novi srpski prevod",
				Language: manifest.Language{Code: "sr", Name: "Srpski"},
				File:     "nsp.tsv",
				Rows:     1,
				Sources: []manifest.Source{{
					Title:       "Biblica® Novi srpski prevod, slobodna prava™",
					URL:         "https://ebible.org/srponstl/",
					License:     manifest.License{Code: "CC-BY-SA-4.0", File: "licenses/CC-BY-SA-4.0.txt"},
					Evidence:    []string{"sources/ebible-srponstl.txt"},
					Attribution: "Line one\nLine two",
				}},
			},
		},
	}
	assert.Equal(want, got)
}

func TestParseManifestErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "cut short", input: `{"headers": [`, want: "invalid manifest: invalid JSON"},
		{name: "syntax error", input: `{"headers": [,]}`, want: "invalid manifest: invalid JSON"},
		{name: "not an object", input: `[]`, want: "invalid manifest: invalid JSON"},
		{name: "wrong type", input: `{"headers": "osis_id"}`, want: "invalid manifest: invalid JSON"},
		{name: "empty", input: "", want: "invalid manifest: invalid JSON"},
		{name: "data after the manifest", input: `{"headers": []} {"headers": []}`, want: "invalid manifest: invalid JSON"},
		{
			name:  "unknown top-level field",
			input: `{"headers": [], "editions": [], "extra": 1}`,
			want:  `invalid manifest: unknown field "extra"`,
		},
		{
			name:  "misspelled source field",
			input: `{"headers": [], "editions": [{"code": "x", "sources": [{"lisence": {"code": "x"}}]}]}`,
			want:  `invalid manifest: unknown field "lisence"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := manifest.ParseManifest(strings.NewReader(tt.input))

			require.ErrorIs(t, err, manifest.ErrInvalidManifest)
			require.Nil(t, m)
			require.Equal(t, tt.want, err.Error())
		})
	}
}

func TestLoadManifestNamesTheFile(t *testing.T) {
	for input, want := range map[string]string{
		`{"headers": [`:               "invalid manifest: manifest.json: invalid JSON",
		`{"headers": [], "extra": 1}`: `invalid manifest: manifest.json: unknown field "extra"`,
	} {
		fsys := fstest.MapFS{manifest.ManifestFile: {Data: []byte(input)}}

		_, err := manifest.LoadManifest(fsys)

		require.ErrorIs(t, err, manifest.ErrInvalidManifest)
		require.Equal(t, want, err.Error())
	}
}

func TestLoadManifest(t *testing.T) {
	assert := require.New(t)

	fsys := fstest.MapFS{
		manifest.ManifestFile: {Data: []byte(manifestJSON)},
	}

	got, err := manifest.LoadManifest(fsys)
	assert.NoError(err)
	assert.Equal(headers, got.Headers)
	assert.Len(got.Editions, 2)
}

func TestLoadManifestMissingFile(t *testing.T) {
	_, err := manifest.LoadManifest(fstest.MapFS{})

	require.ErrorIs(t, err, fs.ErrNotExist)
	require.Equal(t, "manifest.json: file does not exist", err.Error())
}

func TestManifestEdition(t *testing.T) {
	assert := require.New(t)

	m, err := manifest.ParseManifest(strings.NewReader(manifestJSON))
	assert.NoError(err)

	ed, ok := m.Edition("nsp")
	assert.True(ok)
	assert.Equal("Novi srpski prevod", ed.Name)
	assert.Equal("nsp.tsv", ed.File)

	_, ok = m.Edition("xyz")
	assert.False(ok)

	_, ok = m.Edition("")
	assert.False(ok)
}

func TestParseRows(t *testing.T) {
	tests := []struct {
		name    string
		headers []string
		input   string
		want    []manifest.Row
	}{
		{
			name:    "two rows",
			headers: headers,
			input: "Gen\tGenesis\tGen\t1\t1\t1\tIn the beginning God created the heaven and the earth.\n" +
				"Gen\tGenesis\tGen\t1\t1\t2\tAnd the earth was without form, and void.\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1,
					Text: "In the beginning God created the heaven and the earth."},
				{Line: 2, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 2,
					Text: "And the earth was without form, and void."},
			},
		},
		{
			name:    "no trailing newline",
			headers: headers,
			input:   "Rev\tRevelation\tRev\t66\t22\t21\tAmen.",
			want: []manifest.Row{
				{Line: 1, OSISID: "Rev", BookName: "Revelation", BookShortCode: "Rev", BookOrder: 66, Chapter: 22, Verse: 21, Text: "Amen."},
			},
		},
		{
			name:    "names with spaces and diacritics",
			headers: headers,
			input:   "1Cor\t1. Korinćanima\t1Kor\t46\t13\t4\tLjubav je strpljiva, ljubav je dobra.\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "1Cor", BookName: "1. Korinćanima", BookShortCode: "1Kor", BookOrder: 46, Chapter: 13, Verse: 4,
					Text: "Ljubav je strpljiva, ljubav je dobra."},
			},
		},
		{
			name:    "quoted field with doubled quotes",
			headers: headers,
			input:   "John\tJohn\tJohn\t43\t3\t16\t\"He said: \"\"Behold\"\".\"\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "John", BookName: "John", BookShortCode: "John", BookOrder: 43, Chapter: 3, Verse: 16,
					Text: `He said: "Behold".`},
			},
		},
		{
			name:    "quoted field containing a tab",
			headers: headers,
			input:   "John\tJohn\tJohn\t43\t1\t1\t\"a\tb\"\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "John", BookName: "John", BookShortCode: "John", BookOrder: 43, Chapter: 1, Verse: 1, Text: "a\tb"},
			},
		},
		{
			name:    "typographic quotes are not special",
			headers: headers,
			input:   "Gen\tPostanje\tPost\t1\t1\t3\tTada reče Bog: „Neka bude svetlost!“\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "Gen", BookName: "Postanje", BookShortCode: "Post", BookOrder: 1, Chapter: 1, Verse: 3,
					Text: "Tada reče Bog: „Neka bude svetlost!“"},
			},
		},
		{
			name:    "trailing space in text is kept",
			headers: headers,
			input:   "Luke\tLuke\tLuke\t42\t18\t20\tHonour thy father and thy mother. \n",
			want: []manifest.Row{
				{Line: 1, OSISID: "Luke", BookName: "Luke", BookShortCode: "Luke", BookOrder: 42, Chapter: 18, Verse: 20,
					Text: "Honour thy father and thy mother. "},
			},
		},
		{
			name: "columns matched by header name",
			headers: []string{
				"verse_text", "chapter_number", "verse_number", "osis_id",
				"book_order", "book_short_code", "book_name",
			},
			input: "Text here.\t2\t5\tActsJohn\t12\tActsJohn\tActs of John\n",
			want: []manifest.Row{
				{Line: 1, OSISID: "ActsJohn", BookName: "Acts of John", BookShortCode: "ActsJohn", BookOrder: 12, Chapter: 2, Verse: 5,
					Text: "Text here."},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := manifest.ParseRows(strings.NewReader(tt.input), tt.headers, len(tt.want))
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// TestParseRowsLineNumbers checks that Row.Line is the line in the file where
// the row starts, not its index: a quoted field may span lines, and blank lines
// are skipped but still counted.
func TestParseRowsLineNumbers(t *testing.T) {
	input := "Gen\tGenesis\tGen\t1\t1\t1\tOne.\n" + // line 1
		"Gen\tGenesis\tGen\t1\t1\t2\t\"Two,\nstill two.\"\n" + // lines 2-3
		"\n" + // line 4
		"Gen\tGenesis\tGen\t1\t1\t3\tThree.\n" // line 5

	rows, err := manifest.ParseRows(strings.NewReader(input), headers, 3)
	require.NoError(t, err)
	require.Len(t, rows, 3)

	lines := []int{rows[0].Line, rows[1].Line, rows[2].Line}
	require.Equal(t, []int{1, 2, 5}, lines)
	require.Equal(t, "Two,\nstill two.", rows[1].Text)
}

func TestParseRowsEmptyInput(t *testing.T) {
	for _, size := range []int{0, 5} {
		got, err := manifest.ParseRows(strings.NewReader(""), headers, size)

		require.NoError(t, err, "size %d", size)
		require.Empty(t, got, "size %d", size)
	}
}

func TestParseRowsSizeHint(t *testing.T) {
	input := "Gen\tGenesis\tGen\t1\t1\t1\tOne.\n" +
		"Gen\tGenesis\tGen\t1\t1\t2\tTwo.\n" +
		"Gen\tGenesis\tGen\t1\t1\t3\tThree.\n"

	tests := []struct {
		name string
		size int
	}{
		{name: "no hint", size: 0},
		{name: "exact", size: 3},
		{name: "too small", size: 1},
		{name: "too large", size: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := manifest.ParseRows(strings.NewReader(input), headers, tt.size)
			require.NoError(t, err)
			require.Len(t, got, 3, "the hint must not change the result")
			require.Equal(t, "Three.", got[2].Text)
			require.GreaterOrEqual(t, cap(got), tt.size, "the slice should be preallocated to the hint")
		})
	}
}

func TestParseRowsErrors(t *testing.T) {
	good := "Gen\tGenesis\tGen\t1\t1\t1\tText.\n"

	tests := []struct {
		name     string
		headers  []string
		input    string
		want     []error
		contains []string
	}{
		{
			name:     "too few fields",
			headers:  headers,
			input:    good + "Gen\tGenesis\tGen\t1\t1\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{"line 2: has 5 fields, want 7"},
		},
		{
			name:     "too many fields",
			headers:  headers,
			input:    good + good + "Gen\tGenesis\tGen\t1\t1\t3\tText.\textra\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{"line 3: has 8 fields, want 7"},
		},
		{
			name:     "chapter is not a number",
			headers:  headers,
			input:    good + "Gen\tGenesis\tGen\t1\tone\t2\tText.\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{`line 2: chapter_number "one" is not a number`},
		},
		{
			name:     "verse is not a number",
			headers:  headers,
			input:    "Gen\tGenesis\tGen\t1\t1\tx\tText.\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{`line 1: verse_number "x" is not a number`},
		},
		{
			name:     "book order is not a number",
			headers:  headers,
			input:    "Gen\tGenesis\tGen\tfirst\t1\t1\tText.\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{`line 1: book_order "first" is not a number`},
		},
		{
			name:     "number out of range",
			headers:  headers,
			input:    "Gen\tGenesis\tGen\t1\t1\t99999999999999999999\tText.\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{`line 1: verse_number "99999999999999999999" is out of range`},
		},
		{
			name:     "a row's line is where it starts",
			headers:  headers,
			input:    good + "Gen\tGenesis\tGen\t1\t1\t2\t\"Two,\nstill two.\"\textra\n",
			want:     []error{manifest.ErrInvalidRow},
			contains: []string{"line 2: has 8 fields, want 7"},
		},
		{
			name:     "missing header",
			headers:  headers[:6],
			input:    "Gen\tGenesis\tGen\t1\t1\t1\n",
			want:     []error{manifest.ErrMissingHeader},
			contains: []string{`missing header: "verse_text"`},
		},
		{
			name:     "unknown header",
			headers:  append(append([]string{}, headers...), "footnote"),
			input:    "Gen\tGenesis\tGen\t1\t1\t1\tText.\tnote\n",
			want:     []error{manifest.ErrUnknownHeader},
			contains: []string{`unknown header: "footnote"`},
		},
		{
			name: "misspelled header",
			headers: []string{
				"osis_id", "book_name", "book_short_code", "book_order",
				"chapter_number", "verse_number", "verse_txt",
			},
			input:    "Gen\tGenesis\tGen\t1\t1\t1\tText.\n",
			want:     []error{manifest.ErrUnknownHeader, manifest.ErrMissingHeader},
			contains: []string{`unknown header: "verse_txt"`, `missing header: "verse_text"`},
		},
		{
			name: "duplicate header",
			headers: []string{
				"osis_id", "book_name", "book_short_code", "book_order",
				"chapter_number", "verse_number", "verse_number",
			},
			input:    "Gen\tGenesis\tGen\t1\t1\t1\t1\n",
			want:     []error{manifest.ErrDuplicateHeaders, manifest.ErrMissingHeader},
			contains: []string{`duplicate header: "verse_number"`, `missing header: "verse_text"`},
		},
		{
			name:     "no headers",
			headers:  nil,
			input:    good,
			want:     []error{manifest.ErrMissingHeader},
			contains: []string{`"osis_id"`, `"verse_text"`},
		},
		{
			name:     "bad headers with no rows",
			headers:  headers[:6],
			input:    "",
			want:     []error{manifest.ErrMissingHeader},
			contains: []string{`missing header: "verse_text"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := manifest.ParseRows(strings.NewReader(tt.input), tt.headers, 0)

			require.Error(t, err)
			require.Nil(t, rows)
			for _, want := range tt.want {
				require.ErrorIs(t, err, want)
			}
			for _, s := range tt.contains {
				require.Contains(t, err.Error(), s)
			}
		})
	}
}

func TestLoadRows(t *testing.T) {
	assert := require.New(t)

	m, err := manifest.ParseManifest(strings.NewReader(manifestJSON))
	assert.NoError(err)

	fsys := fstest.MapFS{
		"nsp.tsv": {Data: []byte("Gen\tPostanje\tPost\t1\t1\t1\tU početku stvori Bog nebo i zemlju.\n")},
		"nta.tsv": {Data: []byte("GosThom\tGospel of Thomas\tGosThom\t3\t1\t1\tThese are the hidden sayings.\n")},
	}

	rows, err := manifest.LoadRows(fsys, m, "nsp")
	assert.NoError(err)
	assert.Equal([]manifest.Row{
		{Line: 1, OSISID: "Gen", BookName: "Postanje", BookShortCode: "Post", BookOrder: 1, Chapter: 1, Verse: 1,
			Text: "U početku stvori Bog nebo i zemlju."},
	}, rows)

	rows, err = manifest.LoadRows(fsys, m, "nta")
	assert.NoError(err)
	assert.Len(rows, 1)
	assert.Equal("GosThom", rows[0].OSISID)
}

func TestLoadRowsErrors(t *testing.T) {
	assert := require.New(t)

	m, err := manifest.ParseManifest(strings.NewReader(manifestJSON))
	assert.NoError(err)

	t.Run("unknown edition", func(t *testing.T) {
		_, err := manifest.LoadRows(fstest.MapFS{}, m, "xyz")
		require.ErrorIs(t, err, manifest.ErrUnknownEdition)
		require.False(t, errors.Is(err, fs.ErrNotExist), "an unknown edition is not a missing file")
		require.Equal(t, `unknown edition: "xyz"`, err.Error())
	})

	t.Run("missing file", func(t *testing.T) {
		_, err := manifest.LoadRows(fstest.MapFS{}, m, "nsp")
		require.ErrorIs(t, err, fs.ErrNotExist)
		require.Equal(t, "nsp.tsv: file does not exist", err.Error())
	})

	t.Run("bad row", func(t *testing.T) {
		fsys := fstest.MapFS{"nsp.tsv": {Data: []byte("Gen\tPostanje\tPost\t1\tone\t1\tText.\n")}}
		_, err := manifest.LoadRows(fsys, m, "nsp")
		require.ErrorIs(t, err, manifest.ErrInvalidRow)
		require.Equal(t, `invalid row: nsp.tsv line 1: chapter_number "one" is not a number`, err.Error())
	})
}

// LoadRows opens the file the manifest names, which need not be <code>.tsv.
func TestLoadRowsUsesEditionFile(t *testing.T) {
	m, err := manifest.ParseManifest(strings.NewReader(manifestJSON))
	require.NoError(t, err)

	ed, ok := m.Edition("nsp")
	require.True(t, ok)
	ed.File = "srpski.tsv"

	fsys := fstest.MapFS{
		"srpski.tsv": {Data: []byte("Gen\tPostanje\tPost\t1\t1\t1\tU početku.\n")},
	}

	rows, err := manifest.LoadRows(fsys, m, "nsp")
	require.NoError(t, err)
	require.Len(t, rows, 1)

	fsys = fstest.MapFS{"srpski.tsv": {Data: []byte("Gen\tPostanje\tPost\t1\t1\n")}}
	_, err = manifest.LoadRows(fsys, m, "nsp")
	require.ErrorContains(t, err, "srpski.tsv line 1: has 5 fields, want 7", "errors name the edition's file")
}
