package classfile

import (
	"testing"
	"unsafe"
)

// TestSizes checks that what a class file has many of stays within a
// size class of Go's allocator: see the syntax package's TestSizes.
func TestSizes(t *testing.T) {
	for _, s := range []struct {
		name      string
		size, max uintptr
	}{
		{"Code", unsafe.Sizeof(Code{}), 512},
		{"Label", unsafe.Sizeof(Label{}), 128},
		{"member", unsafe.Sizeof(member{}), 224},
	} {
		if s.size > s.max {
			t.Errorf("%s is %d bytes, more than %d", s.name, s.size, s.max)
		}
	}
}
