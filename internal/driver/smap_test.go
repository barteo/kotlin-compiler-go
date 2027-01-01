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
				if out, err := compileKotlinc(t, kotlinc, nil, args...); err != nil {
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

// TestCopiedLambdaLines compiles testdata/copiedlines, whose inline
// functions copy a crossinline lambda into a nested lambda, an object
// and a suspend lambda, and checks the source lines of their code, each
// line of a method resolved through its class's SMAP: those kotlinc's
// classes have, the function's lines and the lambda's. (The state
// machine's line, at the dispatch, is the caller's before the call, 16,
// which in kotlinc's copy, a class of A.kt, reads as A.kt:16.)
func TestCopiedLambdaLines(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	files, _ := filepath.Glob("../../testdata/copiedlines/*.kt")
	out := t.TempDir()
	if err := Compile(files, Options{OutDir: out, Jobs: 1, ClassPath: []string{lib}}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"l/BKt.main()V": "A.kt:12 A.kt:14 A.kt:17 A.kt:3 A.kt:6 A.kt:8 B.kt:13 B.kt:14 B.kt:16 B.kt:17 B.kt:19 B.kt:20 B.kt:8 B.kt:9",
		"l/BKt$main$$inlined$later$1.invoke()Ljava/lang/Integer;":                                   "A.kt:4 A.kt:5 B.kt:10 B.kt:11",
		"l/BKt$main$$inlined$obj$1.<init>":                                                          "A.kt:8",
		"l/BKt$main$$inlined$obj$1.run":                                                             "A.kt:10 A.kt:11 B.kt:15",
		"l/BKt$main$$inlined$deferred$1.invokeSuspend":                                              "A.kt:15 A.kt:16 B.kt:18", // as kotlinc: the state machine on line 16 (the call's, less one) of A.kt
		"l/BKt$main$$inlined$deferred$1.<init>":                                                     "",
		"l/BKt$main$$inlined$deferred$1.create":                                                     "",
		"l/BKt$main$$inlined$deferred$1.invoke(Lkotlin/coroutines/Continuation;)Ljava/lang/Object;": "",
	}
	got := map[string]string{}
	paths, _ := filepath.Glob(filepath.Join(out, "l", "BKt*.class"))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ms, err := cf.ReadMethods(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			key := m.Class + "." + m.Name
			if _, ok := want[key]; !ok {
				key += m.Desc // a method of several
			}
			got[key] = strings.Join(sourceLines(m), " ")
		}
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: lines %q, want %q", k, got[k], w)
		}
	}
}

// sourceLines returns the source lines of method m's line table, as
// file:line, each resolved through its class's SMAP, sorted.
func sourceLines(m *cf.Method) []string {
	s := m.SMAP()
	var out []string
	for _, l := range m.Lines {
		file, line := m.Source, l[1]
		if s != nil {
			for i := len(s.Ranges) - 1; i >= 0; i-- {
				if r := s.Ranges[i]; line >= r.Out && line < r.Out+r.Count {
					file, line = s.Files[r.File].Name, r.Src+line-r.Out
					break
				}
			}
		}
		out = append(out, fmt.Sprintf("%s:%d", file, line))
	}
	slices.Sort(out)
	return slices.Compact(out)
}
