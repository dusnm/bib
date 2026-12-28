package cli

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/data"
	"github.com/dusnm/bib/fold"
)

// run runs bib with args and returns its exit status, stdout and stderr.
func run(t *testing.T, stdin string, env map[string]string, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	status := Run(args, Env{
		Stdin:  strings.NewReader(stdin),
		Stdout: &stdout,
		Stderr: &stderr,
		Getenv: func(k string) string { return env[k] },
		Data:   data.FS,
	})

	return status, stdout.String(), stderr.String()
}

func TestLookup(t *testing.T) {
	status, out, errOut := run(t, "", nil, "John", "3:16")
	require.Equal(t, ExitOK, status, errOut)
	require.Equal(t, "John\n\n3:16\tFor God so loved the world, that he gave his only begotten Son, that whosoever believeth in him should not perish, but have everlasting life.\n", out)
}

func TestLookupSeveral(t *testing.T) {
	status, out, _ := run(t, "", nil, "Gen 1:31-2:1; 3:1; Exod 1:1")
	require.Equal(t, ExitOK, status)

	var refs []string
	for line := range strings.SplitSeq(out, "\n") {
		if ref, _, ok := strings.Cut(line, "\t"); ok {
			refs = append(refs, ref)
		}
	}

	require.Equal(t, []string{"1:31", "2:1", "3:1", "1:1"}, refs)
	require.Contains(t, out, "\nExodus\n\n1:1\t")
}

func TestEditionFromEnv(t *testing.T) {
	status, out, _ := run(t, "", map[string]string{"BIB_EDITION": "nsp"}, "Post 1:1")
	require.Equal(t, ExitOK, status)
	require.Equal(t, "Postanje\n\n1:1\tU početku stvori Bog nebo i zemlju.\n", out)

	_, out, _ = run(t, "", map[string]string{"BIB_EDITION": "nsp"}, "-e", "kjv", "Gen 1:1")
	require.Contains(t, out, "In the beginning", "-e wins over $BIB_EDITION")
}

func TestParallel(t *testing.T) {
	status, out, _ := run(t, "", nil, "-e", "kjv,dk", "Ezek 20:49")
	require.Equal(t, ExitOK, status, "dk numbers Ezek 20:49 as 21:5, but kjv has it")
	require.Equal(t, "Ezekiel · Jezekilj\n\n20:49\tkjv  Then said I, Ah Lord GOD! they say of me, Doth he not speak parables?\n\tdk   —\n", out)

	status, _, errOut := run(t, "", nil, "-e", "kjv,dk", "Ezek 20:50")
	require.Equal(t, ExitNotFound, status)
	require.Contains(t, errOut, "verse not found")
}

func TestSearch(t *testing.T) {
	status, out, _ := run(t, "", nil, "-e", "nsp", "Post 1/medjutim")
	require.Equal(t, ExitOK, status)
	require.Contains(t, out, "1:2\tMeđutim, zemlja")

	status, out, _ = run(t, "", nil, "-C1", "John 3/so loved")
	require.Equal(t, ExitOK, status)
	require.Equal(t, 3, strings.Count(out, "\n3:"), "a match and one verse either side")

	_, out, _ = run(t, "", nil, "-A", "0", "-C", "1", "John 3:1-20/(so loved|Nicodemus)")
	require.Contains(t, out, "\n--\n", "groups that are not next to each other are separated")

	status, _, errOut := run(t, "", nil, "/xyzzy")
	require.Equal(t, ExitNotFound, status)
	require.Equal(t, "bib: no matches for \"xyzzy\"\n", errOut)

	status, _, errOut = run(t, "", nil, "/(")
	require.Equal(t, ExitUsage, status)
	require.Contains(t, errOut, "invalid search")
}

func TestErrors(t *testing.T) {
	tests := []struct {
		args   []string
		status int
		msg    string
	}{
		{[]string{"Xyz 1"}, ExitNotFound, `bib: unknown book: "Xyz" in kjv`},
		{[]string{"Jo 1"}, ExitNotFound, `bib: ambiguous book: "Jo" in kjv could be`},
		{[]string{"Gen 51"}, ExitNotFound, `bib: chapter not found: book "Gen", chapter 51`},
		{[]string{"Gen 1:32"}, ExitNotFound, `bib: verse not found: book "Gen", chapter 1, verse 32`},
		{[]string{"Gen 1:x"}, ExitUsage, `bib: invalid reference: "Gen 1:x"`},
		{[]string{"-e", "zzz", "Gen"}, ExitNotFound, `bib: unknown edition: "zzz" (bib -E lists the editions)`},
		{[]string{"-C", "-1", "/a"}, ExitUsage, `bib: context must not be negative`},
		{[]string{"-x"}, ExitUsage, `flag provided but not defined: -x`},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			status, out, errOut := run(t, "", nil, tt.args...)
			require.Equal(t, tt.status, status)
			require.Empty(t, out)
			require.Contains(t, errOut, tt.msg)
		})
	}
}

func TestStdin(t *testing.T) {
	status, out, errOut := run(t, "John 3:16\n\nXyz\nGen 1:1\nq\nExod 1:1\n", nil)
	require.Equal(t, ExitOK, status, "the last reference worked")
	require.Contains(t, out, "3:16\tFor God")
	require.Contains(t, out, "1:1\tIn the beginning")
	require.NotContains(t, out, "Exodus", "q stops reading")
	require.Contains(t, errOut, `unknown book: "Xyz"`)
}

func TestListings(t *testing.T) {
	_, out, _ := run(t, "", nil, "-E")
	require.True(t, strings.HasPrefix(out, "CODE  NAME"))
	require.Contains(t, out, "\nnsp   Novi srpski prevod")

	_, out, _ = run(t, "", nil, "-e", "nta", "-l")
	require.Regexp(t, `\nActsJohn +ActsJohn +Acts of John +98 \(18-115\)\n`, out)

	_, out, _ = run(t, "", nil, "-licenses")
	require.Contains(t, out, "nsp: Novi srpski prevod")
	require.Contains(t, out, "CC-BY-SA-4.0 (licenses/CC-BY-SA-4.0.txt)")

	status, out, _ := run(t, "", nil, "-show", "licenses/Unlicense.txt")
	require.Equal(t, ExitOK, status)
	require.True(t, strings.HasPrefix(out, "This is free and unencumbered software"))
}

func TestVersion(t *testing.T) {
	var stdout bytes.Buffer
	status := Run([]string{"-version"}, Env{
		Stdout:  &stdout,
		Stderr:  &stdout,
		Getenv:  func(string) string { return "" },
		Data:    data.FS,
		Version: "v1.2.3",
	})

	require.Equal(t, ExitOK, status)
	require.Equal(t, "bib v1.2.3\n", stdout.String())
}

func TestAttachedCounts(t *testing.T) {
	require.Equal(t,
		[]string{"-A=3", "-B=10", "-C=2", "-e", "kjv", "-C=1"},
		attachedCounts([]string{"-A3", "-B10", "-C2", "-e", "kjv", "-C1"}),
	)
	require.Equal(t, []string{"John", "-C1"}, attachedCounts([]string{"John", "-C1"}))
	require.Equal(t,
		[]string{"-e", "nsp,kjv", "-C=1", "-A=2", "-show", "x"},
		attachedCounts([]string{"-e", "nsp,kjv", "-C1", "--A2", "-show", "x"}),
	)
}

func TestWrap(t *testing.T) {
	require.Equal(t, []string{"aaa bbb", "ccc"}, wrap("aaa bbb ccc", 7))
	require.Equal(t, []string{"aaaaaaaaaa", "b"}, wrap("aaaaaaaaaa b", 5), "long words get their own line")
	require.Equal(t, []string{"\x1b[1;31maaa\x1b[0m bbb"}, wrap("\x1b[1;31maaa\x1b[0m bbb", 7), "color codes take no room")
}

func TestHighlight(t *testing.T) {
	re := regexp.MustCompile(fold.Pattern("medjutim|bog"))
	require.Equal(t,
		highlight+"Međutim"+reset+", "+highlight+"Bog"+reset+" je",
		highlightMatches("Međutim, Bog je", re),
	)
}
