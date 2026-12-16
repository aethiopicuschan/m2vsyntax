# M2V Syntax

[![License: MIT](https://img.shields.io/badge/License-MIT-brightgreen?style=flat-square)](/LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/aethiopicuschan/m2vsyntax.svg)](https://pkg.go.dev/github.com/aethiopicuschan/m2vsyntax)
[![CI](https://github.com/aethiopicuschan/m2vsyntax/actions/workflows/ci.yaml/badge.svg)](https://github.com/aethiopicuschan/m2vsyntax/actions/workflows/ci.yaml)
[![codecov](https://codecov.io/gh/aethiopicuschan/m2vsyntax/graph/badge.svg?token=xo52YEBO08)](https://codecov.io/gh/aethiopicuschan/m2vsyntax)

`m2vsyntax` is a pure Go parser for the syntax of MPEG-2 Video slices (ISO/IEC 13818-2, ITU-T Rec. H.262). It follows a slice from the first bit to the last without reconstructing any picture, and tells what is in it:

- whether the slice can be read to its end, and if not, why and where
- the columns of its first and last macroblock
- every macroblock, skipped ones included, with its bit range, the type and direction of its prediction, and its reconstructed motion vectors

This makes it possible to

- **detect damaged slices**, such as those of a recording with lost packets.
- **conceal damaged rows** of a picture with the motion vectors of the intact rows above and below.

Choosing vectors, writing slices, parsing headers and decoding are out of scope.

## Usage

```sh
go get -u github.com/aethiopicuschan/m2vsyntax
```

```go
// From the sequence_extension, picture_header and picture_coding_extension.
picture := m2vsyntax.Picture{
	CodingType:   m2vsyntax.PictureB,
	Structure:    m2vsyntax.FramePicture,
	FCode:        [2][2]uint8{{5, 4}, {5, 4}},
	ChromaFormat: m2vsyntax.Chroma420,
	MBWidth:      90,
}

var slice m2vsyntax.Slice // Reuse it: parsing then does not allocate.

// data lies between the slice_start_code and the next start code.
err := slice.Parse(data, picture)
switch {
case errors.Is(err, m2vsyntax.ErrUnsupported):
	// Not a 4:2:0 frame picture, for example. This says nothing about the data.
	return
case err != nil:
	// Damaged: ErrTruncated, ErrSyntax or ErrLength.
	return
case slice.FirstColumn != 0 || slice.LastColumn != picture.MBWidth-1:
	// Intact, but only a part of the row. Is there another slice for the rest?
}

for _, mb := range slice.Macroblocks {
	if mb.MotionForward && mb.Prediction == m2vsyntax.FramePrediction {
		v := mb.Vectors[0][m2vsyntax.Forward]
		fmt.Println(mb.Column, v.X, v.Y) // In half samples.
	}
}
```

All positions count bits from the first bit of the slice passed in, most significant bit first. The start code does not count.

### Motion vectors

`Macroblock.Vectors[r][s]` is vector'[r][s] of the standard, for the luminance: `s` is `Forward` or `Backward`.

| `Prediction`      | Vectors for each direction              | Unit of `Y`                  | `FieldSelect`                        |
| ----------------- | --------------------------------------- | ---------------------------- | ------------------------------------ |
| `FramePrediction` | `r` = 0                                 | half a line of the frame     | not used                             |
| `FieldPrediction` | `r` = 0: top field, `r` = 1: bottom one | half a line of **one field** | the field of the reference, 1=bottom |
| `DualPrime`       | `r` = 0, and `DMVector`                 | half a line of **one field** | not used                             |
| `NoPrediction`    | `r` = 0, forward, if `Concealment`      | half a line of the frame     | not used                             |

- `X` always counts half samples. To compare a field vector with a frame vector, double its `Y`.
- Skipped macroblocks and those without motion compensation have the prediction the standard prescribes: a zero vector in P pictures; in B pictures, a frame prediction in the directions of the macroblock in front of it, even if that has a field prediction.
- The vectors of dual prime prediction between fields of opposite parity are not computed. They follow from the vector, `DMVector` and `top_field_first` (7.6.3.6).

## Scope

| Category         | Details                                                                                                      |
| ---------------- | ------------------------------------------------------------------------------------------------------------ |
| Pictures         | I, P and B frame pictures, progressive and interlaced, 4:2:0                                                 |
| Prediction       | frame, field, dual prime, skipped macroblocks, concealment motion vectors                                    |
| Coefficients     | both tables (`intra_vlc_format`), escape codes, field DCT; only checked, not returned                        |
| Slices           | several in a row, beginning and ending anywhere; `macroblock_escape`, `intra_slice`, `extra_information_slice` |
| `ErrUnsupported` | field pictures, 4:2:2, 4:4:4, D pictures, values of `Picture` that are not valid                             |

Some limits to be aware of:

- **Keep other slices away from the parser.** Nothing in a `Picture` tells MPEG-1 streams (those without a `sequence_extension`), pictures with more than 2800 lines (`slice_vertical_position_extension`) and scalable streams. Their slices would be reported as damaged or read wrongly.
- Not all damage is noticed. A slice that was cut between two macroblocks looks like a shorter one, so check its columns. Bits that only carry values, like signs, can be wrong without any violation of the syntax.
- What was read before an error is available, but not to be trusted: data behind a loss may read well for a while.
- The slice does not know its row or the height of the picture. A vector that leaves the picture is therefore not an error, although the standard forbids it for macroblocks that are predicted. Such a vector in a slice that seems intact is a strong hint at damage. This does not hold for concealment motion vectors, which are meant for the macroblock below and may point outside of the picture.
- Further rules that are not checked because they need more context or are no help: the range of DC coefficients, the restricted range of differences and of vertical field vectors (7.6.3.1, 7.6.3.2), `intra_slice`, and whether B pictures lie between a picture with dual prime prediction and its reference.
- An `f_code` that cannot code vectors is only an error, `ErrSyntax`, if a macroblock uses it.

## Tables

The variable length codes are those of annex B of ISO/IEC 13818-2. They were taken from [tsfixer](https://github.com/aethiopicuschan/tsfixer) (MIT, by the same author). All 385 codes were compared with the tables in the text of ITU-T Rec. H.262 (02/2000), which is identical to ISO/IEC 13818-2:2000, and with those of [bdtools](https://github.com/brunoga/bdtools) and [go-dicom](https://github.com/amrshadid/go-dicom), and found to be the same. The latter additionally accepts ten codes in table B.15 that the standard does not define there. No code or table of another project is included.

The reconstruction of the vectors follows 7.6.3 and 7.6.6 of the same text. If ffmpeg is installed, the tests have it decode streams of its own encoder and random ones with all types of prediction, and check that every macroblock without coefficients equals the prediction its vectors yield.

## Development

```sh
go test -race ./...
go test -run '^$' -fuzz FuzzParse .
go test -run '^$' -bench . .
```
