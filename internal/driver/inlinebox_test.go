package driver

import (
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestInlineBoxing compiles testdata/run/stdlibInlineBoxing.kt with
// kotlinc and kc and compares, in each method, the boxing and unboxing
// of primitives (see describeBoxing). Where the standard library's inline functions pass a
// primitive to a lambda that takes it, or a lambda returns one that the
// body unboxes, kotlinc's inliner leaves both out, and so does kc.
func TestInlineBoxing(t *testing.T) {
	compareShapes(t, []string{"../../testdata/run/stdlibInlineBoxing.kt"}, "1.8", "inlinebox.golden", describeBoxing, nil)
}

// TestSourceInlineBoxing compares, as TestInlineBoxing does, the boxing in
// testdata/run/stdlibSourceInlineBoxing.kt, whose own inline functions kc copies
// from their syntax trees: where a primitive only goes between the caller,
// the inlined lambdas and the result, kotlinc's inliner leaves its boxes
// out, and so does kc (see codegen's srcWeb).
func TestSourceInlineBoxing(t *testing.T) {
	compareShapes(t, []string{"../../testdata/run/stdlibSourceInlineBoxing.kt"}, "1.8", "sourceinlinebox.golden", describeBoxing, nil)
}

// describeBoxing describes the boxing and unboxing of primitives: the box
// classes' valueOf, the coroutines' Boxing.box* calls, the xxxValue calls
// of their unboxing and the reads of Unit.INSTANCE.
func describeBoxing(_ string, in classfile.Insn) string {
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

// TestInlineDefaults compiles testdata/run/stdlibInlineDefaults.kt with
// kotlinc and kc and compares, in each method, the tests of masks' bits
// and the null checks of parameters (see describeDefaults). A copy of a
// library's name$default body folds the tests of the masks of the call's
// omitted arguments, and leaves out the default values of the passed ones
// and the null checks of the parameters, as kotlinc's inliner does.
func TestInlineDefaults(t *testing.T) {
	compareShapes(t, []string{"../../testdata/run/stdlibInlineDefaults.kt"}, "1.8", "", describeDefaults, nil)
}

// describeDefaults describes the iand of a test of a mask's bit and the
// null checks of parameters.
func describeDefaults(_ string, in classfile.Insn) string {
	switch {
	case in.Op == classfile.IAND:
		return "iand"
	case in.Op == classfile.INVOKESTATIC && in.Owner == "kotlin/jvm/internal/Intrinsics" && in.Name == "checkNotNullParameter":
		return "checkNotNullParameter"
	}
	return ""
}

// TestInlineLocals compiles testdata/run/stdlibInlineLocals.kt with
// kotlinc and kc and compares, in each method, the types of the locals
// that copies of the standard library's inline functions keep (named
// name$iv, see describeCopyLocals): kotlinc copies the body's slots as they
// are, and kc gives each web of their values a local of the type the
// body's code gives it (see inline.RefLocals), rather than Object.
func TestInlineLocals(t *testing.T) {
	compareShapes(t, []string{"../../testdata/run/stdlibInlineLocals.kt"}, "1.8", "inlinelocals.golden", func(string, classfile.Insn) string { return "" }, describeCopyLocals)
}

// TestReceiverLocals compiles testdata/run/stdlibReceiverLocals.kt with kotlinc
// and kc and compares, in each method, the names of the locals of
// receivers, $this and $this$name, which kotlinc's LocalVariableTable
// names after the functions and lambdas, in copies too, as a debugger
// shows them and wrapContinuation passes them.
func TestReceiverLocals(t *testing.T) {
	compareShapesIn(t, []string{"../../testdata/run/stdlibReceiverLocals.kt"}, "1.8", "receiverlocals.golden", func(string, classfile.Insn) string { return "" }, describeReceiverLocals, true)
}

// describeReceiverLocals describes the locals of receivers in each method
// of a class, sorted: their names and types.
func describeReceiverLocals(data []byte) string {
	ms, err := classfile.ReadMethods(data)
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, m := range ms {
		var vars []string
		for _, v := range m.Vars {
			if strings.HasPrefix(v.Name, "$this") || strings.HasPrefix(v.Name, "$receiver") {
				vars = append(vars, v.Name+":"+v.Desc)
			}
		}
		if len(vars) > 0 {
			slices.Sort(vars)
			out = append(out, m.Name+"("+strings.Join(slices.Compact(vars), " ")+")")
		}
	}
	slices.Sort(out)
	return strings.Join(out, "; ")
}

// describeCopyLocals describes the locals of copies of inline functions in
// each method of a class, sorted: their names, which end in $iv, and
// types.
func describeCopyLocals(data []byte) string {
	ms, err := classfile.ReadMethods(data)
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, m := range ms {
		var vars []string
		for _, v := range m.Vars {
			if strings.HasSuffix(v.Name, "$iv") {
				vars = append(vars, v.Name+":"+v.Desc)
			}
		}
		if len(vars) > 0 {
			slices.Sort(vars)
			out = append(out, m.Name+"("+strings.Join(slices.Compact(vars), " ")+")")
		}
	}
	slices.Sort(out)
	return strings.Join(out, "; ")
}
