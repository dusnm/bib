package manifest

import "io"

// The parsers work on any io.Reader, which lets the tests feed them strings.
// Only LoadManifest and LoadRows are exported; these give the external tests
// the readers, without a file name in their errors.

func ParseManifest(r io.Reader) (*Manifest, error) {
	return parseManifest(r, "")
}

func ParseRows(r io.Reader, headers []string, size int) ([]Row, error) {
	return parseRows(r, "", headers, size)
}
