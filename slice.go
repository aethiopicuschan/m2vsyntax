package m2vsyntax

import "fmt"

// The directions of prediction, used as indices into Picture.FCode,
// Macroblock.Vectors and Macroblock.FieldSelect. The standard calls this
// index s.
const (
	Forward  = 0 // from the reference picture displayed earlier
	Backward = 1 // from the reference picture displayed later
)

// Prediction is the way a macroblock is predicted.
type Prediction uint8

// The types of prediction in frame pictures.
const (
	// NoPrediction is that of intra macroblocks.
	NoPrediction Prediction = iota
	// FramePrediction predicts the macroblock as a whole, with one vector for
	// each direction.
	FramePrediction
	// FieldPrediction predicts the lines of the top field and those of the
	// bottom field separately, with two vectors for each direction.
	FieldPrediction
	// DualPrime predicts both fields from both fields of the reference frame,
	// with vectors derived from a single one and dmvector. It only occurs in
	// P pictures.
	DualPrime
)

// String returns a short name.
func (p Prediction) String() string {
	names := [...]string{"none", "frame", "field", "dual prime"}
	if int(p) < len(names) {
		return names[p]
	}
	return fmt.Sprintf("Prediction(%d)", uint8(p))
}

// MotionVector is a reconstructed motion vector of the luminance component,
// vector'[r][s] of the standard. It points from the macroblock to its
// prediction in the reference picture.
//
// Both components count half samples, so 3 means 1.5 samples. X is positive
// if the prediction lies to the right, Y if it lies below. Y counts in the
// lines of what the vector refers to: lines of the frame for FramePrediction
// and for concealment vectors, but lines of a single field for
// FieldPrediction and DualPrime. A field vector thus moves twice as far down
// the frame as a frame vector of the same value.
type MotionVector struct {
	X, Y int16
}

// Macroblock describes a macroblock of a slice, coded or skipped.
type Macroblock struct {
	// Column is the horizontal position in the row, in macroblocks (mb_column).
	Column int
	// Start is the position of the first bit of the macroblock, where
	// macroblock_escape or macroblock_address_increment begins.
	Start int
	// End is the position behind the last bit of the macroblock. A skipped
	// macroblock takes no bits: its Start and End both are the Start of the
	// coded macroblock that follows.
	End int
	// Skipped tells that the slice holds no data for the macroblock. The
	// prediction that the standard prescribes for it is in the other fields.
	Skipped bool
	// Intra is macroblock_intra.
	Intra bool
	// Coded tells that the macroblock has coded blocks. It is true for every
	// intra macroblock and for the others if macroblock_pattern is set.
	Coded bool
	// MotionForward and MotionBackward are the directions of the prediction.
	// Both are set for a bidirectional one, and neither for an intra
	// macroblock. A skipped macroblock of a P picture and one without motion
	// compensation ("No MC") are predicted with a zero vector, so
	// MotionForward is set for them although the stream holds no vector.
	MotionForward, MotionBackward bool
	// Prediction is the type of the prediction.
	Prediction Prediction
	// Concealment tells that the macroblock is an intra macroblock with a
	// concealment motion vector. This is a frame vector in forward direction,
	// Vectors[0][Forward]. The standard intends it for hiding the loss of the
	// macroblock below; the macroblock itself is not predicted.
	Concealment bool
	// Vectors holds the motion vectors, with the indices r and s of the
	// standard. s is Forward or Backward. r is 0, except that FieldPrediction
	// has two vectors for each direction: 0 for the top field of the
	// macroblock and 1 for the bottom field. Vectors that the macroblock does
	// not have are zero.
	//
	// The vector of a DualPrime macroblock is the coded one, which predicts
	// either field from the field of the same parity. See DMVector for the
	// others.
	Vectors [2][2]MotionVector
	// FieldSelect is motion_vertical_field_select[r][s]: the field of the
	// reference frame that a vector of FieldPrediction points into, 0 for the
	// top field and 1 for the bottom field. It is 0 for all other vectors.
	FieldSelect [2][2]uint8
	// DMVector is dmvector of a DualPrime macroblock, horizontal and vertical:
	// -1, 0 or 1. The vectors for the prediction from the field of opposite
	// parity follow from it by 7.6.3.6 of the standard, which also takes
	// top_field_first. They are not computed here.
	DMVector [2]int8
}

// Slice is the result of parsing a slice. The zero value is ready for use.
// Parsing into the same Slice again reuses its memory, so that parsing a
// stream does not allocate, apart from the errors; Macroblocks is overwritten
// then. A Slice must not be used by several goroutines at once.
//
// All positions are numbers of bits, counted from the first (most
// significant) bit of the first byte of the data passed to Parse, which is
// bit 0. The slice_start_code in front of it does not count.
//
// After an error the Slice holds the macroblocks that were read before it.
// They must not be trusted: a slice that lost some of its data reads well for
// a while behind the loss, so columns and vectors may be wrong long before
// the error, and nothing tells from where on. ErrLength is no exception.
type Slice struct {
	// FirstColumn and LastColumn are the columns of the first and the last
	// macroblock. Both are -1 if there are no macroblocks.
	FirstColumn, LastColumn int
	// End is the position behind the last bit of the last macroblock. Without
	// an error, only zero bits follow. It is 0 if there are no macroblocks.
	End int
	// Macroblocks holds the macroblocks from FirstColumn to LastColumn without
	// gaps: that of column c is Macroblocks[c-FirstColumn]. The first and the
	// last one are never skipped. After an error, the macroblock it is in and
	// the skipped ones in front of that are missing.
	Macroblocks []Macroblock
}
