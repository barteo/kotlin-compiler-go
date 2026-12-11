package driver

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestValueClassEquals compiles testdata/valueeq with kotlinc and kc and
// compares, in each method, how == and equals compare value classes:
// the equals calls (equals-impl0, equals-impl, equals, Intrinsics.areEqual)
// and the boxing, unboxing and comparisons around them. testdata/run's
// stdlibValueClassEquals runs the same comparisons.
func TestValueClassEquals(t *testing.T) {
	srcs := sources(t, "../../testdata/valueeq")
	describe := func(_ string, in classfile.Insn) string {
		switch in.Op {
		case classfile.INVOKESTATIC, classfile.INVOKEVIRTUAL, classfile.INVOKESPECIAL, classfile.INVOKEINTERFACE:
			switch {
			case in.Owner == "java/util/Objects" && in.Name == "equals" || in.Name == "areEqual":
				// kc's Objects.equals is kotlinc's Intrinsics.areEqual.
				return "areEqual"
			case strings.HasPrefix(in.Name, "equals"):
				return in.Owner + "." + in.Name + in.Desc
			case in.Name == "box-impl" || in.Name == "unbox-impl" || in.Name == "constructor-impl":
				return in.Owner + "." + in.Name
			}
		case classfile.IFNULL, classfile.IFNONNULL, classfile.IF_ACMPEQ, classfile.IF_ACMPNE,
			classfile.IF_ICMPEQ, classfile.IF_ICMPNE, classfile.LCMP:
			return valueEqOps[in.Op]
		}
		return ""
	}
	compareShapes(t, srcs, "1.8", "valueeq.golden", describe, nil)
}

// valueEqOps names the comparisons without their sense, which the
// layout of the branches decides.
var valueEqOps = map[byte]string{
	classfile.IFNULL: "null?", classfile.IFNONNULL: "null?",
	classfile.IF_ACMPEQ: "acmp", classfile.IF_ACMPNE: "acmp",
	classfile.IF_ICMPEQ: "icmp", classfile.IF_ICMPNE: "icmp",
	classfile.LCMP: "lcmp",
}
