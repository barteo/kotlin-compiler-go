package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestRecoveredKept compiles programs with syntax errors whose recovery
// keeps, as kotlinc's raw FIR builder does, what is around them, and
// checks the names of the errors kc reports besides the syntax errors,
// each the one kotlinc 2.5 reports on that line.
func TestRecoveredKept(t *testing.T) {
	if _, err := classpath.FindJDK(); err != nil {
		t.Skip(err) // the files are checked only with a class path
	}
	lib, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// A type parameter list without its '>': the class and its
		// parameters are kept, so the declaration after the error,
		// which psi puts at the top level, is checked.
		{"type parameter list without '>'", `open class R<'T1> {
    open fun f(p0: Int): T1 =
        R<T1>().f(1)
}
`, []string{"2 UNRESOLVED_REFERENCE", "3 UNRESOLVED_REFERENCE", "3 UNRESOLVED_REFERENCE"}},
		// An error after the code recovery left out on its line, in
		// code it kept, is reported.
		{"error after what is left out", `class B() {
    private inner class C: super.@Q() {
    }
}
`, []string{"2 FUNCTION_DECLARATION_WITH_NO_NAME", "2 UNRESOLVED_REFERENCE"}},
		// A selector missing after names only: the names are a value.
		{"selector missing after names", `enum class E { A }
fun g(s: String) {
    val e = E.
    val k = kotlin.collections.
    val u = Unknown.
    val l = s.
}
`, []string{"3 NO_COMPANION_OBJECT", "4 EXPRESSION_EXPECTED_PACKAGE_FOUND", "5 UNRESOLVED_REFERENCE"}},
		// A property's initializer followed by what psi takes for a
		// declaration: the property is kept.
		{"accessor expected", `interface I { fun foo() }
val o = data object : I {
    override fun foo() {}
}
`, []string{"2 UNRESOLVED_REFERENCE"}},
		// A type after an argument, which FIR leaves out of the call.
		{"type after an argument", "fun h(x: Int) = x\nval t = h(c: Int)\n", []string{"2 UNRESOLVED_REFERENCE"}},
		// A type argument list cut short by the end of the file: the
		// nested class, kept, is found, and its supertype, W<error>,
		// checked, as kotlinc does.
		{"type arguments at the end of the file", `class W<V
{
    val n = N()
    class N : W<`, []string{"4 FINAL_SUPERTYPE", "4 SUPERTYPE_NOT_INITIALIZED"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "r.kt")
			if err := os.WriteFile(src, []byte(tc.src), 0o644); err != nil {
				t.Fatal(err)
			}
			var stderr strings.Builder
			if code, _ := compile([]string{"-features", "-cp", lib, "-d", filepath.Join(dir, "out"), src}, &stderr, nil); code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			var got []string
			for _, line := range strings.Split(stderr.String(), "\n") {
				if f := strings.Split(line, "\t"); len(f) > 3 && f[2] == "error" && f[3] != "SYNTAX" {
					l, _, _ := strings.Cut(f[1], ":")
					got = append(got, l+" "+f[3])
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got  %v\nwant %v\noutput:\n%s", got, tc.want, stderr.String())
			}
		})
	}
}
