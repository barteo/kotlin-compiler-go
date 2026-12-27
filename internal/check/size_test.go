package check

import (
	"testing"
	"unsafe"
)

// TestSizes checks that what the checker makes for every block and every
// generic call stays within a size class of Go's allocator: see the
// syntax package's TestSizes.
func TestSizes(t *testing.T) {
	for _, s := range []struct {
		name      string
		size, max uintptr
	}{
		{"scope", unsafe.Sizeof(scope{}), 144},
		{"system", unsafe.Sizeof(system{}), 448},
		{"tvar", unsafe.Sizeof(tvar{}), 640},
	} {
		if s.size > s.max {
			t.Errorf("%s is %d bytes, more than %d", s.name, s.size, s.max)
		}
	}
}
