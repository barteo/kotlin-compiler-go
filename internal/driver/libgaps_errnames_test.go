package driver

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// appErrorNames compiles src against the standard library and cp, and
// returns kc's errors as "line:NAME", sorted.
func appErrorNames(t *testing.T, src string, cp ...string) []string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "app.kt")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Compile([]string{path}, Options{OutDir: filepath.Join(dir, "out"), Jobs: 1, ClassPath: append([]string{stdlib()}, cp...)})
	var errs []error
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		errs = j.Unwrap()
	} else if err != nil {
		errs = []error{err}
	}
	var got []string
	for _, e := range errs {
		var se *syntax.Error
		if !errors.As(e, &se) {
			t.Fatalf("not a diagnostic: %v", e)
		}
		got = append(got, fmt.Sprintf("%d:%s", se.Pos.Line, se.Name))
	}
	slices.Sort(got)
	return got
}

// TestLibraryLambdaResultOverloads checks that a lambda's result chooses
// between a library's overloads only where one of them is marked
// @OverloadResolutionByLambdaReturnType, as in K2: kotlinc 2.5.0 reports
// foo { 1 } of the unmarked ones ambiguous.
func TestLibraryLambdaResultOverloads(t *testing.T) {
	if stdlib() == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "lib.kt")
	if err := os.WriteFile(path, []byte(`package lib

@JvmName("fooI") fun foo(f: () -> Int): String = "int"
@JvmName("fooS") fun foo(f: () -> String): String = "str"

@OptIn(kotlin.experimental.ExperimentalTypeInference::class)
@OverloadResolutionByLambdaReturnType
@JvmName("barI") fun bar(f: () -> Int): String = "int"
@JvmName("barS") fun bar(f: () -> String): String = "str"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(dir, "lib")
	if err := Compile([]string{path}, Options{OutDir: lib, Jobs: 1, ClassPath: []string{stdlib()}, ModuleName: "lib"}); err != nil {
		t.Fatal(err)
	}
	got := appErrorNames(t, `import lib.*

fun f() = foo { 1 }
fun g() = bar { 1 } + bar { "" }
`, lib)
	if want := []string{"3:OVERLOAD_RESOLUTION_AMBIGUITY"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestClassPathJavaManyImpl checks that a class-path Java class's
// members count toward MANY_IMPL_MEMBER_NOT_IMPLEMENTED and
// MANY_INTERFACES_MEMBER_NOT_IMPLEMENTED, as the program's Java sources'
// do, name() and size() too, which only Enum's and the collections' map
// to other Kotlin members: the lines kotlinc 2.5.0 reports.
func TestClassPathJavaManyImpl(t *testing.T) {
	if stdlib() == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	javac, err := exec.LookPath("javac")
	if err != nil {
		t.Skip("javac not found on PATH")
	}
	dir := t.TempDir()
	jlib := filepath.Join(dir, "jlib")
	args := []string{"-d", jlib}
	for name, src := range map[string]string{
		"AImpl.java": `public class AImpl {
    public void run() {}
    public String name() { return ""; }
    public java.util.List<String> names() { return null; }
    public int count() { return 0; }
}
`,
		"JI.java":  "public interface JI { default String hello() { return \"\"; } default int size() { return 0; } }\n",
		"JI2.java": "public interface JI2 { default String hello() { return \"2\"; } }\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, path)
	}
	if b, err := exec.Command(javac, args...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, b)
	}
	got := appErrorNames(t, `interface R { fun run() {} }
class X : AImpl(), R
interface N { fun name(): String = "" }
class Y : AImpl(), N
interface L { fun names(): List<String> = listOf() }
class Z : AImpl(), L
interface C { fun count(): Int = 1 }
class W : AImpl(), C
interface O { fun name(): String }
class V : AImpl(), O
class A : JI, JI2
interface KS { fun size(): Int = 1 }
class D : JI, KS
`, jlib)
	want := []string{"11:MANY_INTERFACES_MEMBER_NOT_IMPLEMENTED", "13:MANY_INTERFACES_MEMBER_NOT_IMPLEMENTED",
		"2:MANY_IMPL_MEMBER_NOT_IMPLEMENTED", "4:MANY_IMPL_MEMBER_NOT_IMPLEMENTED", "6:MANY_IMPL_MEMBER_NOT_IMPLEMENTED", "8:MANY_IMPL_MEMBER_NOT_IMPLEMENTED"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
