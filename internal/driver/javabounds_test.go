package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestJavaBoundRestrictions checks FINITE_BOUNDS_VIOLATION_IN_JAVA and
// EXPANSIVE_INHERITANCE_IN_JAVA, kotlinc's warnings of a Kotlin class whose
// bounds or supertypes reach a cycle of Java classes' type parameters
// alone, as kotlinc's finiteBoundRestriction/JavaSuperType.kt and
// nonExpansiveInheritanceRestriction/JavaWithKotlin2.kt: of the Java
// classes as sources, and compiled on the class path.
func TestJavaBoundRestrictions(t *testing.T) {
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
	javas := []string{
		write("A.java", "public class A<T extends A> {}\n"),
		write("D.java", "public interface D<W> {}\n"),
		write("Q.java", "public interface Q<Z1, Z2> {}\n"),
		write("C.java", "public interface C<X> extends D<P<X,X>> {}\n"),
		write("P.java", "public interface P<Y1, Y2> extends Q<C<Y1>, C<D<Y2>>> {}\n"),
	}
	kt := write("bounds.kt", `class B<S : A<*>>
interface P1<YY1, YY2> : P<YY1, YY2>
class E<S : D<*>>
interface P2<YY1> : D<YY1>
@Suppress("FINITE_BOUNDS_VIOLATION_IN_JAVA")
class B2<S : A<*>>
@Suppress("EXPANSIVE_INHERITANCE_IN_JAVA")
interface P3<YY1, YY2> : P<YY1, YY2>
`)
	want := []string{
		"1:FINITE_BOUNDS_VIOLATION_IN_JAVA:Violation of Finite Bound Restriction for A.",
		"2:EXPANSIVE_INHERITANCE_IN_JAVA:Violation of Non-Expansive Inheritance Restriction for P, C.",
	}
	check := func(t *testing.T, srcs, cp []string) {
		ws, err := CompileWarnings(srcs, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, w := range ws {
			if strings.HasSuffix(w.Name, "_IN_JAVA") {
				got = append(got, fmt.Sprintf("%d:%s:%s", w.Pos.Line, w.Name, w.Msg))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
	t.Run("sources", func(t *testing.T) {
		check(t, append([]string{kt}, javas...), []string{lib})
	})
	t.Run("classpath", func(t *testing.T) {
		javac, err := exec.LookPath("javac")
		if err != nil {
			t.Skip("javac not found on PATH")
		}
		out := filepath.Join(tmp, "jout")
		if b, err := exec.Command(javac, append([]string{"-d", out}, javas...)...).CombinedOutput(); err != nil {
			t.Fatalf("javac: %v\n%s", err, b)
		}
		check(t, []string{kt}, []string{lib, out})
	})
}
