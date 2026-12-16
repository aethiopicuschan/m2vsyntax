package m2vsyntax_test

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aethiopicuschan/m2vsyntax"
)

// BenchmarkParse parses rows of 1440 pixels. An operation is 64 slices, so
// that the processor cannot learn the branches of a single one.
func BenchmarkParse(b *testing.B) {
	for codingType := m2vsyntax.PictureI; codingType <= m2vsyntax.PictureB; codingType++ {
		b.Run(codingType.String(), func(b *testing.B) {
			g := &generator{Rand: rand.New(rand.NewPCG(1, 9)), picture: broadcastPicture(codingType), plain: true}
			var slices [][]byte
			size := 0
			for range 64 {
				data := g.slice(0, g.picture.MBWidth-1).data
				slices = append(slices, data)
				size += len(data)
			}
			var s m2vsyntax.Slice
			assert.NoError(b, s.Parse(slices[0], g.picture))
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				for _, data := range slices {
					if err := s.Parse(data, g.picture); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}
