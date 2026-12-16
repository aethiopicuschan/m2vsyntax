package m2vsyntax_test

import (
	"math/rand/v2"
	"slices"

	"github.com/aethiopicuschan/m2vsyntax"
)

// tables holds the codes of annex B by the number of the table.
var tables = func() (byName map[string]map[int]m2vsyntax.Codeword) {
	byName = map[string]map[int]m2vsyntax.Codeword{}
	for _, t := range m2vsyntax.Tables() {
		byName[t.Name] = t.Codewords
	}
	return
}()

// bitWriter appends bit fields, most significant bit first.
type bitWriter struct {
	data []byte
	bits int
}

// write appends the n low bits of v.
func (w *bitWriter) write(v int, n int) {
	for i := n - 1; i >= 0; i-- {
		if w.bits&7 == 0 {
			w.data = append(w.data, 0)
		}
		w.data[w.bits>>3] |= byte(v>>i&1) << (7 - w.bits&7)
		w.bits++
	}
}

// flag appends a single bit.
func (w *bitWriter) flag(set bool) {
	v := 0
	if set {
		v = 1
	}
	w.write(v, 1)
}

// code appends the code for a value of a table.
func (w *bitWriter) code(table string, value int) {
	c, ok := tables[table][value]
	if !ok {
		panic("table " + table + " has no such value")
	}
	w.write(c.Code, c.Bits)
}

// testCoefficient is a DCT coefficient behind run zeros.
type testCoefficient struct {
	run, level int
	// escape codes the coefficient with Escape even if the table has a code.
	escape bool
	// mark marks the position of the coefficient.
	mark bool
}

// testMacroblock describes a macroblock to write.
type testMacroblock struct {
	// Macroblock is what the parser should find. The writer sets Column,
	// Start, End, Coded and Concealment, and Vectors if it is skipped.
	m2vsyntax.Macroblock
	// noMC codes a P macroblock with a zero vector as "No MC".
	noMC bool
	// quant is quantiser_scale_code, if it is not 0.
	quant int
	// fieldDCT is dct_type.
	fieldDCT bool
	// pattern is coded_block_pattern of a macroblock that is not intra coded,
	// or 0 for none.
	pattern int
	// dcSizes are the values of dct_dc_size of an intra macroblock, and
	// dcValues those of dct_dc_differential.
	dcSizes, dcValues [6]int
	// coefficients are those of each block, without the DC of intra blocks.
	coefficients [6][]testCoefficient
}

// sliceWriter writes a slice and notes what the parser should find. It
// follows the standard on its own: it knows what the decoder uses as a
// prediction and codes the difference.
type sliceWriter struct {
	bitWriter
	picture m2vsyntax.Picture
	// want are the macroblocks so far, including the skipped ones.
	want []m2vsyntax.Macroblock
	// skipped is the number of skipped macroblocks not yet coded.
	skipped int
	// predictors are PMV[r][s][t].
	predictors [2][2][2]int
	// marked is the position of the last mark.
	marked int
}

// mark marks the current position as the one where an error is expected.
func (w *sliceWriter) mark() {
	w.marked = w.bits
}

// newSliceWriter returns a writer that has written the header of a slice.
func newSliceWriter(picture m2vsyntax.Picture) (w *sliceWriter) {
	w = &sliceWriter{picture: picture}
	w.write(10, 5) // quantiser_scale_code
	w.flag(false)  // extra_bit_slice
	return
}

// address writes macroblock_address_increment.
func (w *sliceWriter) address(increment int) {
	for ; increment > 33; increment -= 33 {
		w.code("B.1", m2vsyntax.AddressEscape)
	}
	w.code("B.1", increment)
}

// codingType writes macroblock_type.
func (w *sliceWriter) codingType(flags int) {
	w.code([]string{"B.2", "B.3", "B.4"}[w.picture.CodingType-1], flags)
}

// add writes a macroblock. column is that of the first one and is ignored for
// the others.
func (w *sliceWriter) add(column int, mb testMacroblock) {
	if n := len(w.want); n > 0 {
		column = w.want[n-1].Column + 1
	}
	mb.Column = column
	if mb.Skipped {
		mb.Prediction = m2vsyntax.FramePrediction
		mb.Vectors = [2][2]m2vsyntax.MotionVector{}
		if w.picture.CodingType == m2vsyntax.PictureP {
			w.predictors = [2][2][2]int{}
			mb.MotionForward = true
		} else {
			previous := w.want[len(w.want)-1]
			mb.MotionForward, mb.MotionBackward = previous.MotionForward, previous.MotionBackward
			for s, used := range []bool{mb.MotionForward, mb.MotionBackward} {
				if used {
					v := w.predictors[0][s]
					mb.Vectors[0][s] = m2vsyntax.MotionVector{X: int16(v[0]), Y: int16(v[1])}
				}
			}
		}
		w.want = append(w.want, mb.Macroblock)
		w.skipped++
		return
	}
	mb.Start = w.bits
	for i := range w.skipped {
		skipped := &w.want[len(w.want)-1-i]
		skipped.Start, skipped.End = w.bits, w.bits
	}
	if len(w.want) == 0 {
		w.address(column + 1)
	} else {
		w.address(w.skipped + 1)
	}
	w.skipped = 0
	mb.Coded = mb.Intra || mb.pattern != 0
	mb.Concealment = mb.Intra && w.picture.ConcealmentMotionVectors
	flags := 0
	for _, f := range []struct {
		set  bool
		flag int
	}{
		{mb.quant != 0, m2vsyntax.MacroblockQuant},
		{mb.MotionForward && !mb.noMC, m2vsyntax.MacroblockForward},
		{mb.MotionBackward, m2vsyntax.MacroblockBackward},
		{mb.pattern != 0, m2vsyntax.MacroblockPattern},
		{mb.Intra, m2vsyntax.MacroblockIntra},
	} {
		if f.set {
			flags |= f.flag
		}
	}
	w.codingType(flags)
	if !w.picture.FramePredFrameDCT {
		if flags&(m2vsyntax.MacroblockForward|m2vsyntax.MacroblockBackward) != 0 {
			w.write(map[m2vsyntax.Prediction]int{m2vsyntax.FieldPrediction: 1, m2vsyntax.FramePrediction: 2, m2vsyntax.DualPrime: 3}[mb.Prediction], 2)
		}
		if mb.Coded {
			w.flag(mb.fieldDCT)
		}
	}
	if mb.quant != 0 {
		w.write(mb.quant, 5)
	}
	if mb.Intra && !mb.Concealment || mb.noMC {
		w.predictors = [2][2][2]int{}
	}
	if mb.MotionForward && !mb.noMC || mb.Concealment {
		w.vectors(mb.Macroblock, m2vsyntax.Forward)
	}
	if mb.MotionBackward {
		w.vectors(mb.Macroblock, m2vsyntax.Backward)
	}
	if mb.Concealment {
		w.flag(true) // marker_bit
	}
	if mb.pattern != 0 {
		w.code("B.9", mb.pattern)
	}
	for i := range 6 {
		if mb.Intra || mb.pattern>>(5-i)&1 != 0 {
			w.block(mb, i)
		}
	}
	mb.End = w.bits
	w.want = append(w.want, mb.Macroblock)
}

// vectors writes motion_vectors(s).
func (w *sliceWriter) vectors(mb m2vsyntax.Macroblock, s int) {
	count := 1
	if mb.Prediction == m2vsyntax.FieldPrediction {
		count = 2
	}
	for r := range count {
		if count == 2 {
			w.write(int(mb.FieldSelect[r][s]), 1)
		}
		v := mb.Vectors[r][s]
		for t, value := range []int{int(v.X), int(v.Y)} {
			field := t == 1 && (mb.Prediction == m2vsyntax.FieldPrediction || mb.Prediction == m2vsyntax.DualPrime)
			prediction := w.predictors[r][s][t]
			if field {
				// DIV truncates towards minus infinity.
				if prediction%2 != 0 {
					prediction--
				}
				prediction /= 2
			}
			w.difference(value-prediction, int(w.picture.FCode[s][t]))
			if mb.Prediction == m2vsyntax.DualPrime {
				switch mb.DMVector[t] {
				case 0:
					w.write(0b0, 1)
				case 1:
					w.write(0b10, 2)
				case -1:
					w.write(0b11, 2)
				}
			}
			if field {
				value *= 2
			}
			w.predictors[r][s][t] = value
		}
	}
	if count == 1 {
		w.predictors[1][s] = w.predictors[0][s]
	}
}

// difference writes motion_code and motion_residual for a difference of a
// vector from its prediction.
func (w *sliceWriter) difference(delta int, fCode int) {
	f := 1 << (fCode - 1)
	// Differences outside of the range make use of the wraparound.
	for delta < -16*f {
		delta += 32 * f
	}
	for delta > 16*f-1 {
		delta -= 32 * f
	}
	if delta == 0 {
		w.motion(0, 0, fCode)
		return
	}
	magnitude := max(delta, -delta) - 1
	code := magnitude/f + 1
	if delta < 0 {
		code = -code
	}
	w.motion(code, magnitude%f, fCode)
}

// motion writes motion_code and motion_residual.
func (w *sliceWriter) motion(code int, residual int, fCode int) {
	w.code("B.10", max(code, -code))
	if code != 0 {
		w.flag(code < 0)
		w.write(residual, fCode-1)
	}
}

// block writes a coded block.
func (w *sliceWriter) block(mb testMacroblock, i int) {
	table, end := "B.14", m2vsyntax.EndOfBlock
	first := true
	if mb.Intra {
		first = false
		if i < 4 {
			w.code("B.12", mb.dcSizes[i])
		} else {
			w.code("B.13", mb.dcSizes[i])
		}
		w.write(mb.dcValues[i], mb.dcSizes[i])
		if w.picture.IntraVLCFormat {
			table = "B.15"
		}
	}
	for _, c := range mb.coefficients[i] {
		if c.mark {
			w.mark()
		}
		magnitude := max(c.level, -c.level)
		_, ok := tables[table][m2vsyntax.Coefficient(c.run, magnitude)]
		switch {
		case !ok || magnitude > 40 || c.escape:
			w.code(table, m2vsyntax.CoefficientEscape)
			w.write(c.run, 6)
			w.write(c.level, 12)
		case first && c.run == 0 && magnitude == 1:
			w.write(1, 1)
			w.flag(c.level < 0)
		default:
			w.code(table, m2vsyntax.Coefficient(c.run, magnitude))
			w.flag(c.level < 0)
		}
		first = false
	}
	w.code(table, end)
}

// generator makes random macroblocks.
type generator struct {
	*rand.Rand
	picture m2vsyntax.Picture
	// row and rows are the position of the slice and the height of the picture
	// in macroblocks. Vectors then stay within the picture. If rows is 0,
	// vectors use the whole range of f_code.
	row, rows int
	// plain leaves out what is syntax only: sizes and levels that a decoder
	// could not put to use.
	plain bool
}

// slice writes a random slice from column first to column last.
func (g *generator) slice(first int, last int) (w *sliceWriter) {
	w = newSliceWriter(g.picture)
	for column := first; column <= last; column++ {
		inner := column > first && column < last
		switch n := len(w.want); {
		case inner && g.picture.CodingType == m2vsyntax.PictureP && g.IntN(4) == 0,
			inner && g.picture.CodingType == m2vsyntax.PictureB && !w.want[n-1].Intra && g.IntN(3) == 0 && g.skippable(w, column):
			w.add(column, testMacroblock{Skipped: true})
		default:
			w.add(column, g.macroblock(column))
		}
	}
	return
}

// skippable tells whether the vectors of a skipped macroblock of a B picture
// at column would stay within the picture.
func (g *generator) skippable(w *sliceWriter, column int) (ok bool) {
	ok = true
	if g.rows == 0 {
		return
	}
	previous := w.want[len(w.want)-1]
	for s, used := range []bool{previous.MotionForward, previous.MotionBackward} {
		v := w.predictors[0][s]
		x, y := column*32+v[0], g.row*32+v[1]
		if used && (x < 0 || x > (g.picture.MBWidth-1)*32 || y < 0 || y > (g.rows-1)*32) {
			ok = false
		}
	}
	return
}

// macroblock returns a random macroblock that is not skipped.
func (g *generator) macroblock(column int) (mb testMacroblock) {
	codingType := g.picture.CodingType
	if g.IntN(4) == 0 {
		mb.quant = 1 + g.IntN(31)
	}
	mb.fieldDCT = g.IntN(2) == 0
	if codingType == m2vsyntax.PictureI || g.IntN(8) == 0 {
		mb.Intra = true
		if g.picture.ConcealmentMotionVectors {
			mb.Vectors[0][m2vsyntax.Forward] = g.vector(column, m2vsyntax.Forward, false, false)
		}
		for i := range 6 {
			g.intraBlock(&mb, i)
		}
		return
	}
	if g.IntN(2) == 0 {
		mb.pattern = 1 + g.IntN(63)
		for i := range 6 {
			mb.coefficients[i] = g.coefficients(0, 1+g.IntN(8))
		}
	} else {
		mb.quant = 0
	}
	mb.Prediction = m2vsyntax.FramePrediction
	if codingType == m2vsyntax.PictureP {
		mb.MotionForward = true
		if mb.pattern != 0 && g.IntN(6) == 0 {
			mb.noMC = true
			return
		}
	} else {
		directions := 1 + g.IntN(3)
		mb.MotionForward, mb.MotionBackward = directions&1 != 0, directions&2 != 0
	}
	if !g.picture.FramePredFrameDCT {
		types := []m2vsyntax.Prediction{m2vsyntax.FramePrediction, m2vsyntax.FieldPrediction, m2vsyntax.DualPrime}
		if codingType == m2vsyntax.PictureB {
			types = types[:2]
		}
		mb.Prediction = types[g.IntN(len(types))]
	}
	derived := mb.Prediction == m2vsyntax.DualPrime
	if derived {
		mb.DMVector = [2]int8{int8(g.IntN(3) - 1), int8(g.IntN(3) - 1)}
	}
	for s, used := range []bool{mb.MotionForward, mb.MotionBackward} {
		if !used {
			continue
		}
		mb.Vectors[0][s] = g.vector(column, s, mb.Prediction != m2vsyntax.FramePrediction, derived)
		if mb.Prediction == m2vsyntax.FieldPrediction {
			mb.Vectors[1][s] = g.vector(column, s, true, derived)
			mb.FieldSelect[0][s], mb.FieldSelect[1][s] = uint8(g.IntN(2)), uint8(g.IntN(2))
		}
	}
	return
}

// vector returns a random vector. derived tells that the picture has to
// contain the vectors that dual prime prediction derives from it as well.
func (g *generator) vector(column int, s int, field bool, derived bool) (v m2vsyntax.MotionVector) {
	component := func(fCode uint8, half bool, position int, size int) (value int16) {
		limit := 16 << (fCode - 1)
		if half {
			limit /= 2
		}
		low, high := -limit, limit-1
		if g.rows > 0 {
			low, high = max(low, -position), min(high, size-position)
		}
		var values []int
		for v := low; v <= high; v++ {
			if derived && g.rows > 0 {
				// The field distances 1 and 3, and up to 2 for dmvector and the
				// distance of the fields.
				shortest, longest := min(halved(v), halved(v*3))-2, max(halved(v), halved(v*3))+2
				if shortest < -position || longest > size-position {
					continue
				}
			}
			values = append(values, v)
		}
		// Short vectors are more likely, so that small differences occur.
		if near := slices.DeleteFunc(slices.Clone(values), func(v int) bool { return v < -3 || v > 3 }); len(near) > 0 && g.IntN(2) == 0 {
			values = near
		}
		value = int16(values[g.IntN(len(values))])
		return
	}
	lines := 32
	if field {
		lines = 16
	}
	v.X = component(g.picture.FCode[s][0], false, column*32, (g.picture.MBWidth-1)*32)
	v.Y = component(g.picture.FCode[s][1], field, g.row*lines, (g.rows-1)*lines)
	return
}

// intraBlock fills a block of an intra macroblock.
func (g *generator) intraBlock(mb *testMacroblock, i int) {
	size := g.IntN(12)
	if g.plain {
		// Differences between 0 and 15 and their negatives cannot leave the
		// range for a while.
		size = g.IntN(5)
	}
	mb.dcSizes[i], mb.dcValues[i] = size, g.IntN(1<<size)
	mb.coefficients[i] = g.coefficients(1, g.IntN(10))
}

// coefficients returns n random coefficients, or fewer if they do not fit
// into the block behind the first used ones.
func (g *generator) coefficients(used int, n int) (list []testCoefficient) {
	for range n {
		c := testCoefficient{run: g.IntN(3), level: 1 + g.IntN(3), escape: g.IntN(16) == 0}
		if !g.plain && g.IntN(4) == 0 {
			c.run, c.level = g.IntN(64), 1+g.IntN(2047)
		}
		if g.IntN(2) == 0 {
			c.level = -c.level
		}
		if used += c.run + 1; used > 64 {
			if len(list) > 0 {
				return
			}
			c.run, used = 0, 64
		}
		list = append(list, c)
	}
	return
}
