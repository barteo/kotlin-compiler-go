package classfile

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// relaid has the shape of a state machine whose dispatch Insert adds at
// its start once the code after it is done:
//
//	acc = 0
//	switch (k) { 1 -> second; 0, 2..7 -> first; else -> return -1 } // inserted
//	first:  while (acc < 3) acc += when (k) { 5 -> 4; 7 -> 2; else -> 1 }
//	        when (k) { 4, 5 -> {} } // a tableswitch, padded anew
//	        try { acc = 100 /* inserted, leading the try */; acc = acc * 10 / k }
//	        catch (e: ArithmeticException) { acc = -2 }
//	        return acc
//	second: return 42
//
// It also has an iconst_1; pop that Delete removes. It returns the code,
// the offset of the dispatch's insertion and the try's.
func relaid(c *Class) (code *Code, at, tryAt int) {
	code = c.NewMethod(AccPublic|AccStatic, "relaid", "(I)I")
	k := code.AllocLocal("I")
	acc := code.AllocLocal("I")
	code.Iconst(0)
	code.Local(ISTORE, acc)
	entry := []int{k, acc}
	at = code.Pos()
	first := code.NewFrameLabel(nil, entry)
	code.Place(first)
	code.Line(10)
	// The loop.
	top, body, exit, add := NewLabel(), NewLabel(), NewLabel(), NewLabel()
	code.Place(top)
	code.Local(ILOAD, acc)
	code.Iconst(3)
	code.Jump(IF_ICMPGE, exit)
	code.Place(body)
	code.Local(ILOAD, acc)
	code.Local(ILOAD, k)
	five, seven, other := NewLabel(), NewLabel(), NewLabel()
	code.LookupSwitch(other, []int32{5, 7}, []*Label{five, seven})
	for _, c := range []struct {
		l *Label
		n int32
	}{{five, 4}, {seven, 2}, {other, 1}} {
		code.Place(c.l)
		code.Iconst(c.n)
		code.Jump(GOTO, add)
	}
	code.Place(add)
	code.Op(IADD)
	code.Local(ISTORE, acc)
	code.Jump(GOTO, top)
	code.Place(exit)
	code.Line(11)
	dead := code.Pos()
	code.Iconst(1)
	code.Op(POP)
	// The tableswitch.
	join := NewLabel()
	code.Local(ILOAD, k)
	code.TableSwitch(4, join, []*Label{join, join})
	code.Place(join)
	// The try.
	code.Line(12)
	s := code.Snapshot()
	tryAt = code.Pos()
	code.Local(ILOAD, acc)
	code.Iconst(10)
	code.Op(IMUL)
	code.Local(ILOAD, k)
	code.Op(IDIV)
	code.Local(ISTORE, acc)
	tryEnd := code.Pos()
	done, catch := NewLabel(), NewLabel()
	code.Jump(GOTO, done)
	code.Catch(s, [][2]int{{tryAt, tryEnd}}, catch, "java/lang/ArithmeticException")
	code.Place(catch)
	code.Op(POP)
	code.Iconst(-2)
	code.Local(ISTORE, acc)
	code.Place(done)
	code.Local(ILOAD, acc)
	code.Op(IRETURN)
	second := code.NewFrameLabel(nil, entry)
	code.Place(second)
	code.Line(13)
	code.Iconst(42)
	code.Op(IRETURN)
	dflt := code.NewFrameLabel(nil, entry)
	code.Place(dflt)
	code.Iconst(-1)
	code.Op(IRETURN)

	code.Delete(dead, 2)
	code.Insert(tryAt, true, 0, func(s *Snippet) {
		s.Iconst(100)
		s.Local(ISTORE, acc)
	})
	code.Insert(at, false, 0, func(s *Snippet) {
		s.Local(ILOAD, k)
		s.TableSwitch(0, dflt, []*Label{first, second, first, first, first, first, first, first})
		s.Place(first)
	})
	code.Relayout()
	return code, at, tryAt
}

func TestRelayout(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "RelayoutTest", "java/lang/Object")
	code, at, tryAt := relaid(c)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	// The dispatch, at 3, is iload, a tableswitch padded to 8, and 8
	// targets: first starts after it.
	const dispatch = 2 + 1 + 2 + 12 + 4*8
	if code.buf[at+2] != TABLESWITCH {
		t.Fatalf("no tableswitch at %d: %v", at+2, code.buf[at:at+4])
	}
	lines := code.LineNumbers()
	if len(lines) == 0 || lines[0] != [2]int{at + dispatch, 10} {
		t.Errorf("lines %v, want line 10 at %d first", lines, at+dispatch)
	}
	// The try's handler covers the insertion that leads it.
	h := code.handlers[0]
	if code.buf[h.start] != BIPUSH || code.buf[h.start+1] != 100 {
		t.Errorf("handler from %d: %v, want the inserted bipush 100", h.start, code.buf[h.start:h.start+2])
	}
	if h.start <= tryAt {
		t.Errorf("handler from %d, not moved from %d", h.start, tryAt)
	}
	// The iconst_1; pop is gone, and the frames are in order.
	prev := -1
	for _, f := range code.frameList() {
		if f.pos <= prev {
			t.Errorf("frame at %d after %d", f.pos, prev)
		}
		prev = f.pos
	}
}

// TestRelayoutReplace replaces an instruction with a deletion and an
// insertion that leads the code there: the line at it is the insertion's.
func TestRelayoutReplace(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "RelayoutTest", "java/lang/Object")
	code := c.NewMethod(AccPublic|AccStatic, "replaced", "(I)I")
	k := code.AllocLocal("I")
	tmp := code.AllocLocal("I")
	code.Iconst(7)
	code.Line(5)
	at := code.Pos()
	code.Local(ISTORE, tmp)
	n := code.Pos() - at
	code.Line(6)
	code.Local(ILOAD, k)
	code.Op(IRETURN)
	code.Delete(at, n)
	code.Insert(at, true, 1, func(s *Snippet) { s.Op(POP) })
	code.Relayout()
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}
	if code.buf[at] != POP || code.buf[at+1] != ILOAD {
		t.Errorf("code from %d: %v, want pop, iload", at, code.buf[at:])
	}
	want := [][2]int{{at, 5}, {at + 1, 6}}
	if got := code.LineNumbers(); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("lines %v, want %v", got, want)
	}
}

// TestRelayoutVerify runs relaid on the JVM with full verification.
func TestRelayoutVerify(t *testing.T) {
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	c := NewClass(AccPublic|AccSuper, "RelayoutTest", "java/lang/Object")
	relaid(c)
	code := c.NewMethod(AccPublic|AccStatic, "main", "([Ljava/lang/String;)V")
	code.AllocLocal("[Ljava/lang/String;")
	for _, k := range []int32{0, 1, 5, 7, 9} {
		code.FieldInsn(GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		code.Iconst(k)
		code.Invoke(INVOKESTATIC, "RelayoutTest", "relaid", "(I)I")
		code.Invoke(INVOKEVIRTUAL, "java/io/PrintStream", "println", "(I)V")
	}
	code.Op(RETURN)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "RelayoutTest.class"), c.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(java, "-XX:-UsePerfData", "-Xverify:all", "-cp", dir, "RelayoutTest")
	cmd.Env = append(os.Environ(), "JAVA_TOOL_OPTIONS=", "_JAVA_OPTIONS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("java: %v\n%s", err, out)
	}
	if got := string(out); got != "-2\n42\n200\n142\n-1\n" {
		t.Errorf("output %q", got)
	}
}
