// Package pipeline wires together BCJ (on the .text section) and the pcln
// transform (on .gopclntab) into a single ELF-aware encoder/decoder.
//
// The output is a self-describing byte blob: a fixed-size envelope header
// carrying the original file offsets and pcln metadata, followed by the
// transformed body. Decode reads the envelope and reconstructs bytes
// identical to the input.
//
// The two target sections can appear in either file order — GNU ld
// typically places .text before .gopclntab while lld (what Go's zig cc
// backend invokes) places them the other way around. Both are handled.
package pipeline

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"github.com/Tener/go-binary-compression/bcj"
	"github.com/Tener/go-binary-compression/pcln"
)

// Envelope is the fixed-size prefix of every encoded blob. It is stored in
// little-endian binary form (see Envelope{}.Size()).
type Envelope struct {
	BodySize uint64
	TextOff  uint64
	TextSize uint64
	PclnOff  uint64
	PclnSize uint64
	XformLen uint64
	PclnMeta pcln.Meta
	Tables   [len(tableNames)]sectionRange
}

type section struct {
	sectionRange
	kind  string
	table int
}

func (e Envelope) sections(rawSize uint64) ([]section, error) {
	list := []section{{sectionRange{e.TextOff, e.TextSize}, "text", 0}, {sectionRange{e.PclnOff, e.PclnSize}, "pcln", 0}}
	for i, t := range e.Tables {
		if t.Size > 0 {
			list = append(list, section{t, "table", i})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Offset < list[j].Offset })
	var end uint64
	for _, s := range list {
		if s.Offset < end || s.Offset > rawSize || s.Size > rawSize-s.Offset {
			return nil, fmt.Errorf("invalid %s section range", s.kind)
		}
		end = s.Offset + s.Size
	}
	return list, nil
}

// Size returns the on-wire byte length of the Envelope struct.
func (Envelope) Size() int { return binary.Size(Envelope{}) }

// Encode reads an amd64 Linux ELF from rawELF and produces a transformed
// byte blob that compresses better than the input for all tested algorithms.
// The input must contain both .text and .gopclntab; they may appear in
// either file order.
func Encode(rawELF []byte) ([]byte, error) {
	f, err := elf.NewFile(bytes.NewReader(rawELF))
	if err != nil {
		return nil, fmt.Errorf("parse ELF: %w", err)
	}
	ts := f.Section(".text")
	ps := f.Section(".gopclntab")
	if ts == nil {
		return nil, fmt.Errorf("missing .text section")
	}
	if ps == nil {
		return nil, fmt.Errorf("missing .gopclntab section")
	}

	env := Envelope{TextOff: ts.Offset, TextSize: ts.Size, PclnOff: ps.Offset, PclnSize: ps.Size}
	for i, name := range tableNames {
		if t := f.Section(name); t != nil && t.Type != elf.SHT_NOBITS {
			env.Tables[i] = sectionRange{t.Offset, t.Size}
		}
	}
	sections, err := env.sections(uint64(len(rawELF)))
	if err != nil {
		return nil, err
	}
	xformedPcln, meta, err := pcln.Encode(rawELF[ps.Offset : ps.Offset+ps.Size])
	if err != nil {
		return nil, fmt.Errorf("pcln encode: %w", err)
	}
	env.XformLen = uint64(len(xformedPcln))
	env.BodySize = uint64(len(rawELF)) - ps.Size + env.XformLen
	env.PclnMeta = meta
	headerSize := env.Size()
	if env.BodySize > uint64(math.MaxInt-headerSize) {
		return nil, fmt.Errorf("encoded ELF too large")
	}
	var out bytes.Buffer
	out.Grow(headerSize + int(env.BodySize))
	if err := binary.Write(&out, binary.LittleEndian, env); err != nil {
		return nil, err
	}

	var off uint64
	for _, section := range sections {
		out.Write(rawELF[off:section.Offset])
		off = section.Offset + section.Size
		raw := rawELF[section.Offset:off]
		switch section.kind {
		case "text":
			start := out.Len()
			out.Write(raw)
			bcj.Encode(out.Bytes()[start:])
		case "pcln":
			out.Write(xformedPcln)
		case "table":
			if err := transformTable(&out, bytes.NewReader(raw), section.Size, section.table, true); err != nil {
				return nil, err
			}
		}
	}
	out.Write(rawELF[off:])
	return out.Bytes(), nil
}

// Decode reverses Encode, returning bytes identical to the original ELF.
// Use DecodeTo to avoid retaining the complete input and output in memory.
func Decode(blob []byte) ([]byte, error) {
	var out bytes.Buffer
	if err := DecodeTo(&out, bytes.NewReader(blob), int64(len(blob))); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
