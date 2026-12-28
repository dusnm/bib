// Package utils holds small helpers shared by other packages.
package utils

import (
	"errors"
	"fmt"
	"strconv"
)

var (
	// ErrUnsupportedType is returned by ParseValueType when target is not a
	// pointer to one of the supported types.
	ErrUnsupportedType = errors.New("parse: unsupported type")

	// ErrNilTarget is returned by ParseValueType when target is nil, or is a
	// nil pointer of a supported type such as (*int)(nil).
	ErrNilTarget = errors.New("parse: target cannot be nil")
)

// ParseValueType parses value according to the type target points to and
// stores the result there.
//
// Supported targets:
//
//	*string  value is stored unchanged, whitespace included
//	*int     value is parsed with strconv.Atoi (decimal, optional sign,
//	         no surrounding whitespace)
//
// If target is nil, or a nil pointer of a supported type, the error is
// ErrNilTarget. For any other target, including a non-pointer, the error wraps
// ErrUnsupportedType and names the target's type. If value is not a valid int,
// the error is strconv's *NumError, which wraps strconv.ErrSyntax or
// strconv.ErrRange. On error, the target is left unchanged.
func ParseValueType(target any, value string) error {
	switch tt := target.(type) {
	case *string:
		if tt == nil {
			return ErrNilTarget
		}

		*tt = value
	case *int:
		if tt == nil {
			return ErrNilTarget
		}

		v, err := strconv.Atoi(value)
		if err != nil {
			return err
		}

		*tt = v
	default:
		if tt == nil {
			return ErrNilTarget
		}

		return fmt.Errorf("%w: %T", ErrUnsupportedType, tt)
	}

	return nil
}
