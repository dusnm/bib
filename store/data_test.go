package store_test

import (
	"bytes"
	"io/fs"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/data"
	"github.com/dusnm/bib/store"
	"github.com/dusnm/bib/validate"
)

// Loading every edition takes a moment, so the tests share one store.
var loadAll = sync.OnceValues(func() (*store.Store, error) {
	return store.Load(data.FS)
})

func embedded(t *testing.T) *store.Store {
	t.Helper()

	s, err := loadAll()
	require.NoError(t, err)
	require.NotNil(t, s)

	return s
}

func TestLoadAll(t *testing.T) {
	s := embedded(t)

	for _, code := range []string{"nta", "nsp", "kjv", "bsb", "dk"} {
		edition(t, s, code)
	}
}

func TestLoadOne(t *testing.T) {
	s, err := store.Load(data.FS, "kjv")
	require.NoError(t, err, "one edition on its own must validate")

	edition(t, s, "kjv")

	_, err = s.Edition("nsp")
	require.ErrorIs(t, err, store.ErrEditionNotLoaded)
}

func TestLoadUnknownEdition(t *testing.T) {
	_, err := store.Load(data.FS, "kjv", "xyz")

	require.ErrorIs(t, err, store.ErrUnknownEdition)
	require.Contains(t, err.Error(), `"xyz"`)
}

// Load validates what it loads: data that package validate rejects must not
// produce a store.
func TestLoadValidates(t *testing.T) {
	fsys := fstest.MapFS{}
	err := fs.WalkDir(data.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		b, err := fs.ReadFile(data.FS, path)
		if err != nil {
			return err
		}

		fsys[path] = &fstest.MapFile{Data: b}

		return nil
	})
	require.NoError(t, err)

	// Claim one row more for the KJV than its file has.
	before := fsys["manifest.json"].Data
	fsys["manifest.json"].Data = bytes.Replace(before, []byte(`"rows": 31102`), []byte(`"rows": 31103`), 1)
	require.NotEqual(t, before, fsys["manifest.json"].Data, "the KJV row count should be in manifest.json")

	s, err := store.Load(fsys, "kjv")

	require.ErrorIs(t, err, validate.ErrRowCountMismatch)
	require.Nil(t, s)
}

func TestKJV(t *testing.T) {
	s := embedded(t)
	kjv := edition(t, s, "kjv")

	require.Len(t, kjv.Books, 66)
	require.Equal(t, "Gen", kjv.Books[0].OSISID)
	require.Equal(t, "Rev", kjv.Books[65].OSISID)

	gen := book(t, s, "kjv", "Gen")
	require.Len(t, gen.Chapters, 50)

	v, err := gen.Verse(ref(1, 1))
	require.NoError(t, err)
	require.Equal(t, "In the beginning God created the heaven and the earth.", v.Text)

	john := book(t, s, "kjv", "John")
	v, err = john.Verse(ref(3, 16))
	require.NoError(t, err)
	require.Equal(t, "For God so loved the world, that he gave his only begotten Son, "+
		"that whosoever believeth in him should not perish, but have everlasting life.", v.Text)

	ps := book(t, s, "kjv", "Ps")
	require.Len(t, ps.Chapters, 150)
	ch, err := ps.Chapter(119)
	require.NoError(t, err)
	require.Len(t, ch.Verses, 176)

	obad := book(t, s, "kjv", "Obad")
	require.Len(t, obad.Chapters, 1, "a one-chapter book")
	require.Len(t, obad.Verses, 21)

	require.Equal(t, []string{"1:31", "2:1", "2:2", "2:3"}, refs(gen.Between(ref(1, 31), ref(2, 3))))

	_, err = gen.Chapter(51)
	require.ErrorIs(t, err, store.ErrUnknownChapter)
}

// The BSB leaves out 16 verses the KJV has, Matt 17:21 among them.
func TestBSBMissingVerse(t *testing.T) {
	matt := book(t, embedded(t), "bsb", "Matt")

	_, err := matt.Verse(ref(17, 21))
	require.ErrorIs(t, err, store.ErrUnknownVerse)

	require.Equal(t, []string{"17:20", "17:22"}, refs(matt.Between(ref(17, 20), ref(17, 22))))
}

func TestNSPShortCode(t *testing.T) {
	nsp := edition(t, embedded(t), "nsp")

	b, err := nsp.Book("Gen")
	require.NoError(t, err)
	require.Equal(t, "Post", b.ShortCode, "short codes are the edition's own")
	require.Equal(t, "Postanje", b.Name)
}

// Daničić–Karadžić divides Ezekiel 20–21 differently: KJV Ezek 20:45–49 is
// its 21:1–5.
func TestDKVersification(t *testing.T) {
	s := embedded(t)

	dk, err := book(t, s, "dk", "Ezek").Chapter(20)
	require.NoError(t, err)
	require.Len(t, dk.Verses, 44)

	kjv, err := book(t, s, "kjv", "Ezek").Chapter(20)
	require.NoError(t, err)
	require.Len(t, kjv.Verses, 49)
}

func TestNTA(t *testing.T) {
	s := embedded(t)
	nta := edition(t, s, "nta")

	require.Len(t, nta.Books, 21)
	require.Equal(t, "InfJas", nta.Books[0].OSISID)

	acts := book(t, s, "nta", "ActsJohn")
	require.Equal(t, 18, acts.Chapters[0].Number, "the Acts of John starts at chapter 18")
	require.Equal(t, 115, acts.Chapters[len(acts.Chapters)-1].Number)

	pet := book(t, s, "nta", "GosPet")
	require.Len(t, pet.Chapters, 14)
	require.Len(t, pet.Verses, 60)
	ch, err := pet.Chapter(2)
	require.NoError(t, err)
	require.Equal(t, 3, ch.Verses[0].Number, "the Gospel of Peter numbers verses across chapters")
}
