package m2vsyntax_test

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aethiopicuschan/m2vsyntax"
)

// The tests in this file compare the parser and the writer of the tests with
// ffmpeg, which is run as a program and is not needed otherwise.
//
// A macroblock without coefficients looks exactly like its prediction. So if
// the prediction made from the result of the parser and the reference
// pictures that ffmpeg decoded equals what ffmpeg decoded for the macroblock,
// then the vectors, their units, the selected fields, the directions and the
// type of the prediction are right. Wrong predictors would also spoil the
// vectors of the macroblocks that follow.

// ffmpeg runs ffmpeg and returns what it writes to its standard output and
// the errors it reports. It skips the test if there is no ffmpeg.
func ffmpeg(t *testing.T, input []byte, args ...string) (output []byte, messages string) {
	t.Helper()
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	command := exec.Command(path, append([]string{"-nostdin", "-hide_banner", "-v", "error"}, args...)...)
	command.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err = command.Run(); err != nil {
		t.Fatalf("ffmpeg: %v: %s", err, stderr.String())
	}
	output, messages = stdout.Bytes(), stderr.String()
	return
}

// codedPicture is a picture of a stream in coding order.
type codedPicture struct {
	m2vsyntax.Picture
	topFieldFirst bool
	// slices holds the data behind the start codes, and rows their rows.
	slices [][]byte
	rows   []int
	// luma is the picture as ffmpeg decoded it.
	luma []byte
}

// bits returns n bits of data from position pos on.
func bits(data []byte, pos int, n int) (v int) {
	for i := pos; i < pos+n; i++ {
		v = v<<1 | int(data[i>>3]>>(7-i&7)&1)
	}
	return
}

// splitStream splits a stream into its pictures and returns the size of a
// picture in macroblocks.
func splitStream(stream []byte) (pictures []*codedPicture, width int, height int) {
	chroma := m2vsyntax.ChromaFormat(0)
	for _, part := range bytes.Split(stream, []byte{0, 0, 1})[1:] {
		code, data := part[0], part[1:]
		switch {
		case code == 0xB3:
			width, height = (bits(data, 0, 12)+15)/16, (bits(data, 12, 12)+15)/16
		case code == 0xB5 && bits(data, 0, 4) == 1:
			chroma = m2vsyntax.ChromaFormat(bits(data, 13, 2))
			if bits(data, 12, 1) == 0 { // progressive_sequence
				height = (height + 1) / 2 * 2
			}
		case code == 0x00:
			pictures = append(pictures, &codedPicture{
				CodingType:   m2vsyntax.PictureCodingType(bits(data, 10, 3)),
				ChromaFormat: chroma,
				MBWidth:      width,
			})
		case code == 0xB5 && bits(data, 0, 4) == 8:
			p := pictures[len(pictures)-1]
			for i := range 4 {
				p.FCode[i>>1][i&1] = uint8(bits(data, 4+4*i, 4))
			}
			p.Structure = m2vsyntax.PictureStructure(bits(data, 22, 2))
			p.topFieldFirst = bits(data, 24, 1) != 0
			p.FramePredFrameDCT = bits(data, 25, 1) != 0
			p.ConcealmentMotionVectors = bits(data, 26, 1) != 0
			p.IntraVLCFormat = bits(data, 28, 1) != 0
		case code >= 0x01 && code <= 0xAF:
			p := pictures[len(pictures)-1]
			p.slices = append(p.slices, data)
			p.rows = append(p.rows, int(code)-1)
		}
	}
	return
}

// decodeStream splits a stream and has ffmpeg decode it.
func decodeStream(t *testing.T, stream []byte) (pictures []*codedPicture, width int, height int) {
	t.Helper()
	pictures, width, height = splitStream(stream)
	raw, messages := ffmpeg(t, stream, "-flags", "bitexact", "-f", "mpegvideo", "-i", "pipe:0",
		"-fps_mode", "passthrough", "-pix_fmt", "yuv420p", "-f", "rawvideo", "pipe:1")
	assert.Empty(t, messages)
	size := width * height * 256
	if !assert.Len(t, raw, len(pictures)*size*3/2) {
		t.FailNow()
	}
	// The output is in display order: every I and P picture moves behind the
	// B pictures that follow it.
	var waiting *codedPicture
	show := func(p *codedPicture) {
		p.luma, raw = raw[:size], raw[size*3/2:]
	}
	for _, p := range pictures {
		if p.CodingType == m2vsyntax.PictureB {
			show(p)
			continue
		}
		if waiting != nil {
			show(waiting)
		}
		waiting = p
	}
	show(waiting)
	return
}

// samples are the samples a vector may refer to: a frame or one of its fields.
type samples struct {
	luma         []byte
	width, lines int
	// first and step select the lines.
	first, step int
}

// at returns the sample at the given position in half samples (7.6.4).
func (s samples) at(x int, y int) (v int) {
	sample := func(x int, y int) (v int) {
		// Vectors that leave the picture are not allowed, but ffmpeg's encoder
		// makes some use of the padding of its pictures.
		x, y = min(max(x, 0), s.width-1), min(max(y, 0), s.lines-1)
		v = int(s.luma[(s.first+y*s.step)*s.width+x])
		return
	}
	x0, y0, x1, y1 := x>>1, y>>1, (x+1)>>1, (y+1)>>1
	switch {
	case x0 == x1 && y0 == y1:
		v = sample(x0, y0)
	case x0 == x1 || y0 == y1:
		v = (sample(x0, y0) + sample(x1, y1) + 1) / 2
	default:
		v = (sample(x0, y0) + sample(x1, y0) + sample(x0, y1) + sample(x1, y1) + 2) / 4
	}
	return
}

// halved returns v/2, rounded to the nearest integer and away from zero (the
// operator // of the standard).
func halved(v int) (h int) {
	h = (v + 1) / 2
	if v < 0 {
		h = (v - 1) / 2
	}
	return
}

// predict returns the luminance of the prediction of a macroblock (7.6.3.6
// to 7.6.7). references are the luminances of the reference pictures.
func predict(mb m2vsyntax.Macroblock, row int, references [2][]byte, width int, height int, topFieldFirst bool) (block [256]byte) {
	frame := func(s int) (f samples) {
		f = samples{luma: references[s], width: width * 16, lines: height * 16, step: 1}
		return
	}
	field := func(s int, parity int) (f samples) {
		f = samples{luma: references[s], width: width * 16, lines: height * 8, first: parity, step: 2}
		return
	}
	for i := range block {
		x, y := mb.Column*32+i%16*2, row*16+i/16
		parity, fieldY := y&1, y>>1*2
		var values []int
		for s, used := range []bool{mb.MotionForward, mb.MotionBackward} {
			if !used {
				continue
			}
			switch mb.Prediction {
			case m2vsyntax.FramePrediction:
				v := mb.Vectors[0][s]
				values = append(values, frame(s).at(x+int(v.X), y*2+int(v.Y)))
			case m2vsyntax.FieldPrediction:
				v := mb.Vectors[parity][s]
				values = append(values, field(s, int(mb.FieldSelect[parity][s])).at(x+int(v.X), fieldY+int(v.Y)))
			case m2vsyntax.DualPrime:
				v := mb.Vectors[0][s]
				values = append(values, field(s, parity).at(x+int(v.X), fieldY+int(v.Y)))
				// The field distance is 1 if the opposite field of the
				// reference is the one right before this field, and 3 otherwise.
				distance, shift := 1, -1
				if topFieldFirst == (parity == 1) {
					distance = 3
				}
				if parity == 1 {
					shift = 1
				}
				values = append(values, field(s, 1-parity).at(
					x+halved(int(v.X)*distance)+int(mb.DMVector[0]),
					fieldY+halved(int(v.Y)*distance)+shift+int(mb.DMVector[1])))
			}
		}
		if len(values) == 2 {
			values[0] = (values[0] + values[1] + 1) / 2
		}
		block[i] = byte(values[0])
	}
	return
}

// comparePredictions parses all slices of a decoded stream and compares every
// macroblock without coefficients with its prediction. It returns the number
// of those that were equal by what is special about them.
func comparePredictions(t *testing.T, pictures []*codedPicture, width int, height int) (equal map[string]int) {
	t.Helper()
	equal = map[string]int{}
	var references [2][]byte
	var s m2vsyntax.Slice
	for i, p := range pictures {
		if p.CodingType != m2vsyntax.PictureB {
			references = [2][]byte{references[1], p.luma}
		}
		// The second to last reference picture is the forward one of a B
		// picture as well as that of a P picture.
		for j, data := range p.slices {
			if !assert.NoError(t, s.Parse(data, p.Picture), "picture %d, row %d", i, p.rows[j]) {
				continue
			}
			for k, mb := range s.Macroblocks {
				if mb.Intra {
					continue
				}
				kind := fmt.Sprintf("%v %v", p.CodingType, mb.Prediction)
				if mb.Skipped {
					kind += " skipped behind " + s.Macroblocks[k-1].Prediction.String()
					if s.Macroblocks[k-1].Skipped {
						kind = fmt.Sprintf("%v %v skipped behind skipped", p.CodingType, mb.Prediction)
					}
				}
				if mb.Coded {
					continue
				}
				want := predict(mb, p.rows[j], references, width, height, p.topFieldFirst)
				for y := range 16 {
					offset := ((p.rows[j]*16+y)*width + mb.Column) * 16
					if !bytes.Equal(want[y*16:y*16+16], p.luma[offset:offset+16]) {
						t.Errorf("picture %d, row %d, line %d: %s differs: %+v", i, p.rows[j], y, kind, mb)
						return
					}
				}
				equal[kind]++
			}
		}
	}
	return
}

func TestVectorsWithFFmpegEncoder(t *testing.T) {
	t.Parallel()

	const (
		progressive = "testsrc2=s=352x288:r=25:d=1.2,scroll=h=0.011:v=0.017"
		interlaced  = "testsrc2=s=352x288:r=50:d=1.2,scroll=h=0.011:v=0.0085,interlace=lowpass=0"
	)
	testcases := []struct {
		name   string
		source string
		args   []string
		kinds  []string
	}{
		{name: "progressive", source: progressive, args: []string{"-bf", "0"},
			kinds: []string{"P frame", "P frame skipped behind frame"}},
		{name: "progressive with B pictures", source: progressive, args: []string{"-bf", "2"},
			kinds: []string{"P frame", "B frame", "B frame skipped behind frame"}},
		{name: "interlaced", source: interlaced, args: []string{"-flags", "+ildct+ilme", "-bf", "0"},
			kinds: []string{"P frame", "P field", "P frame skipped behind field"}},
		{name: "interlaced with B pictures", source: interlaced, args: []string{"-flags", "+ildct+ilme", "-bf", "2"},
			kinds: []string{"P field", "B field", "B frame", "B frame skipped behind field"}},
		{name: "interlaced with intra_vlc_format", source: interlaced, args: []string{"-flags", "+ildct+ilme", "-bf", "2", "-intra_vlc", "1", "-b:v", "8M"},
			kinds: []string{"B field", "B frame"}},
	}
	for _, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			args := append([]string{"-f", "lavfi", "-i", tc.source, "-c:v", "mpeg2video", "-b:v", "1500k"}, tc.args...)
			stream, messages := ffmpeg(t, nil, append(args, "-f", "mpeg2video", "pipe:1")...)
			assert.Empty(t, messages)
			pictures, width, height := decodeStream(t, stream)
			assert.Len(t, pictures, 30)
			equal := comparePredictions(t, pictures, width, height)
			t.Log(equal)
			for _, kind := range tc.kinds {
				assert.Positive(t, equal[kind], kind)
			}
		})
	}
}

// streamWriter writes a stream of pictures with random slices.
type streamWriter struct {
	bitWriter
	width, height int
}

// start writes a start code at the next byte boundary.
func (w *streamWriter) start(code int) {
	w.write(0, -w.bits&7)
	w.write(1, 24)
	w.write(code, 8)
}

// sequence writes sequence_header and sequence_extension.
func (w *streamWriter) sequence() {
	w.start(0xB3)
	w.write(w.width*16, 12)
	w.write(w.height*16, 12)
	w.write(1, 4)       // aspect_ratio_information
	w.write(3, 4)       // frame_rate_code
	w.write(0x3FFF, 18) // bit_rate_value
	w.flag(true)        // marker_bit
	w.write(112, 10)    // vbv_buffer_size_value
	w.write(0, 3)       // constrained_parameters_flag and no matrices
	w.start(0xB5)
	w.write(1, 4)    // sequence_extension
	w.write(0x48, 8) // Main Profile at Main Level
	w.flag(false)    // progressive_sequence
	w.write(1, 2)    // chroma_format
	w.write(0, 16)   // sizes and bit_rate_extension
	w.flag(true)     // marker_bit
	w.write(0, 16)   // the rest
}

// pictureHeader writes picture_header and picture_coding_extension.
func (w *streamWriter) pictureHeader(p m2vsyntax.Picture, temporalReference int, topFieldFirst bool) {
	w.start(0x00)
	w.write(temporalReference, 10)
	w.write(int(p.CodingType), 3)
	w.write(0xFFFF, 16) // vbv_delay
	if p.CodingType != m2vsyntax.PictureI {
		w.write(0b0111, 4) // full_pel_forward_vector, forward_f_code
	}
	if p.CodingType == m2vsyntax.PictureB {
		w.write(0b0111, 4) // full_pel_backward_vector, backward_f_code
	}
	w.flag(false) // extra_bit_picture
	w.start(0xB5)
	w.write(8, 4) // picture_coding_extension
	for i := range 4 {
		w.write(int(p.FCode[i>>1][i&1]), 4)
	}
	w.write(0, 2) // intra_dc_precision
	w.write(int(p.Structure), 2)
	w.flag(topFieldFirst)
	w.flag(p.FramePredFrameDCT)
	w.flag(p.ConcealmentMotionVectors)
	w.flag(false) // q_scale_type
	w.flag(p.IntraVLCFormat)
	w.write(0, 5) // alternate_scan to composite_display_flag
}

// TestRandomStreamsWithFFmpeg has ffmpeg decode what its encoder does not
// make: dual prime prediction, concealment motion vectors and any combination
// with the rest.
func TestRandomStreamsWithFFmpeg(t *testing.T) {
	t.Parallel()

	testcases := []struct {
		name          string
		bPictures     int
		topFieldFirst bool
		change        func(p *m2vsyntax.Picture)
		kinds         []string
	}{
		{name: "top field first", topFieldFirst: true,
			kinds: []string{"P frame", "P field", "P dual prime", "P frame skipped behind dual prime"}},
		{name: "bottom field first",
			kinds: []string{"P frame", "P field", "P dual prime", "P frame skipped behind field"}},
		{name: "B pictures", topFieldFirst: true, bPictures: 2,
			kinds: []string{"P dual prime", "B frame", "B field", "B frame skipped behind field", "B frame skipped behind frame"}},
		{name: "concealment vectors", bPictures: 1,
			change: func(p *m2vsyntax.Picture) { p.ConcealmentMotionVectors = true },
			kinds:  []string{"P frame", "P field", "P dual prime", "B frame", "B field"}},
		{name: "concealment vectors and intra_vlc_format", topFieldFirst: true, bPictures: 1,
			change: func(p *m2vsyntax.Picture) {
				p.ConcealmentMotionVectors = true
				p.IntraVLCFormat = true
			},
			kinds: []string{"P frame", "P field", "P dual prime", "B frame", "B field"}},
		{name: "small f_code", topFieldFirst: true, bPictures: 1,
			change: func(p *m2vsyntax.Picture) { p.FCode = [2][2]uint8{{1, 1}, {1, 2}} },
			kinds:  []string{"P dual prime", "B frame", "B field"}},
		{name: "large f_code", topFieldFirst: true, bPictures: 1,
			change: func(p *m2vsyntax.Picture) { p.FCode = [2][2]uint8{{7, 9}, {9, 6}} },
			kinds:  []string{"P dual prime", "B frame", "B field"}},
		{name: "frame_pred_frame_dct", topFieldFirst: true, bPictures: 2,
			change: func(p *m2vsyntax.Picture) { p.FramePredFrameDCT = true },
			kinds:  []string{"P frame", "B frame", "B frame skipped behind frame"}},
	}
	for seed, tc := range testcases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const width, height = 22, 18
			w := &streamWriter{width: width, height: height}
			w.sequence()
			g := &generator{Rand: rand.New(rand.NewPCG(uint64(seed), 8)), rows: height, plain: true}
			add := func(codingType m2vsyntax.PictureCodingType, temporalReference int) {
				p := m2vsyntax.Picture{
					CodingType: codingType, Structure: m2vsyntax.FramePicture,
					FCode: [2][2]uint8{{4, 3}, {3, 4}}, ChromaFormat: m2vsyntax.Chroma420, MBWidth: width,
				}
				if tc.change != nil {
					tc.change(&p)
				}
				w.pictureHeader(p, temporalReference, tc.topFieldFirst)
				g.picture = p
				for row := range height {
					g.row = row
					// Some rows consist of two slices.
					ends := []int{width - 1}
					if g.IntN(3) == 0 {
						ends = []int{g.IntN(width - 1), width - 1}
					}
					first := 0
					for _, last := range ends {
						w.start(row + 1)
						slice := g.slice(first, last)
						// The bits of the slice, which need not end with a byte.
						for i := range slice.bits {
							w.write(bits(slice.data, i, 1), 1)
						}
						first = last + 1
					}
				}
			}
			add(m2vsyntax.PictureI, 0)
			time := 0
			for range 8 {
				time += tc.bPictures + 1
				add(m2vsyntax.PictureP, time)
				for i := range tc.bPictures {
					add(m2vsyntax.PictureB, time-tc.bPictures+i)
				}
			}
			w.start(0xB7) // sequence_end_code
			pictures, gotWidth, gotHeight := decodeStream(t, w.data)
			assert.Equal(t, width, gotWidth)
			assert.Equal(t, height, gotHeight)
			equal := comparePredictions(t, pictures, width, height)
			t.Log(equal)
			for _, kind := range tc.kinds {
				assert.Positive(t, equal[kind], kind)
			}
		})
	}
}
