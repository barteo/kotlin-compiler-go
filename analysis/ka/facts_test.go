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
	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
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

// TestFactsLikeAnalyzeMemberImports checks that an OpenFacts session's
// facts of the names imports of members end with are package analysis's:
// the members, which its checker tells the session's recorder of.
func TestFactsLikeAnalyzeMemberImports(t *testing.T) {
	srcs := map[string]string{
		"a.kt": `package p

import kotlin.time.Duration.Companion.ZERO
import kotlin.time.Duration.Companion.parse
import p.O.prop

object O {
    val prop = 1
}

fun f() = ZERO.hashCode() + parse("1s").hashCode() + prop
`,
	}
	factsLikeAnalyze(t, srcs, []string{"a.kt"}, false)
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

// TestFactsCRLF reads a file with Windows line separators, as a checkout
// on Windows has them: its parse is of the text with "\n" separators, as
// kotlinc's and the JVM's PSI are, so it has no syntax errors and has facts.
func TestFactsCRLF(t *testing.T) {
	dir := t.TempDir()
	src := "package p\n\n// g\nfun g(): Int = 2\n\nval s = \"\"\"a\nb\"\"\"\n"
	p := filepath.Join(dir, "f.kt")
	if err := os.WriteFile(p, []byte(strings.ReplaceAll(src, "\n", "\r\n")), 0o666); err != nil {
		t.Fatal(err)
	}
	s := OpenFacts(withStdlib(t))
	defer s.Close()
	m, err := s.Update(context.Background(), []Source{{Path: p}})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	f := m.Files[0]
	if f.Snapshot.Source() != src {
		t.Errorf("parsed %q, want %q", f.Snapshot.Source(), src)
	}
	if f.Facts != FactsComplete {
		t.Errorf("facts %v, want complete", f.Facts)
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

// TestFactsAfterErrors checks that an update of a session with facts
// whose sources gained errors since the last one builds every file's
// facts again, and that one that fixes them makes them complete.
func TestFactsAfterErrors(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.kt")
	b := filepath.Join(dir, "b.kt")
	write := func(p, src string) {
		if err := os.WriteFile(p, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	write(a, "package p\nfun g(): Int = 2\n")
	write(b, "package p\nfun f(): Int = g()\n")
	cfg := withStdlib(t)
	s := OpenFacts(cfg)
	defer s.Close()
	sources := []Source{{Path: a}, {Path: b}}
	for i, step := range []struct {
		b    string
		want [2]FactStatus
	}{
		{"package p\nfun f(): Int = g()\n", [2]FactStatus{FactsComplete, FactsComplete}},
		{"package p\nfun f(): Int = g() + nope()\n", [2]FactStatus{FactsComplete, FactsPartial}},
		{"package p\nfun f(): Int = g() + 1\n", [2]FactStatus{FactsComplete, FactsComplete}},
	} {
		write(b, step.b)
		m, err := s.Update(context.Background(), sources)
		if err != nil {
			t.Fatal(err)
		}
		if g := [2]FactStatus{m.Files[0].Facts, m.Files[1].Facts}; g != step.want {
			t.Errorf("step %d: statuses %v, want %v", i, g, step.want)
		}
		perFile := [2]int{}
		for _, f := range m.Facts.Data().Facts {
			for j, mf := range m.Files {
				if f.Element.Snapshot == mf.Snapshot.ID() {
					perFile[j]++
				}
			}
		}
		if perFile[0] == 0 || perFile[1] == 0 {
			t.Errorf("step %d: facts by file %v", i, perFile)
		}
		m.Close()
	}
}

// TestFactsBuildPanics checks what an update does when package analysis's
// builder panics: on sources with errors, it builds the facts again
// without the files with errors, or else has none and says why; on
// sources without errors, the panic is kc's bug, and the update panics.
func TestFactsBuildPanics(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.kt")
	b := filepath.Join(dir, "b.kt")
	for p, src := range map[string]string{a: "package p\nfun g(): Int = 2\n", b: "package p\nfun f(): Int = g() + nope()\n"} {
		if err := os.WriteFile(p, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	build := facts.Build
	defer func() { facts.Build = build }()
	cfg := withStdlib(t)
	s := OpenFacts(cfg)
	defer s.Close()

	// The builder panics unless the file with errors is left out.
	facts.Build = func(snaps []*psi.Snapshot, files []*syntax.File, provs []*lower.Provenance, rec facts.Recorder, cp *classpath.Path, skip []bool, errs []*syntax.Error) any {
		if skip == nil || !skip[1] {
			panic("boom")
		}
		return build(snaps, files, provs, rec, cp, skip, errs)
	}
	m, err := s.Update(context.Background(), []Source{{Path: a}, {Path: b}})
	if err != nil {
		t.Fatal(err)
	}
	if g := [2]FactStatus{m.Files[0].Facts, m.Files[1].Facts}; m.Facts == nil || g != [2]FactStatus{FactsComplete, FactsNone} {
		t.Errorf("retry: facts %v, statuses %v", m.Facts != nil, g)
	}
	m.Close()

	// It always panics.
	facts.Build = func([]*psi.Snapshot, []*syntax.File, []*lower.Provenance, facts.Recorder, *classpath.Path, []bool, []*syntax.Error) any {
		panic("boom")
	}
	m, err = s.Update(context.Background(), []Source{{Path: a}, {Path: b}})
	if err != nil {
		t.Fatal(err)
	}
	if m.Facts != nil || m.Files[0].Facts != FactsNone || !slices.ContainsFunc(m.Diagnostics, func(d Diagnostic) bool {
		return d.Feature == "facts" && strings.Contains(d.Message, "boom")
	}) {
		t.Errorf("gave up: facts %v, diagnostics %v", m.Facts != nil, m.Diagnostics)
	}
	m.Close()

	// Without errors, the panic is passed on.
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic on sources without errors")
			}
		}()
		m, _ := s.Update(context.Background(), []Source{{Path: a}})
		if m != nil {
			m.Close()
		}
	}()
}
