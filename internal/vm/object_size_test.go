package vm

import (
	"fmt"
	"testing"
	"unsafe"
)

// TestObjectSize logs the Go sizes behind a Java object, for
// bench/results/vm-perf.md: go test -run TestObjectSize -v ./internal/vm
func TestObjectSize(t *testing.T) {
	t.Logf("sizeof Object=%d Value=%d", unsafe.Sizeof(Object{}), unsafe.Sizeof(Value{}))
}

var sink *Object

// BenchmarkObjectAlloc reports the bytes and allocations of an object
// with n fields, of a String and of an int[] of 4, as the VM makes them.
func BenchmarkObjectAlloc(b *testing.B) {
	vm := &VM{}
	for _, n := range []int{0, 1, 2, 4, 7} {
		c := &Class{nslots: n}
		b.Run(fmt.Sprintf("fields=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				sink = vm.alloc(c)
			}
		})
	}
	b.Run("string=5chars", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			sink = vm.NewString("hello")
		}
	})
	b.Run("int[4]", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			sink = &Object{native: make([]int32, 4)}
		}
	})
}
