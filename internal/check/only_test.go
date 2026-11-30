package check

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// onlyLibrary returns a library of the standard library, or skips the
// test if there is none.
func onlyLibrary(t *testing.T) *Library {
	t.Helper()
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open("", []string{jar})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cp.Close() })
	return NewLibrary(cp)
}

// checkOnly checks srcs, by path, freshly parsed, with opts and, if only
// isn't "", only the file of that path, and returns their errors and
// warnings as text, and the files.
func checkOnly(t *testing.T, lib *Library, srcs map[string]string, only string, opts Options) ([]string, map[string]*syntax.File) {
	t.Helper()
	files := map[string]*syntax.File{}
	var fs []*syntax.File
	for _, path := range slices.Sorted(maps.Keys(srcs)) {
		f, errs := syntax.Parse(path, srcs[path])
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files[path] = f
		fs = append(fs, f)
	}
	if only != "" {
		opts.Only = map[*syntax.File]bool{files[only]: true}
	}
	ds, err := CheckOptions(context.Background(), fs, lib, 4, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%s:%d:%d %s %s", d.File, d.Pos.Line, d.Pos.Col, d.Name, d.Msg))
	}
	slices.Sort(out)
	return out, files
}

// sameOnly checks that each file of srcs checked alone with opts has the
// errors and warnings a check of every file reports of it, and returns
// the latter.
func sameOnly(t *testing.T, lib *Library, srcs map[string]string, opts Options) []string {
	t.Helper()
	all, _ := checkOnly(t, lib, srcs, "", opts)
	for path := range srcs {
		var want []string
		for _, d := range all {
			if strings.HasPrefix(d, path+":") {
				want = append(want, d)
			}
		}
		got, _ := checkOnly(t, lib, srcs, path, opts)
		if !slices.Equal(got, want) {
			t.Errorf("%s checked alone:\n got  %q\n want %q", path, got, want)
		}
	}
	return all
}

// opsSrc declares operators whose return types are omitted, which
// opsUseSrc calls in each way an operator is called.
const opsSrc = `package p

import kotlin.reflect.KProperty

class V(val x: Int) {
    operator fun plus(o: V) = V(x + o.x)
    operator fun minus(o: V) = V(x - o.x)
    operator fun times(k: Int) = V(x * k)
    operator fun rem(o: V) = V(x % o.x)
    operator fun unaryMinus() = V(-x)
    operator fun not() = x == 0
    operator fun inc() = V(x + 1)
    operator fun get(i: Int) = x + i
    operator fun invoke(s: String) = s.length + x
    operator fun contains(i: Int) = i < x
    operator fun compareTo(o: V) = x.compareTo(o.x)
    operator fun component1() = x
    operator fun component2() = "v$x"
    operator fun rangeTo(o: V) = VRange(this, o)
}

class VRange(val a: V, val b: V) {
    operator fun iterator() = VIter(a.x, b.x)
}

class VIter(var i: Int, val end: Int) {
    operator fun hasNext() = i <= end
    operator fun next() = V(i++)
}

class Grid {
    val cells = mutableMapOf<Int, String>()
    operator fun set(i: Int, s: String) = cells.put(i, s)
    operator fun get(i: Int) = cells[i] ?: ""
}

class Acc {
    var total = 0
}

operator fun Acc.plusAssign(k: Int) = Unit.also { total += k }

class Twice(val v: Int) {
    operator fun getValue(thisRef: Any?, p: KProperty<*>) = v * 2
}

class Provider(val v: Int) {
    operator fun provideDelegate(thisRef: Any?, p: KProperty<*>) = Twice(v)
}

fun twice(v: Int) = Provider(v)

operator fun String.times(n: Int) = this + n
operator fun V.div(k: Int) = V(x / k)
`

const opsUseSrc = `package q

import p.*

fun use(): String {
    val a = V(1)
    val b = V(2)
    val c = a + b - a * 3
    val d = -c
    val e = !d
    var f = a
    f++
    val g = a[1] + a("xy")
    val h = 3 in a
    val i = a < b
    val (j, k) = b
    var sum = 0
    for (v in a..b) sum += v.x
    val grid = Grid()
    grid[1] = "one"
    val l = grid[1].length
    val acc = Acc()
    acc += 2
    val m by twice(4)
    val n = "ab" * 2
    val o = b / 2
    return "$c $d $e $f $g $h $i $j ${k.length} $sum $l ${acc.total} ${m + 1} ${n.length} ${o.x}"
}

fun wrong() {
    val s: String = V(1) + V(2)
    val (x, y) = V(1)
    val u: Int = y
    for (v in V(1)..V(2)) {
        val w: String = v
    }
    val z: String = 1 in V(2)
    val r: String = V(1)[0]
    val t: String = Grid().set(1, "")
}
`

// TestLazyOperators checks that the operators of a file not checked,
// with LazyOperators, are inferred only if a checked file calls them, to
// the types inferring them all up front gives them: the checked file has
// the errors a check of every file reports of it.
func TestLazyOperators(t *testing.T) {
	lib := onlyLibrary(t)
	srcs := map[string]string{"ops.kt": opsSrc, "use.kt": opsUseSrc}
	all := sameOnly(t, lib, srcs, Options{Raw: true, Warnings: true, LazyOperators: true})
	mismatches := 0
	for _, d := range all {
		if !strings.HasPrefix(d, "use.kt:") || !strings.Contains(d, " INITIALIZER_TYPE_MISMATCH ") {
			t.Errorf("unexpected diagnostic %s", d)
		}
		mismatches++
	}
	if mismatches != 6 {
		t.Errorf("%d type mismatches in use.kt, want 6: %q", mismatches, all)
	}
	for _, lazy := range []bool{false, true} {
		_, files := checkOnly(t, lib, srcs, "use.kt", Options{LazyOperators: lazy})
		resolved := map[string]bool{}
		for _, d := range files["ops.kt"].Decls {
			if c, ok := d.(*syntax.ClassDecl); ok && c.Name == "V" {
				for _, m := range c.Members {
					if f, ok := m.(*syntax.FunDecl); ok {
						resolved[f.Name] = f.Sym.Resolved
					}
				}
			}
		}
		// rem isn't called: it is inferred up front only.
		if !resolved["plus"] || !resolved["component2"] || resolved["rem"] == lazy {
			t.Errorf("LazyOperators %v: inferred %v", lazy, resolved)
		}
	}
}

// The conflicts of conflictsSrcs, between the files of a package and
// within classes, which a class may inherit from another file's.
var conflictsSrcs = map[string]string{
	"base.kt": `package p

open class Base {
    fun <T> some(s: String): T = TODO()
}

interface A {
    fun a(arg: Int) {}
}

interface B {
    fun <T> a(arg: Int) {}
}

open class Bad {
    fun q(x: Int) {}
    fun q(x: Int) {}
}

fun dup(x: Int) {}
val shared = 1
class Twice
private fun priv(x: Int) {}
fun main() {}
`,
	"checked.kt": `package p

class Derived : Base() {
    fun some(s: String): Int = 1
}

interface C : A, B

class FromBad : Bad()

fun dup(x: Int) {}
val shared = 2
class Twice
fun priv(x: Int) {}
fun main() {}

class Own {
    fun h(x: Int) {}
    fun h(x: Int) {}
    fun f(x: List<String>) {}
    fun f(x: List<Int>) {}
    class Inner
    class Inner
}

data class Pair2(val a: Int, val b: Int) {
    fun component1(): Int = 0
}

fun top(x: Int) {}
fun top(x: Int) {}
`,
	"other.kt": `package r

fun z() {}
fun z() {}

class Y : p.Base() {
    fun some(s: String): Int = 1
}
`,
}

// TestConflictsOnly checks that a file checked alone has the conflicts
// a check of every file reports of it, though conflicts then looks only
// at the scopes of the file checked: with those of another file of its
// package, and with members it inherits from another file's classes.
func TestConflictsOnly(t *testing.T) {
	lib := onlyLibrary(t)
	all := sameOnly(t, lib, conflictsSrcs, Options{Raw: true, Warnings: true})
	// The conflicts that the file checked alone has, which the test is
	// about: kotlinc's names of them.
	want := map[string]int{
		"CONFLICTING_OVERLOADS":         8, // some, dup, h, component1 and top twice
		"CONFLICTING_INHERITED_MEMBERS": 1,
		"REDECLARATION":                 3, // shared, Inner twice
		"CLASSIFIER_REDECLARATION":      1,
		"CONFLICTING_JVM_DECLARATIONS":  2, // f, but not h nor top
	}
	got := map[string]int{}
	for _, d := range all {
		if path, rest, _ := strings.Cut(d, ":"); path == "checked.kt" {
			got[strings.Fields(rest)[1]]++
		}
	}
	for name, n := range want {
		if got[name] != n {
			t.Errorf("checked.kt: %d %s, want %d: %q", got[name], name, n, all)
		}
	}
}

// The operators of lazyEdgeSrcs' decl.kt, whose types use.kt's code
// compares without calling them: whether x op= y may also be x = x op y,
// which of the functions of a class's supertypes it has, and which bound
// of a type parameter a call of its member is of; and a property whose
// invoke a member extension shadows.
var lazyEdgeSrcs = map[string]string{
	"decl.kt": `package p

class W {
    operator fun plusAssign(x: Int) {}
    operator fun plus(x: Int) = "s"
}

class WArr {
    operator fun get(i: Int) = W()
    operator fun set(i: Int, w: W) {}
}

class Getter {
    operator fun invoke(i: Int) = 1
}

class A2 {
    val get = Getter()
}

interface I {
    operator fun get(i: Int): Any
}

open class B {
    open operator fun get(i: Int) = "s"
}

open class C : B()

class A3 : C(), I

interface P {
    operator fun plus(i: Int): Any
}

interface Q {
    operator fun plus(i: Int) = "s"
}
`,
	"use.kt": `package p

fun f() {
    var w = W()
    w += 1
    val arr = WArr()
    arr[0] += 1
}

operator fun A2.get(i: Int) = 0

fun g() {
    val s: String = A3()[0]
}

fun <T> h(x: T) where T : P, T : Q {
    val s: String = x + 1
}
`,
}

// TestLazyOperatorEdges checks the checked file of lazyEdgeSrcs alone,
// with LazyOperators, against a check of both files.
func TestLazyOperatorEdges(t *testing.T) {
	lib := onlyLibrary(t)
	all := sameOnly(t, lib, lazyEdgeSrcs, Options{Raw: true, Warnings: true, LazyOperators: true})
	want := []string{"use.kt:10:10 EXTENSION_FUNCTION_SHADOWED_BY_MEMBER_PROPERTY_WITH_INVOKE extension is shadowed by a member property get with an invoke operator"}
	if !slices.Equal(all, want) {
		t.Errorf("got %q, want %q", all, want)
	}
}
