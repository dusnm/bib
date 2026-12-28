package cli

import (
	"fmt"
	"io"
	"io/fs"
	"strings"
	"text/tabwriter"

	"github.com/dusnm/bib/manifest"
)

// listEditions prints every edition in the manifest: code, name, language.
func (a *app) listEditions(w io.Writer) error {
	m, err := a.loadManifest()
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "CODE\tNAME\tLANGUAGE\tVERSES")
	for _, ed := range m.Editions {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\n", ed.Code, ed.Name, ed.Language.Name, ed.Rows)
	}

	return tw.Flush()
}

// listBooks prints the books of every selected edition.
func (a *app) listBooks(w io.Writer) error {
	for idx, ed := range a.editions {
		if idx > 0 {
			fmt.Fprintln(w)
		}

		if len(a.editions) > 1 {
			fmt.Fprintf(w, "%s (%s)\n\n", ed.Manifest.Name, ed.Manifest.Code)
		}

		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "OSIS\tSHORT\tNAME\tCHAPTERS")
		for _, b := range ed.Books {
			first, last := b.Chapters[0].Number, b.Chapters[len(b.Chapters)-1].Number
			chapters := fmt.Sprint(len(b.Chapters))
			if first != 1 {
				chapters = fmt.Sprintf("%d (%d-%d)", len(b.Chapters), first, last)
			}

			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", b.OSISID, b.ShortCode, b.Name, chapters)
		}

		if err := tw.Flush(); err != nil {
			return err
		}
	}

	return nil
}

// listLicenses prints, for every edition in the manifest, where its text
// came from, under which licence, and how to attribute it. The texts are
// built into the binary, so the binary has to carry these notices.
func (a *app) listLicenses(w io.Writer) error {
	m, err := a.loadManifest()
	if err != nil {
		return err
	}

	fmt.Fprintln(w, "bib contains the following texts. Licence texts and the evidence for each")
	fmt.Fprintln(w, "source are built in too: print them with bib -show <file>.")
	for _, ed := range m.Editions {
		fmt.Fprintf(w, "\n%s: %s (%s)\n", ed.Code, ed.Name, ed.Language.Name)
		if ed.Notes != "" {
			a.field(w, "Notes", ed.Notes)
		}

		for _, src := range ed.Sources {
			fmt.Fprintln(w)
			a.source(w, src)
		}
	}

	return nil
}

func (a *app) source(w io.Writer, src manifest.Source) {
	if len(src.Books) > 0 {
		a.field(w, "Books", strings.Join(src.Books, ", "))
	}

	a.field(w, "Title", src.Title)
	a.field(w, "Translator", src.Translator)
	a.field(w, "Publisher", src.Publisher)
	a.field(w, "URL", src.URL)

	license := src.License.Code
	if src.License.File != "" {
		license += " (" + src.License.File + ")"
	}

	a.field(w, "Licence", license)
	a.field(w, "Attribution", src.Attribution)
	a.field(w, "Note", src.Note)
	a.field(w, "Evidence", strings.Join(src.Evidence, ", "))
}

// field prints "  Label:  value", wrapping value under itself.
func (a *app) field(w io.Writer, label, value string) {
	if value == "" {
		return
	}

	const labelWidth = 13
	first := fmt.Sprintf("  %-*s", labelWidth, label+":")
	a.writeWrapped(w, first, strings.Repeat(" ", len(first)), len(first), value)
}

// showFile prints a file from the embedded data, such as a licence text.
func (a *app) showFile(name string) int {
	b, err := fs.ReadFile(a.env.Data, strings.TrimPrefix(name, "data/"))
	if err != nil {
		return a.fail(fmt.Errorf("%s: %w (see bib -licenses for the files)", name, fs.ErrNotExist))
	}

	a.page(b)
	return ExitOK
}
