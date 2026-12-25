package classfile

import (
	"bytes"
	"testing"
)

// boxed starts a method that boxes its int parameter as MarkBox marks it.
func boxed(t *testing.T, name string) *Code {
	t.Helper()
	c := NewClass(AccPublic|AccSuper, "T", "java/lang/Object")
	code := c.NewMethod(AccPublic|AccStatic, name, "(IZ)I")
	code.AllocLocal("I")
	code.AllocLocal("Z")
	code.Local(ILOAD, 0)
	code.Invoke(INVOKESTATIC, "java/lang/Integer", "valueOf", "(I)Ljava/lang/Integer;")
	code.MarkBox()
	return code
}

func TestRemoveBox(t *testing.T) {
	code := boxed(t, "plain")
	code.Op(ACONST_NULL) // an inlined lambda's placeholder
	if got := code.BoxedPrim(1); got != "I" {
		t.Fatalf("BoxedPrim(1) = %q, want I", got)
	}
	code.Op(POP)
	if !code.RemoveBox() {
		t.Fatal("RemoveBox: false, after a placeholder and its pop")
	}
	if code.StackTop().Tag() != VInt {
		t.Errorf("stack top %v, want int", code.StackTop())
	}
	code.Op(IRETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	// iload_0 or iload 0, aconst_null, pop, ireturn: no invokestatic.
	if bytes.IndexByte(code.buf, INVOKESTATIC) >= 0 {
		t.Errorf("code % x keeps the box", code.buf)
	}
}

func TestBoxAcrossLabel(t *testing.T) {
	// The box, then an argument with a branch: Integer.valueOf(x), b ? 1 : 0.
	code := boxed(t, "branched")
	els, end := NewLabel(), NewLabel()
	code.Local(ILOAD, 1)
	code.Jump(IFEQ, els)
	code.Iconst(1)
	code.Jump(GOTO, end)
	code.Place(els)
	code.Iconst(0)
	code.Place(end)
	if got := code.BoxedPrim(1); got != "I" {
		t.Errorf("BoxedPrim(1) = %q after the labels the box is before, want I", got)
	}
	code.Op(POP)
	if code.RemoveBox() {
		t.Error("RemoveBox: true, with labels after the box")
	}

	// A label that code before the box jumps to: the value there may be
	// another path's.
	c := NewClass(AccPublic|AccSuper, "T", "java/lang/Object")
	code = c.NewMethod(AccPublic|AccStatic, "joined", "(IZ)Ljava/lang/Object;")
	code.AllocLocal("I")
	code.AllocLocal("Z")
	els, end = NewLabel(), NewJoin("Ljava/lang/Integer;")
	code.Local(ILOAD, 1)
	code.Jump(IFEQ, els)
	code.Op(ACONST_NULL)
	code.Checkcast("java/lang/Integer")
	code.Jump(GOTO, end)
	code.Place(els)
	code.Local(ILOAD, 0)
	code.Invoke(INVOKESTATIC, "java/lang/Integer", "valueOf", "(I)Ljava/lang/Integer;")
	code.MarkBox()
	code.Place(end)
	if got := code.BoxedPrim(0); got != "" {
		t.Errorf("BoxedPrim(0) = %q at a join with another path's value, want none", got)
	}
}
