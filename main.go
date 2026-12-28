// Command bib reads verse-numbered texts: the King James Version, the Berean
// Standard Bible, two Serbian translations and the New Testament Apocrypha.
// Run bib -h for usage.
package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"

	"golang.org/x/term"

	"github.com/dusnm/bib/cli"
	"github.com/dusnm/bib/data"
)

// version is set at build time by the release workflow:
// go build -ldflags "-X main.version=v1.0.0". Without it, the module version
// from go install is used.
var version = ""

func buildVersion() string {
	if version != "" {
		return version
	}

	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}

	return "(devel)"
}

// executable returns the absolute path of the real binary, following the
// links -link makes, or "" if it cannot be found.
func executable() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}

	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return path
}

func main() {
	env := cli.Env{
		Stdin:          os.Stdin,
		Stdout:         os.Stdout,
		Stderr:         os.Stderr,
		Getenv:         os.Getenv,
		Data:           data.FS,
		Version:        buildVersion(),
		Name:           os.Args[0],
		Executable:     executable(),
		StdinTerminal:  term.IsTerminal(int(os.Stdin.Fd())),
		StdoutTerminal: term.IsTerminal(int(os.Stdout.Fd())),
	}

	if env.StdoutTerminal {
		env.Width, env.Height, _ = term.GetSize(int(os.Stdout.Fd()))
	}

	if env.StdinTerminal && env.StdoutTerminal {
		env.Prompt = prompt
	}

	os.Exit(cli.Run(os.Args[1:], env))
}

// prompt reads lines at a "bib> " prompt with line editing and history,
// handing each to handle. The terminal is in raw mode only while a line is
// being read, so output and the pager work as usual in between.
func prompt(handle func(line string) bool) error {
	fd := int(os.Stdin.Fd())
	rw := struct {
		io.Reader
		io.Writer
	}{os.Stdin, os.Stdout}
	t := term.NewTerminal(rw, "bib> ")

	for {
		state, err := term.MakeRaw(fd)
		if err != nil {
			return err
		}

		if w, h, err := term.GetSize(fd); err == nil {
			t.SetSize(w, h)
		}

		line, err := t.ReadLine()
		term.Restore(fd, state)
		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return err
		}

		if !handle(line) {
			return nil
		}
	}
}
