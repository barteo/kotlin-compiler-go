package ka

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"weak"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// genSources writes n generated files, as bench/gen writes them, and
// returns them as sources; KC_RETAIN_N overrides n.
func genSources(tb testing.TB, n int) []Source {
	tb.Helper()
	if v := os.Getenv("KC_RETAIN_N"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	if _, err := exec.LookPath("go"); err != nil {
		tb.Skip("no go command to run bench/gen")
	}
	dir := tb.TempDir()
	cmd := exec.Command("go", "run", "../../bench/gen", "-n", strconv.Itoa(n), "-o", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("bench/gen: %v\n%s", err, out)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	var sources []Source
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			tb.Fatal(err)
		}
		text := string(b)
		sources = append(sources, Source{Path: p, Text: &text})
	}
	return sources
}

func liveHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// BenchmarkKaModelRetained reports the heap a facts session's Model
// keeps, of 200 generated files (KC_RETAIN_N) with the JDK and the
// standard library: MB-heap is the live heap with the model, MB-model
// what closing it frees.
func BenchmarkKaModelRetained(b *testing.B) {
	jar, err := classpath.FindStdlib()
	if err != nil {
		b.Skipf("no kotlin-stdlib.jar (set KOTLIN_HOME): %v", err)
	}
	if _, err := classpath.FindJDK(); err != nil {
		b.Skipf("no JDK (set JAVA_HOME): %v", err)
	}
	sources := genSources(b, 200)
	cfg := Config{ModuleName: "main", Jobs: runtime.NumCPU(), ClassPath: []string{jar}}
	ctx := context.Background()
	for b.Loop() {
		s := OpenFacts(cfg)
		m, err := s.Update(ctx, sources)
		if err != nil {
			b.Fatal(err)
		}
		if m.Facts == nil {
			b.Fatal("no facts")
		}
		held := liveHeap()
		m.Close()
		closed := liveHeap()
		b.ReportMetric(float64(held)/(1<<20), "MB-heap")
		b.ReportMetric(float64(int64(held)-int64(closed))/(1<<20), "MB-model")
		s.Close()
	}
}

// TestKaModelRetained checks that a facts session's Model doesn't keep the
// lowered and checked syntax trees of its check alive.
func TestKaModelRetained(t *testing.T) {
	cfg := withStdlib(t)
	srcA := "package p\nclass Item(val id: Int) { fun twice(): Int { return id * 2 } }\n" +
		"fun items(): List<Item> = listOf(Item(1))\n"
	srcB := "package p\nfun use(): Int {\n val xs = items()\n return xs.map { it.twice() }.sum() + xs.get(0).id\n}\n"
	var fun weak.Pointer[syntax.FunDecl]
	var file weak.Pointer[syntax.File]
	traceLowered = func(f *syntax.File) {
		if f.Path != "a.kt" {
			return
		}
		file = weak.Make(f)
		for _, d := range f.Decls {
			if c, ok := d.(*syntax.ClassDecl); ok {
				for _, m := range c.Members {
					if fd, ok := m.(*syntax.FunDecl); ok && fd.Name == "twice" {
						fun = weak.Make(fd)
					}
				}
			}
		}
	}
	defer func() { traceLowered = nil }()
	s := OpenFacts(cfg)
	defer s.Close()
	m, err := s.Update(context.Background(), []Source{{Path: "a.kt", Text: &srcA}, {Path: "b.kt", Text: &srcB}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) > 0 {
		t.Fatalf("diagnostics: %+v", m.Diagnostics)
	}
	if m.Facts == nil || fun.Value() == nil {
		t.Fatal("no facts, or a.kt's lowered file not traced")
	}
	runtime.GC()
	runtime.GC()
	if fun.Value() != nil {
		t.Error("the model keeps a checked FunDecl alive")
	}
	if file.Value() != nil {
		t.Error("the model keeps a lowered File alive")
	}
	runtime.KeepAlive(m)
}

// TestGraftSymbolIDs checks that the facts a fragment's view grafts into
// a model's (facts.Graft) name the library's symbols and the sources'
// declarations by the numbers the module's facts give them, while the
// model keeps neither check's syntax trees.
func TestGraftSymbolIDs(t *testing.T) {
	srcs := []string{`package a

expect class Ref<V>(value: V) {
    fun get(): V
}
fun shared(n: Int): String = n.toString()
fun common(r: Ref<Int>) = "c".trimIndent() + shared(r.get())
`, `package a

actual class Ref<V> actual constructor(val value: V) {
    actual fun get(): V = value
}
fun jvm(r: Ref<Int>) = "j".trimIndent() + shared(r.get())
`}
	paths := []string{"/m/common/a/C.kt", "/m/jvm/a/J.kt"}
	sources := make([]Source, len(srcs))
	for i := range srcs {
		sources[i] = Source{Path: paths[i], Text: &srcs[i]}
	}
	var lowered int
	var files []weak.Pointer[syntax.File]
	traceLowered = func(f *syntax.File) {
		lowered++
		files = append(files, weak.Make(f))
	}
	defer func() { traceLowered = nil }()
	fragments := []Fragment{{Name: "common", Roots: []string{"/m/common"}}, {Name: "jvm", Roots: []string{"/m/jvm/"}, Refines: []string{"common"}}}
	s := OpenFragments(withJDK(t), fragments)
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if len(m.Diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", m.Diagnostics)
	}
	if lowered <= len(srcs) {
		t.Fatalf("%d files lowered: no fragment view was checked", lowered)
	}
	// Which file names which symbol, by qualified name.
	ids := map[string]map[string]uint32{}
	for _, f := range m.Facts.Data().Facts {
		if f.Symbol == 0 {
			continue
		}
		sym, ok := m.Facts.Symbol(f.Symbol)
		if !ok || sym.QualifiedName == "" {
			continue
		}
		file := "common"
		if f.Element.Snapshot == m.Files[1].Snapshot.ID() {
			file = "jvm"
		}
		if ids[sym.QualifiedName] == nil {
			ids[sym.QualifiedName] = map[string]uint32{}
		}
		if prev, ok := ids[sym.QualifiedName][file]; ok && prev != f.Symbol {
			t.Errorf("%s: the %s file names symbols %d and %d", sym.QualifiedName, file, prev, f.Symbol)
		}
		ids[sym.QualifiedName][file] = f.Symbol
	}
	for _, name := range []string{"kotlin.text.trimIndent", "a.shared"} {
		got := ids[name]
		if got["common"] == 0 || got["jvm"] == 0 {
			t.Errorf("%s: named %v, want by both files", name, got)
		} else if got["common"] != got["jvm"] {
			t.Errorf("%s: the grafted facts name %d, the module's %d", name, got["common"], got["jvm"])
		}
	}
	n := 0
	for _, sym := range m.Facts.Data().Symbols {
		if sym.QualifiedName == "kotlin.text.trimIndent" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d symbols kotlin.text.trimIndent, want 1", n)
	}
	runtime.GC()
	runtime.GC()
	for i, w := range files {
		if w.Value() != nil {
			t.Errorf("lowered file %d kept alive", i)
		}
	}
	runtime.KeepAlive(m)
}
