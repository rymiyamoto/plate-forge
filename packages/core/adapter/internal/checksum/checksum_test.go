package checksum_test

import (
	"bytes"
	"hash/crc32"
	"testing"

	"github.com/rymiyamoto/plate-forge/packages/core/adapter/internal/checksum"
)

func TestSum(t *testing.T) {
	t.Parallel()
	every := make([]byte, 256)
	for i := range every {
		every[i] = byte(i)
	}
	tests := []struct {
		name string
		in   []byte
	}{
		{name: "empty", in: nil},
		{name: "zero", in: []byte{0}},
		{name: "largest byte", in: []byte{0xff}},
		{name: "check value", in: []byte("123456789")},
		{name: "every byte", in: every},
		{name: "long", in: bytes.Repeat(every, 100)},
	}
	table := checksum.NewTable()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got, want := table.Sum(tt.in), crc32.ChecksumIEEE(tt.in); got != want {
				t.Errorf("Sum() = %#x, want %#x", got, want)
			}
		})
	}
}
