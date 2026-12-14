package pcln

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
)

const maxName = 64 * 1024

// Each name stores the length of its shared prefix followed by its
// NUL-terminated suffix. Keep the original table if a name exceeds the limit.
func encodeNames(table []byte) []byte {
	var prev, encoded []byte
	for len(table) > 0 {
		end := bytes.IndexByte(table, 0)
		if end < 0 || end > maxName {
			return nil
		}
		name := table[:end]
		prefix := 0
		for prefix < len(prev) && prefix < len(name) && prev[prefix] == name[prefix] {
			prefix++
		}
		encoded = binary.AppendUvarint(encoded, uint64(prefix))
		encoded = append(encoded, table[prefix:end+1]...)
		prev = name
		table = table[end+1:]
	}
	return encoded
}

func decodeNames(out *bufio.Writer, s *decodeStream, encoded, raw uint64) error {
	stop := s.remaining() - int64(encoded)
	name := make([]byte, 0, maxName)
	for s.remaining() > stop {
		prefix, err := binary.ReadUvarint(s)
		if err != nil || prefix > uint64(len(name)) {
			return fmt.Errorf("invalid name prefix")
		}
		name = name[:prefix]
		for {
			if s.remaining() <= stop {
				return fmt.Errorf("unterminated name")
			}
			b, err := s.ReadByte()
			if err != nil {
				return err
			}
			if b == 0 {
				break
			}
			if len(name) == maxName {
				return fmt.Errorf("function name too long")
			}
			name = append(name, b)
		}
		n := uint64(len(name)) + 1
		if n > raw {
			return fmt.Errorf("function name table too long")
		}
		raw -= n
		if _, err := out.Write(name); err != nil {
			return err
		}
		if err := out.WriteByte(0); err != nil {
			return err
		}
	}
	if raw != 0 {
		return fmt.Errorf("function name table too short")
	}
	return nil
}
