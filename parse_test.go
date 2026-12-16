package m2vsyntax_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aethiopicuschan/m2vsyntax"
)

// broadcastPicture returns a picture like those of digital television in Japan.
func broadcastPicture(codingType m2vsyntax.PictureCodingType) (p m2vsyntax.Picture) {
	p = m2vsyntax.Picture{
		CodingType:   codingType,
		Structure:    m2vsyntax.FramePicture,
		FCode:        [2][2]uint8{{15, 15}, {15, 15}},
		ChromaFormat: m2vsyntax.Chroma420,
		MBWidth:      90,
	}
	if codingType != m2vsyntax.PictureI {
		p.FCode[m2vsyntax.Forward] = [2]uint8{5, 4}
	}
	if codingType == m2vsyntax.PictureB {
		p.FCode[m2vsyntax.Backward] = [2]uint8{5, 4}
	}
	return
}

// pictures returns all combinations of what the syntax depends on, with
// several values of f_code.
func pictures() (list []m2vsyntax.Picture) {
	fCodes := [][2][2]uint8{{{1, 1}, {1, 1}}, {{2, 1}, {3, 2}}, {{5, 4}, {6, 5}}, {{9, 9}, {9, 9}}}
	for codingType := m2vsyntax.PictureI; codingType <= m2vsyntax.PictureB; codingType++ {
		for i, fCode := range fCodes {
			for flags := range 8 {
				list = append(list, m2vsyntax.Picture{
					CodingType:               codingType,
					Structure:                m2vsyntax.FramePicture,
					FCode:                    fCode,
					FramePredFrameDCT:        flags&1 != 0,
					ConcealmentMotionVectors: flags&2 != 0,
					IntraVLCFormat:           flags&4 != 0,
					ChromaFormat:             m2vsyntax.Chroma420,
					MBWidth:                  []int{90, 45, 120, 7}[i],
				})
			}
		}
	}
	return
}

// name describes a picture.
func name(p m2vsyntax.Picture) (s string) {
	s = fmt.Sprintf("%v, f_code %v, frame_pred_frame_dct %t, concealment %t, intra_vlc_format %t",
		p.CodingType, p.FCode, p.FramePredFrameDCT, p.ConcealmentMotionVectors, p.IntraVLCFormat)
	return
}

func TestRandomSlices(t *testing.T) {
	t.Parallel()

	for seed, picture := range pictures() {
		t.Run(name(picture), func(t *testing.T) {
			t.Parallel()

			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 1)), picture: picture}
			var s m2vsyntax.Slice
			for range 50 {
				// Slices may begin and end anywhere in a row.
				first := g.IntN(picture.MBWidth)
				last := first + g.IntN(picture.MBWidth-first)
				w := g.slice(first, last)
				data := append(w.data, make([]byte, g.IntN(4))...)
				if !assert.NoError(t, s.Parse(data, picture)) {
					return
				}
				assert.Equal(t, w.want, s.Macroblocks)
				assert.Equal(t, first, s.FirstColumn)
				assert.Equal(t, last, s.LastColumn)
				assert.Equal(t, w.bits, s.End)
				assert.Empty(t, checkResult(data, picture, &s, nil))
			}
		})
	}
}

// rawVector is motion_vector(r, s) as it stands in the stream.
type rawVector struct {
	// field is motion_vertical_field_select. It is only written if the
	// prediction is FieldPrediction.
	field uint8
	// x and y are motion_code and motion_residual.
	x, y [2]int
	// dmv is dmvector. It is only written if the prediction is DualPrime.
	dmv [2]int8
}

// raw writes a macroblock without coefficients from its raw vectors, after
// skipped other ones. Nothing is predicted or noted.
func (w *sliceWriter) raw(skipped int, flags int, prediction m2vsyntax.Prediction, vectors ...rawVector) {
	w.address(skipped + 1)
	w.codingType(flags)
	if flags&(m2vsyntax.MacroblockForward|m2vsyntax.MacroblockBackward) != 0 && !w.picture.FramePredFrameDCT {
		w.write(map[m2vsyntax.Prediction]int{m2vsyntax.FieldPrediction: 1, m2vsyntax.FramePrediction: 2, m2vsyntax.DualPrime: 3}[prediction], 2)
	}
	if flags&(m2vsyntax.MacroblockIntra|m2vsyntax.MacroblockPattern) != 0 && !w.picture.FramePredFrameDCT {
		w.flag(false) // dct_type
	}
	s := m2vsyntax.Forward
	if flags&(m2vsyntax.MacroblockForward|m2vsyntax.MacroblockIntra) == 0 {
		s = m2vsyntax.Backward
	}
	for i, v := range vectors {
		if i > 0 && (prediction != m2vsyntax.FieldPrediction || i == 2) {
			s = m2vsyntax.Backward
		}
		if prediction == m2vsyntax.FieldPrediction {
			w.write(int(v.field), 1)
		}
		for t, c := range [][2]int{v.x, v.y} {
			w.motion(c[0], c[1], int(w.picture.FCode[s][t]))
			if prediction == m2vsyntax.DualPrime {
				w.write([]int{0b11, 0b0, 0b10}[v.dmv[t]+1], []int{2, 1, 2}[v.dmv[t]+1])
			}
		}
	}
	if flags&m2vsyntax.MacroblockIntra != 0 {
		if len(vectors) > 0 {
			w.flag(true) // marker_bit
		}
		for i := range 6 {
			w.block(testMacroblock{Intra: true}, i)
		}
	}
	if flags&m2vsyntax.MacroblockPattern != 0 {
		w.code("B.9", 4)
		w.write(0b10, 2) // run 0, level 1
		w.code("B.14", m2vsyntax.EndOfBlock)
	}
}

// TestMotionVectors checks the reconstruction of the vectors against values
// that were worked out by hand from 7.6.3 and 7.6.6 of the standard. It does
// not use the predictors of sliceWriter.
func TestMotionVectors(t *testing.T) {
	t.Parallel()

	const (
		forward  = m2vsyntax.MacroblockForward
		backward = m2vsyntax.MacroblockBackward
		pattern  = m2vsyntax.MacroblockPattern
		intra    = m2vsyntax.MacroblockIntra
		frame    = m2vsyntax.FramePrediction
		field    = m2vsyntax.FieldPrediction
		dual     = m2vsyntax.DualPrime
		none     = m2vsyntax.NoPrediction
		p        = m2vsyntax.PictureP
		b        = m2vsyntax.PictureB
	)
	type vectors = [2][2]m2vsyntax.MotionVector
	// still is a vector that equals its prediction.
	still := rawVector{}
	// one returns a vector with the given values of motion_code.
	one := func(x int, y int) (v rawVector) {
		v = rawVector{x: [2]int{x}, y: [2]int{y}}
		return
	}
	// result is what matters of a macroblock here. The directions are tested
	// elsewhere.
	type result struct {
		skipped    bool
		prediction m2vsyntax.Prediction
		vectors    vectors
	}
	testcases := []struct {
		name        string
		codingType  m2vsyntax.PictureCodingType
		fCode       uint8
		concealment bool
		build       func(w *sliceWriter)
		want        []result
	}{
		{
			name: "vectors add up", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, one(3, -4))
				w.raw(0, forward, frame, one(2, 5))
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 3, Y: -4}}}},
				{prediction: frame, vectors: vectors{{{X: 5, Y: 1}}}},
			},
		},
		{
			name: "residuals", codingType: p, fCode: 3,
			build: func(w *sliceWriter) {
				// (|code|-1)*4 + residual + 1
				w.raw(0, forward, frame, rawVector{x: [2]int{1, 0}, y: [2]int{-1, 0}})
				w.raw(0, forward, frame, rawVector{x: [2]int{5, 3}, y: [2]int{-2, 2}})
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 1, Y: -1}}}},
				{prediction: frame, vectors: vectors{{{X: 21, Y: -8}}}},
			},
		},
		{
			name: "wraparound with f_code 1", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, one(15, -16))
				w.raw(0, forward, frame, one(1, -1))
				w.raw(0, forward, frame, one(-1, 1))
				w.raw(0, forward, frame, one(-16, 15))
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 15, Y: -16}}}},
				{prediction: frame, vectors: vectors{{{X: -16, Y: 15}}}},
				{prediction: frame, vectors: vectors{{{X: 15, Y: -16}}}},
				{prediction: frame, vectors: vectors{{{X: -1, Y: -1}}}},
			},
		},
		{
			name: "wraparound with f_code 9", codingType: p, fCode: 9,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, rawVector{x: [2]int{16, 254}, y: [2]int{-16, 255}})
				w.raw(0, forward, frame, rawVector{x: [2]int{1, 1}, y: [2]int{-1, 0}})
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 4095, Y: -4096}}}},
				{prediction: frame, vectors: vectors{{{X: -4095, Y: 4095}}}},
			},
		},
		{
			name: "half of an odd prediction rounds towards minus infinity", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, one(-3, -3))
				w.raw(0, forward, field, still, one(1, 1))
				w.raw(0, forward, frame, still)
				w.raw(0, forward, frame, one(0, 5))
				w.raw(0, forward, dual, still)
				w.raw(0, forward, frame, still)
				w.raw(0, forward, frame, one(0, -1))
				w.raw(0, forward, dual, still)
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: -3, Y: -3}}}},
				{prediction: field, vectors: vectors{{{X: -3, Y: -2}}, {{X: -2, Y: -1}}}},
				{prediction: frame, vectors: vectors{{{X: -3, Y: -4}}}},
				{prediction: frame, vectors: vectors{{{X: -3, Y: 1}}}},
				{prediction: dual, vectors: vectors{{{X: -3, Y: 0}}}},
				{prediction: frame, vectors: vectors{{{X: -3, Y: 0}}}},
				{prediction: frame, vectors: vectors{{{X: -3, Y: -1}}}},
				{prediction: dual, vectors: vectors{{{X: -3, Y: -1}}}},
			},
		},
		{
			name: "a frame vector sets both predictors", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, field, one(1, 1), one(7, 7))
				w.raw(0, forward, frame, one(4, 4))
				w.raw(0, forward, field, still, still)
			},
			want: []result{
				{prediction: field, vectors: vectors{{{X: 1, Y: 1}}, {{X: 7, Y: 7}}}},
				{prediction: frame, vectors: vectors{{{X: 5, Y: 6}}}},
				{prediction: field, vectors: vectors{{{X: 5, Y: 3}}, {{X: 5, Y: 3}}}},
			},
		},
		{
			name: "a dual prime vector sets both predictors", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, dual, rawVector{x: [2]int{-5}, y: [2]int{3}, dmv: [2]int8{1, -1}})
				w.raw(0, forward, field, still, still)
				w.raw(0, forward, frame, still)
			},
			want: []result{
				{prediction: dual, vectors: vectors{{{X: -5, Y: 3}}}},
				{prediction: field, vectors: vectors{{{X: -5, Y: 3}}, {{X: -5, Y: 3}}}},
				{prediction: frame, vectors: vectors{{{X: -5, Y: 6}}}},
			},
		},
		{
			name: "a concealment vector sets both predictors", codingType: p, fCode: 1, concealment: true,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, one(1, 2))
				w.raw(0, intra, none, one(3, 4))
				w.raw(0, forward, field, still, still)
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 1, Y: 2}}}},
				{prediction: none, vectors: vectors{{{X: 4, Y: 6}}}},
				{prediction: field, vectors: vectors{{{X: 4, Y: 3}}, {{X: 4, Y: 3}}}},
			},
		},
		{
			name: "field vectors have separate predictors", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, field, one(2, 1), one(-4, -2))
				w.raw(0, forward, field, one(1, 0), one(0, 1))
				w.raw(0, forward, frame, still)
				w.raw(0, forward, field, still, still)
			},
			want: []result{
				{prediction: field, vectors: vectors{{{X: 2, Y: 1}}, {{X: -4, Y: -2}}}},
				{prediction: field, vectors: vectors{{{X: 3, Y: 1}}, {{X: -4, Y: -1}}}},
				{prediction: frame, vectors: vectors{{{X: 3, Y: 2}}}},
				{prediction: field, vectors: vectors{{{X: 3, Y: 1}}, {{X: 3, Y: 1}}}},
			},
		},
		{
			name: "resets in a P picture", codingType: p, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward, frame, one(5, 5))
				w.raw(1, forward, frame, one(1, 1))
				w.raw(0, pattern, frame) // "No MC"
				w.raw(0, forward, field, one(2, 2), one(3, 3))
				w.raw(0, intra, none)
				w.raw(0, forward, field, still, one(1, 1))
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 5, Y: 5}}}},
				{prediction: frame, skipped: true},
				{prediction: frame, vectors: vectors{{{X: 1, Y: 1}}}},
				{prediction: frame},
				{prediction: field, vectors: vectors{{{X: 2, Y: 2}}, {{X: 3, Y: 3}}}},
				{prediction: none},
				{prediction: field, vectors: vectors{{}, {{X: 1, Y: 1}}}},
			},
		},
		{
			name: "skipped behind a frame prediction of a B picture", codingType: b, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward|backward, frame, one(1, -2), one(-3, 4))
				w.raw(2, forward, frame, one(1, 1))
				w.raw(1, backward, frame, one(1, 1))
				w.raw(1, forward|backward, frame, still, still)
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 1, Y: -2}, {X: -3, Y: 4}}}},
				{prediction: frame, skipped: true, vectors: vectors{{{X: 1, Y: -2}, {X: -3, Y: 4}}}},
				{prediction: frame, skipped: true, vectors: vectors{{{X: 1, Y: -2}, {X: -3, Y: 4}}}},
				{prediction: frame, vectors: vectors{{{X: 2, Y: -1}}}},
				{prediction: frame, skipped: true, vectors: vectors{{{X: 2, Y: -1}}}},
				{prediction: frame, vectors: vectors{{{}, {X: -2, Y: 5}}}},
				{prediction: frame, skipped: true, vectors: vectors{{{}, {X: -2, Y: 5}}}},
				{prediction: frame, vectors: vectors{{{X: 2, Y: -1}, {X: -2, Y: 5}}}},
			},
		},
		{
			name: "skipped behind a field prediction of a B picture", codingType: b, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward|backward, field, one(2, -3), one(6, 6), one(-1, 1), one(-7, -7))
				w.raw(1, forward|backward, field, still, still, still, still)
			},
			want: []result{
				{prediction: field, vectors: vectors{{{X: 2, Y: -3}, {X: -1, Y: 1}}, {{X: 6, Y: 6}, {X: -7, Y: -7}}}},
				{prediction: frame, skipped: true, vectors: vectors{{{X: 2, Y: -6}, {X: -1, Y: 2}}}},
				{prediction: field, vectors: vectors{{{X: 2, Y: -3}, {X: -1, Y: 1}}, {{X: 6, Y: 6}, {X: -7, Y: -7}}}},
			},
		},
		{
			name: "intra macroblocks of a B picture reset both directions", codingType: b, fCode: 1,
			build: func(w *sliceWriter) {
				w.raw(0, forward|backward, frame, one(1, 2), one(3, 4))
				w.raw(0, intra, none)
				w.raw(0, forward|backward, frame, still, still)
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 1, Y: 2}, {X: 3, Y: 4}}}},
				{prediction: none},
				{prediction: frame},
			},
		},
		{
			name: "concealment vectors leave the backward predictors alone", codingType: b, fCode: 1, concealment: true,
			build: func(w *sliceWriter) {
				w.raw(0, forward|backward, frame, one(1, 2), one(3, 4))
				w.raw(0, intra, none, one(1, 1))
				w.raw(0, forward|backward, frame, still, still)
			},
			want: []result{
				{prediction: frame, vectors: vectors{{{X: 1, Y: 2}, {X: 3, Y: 4}}}},
				{prediction: none, vectors: vectors{{{X: 2, Y: 3}}}},
				{prediction: frame, vectors: vectors{{{X: 2, Y: 3}, {X: 3, Y: 4}}}},
			},
		},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			picture := broadcastPicture(tc.codingType)
			picture.FCode = [2][2]uint8{{tc.fCode, tc.fCode}, {tc.fCode, tc.fCode}}
			picture.ConcealmentMotionVectors = tc.concealment
			w := newSliceWriter(picture)
			tc.build(w)
			var s m2vsyntax.Slice
			assert.NoError(t, s.Parse(w.data, picture))
			got := []result{}
			for _, mb := range s.Macroblocks {
				got = append(got, result{skipped: mb.Skipped, prediction: mb.Prediction, vectors: mb.Vectors})
				assert.Equal(t, tc.concealment && mb.Intra, mb.Concealment)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSliceHeader(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name  string
		write func(w *bitWriter)
	}{
		{name: "plain", write: func(w *bitWriter) { w.flag(false) }},
		{name: "intra_slice_flag", write: func(w *bitWriter) {
			w.flag(true)
			w.write(0x80, 8)
			w.flag(false)
		}},
		{name: "extra_information_slice", write: func(w *bitWriter) {
			w.flag(true)
			w.write(0x2A, 8)
			for i := range 5 {
				w.flag(true)
				w.write(i*50, 8)
			}
			w.flag(false)
		}},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			picture := broadcastPicture(m2vsyntax.PictureI)
			w := &sliceWriter{picture: picture}
			w.write(31, 5)
			tc.write(&w.bitWriter)
			start := w.bits
			w.add(0, testMacroblock{Intra: true})
			var s m2vsyntax.Slice
			assert.NoError(t, s.Parse(w.data, picture))
			assert.Equal(t, w.want, s.Macroblocks)
			assert.Equal(t, start, s.Macroblocks[0].Start)
		})
	}
}

func TestAddressEscape(t *testing.T) {
	t.Parallel()

	picture := broadcastPicture(m2vsyntax.PictureP)
	picture.MBWidth = m2vsyntax.MaxMBWidth
	vector := func(x int16) (mb testMacroblock) {
		mb.MotionForward = true
		mb.Prediction = m2vsyntax.FramePrediction
		mb.Vectors[0][m2vsyntax.Forward].X = x
		return
	}
	for _, skipped := range []int{0, 1, 32, 33, 34, 65, 66, 67, 500, m2vsyntax.MaxMBWidth - 2} {
		t.Run(fmt.Sprintf("%d skipped", skipped), func(t *testing.T) {
			t.Parallel()

			w := newSliceWriter(picture)
			w.add(m2vsyntax.MaxMBWidth-2-skipped, vector(9))
			for range skipped {
				w.add(0, testMacroblock{Skipped: true})
			}
			w.add(0, vector(5))
			var s m2vsyntax.Slice
			assert.NoError(t, s.Parse(w.data, picture))
			assert.Equal(t, w.want, s.Macroblocks)
			assert.Equal(t, m2vsyntax.MaxMBWidth-2-skipped, s.FirstColumn)
			assert.Equal(t, m2vsyntax.MaxMBWidth-1, s.LastColumn)
		})
	}
}

func TestStrings(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		value fmt.Stringer
		want  string
	}{
		{value: m2vsyntax.PictureI, want: "I"},
		{value: m2vsyntax.PictureP, want: "P"},
		{value: m2vsyntax.PictureB, want: "B"},
		{value: m2vsyntax.PictureCodingType(4), want: "PictureCodingType(4)"},
		{value: m2vsyntax.NoPrediction, want: "none"},
		{value: m2vsyntax.FramePrediction, want: "frame"},
		{value: m2vsyntax.FieldPrediction, want: "field"},
		{value: m2vsyntax.DualPrime, want: "dual prime"},
		{value: m2vsyntax.Prediction(9), want: "Prediction(9)"},
	}
	for _, tc := range testcases {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.value.String())
		})
	}
}
