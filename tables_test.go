package m2vsyntax_test

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aethiopicuschan/m2vsyntax"
)

func TestTablesArePrefixCodes(t *testing.T) {
	t.Parallel()

	testcases := map[string]struct {
		codes int
		// unused is the part of all bit patterns that are no code, in units of
		// 2^-16. It follows from the codes the standard leaves out.
		unused int
	}{
		"B.1":  {codes: 34, unused: 23 << 5},
		"B.2":  {codes: 2, unused: 1 << 14},
		"B.3":  {codes: 7, unused: 1 << 10},
		"B.4":  {codes: 11, unused: 1 << 10},
		"B.9":  {codes: 64, unused: 1 << 7},
		"B.10": {codes: 17, unused: 24 << 5},
		"B.12": {codes: 12},
		"B.13": {codes: 12},
		"B.14": {codes: 113, unused: 16},
		"B.15": {codes: 113, unused: 16 + 6<<4 + 4<<3},
	}
	tables := m2vsyntax.Tables()
	assert.Len(t, tables, len(testcases))
	for _, table := range tables {
		t.Run(table.Name, func(t *testing.T) {
			t.Parallel()

			want := testcases[table.Name]
			assert.Len(t, table.Codewords, want.codes)
			sum := 0
			for value, c := range table.Codewords {
				assert.Positive(t, c.Bits)
				assert.LessOrEqual(t, c.Bits, 16)
				assert.Zero(t, c.Code>>c.Bits, "code of %d does not fit its length", value)
				sum += 1 << (16 - c.Bits)
				for other, longer := range table.Codewords {
					if other != value && c.Bits <= longer.Bits {
						assert.NotEqual(t, c.Code, longer.Code>>(longer.Bits-c.Bits), "code of %d is a prefix of that of %d", value, other)
					}
				}
			}
			assert.Equal(t, 1<<16-want.unused, sum, "Kraft sum")
		})
	}
}

// wantFound returns what Table.Find should yield for a value whose code is
// followed by the given bits.
func wantFound(table string, value int, c m2vsyntax.Codeword, sign bool) (found int, size int) {
	found, size = value, c.Bits
	switch table {
	case "B.10":
		found = 16 + value
		if value != 0 {
			size++
			if sign {
				found = 16 - value
			}
		}
	case "B.12", "B.13":
		found, size = 0, c.Bits+value
	case "B.14", "B.15":
		switch value {
		case m2vsyntax.EndOfBlock:
			found = m2vsyntax.CoefficientEnd
		case m2vsyntax.CoefficientEscape:
			found, size = m2vsyntax.CoefficientEscapeFlag, c.Bits+18
		default:
			found, size = value>>8+1, c.Bits+1
		}
	}
	return
}

func TestCodesRoundTrip(t *testing.T) {
	t.Parallel()

	for _, table := range m2vsyntax.Tables() {
		t.Run(table.Name, func(t *testing.T) {
			t.Parallel()

			for value, c := range table.Codewords {
				for _, sign := range []bool{false, true} {
					// Zeros behind the code and its sign are no code, so that
					// only this one is found where several could be.
					window := uint64(c.Code) << (64 - c.Bits)
					if sign {
						window |= 1 << (63 - c.Bits)
					}
					wantValue, wantSize := wantFound(table.Name, value, c, sign)
					found, size := table.Find(window)
					assert.Equal(t, wantValue, found, "value %d", value)
					assert.Equal(t, wantSize, size, "value %d", value)
				}
			}
		})
	}
}

// TestCoefficientPairs checks that looking up several codes at once yields
// the same as one after the other.
func TestCoefficientPairs(t *testing.T) {
	t.Parallel()

	for _, table := range m2vsyntax.Tables() {
		if table.Name != "B.14" && table.Name != "B.15" {
			continue
		}
		t.Run(table.Name, func(t *testing.T) {
			t.Parallel()

			single := func(window uint64) (value int, size int) {
				for v, c := range table.Codewords {
					if window>>(64-c.Bits) == uint64(c.Code) {
						value, size = wantFound(table.Name, v, c, false)
						return
					}
				}
				return
			}
			for prefix := range uint64(1 << 16) {
				window := prefix << 48
				value, size := table.Find(window)
				wantValue, wantSize := single(window)
				for wantSize < size && wantValue&m2vsyntax.CoefficientEnd == 0 {
					v, n := single(window << wantSize)
					wantValue += v
					wantSize += n
				}
				if value != wantValue || size != wantSize {
					t.Errorf("%016b: found %d with %d bits, not %d with %d bits", prefix, value, size, wantValue, wantSize)
				}
			}
		})
	}
}

// TestPatternsWithoutCode checks that every pattern of bits that begins with
// no code is recognized as such.
func TestPatternsWithoutCode(t *testing.T) {
	t.Parallel()

	for _, table := range m2vsyntax.Tables() {
		t.Run(table.Name, func(t *testing.T) {
			t.Parallel()

			for prefix := range 1 << 16 {
				known := false
				for _, c := range table.Codewords {
					known = known || prefix>>(16-c.Bits) == c.Code
				}
				_, size := table.Find(uint64(prefix) << 48)
				if known != (size > 0) {
					t.Errorf("%016b: known %t, but %d bits", prefix, known, size)
				}
			}
		})
	}
}

// TestTableDigest pins the tables. The digest was taken after every code had
// been compared with the text of the standard and with other implementations
// (see "Tables" in README.md), so a change of it means that the comparison has
// to be repeated.
func TestTableDigest(t *testing.T) {
	t.Parallel()

	h := sha256.New()
	for _, table := range m2vsyntax.Tables() {
		for _, value := range slices.Sorted(maps.Keys(table.Codewords)) {
			c := table.Codewords[value]
			_, _ = fmt.Fprintf(h, "%s %d %d %x\n", table.Name, value, c.Bits, c.Code)
		}
	}
	assert.Equal(t, "6dfa46922189367c742ed1b28c74609cf1729da79d273bb6cb74f82337f93855", hex.EncodeToString(h.Sum(nil)))
}
