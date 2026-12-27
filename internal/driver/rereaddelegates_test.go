package driver

import (
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestRereadDelegates compiles testdata/members/rereadDelegates.kt with
// kotlinc and kc and compares, in each method, the calls and field
// accesses: a property delegated to a final property, an object, this
// or a constant has no delegate's field, its accessors evaluate the
// delegate again, and its getX$delegate returns it, as kotlinc's.
func TestRereadDelegates(t *testing.T) {
	describe := func(_ string, in classfile.Insn) string {
		switch in.Op {
		case classfile.INVOKESTATIC, classfile.INVOKEVIRTUAL, classfile.INVOKESPECIAL, classfile.INVOKEINTERFACE:
			switch in.Owner {
			case "java/lang/StringBuilder", "kotlin/jvm/internal/Intrinsics":
				return ""
			}
			return in.Owner + "." + in.Name + in.Desc
		case classfile.GETFIELD, classfile.PUTFIELD, classfile.GETSTATIC, classfile.PUTSTATIC:
			if in.Name == "this$0" {
				return "" // which kc's constructors read from their parameter
			}
			return in.Owner + "." + in.Name + ":" + in.Desc
		}
		return ""
	}
	compareShapesIn(t, []string{"../../testdata/members/rereadDelegates.kt"}, "1.8", "", describe, nil, true)
}
