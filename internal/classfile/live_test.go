package classfile

import (
	"slices"
	"testing"
)

// TestLiveness checks the locals live around a loop, one of them in a
// slot past the first word of a set:
//
//	a = 1; b = 2; far = 3
//	while (n > 0) { n--; a }
//	far
func TestLiveness(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "LiveTest", "java/lang/Object")
	code := c.NewMethod(AccPublic|AccStatic, "f", "(I)V")
	code.TraceLiveness()
	n := code.AllocLocal("I")
	a := code.AllocLocal("I")
	b := code.AllocLocal("I")
	for range 70 {
		code.AllocLocal("I")
	}
	far := code.AllocLocal("I")
	start := code.Pos()
	code.Iconst(1)
	code.Local(ISTORE, a)
	code.Iconst(2)
	code.Local(ISTORE, b)
	code.Iconst(3)
	code.Local(ISTORE, far)
	top, exit := NewLabel(), NewLabel()
	code.Place(top)
	head := code.Pos()
	code.Local(ILOAD, n)
	code.Jump(IFLE, exit)
	code.Iinc(n, -1)
	code.Local(ILOAD, a)
	code.Op(POP)
	back := code.Pos()
	code.Jump(GOTO, top)
	code.Place(exit)
	after := code.Pos()
	code.Local(ILOAD, far)
	code.Op(POP)
	end := code.Pos()
	code.Op(RETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at        string
		pos, slot int
		slotName  string
		want      bool
	}{
		{"the start", start, n, "n", true},
		{"the start", start, a, "a", false},
		{"the start", start, far, "far", false},
		{"the loop's head", head, n, "n", true},
		{"the loop's head", head, a, "a", true},
		{"the loop's head", head, b, "b", false},
		{"the loop's head", head, far, "far", true},
		{"the jump back", back, a, "a", true},
		{"the jump back", back, far, "far", true},
		{"the loop's exit", after, n, "n", false},
		{"the loop's exit", after, a, "a", false},
		{"the loop's exit", after, far, "far", true},
		{"the return", end, far, "far", false},
	} {
		if got := code.LiveAt(tc.pos, tc.slot); got != tc.want {
			t.Errorf("%s live at %s: %v, want %v", tc.slotName, tc.at, got, tc.want)
		}
	}
}

// TestWritten checks that a class tells whether it has been written.
func TestWritten(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "WrittenTest", "java/lang/Object")
	if c.Written() {
		t.Error("written before Bytes")
	}
	c.Bytes()
	if !c.Written() {
		t.Error("not written after Bytes")
	}
}

// TestPreceding checks the marks that precede others: points a and b in a
// loop, b only on one branch, after a start mark s,
//
//	s; while (n > 0) { a; if (n == 1) { b }; n-- }
//
// a follows s, itself and b; b follows a.
func TestPreceding(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "PrecedingTest", "java/lang/Object")
	code := c.NewMethod(AccPublic|AccStatic, "f", "(I)V")
	code.TraceLiveness()
	n := 0
	s := code.TraceMark()
	top, exit, skip := NewLabel(), NewLabel(), NewLabel()
	code.Place(top)
	code.Local(ILOAD, n)
	code.Jump(IFLE, exit)
	aBegin := code.TraceMark()
	code.Local(ILOAD, n)
	code.Op(POP)
	aEnd := code.TraceMark()
	code.Local(ILOAD, n)
	code.Iconst(1)
	code.Jump(IF_ICMPNE, skip)
	bBegin := code.TraceMark()
	code.Local(ILOAD, n)
	code.Op(POP)
	bEnd := code.TraceMark()
	code.Place(skip)
	code.Iinc(n, -1)
	code.Jump(GOTO, top)
	code.Place(exit)
	code.Op(RETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	got := code.Preceding([]int{aBegin, bBegin}, []int{s, aEnd, bEnd})
	want := [][]int{{0, 1, 2}, {1}}
	for i := range want {
		g := append([]int(nil), got[i]...)
		slices.Sort(g)
		if !slices.Equal(g, want[i]) {
			t.Errorf("point %d: predecessors %v, want %v", i, g, want[i])
		}
	}
}
