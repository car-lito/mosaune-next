// Command mp4-essai writes a small synthetic H.264 MP4 for the player tests:
// no real film, no external tool. Each second shows another colour and a
// bar whose length gives the second, so a position can be checked by eye.
//
//	go run ./scripts/mp4-essai <file.mp4> [seconds]
//
// The picture is coded the simplest valid way (H.264 Baseline): one key
// frame per second made of uncompressed macroblocks (I_PCM), then frames
// that repeat it (P_Skip). The file has no sound.
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strconv"
)

const (
	width, height = 160, 96 // multiples of 16
	fps           = 10
	frameMillis   = 1000 / fps
	mbs           = (width / 16) * (height / 16)
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage : mp4-essai <fichier.mp4> [secondes]")
		os.Exit(2)
	}
	seconds := 20
	if len(os.Args) > 2 {
		n, err := strconv.Atoi(os.Args[2])
		if err != nil || n < 1 || n > 3600 {
			fmt.Fprintln(os.Stderr, "durée invalide")
			os.Exit(2)
		}
		seconds = n
	}
	if err := os.WriteFile(os.Args[1], build(seconds), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// bits writes an H.264 RBSP.
type bits struct {
	out []byte
	cur byte
	n   uint
}

func (b *bits) bit(v uint64) {
	b.cur = b.cur<<1 | byte(v&1)
	b.n++
	if b.n == 8 {
		b.out = append(b.out, b.cur)
		b.cur, b.n = 0, 0
	}
}

func (b *bits) u(v uint64, n int) {
	for i := n - 1; i >= 0; i-- {
		b.bit(v >> uint(i))
	}
}

func (b *bits) ue(v uint64) {
	v++
	n := 0
	for x := v; x > 0; x >>= 1 {
		n++
	}
	b.u(0, n-1)
	b.u(v, n)
}

func (b *bits) se(v int64) {
	if v <= 0 {
		b.ue(uint64(-2 * v))
	} else {
		b.ue(uint64(2*v - 1))
	}
}

func (b *bits) align() {
	for b.n != 0 {
		b.bit(0)
	}
}

func (b *bits) trailing() []byte {
	b.bit(1)
	b.align()
	return b.out
}

// nal adds the header and the emulation prevention bytes.
func nal(refIdc, kind byte, rbsp []byte) []byte {
	out := []byte{refIdc<<5 | kind}
	zeros := 0
	for _, c := range rbsp {
		if zeros >= 2 && c <= 3 {
			out = append(out, 3)
			zeros = 0
		}
		out = append(out, c)
		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
	}
	return out
}

func sps() []byte {
	var b bits
	b.u(66, 8)   // Baseline
	b.u(0xC0, 8) // constraint_set0 and 1
	b.u(30, 8)   // level 3.0
	b.ue(0)      // seq_parameter_set_id
	b.ue(0)      // log2_max_frame_num_minus4: frame_num on 4 bits
	b.ue(2)      // pic_order_cnt_type: output order = decoding order
	b.ue(1)      // max_num_ref_frames
	b.u(0, 1)    // gaps_in_frame_num_value_allowed_flag
	b.ue(width/16 - 1)
	b.ue(height/16 - 1)
	b.u(1, 1) // frame_mbs_only_flag
	b.u(1, 1) // direct_8x8_inference_flag
	b.u(0, 1) // frame_cropping_flag
	b.u(0, 1) // vui_parameters_present_flag
	return nal(3, 7, b.trailing())
}

func pps() []byte {
	var b bits
	b.ue(0)   // pic_parameter_set_id
	b.ue(0)   // seq_parameter_set_id
	b.u(0, 1) // CAVLC
	b.u(0, 1) // bottom_field_pic_order_in_frame_present_flag
	b.ue(0)   // num_slice_groups_minus1
	b.ue(0)   // num_ref_idx_l0_default_active_minus1
	b.ue(0)   // num_ref_idx_l1_default_active_minus1
	b.u(0, 1) // weighted_pred_flag
	b.u(0, 2) // weighted_bipred_idc
	b.se(0)   // pic_init_qp_minus26
	b.se(0)   // pic_init_qs_minus26
	b.se(0)   // chroma_qp_index_offset
	b.u(1, 1) // deblocking_filter_control_present_flag
	b.u(0, 1) // constrained_intra_pred_flag
	b.u(0, 1) // redundant_pic_cnt_present_flag
	return nal(3, 8, b.trailing())
}

// keyFrame codes second s of total as I_PCM macroblocks.
func keyFrame(s, total, idrID int) []byte {
	luma := make([]byte, width*height)
	bar := (s + 1) * width / total
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			v := byte(60 + 20*((x/16+y/16)%2))
			if y >= height-16 && x < bar {
				v = 235
			}
			luma[y*width+x] = v
		}
	}
	angle := 2 * math.Pi * float64(s) / 7
	cb := byte(128 + 80*math.Cos(angle))
	cr := byte(128 + 80*math.Sin(angle))

	var b bits
	b.ue(0) // first_mb_in_slice
	b.ue(7) // slice_type: I, whole picture
	b.ue(0) // pic_parameter_set_id
	b.u(0, 4)
	b.ue(uint64(idrID))
	b.u(0, 1) // no_output_of_prior_pics_flag
	b.u(0, 1) // long_term_reference_flag
	b.se(0)   // slice_qp_delta
	b.ue(1)   // disable_deblocking_filter_idc
	for mb := 0; mb < mbs; mb++ {
		b.ue(25) // I_PCM
		b.align()
		mx, my := mb%(width/16), mb/(width/16)
		for y := 0; y < 16; y++ {
			b.out = append(b.out, luma[(my*16+y)*width+mx*16:][:16]...)
		}
		for i := 0; i < 64; i++ {
			b.out = append(b.out, cb)
		}
		for i := 0; i < 64; i++ {
			b.out = append(b.out, cr)
		}
	}
	return nal(3, 5, b.trailing())
}

// repeatFrame codes a picture identical to the previous one.
func repeatFrame(frameNum int) []byte {
	var b bits
	b.ue(0) // first_mb_in_slice
	b.ue(5) // slice_type: P, whole picture
	b.ue(0) // pic_parameter_set_id
	b.u(uint64(frameNum%16), 4)
	b.u(0, 1) // num_ref_idx_active_override_flag
	b.u(0, 1) // ref_pic_list_modification_flag_l0
	b.u(0, 1) // adaptive_ref_pic_marking_mode_flag
	b.se(0)   // slice_qp_delta
	b.ue(1)   // disable_deblocking_filter_idc
	b.ue(mbs) // mb_skip_run: every macroblock
	return nal(2, 1, b.trailing())
}

func box(kind string, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	out := binary.BigEndian.AppendUint32(make([]byte, 0, n), uint32(n))
	out = append(out, kind...)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func full(kind string, version byte, flags uint32, parts ...[]byte) []byte {
	head := []byte{version, byte(flags >> 16), byte(flags >> 8), byte(flags)}
	return box(kind, append([][]byte{head}, parts...)...)
}

func u32(vs ...uint32) []byte {
	var out []byte
	for _, v := range vs {
		out = binary.BigEndian.AppendUint32(out, v)
	}
	return out
}

func u16(vs ...uint16) []byte {
	var out []byte
	for _, v := range vs {
		out = binary.BigEndian.AppendUint16(out, v)
	}
	return out
}

var matrix = u32(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000)

func build(seconds int) []byte {
	spsNAL, ppsNAL := sps(), pps()
	var samples [][]byte
	var sync []uint32
	frames := seconds * fps
	for f := 0; f < frames; f++ {
		var unit []byte
		if f%fps == 0 {
			unit = keyFrame(f/fps, seconds, (f/fps)%2)
			sync = append(sync, uint32(f+1))
		} else {
			unit = repeatFrame(f % fps)
		}
		samples = append(samples, binary.BigEndian.AppendUint32(nil, uint32(len(unit))), unit)
	}
	var sizes []uint32
	var mdat []byte
	for i := 0; i < len(samples); i += 2 {
		sample := append(append([]byte(nil), samples[i]...), samples[i+1]...)
		sizes = append(sizes, uint32(len(sample)))
		mdat = append(mdat, sample...)
	}
	duration := uint32(frames * frameMillis)

	avcC := box("avcC", []byte{1, 66, 0xC0, 30, 0xFF, 0xE1}, u16(uint16(len(spsNAL))), spsNAL, []byte{1}, u16(uint16(len(ppsNAL))), ppsNAL)
	avc1 := box("avc1",
		make([]byte, 6), u16(1), // reserved, data_reference_index
		make([]byte, 16), u16(width, height),
		u32(0x00480000, 0x00480000, 0), u16(1),
		make([]byte, 32), u16(0x18, 0xFFFF), avcC)
	stsz := full("stsz", 0, 0, u32(0, uint32(len(sizes))), u32(sizes...))
	stss := full("stss", 0, 0, u32(uint32(len(sync))), u32(sync...))

	moov := func(offset uint32) []byte {
		stbl := box("stbl",
			full("stsd", 0, 0, u32(1), avc1),
			full("stts", 0, 0, u32(1, uint32(frames), frameMillis)),
			stss,
			full("stsc", 0, 0, u32(1, 1, uint32(frames), 1)),
			stsz,
			full("stco", 0, 0, u32(1, offset)))
		minf := box("minf",
			full("vmhd", 0, 1, make([]byte, 8)),
			box("dinf", full("dref", 0, 0, u32(1), full("url ", 0, 1))),
			stbl)
		mdia := box("mdia",
			full("mdhd", 0, 0, u32(0, 0, 1000, duration), u16(0x55C4, 0)),
			full("hdlr", 0, 0, u32(0), []byte("vide"), make([]byte, 12), []byte("Mosaune essai\x00")),
			minf)
		trak := box("trak",
			full("tkhd", 0, 3, u32(0, 0, 1, 0, duration, 0, 0), u16(0, 0, 0, 0), matrix, u32(width<<16, height<<16)),
			mdia)
		return box("moov",
			full("mvhd", 0, 0, u32(0, 0, 1000, duration, 0x10000), u16(0x100, 0), make([]byte, 8), matrix, make([]byte, 24), u32(2)),
			trak)
	}
	ftyp := box("ftyp", []byte("isom"), u32(512), []byte("isomiso2avc1mp41"))
	head := len(ftyp) + len(moov(0)) + 8 // the mdat header precedes the samples
	out := append(ftyp, moov(uint32(head))...)
	return append(out, box("mdat", mdat)...)
}
