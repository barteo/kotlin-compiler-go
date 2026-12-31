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
// =check and =full against those kotlinc 2.5.0 reports of the files of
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

// TestReturnValuePositions checks the positions and messages of the
// return value checker's warnings against kotlinc 2.5.0's (as its
// command line prints them): an operand in parentheses moves some of
// them to its (, but not all, and not parentheses around the statement.
func TestReturnValuePositions(t *testing.T) {
	src := `class C { operator fun get(i: Int) = i; fun f() = 1; val p = 2; val g = { 1 }; operator fun plus(o: C) = this }
fun h(): () -> Int = { 1 }
fun s(): String = "a"
fun top() = 1
fun u(f: (Int) -> Unit) {}
fun t(c: C, l: List<Int>, fn: () -> Int) {
    top()
    1 < 2
    (c)[0]
    ((c))[0]
    ((c)[0])
    (c[0])
    l[(0)]
    (l)[0] + 1
    (fn)()
    ((fn))()
    (h())()
    h()()
    (c.g)()
    (c).g()
    (c).f()
    (c).p
    (c) + c
    (s())::class
    (c.f())::class
    u { top() }
}
interface I { @IgnorableReturnValue fun i(): Int }
@MustUseReturnValues
class K : I { override fun i() = 1 }
`
	want := []string{
		"7:5 RETURN_VALUE_NOT_USED unused return value of 'top'.",
		"8:7 RETURN_VALUE_NOT_USED unused return value.",
		"9:5 RETURN_VALUE_NOT_USED unused return value of 'get'.",
		"10:5 RETURN_VALUE_NOT_USED unused return value of 'get'.",
		"11:6 RETURN_VALUE_NOT_USED unused return value of 'get'.",
		"12:6 RETURN_VALUE_NOT_USED unused return value of 'get'.",
		"13:5 RETURN_VALUE_NOT_USED unused return value of 'get'.",
		"14:12 RETURN_VALUE_NOT_USED unused return value of 'plus'.",
		"15:5 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"16:5 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"17:5 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"18:5 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"19:5 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"20:9 RETURN_VALUE_NOT_USED unused return value of 'invoke'.",
		"21:9 RETURN_VALUE_NOT_USED unused return value of 'f'.",
		"22:9 RETURN_VALUE_NOT_USED unused return value of 'p'.",
		"23:9 RETURN_VALUE_NOT_USED unused return value of 'plus'.",
		"24:5 RETURN_VALUE_NOT_USED unused return value.",
		"25:5 RETURN_VALUE_NOT_USED unused return value.",
		"26:9 RETURN_VALUE_NOT_USED_COERCION unused return value of 'top'. It was coerced to 'Unit' due to a functional parameter type.",
		"30:28 OVERRIDING_IGNORABLE_WITH_MUST_USE method 'i' is located in a scope marked as '@MustUseReturnValues', but marked as '@IgnorableReturnValue' in parent type 'I' or its supertypes. Overriding ignorable methods with must-use methods is a semantically incorrect change. Consider marking 'i' as '@IgnorableReturnValue'.",
	}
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
	f, errs := syntax.Parse("t.kt", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	ds, err := CheckOptions(context.Background(), []*syntax.File{f}, NewLibrary(cp), 1, nil, Options{Warnings: true, ReturnValues: ReturnValueFull})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range ds {
		got = append(got, fmt.Sprintf("%d:%d %s %s", d.Pos.Line, d.Pos.Col, d.Name, d.Msg))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestReturnValueCheckerDisabled checks that the disabled checker
// reports no unused return value, and that the annotations only it reads
// aren't errors, the checker being stable.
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
	if len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

// TestReturnValueStatuses checks the statuses kc computes for source
// declarations, which it writes into their metadata, against those
// kotlinc 2.5.0 writes of the same source in each mode.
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
