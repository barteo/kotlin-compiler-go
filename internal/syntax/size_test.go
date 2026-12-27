package syntax

import (
	"testing"
	"unsafe"
)

// TestCallSize checks that a Call, the most common node, fits in 512
// bytes, a size class of Go's allocator: past it, each takes 576. Put a
// field that is rarely set behind a pointer, and a bool with the others,
// where it takes no padding.
func TestCallSize(t *testing.T) {
	if n := unsafe.Sizeof(Call{}); n > 512 {
		t.Errorf("Call is %d bytes, more than 512", n)
	}
}
