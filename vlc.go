package m2vsyntax

// entry is what a lookup table yields for the code at the start of a window:
// the number of bits to consume in the low entrySizeBits bits and a value
// above them. An entry of 0 marks bits that are no code.
type entry uint16

const (
	// entrySizeBits is the number of bits of an entry that hold the size.
	entrySizeBits = 5
	// coefficientEnd and coefficientEscape are flags in the entries of End of
	// Block and Escape. The value below them is the number of coefficients that
	// the codes account for, which is the run plus 1 for each.
	coefficientEnd    entry = 1 << 14
	coefficientEscape entry = 1 << 15
)

// size returns the number of bits to consume.
func (e entry) size() (n int) {
	n = int(e & (1<<entrySizeBits - 1))
	return
}

// value returns the value of the code.
func (e entry) value() (v int) {
	v = int(e >> entrySizeBits)
	return
}

// The widths of the windows that index the lookup tables in bits. Each one is
// the size of the longest code of the table, the sign bit included in the case
// of motion_code.
const (
	addressWidth     = 11
	typeWidth        = 6
	motionWidth      = 11
	patternWidth     = 9
	luminanceWidth   = 9
	chrominanceWidth = 10
	coefficientWidth = 16
)

const (
	// escapeIncrement is the value of macroblock_escape in addressLookup.
	escapeIncrement = 34
	// maxAddressIncrement is the number of macroblocks macroblock_escape
	// stands for, which is also the greatest macroblock_address_increment.
	maxAddressIncrement = 33
	// maxMotionCode is the greatest magnitude of motion_code. motionLookup
	// yields motion_code plus maxMotionCode.
	maxMotionCode = 16
)

// coefficientTable is the lookup table of the DCT coefficients.
//
// Most codes are short, so an entry of short stands for as many complete codes
// as fit into its window, up to End of Block. The size and the value of such
// an entry are the sums of those of the codes. A table for all 16 bits of the
// longest code would be large, but all codes of more than 8 bits begin with at
// least 6 zeros, so that a second small one does for them.
type coefficientTable struct {
	// short is indexed by the next shortWidth bits. The entry is 0 if long has
	// to be used.
	short [1 << shortWidth]entry
	// long is indexed by the next 16 bits, the first 6 of which are zero. Its
	// entries stand for a single code.
	long [1 << (coefficientWidth - longZeros)]entry
}

const (
	// shortWidth is the width of the window for coefficientTable.short.
	shortWidth = 11
	// longZeros is the number of zeros in front of the codes that only
	// coefficientTable.long holds.
	longZeros = 6
)

// The lookup tables, made of the tables of annex B.
var (
	addressLookup     = newAddressLookup()
	typeLookup        = newTypeLookup()
	motionLookup      = newMotionLookup()
	patternLookup     = newPatternLookup()
	luminanceLookup   = newLuminanceLookup()
	chrominanceLookup = newChrominanceLookup()
	// coefficientLookup is indexed by the number of the table, 0 for B.14 and
	// 1 for B.15.
	coefficientLookup = newCoefficientLookup()
)

// enter enters a code into a lookup table that is indexed by width bits. All
// indices that begin with the code lead to it. suffix is the number of bits
// behind the code to consume along with it.
func enter(table []entry, width int, c codeword, suffix int, value entry) {
	free := width - int(c.bits)
	first := int(c.code) << free
	for i := range 1 << free {
		table[first+i] = value<<entrySizeBits | entry(int(c.bits)+suffix)
	}
}

func newAddressLookup() (table [1 << addressWidth]entry) {
	for value, c := range addressIncrements {
		if c.bits > 0 {
			enter(table[:], addressWidth, c, 0, entry(value))
		}
	}
	enter(table[:], addressWidth, addressEscape, 0, escapeIncrement)
	return
}

func newTypeLookup() (tables [PictureB + 1][1 << typeWidth]entry) {
	for codingType, codewords := range macroblockTypes {
		for flags, c := range codewords {
			if c.bits > 0 {
				enter(tables[codingType][:], typeWidth, c, 0, entry(flags))
			}
		}
	}
	return
}

func newMotionLookup() (table [1 << motionWidth]entry) {
	for magnitude, c := range motionCodes {
		if magnitude == 0 {
			enter(table[:], motionWidth, c, 0, maxMotionCode)
			continue
		}
		positive := codeword{code: c.code << 1, bits: c.bits + 1}
		negative := codeword{code: c.code<<1 | 1, bits: c.bits + 1}
		enter(table[:], motionWidth, positive, 0, entry(maxMotionCode+magnitude))
		enter(table[:], motionWidth, negative, 0, entry(maxMotionCode-magnitude))
	}
	return
}

func newPatternLookup() (table [1 << patternWidth]entry) {
	for pattern, c := range codedBlockPatterns {
		enter(table[:], patternWidth, c, 0, entry(pattern))
	}
	return
}

func newLuminanceLookup() (table [1 << luminanceWidth]entry) {
	for size, c := range luminanceSizes {
		enter(table[:], luminanceWidth, c, size, 0)
	}
	return
}

func newChrominanceLookup() (table [1 << chrominanceWidth]entry) {
	for size, c := range chrominanceSizes {
		enter(table[:], chrominanceWidth, c, size, 0)
	}
	return
}

func newCoefficientLookup() (tables [2]coefficientTable) {
	for i := range tables {
		codewords, end := &coefficientsZero, endOfBlockZero
		if i == 1 {
			codewords, end = &coefficientsOne, endOfBlockOne
		}
		// single leads from any 16 bits to the first code in them.
		single := make([]entry, 1<<coefficientWidth)
		for run, levels := range codewords {
			for _, c := range levels {
				enter(single, coefficientWidth, c, 1, entry(run+1)) // The suffix is the sign.
			}
		}
		enter(single, coefficientWidth, end, 0, coefficientEnd>>entrySizeBits)
		enter(single, coefficientWidth, escape, escapedBits, coefficientEscape>>entrySizeBits)
		copy(tables[i].long[:], single)
		for window := range tables[i].short {
			tables[i].short[window] = combine(single, window)
		}
	}
	return
}

// combine returns the entry of coefficientTable.short for a window: the sum of
// the entries of single for the codes that lie in it completely. Escape stays
// alone because what follows it is not in the window.
func combine(single []entry, window int) (sum entry) {
	for sum&coefficientEnd == 0 {
		e := single[window<<(coefficientWidth-shortWidth+sum.size())&(1<<coefficientWidth-1)]
		if sum == 0 && e&coefficientEscape != 0 {
			sum = e
			return
		}
		if e == 0 || sum.size()+e.size() > shortWidth {
			return
		}
		sum += e
	}
	return
}

// find returns the entry for the codes at the start of window, which holds the
// upcoming bits left-aligned. It is 0 if they begin with no code.
func (t *coefficientTable) find(window uint64) (e entry) {
	e = t.short[window>>(64-shortWidth)]
	if e == 0 && window>>(64-longZeros) == 0 {
		e = t.long[window>>(64-coefficientWidth)]
	}
	return
}
