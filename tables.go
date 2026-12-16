package m2vsyntax

// The tables of this file are the variable length codes of annex B of
// ISO/IEC 13818-2 (ITU-T Rec. H.262).

// codeword is a variable length code: the lowest bits bits of code.
type codeword struct {
	code uint16
	bits uint8
}

// addressIncrements is table B.1, the codes of macroblock_address_increment.
// The index is the value; 0 does not exist.
var addressIncrements = [34]codeword{
	1: {0x1, 1}, 2: {0x3, 3}, 3: {0x2, 3}, 4: {0x3, 4}, 5: {0x2, 4}, 6: {0x3, 5}, 7: {0x2, 5},
	8: {0x7, 7}, 9: {0x6, 7}, 10: {0xB, 8}, 11: {0xA, 8}, 12: {0x9, 8}, 13: {0x8, 8}, 14: {0x7, 8},
	15: {0x6, 8}, 16: {0x17, 10}, 17: {0x16, 10}, 18: {0x15, 10}, 19: {0x14, 10}, 20: {0x13, 10},
	21: {0x12, 10}, 22: {0x23, 11}, 23: {0x22, 11}, 24: {0x21, 11}, 25: {0x20, 11}, 26: {0x1F, 11},
	27: {0x1E, 11}, 28: {0x1D, 11}, 29: {0x1C, 11}, 30: {0x1B, 11}, 31: {0x1A, 11}, 32: {0x19, 11},
	33: {0x18, 11},
}

// addressEscape is macroblock_escape of table B.1.
var addressEscape = codeword{0x8, 11}

// The flags a macroblock_type stands for.
const (
	macroblockQuant = 1 << iota
	macroblockForward
	macroblockBackward
	macroblockPattern
	macroblockIntra
)

// macroblockTypes are the tables B.2, B.3 and B.4, the codes of
// macroblock_type for I, P and B pictures. The first index is
// picture_coding_type, the second one a combination of flags.
var macroblockTypes = [PictureB + 1][1 << 5]codeword{
	PictureI: {
		macroblockIntra:                   {0x1, 1},
		macroblockIntra | macroblockQuant: {0x1, 2},
	},
	PictureP: {
		macroblockForward | macroblockPattern: {0x1, 1},
		macroblockPattern:                     {0x1, 2},
		macroblockForward:                     {0x1, 3},
		macroblockIntra:                       {0x3, 5},
		macroblockQuant | macroblockForward | macroblockPattern: {0x2, 5},
		macroblockQuant | macroblockPattern:                     {0x1, 5},
		macroblockQuant | macroblockIntra:                       {0x1, 6},
	},
	PictureB: {
		macroblockForward | macroblockBackward:                     {0x2, 2},
		macroblockForward | macroblockBackward | macroblockPattern: {0x3, 2},
		macroblockBackward:                     {0x2, 3},
		macroblockBackward | macroblockPattern: {0x3, 3},
		macroblockForward:                      {0x2, 4},
		macroblockForward | macroblockPattern:  {0x3, 4},
		macroblockIntra:                        {0x3, 5},
		macroblockQuant | macroblockForward | macroblockBackward | macroblockPattern: {0x2, 5},
		macroblockQuant | macroblockForward | macroblockPattern:                      {0x3, 6},
		macroblockQuant | macroblockBackward | macroblockPattern:                     {0x2, 6},
		macroblockQuant | macroblockIntra:                                            {0x1, 6},
	},
}

// codedBlockPatterns is table B.9, the codes of coded_block_pattern. The
// index is cbp. The pattern 0 does not occur in the 4:2:0 format.
var codedBlockPatterns = [64]codeword{
	{0x1, 9}, {0xB, 5}, {0x9, 5}, {0xD, 6}, {0xD, 4}, {0x17, 7}, {0x13, 7}, {0x1F, 8},
	{0xC, 4}, {0x16, 7}, {0x12, 7}, {0x1E, 8}, {0x13, 5}, {0x1B, 8}, {0x17, 8}, {0x13, 8},
	{0xB, 4}, {0x15, 7}, {0x11, 7}, {0x1D, 8}, {0x11, 5}, {0x19, 8}, {0x15, 8}, {0x11, 8},
	{0xF, 6}, {0xF, 8}, {0xD, 8}, {0x3, 9}, {0xF, 5}, {0xB, 8}, {0x7, 8}, {0x7, 9},
	{0xA, 4}, {0x14, 7}, {0x10, 7}, {0x1C, 8}, {0xE, 6}, {0xE, 8}, {0xC, 8}, {0x2, 9},
	{0x10, 5}, {0x18, 8}, {0x14, 8}, {0x10, 8}, {0xE, 5}, {0xA, 8}, {0x6, 8}, {0x6, 9},
	{0x12, 5}, {0x1A, 8}, {0x16, 8}, {0x12, 8}, {0xD, 5}, {0x9, 8}, {0x5, 8}, {0x5, 9},
	{0xC, 5}, {0x8, 8}, {0x4, 8}, {0x4, 9}, {0x7, 3}, {0xA, 5}, {0x8, 5}, {0xC, 6},
}

// motionCodes is table B.10, the codes of motion_code, without the sign bits
// that follow every magnitude but 0. The index is the magnitude.
var motionCodes = [maxMotionCode + 1]codeword{
	{0x1, 1}, {0x1, 2}, {0x1, 3}, {0x1, 4}, {0x3, 6}, {0x5, 7}, {0x4, 7}, {0x3, 7}, {0xB, 9},
	{0xA, 9}, {0x9, 9}, {0x11, 10}, {0x10, 10}, {0xF, 10}, {0xE, 10}, {0xD, 10}, {0xC, 10},
}

// luminanceSizes is table B.12, the codes of dct_dc_size_luminance. The index
// is the size.
var luminanceSizes = [12]codeword{
	{0x4, 3}, {0x0, 2}, {0x1, 2}, {0x5, 3}, {0x6, 3}, {0xE, 4},
	{0x1E, 5}, {0x3E, 6}, {0x7E, 7}, {0xFE, 8}, {0x1FE, 9}, {0x1FF, 9},
}

// chrominanceSizes is table B.13, the codes of dct_dc_size_chrominance. The
// index is the size.
var chrominanceSizes = [12]codeword{
	{0x0, 2}, {0x1, 2}, {0x2, 2}, {0x6, 3}, {0xE, 4}, {0x1E, 5},
	{0x3E, 6}, {0x7E, 7}, {0xFE, 8}, {0x1FE, 9}, {0x3FE, 10}, {0x3FF, 10},
}

// The codes of the tables B.14 and B.15 that are no run and level.
var (
	// escape is Escape, which both tables share.
	escape = codeword{0x1, 6}
	// endOfBlockZero and endOfBlockOne are End of Block of the tables zero and one.
	endOfBlockZero = codeword{0x2, 2}
	endOfBlockOne  = codeword{0x6, 4}
)

// coefficientsZero is table B.14, DCT coefficients table zero, without the
// sign bits. The first index is the run, the second one the level minus 1. The
// code of run 0 and level 1 is the one for all coefficients but the first one
// of a non-intra block, where it is 1 instead of 11.
var coefficientsZero = [32][]codeword{
	0: {
		{0x3, 2}, {0x4, 4}, {0x5, 5}, {0x6, 7}, {0x26, 8}, {0x21, 8}, {0xA, 10}, {0x1D, 12},
		{0x18, 12}, {0x13, 12}, {0x10, 12}, {0x1A, 13}, {0x19, 13}, {0x18, 13}, {0x17, 13}, {0x1F, 14},
		{0x1E, 14}, {0x1D, 14}, {0x1C, 14}, {0x1B, 14}, {0x1A, 14}, {0x19, 14}, {0x18, 14}, {0x17, 14},
		{0x16, 14}, {0x15, 14}, {0x14, 14}, {0x13, 14}, {0x12, 14}, {0x11, 14}, {0x10, 14}, {0x18, 15},
		{0x17, 15}, {0x16, 15}, {0x15, 15}, {0x14, 15}, {0x13, 15}, {0x12, 15}, {0x11, 15}, {0x10, 15},
	},
	1: {
		{0x3, 3}, {0x6, 6}, {0x25, 8}, {0xC, 10}, {0x1B, 12}, {0x16, 13}, {0x15, 13}, {0x1F, 15},
		{0x1E, 15}, {0x1D, 15}, {0x1C, 15}, {0x1B, 15}, {0x1A, 15}, {0x19, 15}, {0x13, 16}, {0x12, 16},
		{0x11, 16}, {0x10, 16},
	},
	2:  {{0x5, 4}, {0x4, 7}, {0xB, 10}, {0x14, 12}, {0x14, 13}},
	3:  {{0x7, 5}, {0x24, 8}, {0x1C, 12}, {0x13, 13}},
	4:  {{0x6, 5}, {0xF, 10}, {0x12, 12}},
	5:  {{0x7, 6}, {0x9, 10}, {0x12, 13}},
	6:  {{0x5, 6}, {0x1E, 12}, {0x14, 16}},
	7:  {{0x4, 6}, {0x15, 12}},
	8:  {{0x7, 7}, {0x11, 12}},
	9:  {{0x5, 7}, {0x11, 13}},
	10: {{0x27, 8}, {0x10, 13}},
	11: {{0x23, 8}, {0x1A, 16}},
	12: {{0x22, 8}, {0x19, 16}},
	13: {{0x20, 8}, {0x18, 16}},
	14: {{0xE, 10}, {0x17, 16}},
	15: {{0xD, 10}, {0x16, 16}},
	16: {{0x8, 10}, {0x15, 16}},
	17: {{0x1F, 12}},
	18: {{0x1A, 12}},
	19: {{0x19, 12}},
	20: {{0x17, 12}},
	21: {{0x16, 12}},
	22: {{0x1F, 13}},
	23: {{0x1E, 13}},
	24: {{0x1D, 13}},
	25: {{0x1C, 13}},
	26: {{0x1B, 13}},
	27: {{0x1F, 16}},
	28: {{0x1E, 16}},
	29: {{0x1D, 16}},
	30: {{0x1C, 16}},
	31: {{0x1B, 16}},
}

// coefficientsOne is table B.15, DCT coefficients table one, laid out like
// coefficientsZero. Intra blocks use it if intra_vlc_format is set.
var coefficientsOne = [32][]codeword{
	0: {
		{0x2, 2}, {0x6, 3}, {0x7, 4}, {0x1C, 5}, {0x1D, 5}, {0x5, 6}, {0x4, 6}, {0x7B, 7},
		{0x7C, 7}, {0x23, 8}, {0x22, 8}, {0xFA, 8}, {0xFB, 8}, {0xFE, 8}, {0xFF, 8}, {0x1F, 14},
		{0x1E, 14}, {0x1D, 14}, {0x1C, 14}, {0x1B, 14}, {0x1A, 14}, {0x19, 14}, {0x18, 14}, {0x17, 14},
		{0x16, 14}, {0x15, 14}, {0x14, 14}, {0x13, 14}, {0x12, 14}, {0x11, 14}, {0x10, 14}, {0x18, 15},
		{0x17, 15}, {0x16, 15}, {0x15, 15}, {0x14, 15}, {0x13, 15}, {0x12, 15}, {0x11, 15}, {0x10, 15},
	},
	1: {
		{0x2, 3}, {0x6, 5}, {0x79, 7}, {0x27, 8}, {0x20, 8}, {0x16, 13}, {0x15, 13}, {0x1F, 15},
		{0x1E, 15}, {0x1D, 15}, {0x1C, 15}, {0x1B, 15}, {0x1A, 15}, {0x19, 15}, {0x13, 16}, {0x12, 16},
		{0x11, 16}, {0x10, 16},
	},
	2:  {{0x5, 5}, {0x7, 7}, {0xFC, 8}, {0xC, 10}, {0x14, 13}},
	3:  {{0x7, 5}, {0x26, 8}, {0x1C, 12}, {0x13, 13}},
	4:  {{0x6, 6}, {0xFD, 8}, {0x12, 12}},
	5:  {{0x7, 6}, {0x4, 9}, {0x12, 13}},
	6:  {{0x6, 7}, {0x1E, 12}, {0x14, 16}},
	7:  {{0x4, 7}, {0x15, 12}},
	8:  {{0x5, 7}, {0x11, 12}},
	9:  {{0x78, 7}, {0x11, 13}},
	10: {{0x7A, 7}, {0x10, 13}},
	11: {{0x21, 8}, {0x1A, 16}},
	12: {{0x25, 8}, {0x19, 16}},
	13: {{0x24, 8}, {0x18, 16}},
	14: {{0x5, 9}, {0x17, 16}},
	15: {{0x7, 9}, {0x16, 16}},
	16: {{0xD, 10}, {0x15, 16}},
	17: {{0x1F, 12}},
	18: {{0x1A, 12}},
	19: {{0x19, 12}},
	20: {{0x17, 12}},
	21: {{0x16, 12}},
	22: {{0x1F, 13}},
	23: {{0x1E, 13}},
	24: {{0x1D, 13}},
	25: {{0x1C, 13}},
	26: {{0x1B, 13}},
	27: {{0x1F, 16}},
	28: {{0x1E, 16}},
	29: {{0x1D, 16}},
	30: {{0x1C, 16}},
	31: {{0x1B, 16}},
}
