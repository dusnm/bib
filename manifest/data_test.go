package manifest_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/data"
	"github.com/dusnm/bib/manifest"
)

// These tests read the real data embedded in package data.

func TestEmbeddedManifest(t *testing.T) {
	assert := require.New(t)

	m, err := manifest.LoadManifest(data.FS)
	assert.NoError(err)
	assert.Equal(headers, m.Headers)

	for _, code := range []string{"kjv", "nsp", "nta"} {
		ed, ok := m.Edition(code)
		assert.True(ok, "edition %q", code)
		assert.NotEmpty(ed.File, "edition %q", code)
		assert.Positive(ed.Rows, "edition %q", code)
		assert.NotEmpty(ed.Sources, "edition %q", code)
	}
}

func TestEmbeddedRows(t *testing.T) {
	m, err := manifest.LoadManifest(data.FS)
	require.NoError(t, err)

	tests := []struct {
		code   string
		verses int // 0: don't check the exact count
		books  int
		first  manifest.Row
	}{
		{
			code: "kjv", verses: 31102, books: 66,
			first: manifest.Row{Line: 1, OSISID: "Gen", BookName: "Genesis", BookShortCode: "Gen", BookOrder: 1, Chapter: 1, Verse: 1,
				Text: "In the beginning God created the heaven and the earth."},
		},
		{
			code: "nsp", verses: 31101, books: 66,
			first: manifest.Row{Line: 1, OSISID: "Gen", BookName: "Postanje", BookShortCode: "Post", BookOrder: 1, Chapter: 1, Verse: 1,
				Text: "U početku stvori Bog nebo i zemlju."},
		},
		{
			code: "nta", books: 21,
			first: manifest.Row{Line: 1, OSISID: "InfJas", BookName: "Infancy Gospel of James", BookShortCode: "InfJas", BookOrder: 1, Chapter: 1, Verse: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			assert := require.New(t)

			rows, err := manifest.LoadRows(data.FS, m, tt.code)
			assert.NoError(err)
			assert.NotEmpty(rows)

			ed, _ := m.Edition(tt.code)
			assert.Len(rows, ed.Rows, "manifest.json rows must match the TSV; update it when the data changes")
			assert.Equal(ed.Rows, cap(rows), "LoadRows should preallocate exactly Edition.Rows")

			// One row per line, no blank lines: the last row is on line Rows.
			assert.Equal(ed.Rows, rows[len(rows)-1].Line, "the TSV should have no multi-line fields or blank lines")

			if tt.verses > 0 {
				assert.Len(rows, tt.verses)
			}

			books := map[string]bool{}
			for _, r := range rows {
				books[r.OSISID] = true
			}
			assert.Len(books, tt.books)

			first := rows[0]
			if tt.first.Text == "" {
				first.Text = "" // only the reference is fixed for nta
			}
			assert.Equal(tt.first, first)
		})
	}
}

// Load times. Run with:
//
//	go test ./manifest -run '^$' -bench . -benchmem

func BenchmarkLoadManifest(b *testing.B) {
	for b.Loop() {
		if _, err := manifest.LoadManifest(data.FS); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLoadRows(b *testing.B) {
	m, err := manifest.LoadManifest(data.FS)
	if err != nil {
		b.Fatal(err)
	}

	for _, code := range []string{"kjv", "nsp", "nta"} {
		b.Run(code, func(b *testing.B) {
			for b.Loop() {
				if _, err := manifest.LoadRows(data.FS, m, code); err != nil {
					b.Fatal(err)
				}
			}
		})
	}

	b.Run("all", func(b *testing.B) {
		for b.Loop() {
			for _, ed := range m.Editions {
				if _, err := manifest.LoadRows(data.FS, m, ed.Code); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}
