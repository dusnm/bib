// Package validate checks that the manifest and the edition rows are consistent.
//
// Every check reports all the problems it finds, not just the first: the
// returned error is an errors.Join of one error per problem. Each of those
// wraps one of the sentinel errors below, so callers and tests can use
// errors.Is.
//
// Every message after the sentinel's text has the same shape: where to look,
// a colon, then what is wrong there.
//
// A problem in a TSV starts with the edition's file and the row's line
// (Row.Line), e.g. `aaa.tsv line 4: book_short_code is empty`. When the
// problem involves a second row, the message ends with where that row is:
// `, unlike line 1` or `, as does "Gen" at line 1` within one file, and with
// the file too (`at kjv.tsv line 1`) for checks that compare editions.
//
// A problem in the manifest starts with the edition code, and the source's
// title when it is about one source, e.g.
// `edition "nta", source "The Gospel of Thomas": evidence file
// "sources/x.txt" not found`.
//
// Values taken from the data (osis_ids, names, short codes, titles, licence
// codes and paths named in the manifest) are quoted with %q, so empty strings
// and stray spaces show. Column names, numbers and the TSV file names in a
// location are not.
//
// Column counts are not checked here: manifest.LoadRows already rejects rows
// with the wrong number of fields.
package validate

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/dusnm/bib/manifest"
)

// Sentinel errors, one per kind of problem.
var (
	// Editions
	ErrDuplicateEdition = errors.New("duplicate edition code")
	ErrMissingRows      = errors.New("no rows loaded for edition")
	ErrRowCountMismatch = errors.New("row count does not match the manifest")

	// Rows
	ErrEmptyField         = errors.New("empty field")
	ErrNonPositiveNumber  = errors.New("number must be positive")
	ErrDuplicateVerse     = errors.New("duplicate verse")
	ErrInconsistentBook   = errors.New("inconsistent book metadata")
	ErrDuplicateBookOrder = errors.New("two books share a book order")

	// Across editions
	ErrDuplicateShortCode = errors.New("short code used by two books in one language")
	ErrDuplicateBookName  = errors.New("book name used by two books in one language")
	ErrBookOrderMismatch  = errors.New("book order differs between editions")

	// Sources and licences
	ErrUncoveredBook      = errors.New("book has no source")
	ErrBookCoveredTwice   = errors.New("book has more than one source")
	ErrUnknownSourceBook  = errors.New("source names a book that is not in the edition")
	ErrUnknownLicense     = errors.New("unknown licence code")
	ErrMissingLicenseFile = errors.New("licence file missing")
	ErrMissingEvidence    = errors.New("evidence missing")
)

// Validate runs every check below on the manifest and the loaded rows, and
// joins all their errors. rows maps each edition code to that edition's rows;
// an edition with no entry in rows is reported as ErrMissingRows. fsys is the
// data file system, used to check that licence and evidence files exist.
//
// It returns nil when the data is consistent.
func Validate(fsys fs.FS, m *manifest.Manifest, rows map[string][]manifest.Row) error {
	var errs []error

	errs = append(
		errs,
		CheckEditions(m),
		CheckBookOrder(m, rows),
	)

	// Check for missing editions
	for idx, edition := range m.Editions {
		editionRows, ok := rows[edition.Code]
		if !ok {
			errs = append(
				errs,
				fmt.Errorf("%w: edition %q, file %s", ErrMissingRows, edition.Code, edition.File),
			)

			continue
		}

		errs = append(
			errs,
			CheckRows(&m.Editions[idx], editionRows),
			CheckSources(fsys, &m.Editions[idx], editionRows),
		)
	}

	errs = append(errs, CheckBookNames(m, rows))

	return errors.Join(errs...)
}

// CheckEditions checks the list of editions itself: every edition code is used
// only once (ErrDuplicateEdition).
func CheckEditions(m *manifest.Manifest) error {
	var errs []error

	seen := make(map[string]int, len(m.Editions))
	for idx, edition := range m.Editions {
		currentPosition := idx + 1
		seenAt, ok := seen[edition.Code]
		if ok {
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q at positions %d and %d",
					ErrDuplicateEdition,
					edition.Code,
					seenAt,
					currentPosition,
				),
			)

			continue
		}

		seen[edition.Code] = currentPosition
	}

	return errors.Join(errs...)
}

// CheckRows checks one edition's rows:
//
//   - osis_id, book_name, book_short_code and verse_text are not empty
//     (ErrEmptyField)
//   - book_order, chapter_number and verse_number are positive
//     (ErrNonPositiveNumber)
//   - no (osis_id, chapter, verse) appears twice (ErrDuplicateVerse)
//   - every row of a book has the same name, short code and book order
//     (ErrInconsistentBook)
//   - no two books share a book order (ErrDuplicateBookOrder)
//   - the number of rows equals ed.Rows (ErrRowCountMismatch)
func CheckRows(ed *manifest.Edition, rows []manifest.Row) error {
	var errs []error
	if len(rows) != ed.Rows {
		errs = append(
			errs,
			fmt.Errorf(
				"%w: edition %q, file %s: has %d rows, the manifest says %d",
				ErrRowCountMismatch,
				ed.Code,
				ed.File,
				len(rows),
				ed.Rows,
			),
		)
	}

	// Empty fields
	for _, row := range rows {
		keys := []string{"osis_id", "book_name", "book_short_code", "verse_text"}
		fields := map[string]string{
			"osis_id":         row.OSISID,
			"book_name":       row.BookName,
			"book_short_code": row.BookShortCode,
			"verse_text":      row.Text,
		}

		for _, key := range keys {
			if value := fields[key]; value == "" {
				errs = append(
					errs,
					fmt.Errorf("%w: %s line %d: %s is empty", ErrEmptyField, ed.File, row.Line, key),
				)
			}
		}
	}

	// Non positive fields
	for _, row := range rows {
		keys := []string{"book_order", "chapter_number", "verse_number"}
		fields := map[string]int{
			"book_order":     row.BookOrder,
			"chapter_number": row.Chapter,
			"verse_number":   row.Verse,
		}

		for _, key := range keys {
			if value := fields[key]; value <= 0 {
				errs = append(
					errs,
					fmt.Errorf("%w: %s line %d: %s is %d", ErrNonPositiveNumber, ed.File, row.Line, key, value),
				)
			}
		}
	}

	// Duplicate verses
	seen := make(map[verse]int)
	for _, row := range rows {
		v := verse{
			osisid:  row.OSISID,
			chapter: row.Chapter,
			verse:   row.Verse,
		}

		if duplicateLine, ok := seen[v]; ok {
			errs = append(
				errs,
				fmt.Errorf(
					"%w: %s line %d: %s, already at line %d",
					ErrDuplicateVerse,
					ed.File,
					row.Line,
					v,
					duplicateLine,
				),
			)
		}

		seen[v] = row.Line
	}

	// inconsistent books
	books := make(map[string]pair[book, int])
	for _, row := range rows {
		_, ok := books[row.OSISID]
		if !ok {
			// Keep only the first row of a book for identity check against all the others
			bookData := book{
				name:      row.BookName,
				shortCode: row.BookShortCode,
				order:     row.BookOrder,
			}

			// Line is kept as a reference to show which row is used as the identity comparison.
			books[row.OSISID] = pair[book, int]{first: bookData, second: row.Line}
		}
	}

	// Rows belonging to the same book must have consistent names, short codes and book orders
	inconsistentBookChecked := make(map[pair[book, book]]struct{})
	for _, row := range rows {
		identicalTo := books[row.OSISID]
		currentBook := book{
			name:      row.BookName,
			shortCode: row.BookShortCode,
			order:     row.BookOrder,
		}

		inconsistencyKey := pair[book, book]{first: identicalTo.first, second: currentBook}
		_, ok := inconsistentBookChecked[inconsistencyKey]
		if ok {
			continue
		}

		if currentBook != identicalTo.first {
			inconsistentBookChecked[inconsistencyKey] = struct{}{}
			errs = append(
				errs,
				fmt.Errorf(
					"%w: %s line %d: %q has %s, unlike line %d",
					ErrInconsistentBook,
					ed.File,
					row.Line,
					row.OSISID,
					currentBook,
					identicalTo.second,
				),
			)
		}
	}

	// books share a book order
	bookOrders := make(map[int]pair[string, int])
	for idx, row := range rows {
		if idx > 0 && rows[idx-1].OSISID == row.OSISID {
			// Same idea as in CheckBookNames.
			//
			// Safe because the upper portion of this function has already
			// checked for book order inconsistencies.
			continue
		}

		identicalTo, ok := bookOrders[row.BookOrder]
		if !ok {
			// Keep the first book order for others to match against.
			bookOrders[row.BookOrder] = pair[string, int]{first: row.OSISID, second: row.Line}
			continue
		}

		if row.OSISID != identicalTo.first {
			errs = append(
				errs,
				fmt.Errorf(
					"%w: %s line %d: %q has book_order %d, as does %q at line %d",
					ErrDuplicateBookOrder,
					ed.File,
					row.Line,
					row.OSISID,
					row.BookOrder,
					identicalTo.first,
					identicalTo.second,
				),
			)
		}
	}

	return errors.Join(errs...)
}

// CheckBookNames checks names and short codes across all editions that share a
// language (Edition.Language.Code). Within one language, a short code belongs to
// only one osis_id (ErrDuplicateShortCode), and so does a book name
// (ErrDuplicateBookName). The same code or name in different languages is fine,
// and so is the same book appearing in two editions of one language with the
// same code and name.
func CheckBookNames(m *manifest.Manifest, rows map[string][]manifest.Row) error {
	var errs []error

	namesMap := make(map[pair[string, string]]pair[string, *manifest.Row])
	shortCodesMap := make(map[pair[string, string]]pair[string, *manifest.Row])

	for _, ed := range m.Editions {
		edRows, ok := rows[ed.Code]
		if !ok {
			continue
		}

		for idx := range edRows {
			if idx > 0 && edRows[idx-1].OSISID == edRows[idx].OSISID {
				// Skip the checks if we've already checked the book's first row.
				// This skips checks in possibly thousands of rows.
				//
				// CheckRows already makes sure that a book cannot change its
				// name or code partway through, so this is safe.
				continue
			}

			namesKey := pair[string, string]{first: ed.Language.Code, second: edRows[idx].BookName}
			shortCodesKey := pair[string, string]{first: ed.Language.Code, second: edRows[idx].BookShortCode}

			v, ok := namesMap[namesKey]
			if !ok {
				namesMap[namesKey] = pair[string, *manifest.Row]{
					first:  ed.File,
					second: &edRows[idx],
				}
			} else {
				if edRows[idx].OSISID != v.second.OSISID {
					errs = append(
						errs,
						fmt.Errorf(
							"%w: %s line %d: %q has book_name %q, as does %q at %s line %d",
							ErrDuplicateBookName,
							ed.File,
							edRows[idx].Line,
							edRows[idx].OSISID,
							namesKey.second,
							v.second.OSISID,
							v.first,
							v.second.Line,
						),
					)
				}
			}

			v, ok = shortCodesMap[shortCodesKey]
			if !ok {
				shortCodesMap[shortCodesKey] = pair[string, *manifest.Row]{
					first:  ed.File,
					second: &edRows[idx],
				}
			} else {
				if edRows[idx].OSISID != v.second.OSISID {
					errs = append(
						errs,
						fmt.Errorf(
							"%w: %s line %d: %q has book_short_code %q, as does %q at %s line %d",
							ErrDuplicateShortCode,
							ed.File,
							edRows[idx].Line,
							edRows[idx].OSISID,
							shortCodesKey.second,
							v.second.OSISID,
							v.first,
							v.second.Line,
						),
					)
				}
			}
		}
	}

	return errors.Join(errs...)
}

// CheckBookOrder checks that a book has the same book order in every edition
// that contains it (ErrBookOrderMismatch), so that Gen is book 1 everywhere.
func CheckBookOrder(m *manifest.Manifest, rows map[string][]manifest.Row) error {
	var errs []error
	bookOrdersAcrossEditions := make(map[string]pair[manifest.Row, string], len(m.Editions))
	for _, ed := range m.Editions {
		edRows, ok := rows[ed.Code]
		if !ok {
			continue
		}

		for idx, row := range edRows {
			if idx > 0 && edRows[idx-1].OSISID == row.OSISID {
				// Same idea as in CheckBookNames.
				continue
			}

			identicalTo, ok := bookOrdersAcrossEditions[row.OSISID]
			if !ok {
				bookOrdersAcrossEditions[row.OSISID] = pair[manifest.Row, string]{
					first:  row,
					second: ed.File,
				}

				continue
			}

			if row.BookOrder != identicalTo.first.BookOrder {
				errs = append(
					errs,
					fmt.Errorf(
						"%w: %s line %d: %q has book_order %d, but %d at %s line %d",
						ErrBookOrderMismatch,
						ed.File,
						row.Line,
						row.OSISID,
						row.BookOrder,
						identicalTo.first.BookOrder,
						identicalTo.second,
						identicalTo.first.Line,
					),
				)
			}
		}
	}

	return errors.Join(errs...)
}

// CheckSources checks one edition's sources against its rows and fsys:
//
//   - every book in rows is covered by exactly one source (ErrUncoveredBook,
//     ErrBookCoveredTwice); a source with no Books covers the whole edition
//   - every book a source names exists in rows (ErrUnknownSourceBook)
//   - every licence code is one of "CC-BY-SA-4.0", "Unlicense" or
//     "public-domain" (ErrUnknownLicense)
//   - every licence other than "public-domain" has a File, and every File that
//     is set exists in fsys (ErrMissingLicenseFile)
//   - every source lists at least one evidence file, and each one exists in
//     fsys (ErrMissingEvidence)
func CheckSources(fsys fs.FS, ed *manifest.Edition, rows []manifest.Row) error {
	var errs []error

	// Used as a key to build a stable map order later.
	// 66 is the number of books in the canonical bible,
	// used for pre-allocation capacity hint only.
	bookIDs := make([]string, 0, 66)
	booksWithSources := make(map[string][]manifest.Source)
	for _, row := range rows {
		_, ok := booksWithSources[row.OSISID]
		if !ok {
			bookIDs = append(bookIDs, row.OSISID)
			booksWithSources[row.OSISID] = make([]manifest.Source, 0)
		}
	}

	for _, source := range ed.Sources {
		if len(source.Books) == 0 {
			// Adding the source to every book's list.
			for _, bookID := range bookIDs {
				booksWithSources[bookID] = append(booksWithSources[bookID], source)
			}
		}
	}

	for _, source := range ed.Sources {
		for _, bookID := range source.Books {
			_, ok := booksWithSources[bookID]
			if ok {
				booksWithSources[bookID] = append(booksWithSources[bookID], source)
			} else {
				errs = append(
					errs,
					fmt.Errorf(
						"%w: edition %q, source %q: book %q",
						ErrUnknownSourceBook,
						ed.Code,
						source.Title,
						bookID,
					),
				)
			}
		}
	}

	for _, bookID := range bookIDs {
		bookSources := booksWithSources[bookID]
		switch {
		case len(bookSources) == 0:
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q: book %q",
					ErrUncoveredBook,
					ed.Code,
					bookID,
				),
			)
		case len(bookSources) > 1:
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q: book %q",
					ErrBookCoveredTwice,
					ed.Code,
					bookID,
				),
			)
		}
	}

	validLicenses := []string{
		"Unlicense",
		"CC-BY-SA-4.0",
		"public-domain",
	}

	for _, source := range ed.Sources {
		if !slices.Contains(validLicenses, source.License.Code) {
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q, source %q: licence %q",
					ErrUnknownLicense,
					ed.Code,
					source.Title,
					source.License.Code,
				),
			)
		}

		if source.License.File == "" {
			if source.License.Code != "public-domain" {
				// The error is reported only for licenses other
				// than public-domain, which doesn't require a license file.
				errs = append(
					errs,
					fmt.Errorf(
						"%w: edition %q, source %q: licence %q needs a file",
						ErrMissingLicenseFile,
						ed.Code,
						source.Title,
						source.License.Code,
					),
				)
			}
		} else if !fileExists(fsys, source.License.File) {
			// Check any source that lists a file,
			// even public-domain which, although not required,
			// can list a license file as a source.
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q, source %q: licence file %q not found",
					ErrMissingLicenseFile,
					ed.Code,
					source.Title,
					source.License.File,
				),
			)
		}

		if len(source.Evidence) == 0 {
			errs = append(
				errs,
				fmt.Errorf(
					"%w: edition %q, source %q: no evidence listed",
					ErrMissingEvidence,
					ed.Code,
					source.Title,
				),
			)
		}

		for _, evidenceFile := range source.Evidence {
			if !fileExists(fsys, evidenceFile) {
				errs = append(
					errs,
					fmt.Errorf(
						"%w: edition %q, source %q: evidence file %q not found",
						ErrMissingEvidence,
						ed.Code,
						source.Title,
						evidenceFile,
					),
				)
			}
		}
	}

	return errors.Join(errs...)
}
