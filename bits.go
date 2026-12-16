package m2vsyntax

import (
	"encoding/binary"
	"math/bits"
)

// bitReader reads bit fields, most significant bit first. Reading past the
// end is harmless: it yields zero bits and moves pos behind the end. The
// parser can therefore check for the end of the data where it is convenient,
// as long as every loop is bounded.
type bitReader struct {
	data []byte
	pos  int
}

// peek returns the bits from the current position on, left-aligned. At least
// 57 bits are valid; bits past the end of the data are zero.
func (r *bitReader) peek() (window uint64) {
	i := r.pos >> 3
	if i+8 <= len(r.data) {
		window = binary.BigEndian.Uint64(r.data[i:]) << (r.pos & 7)
		return
	}
	window = r.peekTail()
	return
}

// peekTail is peek for the last bytes of the data.
func (r *bitReader) peekTail() (window uint64) {
	i := r.pos >> 3
	for n := 56; i < len(r.data) && n >= 0; n -= 8 {
		window |= uint64(r.data[i]) << n
		i++
	}
	window <<= r.pos & 7
	return
}

// read returns the next n bits, 1 <= n <= 32.
func (r *bitReader) read(n int) (v int) {
	v = int(r.peek() >> (64 - n))
	r.pos += n
	return
}

// flag returns the next bit.
func (r *bitReader) flag() (set bool) {
	set = r.read(1) != 0
	return
}

// size returns the number of bits of the data.
func (r *bitReader) size() (n int) {
	n = len(r.data) * 8
	return
}

// contentBits returns the position behind the last bit of data that is set.
func contentBits(data []byte) (n int) {
	for i := len(data); i > 0; i-- {
		if b := data[i-1]; b != 0 {
			n = i*8 - bits.TrailingZeros8(b)
			return
		}
	}
	return
}
