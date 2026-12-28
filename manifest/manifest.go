// Package manifest reads manifest.json and the edition TSV files.
//
// Every error wraps one of the sentinel errors below, or fs.ErrNotExist for a
// missing file, so callers can use errors.Is. Messages follow the style of
// package validate: where the problem is, a colon, then what is wrong there.
// A problem in a TSV starts with the file's name and line, e.g.
// `invalid row: nsp.tsv line 3: chapter_number "one" is not a number`; one in
// the manifest starts with its name alone. Values taken from the data are
// quoted with %q.
package manifest

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/dusnm/bib/utils"
)

// Sentinel errors, one per kind of problem.
var (
	// ErrInvalidManifest: manifest.json is empty, is not valid JSON, has a
	// value of the wrong type, or has a field the Manifest types do not know.
	ErrInvalidManifest = errors.New("invalid manifest")

	// ErrUnknownEdition: no edition in the manifest has the given code.
	ErrUnknownEdition = errors.New("unknown edition")

	// Header problems: every column below must be named exactly once, and
	// nothing else may be.
	ErrMissingHeader    = errors.New("missing header")
	ErrUnknownHeader    = errors.New("unknown header")
	ErrDuplicateHeaders = errors.New("duplicate header")

	// ErrInvalidRow: a TSV line has the wrong number of fields, a number that
	// does not parse, or broken quoting.
	ErrInvalidRow = errors.New("invalid row")
)

// columns are the names every TSV must have, once each, in any order.
var columns = []string{
	"osis_id", "book_name", "book_short_code", "book_order",
	"chapter_number", "verse_number", "verse_text",
}

// ManifestFile is the name of the manifest at the root of the data file system.
const ManifestFile = "manifest.json"

// Manifest mirrors manifest.json.
type Manifest struct {
	Headers  []string  `json:"headers"`
	Editions []Edition `json:"editions"`
}

// Edition is one translation and the TSV file that holds it.
type Edition struct {
	Code     string   `json:"code"`
	Name     string   `json:"name"`
	Language Language `json:"language"`
	File     string   `json:"file"`
	Rows     int      `json:"rows"` // number of rows in File, used to preallocate
	Notes    string   `json:"notes,omitempty"`
	Sources  []Source `json:"sources"`
}

// Language of an edition.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// Source describes where some or all of an edition's books came from.
// An empty Books list means the source covers the whole edition.
type Source struct {
	Books       []string `json:"books,omitempty"`
	Title       string   `json:"title"`
	Translator  string   `json:"translator,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	URL         string   `json:"url"`
	License     License  `json:"license"`
	Evidence    []string `json:"evidence"`
	Attribution string   `json:"attribution,omitempty"`
	Note        string   `json:"note,omitempty"`
}

// License of a source. File is empty when there is no licence text
// (for example "public-domain").
type License struct {
	Code string `json:"code"`
	File string `json:"file,omitempty"`
}

// Row is one verse from an edition TSV file.
type Row struct {
	Line          int
	OSISID        string
	BookName      string
	BookShortCode string
	BookOrder     int
	Chapter       int
	Verse         int
	Text          string
}

// LoadManifest reads and decodes ManifestFile from the root of fsys.
//
// Unknown JSON fields are an error, so a typo such as "lisence" is caught
// instead of being silently ignored. Any problem is ErrInvalidManifest: an
// unknown field is named (`invalid manifest: unknown field "lisence"`), and
// anything else, from a syntax error to a value of the wrong type or empty
// input, is invalid JSON. Messages name the file:
// `invalid manifest: manifest.json: invalid JSON`.
//
// If the file is missing, the returned error satisfies
// errors.Is(err, fs.ErrNotExist) and reads `manifest.json: file does not exist`.
func LoadManifest(fsys fs.FS) (*Manifest, error) {
	f, err := fsys.Open(ManifestFile)
	if err != nil {
		return nil, openError(err)
	}

	defer f.Close()

	return parseManifest(f, ManifestFile)
}

// parseManifest decodes a manifest from r. file names it at the start of error
// messages; "" leaves the name out.
func parseManifest(r io.Reader, file string) (*Manifest, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	var m Manifest
	if err := decoder.Decode(&m); err != nil {
		// encoding/json has no error type for an unknown field, only this
		// message. The JSON itself is fine then, so say what is wrong.
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return nil, invalidManifest(file, "unknown field "+name)
		}

		return nil, invalidManifest(file, "invalid JSON")
	}

	if decoder.More() {
		return nil, invalidManifest(file, "invalid JSON")
	}

	return &m, nil
}

func invalidManifest(file, problem string) error {
	if file != "" {
		return fmt.Errorf("%w: %s: %s", ErrInvalidManifest, file, problem)
	}

	return fmt.Errorf("%w: %s", ErrInvalidManifest, problem)
}

// location is where a problem is: "nsp.tsv line 3", "line 3", "nsp.tsv" or
// "", depending on which of file and line (0 for none) are known.
func location(file string, line int) string {
	switch {
	case file != "" && line > 0:
		return fmt.Sprintf("%s line %d", file, line)
	case file != "":
		return file
	case line > 0:
		return fmt.Sprintf("line %d", line)
	}

	return ""
}

// openError rewrites fs's "open nsp.tsv: file does not exist" as
// "nsp.tsv: file does not exist", keeping errors.Is(err, fs.ErrNotExist).
func openError(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("%s: %w", pathErr.Path, pathErr.Err)
	}

	return err
}

// Edition returns the edition with the given code, and false if there is none.
func (m *Manifest) Edition(code string) (*Edition, bool) {
	for idx, edition := range m.Editions {
		if edition.Code == code {
			// Return the actual value, not a loop copy
			return &m.Editions[idx], true
		}
	}

	return nil, false
}

// parseRows reads tab-separated verse rows from r. file names it at the start
// of error messages; "" leaves the name out.
//
// headers names the columns in file order (normally Manifest.Headers). Columns
// are matched by name, so their order in headers decides how each line is read.
// Every one of these names must appear in headers exactly once, and no others:
//
//	osis_id, book_name, book_short_code, book_order,
//	chapter_number, verse_number, verse_text
//
// The files have no header line. A field is quoted only when it has to be
// (it contains a tab, a quote or a newline); a doubled quote inside a quoted
// field stands for one quote. Whitespace in fields is kept as is.
//
// headers are checked before anything is read, and every problem with them is
// reported, joined: ErrMissingHeader, ErrUnknownHeader or ErrDuplicateHeaders,
// each naming the header, e.g. `unknown header: "verse_txt"`.
//
// A bad line is ErrInvalidRow, starting with the line where the row starts:
// `line 3: has 6 fields, want 7`, `line 3: chapter_number "one" is not a
// number`, or broken quoting with its column. Reading stops at the first bad
// line. Empty input gives zero rows and no error.
//
// size is the expected number of rows (normally Edition.Rows) and sets the
// initial capacity of the returned slice. It is only a hint: 0 is allowed, and
// the input may hold more or fewer rows than size without an error.
func parseRows(r io.Reader, file string, headers []string, size int) ([]Row, error) {
	if err := checkHeaders(headers); err != nil {
		return nil, err
	}

	rows := make([]Row, 0, size)
	reader := csv.NewReader(r)
	reader.Comma = '\t'
	reader.FieldsPerRecord = len(columns)
	reader.LazyQuotes = true
	reader.TrimLeadingSpace = false
	reader.ReuseRecord = true

	for {
		records, err := reader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			return nil, readError(file, records, err)
		}

		line, _ := reader.FieldPos(0)
		row := Row{}
		row.Line = line
		fields := map[string]any{
			"osis_id":         &row.OSISID,
			"book_name":       &row.BookName,
			"book_short_code": &row.BookShortCode,
			"book_order":      &row.BookOrder,
			"chapter_number":  &row.Chapter,
			"verse_number":    &row.Verse,
			"verse_text":      &row.Text,
		}

		for idx, record := range records {
			// checkHeaders guarantees every header is one of fields' keys.
			key := headers[idx]
			if err := utils.ParseValueType(fields[key], record); err != nil {
				problem := "is not a number"
				if errors.Is(err, strconv.ErrRange) {
					problem = "is out of range"
				}

				return nil, fmt.Errorf("%w: %s: %s %q %s", ErrInvalidRow, location(file, line), key, record, problem)
			}
		}

		rows = append(rows, row)
	}

	return rows, nil
}

// checkHeaders reports every header that is not one of columns, every one
// named more than once, and every column that is missing.
func checkHeaders(headers []string) error {
	var errs []error

	seen := make(map[string]struct{}, len(headers))
	for _, header := range headers {
		if !slices.Contains(columns, header) {
			errs = append(errs, fmt.Errorf("%w: %q", ErrUnknownHeader, header))

			continue
		}

		if _, ok := seen[header]; ok {
			errs = append(errs, fmt.Errorf("%w: %q", ErrDuplicateHeaders, header))

			continue
		}

		seen[header] = struct{}{}
	}

	for _, column := range columns {
		if _, ok := seen[column]; !ok {
			errs = append(errs, fmt.Errorf("%w: %q", ErrMissingHeader, column))
		}
	}

	return errors.Join(errs...)
}

// readError turns an encoding/csv error into ErrInvalidRow at the line where
// the bad row starts. record is what Read returned with the error.
func readError(file string, record []string, err error) error {
	var parseErr *csv.ParseError
	if !errors.As(err, &parseErr) {
		if file != "" {
			return fmt.Errorf("%s: %w", file, err)
		}

		return err
	}

	where := location(file, parseErr.StartLine)
	if errors.Is(parseErr.Err, csv.ErrFieldCount) {
		return fmt.Errorf("%w: %s: has %d fields, want %d", ErrInvalidRow, where, len(record), len(columns))
	}

	return fmt.Errorf("%w: %s, column %d: %v", ErrInvalidRow, where, parseErr.Column, parseErr.Err)
}

// LoadRows reads the TSV file of the edition with the given code from fsys,
// using m.Headers for the column layout and the edition's Rows as the size hint.
// The TSV format, and the errors for header and row problems, are described
// at parseRows; row errors start with the edition's file, e.g.
// `invalid row: nsp.tsv line 3: chapter_number "one" is not a number`.
//
// An unknown edition code is ErrUnknownEdition, naming the code. If the
// edition's file is missing, the returned error satisfies
// errors.Is(err, fs.ErrNotExist) and reads e.g. `nsp.tsv: file does not exist`.
func LoadRows(fsys fs.FS, m *Manifest, code string) ([]Row, error) {
	edition, ok := m.Edition(code)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownEdition, code)
	}

	f, err := fsys.Open(edition.File)
	if err != nil {
		return nil, openError(err)
	}

	defer f.Close()

	return parseRows(f, edition.File, m.Headers, edition.Rows)
}
