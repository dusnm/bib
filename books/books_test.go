package books_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/books"
	"github.com/dusnm/bib/data"
	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/store"
)

var loadAll = sync.OnceValues(func() (*store.Store, error) {
	return store.Load(data.FS)
})

func resolver(t *testing.T, code string) *books.Resolver {
	t.Helper()

	s, err := loadAll()
	require.NoError(t, err)

	ed, err := s.Edition(code)
	require.NoError(t, err)

	aliases, err := books.LoadAliases(data.FS)
	require.NoError(t, err)

	return books.NewResolver(ed, aliases)
}

func TestKey(t *testing.T) {
	require.Equal(t, "1korincanima", books.Key("1. Korinćanima"))
	require.Equal(t, "songofsolomon", books.Key(" Song of  Solomon"))
	require.Equal(t, "1cor", books.Key("1 Cor"))
}

func TestResolve(t *testing.T) {
	tests := []struct {
		edition, input, want string
	}{
		{"kjv", "Gen", "Gen"},
		{"kjv", "genesis", "Gen"},
		{"kjv", "ge", "Gen"},
		{"kjv", "1 Cor", "1Cor"},
		{"kjv", "1cor", "1Cor"},
		{"kjv", "Song of Songs", "Song"},
		{"kjv", "song", "Song"},
		{"kjv", "Jn", "John"},
		{"kjv", "Revelations", "Rev"},
		{"kjv", "Phil", "Phil"},
		{"kjv", "Philem", "Phlm"},
		{"kjv", "Ps", "Ps"},
		{"kjv", "psalm", "Ps"},
		{"nsp", "Post", "Gen"},
		{"nsp", "postanje", "Gen"},
		{"nsp", "1. Mojsijeva", "Gen"},
		{"nsp", "Gen", "Gen"},
		{"nsp", "John", "John"},
		{"nsp", "1 Korincanima", "1Cor"},
		{"nsp", "Plac", "Lam"},
		{"nsp", "Pesma nad pesmama", "Song"},
		{"dk", "Jud", "Jude"},
		{"dk", "Jes", "Esth"},
		{"dk", "Postanje", "Gen"},
		{"nta", "Protevangelium of James", "InfJas"},
		{"nta", "Vision of Paul", "ApocPaul"},
		{"nta", "ActsJohn", "ActsJohn"},
		{"nta", "Acts of John", "ActsJohn"},
		{"nta", "pistis", "PistSoph"},
	}

	for _, tt := range tests {
		t.Run(tt.edition+" "+tt.input, func(t *testing.T) {
			b, err := resolver(t, tt.edition).Resolve(tt.input)
			require.NoError(t, err)
			require.Equal(t, tt.want, b.OSISID)
		})
	}
}

func TestResolveErrors(t *testing.T) {
	r := resolver(t, "kjv")

	_, err := r.Resolve("Xyz")
	require.ErrorIs(t, err, books.ErrUnknownBook)
	require.EqualError(t, err, `unknown book: "Xyz" in kjv`)

	_, err = r.Resolve("Jo")
	require.ErrorIs(t, err, books.ErrAmbiguousBook)
	require.EqualError(t, err, `ambiguous book: "Jo" in kjv could be Joshua (Josh), Job (Job), Joel (Joel), Jonah (Jonah), John (John)`)

	_, err = r.Resolve(" . ")
	require.ErrorIs(t, err, books.ErrUnknownBook)

	_, err = resolver(t, "nta").Resolve("Gen")
	require.ErrorIs(t, err, books.ErrUnknownBook, "nta has no Genesis")
}

// Every alias must belong to a known book, and no name of one book may be a
// name of another book in the same edition, or exact matches would be
// ambiguous.
func TestAliasesAreConsistent(t *testing.T) {
	s, err := loadAll()
	require.NoError(t, err)

	aliases, err := books.LoadAliases(data.FS)
	require.NoError(t, err)

	m, err := manifest.LoadManifest(data.FS)
	require.NoError(t, err)

	var editions []*store.Edition
	for _, e := range m.Editions {
		ed, err := s.Edition(e.Code)
		require.NoError(t, err)
		editions = append(editions, ed)
	}

	known := map[string]bool{}
	for _, ed := range editions {
		for _, b := range ed.Books {
			known[b.OSISID] = true
		}
	}

	for id := range aliases {
		require.True(t, known[id], "aliases.json: unknown osis_id %q", id)
	}

	for _, ed := range editions {
		owner := map[string]string{}
		for _, b := range ed.Books {
			for _, name := range append([]string{b.OSISID, b.ShortCode, b.Name}, aliases[b.OSISID]...) {
				k := books.Key(name)
				if other, ok := owner[k]; ok && other != b.OSISID {
					t.Errorf("%s: %q names both %s and %s", ed.Manifest.Code, name, other, b.OSISID)
				}

				owner[k] = b.OSISID
			}
		}
	}
}
