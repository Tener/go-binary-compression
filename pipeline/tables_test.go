package pipeline

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestTableBlockBoundaries(t *testing.T) {
	raw := make([]byte, tableBlockSize*2+11)
	rand.New(rand.NewSource(1)).Read(raw)
	for i, name := range tableNames {
		t.Run(name, func(t *testing.T) {
			for _, size := range []int{0, 3, tableBlockSize - 1, tableBlockSize, tableBlockSize + 1, len(raw)} {
				var encoded, decoded bytes.Buffer
				if err := transformTable(&encoded, bytes.NewReader(raw), uint64(size), i, true); err != nil {
					t.Fatal(err)
				}
				if err := transformTable(&decoded, &encoded, uint64(size), i, false); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(decoded.Bytes(), raw[:size]) {
					t.Fatalf("round trip differs for %d bytes", size)
				}
			}
		})
	}
}
