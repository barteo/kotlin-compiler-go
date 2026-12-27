package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestParamAnnotations compiles testdata/paramannotations/ with kotlinc
// and kc and compares the annotations of the parameters of each method
// both write, in order and with their values: those of primary
// constructor parameters that kotlinc copies on a data class's copy and a
// value class's constructor-impl and box constructor, and the nullability
// annotations of the methods kotlinc generates.
func TestParamAnnotations(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	srcs := sources(t, "../../testdata/paramannotations")
	kotlincOut, kcOut := t.TempDir(), t.TempDir()
	if out, err := compileKotlinc(t, kotlinc, nil, append([]string{"-nowarn", "-d", kotlincOut}, srcs...)...); err != nil {
		t.Fatalf("kotlinc: %v\n%s", err, out)
	}
	if err := Compile(srcs, Options{OutDir: kcOut, Jobs: runtime.NumCPU(), ClassPath: []string{lib}}); err != nil {
		t.Fatalf("compile: %v", err)
	}
	// params returns each method's parameters' annotations, by its name
	// and descriptor.
	params := func(dir, rel string) map[string]string {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			return nil
		}
		a, err := classfile.ParseAnnotated(data)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, m := range a.Methods {
			var b strings.Builder
			for i, ps := range m.Params {
				for _, an := range ps {
					fmt.Fprintf(&b, "%d:%s%v ", i, an.Type, an.Values)
				}
			}
			out[m.Name+m.Desc] = b.String()
		}
		return out
	}
	compared := 0
	err = filepath.WalkDir(kotlincOut, func(path string, d os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".class") {
			return err
		}
		rel, _ := filepath.Rel(kotlincOut, path)
		want, got := params(kotlincOut, rel), params(kcOut, rel)
		if got == nil {
			t.Errorf("%s: only kotlinc writes the class", rel)
			return nil
		}
		for m, w := range want {
			g, ok := got[m]
			if !ok {
				continue // TestMembers compares the members
			}
			compared++
			if g != w {
				t.Errorf("%s %s: parameter annotations\n\t%s\nwant kotlinc's\n\t%s", rel, m, g, w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if compared < 20 {
		t.Errorf("compared only %d methods", compared)
	}
}
