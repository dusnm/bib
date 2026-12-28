package fold

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestString(t *testing.T) {
	tests := map[string]string{
		"Korinćanima":      "korincanima",
		"Međutim":          "medjutim",
		"ŠČĆŽĐ":            "scczdj",
		"Plač Jeremijin":   "plac jeremijin",
		"In the beginning": "in the beginning",
		"Bôg":              "bog",
		"Bôg":             "bog",
		"Æsop":             "aesop",
		"love|charity":     "love|charity",
	}
	for in, want := range tests {
		require.Equal(t, want, String(in), in)
	}
}

func TestWithOffsets(t *testing.T) {
	s := "Međutim, Bog"
	folded, offsets := WithOffsets(s)
	require.Equal(t, "medjutim, bog", folded)
	require.Len(t, offsets, len(folded)+1)

	// "dj" both map back to the two bytes of "đ".
	i := len("me")
	require.Equal(t, "đ", s[offsets[i]:offsets[i+2]])

	// A match on "bog" maps back to "Bog".
	j := len("medjutim, ")
	require.Equal(t, "Bog", s[offsets[j]:offsets[j+3]])
}

func TestPattern(t *testing.T) {
	require.Equal(t, `\bljubav\W`, Pattern(`\bLjubav\W`))
	require.Equal(t, `\Sdj`, Pattern(`\SĐ`))
}
