package driver

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestJavaSourceShadowsClassPath compiles a program whose Java sources
// have a class of the name of a class of the class path, p.X, with a
// member of its own: the class path's signatures and supertypes that name
// p.X, of a Java class file and of a Kotlin library's metadata, name the
// program's class, as kotlinc's do.
func TestJavaSourceShadowsClassPath(t *testing.T) {
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	std := stdlib()
	if std == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	jlib, klib, out := filepath.Join(dir, "jlib"), filepath.Join(dir, "klib"), filepath.Join(dir, "out")
	if b, err := exec.Command(javac, "-d", jlib,
		write("libsrc/p/X.java", "package p;\npublic class X { public String name() { return \"lib\"; } }\n"),
		write("libsrc/p/Factory.java", "package p;\npublic class Factory {\n    public static X make() { return new X(); }\n    public static String describe(X x) { return x.name(); }\n}\n"),
		write("libsrc/p/Sub.java", "package p;\npublic class Sub extends X {}\n"),
		write("libsrc/p/Shadowed.java", "package p;\npublic class Shadowed {}\n"),
	).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, b)
	}
	if err := Compile([]string{write("klib/k.kt", `package q

import p.X

fun makeX(): X = X()
fun <T : X> first(xs: List<T>): T = xs[0]
open class KSub : X()
class Holder(val x: X)
interface Maker { fun make(): X }
`)}, Options{OutDir: klib, Jobs: 1, ClassPath: []string{std, jlib}, ModuleName: "klib"}); err != nil {
		t.Fatalf("compile library: %v", err)
	}
	x := write("app/p/X.java", "package p;\npublic class X {\n    public String name() { return \"src\"; }\n    public String extra() { return \"extra\"; }\n}\n")
	main := write("app/main.kt", `import p.*
import q.*

class M : Maker { override fun make(): X = X() }

fun take(x: X) = x.extra()

fun main() {
    val x: X = Factory.make()
    println(x.extra())
    println(Factory.describe(X()))
    println(Sub().extra())
    println(makeX().extra())
    println(first(listOf(X())).extra())
    println(KSub().extra())
    println(Holder(X()).x.extra())
    println(M().make().extra())
    println(take(KSub()))
    println(Shadowed().extra())
}
`)
	// A Kotlin class of the name of a class of the class path too, which
	// takes its place.
	other := write("app/p/Shadowed.kt", "package p\n\nclass Shadowed : Sub()\n")
	if err := Compile([]string{main, other, x}, Options{OutDir: out, Jobs: 1, ClassPath: []string{std, jlib, klib}}); err != nil {
		t.Fatalf("compile program: %v", err)
	}
	cp := strings.Join([]string{out, klib, jlib, std}, string(os.PathListSeparator))
	if b, err := exec.Command(javac, "-cp", cp, "-d", out, x).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, b)
	}
	cmd := exec.Command(java, "-Xverify:all", "-cp", cp, "MainKt")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("java: %v\n%s", err, stderr.String())
	}
	if want := "extra\nsrc\nextra\nextra\nextra\nextra\nextra\nextra\nextra\nextra\n"; stdout.String() != want {
		t.Errorf("got %q, want %q", stdout.String(), want)
	}
}

// TestDuplicateClassJavaSignature compiles against two classes d.Box of
// different modules, Kotlin's Box<T> first and Java's Box<K, V>: a Java
// method of the second module that returns a Box<String, Integer> gives
// the first class, with the arguments it has parameters for, as K2's Java
// types do, Box<String!>.
func TestDuplicateClassJavaSignature(t *testing.T) {
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	std := stdlib()
	if std == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := Compile([]string{write("a/Box.kt", "package d\n\nclass Box<T>(val t: T) { fun one(): T = t }\n")},
		Options{OutDir: a, Jobs: 1, ClassPath: []string{std}, ModuleName: "a"}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(javac, "-d", b,
		write("bsrc/d/Box.java", "package d;\npublic class Box<K, V> { public K key() { return null; } }\n"),
		write("bsrc/d/J.java", "package d;\npublic class J { public static Box<String, Integer> make() { return new Box<>(); } }\n"),
	).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	main := write("main.kt", "import d.*\n\nfun main() {\n    val b = J.make()\n    val s: String = b.one()\n    val i: Int = b.one()\n    b.key()\n}\n")
	err = Compile([]string{main}, Options{OutDir: filepath.Join(dir, "out"), Jobs: 1, ClassPath: []string{std, a, b}})
	want := main + ":6:20: type mismatch: inferred type is String! but Int was expected\n" + main + ":7:7: unresolved reference: key"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want the errors of K2's Box<String!>", err)
	}
}
