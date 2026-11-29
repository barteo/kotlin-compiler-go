package check

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// TestScheduleLinear checks that complete's schedule computes each
// bound's substitution a bounded number of times: a call with n nested
// generic calls, as listOf(listOf(X), listOf(X, Y), ...) of n elements,
// has about n+1 variables, and recomputing every variable before each
// fix made checking it quadratic in n.
func TestScheduleLinear(t *testing.T) {
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jdk, err := classpath.FindJDK()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open(jdk, []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	memos := func(fn string, n int) int {
		var b strings.Builder
		b.WriteString("const val X = \"x\"\nconst val Y = \"y\"\nval a = " + fn + "(\n")
		for i := range n {
			if i%2 == 0 {
				fmt.Fprintf(&b, "\t%s(X),\n", fn)
			} else {
				fmt.Fprintf(&b, "\t%s(X, Y),\n", fn)
			}
		}
		b.WriteString(")\n")
		f, errs := syntax.Parse("t.kt", b.String())
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		most := 0
		schedDone = func(st *schedule) { most = max(most, st.nmemos) }
		defer func() { schedDone = nil }()
		ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(ds) > 0 {
			t.Fatalf("%s of %d: %s", fn, n, ds[0].Msg)
		}
		return most
	}
	for _, fn := range []string{"listOf", "arrayOf"} {
		small, large := memos(fn, 200), memos(fn, 800)
		t.Logf("%s: %d bound memos for 200 elements, %d for 800", fn, small, large)
		// About 4x for 4x the elements; 16x if quadratic.
		if large > 6*small {
			t.Errorf("%s: %d bound memos for 200 elements, %d for 800", fn, small, large)
		}
	}
}
