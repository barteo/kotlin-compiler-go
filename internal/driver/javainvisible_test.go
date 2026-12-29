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

// TestJavaInferredInvisible checks INFERRED_INVISIBLE_RETURN_TYPE_WARNING
// of types inferred to name a private or a protected nested Java class,
// which a subclass sees, as kotlinc 2.5.0 reports them: of the Java class
// as a source, and compiled on the class path.
func TestJavaInferredInvisible(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	tmp := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(tmp, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	java := write("jp/JBase.java", `package jp;
public class JBase {
    protected interface JQ {}
    public static class JQ1 implements JQ {}
    public static class JQ2 implements JQ {}
    private interface JR {}
    public static class JR1 implements JR {}
    public static class JR2 implements JR {}
}
`)
	kt := write("a.kt", `import jp.JBase

fun <T> sel(x: T, y: T): T = x

class JSub : JBase() {
    fun f() {
        val a = sel(JQ1(), JQ2())
        val b = sel(JR1(), JR2())
    }
}
fun j() {
    val a = sel(JBase.JQ1(), JBase.JQ2())
    val b = sel(JBase.JR1(), JBase.JR2())
}
`)
	want := []string{"12:INFERRED_INVISIBLE_RETURN_TYPE_WARNING", "13:INFERRED_INVISIBLE_RETURN_TYPE_WARNING", "8:INFERRED_INVISIBLE_RETURN_TYPE_WARNING"}
	check := func(t *testing.T, srcs, cp []string) {
		ws, err := CompileWarnings(srcs, Options{OutDir: t.TempDir(), Jobs: 1, ClassPath: cp})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, w := range ws {
			if strings.HasPrefix(w.Name, "INFERRED_INVISIBLE") {
				got = append(got, fmt.Sprintf("%d:%s", w.Pos.Line, w.Name))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
	t.Run("sources", func(t *testing.T) {
		check(t, []string{kt, java}, []string{lib})
	})
	t.Run("classpath", func(t *testing.T) {
		javac, err := exec.LookPath("javac")
		if err != nil {
			t.Skip("javac not found on PATH")
		}
		out := filepath.Join(tmp, "jout")
		if b, err := exec.Command(javac, "-d", out, java).CombinedOutput(); err != nil {
			t.Fatalf("javac: %v\n%s", err, b)
		}
		check(t, []string{kt}, []string{lib, out})
	})
}
