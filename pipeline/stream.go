package pipeline

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"

	"github.com/Tener/go-binary-compression/bcj"
	"github.com/Tener/go-binary-compression/pcln"
)

// DecodeTo decodes an encoded blob of known length.
func DecodeTo(w io.Writer, r io.Reader, size int64) error {
	return decode(w, r, size, true)
}

// DecodeStream decodes one complete blob from a sequential source.
func DecodeStream(w io.Writer, r io.Reader) error { return decode(w, r, 0, false) }

func decode(w io.Writer, r io.Reader, size int64, known bool) error {
	var env Envelope
	if err := binary.Read(r, binary.LittleEndian, &env); err != nil {
		return fmt.Errorf("read envelope: %w", err)
	}
	bodySize := env.BodySize
	if bodySize > math.MaxInt64-uint64(env.Size()) || known && size != int64(bodySize)+int64(env.Size()) {
		return fmt.Errorf("invalid encoded size")
	}
	if env.XformLen > bodySize || env.PclnSize > math.MaxInt64-(bodySize-env.XformLen) {
		return fmt.Errorf("invalid transformed or original pcln size")
	}
	rawSize := bodySize - env.XformLen + env.PclnSize
	sections, err := env.sections(rawSize)
	if err != nil {
		return err
	}
	restoredPclnSize := uint64(0)
	for _, n := range []uint64{env.PclnMeta.HeaderSize, env.PclnMeta.PctabSize, env.PclnMeta.FtabSize, env.PclnMeta.FuncRecSize} {
		if n > env.PclnSize-restoredPclnSize {
			return fmt.Errorf("pcln metadata size mismatch")
		}
		restoredPclnSize += n
	}
	if restoredPclnSize != env.PclnSize {
		return fmt.Errorf("pcln metadata size mismatch")
	}

	scratch := make([]byte, 32*1024)
	var inputOff, outputOff uint64
	copyRaw := func(n uint64) error {
		if n > bodySize-inputOff {
			return fmt.Errorf("encoded body too short")
		}
		copied, err := io.CopyBuffer(w, io.LimitReader(r, int64(n)), scratch)
		if err == nil && copied != int64(n) {
			err = io.ErrUnexpectedEOF
		}
		inputOff += n
		outputOff += n
		return err
	}
	for _, section := range sections {
		if err := copyRaw(section.Offset - outputOff); err != nil {
			return err
		}
		n := section.Size
		switch section.kind {
		case "text":
			err = bcj.DecodeTo(w, r, int64(n))
		case "pcln":
			n = env.XformLen
			err = pcln.DecodeTo(w, r, int64(n), env.PclnMeta)
		case "table":
			err = transformTable(w, r, n, section.table, false)
		}
		if err != nil {
			return fmt.Errorf("%s decode: %w", section.kind, err)
		}
		inputOff += n
		outputOff += section.Size
	}
	return copyRaw(bodySize - inputOff)
}
