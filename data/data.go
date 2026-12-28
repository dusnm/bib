// Package data holds the texts and their metadata, embedded into the binary.
package data

import "embed"

// FS contains manifest.json, the edition TSV files, licenses/ and sources/.
//
//go:embed manifest.json *.tsv licenses sources
var FS embed.FS
