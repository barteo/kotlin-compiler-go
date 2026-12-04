package analysis

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"weak"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Retention: a Session keeps what its next update starts from, and a
// Result what its facts describe, but neither may keep the lowered and
// checked syntax trees of the check that made them: those are most of a
// check's memory. The checker's symbols point into them (a source
// symbol's Decl, and the types of members substituted with a source
// class), so the symbols a state keeps to number the next check's
// (state.syms, Result.built) are the library's only.

// genSources writes n generated files, as bench/gen writes them, and
// returns their snapshots; KC_RETAIN_N overrides n.
func genSources(tb testing.TB, n int) []*psi.Snapshot {
	tb.Helper()
	if v := os.Getenv("KC_RETAIN_N"); v != "" {
		n, _ = strconv.Atoi(v)
	}
	if _, err := exec.LookPath("go"); err != nil {
		tb.Skip("no go command to run bench/gen")
	}
	dir := tb.TempDir()
	cmd := exec.Command("go", "run", "../bench/gen", "-n", strconv.Itoa(n), "-o", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		tb.Fatalf("bench/gen: %v\n%s", err, out)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	var snaps []*psi.Snapshot
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			tb.Fatal(err)
		}
		snaps = append(snaps, psi.Parse(p, string(b)))
	}
	return snaps
}

func liveHeap() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// bodyEdit returns snaps with a statement added to the first body of
// file i.
func bodyEdit(tb testing.TB, snaps []*psi.Snapshot, i, n int) []*psi.Snapshot {
	tb.Helper()
	src := snaps[i].Source()
	at := strings.Index(src, "{\n")
	if at < 0 {
		tb.Fatalf("no body in %s", snaps[i].Path())
	}
	src = src[:at+1] + " val edit" + strconv.Itoa(n) + " = " + strconv.Itoa(n) + ";" + src[at+1:]
	out := append([]*psi.Snapshot(nil), snaps...)
	out[i] = psi.Parse(snaps[i].Path(), src)
	return out
}

// BenchmarkSessionRetained reports the heap a Session and its last
// Result keep, after a whole update and after an incremental body edit,
// of 200 generated files (KC_RETAIN_N) with the JDK and the standard
// library.
func BenchmarkSessionRetained(b *testing.B) {
	cfg := withJDKB(b)
	snaps := genSources(b, 200)
	ctx := context.Background()
	opts := Options{Warnings: true}
	for b.Loop() {
		lib, err := OpenLibrary(cfg)
		if err != nil {
			b.Fatal(err)
		}
		base := liveHeap()
		s := lib.Session()
		res, err := s.Update(ctx, snaps, opts)
		if err != nil {
			b.Fatal(err)
		}
		whole := liveHeap()
		edited := bodyEdit(b, snaps, 0, 1)
		res, err = s.Update(ctx, edited, opts)
		if err != nil {
			b.Fatal(err)
		}
		if st := s.Stats(); st.Incremental != 1 {
			b.Fatalf("stats %+v, want an incremental update", st)
		}
		inc := liveHeap()
		s.Close()
		closed := liveHeap()
		b.ReportMetric(float64(whole)/(1<<20), "MB-heap")
		b.ReportMetric(float64(whole-base)/(1<<20), "MB-session")
		b.ReportMetric(float64(inc-base)/(1<<20), "MB-after-edit")
		b.ReportMetric(float64(closed-base)/(1<<20), "MB-result-only")
		runtime.KeepAlive(res)
		lib.Close()
	}
}

func withJDKB(b *testing.B) Config {
	b.Helper()
	jar, err := classpath.FindStdlib()
	if err != nil {
		b.Skipf("no kotlin-stdlib.jar (set KOTLIN_HOME): %v", err)
	}
	if _, err := classpath.FindJDK(); err != nil {
		b.Skipf("no JDK (set JAVA_HOME): %v", err)
	}
	return Config{ClassPath: []string{jar}}
}

// TestSessionRetained checks that a Session and its Result don't keep
// the syntax trees of their checks alive, and that the symbols of the
// files a body edit doesn't check keep their numbers.
func TestSessionRetained(t *testing.T) {
	cfg := withJDK(t)
	lib := openLib(t, cfg)
	ctx := context.Background()
	srcA := "package p\nclass Item(val id: Int) { fun twice(): Int { return id * 2 } }\n" +
		"fun items(): List<Item> = listOf(Item(1))\nfun text(): String = \"a\".trimIndent()\n"
	srcB := "package p\nfun use(): Int {\n val xs = items()\n return xs.map { it.twice() }.sum() + xs.get(0).id + \"b\".trimIndent().length\n}\n"
	snaps := []*psi.Snapshot{psi.Parse("a.kt", srcA), psi.Parse("b.kt", srcB)}
	s := lib.Session()
	defer s.Close()
	opts := Options{Warnings: true}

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
	res, err := s.Update(ctx, snaps, opts)
	if err != nil {
		t.Fatal(err)
	}
	if fun.Value() == nil || file.Value() == nil {
		t.Fatal("a.kt's lowered file not traced")
	}
	runtime.GC()
	runtime.GC()
	if fun.Value() != nil {
		t.Error("the session keeps a checked FunDecl alive after a whole update")
	}
	if file.Value() != nil {
		t.Error("the session keeps a lowered File alive after a whole update")
	}

	// A body edit of b.kt: a.kt's symbols, and the library's, keep their
	// numbers.
	before := idsByName(res)
	edited := []*psi.Snapshot{snaps[0], psi.Parse("b.kt", strings.Replace(srcB, "val xs", "val y = 1\n val xs", 1))}
	traceLowered = func(f *syntax.File) {
		if f.Path == "b.kt" {
			file = weak.Make(f)
		}
	}
	res2, err := s.Update(ctx, edited, opts)
	if err != nil {
		t.Fatal(err)
	}
	if st := s.Stats(); st.Incremental != 1 {
		t.Fatalf("stats %+v, want an incremental update", st)
	}
	runtime.GC()
	runtime.GC()
	if file.Value() != nil {
		t.Error("the session keeps a lowered File alive after an incremental update")
	}
	after := idsByName(res2)
	for k, id := range before {
		if got, ok := after[k]; ok && got != id {
			t.Errorf("%v: ID %d, was %d", k, got, id)
		}
	}
	// What b.kt's facts name: kept, the same IDs as before.
	for _, k := range []symKey{{"class", "p.Item"}, {"function", "p.Item.twice"}, {"function", "p.items"}, {"property", "p.Item.id"}} {
		if before[k] == 0 {
			t.Errorf("%v: not in the first result", k)
		} else if after[k] != before[k] {
			t.Errorf("%v: ID %d after the edit, was %d", k, after[k], before[k])
		}
	}
	// A library symbol that a.kt's kept facts and b.kt's new ones both
	// name: matched to the kept one by the reference to the checker's
	// symbol, which the library keeps alive.
	named := func(r *Result, snap *psi.Snapshot, qname string) uint32 {
		var id uint32
		r.Facts(snap.ID(), func(f *Fact) bool {
			if sym, ok := r.Symbol(f.Symbol); ok && sym.QualifiedName == qname {
				id = f.Symbol
				return false
			}
			return true
		})
		return id
	}
	inA, inB := named(res2, edited[0], "kotlin.text.trimIndent"), named(res2, edited[1], "kotlin.text.trimIndent")
	if inA == 0 || inA != inB {
		t.Errorf("kotlin.text.trimIndent: a.kt's kept facts name %d, b.kt's new ones %d", inA, inB)
	}
	sameAsAnalyze(t, lib, res2, edited, opts, "body edit")
	runtime.KeepAlive(res)
}

type symKey struct{ kind, qname string }

// idsByName returns the IDs of r's symbols with a qualified name of
// their own.
func idsByName(r *Result) map[symKey]uint32 {
	seen := map[symKey]int{}
	out := map[symKey]uint32{}
	for _, s := range r.symbols {
		if s.QualifiedName == "" {
			continue
		}
		k := symKey{s.Kind, s.QualifiedName}
		seen[k]++
		out[k] = s.ID
	}
	for k, n := range seen {
		if n > 1 {
			delete(out, k) // overloads: ambiguous by name
		}
	}
	return out
}
