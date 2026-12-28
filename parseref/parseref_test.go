package parseref

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

func chapters(from, to int) Range {
	return Range{Pos{from, 0}, Pos{to, 0}}
}

func verses(ch1, v1, ch2, v2 int) Range {
	return Range{Pos{ch1, v1}, Pos{ch2, v2}}
}

// parseOne parses input, which must be a single reference.
func parseOne(input string) (Reference, error) {
	refs, err := ParseAll(input)
	if err != nil {
		return Reference{}, err
	}

	if len(refs) != 1 {
		return Reference{}, fmt.Errorf("%q: got %d references, want 1", input, len(refs))
	}

	return refs[0], nil
}

func TestParse(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Reference
	}{
		{"single verse", "Gen 1:1", Reference{Book: "Gen", Ranges: []Range{verses(1, 1, 1, 1)}}},
		{"verse range", "Gen 1:1-3", Reference{Book: "Gen", Ranges: []Range{verses(1, 1, 1, 3)}}},
		{"multi-digit chapter and verses", "Ps 119:105-176", Reference{Book: "Ps", Ranges: []Range{verses(119, 105, 119, 176)}}},
		{"book short code with number", "1Cor 13:4-7", Reference{Book: "1Cor", Ranges: []Range{verses(13, 4, 13, 7)}}},
		{"colon without spaces", "John 3:16", Reference{Book: "John", Ranges: []Range{verses(3, 16, 3, 16)}}},
		{"space before colon", "John 3 :16", Reference{Book: "John", Ranges: []Range{verses(3, 16, 3, 16)}}},
		{"tab between book and chapter", "Gen\t1:1", Reference{Book: "Gen", Ranges: []Range{verses(1, 1, 1, 1)}}},
		{"unicode book short code", "Бит 1:1", Reference{Book: "Бит", Ranges: []Range{verses(1, 1, 1, 1)}}},
		{"book alone", "Gen", Reference{Book: "Gen"}},
		{"book alone with spaces", "  Song of Solomon ", Reference{Book: "Song of Solomon"}},
		{"chapter", "John 3", Reference{Book: "John", Ranges: []Range{chapters(3, 3)}}},
		{"chapter after colon", "John:3", Reference{Book: "John", Ranges: []Range{chapters(3, 3)}}},
		{"chapters", "Gen:1-3", Reference{Book: "Gen", Ranges: []Range{chapters(1, 3)}}},
		{"chapters to a verse", "Gen 1-2:3", Reference{Book: "Gen", Ranges: []Range{{Pos{1, 0}, Pos{2, 3}}}}},
		{"book with a space", "1 Cor 13:4", Reference{Book: "1 Cor", Ranges: []Range{verses(13, 4, 13, 4)}}},
		{"book with spaces", "Pesma nad pesmama 2", Reference{Book: "Pesma nad pesmama", Ranges: []Range{chapters(2, 2)}}},
		{"book with a period", "1. Korinćanima 13:4", Reference{Book: "1. Korinćanima", Ranges: []Range{verses(13, 4, 13, 4)}}},
		{"verse list", "John 3:16,18", Reference{Book: "John", Ranges: []Range{verses(3, 16, 3, 16), verses(3, 18, 3, 18)}}},
		{"verse list with ranges", "John 3:16-18, 21", Reference{Book: "John", Ranges: []Range{verses(3, 16, 3, 18), verses(3, 21, 3, 21)}}},
		{"across chapters", "Gen 1:31-2:3", Reference{Book: "Gen", Ranges: []Range{verses(1, 31, 2, 3)}}},
		{"kjv style colons", "Gen:1:31-2:3", Reference{Book: "Gen", Ranges: []Range{verses(1, 31, 2, 3)}}},
		{"spaces around dashes", "Gen 1 : 1 - 3", Reference{Book: "Gen", Ranges: []Range{verses(1, 1, 1, 3)}}},
		{"chapter not starting at one", "ActsJohn 18", Reference{Book: "ActsJohn", Ranges: []Range{chapters(18, 18)}}},
		{"search everywhere", "/love", Reference{Search: "love", IsSearch: true}},
		{"search with spaces", "/ so loved ", Reference{Search: "so loved", IsSearch: true}},
		{"search a book", "John/love", Reference{Book: "John", Search: "love", IsSearch: true}},
		{"search a chapter", "John:3/love", Reference{Book: "John", Ranges: []Range{chapters(3, 3)}, Search: "love", IsSearch: true}},
		{"search a regex with a slash", "/a/b", Reference{Search: "a/b", IsSearch: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseOne(tt.input)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  error
		msg   string
	}{
		{"empty input", "", ErrEmpty, "empty reference"},
		{"only spaces", "  \t", ErrEmpty, "empty reference"},
		{"zero values", "Gen 0:0-0", ErrSyntax, `invalid reference: "Gen 0:0-0": there is no chapter 0`},
		{"verse zero", "Gen 1:0", ErrSyntax, `"Gen 1:0": there is no verse 0`},
		{"letters for numbers", "Gen x:y", ErrSyntax, `"Gen x:y": "Gen x:y" is not a book or a chapter`},
		{"letters for a verse", "Gen 1:x", ErrSyntax, `"Gen 1:x": expected a verse number after ":"`},
		{"missing verse", "Gen 1:", ErrSyntax, `expected a verse number after ":"`},
		{"missing range end", "Gen 1:1-", ErrSyntax, `expected a verse number after "-"`},
		{"trailing comma", "John 3:16,", ErrSyntax, `expected a verse number after ","`},
		{"trailing junk", "Gen 1:1 foo", ErrSyntax, `unexpected "foo"`},
		{"backwards verses", "Gen 1:3-1", ErrSyntax, `1:3 comes after 1:1`},
		{"backwards across chapters", "Gen 2:3-1:31", ErrSyntax, `2:3 comes after 1:31`},
		{"backwards chapters", "Gen 3-1", ErrSyntax, `chapter 3 comes after chapter 1`},
		{"huge number", "Gen 123456", ErrSyntax, `chapter number 123456 is too large`},
		{"empty search", "John/", ErrSyntax, `nothing to search for`},
		{"missing book", "3:16", ErrSyntax, `"3:16": missing book`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseOne(tt.input)
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, tt.msg)
		})
	}
}

func TestParseAll(t *testing.T) {
	got, err := ParseAll("John 3:16; 4:1; Gen 1 ; /love")
	require.NoError(t, err)
	require.Equal(t, []Reference{
		{Book: "John", Ranges: []Range{verses(3, 16, 3, 16)}},
		{Book: "John", Ranges: []Range{verses(4, 1, 4, 1)}},
		{Book: "Gen", Ranges: []Range{chapters(1, 1)}},
		{Search: "love", IsSearch: true},
	}, got)

	_, err = ParseAll("4:1; John 3")
	require.ErrorIs(t, err, ErrSyntax)

	_, err = ParseAll("John 3;")
	require.ErrorIs(t, err, ErrEmpty)

	_, err = ParseAll(" ")
	require.ErrorIs(t, err, ErrEmpty)
}
