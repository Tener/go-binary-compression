// Package bcj implements an x86-64 Branch/Call/Jump filter, a format-aware
// preprocessing step that makes downstream LZ-family compressors more
// effective on machine code.
//
// The transform rewrites the 32-bit displacement field of every CALL (E8)
// and JMP (E9) instruction so that identical targets have identical byte
// sequences regardless of call-site address. After a compressor decompresses
// the stream, the inverse transform restores the original PC-relative form.
//
// This is a simpler "always-convert" variant of the LZMA-SDK filter: it does
// not apply the top-byte-of-displacement range check and therefore also
// transforms bytes that happen to look like CALL/JMP in data sections.
// That costs a small amount of compression on non-text bytes but is
// trivially reversible because the transform is a position-deterministic
// bijection: (x + pos + 5) - (pos + 5) = x.
package bcj

import "encoding/binary"

// Encode rewrites every E8/E9 opcode's 4-byte operand from PC-relative disp32
// to an absolute offset within buf.
func Encode(buf []byte) {
	apply(buf, true, 0)
	applyRIP(buf, true, 0)
}

// Decode reverses Encode.
func Decode(buf []byte) {
	applyRIP(buf, false, 0)
	apply(buf, false, 0)
}

// apply transforms complete operands and returns the processed prefix length.
// pos is buf's offset within the section, modulo 2^32.
func apply(buf []byte, encode bool, pos uint32) int {
	n := len(buf)
	i := 0
	for i+4 < n {
		op := buf[i]
		if op != 0xE8 && op != 0xE9 {
			i++
			continue
		}
		v := binary.LittleEndian.Uint32(buf[i+1:])
		var next uint32
		if encode {
			next = v + pos + uint32(i) + 5
		} else {
			next = v - pos - uint32(i) - 5
		}
		binary.LittleEndian.PutUint32(buf[i+1:], next)
		i += 5
	}
	return i
}

// applyRIP normalizes disp32 in REX.W MOV/LEA with RIP-relative ModR/M.
func applyRIP(buf []byte, encode bool, pos uint32) int {
	i := 0
	for i+7 <= len(buf) {
		if buf[i]&0xf8 != 0x48 || (buf[i+1] != 0x8d && buf[i+1] != 0x8b && buf[i+1] != 0x89) || buf[i+2]&0xc7 != 5 {
			i++
			continue
		}
		operand := buf[i+3:]
		i += 7
		delta := pos + uint32(i)
		if !encode {
			delta = 0 - delta
		}
		binary.LittleEndian.PutUint32(operand, binary.LittleEndian.Uint32(operand)+delta)
	}
	return i
}
