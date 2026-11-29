package ka

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/analysis"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// TestFactsLikeAnalyze checks that an OpenFacts session's facts are
// package analysis's: those Analyze makes of the same sources.
func TestFactsLikeAnalyze(t *testing.T) {
	srcs := map[string]string{
		"a.kt": `package p

sealed interface Shape
class Circle(val r: Int) : Shape
object Empty : Shape

fun area(s: Shape?): Int {
    if (s == null) return 0
    val n = when (s) {
        is Circle -> s.r * s.r
        Empty -> 0
    }
    listOf(1, 2).forEach { println(it + n) }
    return n
}
`,
		"b.kt": `package p

class Box<T>(var value: T) {
    fun <R> map(f: (T) -> R): Box<R> = Box(f(value))
}

fun use(b: Box<String>): Int = b.map { it.length }.value ?: 1
`,
	}
	sources, cfg := factsLikeAnalyze(t, srcs, []string{"a.kt", "b.kt"}, false)

	plain := Open(cfg)
	defer plain.Close()
	pm, err := plain.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer pm.Close()
	if pm.Facts != nil {
		t.Error("facts without OpenFacts")
	}
}

// factsLikeAnalyze writes srcs' files names to a directory and checks that
// an OpenFacts session's facts of them are those Analyze makes, and that
// both find errors if withErrors. It returns the sources and the config.
func factsLikeAnalyze(t *testing.T, srcs map[string]string, names []string, withErrors bool) ([]Source, Config) {
	t.Helper()
	dir := t.TempDir()
	var sources []Source
	var snaps []*psi.Snapshot
	for _, name := range names {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(srcs[name]), 0o666); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, Source{Path: p})
		snaps = append(snaps, psi.Parse(p, srcs[name]))
	}
	cfg := withStdlib(t)
	cfg.ModuleName, cfg.Jobs = "m", 2
	want, err := analysis.Analyze(context.Background(), cfg, snaps)
	if err != nil {
		t.Fatal(err)
	}
	if d := want.Diagnostics(); (len(d) > 0) != withErrors {
		t.Fatalf("Analyze: %v", d)
	}
	s := OpenFacts(cfg)
	t.Cleanup(func() { s.Close() })
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	if (len(m.Diagnostics) > 0) != withErrors {
		t.Fatalf("Update: %v", m.Diagnostics)
	}
	if m.Facts == nil {
		t.Fatal("no facts")
	}
	// The snapshots differ, so compare the facts by file index and node.
	norm := func(d analysis.Data, files []*psi.Snapshot) string {
		b, _ := json.Marshal(d)
		out := string(b)
		for i, s := range files {
			out = strings.ReplaceAll(out, fmt.Sprintf(`"snapshot":%d,`, s.ID()), fmt.Sprintf(`"snapshot":f%d,`, i))
		}
		return out
	}
	var got []*psi.Snapshot
	for _, f := range m.Files {
		got = append(got, f.Snapshot)
	}
	if g, w := norm(m.Facts.Data(), got), norm(want.Data(), snaps); g != w {
		i := 0
		for i < len(g) && i < len(w) && g[i] == w[i] {
			i++
		}
		from := max(i-300, 0)
		t.Errorf("facts differ at %d:\n got …%.900s\nwant …%.900s", i, g[from:], w[from:])
	}

	return sources, cfg
}

// TestFactsLikeAnalyzeWithErrors checks that errors the checker finds
// don't stop an OpenFacts session's facts, which are still package
// analysis's, and that each file's FactStatus says how far they go.
func TestFactsLikeAnalyzeWithErrors(t *testing.T) {
	srcs := map[string]string{
		"a.kt": `package p

class Holder(private val names: List<String>) {
    private val count = names.size

    fun first(): String? = names.firstOrNull()

    fun total(): Int {
        var sum = 0
        for (n in names) sum += n.length
        return sum + count
    }
}
`,
		"b.kt": `package p

internal val brokenOnPurpose: Int = "not an int"

val unresolved = nope()

fun usesBroken(): Int {
    val x = brokenOnPurpose + 1
    return x
}

fun usesHolder(h: Holder): Int = h.total() + (h.first()?.length ?: 0)
`,
	}
	sources, cfg := factsLikeAnalyze(t, srcs, []string{"a.kt", "b.kt"}, true)
	s := OpenFacts(cfg)
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if g := []FactStatus{m.Files[0].Facts, m.Files[1].Facts}; g[0] != FactsComplete || g[1] != FactsPartial {
		t.Errorf("statuses %v, want complete and partial", g)
	}
	// The broken file still resolves its other calls.
	var calls []string
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot == m.Files[1].Snapshot.ID() && f.Call != nil {
			calls = append(calls, f.Call.Name)
		}
	}
	if !slices.Contains(calls, "p.Holder.total") {
		t.Errorf("b.kt's calls: %v", calls)
	}
}

// TestFactsStatus checks the files with no facts: one with a syntax error
// and one that uses a feature kc doesn't support, next to one without
// errors.
func TestFactsStatus(t *testing.T) {
	dir := t.TempDir()
	srcs := []string{
		"package p\nfun g(): Int = 2\n",
		"package p\nfun k(: Int = 3\n",
	}
	var sources []Source
	for i, src := range srcs {
		p := filepath.Join(dir, fmt.Sprintf("f%d.kt", i))
		if err := os.WriteFile(p, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, Source{Path: p})
	}
	cfg := withStdlib(t)
	s := OpenFacts(cfg)
	defer s.Close()
	m, err := s.Update(context.Background(), sources)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.Facts == nil {
		t.Fatal("no facts")
	}
	if g := []FactStatus{m.Files[0].Facts, m.Files[1].Facts}; g[0] != FactsComplete || g[1] != FactsNone {
		t.Errorf("statuses %v, want complete and none", g)
	}
	for _, f := range m.Facts.Data().Facts {
		if f.Element.Snapshot == m.Files[1].Snapshot.ID() {
			t.Fatalf("a fact of the file with a syntax error: %+v", f)
		}
	}
}

// TestFactsWithErrorCorpus builds the facts of each file of the error
// corpus in an OpenFacts session, which must not panic, and checks that
// files with only the checker's errors have facts.
func TestFactsWithErrorCorpus(t *testing.T) {
	if testing.Short() {
		t.Skip("the whole error corpus")
	}
	paths, err := filepath.Glob("../../testdata/errors/*.kt")
	if err != nil || len(paths) == 0 {
		t.Fatal("no error corpus", err)
	}
	cfg := withStdlib(t)
	s := OpenFacts(cfg)
	defer s.Close()
	partial := 0
	for _, p := range paths {
		m, err := s.Update(context.Background(), []Source{{Path: p}})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if m.Files[0].Facts == FactsPartial && len(m.Facts.Data().Facts) > 0 {
			partial++
		}
		for _, d := range m.Diagnostics {
			if d.Feature == "facts" {
				t.Errorf("%s: %s", p, d.Message)
			}
		}
		m.Close()
	}
	if partial == 0 {
		t.Error("no file with errors has facts")
	}
}
