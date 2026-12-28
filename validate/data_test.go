package validate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/data"
	"github.com/dusnm/bib/manifest"
	"github.com/dusnm/bib/validate"
)

// TestEmbeddedData validates the real data, so CI fails when a change to
// data/ breaks it.
func TestEmbeddedData(t *testing.T) {
	m, err := manifest.LoadManifest(data.FS)
	require.NoError(t, err)

	rows := make(map[string][]manifest.Row, len(m.Editions))
	for _, ed := range m.Editions {
		rows[ed.Code], err = manifest.LoadRows(data.FS, m, ed.Code)
		require.NoError(t, err, ed.Code)
	}

	require.NoError(t, validate.Validate(data.FS, m, rows))
}
