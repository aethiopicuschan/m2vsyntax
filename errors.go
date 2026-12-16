package m2vsyntax

import (
	"errors"
	"fmt"
)

// The classes of errors the parser reports. Every error it returns matches
// exactly one of them with errors.Is.
var (
	// ErrTruncated reports that the data ends in the middle of a macroblock
	// or of the slice header, without a violation up to there.
	ErrTruncated = errors.New("m2vsyntax: data ends prematurely")
	// ErrSyntax reports bits that are no code of their table, or a value
	// that the syntax or the semantics of the standard forbid.
	ErrSyntax = errors.New("m2vsyntax: syntax violation")
	// ErrUnsupported reports a Picture that is outside the scope of this
	// package or not valid. It depends on the Picture alone: the data was not
	// looked at, so the error says nothing about its condition.
	ErrUnsupported = errors.New("m2vsyntax: unsupported picture")
	// ErrLength reports that the slice was read up to its end without
	// objection, but that something other than zero bits remains behind it.
	ErrLength = errors.New("m2vsyntax: data behind the end of the slice")
)

// Error is the type of all errors the parser returns.
type Error struct {
	// Kind is ErrTruncated, ErrSyntax, ErrUnsupported or ErrLength.
	Kind error
	// Pos is the bit position of the problem, counted like all positions from
	// the first bit of the slice that was parsed: that of the offending code
	// for ErrSyntax, the end of the data for ErrTruncated, the end of the last
	// macroblock for ErrLength, and 0 for ErrUnsupported. Damage usually lies
	// in front of it, because it takes a while until the codes fall out of
	// step so far that it shows.
	Pos int
	// Detail describes the problem.
	Detail string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return fmt.Sprintf("%v at bit %d: %s", e.Kind, e.Pos, e.Detail)
}

// Unwrap returns Kind, so that errors.Is works with the classes of errors.
func (e *Error) Unwrap() error {
	return e.Kind
}
