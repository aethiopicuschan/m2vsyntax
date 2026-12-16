package m2vsyntax

// Codeword is a code of one of the tables, the lowest Bits bits of Code.
type Codeword struct {
	Code int
	Bits int
}

// export converts a codeword.
func export(c codeword) (e Codeword) {
	e = Codeword{Code: int(c.code), Bits: int(c.bits)}
	return
}

// The flags of macroblock_type.
const (
	MacroblockQuant    = macroblockQuant
	MacroblockForward  = macroblockForward
	MacroblockBackward = macroblockBackward
	MacroblockPattern  = macroblockPattern
	MacroblockIntra    = macroblockIntra
)

// Values in the tables that Codewords returns which stand for no number.
const (
	// AddressEscape is the value of macroblock_escape.
	AddressEscape = escapeIncrement
	// EndOfBlock is the value of End of Block.
	EndOfBlock = -1
	// CoefficientEscape is the value of Escape.
	CoefficientEscape = -2
)

// Coefficient returns the value that stands for a run and a level in the
// tables of the DCT coefficients.
func Coefficient(run int, level int) (value int) {
	value = run<<8 | level
	return
}

// Table is a table of annex B.
type Table struct {
	// Name is the number of the table in the standard.
	Name string
	// Codewords holds the codes by their values. Those of motion_code and of
	// the DCT coefficients do not include the sign bit.
	Codewords map[int]Codeword
	// Find looks up the code at the start of window, which holds the bits
	// left-aligned. value is what the parser makes of it, and size the number
	// of bits it consumes: sign bits and the fields behind Escape and
	// dct_dc_size are included.
	Find func(window uint64) (value int, size int)
}

// Tables returns all tables.
func Tables() (tables []Table) {
	add := func(name string, find func(window uint64) (e entry)) (codewords map[int]Codeword) {
		codewords = map[int]Codeword{}
		tables = append(tables, Table{Name: name, Codewords: codewords, Find: func(window uint64) (value int, size int) {
			e := find(window)
			value, size = e.value(), e.size()
			return
		}})
		return
	}
	enter := func(codewords map[int]Codeword, list []codeword) {
		for value, c := range list {
			if c.bits > 0 {
				codewords[value] = export(c)
			}
		}
	}
	address := add("B.1", func(window uint64) (e entry) { return addressLookup[window>>(64-addressWidth)] })
	enter(address, addressIncrements[:])
	address[AddressEscape] = export(addressEscape)
	for i, name := range []string{"B.2", "B.3", "B.4"} {
		codingType := PictureI + PictureCodingType(i)
		enter(add(name, func(window uint64) (e entry) { return typeLookup[codingType][window>>(64-typeWidth)] }), macroblockTypes[codingType][:])
	}
	enter(add("B.9", func(window uint64) (e entry) { return patternLookup[window>>(64-patternWidth)] }), codedBlockPatterns[:])
	enter(add("B.10", func(window uint64) (e entry) { return motionLookup[window>>(64-motionWidth)] }), motionCodes[:])
	enter(add("B.12", func(window uint64) (e entry) { return luminanceLookup[window>>(64-luminanceWidth)] }), luminanceSizes[:])
	enter(add("B.13", func(window uint64) (e entry) { return chrominanceLookup[window>>(64-chrominanceWidth)] }), chrominanceSizes[:])
	for i, name := range []string{"B.14", "B.15"} {
		codewords := add(name, coefficientLookup[i].find)
		list, end := &coefficientsZero, endOfBlockZero
		if i == 1 {
			list, end = &coefficientsOne, endOfBlockOne
		}
		for run, levels := range list {
			for j, c := range levels {
				codewords[Coefficient(run, j+1)] = export(c)
			}
		}
		codewords[EndOfBlock] = export(end)
		codewords[CoefficientEscape] = export(escape)
	}
	return
}

// CoefficientEnd and CoefficientEscapeFlag are the values that Table.Find
// returns for End of Block and Escape.
const (
	CoefficientEnd        = int(coefficientEnd >> entrySizeBits)
	CoefficientEscapeFlag = int(coefficientEscape >> entrySizeBits)
)

// MaxMBWidth exposes maxMBWidth.
const MaxMBWidth = maxMBWidth
