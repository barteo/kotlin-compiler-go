package driver

import (
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestSpread compiles testdata/spread with kotlinc and kc and compares, in
// each method, the calls, allocations and casts: a spread argument is
// copied with Arrays.copyOf, or gathered with a SpreadBuilder when there
// are other arguments, a fresh array is passed as it is, and the init
// function of Array(n, ::f) or Array(n) { } is inlined, as kotlinc does.
func TestSpread(t *testing.T) {
	describe := func(_ string, in classfile.Insn) string {
		switch in.Op {
		case classfile.INVOKESTATIC, classfile.INVOKEVIRTUAL, classfile.INVOKESPECIAL, classfile.INVOKEINTERFACE:
			switch in.Owner {
			case "java/lang/StringBuilder", "kotlin/jvm/internal/Intrinsics":
				return ""
			}
			return in.Owner + "." + in.Name + in.Desc
		case classfile.NEW:
			return "new " + in.Class
		case classfile.CHECKCAST:
			return "checkcast " + in.Class
		case classfile.ANEWARRAY:
			return "anewarray " + in.Class
		case classfile.NEWARRAY:
			return "newarray"
		}
		return ""
	}
	compareShapesIn(t, sources(t, "../../testdata/spread"), "1.8", "", describe, nil, true)
}
