package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/check"
)

// TestReturnValueMetadata compiles a library with
// -Xreturn-value-checker=check, by kc and by kotlinc (if found), and a
// program against each by kotlinc with the checker on: kotlinc must read
// the statuses kc writes into the library's metadata as it reads its own,
// so report the same unused return values of both, and kc must report
// them too, of either.
func TestReturnValueMetadata(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	tmp := t.TempDir()
	write := func(dir, name, src string) string {
		path := filepath.Join(tmp, dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	libSrcs := []string{
		write("lib", "must.kt", `@file:MustUseReturnValues
package lib
class C(val x: Int) {
    var y = 1
    fun f() = 1
    @IgnorableReturnValue fun g() = 1
    override fun toString() = "C"
    constructor() : this(1)
}
data class D(val a: Int)
enum class E { A }
fun top() = 1
val prop = 1
interface I { @IgnorableReturnValue fun i(): Int; fun j(): Int }
`),
		write("lib", "plain.kt", `package lib
fun plain() = 1
class P { fun p() = 1 }
`),
	}
	app := write("app", "main.kt", `import lib.*
fun main() {
    val c = C()
    C(1)
    c.x
    c.y
    c.f()
    c.g()
    c.toString()
    D(1)
    D(1).copy()
    D(1).component1()
    D(1).hashCode()
    E.A
    top()
    prop
    plain()
    P().p()
    listOf(1).forEach { top() }
}
class K : I { override fun i() = 1; override fun j() = 2 }
`)
	runKotlinc := func(args ...string) string {
		cmd := exec.Command(kotlinc, args...)
		// The JVM's notes of these would read as diagnostics.
		cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool {
			return strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") || strings.HasPrefix(e, "_JAVA_OPTIONS=")
		})
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("kotlinc %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	libKc := filepath.Join(tmp, "libkc")
	if err := Compile(libSrcs, Options{OutDir: libKc, Jobs: runtime.NumCPU(), ClassPath: []string{lib}, ModuleName: "lib", ReturnValues: check.ReturnValueCheck}); err != nil {
		t.Fatalf("kc: %v", err)
	}
	libK := filepath.Join(tmp, "libk")
	runKotlinc(append([]string{"-Xreturn-value-checker=check", "-module-name", "lib", "-d", libK}, libSrcs...)...)

	diag := regexp.MustCompile(`:(\d+:\d+): warning: (.*?)\.?$`)
	warnings := func(out string) []string {
		var ws []string
		for _, line := range strings.Split(out, "\n") {
			if m := diag.FindStringSubmatch(line); m != nil {
				ws = append(ws, m[1]+": "+m[2])
			}
		}
		slices.Sort(ws)
		return ws
	}
	want := warnings(runKotlinc("-Xreturn-value-checker=check", "-cp", libK, "-d", filepath.Join(tmp, "appk"), app))
	if len(want) < 10 {
		t.Fatalf("kotlinc reports too few warnings of its own library: %q", want)
	}
	got := warnings(runKotlinc("-Xreturn-value-checker=check", "-cp", libKc, "-d", filepath.Join(tmp, "appkc"), app))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("kotlinc against kc's library:\n%s\nagainst its own:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for name, dir := range map[string]string{"kc's": libKc, "kotlinc's": libK} {
		ws, err := CompileWarnings([]string{app}, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: []string{lib, dir}, ReturnValues: check.ReturnValueCheck})
		if err != nil {
			t.Fatalf("kc against %s library: %v", name, err)
		}
		var kc []string
		for _, w := range ws {
			kc = append(kc, fmt.Sprintf("%d:%d: %s", w.Pos.Line, w.Pos.Col, w.Msg))
		}
		slices.Sort(kc)
		if strings.Join(kc, "\n") != strings.Join(want, "\n") {
			t.Errorf("kc against %s library:\n%s\nwant:\n%s", name, strings.Join(kc, "\n"), strings.Join(want, "\n"))
		}
	}
}
