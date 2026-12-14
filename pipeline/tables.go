package pipeline

import (
	"encoding/binary"
	"io"
)

// Each block resets the delta predictor. A partial trailing word passes through.
const tableBlockSize = 65520

const (
	typeLinks = iota
	itabLinks
	unwindHeader
)

var tableNames = [...]string{typeLinks: ".typelink", itabLinks: ".itablink", unwindHeader: ".eh_frame_hdr"}

type sectionRange struct{ Offset, Size uint64 }

func transformTable(w io.Writer, r io.Reader, size uint64, table int, encode bool) error {
	width := 8
	if table == typeLinks {
		width = 4
	}
	buf := make([]byte, min(size, tableBlockSize))
	lanes := make([]byte, len(buf))
	for size > 0 {
		n := int(min(size, tableBlockSize))
		block := buf[:n]
		if _, err := io.ReadFull(r, block); err != nil {
			return err
		}
		words := n / width
		if table != itabLinks && !encode {
			for j := 0; j < width; j++ {
				for i := 0; i < words; i++ {
					lanes[i*width+j] = block[j*words+i]
				}
			}
			copy(block, lanes[:words*width])
		}
		if table != typeLinks {
			var prev uint64
			for i := 0; i < words; i++ {
				p := block[i*width:]
				v := binary.LittleEndian.Uint64(p)
				if encode {
					binary.LittleEndian.PutUint64(p, v-prev)
					prev = v
				} else {
					prev += v
					binary.LittleEndian.PutUint64(p, prev)
				}
			}
		}
		if table != itabLinks && encode {
			for j := 0; j < width; j++ {
				for i := 0; i < words; i++ {
					lanes[j*words+i] = block[i*width+j]
				}
			}
			copy(block, lanes[:words*width])
		}
		written, err := w.Write(block)
		if err != nil {
			return err
		}
		if written != n {
			return io.ErrShortWrite
		}
		size -= uint64(n)
	}
	return nil
}
