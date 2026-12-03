package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMissingClassInDefaultParameter checks the warning
// MISSING_DEPENDENCY_CLASS_IN_PARAMETER_WITH_DEFAULT_VALUE: a call, of a
// function or a constructor, that leaves out the argument of a parameter
// whose type's class isn't on the class path, a module that the callee's
// depends on, uses its default value, as kotlinc warns.
func TestMissingClassInDefaultParameter(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	tmp := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	compile := func(name string, cp []string, src string) string {
		out := filepath.Join(tmp, name+"-out")
		if err := Compile([]string{src}, Options{OutDir: out, Jobs: 1, ClassPath: cp, ModuleName: name}); err != nil {
			t.Fatalf("compile %s: %v", name, err)
		}
		return out
	}
	base := compile("base", []string{lib}, write("base.kt", "@JvmInline\nvalue class V(val value: String)\n"))
	mid := compile("mid", []string{lib, base}, write("mid.kt", `class C(val v: V = V("d"))
fun f(a: Int, v: V = V("d")) {}
`))
	use := write("use.kt", `fun main() {
    C()
    f(1)
}
`)
	warnings, err := CompileWarnings([]string{use}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: []string{lib, mid}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range warnings {
		got = append(got, w.Error())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"use.kt:2:5: warning: cannot access class 'V' in the parameter type when a default value", "use.kt:3:5: warning: cannot access class 'V'"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in:\n%s", want, all)
		}
	}
}
