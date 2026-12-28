package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"
)

// DefaultPager is used when $PAGER is not set.
const DefaultPager = "less -R"

// page writes b to stdout. When stdout is a terminal and b has more lines
// than fit on it, b goes through $PAGER instead, unless -P was given.
func (a *app) page(b []byte) {
	if len(b) == 0 {
		return
	}

	if a.opts.noPager || !a.env.StdoutTerminal || a.env.Height <= 0 ||
		bytes.Count(b, []byte{'\n'}) < a.env.Height || runtime.GOOS == "windows" {
		a.env.Stdout.Write(b)
		return
	}

	pager := strings.TrimSpace(a.env.Getenv("PAGER"))
	if pager == "" {
		pager = DefaultPager
	}

	cmd := exec.Command("sh", "-c", pager)
	cmd.Stdin = bytes.NewReader(b)
	cmd.Stdout = a.env.Stdout
	cmd.Stderr = a.env.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			// The pager ran and the user quit it; whatever it says, the
			// output was shown.
			return
		}

		fmt.Fprintf(a.env.Stderr, "bib: pager %q: %v\n", pager, err)
		a.env.Stdout.Write(b)
	}
}

// interactive reads references until input ends: from the bib> prompt when
// stdin is a terminal, otherwise one per line from stdin. A reference that
// fails prints its error and the next one is read. Reading from stdin, the
// exit status is that of the last reference; at the prompt it is 0.
func (a *app) interactive() int {
	status := ExitOK
	handle := func(line string) bool {
		line = strings.TrimSpace(line)
		switch line {
		case "":
			return true
		case "q", "quit", "exit":
			return false
		case "?", "help":
			fmt.Fprint(a.env.Stdout, usage)
			fmt.Fprintln(a.env.Stdout, "  (flags are given when starting bib; type q to quit)")
			return true
		}

		status = a.output(func(w io.Writer) error {
			return a.lookup(w, line)
		})

		return true
	}

	if a.env.Prompt != nil && a.env.StdinTerminal {
		if err := a.env.Prompt(handle); err != nil {
			return a.fail(err)
		}

		// At the prompt the user has seen every error already.
		return ExitOK
	}

	sc := bufio.NewScanner(a.env.Stdin)
	for sc.Scan() {
		if !handle(sc.Text()) {
			break
		}
	}

	if err := sc.Err(); err != nil {
		return a.fail(err)
	}

	return status
}
