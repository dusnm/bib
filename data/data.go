// Package data holds the texts and their metadata, embedded into the binary.
package data

import "embed"

// FS contains manifest.json, aliases.json (other names for books, used to
// resolve what the user types), the edition TSV files, licenses/ and sources/.
//
//go:embed manifest.json aliases.json *.tsv licenses sources
var FS embed.FS
