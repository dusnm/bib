package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// programEdition returns the edition named by the program's name, for a
// command created by -link: run as "nta", bib reads the nta edition. It is
// "" when the name is bib or not an edition's code.
func (a *app) programEdition() string {
	name := strings.TrimSuffix(filepath.Base(a.env.Name), ".exe")
	if name == "" || name == "." || name == "bib" {
		return ""
	}

	m, err := a.loadManifest()
	if err != nil {
		return ""
	}

	if _, ok := m.Edition(name); !ok {
		return ""
	}

	return name
}

// commandDir returns the directory -link and -unlink work in: the one given
// after the flags, else the first of these:
//
//	$XDG_BIN_HOME            not in the XDG Base Directory Specification,
//	                         but a common extension of it
//	$XDG_DATA_HOME/../bin    ~/.local/bin unless the data directory moved
//	~/.local/bin             where the specification puts a user's programs
//
// A variable that is not an absolute path is ignored, as the specification
// says of its own variables.
func (a *app) commandDir(args []string) (string, error) {
	switch len(args) {
	case 0:
	case 1:
		return args[0], nil
	default:
		return "", usageError{errors.New("-link and -unlink take at most one directory")}
	}

	if dir := a.env.Getenv("XDG_BIN_HOME"); filepath.IsAbs(dir) {
		return dir, nil
	}

	if data := a.env.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		return filepath.Join(data, "..", "bin"), nil
	}

	home := a.env.Getenv("HOME")
	if home == "" && runtime.GOOS == "windows" {
		home = a.env.Getenv("USERPROFILE")
	}

	if filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "bin"), nil
	}

	return "", usageError{errors.New("no home directory to find ~/.local/bin in; give a directory: bib -link <dir>")}
}

// command is one edition's command in a -link directory.
type command struct {
	code string
	path string
}

// commands returns the commands -link and -unlink work on in dir: one per
// edition, or per edition given with -e.
func (a *app) commands(dir string) ([]command, error) {
	m, err := a.loadManifest()
	if err != nil {
		return nil, err
	}

	codes := a.opts.editions
	if !a.opts.explicitE {
		codes = nil
		for _, ed := range m.Editions {
			codes = append(codes, ed.Code)
		}
	}

	if dir, err = filepath.Abs(dir); err != nil {
		return nil, err
	}

	var cmds []command
	for _, code := range codes {
		if _, ok := m.Edition(code); !ok {
			return nil, usageError{fmt.Errorf("unknown edition: %q (bib -E lists the editions)", code)}
		}

		name := code
		if runtime.GOOS == "windows" {
			name += ".exe"
		}

		cmds = append(cmds, command{code, filepath.Join(dir, name)})
	}

	return cmds, nil
}

// link creates, in dir, a command named after each edition that runs this
// binary, so that "nta GosJud 1-2" works like "bib -e nta GosJud 1-2". The
// commands are symbolic links (hard links where symbolic ones are not
// allowed, as on Windows without developer mode). With -e only the editions
// given get one. A link that is already there is left alone; any other file
// of the same name is not replaced.
func (a *app) link(dir string) int {
	cmds, err := a.commands(dir)
	if err != nil {
		return a.fail(err)
	}

	target := a.env.Executable
	if target == "" {
		return a.fail(errors.New("cannot find the bib binary to link to"))
	}

	dir = filepath.Dir(cmds[0].path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return a.fail(err)
	}

	failed := false
	for _, cmd := range cmds {
		switch done, err := makeLink(target, cmd.path); {
		case err != nil:
			fmt.Fprintf(a.env.Stderr, "bib: %v\n", err)
			failed = true
			continue
		case done:
			fmt.Fprintf(a.env.Stdout, "%s -> %s\n", cmd.path, target)
		default:
			fmt.Fprintf(a.env.Stdout, "%s already runs bib\n", cmd.path)
		}

		// Another command of the same name may come first in $PATH.
		if found, err := exec.LookPath(cmd.code); err == nil && !samePath(found, cmd.path) {
			fmt.Fprintf(a.env.Stderr, "bib: note: %s is also a command; whichever comes first in $PATH runs\n", found)
		}
	}

	if !slices.ContainsFunc(filepath.SplitList(a.env.Getenv("PATH")), func(p string) bool { return samePath(p, dir) }) {
		fmt.Fprintf(a.env.Stderr, "bib: note: %s is not in $PATH; add it to run the commands by name\n", dir)
	}

	if failed {
		return ExitNotFound
	}

	return ExitOK
}

// unlink removes, from dir, the edition commands that -link made: links to
// this binary, or symbolic links to any binary named bib, which covers links
// left behind when bib was moved or reinstalled. With -e only the editions
// given are removed. Files of the same name that are not bib links are left
// alone, and editions without a command are skipped.
func (a *app) unlink(dir string) int {
	cmds, err := a.commands(dir)
	if err != nil {
		return a.fail(err)
	}

	failed, removed := false, 0
	for _, cmd := range cmds {
		info, err := os.Lstat(cmd.path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			fmt.Fprintf(a.env.Stderr, "bib: %v\n", err)
			failed = true
			continue
		case !isBibLink(cmd.path, info, a.env.Executable):
			fmt.Fprintf(a.env.Stderr, "bib: %s is not a bib link; leaving it alone\n", cmd.path)
			failed = true
			continue
		}

		if err := os.Remove(cmd.path); err != nil {
			fmt.Fprintf(a.env.Stderr, "bib: %v\n", err)
			failed = true
			continue
		}

		fmt.Fprintf(a.env.Stdout, "removed %s\n", cmd.path)
		removed++
	}

	if removed == 0 && !failed {
		fmt.Fprintf(a.env.Stdout, "no edition commands in %s\n", filepath.Dir(cmds[0].path))
	}

	if failed {
		return ExitNotFound
	}

	return ExitOK
}

// isBibLink reports whether path is a command made by -link: a link to the
// running binary, or a symbolic link whose target is named bib, even if that
// target is gone.
func isBibLink(path string, info fs.FileInfo, executable string) bool {
	if executable != "" {
		if same, _ := linksTo(path, info, executable); same {
			return true
		}
	}

	if info.Mode()&fs.ModeSymlink == 0 {
		return false
	}

	target, err := os.Readlink(path)
	if err != nil {
		return false
	}

	base := strings.TrimSuffix(filepath.Base(target), ".exe")
	return base == "bib"
}

// makeLink links path to target. done is false if path already links to
// target. Anything else at path is an error, and is left alone.
func makeLink(target, path string) (done bool, err error) {
	info, err := os.Lstat(path)
	switch {
	case err == nil:
		if same, _ := linksTo(path, info, target); same {
			return false, nil
		}

		return false, fmt.Errorf("%s exists and is not bib; not replacing it", path)
	case !errors.Is(err, fs.ErrNotExist):
		return false, err
	}

	if err := os.Symlink(target, path); err != nil {
		if hardErr := os.Link(target, path); hardErr != nil {
			return false, fmt.Errorf("%s: %w", path, err)
		}
	}

	return true, nil
}

// linksTo reports whether path, described by info, is a link to target:
// a symbolic link that resolves to it, or a hard link to the same file.
func linksTo(path string, info fs.FileInfo, target string) (bool, error) {
	targetInfo, err := os.Stat(target)
	if err != nil {
		return false, err
	}

	if info.Mode()&fs.ModeSymlink != 0 {
		resolved, err := os.Stat(path)
		if err != nil {
			return false, err
		}

		return os.SameFile(resolved, targetInfo), nil
	}

	return os.SameFile(info, targetInfo), nil
}

// samePath reports whether two paths name the same file or directory.
func samePath(a, b string) bool {
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(ia, ib)
}
