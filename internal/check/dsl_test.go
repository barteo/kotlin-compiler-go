package check

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// dslMarkerSrc has receivers marked by their class, A, and by their
// type, @M B, so a use meets the markers of both kinds.
const dslMarkerSrc = `
@DslMarker
@Target(AnnotationTarget.CLASS, AnnotationTarget.TYPE)
annotation class M

@M
class A {
    fun a() {}
}

class B {
    fun b() {}
}

fun outer(block: A.() -> Unit) = A().block()
fun inner(block: (@M B).() -> Unit) = B().block()
fun marked(block: (@M A).() -> Unit) = A().block()

fun f() {
    outer {
        inner {
            a()
            b()
            this@outer.a()
        }
    }
    inner {
        marked {
            b()
            a()
        }
    }
}
`

// checkDslMarkers checks dslMarkerSrc with classes of its own and
// returns the lines of its errors.
func checkDslMarkers(t *testing.T, cp *classpath.Path) []string {
	t.Helper()
	f, errs := syntax.Parse("t.kt", dslMarkerSrc)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		got = append(got, fmt.Sprintf("%d:%s", d.Pos.Line, d.Msg))
	}
	slices.Sort(got)
	return got
}

// A marker class is another symbol in each check of a process: the
// markers of a type are those of the check that reads them.
func TestDslMarkersAcrossChecks(t *testing.T) {
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open("", []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	want := []string{
		"22:'a' cannot be called in this context with an implicit receiver: use an explicit receiver if necessary",
		"29:'b' cannot be called in this context with an implicit receiver: use an explicit receiver if necessary",
	}
	for i := range 3 {
		if got := checkDslMarkers(t, cp); !slices.Equal(got, want) {
			t.Errorf("check %d: got %q, want %q", i, got, want)
		}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if got := checkDslMarkers(t, cp); !slices.Equal(got, want) {
				t.Errorf("concurrent check: got %q, want %q", got, want)
			}
		})
	}
	wg.Wait()
}

// A DSL marker of the program is one when files checked in parallel use
// it: its file's worker resolves the marker's own annotations, which
// keep their classes, while the others read them to tell it is a marker.
func TestDslMarkerInParallel(t *testing.T) {
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open("", []string{lib})
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	const n, markers = 32, 8
	var markerSrc, uses strings.Builder
	for m := range markers {
		fmt.Fprintf(&markerSrc, "@DslMarker\n@Target(AnnotationTarget.CLASS, AnnotationTarget.FUNCTION, AnnotationTarget.PROPERTY)\nannotation class M%d\n", m)
		fmt.Fprintf(&uses, "    @M%d val p%d = 1\n    @M%d fun f%d() {}\n", m, m, m, m)
	}
	for range 3 {
		var fs []*syntax.File
		for i := range n {
			src := fmt.Sprintf("class C%d {\n%s}\n", i, uses.String())
			if i == n/2 {
				src = markerSrc.String()
			}
			f, errs := syntax.Parse(fmt.Sprintf("f%d.kt", i), src)
			if len(errs) > 0 {
				t.Fatal(errs[0])
			}
			fs = append(fs, f)
		}
		ds, err := CheckOptions(context.Background(), fs, NewLibrary(cp), 8, nil, Options{Warnings: true})
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, d := range ds {
			if d.Name != "DSL_MARKER_APPLIED_TO_WRONG_TARGET" {
				t.Fatalf("%s:%d: %s", d.File, d.Pos.Line, d.Msg)
			}
			got[d.File] = true
		}
		if len(got) != n-1 {
			t.Fatalf("DSL_MARKER_APPLIED_TO_WRONG_TARGET in %d files, want %d", len(got), n-1)
		}
	}
}
