package syntax

import (
	"testing"
	"unsafe"
)

// TestSizes checks that the common nodes stay within a size class of Go's
// allocator: a node a few bytes past one takes the next, as a Call of 520
// bytes takes 576, and one past 512 bytes is slower for the garbage
// collector to scan. Put a field that is rarely set behind a pointer, and
// a bool with the others, where it takes no padding.
func TestSizes(t *testing.T) {
	for _, s := range []struct {
		name      string
		size, max uintptr
	}{
		{"Call", unsafe.Sizeof(Call{}), 512},
		{"Lambda", unsafe.Sizeof(Lambda{}), 480},
		{"TypeRef", unsafe.Sizeof(TypeRef{}), 352},
		{"Modifiers", unsafe.Sizeof(Modifiers{}), 208},
		{"FunDecl", unsafe.Sizeof(FunDecl{}), 704},
		{"CtorParam", unsafe.Sizeof(CtorParam{}), 384},
		{"ClassDecl", unsafe.Sizeof(ClassDecl{}), 1024},
	} {
		if s.size > s.max {
			t.Errorf("%s is %d bytes, more than %d", s.name, s.size, s.max)
		}
	}
}
