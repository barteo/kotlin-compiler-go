package driver

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestReifiedTemplates compiles a program against a library of kotlinc's
// whose inline functions have reified type parameters, with kc and with
// kotlinc, and compares what they write: the copies of the functions keep
// their lines and markers, as kotlinc's do; the lambdas and objects that
// operate on the type parameters are copied, as the same classes, with an
// as? written in place (no safeAs$N method) and with a crossinline lambda
// inlined into them, their methods keeping their parameters' null checks;
// and each method calls the same methods as kotlinc's.
func TestReifiedTemplates(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	dir := t.TempDir()
	write := func(name, src string) string {
		f := filepath.Join(dir, name)
		if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	libSrc := write("Lib.kt", `package rt

inline fun <reified T> caster(): (Any?) -> T? = { it as? T }
inline fun <reified T> holder(x: Any?): () -> T? = { x as? T }
inline fun <reified T> checker(): (Any?) -> Boolean = { it is T }
inline fun <reified T> isIt(x: Any?): Boolean = x is T
inline fun <reified T : Any> finder(crossinline sel: (Any?) -> Any?): (List<Any?>) -> T? = { xs ->
    var r: T? = null
    for (x in xs) {
        val y = sel(x) as? T
        if (y != null) { r = y; break }
    }
    r
}
`)
	libOut := filepath.Join(dir, "lib")
	if out, err := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", lib, "-d", libOut, libSrc); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	main := write("Main.kt", `import rt.*

inline fun <reified U> useCaster(): (Any?) -> U? = caster<U>()
fun useChecker(): (Any?) -> Boolean = checker<Int>()

fun main() {
    val c = caster<String>()
    println(c("a"))
    println(c(1))
    println(holder<Int>(2)())
    println(holder<Int>("2")())
    println(checker<Int>()(3))
    println(isIt<String>(""))
    val p = "p"
    println(finder<String> { if (it is String) p + it else null }(listOf(1, "x")))
    println(useCaster<String>()("b"))
    println(useChecker()(4))
}
`)
	cp := []string{libOut, lib}
	outs := map[string]string{}
	for _, by := range []string{"kc", "kotlinc"} {
		out := filepath.Join(dir, by)
		outs[by] = out
		if by == "kc" {
			err = Compile([]string{main}, Options{OutDir: out, Jobs: 1, ClassPath: cp})
		} else if b, kerr := compileKotlinc(t, kotlinc, nil, "-nowarn", "-cp", strings.Join(cp, string(os.PathListSeparator)), "-d", out, main); kerr != nil {
			err = fmt.Errorf("%v\n%s", kerr, b)
		}
		if err != nil {
			t.Fatalf("main by %s: %v", by, err)
		}
		cmd := exec.Command(java, "-Xverify:all", "-cp", strings.Join(append([]string{out}, cp...), string(os.PathListSeparator)), "MainKt")
		cmd.Env = kotlincEnv(nil)
		got, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("main by %s: %v\n%s", by, err, got)
		}
		if want := "a\nnull\n2\nnull\ntrue\ntrue\npx\nb\ntrue\n"; string(got) != want {
			t.Errorf("main by %s printed:\n%s\nwant:\n%s", by, got, want)
		}
	}
	if got, want := classNames(t, outs["kc"]), classNames(t, outs["kotlinc"]); !slices.Equal(got, want) {
		t.Errorf("classes:\n%v\nwant:\n%v", got, want)
	}
	compare := func(what string, got, want []string) {
		for _, l := range want {
			if !slices.Contains(got, l) {
				t.Errorf("%s: kc lacks %s", what, l)
			}
		}
		for _, l := range got {
			if !slices.Contains(want, l) {
				t.Errorf("%s: kc has %s", what, l)
			}
		}
	}
	compare("debug information", inlineDebug(t, outs["kc"]), inlineDebug(t, outs["kotlinc"]))
	compare("calls", methodCalls(t, outs["kc"]), methodCalls(t, outs["kotlinc"]))
}

// classNames returns the names of the class files in a directory, sorted.
func classNames(t *testing.T, dir string) []string {
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".class") {
			rel, _ := filepath.Rel(dir, path)
			names = append(names, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	return names
}

// methodCalls describes the methods of the classes in a directory by the
// methods each calls: a line per method and callee, sorted.
func methodCalls(t *testing.T, dir string) []string {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".class") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		ms, err := cf.ReadMethods(data)
		if err != nil {
			return err
		}
		for _, m := range ms {
			insns, err := m.Decode()
			if err != nil {
				return err
			}
			for _, in := range insns {
				switch in.Op {
				case cf.INVOKESTATIC, cf.INVOKEVIRTUAL, cf.INVOKESPECIAL, cf.INVOKEINTERFACE:
					out = append(out, fmt.Sprintf("%s.%s%s calls %s.%s", m.Class, m.Name, m.Desc, in.Owner, in.Name))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return slices.Compact(out)
}
