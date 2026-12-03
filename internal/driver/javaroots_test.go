package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJavaSourceRoots checks that the Kotlin code sees a class of a Java
// source root only in the file its name puts it in, as kotlinc does with
// -Xjava-source-roots: another class of the file is missing, and so is
// every class of a file outside its package's directory. Given as files,
// all of them are there.
func TestJavaSourceRoots(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	root := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a := write("A.java", `public class A {
    public B b() { return null; }
}
class B { public void bar() {} }
`)
	c := write("C.java", "class D { public void baz() {} }\n")
	j := write("J.java", "package p;\npublic class J { public static void f() {} }\n")
	q := write("q/Q.java", "package q;\npublic class Q { public static void g() {} }\n")
	main := write("main.kt", `fun main(x: A) {
    x.b().bar()
    D().baz()
    p.J.f()
    q.Q.g()
}
`)
	opts := Options{OutDir: t.TempDir(), ClassPath: []string{lib}, JavaSourceRoots: []string{root}}
	err := Compile([]string{main}, opts)
	if err == nil {
		t.Fatal("compiled; want errors")
	}
	got := err.Error()
	for _, want := range []string{
		"main.kt:2:8: cannot access class 'B'",
		"main.kt:2:11: unresolved reference: bar",
		"main.kt:3:5: unresolved reference: D",
		"main.kt:4:5: unresolved reference: p",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "main.kt:5") {
		t.Errorf("q.Q, in its package's directory, not found:\n%s", got)
	}

	opts.JavaSourceRoots = nil
	opts.OutDir = t.TempDir()
	if err := Compile([]string{a, c, j, q, main}, opts); err != nil {
		t.Errorf("given as files: %v", err)
	}
}
