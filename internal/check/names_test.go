package check

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/names"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// TestFileNames checks that a file's table of names gives each name its
// own facts, which stay where they are as the table grows.
func TestFileNames(t *testing.T) {
	var table fileNames
	const n = 5000
	facts := make([]*nameFacts, n)
	for i := range facts {
		id := names.Of(fmt.Sprintf("fileNames%d", i))
		facts[i] = table.find(id)
		if facts[i].id != id || facts[i].have != 0 {
			t.Fatalf("name %d: new facts %+v", i, *facts[i])
		}
		facts[i].have = factTopVar
	}
	for i := range facts {
		if f := table.find(names.Of(fmt.Sprintf("fileNames%d", i))); f != facts[i] {
			t.Fatalf("name %d: its facts moved", i)
		}
	}
	if table.n != n {
		t.Errorf("%d names in the table, want %d", table.n, n)
	}
}

// TestPkgSet checks that a set of packages holds those after its
// fifteenth as one.
func TestPkgSet(t *testing.T) {
	var s pkgSet
	for _, i := range []int{0, 3, 20} {
		s |= 1 << min(i, 15)
	}
	for i, want := range map[int]bool{0: true, 1: false, 3: true, 14: false, 15: true, 16: true, 20: true, 40: true} {
		if s.has(i) != want {
			t.Errorf("has(%d) = %v, want %v", i, !want, want)
		}
	}
	if pkgSet(0).has(16) {
		t.Error("the empty set has package 16")
	}
}

// TestNameFacts checks the lookups that a file answers by what it knows
// of a name (noAlias, noTopExts) where the name is declared in each of
// the places they must know: a typealias of an inner class called as a
// constructor on a receiver, and an extension function, in another file
// of the package, behind a star import, imported under another name,
// nested in a class and in a local class, and in the default imports.
func TestNameFacts(t *testing.T) {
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
	srcs := []struct{ name, src string }{
		{"a.kt", `package p

class Outer {
    inner class Inner(val n: Int)
}

typealias Made = Outer.Inner

fun String.shout(): String = uppercase() + "!"
`},
		{"q.kt", `package q

import p.Outer

typealias Star = Outer.Inner
typealias Named = Outer.Inner

fun Outer.viaStar(): Int = 1
fun Outer.viaName(): Int = 2
`},
		{"use.kt", `package p

import q.*
import q.Named as Renamed
import q.viaName as renamedFun

class Holder {
    typealias Nested = Outer.Inner

    fun f(o: Outer): Int = o.Nested(1).n
}

fun use(o: Outer): Int {
    val a = o.Made(1).n
    val b = o.Star(2).n
    val c = o.Renamed(3).n
    val d = o.viaStar() + o.renamedFun()
    val e = "x".shout().length + " y ".trim().length
    return a + b + c + d + e
}

fun wrong(o: Outer) {
    o.Missing(1) // UNRESOLVED_REFERENCE
    o.Named(3)   // UNRESOLVED_REFERENCE: imported as Renamed
    o.viaName()  // UNRESOLVED_REFERENCE: imported as renamedFun
    o.missing()  // UNRESOLVED_REFERENCE
}

fun local(o: Outer): Int {
    val before = o.Made(1).n
    class L {
        typealias T = Outer.Inner

        fun g(o: Outer) = o.T(1).n
    }
    return before + L().g(o)
}
`},
	}
	want := "use.kt:23:UNRESOLVED_REFERENCE use.kt:24:UNRESOLVED_REFERENCE use.kt:25:UNRESOLVED_REFERENCE use.kt:26:UNRESOLVED_REFERENCE"
	// The files in each order: what a file knows of a name mustn't
	// depend on which file asked first.
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}} {
		for _, jobs := range []int{1, 3} {
			var files []*syntax.File
			for _, i := range order {
				f, errs := syntax.Parse(srcs[i].name, srcs[i].src)
				if len(errs) > 0 {
					t.Fatal(errs[0])
				}
				files = append(files, f)
			}
			ds, err := CheckOptions(context.Background(), files, NewLibrary(cp), jobs, nil, Options{})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range ds {
				if !d.IsWarning() {
					got = append(got, fmt.Sprintf("%s:%d:%s", d.File, d.Pos.Line, d.Name))
				}
			}
			sort.Strings(got)
			if s := strings.Join(got, " "); s != want {
				t.Errorf("files %v, %d jobs:\ngot  %s\nwant %s", order, jobs, s, want)
			}
		}
	}
}
