package m2vsyntax_test

import (
	"errors"
	"fmt"

	"github.com/aethiopicuschan/m2vsyntax"
)

// smallSlice is a slice of a B picture that is 6 macroblocks wide.
var smallSlice = []byte{0x52, 0x50, 0x8E, 0x49, 0x1D, 0x52, 0xB9, 0x4C, 0x30}

func ExampleSlice_Parse() {
	picture := m2vsyntax.Picture{
		CodingType:   m2vsyntax.PictureB,
		Structure:    m2vsyntax.FramePicture,
		FCode:        [2][2]uint8{{1, 1}, {1, 1}},
		ChromaFormat: m2vsyntax.Chroma420,
		MBWidth:      6,
	}
	var slice m2vsyntax.Slice // Reuse it for the next slices.
	err := slice.Parse(smallSlice, picture)
	switch {
	case errors.Is(err, m2vsyntax.ErrUnsupported):
		fmt.Println("cannot tell:", err)
		return
	case err != nil:
		fmt.Println("damaged slice:", err)
		return
	}
	fmt.Printf("columns %d to %d, %d bits\n", slice.FirstColumn, slice.LastColumn, slice.End)
	for _, mb := range slice.Macroblocks {
		if !mb.MotionForward {
			continue
		}
		v := mb.Vectors[0][m2vsyntax.Forward]
		switch mb.Prediction {
		case m2vsyntax.FramePrediction:
			fmt.Printf("%d: frame %+v, skipped %t\n", mb.Column, v, mb.Skipped)
		case m2vsyntax.FieldPrediction:
			second := mb.Vectors[1][m2vsyntax.Forward]
			fmt.Printf("%d: top field %+v from field %d, bottom field %+v from field %d\n", mb.Column,
				v, mb.FieldSelect[0][m2vsyntax.Forward], second, mb.FieldSelect[1][m2vsyntax.Forward])
		}
	}
	// Output:
	// columns 0 to 5, 69 bits
	// 0: frame {X:3 Y:-2}, skipped false
	// 1: top field {X:4 Y:-3} from field 0, bottom field {X:4 Y:-1} from field 1
	// 2: frame {X:4 Y:-6}, skipped true
	// 3: frame {X:4 Y:-6}, skipped true
	// 5: frame {X:3 Y:-2}, skipped false
}
