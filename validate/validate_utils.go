package validate

import (
	"fmt"
	"io/fs"
)

// Helper struct to find differing books
type book struct {
	name      string
	shortCode string
	order     int
}

func (b book) String() string {
	return fmt.Sprintf(
		"book_name %q, book_short_code %q, book_order %d",
		b.name,
		b.shortCode,
		b.order,
	)
}

// Helper struct to find duplicate verses
type verse struct {
	osisid  string
	chapter int
	verse   int
}

func (v verse) String() string {
	return fmt.Sprintf(
		"%q %d:%d",
		v.osisid,
		v.chapter,
		v.verse,
	)
}

// Ordered pair struct helper
type pair[P1 any, P2 any] struct {
	first  P1
	second P2
}

func fileExists(fsys fs.FS, path string) bool {
	info, err := fs.Stat(fsys, path)
	if err != nil {
		// Treat any error as failure,
		// even if it isn't explicitly fs.ErrNotExist.
		return false
	}

	if info.IsDir() {
		// Directories don't count.
		return false
	}

	if !info.Mode().IsRegular() {
		// Only regular files count.
		return false
	}

	return true
}
