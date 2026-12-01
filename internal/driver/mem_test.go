package driver

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCompileMemMatchesDisk checks that a compile in memory gives the
// class files a compile to disk writes.
func TestCompileMemMatchesDisk(t *testing.T) {
	src := "../../testdata/run/arithmetic.kt"
	out := t.TempDir()
	opts := Options{OutDir: out, Jobs: 2}
	if err := Compile([]string{src}, opts); err != nil {
		t.Fatal(err)
	}
	prog, _, err := CompileMem([]string{src}, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer prog.ClassPath.Close()
	n := 0
	filepath.WalkDir(out, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(out, path)
		rel = filepath.ToSlash(rel)
		data, _ := os.ReadFile(path)
		var got []byte
		if name, ok := strings.CutSuffix(rel, ".class"); ok {
			got = prog.Classes[name]
		} else {
			got = prog.Resources[rel]
		}
		if !bytes.Equal(got, data) {
			t.Errorf("%s differs in memory", rel)
		}
		n++
		return nil
	})
	if n != len(prog.Classes)+len(prog.Resources) {
		t.Errorf("%d files on disk, %d in memory", n, len(prog.Classes)+len(prog.Resources))
	}
}

// TestCompileRuntime checks that programs compile against kc's runtime
// library, without a JDK.
func TestCompileRuntime(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.kt")
	os.WriteFile(src, []byte(`import java.util.ArrayList
fun main() {
    val l = ArrayList<String>()
    l.add("x")
    val sb = StringBuilder()
    sb.append(l.size).append(Integer.MAX_VALUE)
    println(sb.toString() + System.currentTimeMillis())
}
`), 0o644)
	prog, _, err := CompileMem([]string{src}, Options{Runtime: true, Jobs: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer prog.ClassPath.Close()
	if prog.Classes["AKt"] == nil {
		t.Errorf("no AKt class: %v", prog.Classes)
	}
}
