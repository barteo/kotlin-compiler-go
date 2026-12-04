package driver

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestSMAP compiles each directory of testdata/smap/ with kc and with
// kotlinc and compares the debug information of inlined code: the
// SourceDebugExtension (SMAP) of each class, and the names of each
// method's locals that mark inlined functions and lambdas ($i$f$...,
// $i$a$-...) or that inlined code declared (...$iv). Locals are compared
// as sets of names, since kotlinc splits a local's range where a state
// machine spills it, and kc doesn't. The differences kc is known to
// have are in testdata/smap/differences.golden, as "- " what kotlinc
// writes and kc doesn't and "+ " what kc writes and kotlinc doesn't.
func TestSMAP(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	kotlinc, err := exec.LookPath("kotlinc")
	if err != nil {
		t.Skip("kotlinc not found on PATH")
	}
	golden, err := os.ReadFile("../../testdata/smap/differences.golden")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, l := range strings.Split(string(golden), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			allowed[l] = true
		}
	}
	dirs, err := filepath.Glob("../../testdata/smap/*")
	if err != nil {
		t.Fatal(err)
	}
	cp := []string{lib, kotlinxCoroutines(lib)}
	var mu sync.Mutex
	seen := map[string]bool{}
	t.Run("cases", func(t *testing.T) {
		for _, dir := range dirs {
			files, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
			if len(files) == 0 {
				continue
			}
			t.Run(filepath.Base(dir), func(t *testing.T) {
				t.Parallel()
				kc, ref := t.TempDir(), t.TempDir()
				if err := Compile(files, Options{OutDir: kc, Jobs: 1, ClassPath: cp, JVMDefaultCompat: true}); err != nil {
					t.Fatal(err)
				}
				args := append([]string{"-nowarn", "-cp", strings.Join(cp, string(os.PathListSeparator)), "-d", ref}, files...)
				if out, err := exec.Command(kotlinc, args...).CombinedOutput(); err != nil {
					t.Fatalf("kotlinc: %v\n%s", err, out)
				}
				want, got := inlineDebug(t, ref), inlineDebug(t, kc)
				report := func(d string) {
					mu.Lock()
					seen[d] = true
					mu.Unlock()
					if !allowed[d] {
						t.Errorf("%s", d)
					}
				}
				for _, l := range want {
					if !slices.Contains(got, l) {
						report("- " + l)
					}
				}
				for _, l := range got {
					if !slices.Contains(want, l) {
						report("+ " + l)
					}
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	for l := range allowed {
		if !seen[l] {
			t.Errorf("golden difference no longer seen: %s", l)
		}
	}
}

// inlineDebug describes the debug information of inlined code in a
// directory of class files: a line per line of each class's SMAP, and one
// per inlined code's local of each method, sorted.
func inlineDebug(t *testing.T, dir string) []string {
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
		for i, m := range ms {
			if i == 0 {
				for j, l := range strings.Split(strings.TrimSuffix(m.SourceDebug(), "\n"), "\n") {
					if l != "" {
						out = append(out, fmt.Sprintf("%s smap %02d %s", m.Class, j, l))
					}
				}
			}
			for _, v := range m.Vars {
				if strings.HasPrefix(v.Name, "$i$") || strings.Contains(v.Name, "$iv") {
					out = append(out, fmt.Sprintf("%s.%s local %s", m.Class, m.Name, v.Name))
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
