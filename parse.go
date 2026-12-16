package m2vsyntax

const (
	// blocksPerMacroblock is block_count of the 4:2:0 format.
	blocksPerMacroblock = 6
	// luminanceBlocks is the number of luminance blocks, which are the first
	// ones of a macroblock.
	luminanceBlocks = 4
	// allBlocks is the coded_block_pattern with all blocks.
	allBlocks = 1<<blocksPerMacroblock - 1
	// blockCoefficients is the number of coefficients of a block.
	blockCoefficients = 64
	// escapeRunBits and escapeLevelBits are the sizes of the fields behind
	// Escape (table B.16), and escapedBits that of both.
	escapeRunBits   = 6
	escapeLevelBits = 12
	escapedBits     = escapeRunBits + escapeLevelBits
	// terminatorBits is the number of zero bits that end a slice.
	terminatorBits = 23
)

// parser reads a slice.
type parser struct {
	bitReader
	picture *Picture
	slice   *Slice
	// end is the position behind the last bit that is set.
	end int
	// predictors are the motion vector predictors PMV[r][s]. The vertical
	// components always count lines of the frame.
	predictors [2][2]MotionVector
}

// Parse parses a slice of the given picture. data begins behind the
// slice_start_code (00 00 01 and the number of the row) and ends in front of
// the next start code. Zero bytes at the end are allowed. data is not changed
// and not kept.
//
// The slice is checked as it is read. Every code has to be one of its table,
// no block may have more than 64 coefficients, no macroblock may lie behind
// the end of the row, and the last macroblock has to be followed by nothing
// but zero bits. Values the standard forbids are violations, too:
// quantiser_scale_code 0, escaped levels of 0 and -2048, skipped macroblocks
// in I pictures and behind an intra macroblock of a B picture, and dual prime
// prediction in B pictures. Data that was cut and joined with other data
// rarely passes all of this.
//
// Without an error the slice is complete in itself, but it need not cover the
// row. A slice that was cut between two macroblocks looks like a shorter one;
// only comparing LastColumn with the next slice of the row, or with the width
// of the picture, tells. Damage to bits that only carry values, like signs,
// goes unnoticed as well.
//
// Any data and any picture are safe to pass. See Slice for what is left in s
// after an error.
func (s *Slice) Parse(data []byte, picture Picture) (err error) {
	*s = Slice{FirstColumn: -1, LastColumn: -1, Macroblocks: s.Macroblocks[:0]}
	if detail := picture.unsupported(); detail != "" {
		err = &Error{Kind: ErrUnsupported, Detail: detail}
		return
	}
	p := parser{
		data:    data,
		picture: &picture,
		slice:   s,
		end:     contentBits(data),
	}
	if err = p.header(); err == nil {
		err = p.macroblocks()
	}
	if n := len(s.Macroblocks); n > 0 {
		first, last := &s.Macroblocks[0], &s.Macroblocks[n-1]
		s.FirstColumn, s.LastColumn, s.End = first.Column, last.Column, last.End
	}
	return
}

// fail returns an error of the given kind for a field of size bits at
// position pos. If the data ends within the field, whatever is wrong is a
// consequence of that, and the error is ErrTruncated.
func (p *parser) fail(kind error, pos int, size int, detail string) (err error) {
	if pos+size > p.size() || p.pos > p.size() {
		kind, pos, detail = ErrTruncated, p.size(), "syntax continues behind the end of the data"
	}
	err = &Error{Kind: kind, Pos: pos, Detail: detail}
	return
}

// invalid returns the error for bits at the current position that are no code
// of a table, which is indexed by width bits. If the data ends there and the
// bits that are left are the beginning of a code, the error is ErrTruncated.
func (p *parser) invalid(table []entry, width int, detail string) (err error) {
	size := 0
	if missing := p.pos + width - p.size(); missing > 0 {
		// peek fills up with zeros, so these are all ways to go on.
		first := int(p.peek() >> (64 - width))
		for _, e := range table[first:min(first+1<<min(missing, width), len(table))] {
			if e != 0 {
				size = width
				break
			}
		}
	}
	err = p.fail(ErrSyntax, p.pos, size, detail)
	return
}

// header parses what precedes the macroblocks of a slice.
func (p *parser) header() (err error) {
	if err = p.quantiserScaleCode(); err != nil {
		return
	}
	if p.flag() { // slice_extension_flag, also known as intra_slice_flag
		p.pos += 8           // intra_slice, slice_picture_id_enable, slice_picture_id
		for p.read(1) == 1 { // extra_bit_slice
			p.pos += 8 // extra_information_slice
		}
	}
	if p.pos > p.size() {
		err = p.fail(ErrTruncated, p.pos, 0, "")
	}
	return
}

// quantiserScaleCode parses quantiser_scale_code.
func (p *parser) quantiserScaleCode() (err error) {
	if start := p.pos; p.read(5) == 0 {
		err = p.fail(ErrSyntax, start, 5, "quantiser_scale_code is 0")
	}
	return
}

// macroblocks parses the macroblocks up to the end of the slice.
func (p *parser) macroblocks() (err error) {
	s := p.slice
	for column := -1; ; {
		mb := Macroblock{Start: p.pos}
		increment := 0
		if increment, err = p.addressIncrement(); err != nil {
			return
		}
		complete := len(s.Macroblocks)
		if mb.Column = column + increment; mb.Column >= p.picture.MBWidth {
			err = p.fail(ErrSyntax, mb.Start, p.pos-mb.Start, "macroblock behind the end of the row")
			return
		}
		if column >= 0 && increment > 1 {
			if err = p.skip(increment-1, mb.Start); err != nil {
				return
			}
		}
		if err = p.macroblock(&mb); err == nil && p.pos > p.size() {
			err = p.fail(ErrTruncated, p.pos, 0, "")
		}
		if err != nil {
			s.Macroblocks = s.Macroblocks[:complete]
			return
		}
		mb.End = p.pos
		s.Macroblocks = append(s.Macroblocks, mb)
		column = mb.Column
		if p.pos >= p.end {
			return
		}
		// Something follows. It is no macroblock if the row is complete or if
		// the zeros are there that end a slice.
		if column == p.picture.MBWidth-1 || p.peek()>>(64-terminatorBits) == 0 {
			err = p.fail(ErrLength, p.pos, 0, "data remains behind the last macroblock")
			return
		}
	}
}

// addressIncrement parses macroblock_address_increment, including the
// macroblock_escape in front of it.
func (p *parser) addressIncrement() (increment int, err error) {
	for {
		e := addressLookup[p.peek()>>(64-addressWidth)]
		if e == 0 {
			err = p.invalid(addressLookup[:], addressWidth, "invalid macroblock_address_increment")
			return
		}
		p.pos += e.size()
		if e.value() != escapeIncrement {
			increment += e.value()
			return
		}
		increment += maxAddressIncrement
	}
}

// skip adds n skipped macroblocks behind the last one (7.6.6). pos is the
// position of the coded macroblock that follows.
func (p *parser) skip(n int, pos int) (err error) {
	s := p.slice
	previous := &s.Macroblocks[len(s.Macroblocks)-1]
	mb := Macroblock{Column: previous.Column, Start: pos, End: pos, Skipped: true, Prediction: FramePrediction}
	switch {
	case p.picture.CodingType == PictureI:
		err = p.fail(ErrSyntax, pos, p.pos-pos, "skipped macroblock in an I picture")
		return
	case p.picture.CodingType == PictureP:
		p.predictors = [2][2]MotionVector{}
		mb.MotionForward = true
	case previous.Intra:
		err = p.fail(ErrSyntax, pos, p.pos-pos, "skipped macroblock behind an intra macroblock of a B picture")
		return
	default:
		mb.MotionForward, mb.MotionBackward = previous.MotionForward, previous.MotionBackward
		if mb.MotionForward {
			mb.Vectors[0][Forward] = p.predictors[0][Forward]
		}
		if mb.MotionBackward {
			mb.Vectors[0][Backward] = p.predictors[0][Backward]
		}
	}
	for range n {
		mb.Column++
		s.Macroblocks = append(s.Macroblocks, mb)
	}
	return
}

// macroblock parses a macroblock behind macroblock_address_increment.
func (p *parser) macroblock(mb *Macroblock) (err error) {
	types := &typeLookup[p.picture.CodingType]
	e := types[p.peek()>>(64-typeWidth)]
	if e == 0 {
		err = p.invalid(types[:], typeWidth, "invalid macroblock_type")
		return
	}
	p.pos += e.size()
	flags := e.value()
	mb.Intra = flags&macroblockIntra != 0
	mb.Coded = flags&(macroblockIntra|macroblockPattern) != 0
	mb.MotionForward = flags&macroblockForward != 0
	mb.MotionBackward = flags&macroblockBackward != 0
	mb.Concealment = mb.Intra && p.picture.ConcealmentMotionVectors
	if !mb.Intra {
		mb.Prediction = FramePrediction
	}
	if !p.picture.FramePredFrameDCT {
		if mb.MotionForward || mb.MotionBackward {
			if err = p.motionType(mb); err != nil {
				return
			}
		}
		if mb.Coded {
			p.pos++ // dct_type
		}
	}
	if flags&macroblockQuant != 0 {
		if err = p.quantiserScaleCode(); err != nil {
			return
		}
	}
	switch {
	case mb.Intra && !mb.Concealment:
		p.predictors = [2][2]MotionVector{}
	case !mb.Intra && !mb.MotionForward && !mb.MotionBackward:
		// "No MC", which only P pictures have.
		p.predictors = [2][2]MotionVector{}
		mb.MotionForward = true
	}
	if flags&macroblockForward != 0 || mb.Concealment {
		if err = p.motionVectors(mb, Forward); err != nil {
			return
		}
	}
	if flags&macroblockBackward != 0 {
		if err = p.motionVectors(mb, Backward); err != nil {
			return
		}
	}
	if mb.Concealment && !p.flag() {
		err = p.fail(ErrSyntax, p.pos-1, 1, "marker_bit behind the concealment motion vector is 0")
		return
	}
	if mb.Coded {
		err = p.blocks(mb.Intra)
	}
	return
}

// motionType parses frame_motion_type.
func (p *parser) motionType(mb *Macroblock) (err error) {
	start := p.pos
	switch p.read(2) {
	case 0:
		err = p.fail(ErrSyntax, start, 2, "reserved frame_motion_type")
	case 1:
		mb.Prediction = FieldPrediction
	case 3:
		mb.Prediction = DualPrime
		if p.picture.CodingType != PictureP {
			err = p.fail(ErrSyntax, start, 2, "dual prime prediction in a B picture")
		}
	}
	return
}

// blocks parses the coded blocks of a macroblock, after coded_block_pattern
// unless it is intra coded.
func (p *parser) blocks(intra bool) (err error) {
	if intra {
		table := &coefficientLookup[0]
		if p.picture.IntraVLCFormat {
			table = &coefficientLookup[1]
		}
		for i := range blocksPerMacroblock {
			if err = p.intraBlock(table, i < luminanceBlocks); err != nil {
				return
			}
		}
		return
	}
	e := patternLookup[p.peek()>>(64-patternWidth)]
	if e == 0 {
		err = p.invalid(patternLookup[:], patternWidth, "invalid coded_block_pattern")
		return
	}
	if e.value() == 0 {
		err = p.fail(ErrSyntax, p.pos, e.size(), "coded_block_pattern is 0")
		return
	}
	p.pos += e.size()
	for pattern := e.value(); pattern != 0; pattern = pattern << 1 & allBlocks {
		if pattern>>(blocksPerMacroblock-1) == 0 {
			continue
		}
		n := 0
		if p.peek()>>63 != 0 {
			// As the first coefficient, run 0 and level 1 has the code 1.
			p.pos += 2
			n = 1
		}
		if err = p.coefficients(&coefficientLookup[0], n); err != nil {
			return
		}
	}
	return
}

// intraBlock parses a block of an intra macroblock.
func (p *parser) intraBlock(table *coefficientTable, luminance bool) (err error) {
	// The entries include the size of dct_dc_differential.
	var e entry
	if window := p.peek(); luminance {
		e = luminanceLookup[window>>(64-luminanceWidth)]
	} else {
		e = chrominanceLookup[window>>(64-chrominanceWidth)]
	}
	p.pos += e.size()
	err = p.coefficients(table, 1)
	return
}

// coefficients parses the coefficients of a block from number n on, up to End
// of Block.
func (p *parser) coefficients(table *coefficientTable, n int) (err error) {
	for {
		window := p.peek()
		e := table.find(window)
		if e == 0 {
			// Only codes that long holds have gaps between them.
			err = p.invalid(table.long[:], coefficientWidth, "invalid DCT coefficient")
			return
		}
		if e&coefficientEscape != 0 {
			fields := window << escape.bits
			n += int(fields>>(64-escapeRunBits)) + 1
			// 0 is forbidden and -2048 is reserved.
			if level := fields << escapeRunBits >> (64 - escapeLevelBits); level&(1<<(escapeLevelBits-1)-1) == 0 {
				err = p.fail(ErrSyntax, p.pos, e.size(), "forbidden level behind Escape")
				return
			}
		} else {
			n += (e &^ coefficientEnd).value()
		}
		if n > blockCoefficients {
			err = p.tooManyCoefficients(table, e, n)
			return
		}
		p.pos += e.size()
		if e&coefficientEnd != 0 {
			return
		}
	}
}

// tooManyCoefficients returns the error for the coefficient at which a block
// has more than 64. e is the entry for the current position, and n the number
// of coefficients including those of e.
func (p *parser) tooManyCoefficients(table *coefficientTable, e entry, n int) (err error) {
	start, size := 0, e.size()
	if e&coefficientEscape == 0 {
		// The entry may stand for several codes. Followed by zeros, which are no
		// code, its first bits yield an entry of their size only if they are
		// complete codes themselves.
		n -= (e &^ coefficientEnd).value()
		window := p.peek()
		for end := 1; end <= e.size(); end++ {
			front := table.find(window >> (64 - end) << (64 - end))
			if front.size() != end {
				continue
			}
			if n+(front&^coefficientEnd).value() > blockCoefficients {
				size = end - start
				break
			}
			start = end
		}
	}
	err = p.fail(ErrSyntax, p.pos+start, size, "more than 64 coefficients in a block")
	return
}
