package inline

import (
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestFolded folds File.bufferedReader's name$default body under the masks
// of calls that omit some of its arguments: (File, Charset, int, int mask,
// Object marker), whose default values are charset's, then bufferSize's.
func TestFolded(t *testing.T) {
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open("", []string{jar})
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	data, err := cp.Bytes("kotlin/io/FilesKt__FileReadWriteKt")
	if err != nil {
		t.Fatal(err)
	}
	read := func(name, desc string) (*cf.Method, error) { return cf.ReadMethod(data, name, desc) }
	m, err := read("bufferedReader$default", "(Ljava/io/File;Ljava/nio/charset/Charset;IILjava/lang/Object;)Ljava/io/BufferedReader;")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Analyze(m, read)
	if err != nil {
		t.Fatal(err)
	}
	if b.Folded(nil) != nil {
		t.Error("a body without masks folds")
	}
	var tests []int
	for i, in := range b.Insns {
		if in.Op == cf.IFEQ && i > 0 && b.Insns[i-1].Op == cf.IAND {
			tests = append(tests, i)
		}
	}
	if len(tests) != 2 {
		t.Fatalf("found %d tests of the mask, want 2", len(tests))
	}
	end := len(b.Insns) - 1

	// The charset omitted, bufferSize passed: the first test falls into
	// charset's default value, the second jumps past bufferSize's, which
	// is never reached, so it needs no goto.
	f := b.Folded(map[int]int32{3: 1})
	if f == nil {
		t.Fatal("the body doesn't fold")
	}
	if jumps, ok := f.Tests[tests[0]]; !ok || jumps {
		t.Errorf("charset's test: folded %v, jumps %v; want a fall-through", ok, jumps)
	}
	if jumps, ok := f.Tests[tests[1]]; !ok || !jumps || !f.Elided[tests[1]] {
		t.Errorf("bufferSize's test: folded %v, jumps %v, elided %v; want an elided jump", ok, jumps, f.Elided[tests[1]])
	}
	if f.Reached[tests[1]+1] {
		t.Error("bufferSize's default value is reached")
	}
	if !f.Skip[tests[0]-3] || !f.Skip[tests[0]-1] {
		t.Error("the test's iload and iand aren't skipped")
	}
	if !f.Assigned(end, 1) || f.Assigned(end, 2) {
		t.Errorf("assigned at the end: charset %v, bufferSize %v; want true, false", f.Assigned(end, 1), f.Assigned(end, 2))
	}
	for _, slot := range []int{1, 3, 4} {
		if b.LoadsUnassigned(f, slot) {
			t.Errorf("slot %d is read before the copy stores it", slot)
		}
	}
	if !b.LoadsUnassigned(f, 2) {
		t.Error("the passed bufferSize isn't read")
	}
	if !b.StoresReached(f, 1) || b.StoresReached(f, 2) {
		t.Errorf("stores reached: charset %v, bufferSize %v; want true, false", b.StoresReached(f, 1), b.StoresReached(f, 2))
	}

	// Both omitted: both tests fall into the default values.
	f = b.Folded(map[int]int32{3: 3})
	if f == nil || f.Tests[tests[0]] || f.Tests[tests[1]] || !f.Assigned(end, 2) {
		t.Error("both omitted: a test jumps, or bufferSize isn't assigned")
	}
	if b.Folded(map[int]int32{3: 3}) != f {
		t.Error("a fold isn't cached")
	}
}
