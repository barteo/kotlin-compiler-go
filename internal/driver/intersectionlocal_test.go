package driver

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestIntersectionLocals checks that a local whose inferred type is an
// intersection is an Object in the LocalVariableTable, as kotlinc 2.5.0
// writes it, whatever the intersection erases to.
func TestIntersectionLocals(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	src := filepath.Join(t.TempDir(), "locals.kt")
	if err := os.WriteFile(src, []byte(`
interface A
interface B
open class Base
class AB : Base(), A, B
class BA : Base(), A, B
fun f(b: Boolean): String {
    val v = if (b) 1 else ""
    val w = if (b) AB() else BA()
    val s = if (b) "" else "x"
    return v.toString() + w + s
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := Compile([]string{src}, Options{OutDir: out, Jobs: 1, ClassPath: []string{lib}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "LocalsKt.class"))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := cf.ReadMethods(data)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(ms, func(m *cf.Method) bool { return m.Name == "f" })
	if i < 0 {
		t.Fatal("no method f")
	}
	got := map[string]string{}
	for _, v := range ms[i].Vars {
		got[v.Name] = v.Desc
	}
	for name, want := range map[string]string{"v": "Ljava/lang/Object;", "w": "Ljava/lang/Object;", "s": "Ljava/lang/String;", "b": "Z"} {
		if got[name] != want {
			t.Errorf("local %s: got %q, want %q", name, got[name], want)
		}
	}
}
