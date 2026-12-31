package driver

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestAccessorNames compiles testdata/accessornames with kotlinc and kc
// and compares the classes each writes, and in each method the calls of
// local functions and the classes created: those of the code of a
// property's accessor, a constructor or a static initializer are named
// as kotlinc's IR names the method, _get_p_ or special.
func TestAccessorNames(t *testing.T) {
	describe := func(_ string, in classfile.Insn) string {
		switch {
		case in.Op == classfile.INVOKESTATIC && strings.Contains(in.Name, "$"):
			return "call " + in.Name
		case in.Op == classfile.NEW && strings.HasPrefix(in.Class, "accessornames/"):
			return "new " + in.Class
		}
		return ""
	}
	describeClass := func([]byte) string { return "class" }
	compareShapesIn(t, sources(t, "../../testdata/accessornames"), "1.8", "", describe, describeClass, true)
}
