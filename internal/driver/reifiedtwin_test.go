package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestReifiedTwinCast checks the copies of a library's object whose
// suspend member lacks a reified cast that its m$$forInline twin has, as
// kotlinc leaves the cast of a crossinline lambda's result out of the
// member: kc regenerates the class from the twin, and copies it with its
// twins where the type argument is a reified type parameter, which keeps
// the markers. A member with all of its twin's casts is copied.
func TestReifiedTwinCast(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	libSrc := write("Lib.kt", `package tw

interface S { suspend fun s(): Any? }
suspend fun one() = 1
inline fun <reified T> lost(x: Any?, crossinline f: () -> Any?): S = object : S {
    override suspend fun s(): Any? { val v = x as? T; one(); return listOf(v, f() as? T) }
}
inline fun <reified T> kept(crossinline f: () -> Any?): S = object : S {
    override suspend fun s(): Any? { one(); return f() as? T }
}
`)
	libOut := filepath.Join(dir, "lib")
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", lib, "-d", libOut, libSrc); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	cp := []string{libOut, lib}
	kept := write("Kept.kt", "import tw.*\n\nfun k(): S = kept<String> { 42 }\n")
	if err := Compile([]string{kept}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp}); err != nil {
		t.Errorf("kept: %v", err)
	}
	lost := write("Lost.kt", "import tw.*\n\nfun l(): S = lost<String>(\"s\") { 42 }\n")
	if err := Compile([]string{lost}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp}); err != nil {
		t.Errorf("lost: %v", err)
	}
	// The method of r, whose type argument is its own reified type
	// parameter, copies the class with its twins, as kotlinc's inliner
	// does, so that its copiers, kc or kotlinc, regenerate it with the
	// cast in turn.
	reified := write("Reified.kt", "package rr\n\nimport tw.*\n\ninline fun <reified R> r(): S = lost<R>(\"s\") { 42 }\n")
	rOut := filepath.Join(dir, "r")
	if err := Compile([]string{reified}, Options{OutDir: rOut, Jobs: 1, ClassPath: cp}); err != nil {
		t.Fatalf("reified: %v", err)
	}
	main := write("Main.kt", `import rr.*
import kotlin.coroutines.*

fun run(s: suspend () -> Any?): Any? {
    var res: Any? = null
    s.startCoroutine(Continuation(EmptyCoroutineContext) { res = it.getOrThrow() })
    return res
}

fun main() {
    println(run { r<String>().s() })
    println(run { r<Int>().s() })
}
`)
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	mcp := append([]string{rOut}, cp...)
	for _, by := range []string{"kc", "kotlinc"} {
		out := filepath.Join(dir, "main-"+by)
		if by == "kc" {
			err = Compile([]string{main}, Options{OutDir: out, Jobs: 1, ClassPath: mcp})
		} else if b, kerr := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", strings.Join(mcp, string(os.PathListSeparator)), "-d", out, main); kerr != nil {
			err = fmt.Errorf("%v\n%s", kerr, b)
		}
		if err != nil {
			t.Errorf("main by %s: %v", by, err)
			continue
		}
		cmd := exec.Command(java, "-Xverify:all", "-cp", strings.Join(append([]string{out}, mcp...), string(os.PathListSeparator)), "MainKt")
		cmd.Env = kotlincEnv(nil)
		got, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("main by %s: %v\n%s", by, err, got)
			continue
		}
		if want := "[s, null]\n[null, 42]\n"; string(got) != want {
			t.Errorf("main by %s printed:\n%s\nwant:\n%s", by, got, want)
		}
	}
}
