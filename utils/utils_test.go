package utils_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/dusnm/bib/utils"
)

func TestParseValueTypeString(t *testing.T) {
	tests := []string{
		"",
		"Genesis",
		"1. Korinćanima",
		"  leading and trailing spaces  ",
		"tab\tinside",
		"Tada reče Bog: „Neka bude svetlost!“",
		"123", // stays a string; no conversion for *string
	}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			got := "previous"
			require.NoError(t, utils.ParseValueType(&got, value))
			require.Equal(t, value, got)
		})
	}
}

func TestParseValueTypeInt(t *testing.T) {
	tests := []struct {
		value string
		want  int
	}{
		{value: "0", want: 0},
		{value: "1", want: 1},
		{value: "31102", want: 31102},
		{value: "-7", want: -7},
		{value: "+7", want: 7},
		{value: "007", want: 7},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got := -1
			require.NoError(t, utils.ParseValueType(&got, tt.value))
			require.Equal(t, tt.want, got)
		})
	}
}

func TestParseValueTypeIntErrors(t *testing.T) {
	tests := []struct {
		name  string
		value string
		cause error
	}{
		{name: "empty", value: "", cause: strconv.ErrSyntax},
		{name: "word", value: "one", cause: strconv.ErrSyntax},
		{name: "leading space", value: " 1", cause: strconv.ErrSyntax},
		{name: "trailing space", value: "1 ", cause: strconv.ErrSyntax},
		{name: "decimal", value: "1.5", cause: strconv.ErrSyntax},
		{name: "mixed", value: "12a", cause: strconv.ErrSyntax},
		{name: "too large", value: "99999999999999999999", cause: strconv.ErrRange},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := 42
			err := utils.ParseValueType(&got, tt.value)

			require.ErrorIs(t, err, tt.cause)
			require.Equal(t, 42, got, "the target must be left unchanged on error")
		})
	}
}

func TestParseValueTypeUnsupported(t *testing.T) {
	var (
		f   float64
		u   uint
		i64 int64
		s   string
		n   int
	)

	tests := []struct {
		name     string
		target   any
		typeName string
	}{
		{name: "float64 pointer", target: &f, typeName: "*float64"},
		{name: "uint pointer", target: &u, typeName: "*uint"},
		{name: "int64 pointer", target: &i64, typeName: "*int64"},
		{name: "string value, not pointer", target: s, typeName: "string"},
		{name: "int value, not pointer", target: n, typeName: "int"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := utils.ParseValueType(tt.target, "1")

			require.ErrorIs(t, err, utils.ErrUnsupportedType)
			require.Contains(t, err.Error(), tt.typeName, "the error should name the unsupported type")
		})
	}

	require.Zero(t, f)
	require.Zero(t, u)
	require.Zero(t, i64)
}

func TestParseValueTypeNilTarget(t *testing.T) {
	tests := []struct {
		name   string
		target any
	}{
		{name: "untyped nil", target: nil},
		{name: "nil *string", target: (*string)(nil)},
		{name: "nil *int", target: (*int)(nil)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var err error
			require.NotPanics(t, func() {
				err = utils.ParseValueType(tt.target, "1")
			})
			require.ErrorIs(t, err, utils.ErrNilTarget)
		})
	}
}
