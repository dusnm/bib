// Package cli is bib's command line: reference lookups, search, listings,
// an interactive prompt and a pager.
//
//	bib [flags] <reference>[; <reference>]...
//	bib [flags]                 read references from a bib> prompt or stdin
//
// The editions come from the embedded data. Only the editions selected with
// -e (or $BIB_EDITION, or kjv) are loaded.
package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/dusnm/bib/books"
	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/store"
)

// DefaultEdition is the edition used when neither -e nor $BIB_EDITION says.
const DefaultEdition = "kjv"

// Exit statuses.
const (
	ExitOK       = 0
	ExitNotFound = 1 // an unknown book, a reference out of range, no matches
	ExitUsage    = 2 // bad flags or a reference that does not parse
)

// Env is what the command line runs in. main fills it from the process;
// tests fill it by hand.
type Env struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	// Getenv reads environment variables: BIB_EDITION and PAGER.
	Getenv func(string) string

	// Data holds manifest.json, aliases.json and the editions.
	Data fs.FS

	// Version is what -version prints.
	Version string

	// Name is the name the program was run as (os.Args[0]). Run as the code
	// of an edition, such as nta, that edition is the default.
	Name string

	// Executable is the absolute path of the running binary, which -link
	// points the edition commands at.
	Executable string

	// StdinTerminal and StdoutTerminal say whether stdin and stdout are
	// terminals. Width and Height are stdout's size, when it is one.
	StdinTerminal  bool
	StdoutTerminal bool
	Width, Height  int

	// Prompt runs the interactive bib> prompt, calling handle for every line
	// until it returns false or input ends. It is nil when stdin is not a
	// terminal, in which case lines are read from Stdin without a prompt.
	Prompt func(handle func(line string) bool) error
}

// options are the parsed flags.
type options struct {
	editions     []string
	noWrap       bool
	noPager      bool
	after        int
	before       int
	listEditions bool
	listBooks    bool
	licenses     bool
	show         string
	version      bool
	link         bool
	unlink       bool
	explicitE    bool // -e was given, not just defaulted
}

// app is one run of the command line.
type app struct {
	env      Env
	opts     options
	store    *store.Store
	editions []*store.Edition
	resolver *books.Resolver
	color    bool
}

const usage = `Usage: bib [flags] <reference>[; <reference>]...

References:
  <Book>                        the whole book
  <Book> <Ch>                   a chapter, e.g. John 3
  <Book> <Ch>-<Ch>              chapters, e.g. Gen 1-3
  <Book> <Ch>:<V>[,<V>]...      verses, e.g. John 3:16,18
  <Book> <Ch>:<V>-<V>           a range, e.g. Gen 1:1-3
  <Book> <Ch>:<V>-<Ch>:<V>      a range across chapters, e.g. Gen 1:31-2:3
  /<search>                     search every book (a regular expression,
                                ignoring case and diacritics)
  <Book>/<search>               search one book
  <Book> <Ch>/<search>          search a chapter or passage

Books are named by OSIS ID, short code, full name or an unambiguous prefix,
in the edition's language or by a traditional name: Gen, Post, 1. Mojsijeva.
Separate references with ";". With no reference, bib reads references from
an interactive prompt, or from stdin when it is not a terminal.

bib -link [dir] makes a command for each edition, so that "nta GosJud 1-2"
reads the nta edition; bib -unlink [dir] removes them. The directory defaults
to the first of $XDG_BIN_HOME, $XDG_DATA_HOME/../bin and ~/.local/bin.

Flags:
`

// Run runs the command line with args (without the program name) and returns
// the exit status.
func Run(args []string, env Env) int {
	a := &app{env: env}
	refs, status, ok := a.parseFlags(args)
	if !ok {
		return status
	}

	switch {
	case a.opts.link, a.opts.unlink:
		dir, err := a.commandDir(refs)
		if err != nil {
			return a.fail(err)
		}

		if a.opts.link {
			return a.link(dir)
		}

		return a.unlink(dir)
	case a.opts.version:
		fmt.Fprintf(a.env.Stdout, "bib %s\n", a.env.Version)
		return ExitOK
	case a.opts.show != "":
		return a.showFile(a.opts.show)
	case a.opts.listEditions:
		return a.output(a.listEditions)
	case a.opts.licenses:
		return a.output(a.listLicenses)
	}

	if err := a.load(); err != nil {
		return a.fail(err)
	}

	if a.opts.listBooks {
		return a.output(a.listBooks)
	}

	if len(refs) == 0 {
		return a.interactive()
	}

	return a.output(func(w io.Writer) error {
		return a.lookup(w, strings.Join(refs, " "))
	})
}

func (a *app) parseFlags(args []string) (refs []string, status int, ok bool) {
	named := a.programEdition()
	program := "bib"
	if named != "" {
		program = named
	}

	fl := flag.NewFlagSet(program, flag.ContinueOnError)
	fl.SetOutput(a.env.Stderr)
	fl.Usage = func() {
		fmt.Fprint(fl.Output(), strings.Replace(usage, "Usage: bib", "Usage: "+program, 1))
		fl.PrintDefaults()
	}

	// The edition: -e, else the name bib was run as, else $BIB_EDITION,
	// else kjv.
	def := named
	if def == "" {
		def = a.env.Getenv("BIB_EDITION")
	}

	if def == "" {
		def = DefaultEdition
	}

	editions := fl.String("e", def, "`editions` to read, comma-separated; several are shown in parallel\n(default from $BIB_EDITION)")
	context := fl.Int("C", 0, "show `n` verses of context around search matches")
	fl.IntVar(&a.opts.after, "A", 0, "show `n` verses of context after search matches")
	fl.IntVar(&a.opts.before, "B", 0, "show `n` verses of context before search matches")
	fl.BoolVar(&a.opts.noWrap, "W", false, "do not wrap lines to the terminal width")
	fl.BoolVar(&a.opts.noPager, "P", false, "do not page long output through $PAGER")
	fl.BoolVar(&a.opts.listEditions, "E", false, "list the editions")
	fl.BoolVar(&a.opts.listBooks, "l", false, "list the books of the selected editions")
	fl.BoolVar(&a.opts.licenses, "licenses", false, "show the licence and attribution of every edition")
	fl.StringVar(&a.opts.show, "show", "", "print an embedded `file`, e.g. licenses/CC-BY-SA-4.0.txt")
	fl.BoolVar(&a.opts.version, "version", false, "print the version and exit")
	fl.BoolVar(&a.opts.link, "link", false, "create a command for each edition, e.g. nta, in the directory given\nafter the flags, else the first of $XDG_BIN_HOME, $XDG_DATA_HOME/../bin\nand ~/.local/bin; with -e, only for the editions given")
	fl.BoolVar(&a.opts.unlink, "unlink", false, "remove the edition commands -link made, from the same directory;\nwith -e, only those of the editions given")

	if err := fl.Parse(attachedCounts(args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, ExitOK, false
		}

		return nil, ExitUsage, false
	}

	if *context < 0 || a.opts.after < 0 || a.opts.before < 0 {
		fmt.Fprintln(a.env.Stderr, "bib: context must not be negative")
		return nil, ExitUsage, false
	}

	fl.Visit(func(f *flag.Flag) {
		if f.Name == "e" {
			a.opts.explicitE = true
		}
	})

	a.opts.after = max(a.opts.after, *context)
	a.opts.before = max(a.opts.before, *context)

	for code := range strings.SplitSeq(*editions, ",") {
		if code = strings.TrimSpace(code); code != "" {
			a.opts.editions = append(a.opts.editions, code)
		}
	}

	if len(a.opts.editions) == 0 {
		fmt.Fprintln(a.env.Stderr, "bib: no edition given to -e")
		return nil, ExitUsage, false
	}

	a.color = a.env.StdoutTerminal
	return fl.Args(), ExitOK, true
}

// attachedCounts rewrites grep-style -A3, -B3 and -C3, which package flag
// does not understand, to -A=3, -B=3 and -C=3. It stops where package flag
// stops: at "--" or the first argument that is neither a flag nor a flag's
// value.
func attachedCounts(args []string) []string {
	takesValue := map[string]bool{"e": true, "A": true, "B": true, "C": true, "show": true}

	out := make([]string, len(args))
	copy(out, args)
	for idx := 0; idx < len(out); idx++ {
		arg := out[idx]
		if arg == "--" || !strings.HasPrefix(arg, "-") {
			break
		}

		name := strings.TrimLeft(arg, "-")
		switch {
		case len(name) > 1 && strings.ContainsRune("ABC", rune(name[0])) && name[1] >= '0' && name[1] <= '9':
			out[idx] = "-" + name[:1] + "=" + name[1:]
		case takesValue[name]:
			idx++ // skip the value, e.g. "kjv,nsp" after -e
		}
	}

	return out
}

// load loads the selected editions and the book resolver of the first.
func (a *app) load() error {
	s, err := store.Load(a.env.Data, a.opts.editions...)
	if errors.Is(err, store.ErrUnknownEdition) {
		return fmt.Errorf("%w (bib -E lists the editions)", err)
	}

	if err != nil {
		return err
	}

	a.store = s
	for _, code := range a.opts.editions {
		ed, err := s.Edition(code)
		if err != nil {
			return err
		}

		if !containsEdition(a.editions, ed) {
			a.editions = append(a.editions, ed)
		}
	}

	aliases, err := books.LoadAliases(a.env.Data)
	if err != nil {
		return err
	}

	a.resolver = books.NewResolver(a.editions[0], aliases)
	return nil
}

func containsEdition(eds []*store.Edition, ed *store.Edition) bool {
	for _, e := range eds {
		if e == ed {
			return true
		}
	}

	return false
}

// fail prints err and returns the exit status for it.
func (a *app) fail(err error) int {
	fmt.Fprintf(a.env.Stderr, "bib: %v\n", err)
	var u usageError
	if errors.As(err, &u) {
		return ExitUsage
	}

	return ExitNotFound
}

// usageError marks errors in what the user typed, as opposed to references
// that parse but do not exist.
type usageError struct{ error }

func (u usageError) Unwrap() error { return u.error }

// output runs write into a buffer, then sends the buffer to stdout, through
// the pager if it is longer than the terminal.
func (a *app) output(write func(io.Writer) error) int {
	var buf bytes.Buffer
	err := write(&buf)
	a.page(buf.Bytes())
	if err != nil {
		return a.fail(err)
	}

	return ExitOK
}

// width returns the width to wrap to, or 0 for no wrapping.
func (a *app) width() int {
	if a.opts.noWrap || !a.env.StdoutTerminal {
		return 0
	}

	return a.env.Width
}

// loadManifest reads the manifest, for listings that need no editions.
func (a *app) loadManifest() (*manifest.Manifest, error) {
	return manifest.LoadManifest(a.env.Data)
}
