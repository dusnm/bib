package validate_test

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/validate"
)

// One mistake should give one error, not one per verse of the book it is in.
// These tests give each book several verses, so a check that reports per row
// fails them.

// verses returns n rows of chapter 1 of a book, verses 1..n, on consecutive
// lines starting at line.
func verses(osisID, name, code string, order, n, line int) []manifest.Row {
	rows := make([]manifest.Row, n)
	for i := range rows {
		rows[i] = manifest.Row{
			Line:          line + i,
			OSISID:        osisID,
			BookName:      name,
			BookShortCode: code,
			BookOrder:     order,
			Chapter:       1,
			Verse:         i + 1,
			Text:          "text",
		}
	}

	return rows
}

// genExod returns Genesis and Exodus with three verses each, on lines 1–6.
func genExod() []manifest.Row {
	return append(
		verses("Gen", "Genesis", "Gen", 1, 3, 1),
		verses("Exod", "Exodus", "Exod", 2, 3, 4)...,
	)
}

// leaves flattens joined errors, however deeply nested, into a list.
func leaves(err error) []error {
	if err == nil {
		return nil
	}

	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}

	var out []error
	for _, e := range joined.Unwrap() {
		out = append(out, leaves(e)...)
	}

	return out
}

// count reports how many of the errors in err match target.
func count(err, target error) int {
	n := 0
	for _, e := range leaves(err) {
		if errors.Is(e, target) {
			n++
		}
	}

	return n
}

func TestCheckRowsReportsSharedBookOrderOnce(t *testing.T) {
	rows := genExod()
	for i := 3; i < 6; i++ {
		rows[i].BookOrder = 1 // Exodus takes Genesis's order in all three verses
	}
	ed := &manifest.Edition{Code: "aaa", File: "aaa.tsv", Rows: len(rows)}

	err := validate.CheckRows(ed, rows)

	require.Equal(t, 1, count(err, validate.ErrDuplicateBookOrder), "one error for the book, not one per verse")
	require.Len(t, leaves(err), 1)
	require.Contains(t, err.Error(), "line 4")
	require.Contains(t, err.Error(), "line 1")
}

func TestCheckRowsReportsInconsistentBookOnce(t *testing.T) {
	t.Run("renamed partway through", func(t *testing.T) {
		rows := genExod()
		rows[4].BookName = "Exodsu"
		rows[5].BookName = "Exodsu"
		ed := &manifest.Edition{Code: "aaa", File: "aaa.tsv", Rows: len(rows)}

		err := validate.CheckRows(ed, rows)

		require.Equal(t, 1, count(err, validate.ErrInconsistentBook), "one error for the renamed passage, not one per verse")
		require.Len(t, leaves(err), 1)
		require.Contains(t, err.Error(), `"Exodsu"`)
		require.Contains(t, err.Error(), "line 5")
		require.Contains(t, err.Error(), "line 4")
	})

	t.Run("different mistakes are reported separately", func(t *testing.T) {
		rows := genExod()
		rows[4].BookName = "Exodsu"
		rows[5].BookShortCode = "Exd"
		ed := &manifest.Edition{Code: "aaa", File: "aaa.tsv", Rows: len(rows)}

		err := validate.CheckRows(ed, rows)

		require.Equal(t, 2, count(err, validate.ErrInconsistentBook), "two different wrong values are two problems")
		require.Contains(t, err.Error(), `"Exodsu"`)
		require.Contains(t, err.Error(), `"Exd"`)
	})
}

func TestCheckBookOrderReportsOncePerEdition(t *testing.T) {
	m := &manifest.Manifest{Editions: []manifest.Edition{
		{Code: "aaa", File: "aaa.tsv"},
		{Code: "bbb", File: "bbb.tsv"},
		{Code: "ccc", File: "ccc.tsv"},
	}}
	rows := map[string][]manifest.Row{"aaa": genExod(), "bbb": genExod(), "ccc": genExod()}
	for i := 3; i < 6; i++ {
		rows["ccc"][i].BookOrder = 9 // Exodus has the wrong order in all three verses
	}

	err := validate.CheckBookOrder(m, rows)

	require.Equal(t, 1, count(err, validate.ErrBookOrderMismatch), "one error for the edition, not one per verse")
	require.Len(t, leaves(err), 1)
	require.Contains(t, err.Error(), "ccc.tsv")
	require.Contains(t, err.Error(), "line 4")
}

// Validate runs every check, so a mistake that more than one check could see
// must still come out once per check that owns it.
func TestValidateReportsOneErrorPerMistake(t *testing.T) {
	en := manifest.Language{Code: "en", Name: "English"}
	source := []manifest.Source{{
		Title:    "A",
		URL:      "https://example.com/a",
		License:  manifest.License{Code: "public-domain"},
		Evidence: []string{"sources/a.txt"},
	}}
	fsys := fstest.MapFS{"sources/a.txt": {Data: []byte("evidence")}}

	tests := []struct {
		name   string
		mutate func(rows map[string][]manifest.Row)
		want   map[error]int
	}{
		{
			name: "a book renamed partway through",
			mutate: func(rows map[string][]manifest.Row) {
				rows["bbb"][4].BookName = "Exodsu"
				rows["bbb"][5].BookName = "Exodsu"
			},
			want: map[error]int{validate.ErrInconsistentBook: 1},
		},
		{
			name: "a book with another book's short code",
			mutate: func(rows map[string][]manifest.Row) {
				for i := 3; i < 6; i++ {
					rows["bbb"][i].BookShortCode = "Gen"
				}
			},
			want: map[error]int{validate.ErrDuplicateShortCode: 1},
		},
		{
			name: "a book with another book's order",
			mutate: func(rows map[string][]manifest.Row) {
				for i := 3; i < 6; i++ {
					rows["bbb"][i].BookOrder = 1
				}
			},
			want: map[error]int{
				validate.ErrDuplicateBookOrder: 1, // within bbb
				validate.ErrBookOrderMismatch:  1, // bbb against aaa
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &manifest.Manifest{Editions: []manifest.Edition{
				{Code: "aaa", File: "aaa.tsv", Language: en, Rows: 6, Sources: source},
				{Code: "bbb", File: "bbb.tsv", Language: en, Rows: 6, Sources: source},
			}}
			rows := map[string][]manifest.Row{"aaa": genExod(), "bbb": genExod()}
			require.NoError(t, validate.Validate(fsys, m, rows), "the data must be valid before the mutation")

			tt.mutate(rows)
			err := validate.Validate(fsys, m, rows)

			total := 0
			for target, n := range tt.want {
				require.Equal(t, n, count(err, target), target.Error())
				total += n
			}
			require.Len(t, leaves(err), total, "no other errors: %v", err)
		})
	}
}
