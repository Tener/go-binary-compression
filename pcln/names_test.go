package pcln

import (
	"bufio"
	"bytes"
	"testing"
)

func TestNamesBoundaries(t *testing.T) {
	longest := bytes.Repeat([]byte{'a'}, maxName)
	raw := bytes.Join([][]byte{longest, longest, {}, {}}, []byte{0})
	encoded := encodeNames(raw)
	var restored bytes.Buffer
	out := bufio.NewWriter(&restored)
	stream := &decodeStream{source: bytes.NewReader(encoded), left: int64(len(encoded))}
	if err := decodeNames(out, stream, uint64(len(encoded)), uint64(len(raw))); err != nil {
		t.Fatal(err)
	}
	if err := out.Flush(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored.Bytes(), raw) {
		t.Fatal("names or padding differ")
	}
	if encodeNames(append(bytes.Clone(longest), 'a', 0)) != nil {
		t.Fatal("expected raw fallback for oversized name")
	}
	for _, bad := range [][]byte{{1, 0}, {0, 'a'}, {0x80}} {
		stream := &decodeStream{source: bytes.NewReader(bad), left: int64(len(bad))}
		if err := decodeNames(out, stream, uint64(len(bad)), 2); err == nil {
			t.Fatal("accepted invalid name")
		}
	}
}
