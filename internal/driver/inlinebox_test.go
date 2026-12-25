package driver

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestInlineBoxing compiles testdata/run/stdlibInlineBoxing.kt with
// kotlinc and kc and compares, in each method, the boxing and unboxing
// of primitives: the box classes' valueOf, the coroutines' Boxing.box*
// calls, the xxxValue calls of their unboxing and the reads of
// Unit.INSTANCE. Where the standard library's inline functions pass a
// primitive to a lambda that takes it, or a lambda returns one that the
// body unboxes, kotlinc's inliner leaves both out, and so does kc.
func TestInlineBoxing(t *testing.T) {
	describe := func(_ string, in classfile.Insn) string {
		switch {
		case in.Op == classfile.INVOKESTATIC && in.Name == "valueOf" && strings.HasPrefix(in.Owner, "java/lang/") && in.Owner != "java/lang/String",
			in.Op == classfile.INVOKESTATIC && in.Owner == "kotlin/coroutines/jvm/internal/Boxing":
			return in.Owner + "." + in.Name + in.Desc
		case in.Op == classfile.INVOKEVIRTUAL && strings.HasPrefix(in.Owner, "java/lang/") && strings.HasSuffix(in.Name, "Value") && strings.HasPrefix(in.Desc, "()"):
			return in.Owner + "." + in.Name
		case in.Op == classfile.GETSTATIC && in.Owner == "kotlin/Unit":
			return "Unit"
		}
		return ""
	}
	compareShapes(t, []string{"../../testdata/run/stdlibInlineBoxing.kt"}, "1.8", "inlinebox.golden", describe, nil)
}
