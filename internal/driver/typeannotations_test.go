package driver

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestTypeAnnotations compiles testdata/typeannotations/ with kotlinc and
// kc, with and without -Xemit-jvm-type-annotations, and compares the type
// annotations of each class and of each member both write.
func TestTypeAnnotations(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	srcs := sources(t, "../../testdata/typeannotations")
	for _, emit := range []bool{false, true} {
		t.Run(fmt.Sprintf("emit=%v", emit), func(t *testing.T) {
			kotlincOut, kcOut := t.TempDir(), t.TempDir()
			args := []string{"-nowarn", "-d", kotlincOut}
			if emit {
				args = append(args, "-Xemit-jvm-type-annotations")
			}
			if out, err := compileKotlinc(t, kotlinc, nil, append(args, srcs...)...); err != nil {
				t.Fatalf("kotlinc: %v\n%s", err, out)
			}
			opts := Options{OutDir: kcOut, Jobs: runtime.NumCPU(), ClassPath: []string{lib}, EmitTypeAnnotations: emit}
			if err := Compile(srcs, opts); err != nil {
				t.Fatalf("compile: %v", err)
			}
			annotated, compared := 0, 0
			err := filepath.WalkDir(kotlincOut, func(path string, d os.DirEntry, err error) error {
				if err != nil || !strings.HasSuffix(path, ".class") {
					return err
				}
				rel, _ := filepath.Rel(kotlincOut, path)
				want := typeAnnotations(t, kotlincOut, rel)
				got := typeAnnotations(t, kcOut, rel)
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
					if w != "" {
						annotated++
					}
					if g != w {
						t.Errorf("%s %s: type annotations\n\t%s\nwant kotlinc's\n\t%s", rel, m, g, w)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if compared < 20 || annotated < 3 {
				t.Errorf("compared only %d members, %d of them annotated", compared, annotated)
			}
		})
	}
}

// typeAnnotations returns the type annotations of class rel in dir, sorted,
// by member: "" for the class, else its kind, name and descriptor; nil if
// there is no such class.
func typeAnnotations(t *testing.T, dir, rel string) map[string]string {
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		return nil
	}
	d, err := classfile.ParseDetails(data)
	if err != nil {
		t.Fatal(err)
	}
	str := func(as []classfile.TypeAnnotation) string {
		var ss []string
		for _, a := range as {
			ss = append(ss, fmt.Sprintf("%#x:%d:%d:%v:%s", a.Target, a.Index, a.Bound, a.Path, a.Annotation.Type))
		}
		slices.Sort(ss)
		return strings.Join(ss, " ")
	}
	out := map[string]string{"": str(d.TypeAnnotations)}
	for _, f := range d.Fields {
		out["field "+f.Name+" "+f.Desc] = str(f.TypeAnnotations)
	}
	for _, m := range d.Methods {
		out[m.Name+m.Desc] = str(m.TypeAnnotations)
	}
	return out
}
