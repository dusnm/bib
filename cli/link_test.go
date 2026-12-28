package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/data"
)

// runAs runs bib under the given program name, with $BIB_EDITION set to nsp
// and no home directory.
func runAs(t *testing.T, name, executable string, args ...string) (int, string, string) {
	t.Helper()

	return runAsEnv(t, map[string]string{"BIB_EDITION": "nsp"}, name, executable, args...)
}

// runAsEnv is runAs with the given environment.
func runAsEnv(t *testing.T, env map[string]string, name, executable string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	status := Run(args, Env{
		Stdin:      strings.NewReader(""),
		Stdout:     &stdout,
		Stderr:     &stderr,
		Getenv:     func(k string) string { return env[k] },
		Data:       data.FS,
		Name:       name,
		Executable: executable,
	})

	return status, stdout.String(), stderr.String()
}

func TestProgramNameIsTheEdition(t *testing.T) {
	status, out, errOut := runAs(t, "/home/me/.local/bin/nta", "", "GosJud", "1-2")
	require.Equal(t, ExitOK, status, errOut)
	require.True(t, strings.HasPrefix(out, "Gospel of Judas\n\n1:1\t"))
	require.Contains(t, out, "\n2:1\t")

	_, out, _ = runAs(t, filepath.Join("bin", "kjv.exe"), "", "Gen 1:1")
	require.Contains(t, out, "In the beginning", "the name wins over $BIB_EDITION")

	_, out, _ = runAs(t, "nta", "", "-e", "kjv", "Gen 1:1")
	require.Contains(t, out, "In the beginning", "-e wins over the name")

	_, out, _ = runAs(t, "bib", "", "Post 1:1")
	require.Contains(t, out, "U početku", "as bib, $BIB_EDITION applies")

	_, out, _ = runAs(t, "something-else", "", "Post 1:1")
	require.Contains(t, out, "U početku", "a name that is no edition changes nothing")

	_, _, errOut = runAs(t, "nta", "", "-x")
	require.Contains(t, errOut, "Usage: nta [flags]")
}

func linkNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	var names []string
	for _, e := range entries {
		names = append(names, strings.TrimSuffix(e.Name(), ".exe"))
	}

	sort.Strings(names)
	return names
}

func TestLink(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	dir := filepath.Join(t.TempDir(), "bin")

	status, out, errOut := runAs(t, "bib", bin, "-link", dir)
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"bsb", "dk", "kjv", "nsp", "nta"}, linkNames(t, dir), "every edition, and dir is created")
	require.Contains(t, out, filepath.Join(dir, "nta")+" -> "+bin)
	require.Contains(t, errOut, "is not in $PATH")

	if runtime.GOOS != "windows" {
		target, err := os.Readlink(filepath.Join(dir, "nta"))
		require.NoError(t, err)
		require.Equal(t, bin, target)
	}

	status, out, _ = runAs(t, "bib", bin, "-link", dir)
	require.Equal(t, ExitOK, status, "linking again is fine")
	require.Equal(t, 5, strings.Count(out, "already runs bib"))
}

func TestLinkSomeEditions(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	dir := t.TempDir()

	status, _, errOut := runAs(t, "bib", bin, "-e", "nta,kjv", "-link", dir)
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"kjv", "nta"}, linkNames(t, dir))

	status, _, errOut = runAs(t, "bib", bin, "-e", "xyz", "-link", dir)
	require.Equal(t, ExitUsage, status)
	require.Contains(t, errOut, `unknown edition: "xyz"`)
}

func TestLinkKeepsOtherFiles(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	dir := t.TempDir()

	name := "kjv"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}

	other := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(other, []byte("someone else's kjv"), 0o755))

	status, _, errOut := runAs(t, "bib", bin, "-link", dir)
	require.Equal(t, ExitNotFound, status)
	require.Contains(t, errOut, "exists and is not bib; not replacing it")
	require.Len(t, linkNames(t, dir), 5, "the other editions are still linked")

	b, err := os.ReadFile(other)
	require.NoError(t, err)
	require.Equal(t, "someone else's kjv", string(b))
}

func TestUnlink(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	dir := t.TempDir()

	status, _, errOut := runAs(t, "bib", bin, "-link", dir)
	require.Equal(t, ExitOK, status, errOut)

	status, out, errOut := runAs(t, "bib", bin, "-e", "nta", "-unlink", dir)
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, "removed "+filepath.Join(dir, "nta")+"\n", out, "with -e, only those editions")
	require.Equal(t, []string{"bsb", "dk", "kjv", "nsp"}, linkNames(t, dir))

	status, out, errOut = runAs(t, "bib", bin, "-unlink", dir)
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, 4, strings.Count(out, "removed "))
	require.Empty(t, linkNames(t, dir))

	status, out, _ = runAs(t, "bib", bin, "-unlink", dir)
	require.Equal(t, ExitOK, status, "nothing left to remove is fine")
	require.Equal(t, "no edition commands in "+dir+"\n", out)
}

func TestUnlinkKeepsOtherFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need extra rights on Windows")
	}

	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	dir := t.TempDir()

	// Someone else's kjv, a link to some other program, and a link left over
	// from a bib that has since been moved.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "kjv"), []byte("someone else's kjv"), 0o755))
	require.NoError(t, os.Symlink("/usr/bin/true", filepath.Join(dir, "nsp")))
	require.NoError(t, os.Symlink("/gone/bin/bib", filepath.Join(dir, "nta")))

	status, out, errOut := runAs(t, "bib", bin, "-unlink", dir)
	require.Equal(t, ExitNotFound, status)
	require.Equal(t, "removed "+filepath.Join(dir, "nta")+"\n", out, "a dangling link to a bib goes")
	require.Contains(t, errOut, filepath.Join(dir, "kjv")+" is not a bib link; leaving it alone")
	require.Contains(t, errOut, filepath.Join(dir, "nsp")+" is not a bib link; leaving it alone")
	require.Equal(t, []string{"kjv", "nsp"}, linkNames(t, dir))
}

func TestLinkDefaultDir(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bib")
	require.NoError(t, os.WriteFile(bin, []byte("binary"), 0o755))
	home := t.TempDir()
	xdg := filepath.Join(t.TempDir(), "xdg-bin")

	// $XDG_BIN_HOME first.
	env := map[string]string{"HOME": home, "XDG_BIN_HOME": xdg}
	status, _, errOut := runAsEnv(t, env, "bib", bin, "-e", "nta", "-link")
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"nta"}, linkNames(t, xdg))

	status, out, errOut := runAsEnv(t, env, "bib", bin, "-unlink")
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, "removed "+filepath.Join(xdg, "nta")+"\n", out)

	// Then $XDG_DATA_HOME/../bin; a relative $XDG_BIN_HOME is ignored.
	data := filepath.Join(t.TempDir(), "data", "share")
	env = map[string]string{"HOME": home, "XDG_BIN_HOME": "relative/bin", "XDG_DATA_HOME": data}
	status, _, errOut = runAsEnv(t, env, "bib", bin, "-e", "bsb", "-link")
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"bsb"}, linkNames(t, filepath.Join(filepath.Dir(data), "bin")))

	// Then ~/.local/bin; a relative $XDG_DATA_HOME is ignored too.
	env = map[string]string{"HOME": home, "XDG_BIN_HOME": "relative/bin", "XDG_DATA_HOME": "relative/share"}
	status, _, errOut = runAsEnv(t, env, "bib", bin, "-e", "kjv", "-link")
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"kjv"}, linkNames(t, filepath.Join(home, ".local", "bin")))

	// A directory given after the flags wins.
	other := t.TempDir()
	status, _, errOut = runAsEnv(t, env, "bib", bin, "-e", "dk", "-link", other)
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, []string{"dk"}, linkNames(t, other))

	status, _, errOut = runAsEnv(t, env, "bib", bin, "-link", other, "another")
	require.Equal(t, ExitUsage, status)
	require.Contains(t, errOut, "at most one directory")
}

func TestLinkWithoutHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows falls back to USERPROFILE")
	}

	status, _, errOut := runAsEnv(t, map[string]string{}, "bib", "/bin/true", "-link")
	require.Equal(t, ExitUsage, status)
	require.Contains(t, errOut, "give a directory: bib -link <dir>")
}
