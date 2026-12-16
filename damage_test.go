package m2vsyntax_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aethiopicuschan/m2vsyntax"
)

// errorKinds are the classes of errors, one of which every error belongs to.
var errorKinds = []error{m2vsyntax.ErrTruncated, m2vsyntax.ErrSyntax, m2vsyntax.ErrUnsupported, m2vsyntax.ErrLength}

// violation is a problem found by checkResult.
type violation string

// checkResult checks what has to hold for every result, whatever the data
// is. It returns "" if all is well.
func checkResult(data []byte, picture m2vsyntax.Picture, s *m2vsyntax.Slice, err error) (problem violation) {
	size := len(data) * 8
	if err != nil {
		kinds := 0
		for _, kind := range errorKinds {
			if errors.Is(err, kind) {
				kinds++
			}
		}
		var detail *m2vsyntax.Error
		if kinds != 1 || !errors.As(err, &detail) || detail.Error() == "" || detail.Pos < s.End || detail.Pos > size {
			return violation(fmt.Sprintf("bad error of %d kinds: %v", kinds, err))
		}
		if detail.Kind == m2vsyntax.ErrLength && detail.Pos != s.End {
			return violation(fmt.Sprintf("slice ends at %d, not at %d", s.End, detail.Pos))
		}
	}
	n := len(s.Macroblocks)
	if n == 0 {
		if err == nil || s.FirstColumn != -1 || s.LastColumn != -1 || s.End != 0 {
			return violation(fmt.Sprintf("no macroblocks, but %+v, %v", s, err))
		}
		return
	}
	first, last := s.Macroblocks[0], s.Macroblocks[n-1]
	if s.FirstColumn != first.Column || s.LastColumn != last.Column || s.End != last.End || first.Skipped || last.Skipped {
		return "wrong ends"
	}
	if first.Column < 0 || last.Column >= picture.MBWidth || last.Column-first.Column != n-1 || last.End > size {
		return "macroblocks out of range"
	}
	if err == nil {
		for i := last.End; i < size; i++ {
			if data[i>>3]>>(7-i&7)&1 != 0 {
				return "no error, but something follows"
			}
		}
	}
	end := first.Start
	for i, mb := range s.Macroblocks {
		if mb.Column != first.Column+i || mb.Start != end || mb.End < mb.Start || mb.Skipped != (mb.End == mb.Start) {
			return violation(fmt.Sprintf("macroblock %d is misplaced: %+v", i, mb))
		}
		end = mb.End
		if mb.Intra != (mb.Prediction == m2vsyntax.NoPrediction) || mb.Intra == (mb.MotionForward || mb.MotionBackward) || mb.Skipped && mb.Coded {
			return violation(fmt.Sprintf("macroblock %d is inconsistent: %+v", i, mb))
		}
		for s, used := range []bool{mb.MotionForward || mb.Concealment, mb.MotionBackward} {
			for r := range 2 {
				v := mb.Vectors[r][s]
				if (!used || r == 1 && mb.Prediction != m2vsyntax.FieldPrediction) && v != (m2vsyntax.MotionVector{}) {
					return violation(fmt.Sprintf("macroblock %d has a vector it should not have: %+v", i, mb))
				}
			}
		}
	}
	return
}

// intraMacroblock returns an intra macroblock with empty blocks.
func intraMacroblock() (mb testMacroblock) {
	mb.Intra = true
	return
}

// predicted returns a macroblock with a frame prediction and a zero vector.
func predicted(backward bool) (mb testMacroblock) {
	mb.Prediction = m2vsyntax.FramePrediction
	mb.MotionForward, mb.MotionBackward = !backward, backward
	return
}

func TestErrors(t *testing.T) {
	t.Parallel()

	const (
		i = m2vsyntax.PictureI
		p = m2vsyntax.PictureP
		b = m2vsyntax.PictureB
	)
	skipped := testMacroblock{Skipped: true}
	testcases := []struct {
		name       string
		codingType m2vsyntax.PictureCodingType
		// change changes the picture.
		change func(p *m2vsyntax.Picture)
		// build writes what follows the header of the slice.
		build func(w *sliceWriter)
		// data is used instead of build if that is nil.
		data []byte
		// want is the class of the error. An ErrSyntax has to be at the last
		// mark that build set.
		want error
		// macroblocks is the number of macroblocks in front of the error.
		macroblocks int
	}{
		{name: "empty", codingType: i, want: m2vsyntax.ErrTruncated},
		{name: "zeros only", codingType: i, data: make([]byte, 64), want: m2vsyntax.ErrSyntax},
		{name: "ones only", codingType: i, data: bytes.Repeat([]byte{0xFF}, 64), want: m2vsyntax.ErrTruncated},
		{name: "header only", codingType: i, data: []byte{0x50}, want: m2vsyntax.ErrTruncated},
		{name: "quantiser_scale_code 0", codingType: i, data: []byte{0x03, 0xFF, 0xFF}, want: m2vsyntax.ErrSyntax},
		{name: "invalid macroblock_address_increment", codingType: i, build: func(w *sliceWriter) {
			w.add(0, intraMacroblock())
			w.mark()
			w.write(0b0000_0001_111, 11) // macroblock_stuffing of MPEG-1
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "invalid macroblock_type in an I picture", codingType: i, build: func(w *sliceWriter) {
			w.address(1)
			w.mark()
			w.write(0b00_1111, 6)
		}, want: m2vsyntax.ErrSyntax},
		{name: "invalid macroblock_type in a P picture", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.mark()
			w.write(0xFF, 14)
		}, want: m2vsyntax.ErrSyntax},
		{name: "reserved frame_motion_type", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockForward)
			w.mark()
			w.write(0b0011, 4)
		}, want: m2vsyntax.ErrSyntax},
		{name: "dual prime prediction in a B picture", codingType: b, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockForward)
			w.mark()
			w.write(0b11_1_0_1_0, 6)
		}, want: m2vsyntax.ErrSyntax},
		{name: "quantiser_scale_code 0 in a macroblock", codingType: i, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockIntra | m2vsyntax.MacroblockQuant)
			w.flag(false)
			w.mark()
			w.write(0, 5)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "invalid motion_code", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockForward)
			w.write(0b10, 2)
			w.mark()
			w.write(0b0000_0010_111, 11)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "invalid vertical motion_code of a backward vector", codingType: b, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockBackward)
			w.write(0b10_1, 3)
			w.mark()
			w.write(0b0000_0010_111, 11)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "f_code 0", codingType: p, change: func(p *m2vsyntax.Picture) { p.FCode[0][0] = 0 },
			build: func(w *sliceWriter) {
				w.address(1)
				w.codingType(m2vsyntax.MacroblockForward)
				w.write(0b10, 2)
				w.mark()
				w.write(0b1_1, 2)
			}, want: m2vsyntax.ErrSyntax},
		{name: "f_code 10", codingType: p, change: func(p *m2vsyntax.Picture) { p.FCode[0][1] = 10 },
			build: func(w *sliceWriter) {
				w.address(1)
				w.codingType(m2vsyntax.MacroblockForward)
				w.write(0b10_1, 3)
				w.mark()
				w.write(0b1, 1)
			}, want: m2vsyntax.ErrSyntax},
		{name: "f_code 255", codingType: b, change: func(p *m2vsyntax.Picture) { p.FCode[1] = [2]uint8{255, 255} },
			build: func(w *sliceWriter) {
				w.raw(0, m2vsyntax.MacroblockForward, m2vsyntax.FramePrediction, rawVector{})
				w.address(1)
				w.codingType(m2vsyntax.MacroblockBackward)
				w.write(0b10, 2)
				w.mark()
				w.write(0b1_1, 2)
			}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "marker_bit 0 behind a concealment vector", codingType: i, change: func(p *m2vsyntax.Picture) {
			p.ConcealmentMotionVectors = true
			p.FCode[0] = [2]uint8{1, 1}
		}, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockIntra)
			w.write(0b0_1_1, 3)
			w.mark()
			w.flag(false)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "invalid coded_block_pattern", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockPattern)
			w.flag(false)
			w.mark()
			w.write(0, 9)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "coded_block_pattern 0", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockPattern)
			w.flag(false)
			w.mark()
			w.code("B.9", 0)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "invalid coefficient", codingType: i, build: func(w *sliceWriter) {
			w.add(0, intraMacroblock())
			w.address(1)
			w.codingType(m2vsyntax.MacroblockIntra)
			w.flag(false)
			w.code("B.12", 0)
			w.mark()
			w.write(0xF, 16)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "invalid first coefficient", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockPattern)
			w.flag(false)
			w.code("B.9", 32)
			w.mark()
			w.write(0xF, 16)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "65 coefficients", codingType: i, build: func(w *sliceWriter) {
			mb := intraMacroblock()
			mb.coefficients[5] = []testCoefficient{{run: 31, level: 1}, {run: 31, level: 1, mark: true}}
			w.add(0, mb)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax},
		{name: "65 coefficients with Escape", codingType: p, build: func(w *sliceWriter) {
			mb := predicted(false)
			mb.pattern = 32
			mb.coefficients[0] = []testCoefficient{{level: 1}, {run: 63, level: 300, mark: true}}
			w.add(0, mb)
		}, want: m2vsyntax.ErrSyntax},
		{name: "65 coefficients of one bit and a sign", codingType: i, build: func(w *sliceWriter) {
			mb := intraMacroblock()
			mb.coefficients[2] = append(slices.Repeat([]testCoefficient{{level: 1}}, 63), testCoefficient{level: 1, mark: true})
			w.add(0, mb)
		}, want: m2vsyntax.ErrSyntax},
		{name: "65 coefficients, the last one in the middle of others", codingType: i, build: func(w *sliceWriter) {
			// The codes of 3 bits are looked up 3 at a time.
			mb := intraMacroblock()
			mb.coefficients[0] = []testCoefficient{{run: 60, level: 99}, {level: 1}, {level: 1}, {level: 1, mark: true}, {level: 1}}
			w.add(0, mb)
		}, want: m2vsyntax.ErrSyntax},
		{name: "65 coefficients, the last one at the end of the data", codingType: p, build: func(w *sliceWriter) {
			w.address(1)
			w.codingType(m2vsyntax.MacroblockPattern)
			w.flag(false)
			w.code("B.9", 32)
			w.write(0b0000_01, 6) // Escape
			w.write(62, 6)
			w.write(99, 12)
			w.write(0b11_0, 3)
			w.mark()
			w.write(0b11_0, 3)
			for w.bits&7 != 0 {
				w.flag(true) // the beginning of another code
			}
		}, want: m2vsyntax.ErrSyntax},
		{name: "escaped level 0", codingType: i, build: func(w *sliceWriter) {
			mb := intraMacroblock()
			mb.coefficients[0] = []testCoefficient{{level: 0, escape: true, mark: true}}
			w.add(0, mb)
		}, want: m2vsyntax.ErrSyntax},
		{name: "escaped level -2048", codingType: i, build: func(w *sliceWriter) {
			mb := intraMacroblock()
			mb.coefficients[0] = []testCoefficient{{level: -2048, escape: true, mark: true}}
			w.add(0, mb)
		}, want: m2vsyntax.ErrSyntax},
		{name: "skipped macroblock in an I picture", codingType: i, build: func(w *sliceWriter) {
			w.add(0, intraMacroblock())
			w.mark()
			w.address(2)
			w.write(0xFFFF, 16)
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "skipped macroblock behind an intra macroblock of a B picture", codingType: b, build: func(w *sliceWriter) {
			w.add(0, intraMacroblock())
			w.add(0, skipped)
			w.mark()
			w.add(0, predicted(false))
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "first macroblock behind the end of the row", codingType: i, build: func(w *sliceWriter) {
			w.mark()
			w.add(90, intraMacroblock())
		}, want: m2vsyntax.ErrSyntax},
		{name: "macroblock behind the end of the row", codingType: p, build: func(w *sliceWriter) {
			w.add(87, predicted(false))
			w.add(0, skipped)
			w.add(0, skipped)
			w.mark()
			w.add(0, predicted(false))
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "error behind skipped macroblocks", codingType: p, build: func(w *sliceWriter) {
			w.add(0, predicted(false))
			w.address(6)
			w.mark()
			w.write(0xFF, 14)
		}, want: m2vsyntax.ErrSyntax, macroblocks: 1},
		{name: "macroblock behind a complete row", codingType: p, build: func(w *sliceWriter) {
			w.add(89, predicted(false))
			w.add(0, predicted(false))
		}, want: m2vsyntax.ErrLength, macroblocks: 1},
		{name: "data behind the zeros at the end", codingType: p, build: func(w *sliceWriter) {
			w.add(3, predicted(false))
			w.write(0, 23)
			w.write(1, 1)
		}, want: m2vsyntax.ErrLength, macroblocks: 1},
		{name: "end in the middle of a macroblock", codingType: p, build: func(w *sliceWriter) {
			w.add(0, predicted(false))
			w.address(1)
			w.codingType(m2vsyntax.MacroblockPattern)
			w.flag(false)
			w.code("B.9", 63)
			w.write(0b11_11_11, 6)
		}, want: m2vsyntax.ErrTruncated, macroblocks: 1},
		{name: "end in the middle of a code", codingType: p, build: func(w *sliceWriter) {
			w.add(0, predicted(false))
			w.write(0b0000_0001, 8) // the beginning of macroblock_escape
		}, want: m2vsyntax.ErrTruncated, macroblocks: 1},
		{name: "field picture", codingType: p, change: func(p *m2vsyntax.Picture) { p.Structure = m2vsyntax.TopField }, want: m2vsyntax.ErrUnsupported},
		{name: "picture_structure 0", codingType: p, change: func(p *m2vsyntax.Picture) { p.Structure = 0 }, want: m2vsyntax.ErrUnsupported},
		{name: "chroma_format 0", codingType: i, change: func(p *m2vsyntax.Picture) { p.ChromaFormat = 0 }, want: m2vsyntax.ErrUnsupported},
		{name: "4:2:2", codingType: i, change: func(p *m2vsyntax.Picture) { p.ChromaFormat = m2vsyntax.Chroma422 }, want: m2vsyntax.ErrUnsupported},
		{name: "4:4:4", codingType: i, change: func(p *m2vsyntax.Picture) { p.ChromaFormat = m2vsyntax.Chroma444 }, want: m2vsyntax.ErrUnsupported},
		{name: "D picture", codingType: 4, want: m2vsyntax.ErrUnsupported},
		{name: "picture_coding_type 0", codingType: 0, want: m2vsyntax.ErrUnsupported},
		{name: "picture_coding_type 255", codingType: 255, want: m2vsyntax.ErrUnsupported},
		{name: "no macroblocks in a row", codingType: i, change: func(p *m2vsyntax.Picture) { p.MBWidth = 0 }, want: m2vsyntax.ErrUnsupported},
		{name: "negative number of macroblocks in a row", codingType: i, change: func(p *m2vsyntax.Picture) { p.MBWidth = -1 }, want: m2vsyntax.ErrUnsupported},
		{name: "more macroblocks than horizontal_size allows", codingType: i, change: func(p *m2vsyntax.Picture) { p.MBWidth = m2vsyntax.MaxMBWidth + 1 }, want: m2vsyntax.ErrUnsupported},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			picture := broadcastPicture(tc.codingType)
			if tc.change != nil {
				tc.change(&picture)
			}
			data := tc.data
			position := 0
			if tc.build != nil {
				// f_code only matters to raw vectors, which are zero here.
				writable := picture
				writable.FCode = [2][2]uint8{{1, 1}, {1, 1}}
				w := newSliceWriter(writable)
				tc.build(w)
				data, position = w.data, w.marked
			}
			// What an earlier slice left must not show.
			s := usedSlice(t)
			err := s.Parse(data, picture)
			assert.ErrorIs(t, err, tc.want)
			assert.Len(t, s.Macroblocks, tc.macroblocks)
			var detail *m2vsyntax.Error
			if assert.ErrorAs(t, err, &detail) && tc.want == m2vsyntax.ErrSyntax {
				assert.Equal(t, position, detail.Pos)
			}
			if tc.want != m2vsyntax.ErrUnsupported {
				assert.Empty(t, checkResult(data, picture, s, err))
			} else {
				assert.Equal(t, -1, s.FirstColumn)
				assert.Equal(t, -1, s.LastColumn)
				assert.Zero(t, s.End)
			}
		})
	}
}

// TestInvalidCodesAtEnd checks that bits which cannot become a code are a
// violation however few bits follow them, while the beginning of a code is
// not.
func TestInvalidCodesAtEnd(t *testing.T) {
	t.Parallel()

	for codingType := m2vsyntax.PictureI; codingType <= m2vsyntax.PictureB; codingType++ {
		t.Run(codingType.String(), func(t *testing.T) {
			t.Parallel()

			types := tables[[]string{"B.2", "B.3", "B.4"}[codingType-1]]
			picture := broadcastPicture(codingType)
			var s m2vsyntax.Slice
			for code := range 1 << 9 {
				// The header, macroblock_address_increment 1 or the first bits of
				// another one, and what follows.
				data := []byte{0x50 | byte(code>>7), byte(code << 1)}
				bitsLeft := 10
				window := code << 1
				codes := tables["B.1"]
				start := 6
				if window>>(bitsLeft-1) != 0 {
					codes, start, bitsLeft = types, 7, bitsLeft-1
					window &= 1<<bitsLeft - 1
				}
				possible, complete := false, false
				for _, c := range codes {
					if c.Bits <= bitsLeft {
						complete = complete || window>>(bitsLeft-c.Bits) == c.Code
					} else {
						possible = possible || c.Code>>(c.Bits-bitsLeft) == window
					}
				}
				if complete {
					continue
				}
				err := s.Parse(data, picture)
				var detail *m2vsyntax.Error
				if !assert.ErrorAs(t, err, &detail) {
					continue
				}
				if possible {
					assert.ErrorIs(t, err, m2vsyntax.ErrTruncated, "%08b", data)
					assert.Equal(t, 16, detail.Pos)
				} else {
					assert.ErrorIs(t, err, m2vsyntax.ErrSyntax, "%08b", data)
					assert.Equal(t, start, detail.Pos)
				}
			}
		})
	}
}

// usedSlice returns a Slice that holds another result.
func usedSlice(t *testing.T) (s *m2vsyntax.Slice) {
	t.Helper()
	g := &generator{Rand: rand.New(rand.NewPCG(1, 1)), picture: broadcastPicture(m2vsyntax.PictureP)}
	s = &m2vsyntax.Slice{}
	assert.NoError(t, s.Parse(g.slice(0, 89).data, g.picture))
	return
}

// damagePictures are the pictures for the tests that damage slices.
func damagePictures() (list []m2vsyntax.Picture) {
	for codingType := m2vsyntax.PictureI; codingType <= m2vsyntax.PictureB; codingType++ {
		list = append(list, broadcastPicture(codingType))
	}
	concealment := broadcastPicture(m2vsyntax.PictureI)
	concealment.ConcealmentMotionVectors = true
	concealment.IntraVLCFormat = true
	concealment.FCode[0] = [2]uint8{3, 2}
	list = append(list, concealment)
	return
}

func TestTruncatedSlices(t *testing.T) {
	t.Parallel()

	for seed, picture := range damagePictures() {
		t.Run(name(picture), func(t *testing.T) {
			t.Parallel()

			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 2)), picture: picture}
			w := g.slice(0, 89)
			ends := map[int]int{}
			for _, mb := range w.want {
				if !mb.Skipped {
					ends[mb.End] = mb.Column
				}
			}
			var s m2vsyntax.Slice
			for n := range len(w.data) {
				// The array ends with the data, so that reads behind it fail.
				data := slices.Clip(bytes.Clone(w.data[:n]))
				err := s.Parse(data, picture)
				assert.Empty(t, checkResult(data, picture, &s, err))
				// Whatever was read is right, because nothing else is damaged.
				assert.Equal(t, w.want[:len(s.Macroblocks)], append([]m2vsyntax.Macroblock{}, s.Macroblocks...))
				if err != nil {
					assert.ErrorIs(t, err, m2vsyntax.ErrTruncated, "%d bytes", n)
					continue
				}
				// Only a cut behind a macroblock can go unnoticed.
				last, ok := ends[s.End]
				assert.True(t, ok)
				assert.Equal(t, last, s.LastColumn)
			}
		})
	}
}

// damage calls check with damaged versions of slices. The data is only valid
// during the call.
func damage(picture m2vsyntax.Picture, seed uint64, check func(data []byte, position int)) {
	g := &generator{Rand: rand.New(rand.NewPCG(seed, 3)), picture: picture}
	w := g.slice(0, picture.MBWidth-1)
	data := bytes.Clone(w.data)
	for i := range w.bits {
		data[i>>3] ^= 0x80 >> (i & 7)
		check(data, i)
		data[i>>3] ^= 0x80 >> (i & 7)
	}
}

func TestFlippedBits(t *testing.T) {
	t.Parallel()

	for seed, picture := range damagePictures() {
		t.Run(name(picture), func(t *testing.T) {
			t.Parallel()

			var s, original m2vsyntax.Slice
			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 3)), picture: picture}
			assert.NoError(t, original.Parse(g.slice(0, picture.MBWidth-1).data, picture))
			total, detected := 0, 0
			damage(picture, uint64(seed), func(data []byte, position int) {
				err := s.Parse(data, picture)
				if problem := checkResult(data, picture, &s, err); problem != "" {
					t.Errorf("bit %d: %s", position, problem)
				}
				total++
				if err != nil {
					detected++
				}
				// What lies in front of the damage is not affected.
				for i, mb := range original.Macroblocks {
					if mb.End > position || i >= len(s.Macroblocks) {
						break
					}
					if mb != s.Macroblocks[i] && !mb.Skipped {
						t.Errorf("bit %d: macroblock %d changed", position, i)
					}
				}
			})
			// Many bits only carry values. The others have to be noticed.
			assert.Greater(t, detected, total/4, "of %d", total)
		})
	}
}

func TestJoinedSlices(t *testing.T) {
	t.Parallel()

	for seed, picture := range damagePictures() {
		t.Run(name(picture), func(t *testing.T) {
			t.Parallel()

			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 4)), picture: picture}
			var s m2vsyntax.Slice
			const total = 300
			detected := 0
			for range total {
				// Two slices lost what lies between them.
				front, back := g.slice(0, picture.MBWidth-1).data, g.slice(0, picture.MBWidth-1).data
				data := slices.Concat(front[:1+g.IntN(len(front)-1)], back[1+g.IntN(len(back)-1):])
				err := s.Parse(data, picture)
				if problem := checkResult(data, picture, &s, err); problem != "" {
					t.Error(problem)
				}
				if err != nil || s.FirstColumn != 0 || s.LastColumn != picture.MBWidth-1 {
					detected++
				}
			}
			assert.GreaterOrEqual(t, detected, total*97/100)
		})
	}
}

func TestParseLeavesDataAlone(t *testing.T) {
	t.Parallel()

	for seed, picture := range damagePictures() {
		t.Run(name(picture), func(t *testing.T) {
			t.Parallel()

			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 5)), picture: picture}
			data := g.slice(0, picture.MBWidth-1).data
			original := bytes.Clone(data)
			var s m2vsyntax.Slice
			assert.NoError(t, s.Parse(data, picture))
			assert.Equal(t, original, data)
		})
	}
}

// TestAllocations is not parallel, since AllocsPerRun counts for all goroutines.
func TestAllocations(t *testing.T) {
	for seed, picture := range damagePictures() {
		t.Run(name(picture), func(t *testing.T) {
			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 6)), picture: picture}
			data := g.slice(0, picture.MBWidth-1).data
			var s m2vsyntax.Slice
			assert.NoError(t, s.Parse(data, picture))
			assert.Zero(t, testing.AllocsPerRun(100, func() { _ = s.Parse(data, picture) }))
		})
	}
}

func FuzzParse(f *testing.F) {
	for seed, picture := range pictures() {
		g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 7)), picture: picture}
		flags := uint8(0)
		for i, set := range []bool{picture.FramePredFrameDCT, picture.ConcealmentMotionVectors, picture.IntraVLCFormat} {
			if set {
				flags |= 1 << i
			}
		}
		f.Add(g.slice(0, min(6, picture.MBWidth-1)).data, uint8(picture.CodingType), uint8(3), uint8(1), flags,
			picture.FCode[0][0], picture.FCode[0][1], picture.FCode[1][0], picture.FCode[1][1], picture.MBWidth)
	}
	f.Add([]byte{}, uint8(0), uint8(0), uint8(0), uint8(0), uint8(0), uint8(10), uint8(15), uint8(255), -1)
	f.Fuzz(func(t *testing.T, data []byte, codingType uint8, structure uint8, chroma uint8, flags uint8, f00 uint8, f01 uint8, f10 uint8, f11 uint8, width int) {
		picture := m2vsyntax.Picture{
			CodingType:               m2vsyntax.PictureCodingType(codingType),
			Structure:                m2vsyntax.PictureStructure(structure),
			FCode:                    [2][2]uint8{{f00, f01}, {f10, f11}},
			FramePredFrameDCT:        flags&1 != 0,
			ConcealmentMotionVectors: flags&2 != 0,
			IntraVLCFormat:           flags&4 != 0,
			ChromaFormat:             m2vsyntax.ChromaFormat(chroma),
			MBWidth:                  width,
		}
		original := bytes.Clone(data)
		var s m2vsyntax.Slice
		err := s.Parse(data, picture)
		assert.Equal(t, original, data)
		if errors.Is(err, m2vsyntax.ErrUnsupported) {
			assert.Empty(t, s.Macroblocks)
			return
		}
		assert.Empty(t, checkResult(data, picture, &s, err))
	})
}
