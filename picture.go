package m2vsyntax

import "fmt"

// PictureCodingType is picture_coding_type.
type PictureCodingType uint8

// The picture coding types of MPEG-2.
const (
	PictureI PictureCodingType = 1 // intra coded
	PictureP PictureCodingType = 2 // predictive coded
	PictureB PictureCodingType = 3 // bidirectionally predictive coded
)

// String returns the letter the standard uses.
func (t PictureCodingType) String() string {
	switch t {
	case PictureI:
		return "I"
	case PictureP:
		return "P"
	case PictureB:
		return "B"
	}
	return fmt.Sprintf("PictureCodingType(%d)", uint8(t))
}

// PictureStructure is picture_structure.
type PictureStructure uint8

// The picture structures.
const (
	TopField     PictureStructure = 1
	BottomField  PictureStructure = 2
	FramePicture PictureStructure = 3
)

// ChromaFormat is chroma_format.
type ChromaFormat uint8

// The chrominance formats.
const (
	Chroma420 ChromaFormat = 1
	Chroma422 ChromaFormat = 2
	Chroma444 ChromaFormat = 3
)

// maxMBWidth is the number of macroblocks in a row of the widest picture the
// 14 bits of horizontal_size can express.
const maxMBWidth = 1 << 14 / 16

// Picture holds what the syntax of a slice depends on: fields of the headers
// and extensions in front of it, with their values in the stream.
//
// Two properties of a stream matter as well, but are not part of a Picture.
// The caller has to keep such slices away from the parser, which would read
// nonsense or report damage: those of MPEG-1 streams, which have no
// sequence_extension, and those of pictures with more than 2800 lines, which
// begin with a slice_vertical_position_extension. The same holds for streams
// with a sequence_scalable_extension.
type Picture struct {
	// CodingType is picture_coding_type of the picture_header.
	CodingType PictureCodingType
	// Structure is picture_structure of the picture_coding_extension. Only
	// FramePicture is supported.
	Structure PictureStructure
	// FCode is f_code[s][t] of the picture_coding_extension: s is Forward or
	// Backward, t is 0 for the horizontal and 1 for the vertical component.
	// Only 1 to 9 can code vectors. Other values, like the 15 of a direction
	// that the picture does not use, are fine as long as no macroblock has a
	// vector in that direction, and ErrSyntax otherwise.
	FCode [2][2]uint8
	// FramePredFrameDCT is frame_pred_frame_dct of the
	// picture_coding_extension.
	FramePredFrameDCT bool
	// ConcealmentMotionVectors is concealment_motion_vectors of the
	// picture_coding_extension.
	ConcealmentMotionVectors bool
	// IntraVLCFormat is intra_vlc_format of the picture_coding_extension.
	IntraVLCFormat bool
	// ChromaFormat is chroma_format of the sequence_extension. Only Chroma420
	// is supported.
	ChromaFormat ChromaFormat
	// MBWidth is the number of macroblocks in a row, (horizontal_size+15)/16.
	// It must be 1 to 1024.
	MBWidth int
}

// unsupported returns what keeps the parser from reading slices of the
// picture, or "" if nothing does.
func (p *Picture) unsupported() (detail string) {
	switch {
	case p.CodingType < PictureI || p.CodingType > PictureB:
		detail = "picture_coding_type is not I, P or B"
	case p.Structure != FramePicture:
		detail = "picture_structure is not that of a frame picture"
	case p.ChromaFormat != Chroma420:
		detail = "chroma_format is not 4:2:0"
	case p.MBWidth < 1 || p.MBWidth > maxMBWidth:
		detail = "impossible number of macroblocks in a row"
	}
	return
}
