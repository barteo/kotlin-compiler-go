package check

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// TestReturnValueChecker checks the warnings of -Xreturn-value-checker
// =check and =full against those kotlinc 2.4.21 reports of the files of
// testdata/returnvalue: each line ends with a comment naming its
// warnings, prefixed full: if only full mode reports them.
func TestReturnValueChecker(t *testing.T) {
	files, _ := filepath.Glob("testdata/returnvalue/*.kt")
	if len(files) == 0 {
		t.Fatal("no test files")
	}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, mode := range []ReturnValueMode{ReturnValueCheck, ReturnValueFull} {
			t.Run(filepath.Base(file)+"/"+mode.String(), func(t *testing.T) {
				var want []string
				for i, line := range strings.Split(string(b), "\n") {
					_, names, ok := strings.Cut(line, " // ")
					if !ok || strings.HasPrefix(line, "//") {
						continue
					}
					for _, n := range strings.Fields(names) {
						if full, ok := strings.CutPrefix(n, "full:"); ok {
							if mode != ReturnValueFull {
								continue
							}
							n = full
						}
						want = append(want, fmt.Sprintf("%d:%s", i+1, n))
					}
				}
				sort.Strings(want)
				got := slices.Compact(checkWarningsWith(t, string(b), Options{Warnings: true, ReturnValues: mode}))
				if strings.Join(got, " ") != strings.Join(want, " ") {
					t.Errorf("got  %v\nwant %v", got, want)
				}
			})
		}
	}
}

// TestReturnValueCheckerDisabled checks that the disabled checker, the
// default, reports no unused return value, and that the annotations only
// the checker reads are errors.
func TestReturnValueCheckerDisabled(t *testing.T) {
	b, err := os.ReadFile("testdata/returnvalue/b.kt")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range checkWarnings(t, string(b)) {
		if strings.Contains(d, "RETURN_VALUE") {
			t.Errorf("disabled checker reported %s", d)
		}
	}
	got := checkWarnings(t, `@file:MustUseReturnValues
package p
@MustUseReturnValues class C { @IgnorableReturnValue fun f() = 1 }
fun g() = 1
fun h() { g() }
`)
	if want := []string{"1:error", "3:error", "3:error"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestReturnValueStatuses checks the statuses kc computes for source
// declarations, which it writes into their metadata, against those
// kotlinc 2.4.21 writes of the same source in each mode.
func TestReturnValueStatuses(t *testing.T) {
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
	const plain = `package p
interface I { @IgnorableReturnValue fun i(): Int }
class C(val x: Int) : I {
    var y = 1
    fun f() = 1
    override fun i() = 2
    override fun toString() = "C"
    constructor() : this(1)
}
data class D(val a: Int)
fun top() = 1
`
	const annotated = `@file:MustUseReturnValues
package p
class C(val x: Int) {
    fun f() = 1
    @IgnorableReturnValue fun g() = 1
}
fun top() = 1
`
	// The statuses: 0 unspecified, 1 must-use, 2 ignorable.
	for _, tc := range []struct {
		src  string
		mode ReturnValueMode
		want string
	}{
		// Disabled, the annotation is an error and computes nothing.
		{plain, ReturnValueDisable, "C.<init>:0 C.f:0 C.i:0 C.toString:1 C.x:0 C.y:0 D.<init>:0 D.a:0 D.component1:0 D.copy:0 I.i:0 top:0"},
		{plain, ReturnValueCheck, "C.<init>:0 C.f:0 C.i:2 C.toString:1 C.x:0 C.y:0 D.<init>:0 D.a:0 D.component1:0 D.copy:0 I.i:2 top:0"},
		{plain, ReturnValueFull, "C.<init>:1 C.f:1 C.i:2 C.toString:1 C.x:1 C.y:1 D.<init>:1 D.a:1 D.component1:1 D.copy:1 I.i:2 top:1"},
		{annotated, ReturnValueCheck, "C.<init>:1 C.f:1 C.g:2 C.x:1 top:1"},
	} {
		t.Run(tc.mode.String(), func(t *testing.T) {
			f, errs := syntax.Parse("t.kt", tc.src)
			if len(errs) > 0 {
				t.Fatal(errs[0])
			}
			ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{ReturnValues: tc.mode})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range ds {
				if !d.IsWarning() && tc.mode != ReturnValueDisable {
					t.Fatalf("error: %v", d)
				}
			}
			if got := strings.Join(sourceStatuses(f), " "); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// sourceStatuses lists the statuses of f's declarations and of the
// members its classes synthesize but equals, hashCode and toString, as
// "Class.name:status", sorted. A class's secondary constructors aren't
// listed.
func sourceStatuses(f *syntax.File) []string {
	var out []string
	fun := func(prefix string, s *types.FunSym) {
		out = append(out, fmt.Sprintf("%s%s:%d", prefix, s.Name, s.ReturnValue))
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.FunDecl:
			fun("", d.Sym)
		case *syntax.PropDecl:
			out = append(out, fmt.Sprintf("%s:%d", d.Name, d.Sym.ReturnValue))
		case *syntax.ClassDecl:
			cls := d.Sym
			p := cls.DisplayName() + "."
			if cls.Ctor != nil && !cls.Interface {
				fun(p, cls.Ctor)
			}
			for _, fs := range cls.Methods {
				for _, s := range fs {
					fun(p, s)
				}
			}
			for _, v := range cls.Props {
				out = append(out, fmt.Sprintf("%s%s:%d", p, v.Name, v.ReturnValue))
			}
		}
	}
	sort.Strings(out)
	return out
}
