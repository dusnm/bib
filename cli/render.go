package cli

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/dusnm/bib/fold"
	"github.com/dusnm/bib/store"
)

const (
	tabWidth  = 8
	minWrap   = 20 // narrower than this and lines are not wrapped
	highlight = "\x1b[1;31m"
	reset     = "\x1b[0m"
	missing   = "—"
)

// render prints rows: a header naming the book whenever it changes, then
// one verse per line as "chapter:verse<TAB>text". With several editions
// every verse gets one line per edition, labelled with its code:
//
//	3:16	kjv  For God so loved the world, ...
//		nsp  Jer Bog je toliko voleo svet ...
//
// Lines are wrapped to the terminal width, continuing after a tab.
func (a *app) render(w io.Writer, rows []row) error {
	labelWidth := 0
	for _, ed := range a.editions {
		labelWidth = max(labelWidth, len(ed.Manifest.Code))
	}

	book := ""
	for _, r := range rows {
		if r.book != book {
			if book != "" {
				fmt.Fprintln(w)
			}

			fmt.Fprintf(w, "%s\n\n", a.header(r.book))
			book = r.book
		} else if r.gap {
			fmt.Fprintln(w, "--")
		}

		ref := fmt.Sprintf("%d:%d", r.chapter, r.verse)
		if len(a.editions) == 1 {
			a.writeWrapped(w, ref+"\t", "\t", tabWidth, a.text(r.verses[0], r.match))
			continue
		}

		for idx, ed := range a.editions {
			first := ref + "\t"
			if idx > 0 {
				first = "\t"
			}

			label := fmt.Sprintf("%-*s  ", labelWidth, ed.Manifest.Code)
			indent := "\t" + strings.Repeat(" ", labelWidth+2)
			a.writeWrapped(w, first+label, indent, tabWidth+labelWidth+2, a.text(r.verses[idx], r.match))
		}
	}

	return nil
}

// header names a book in every edition that has it: "John" or
// "John · Jovan".
func (a *app) header(osis string) string {
	var names []string
	for _, ed := range a.editions {
		if b, err := ed.Book(osis); err == nil && !contains(names, b.Name) {
			names = append(names, b.Name)
		}
	}

	return strings.Join(names, " · ")
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}

	return false
}

// text returns a verse's text, with what re matches highlighted when output
// goes to a terminal.
func (a *app) text(v *store.Verse, re *regexp.Regexp) string {
	if v == nil {
		return missing
	}

	if re == nil || !a.color {
		return v.Text
	}

	return highlightMatches(v.Text, re)
}

// highlightMatches wraps every match of re in v's folded text in color codes,
// mapping the match back to the original text.
func highlightMatches(text string, re *regexp.Regexp) string {
	folded, offsets := fold.WithOffsets(text)
	matches := re.FindAllStringIndex(folded, -1)
	if len(matches) == 0 {
		return text
	}

	var b strings.Builder
	last := 0
	for _, m := range matches {
		start, end := offsets[m[0]], offsets[m[1]]
		if start >= end || start < last {
			continue
		}

		b.WriteString(text[last:start])
		b.WriteString(highlight)
		b.WriteString(text[start:end])
		b.WriteString(reset)
		last = end
	}

	b.WriteString(text[last:])
	return b.String()
}

// writeWrapped writes first, then text wrapped so that no line is wider than
// the terminal. Continuation lines start with indent. prefixWidth is how wide
// first and indent are on screen.
func (a *app) writeWrapped(w io.Writer, first, indent string, prefixWidth int, text string) {
	width := a.width()
	avail := width - prefixWidth
	if width == 0 || avail < minWrap {
		fmt.Fprintf(w, "%s%s\n", first, text)
		return
	}

	for idx, line := range wrap(text, avail) {
		prefix := indent
		if idx == 0 {
			prefix = first
		}

		fmt.Fprintf(w, "%s%s\n", prefix, line)
	}
}

// wrap breaks text into lines of at most width visible characters, at
// spaces. A word longer than width gets a line of its own.
func wrap(text string, width int) []string {
	var lines []string
	var line strings.Builder
	lineWidth := 0
	for word := range strings.FieldsSeq(text) {
		ww := visibleWidth(word)
		if lineWidth > 0 && lineWidth+1+ww > width {
			lines = append(lines, line.String())
			line.Reset()
			lineWidth = 0
		}

		if lineWidth > 0 {
			line.WriteByte(' ')
			lineWidth++
		}

		line.WriteString(word)
		lineWidth += ww
	}

	return append(lines, line.String())
}

// visibleWidth counts the runes of s that show on screen, leaving out color
// escape sequences.
func visibleWidth(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' {
			end := strings.IndexByte(s[i:], 'm')
			if end >= 0 {
				i += end + 1
				continue
			}
		}

		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
		n++
	}

	return n
}
