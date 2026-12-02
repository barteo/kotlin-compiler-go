package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The inline value classes of Kotlin 2.5 (LanguageFeature
// ExplicitInlineValueClassesSyntax, KT-90233): inline and value written
// together are a value class that needs no @JvmInline, isn't deprecated,
// and whose class file kc annotates @JvmInline as kotlinc does
// (testdata/lib/inlineValueClasses). inlineValueErrorsSrc is
// kotlinc's diagnostics test inlineValueClassSyntax.kt, with more.
const inlineValueErrorsSrc = `inline value class A(val x: Int)
value inline class B(val x: String)
inline value class C(val x: Int, val y: String)
abstract inline value class D
inline value object E
@JvmInline inline value class New(val x: Int)
@JvmInline inline class Old(val x: Int)
value class NoAnnotation(val x: Int)
fun f(vararg xs: A) {}
fun g(vararg xs: B) {}
`

// inlineValueErrors are the lines and names of the errors kotlinc
// 2.5.0-RC2 reports in inlineValueErrorsSrc.
var inlineValueErrors = []string{
	"3 INLINE_CLASS_CONSTRUCTOR_WRONG_PARAMETERS_SIZE",
	"4 ABSENCE_OF_PRIMARY_CONSTRUCTOR_FOR_VALUE_CLASS", "4 VALUE_CLASS_NOT_FINAL",
	"5 WRONG_MODIFIER_TARGET",
	"7 JVM_INLINE_WITHOUT_VALUE_CLASS",
	"8 VALUE_CLASS_WITHOUT_JVM_INLINE_ANNOTATION",
	"9 FORBIDDEN_VARARG_PARAMETER_TYPE", "10 FORBIDDEN_VARARG_PARAMETER_TYPE",
}

// inlineValueWarningsSrc has an inline class, which is deprecated, and
// inline value classes, which aren't.
const inlineValueWarningsSrc = `inline class Old(val x: Int)
inline value class A(val x: Int)
value inline class B(val x: Int)
@JvmInline inline value class C(val x: Int)
`

// TestInlineValueClass checks the errors of inlineValueErrorsSrc and the
// warnings of inlineValueWarningsSrc with both frontends.
func TestInlineValueClass(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	byLine := func(diags []string) []string {
		// "line:col NAME" to "line NAME", once each.
		var out []string
		for _, d := range diags {
			pos, name, _ := strings.Cut(d, " ")
			line, _, _ := strings.Cut(pos, ":")
			out = append(out, line+" "+name)
		}
		slices.SortFunc(out, func(a, b string) int {
			var la, lb int
			fmt.Sscan(a, &la)
			fmt.Sscan(b, &lb)
			if la != lb {
				return la - lb
			}
			return strings.Compare(a, b)
		})
		return slices.Compact(out)
	}
	for _, fe := range []string{"syntax", "psi"} {
		t.Run(fe, func(t *testing.T) {
			opts := Options{Frontend: fe, Jobs: 1, ClassPath: []string{lib}}
			if got := byLine(diagnosticsOf(t, inlineValueErrorsSrc, opts)); !slices.Equal(got, inlineValueErrors) {
				t.Errorf("got errors\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(inlineValueErrors, "\n"))
			}
			path := filepath.Join(t.TempDir(), "test.kt")
			if err := os.WriteFile(path, []byte(inlineValueWarningsSrc), 0o644); err != nil {
				t.Fatal(err)
			}
			opts.OutDir = t.TempDir()
			ws, err := CompileWarnings([]string{path}, opts)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, w := range ws {
				got = append(got, fmt.Sprintf("%d %s", w.Pos.Line, w.Name))
			}
			if want := []string{"1 INLINE_CLASS_DEPRECATED"}; !slices.Equal(got, want) {
				t.Errorf("got warnings %q, want %q", got, want)
			}
		})
	}
}
