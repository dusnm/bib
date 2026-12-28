# bib

[![License: AGPL-3.0](https://img.shields.io/github/license/dusnm/bib)](LICENSE)
[![Release](https://img.shields.io/github/v/release/dusnm/bib)](https://github.com/dusnm/bib/releases/latest)

A reader for verse-numbered texts, in the spirit of
[layeh/kjv](https://github.com/layeh/kjv): look up passages, search them,
and read several editions side by side, from the command line.

The texts are embedded into the binary and loaded into memory at startup, so
there is no database and nothing to install besides the binary.

## Install

Download a binary for your system from the
[releases](https://github.com/dusnm/bib/releases), or build it with Go 1.27
or newer:

```bash
go install github.com/dusnm/bib@latest
```

To read an edition by its own command, such as `nta GosJud 1-2` or
`kjv John 3:16`, let bib make a command for each edition:

```bash
bib -link                  # nta, nsp, kjv, bsb and dk
bib -e nta,kjv -link       # only those two
bib -link ~/bin            # somewhere else
```

A directory given after the flags is used if there is one. Otherwise the
commands go in the first of these:

1. `$XDG_BIN_HOME`, which is not part of the XDG Base Directory
   Specification but a common extension of it
2. `$XDG_DATA_HOME/../bin`, which is `~/.local/bin` unless the data
   directory has been moved
3. `~/.local/bin`, where the specification puts a user's programs

Variables that are not absolute paths are ignored. The directory should be
on your `$PATH`, and bib says so when it is not.

The commands are symbolic links to bib, which reads the edition named by the
command it was run as; `-e` still overrides it. To remove them:

```bash
bib -unlink                # all of them
bib -e nta -unlink         # only nta
```

bib only ever replaces or removes its own links, never another file of the
same name.

## Usage

```

bib John 3:16                  a verse (King James Version by default)
bib -e nsp Post 1:1-3          another edition; books in its own language
bib Gen 1:31-2:3; 3:1          ranges across chapters, several references
bib Ps 23                      a whole chapter
bib /so loved                  search (a regular expression, ignoring case)
bib -C2 John/love              search one book, two verses of context
bib -e nsp /medjutim           diacritics are ignored: matches "Međutim"
bib -e kjv,nsp John 3:16       editions side by side
bib                            an interactive bib> prompt
bib -E | -l | -licenses        list editions, books, licences
```

Books are named by OSIS ID (`Gen`), the edition's short code (`Post`), full
name (`Postanje`), a traditional name from [`data/aliases.json`](data/aliases.json)
(`1. Mojsijeva`, `Song of Songs`) or any unambiguous prefix. Set
`$BIB_EDITION` to change the default edition. Long output goes through
`$PAGER` (`less -R` by default) when stdout is a terminal; `-P` turns that
off and `-W` turns off wrapping.

With several editions, verses are lined up by chapter and verse number. Where
an edition numbers a passage differently it shows `—` at that number: the
Daničić–Karadžić text has Ezek 20:45–49 as Ezek 21:1–5, so `bib -e kjv,dk
Ezek 20:45` shows the KJV verse next to a dash.

## Editions

| Code  | Name                                       | Language | Verses | Licence        |
|-------|--------------------------------------------|----------|-------:|----------------|
| `kjv` | King James Version                         | English  | 31,102 | Unlicense      |
| `bsb` | Berean Standard Bible                      | English  | 31,086 | Public domain  |
| `nta` | New Testament Apocrypha (21 books)         | English  |  5,576 | Public domain  |
| `nsp` | Novi srpski prevod                         | Serbian  | 31,101 | CC BY-SA 4.0   |
| `dk`  | Sveto Pismo ili Biblija (Daničić–Karadžić) | Serbian  | 31,111 | Public domain  |

Verse counts differ because of textual choices: the BSB omits 16 verses found
in the KJV, and the Daničić–Karadžić text divides some chapters differently
(e.g. Ezek 20:45–49 is Ezek 21:1–5 there).

## Data layout

Everything under [`data/`](data) is embedded by [`data/data.go`](data/data.go).

```
data/
├── manifest.json   editions, their files, row counts, sources and licences
├── aliases.json    other names for books, by osis_id, in any language
├── *.tsv           one file per edition, one verse per line
├── licenses/       full licence texts referenced by the manifest
└── sources/        evidence for each source: where it came from, when, and
                    its copyright statement quoted verbatim
```

### TSV files

Tab-separated, UTF-8, no header line. A field is quoted only when it has to
be (it contains a tab, a quote or a newline). Each line is one verse with
these columns, in the order given by `headers` in `manifest.json`:

| Column            | Example        | Notes                                              |
|-------------------|----------------|----------------------------------------------------|
| `osis_id`         | `Gen`          | Book ID, shared across editions (OSIS; SBL-style for the apocrypha) |
| `book_name`       | `Genesis`      | Name in the edition's language                     |
| `book_short_code` | `Gen`, `1Moj`  | Abbreviation in the edition's language             |
| `book_order`      | `1`            | Position of the book; the same in every edition    |
| `chapter_number`  | `1`            |                                                    |
| `verse_number`    | `1`            |                                                    |
| `verse_text`      | `In the beginning God created the heaven and the earth.` | |

### manifest.json

```jsonc
{
  "headers": ["osis_id", "book_name", ...],
  "editions": [
    {
      "code": "nta",                       // used on the command line
      "name": "New Testament Apocrypha",
      "language": { "code": "en", "name": "English" },
      "file": "nta.tsv",
      "rows": 5576,                        // must match the TSV
      "notes": "Other Gospels texts: editorial brackets ...",  // optional
      "sources": [                         // one per book here; 21 in all
        {
          "books": ["ApJon"],              // optional; omitted means the whole edition
          "title": "The Secret Book of John",
          "translator": "Samuel Zinner (edited by Mark Mattison, ...)",
          "publisher": "Other Gospels",
          "url": "https://othergospels.com/john/",
          "license": { "code": "public-domain" },  // other licences also need "file"
          "evidence": ["sources/othergospels.txt"],
          "attribution": "Zinner, Samuel. The Secret Book of John. ...",  // shown with the text
          "note": "Codex II & IV column of the synoptic edition ..."
        }
      ]
    }
  ]
}
```

`validate` checks that the manifest and the TSVs agree: row counts, no empty
fields or duplicate verses, consistent book names, codes and order, every
book covered by exactly one source, and that licence and evidence files exist.
The tests run it on the embedded data, so a bad data change fails CI.

### Adding an edition

1. Add `data/<code>.tsv` in the format above, reusing the existing `osis_id`
   and `book_order` for books already present in other editions.
2. Add an entry to `manifest.json` with the exact row count.
3. Add the source's evidence to `data/sources/`, and its licence text to
   `data/licenses/` unless it is public domain.
4. Run the tests.

## Licence

The code is licensed under the
[GNU Affero General Public License v3.0 only](LICENSE)
(SPDX: `AGPL-3.0-only`). The AGPL extends the GPL to network use: if you offer a
modified `bib` to others over a network, you must offer them its source code.

The texts under `data/` are not covered by the AGPL; each keeps its own
licence, listed below.

## Licensing of the texts

Each edition keeps its own licence; see `manifest.json` and `data/sources/`
for the details and the verbatim copyright statements.

- **KJV**: the text comes from [layeh/kjv](https://github.com/layeh/kjv),
  released under the Unlicense. The KJV itself is in the public domain except
  in the United Kingdom, where the rights are vested in the Crown.
- **BSB** and **Daničić–Karadžić**: public domain, via
  [eBible.org](https://ebible.org).
- **New Testament Apocrypha**: public-domain translations (Other Gospels,
  M. R. James 1924, Ante-Nicene Fathers vol. 9 1896, Mead 1921), one source
  per book.
- **Novi srpski prevod**: [CC BY-SA 4.0](data/licenses/CC-BY-SA-4.0.txt).
  The following attribution must be shown with it and kept with any copy of
  the data:

  > Biblica® Novi srpski prevod, slobodna prava™
  > Autorska prava © 2005, 2017 Biblica, Inc.
  > Biblica® Open New Serbian Translation™
  > Copyright © 2005, 2017 by Biblica, Inc.
  > „Biblica“ je zaštićeni znak registrovan od strane Biblica, Inc u Zavodu za
  > patente i žigove Sjedinjenih Američkih Država. Koristi se sa dozvolom.
  > “Biblica” is a trademark registered in the United States Patent and
  > Trademark Office by Biblica, Inc. Used with permission.
  > The original work by Biblica, Inc. is available for free at
  > www.biblica.com and open.bible.

  If the text is modified, the Biblica® trademark must be removed, the
  changes stated, and the result shared under CC BY-SA 4.0.

## Development

Requires Go 1.27 or newer. [Task](https://taskfile.dev) is optional.

```bash
go build -o build/bib .
go vet ./...
go test ./...
```

With Task:

```bash
task build          # build/bib
task test           # all tests, uncached (task test -- -run TestParse)
task test:race      # with the race detector
task test:watch     # re-run on save
task test:cover     # coverage report in reports/coverage.html
```

Packages:

- `data`: the embedded files
- `manifest`: parses `manifest.json` and the TSVs
- `validate`: consistency checks on the loaded data
- `store`: the loaded editions in memory, with verse lookups
- `parseref`: parses references like `Gen 1:1-3` and searches like `John/love`
- `books`: resolves book names, short codes, aliases and prefixes
- `fold`: case- and diacritics-insensitive matching
- `cli`: the command line
- `utils`: small shared helpers

CI runs on GitHub Actions using
[`.github/workflows/ci.yml`](.github/workflows/ci.yml): formatting,
`go mod tidy`, `go vet` and `go test` with the race detector.

## Releasing

Push a tag such as `v1.0.0`. The
[release workflow](.github/workflows/release.yml) runs the tests, builds
binaries for Linux, macOS and Windows on amd64 and arm64, and publishes them
with checksums as a GitHub release. `bib -version` prints the tag.

The Arch Linux package lives in [`packaging/arch`](packaging/arch) and is
published to the AUR from this repository:

```bash
task aur:build     # set the PKGBUILD to the newest tag, update .SRCINFO, build
task aur:publish   # aur:build, commit packaging/arch, push it to the AUR
```

Both follow the newest `v*` tag, which must already be pushed to GitHub;
`TAG=v1.0.0` picks another. A new release resets `pkgrel` to 1; for a
packaging-only change, bump `pkgrel` by hand and publish. Publishing needs the
AUR remote once:

```bash
git remote add aur ssh://aur@aur.archlinux.org/bib.git
```

[`packaging/aur-push.sh`](packaging/aur-push.sh) pushes the history of
`packaging/arch` alone, with `PKGBUILD` and `.SRCINFO` at the root, as signed
commits. Change the package only here, never in a clone of the AUR
repository, or the two histories diverge.
