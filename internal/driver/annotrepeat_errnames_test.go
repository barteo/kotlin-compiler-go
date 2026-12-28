package driver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// TestAnnotationRepeatErrorNames checks where annotations repeat, and
// where Java type annotations apply, against kotlinc 2.5.0's errors: an
// annotation without a use-site target on a constructor property goes to
// the parameter and the property (or its field); on a field, those of
// @field: come before it; one that doesn't apply where it is written
// isn't checked for repeating; one in a type's type arguments repeats
// at the outermost type, but not in a supertype, a cast, an is check or
// a call's type arguments; on an expression, the use-site target is
// left out; and a Java TYPE_USE annotation is checked where it is
// written, as on a declaration it applies by its other targets alone.
func TestAnnotationRepeatErrorNames(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	dir := t.TempDir()
	files := map[string]string{
		"a.kt": `@Target(AnnotationTarget.PROPERTY, AnnotationTarget.FIELD, AnnotationTarget.VALUE_PARAMETER)
annotation class A
@Target(AnnotationTarget.FIELD, AnnotationTarget.VALUE_PARAMETER)
annotation class F
@Target(AnnotationTarget.FIELD)
annotation class FF
@Target(AnnotationTarget.TYPE)
annotation class T
interface I<X>

class C(@A @property:A val a: Int, @F @field:F val f: Int, @A @A val b: Int, @A val c: Int)
@FF @field:FF val x1 = 1
class D(@field:F @all:F val i: Int, @all:F @field:F val h: Int)
@T @T val y: Int = 1
@T0 @T0 val z: Int = 1
@T1 @T1 val w: Int = 1
class J(@T1 @field:T1 val j: Int, @T0 val k: Int)
val l: @T List<Map<@T @T Int, (@T @T Int) -> Unit>> = listOf()
class S : I<List<@T @T Int>>
fun f(x: Any) {
    x as List<@T @T Int>
    x is List<@T @T Int>
    when (x) { is List<@T @T Int> -> {} }
    listOf<@T @T Int>()
    val v: List<@T @T Int> = listOf()
    val o = object : I<@T @T Int> {}
    val m = { p: List<@T @T Int> -> }
}
@Target(AnnotationTarget.EXPRESSION, AnnotationTarget.PROPERTY, AnnotationTarget.FIELD)
@Retention(AnnotationRetention.SOURCE)
annotation class E
fun g() {
    val a = @E @E 1
    val c = @field:E @E 3
    val d = @all:E @all:E 4
    val e = @E @property:E 5
}
`,
		"T0.java": `import java.lang.annotation.*;
@Target(ElementType.TYPE_USE)
public @interface T0 {}
`,
		"T1.java": `import java.lang.annotation.*;
@Target({ElementType.TYPE_USE, ElementType.FIELD})
public @interface T1 {}
`,
	}
	var srcs []string
	for name, src := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		srcs = append(srcs, p)
	}
	slices.Sort(srcs)
	_, err := CompileWarnings(srcs, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: []string{lib}})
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
		got = append(got, fmt.Sprintf("%d:%d error %s", se.Pos.Line, se.Pos.Col, se.Name))
	}
	want := []string{
		"11:12 error REPEATED_ANNOTATION",
		"11:36 error REPEATED_ANNOTATION",
		"11:63 error REPEATED_ANNOTATION",
		"12:1 error REPEATED_ANNOTATION",
		"13:18 error REPEATED_ANNOTATION",
		"13:37 error REPEATED_ANNOTATION",
		"14:1 error WRONG_ANNOTATION_TARGET",
		"14:4 error WRONG_ANNOTATION_TARGET",
		"15:1 error WRONG_ANNOTATION_TARGET",
		"15:5 error WRONG_ANNOTATION_TARGET",
		"16:5 error REPEATED_ANNOTATION",
		"17:9 error REPEATED_ANNOTATION",
		"17:35 error WRONG_ANNOTATION_TARGET",
		"18:8 error REPEATED_ANNOTATION",
		"25:12 error REPEATED_ANNOTATION",
		"27:18 error REPEATED_ANNOTATION",
		"33:16 error REPEATED_ANNOTATION",
		"34:13 error ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR",
		"34:22 error REPEATED_ANNOTATION",
		"35:13 error ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR",
		"35:20 error ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR",
		"35:20 error REPEATED_ANNOTATION",
		"36:16 error ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR",
		"36:16 error REPEATED_ANNOTATION",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got\n\t%s\nwant\n\t%s", strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
	}
}
