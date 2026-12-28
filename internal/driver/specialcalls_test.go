package driver

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestSpecialCalls compiles testdata/specialcalls with kotlinc and kc and
// compares, in each method, the calls and field accesses: members that
// override Collection's size, CharSequence's length and get and the other
// built-in members whose JVM methods have other names are called by
// those names, and members delegated to a $$delegate_N field on the
// field's type, the delegate's, as kotlinc does.
func TestSpecialCalls(t *testing.T) {
	describe := func(_ string, in classfile.Insn) string {
		switch in.Op {
		case classfile.INVOKESTATIC, classfile.INVOKEVIRTUAL, classfile.INVOKESPECIAL, classfile.INVOKEINTERFACE:
			switch in.Owner {
			case "java/lang/StringBuilder", "kotlin/jvm/internal/Intrinsics", "java/io/PrintStream":
				return ""
			}
			return in.Owner + "." + in.Name + in.Desc
		case classfile.GETFIELD, classfile.PUTFIELD:
			if strings.HasPrefix(in.Name, "$$delegate_") {
				return in.Name + ":" + in.Desc
			}
		}
		return ""
	}
	compareShapesIn(t, sources(t, "../../testdata/specialcalls"), "1.8", "", describe, nil, true)
}
