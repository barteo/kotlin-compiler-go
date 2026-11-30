package analysis

// A harness that measures what issue #255 would save, on bench/gen output.
// It is skipped unless BENCH255_DIR is set.
// BENCH255_DIR=<gen dir> go test ./analysis -run TestBench255 -v

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/check"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

type phaseRec struct {
	*recorder
	bodies time.Time
}

func (p *phaseRec) Bodies() { p.bodies = time.Now() }

type phaseLookupRec struct {
	lookupRecorder
	bodies *time.Time
}

func (p phaseLookupRec) Bodies() { *p.bodies = time.Now() }

func median(ds []time.Duration) time.Duration {
	s := slices.Clone(ds)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[len(s)/2]
}

// words returns the identifiers of s; with sig, only those outside the
// bodies lower.Signatures skips.
func words(s *psi.Snapshot, sig bool) map[string]bool {
	w := map[string]bool{}
	for id, end := psi.NodeID(1), psi.NodeID(s.NodeCount()+1); id < end; {
		n := s.Node(id)
		if sig && lower.SkippedBody(n) {
			id = n.SubtreeEnd()
			continue
		}
		if n.NumericKind() == psi.KindIDENTIFIER {
			w[strings.Trim(n.Text(), "`")] = true
		}
		id++
	}
	return w
}

// topLevel returns the top-level names of s and whether it declares a
// top-level operator fun.
func topLevel(s *psi.Snapshot) ([]string, bool) {
	var names []string
	op := false
	for c := s.RootNode().FirstChild(); c.Valid(); c = c.NextSibling() {
		switch c.NumericKind() {
		case psi.KindCLASS, psi.KindOBJECT_DECLARATION, psi.KindFUN, psi.KindPROPERTY, psi.KindTYPEALIAS:
			if nm := c.Name(); nm != "" {
				names = append(names, nm)
			}
			if c.NumericKind() == psi.KindFUN && c.ChildKind(psi.KindMODIFIER_LIST).ChildKind(psi.KindOPERATOR_KEYWORD).Valid() {
				op = true
			}
		}
	}
	return names, op
}

// reach returns the files a check of the candidates may need declared, by
// kcls's word rule; keepOps keeps every file with a top-level operator fun.
func reach(snaps []*psi.Snapshot, cand map[int]bool, keepOps bool) map[int]bool {
	byName := map[string][]int{}
	ops := map[int]bool{}
	for i, s := range snaps {
		names, op := topLevel(s)
		for _, n := range names {
			byName[n] = append(byName[n], i)
		}
		ops[i] = op
	}
	out := map[int]bool{}
	var queue []int
	add := func(i int) {
		if !out[i] {
			out[i] = true
			queue = append(queue, i)
		}
	}
	for i := range cand {
		add(i)
	}
	if keepOps {
		for i, op := range ops {
			if op {
				add(i)
			}
		}
	}
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		for w := range words(snaps[i], !cand[i]) {
			for _, j := range byName[w] {
				add(j)
			}
		}
	}
	return out
}

func TestBench255(t *testing.T) {
	dir := os.Getenv("BENCH255_DIR")
	if dir == "" {
		t.Skip("BENCH255_DIR not set")
	}
	reps := 7
	if r, err := strconv.Atoi(os.Getenv("BENCH255_REPS")); err == nil {
		reps = r
	}
	target := os.Getenv("BENCH255_NAME")
	if target == "" {
		target = "compute7"
	}
	editFile := "File7.kt"
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	jobs := runtime.NumCPU()
	lib, err := OpenLibrary(Config{ClassPath: []string{jar}, Jobs: jobs})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ents, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	sort.Strings(ents)
	var snaps []*psi.Snapshot
	edited := -1
	var editText string
	for _, p := range ents {
		b, _ := os.ReadFile(p)
		if filepath.Base(p) == editFile {
			edited, editText = len(snaps), string(b)
		}
		snaps = append(snaps, psi.Parse(p, string(b)))
	}
	ctx := context.Background()
	opts := Options{Warnings: true}
	fmt.Printf("module: %d files, jobs=%d, GOMAXPROCS=%d, reps=%d (median)\n", len(snaps), jobs, runtime.GOMAXPROCS(0), reps)

	// 1. Full Analyze.
	var full *Result
	var ds []time.Duration
	for range reps {
		t0 := time.Now()
		full, err = lib.Analyze(ctx, snaps, opts)
		if err != nil {
			t.Fatal(err)
		}
		ds = append(ds, time.Since(t0))
	}
	nerr := 0
	for _, d := range full.Diagnostics() {
		if d.Severity == "error" {
			nerr++
		}
	}
	fmt.Printf("%-62s %8v   (errors: %d)\n", "Library.Analyze, all files", median(ds).Round(time.Millisecond), nerr)

	// 2. Session.Update after a body-only edit.
	sess := lib.Session()
	if _, err := sess.Update(ctx, snaps, opts); err != nil {
		t.Fatal(err)
	}
	editSnap := func(n int) *psi.Snapshot {
		txt := strings.Replace(editText, "    fun bump(by: Int): Int {\n", "    fun bump(by: Int): Int {\n        val kcEdit = "+strconv.Itoa(n)+"\n", 1)
		if txt == editText {
			t.Fatal("edit didn't apply")
		}
		return psi.Parse(snaps[edited].Path(), txt)
	}
	ds = nil
	cur := slices.Clone(snaps)
	for k := range reps + 1 {
		cur = slices.Clone(cur)
		cur[edited] = editSnap(k)
		if signatureHash(cur[edited]) != signatureHash(snaps[edited]) {
			t.Fatal("edit changed the signature")
		}
		t0 := time.Now()
		if _, err := sess.Update(ctx, cur, opts); err != nil {
			t.Fatal(err)
		}
		if k > 0 {
			ds = append(ds, time.Since(t0))
		}
	}
	st := sess.Stats()
	updateEdit := median(ds)
	fmt.Printf("%-62s %8v   (incremental %d/%d)\n", "Session.Update after a body-only edit (today)", updateEdit.Round(time.Millisecond), st.Incremental, st.Updates)

	// 2b. Its phases, as incremental runs them: the edited file lowered
	// whole, the others' signatures, the check with Only.
	var lowT, sigT, bodT []time.Duration
	for range reps {
		low := make([]lowered, len(cur))
		t0 := time.Now()
		parallel(len(cur), jobs, func(i int) {
			if i == edited {
				low[i] = lowerSnapshot(cur[i])
			} else {
				low[i] = lowerSignatures(cur[i])
			}
		})
		t1 := time.Now()
		files := make([]*syntax.File, len(cur))
		for i := range low {
			files[i] = low[i].file
		}
		var bt time.Time
		r := phaseLookupRec{lookupRecorder{newRecorder()}, &bt}
		copts := check.Options{Warnings: true, Raw: true, JVMTarget: lib.major, Only: map[*syntax.File]bool{files[edited]: true}}
		if _, err := check.CheckOptions(ctx, files, lib.lib, jobs, r, copts); err != nil {
			t.Fatal(err)
		}
		t2 := time.Now()
		lowT, sigT, bodT = append(lowT, t1.Sub(t0)), append(sigT, bt.Sub(t1)), append(bodT, t2.Sub(bt))
	}
	lowM, sigM, bodM := median(lowT), median(sigT), median(bodT)
	rest := updateEdit - lowM - sigM - bodM
	fmt.Printf("  %-60s %8v\n", "lower (edited whole, 200 others signatures-only)", lowM.Round(time.Millisecond))
	fmt.Printf("  %-60s %8v\n", "check.signatures over all files (serial)", sigM.Round(time.Millisecond))
	fmt.Printf("  %-60s %8v\n", "check bodies of the edited file", bodM.Round(time.Millisecond))
	fmt.Printf("  %-60s %8v\n", "rest (diff, remap, build facts, state)", rest.Round(time.Millisecond))

	// 3. Searches, as kcls runs them today: a fresh Analyze of the
	// candidates, the files they reach declared.
	cand := map[int]bool{}
	for i, s := range snaps {
		if words(s, false)[target] {
			cand[i] = true
		}
	}
	search := func(label string, set map[int]bool) (time.Duration, []time.Duration) {
		var sub []*psi.Snapshot
		decl := map[string]bool{}
		for i, s := range snaps {
			if set[i] {
				sub = append(sub, s)
				if !cand[i] {
					decl[s.Path()] = true
				}
			}
		}
		var ds []time.Duration
		var r *Result
		for range reps {
			t0 := time.Now()
			r, err = lib.Analyze(ctx, sub, Options{Warnings: true, Declared: decl})
			if err != nil {
				t.Fatal(err)
			}
			ds = append(ds, time.Since(t0))
		}
		ne := 0
		for _, d := range r.Diagnostics() {
			if d.Severity == "error" {
				ne++
			}
		}
		// Phases of the same check.
		var phases [3][]time.Duration
		for range reps {
			low := make([]lowered, len(sub))
			only := map[*syntax.File]bool{}
			t0 := time.Now()
			parallel(len(sub), jobs, func(i int) {
				if decl[sub[i].Path()] {
					low[i] = lowerSignatures(sub[i])
				} else {
					low[i] = lowerSnapshot(sub[i])
				}
			})
			t1 := time.Now()
			files := make([]*syntax.File, len(sub))
			for i := range low {
				files[i] = low[i].file
				if !decl[sub[i].Path()] {
					only[files[i]] = true
				}
			}
			pr := &phaseRec{recorder: newRecorder()}
			copts := check.Options{Warnings: true, Raw: true, JVMTarget: lib.major, Only: only}
			if _, err := check.CheckOptions(ctx, files, lib.lib, jobs, pr, copts); err != nil {
				t.Fatal(err)
			}
			t2 := time.Now()
			phases[0] = append(phases[0], t1.Sub(t0))
			phases[1] = append(phases[1], pr.bodies.Sub(t1))
			phases[2] = append(phases[2], t2.Sub(pr.bodies))
		}
		m := median(ds)
		fmt.Printf("%-62s %8v   (%d checked + %d declared, errors: %d)\n", label, m.Round(time.Millisecond), len(cand), len(sub)-len(cand), ne)
		return m, []time.Duration{median(phases[0]), median(phases[1]), median(phases[2])}
	}
	fmt.Printf("\nsearch for %q: %d candidate files\n", target, len(cand))
	all := map[int]bool{}
	for i := range snaps {
		all[i] = true
	}
	r1 := reach(snaps, cand, true)
	r2 := reach(snaps, cand, false)
	mKcls, phK := search("Analyze, kcls reach (operator files kept)", r1)
	search("Analyze, reach without the operator rule", r2)
	mAll, _ := search("Analyze, every other file declared", all)
	_ = mAll
	fmt.Printf("  %-60s %8v\n", "lower (candidates whole, others signatures-only)", phK[0].Round(time.Millisecond))
	fmt.Printf("  %-60s %8v\n", "check.signatures over the declared + checked files", phK[1].Round(time.Millisecond))
	fmt.Printf("  %-60s %8v\n", "check bodies of the candidates", phK[2].Round(time.Millisecond))
	restS := mKcls - phK[0] - phK[1] - phK[2]
	fmt.Printf("  %-60s %8v\n", "rest (build facts)", restS.Round(time.Millisecond))

	// Lower the candidates whole, alone: what a search on a session would
	// still lower.
	ds = nil
	for range reps {
		t0 := time.Now()
		parallel(len(snaps), jobs, func(i int) {
			if cand[i] {
				lowerSnapshot(snaps[i])
			}
		})
		ds = append(ds, time.Since(t0))
	}
	lowCand := median(ds)

	fmt.Printf("\nprojections (lower bounds: declarations reused for free)\n")
	upd := updateEdit - sigM - lowM + lowM/time.Duration(len(cur))
	fmt.Printf("%-62s %8v   (%.1fx)\n", "#3 Update after body edit, declarations reused", upd.Round(time.Millisecond), float64(updateEdit)/float64(upd))
	par := updateEdit - sigM + sigM/time.Duration(jobs)
	fmt.Printf("%-62s %8v   (%.1fx)\n", fmt.Sprintf("#3 Update, signature pass ideally parallel (%d jobs)", jobs), par.Round(time.Millisecond), float64(updateEdit)/float64(par))
	srch := lowCand + phK[2] + restS
	fmt.Printf("%-62s %8v   (%.1fx vs kcls today)\n", "#2 Session.Search: lower + check + build candidates only", srch.Round(time.Millisecond), float64(mKcls)/float64(srch))
}

func benchSetup(b *testing.B) (*Library, []*psi.Snapshot, int, string) {
	dir := os.Getenv("BENCH255_DIR")
	if dir == "" {
		b.Skip()
	}
	jar, _ := classpath.FindStdlib()
	lib, err := OpenLibrary(Config{ClassPath: []string{jar}, Jobs: runtime.NumCPU()})
	if err != nil {
		b.Fatal(err)
	}
	ents, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	sort.Strings(ents)
	var snaps []*psi.Snapshot
	edited, text := -1, ""
	for _, p := range ents {
		d, _ := os.ReadFile(p)
		if filepath.Base(p) == "File7.kt" {
			edited, text = len(snaps), string(d)
		}
		snaps = append(snaps, psi.Parse(p, string(d)))
	}
	return lib, snaps, edited, text
}

func BenchmarkB255Update(b *testing.B) {
	lib, snaps, edited, text := benchSetup(b)
	ctx := context.Background()
	s := lib.Session()
	s.Update(ctx, snaps, Options{Warnings: true})
	n := 0
	for b.Loop() {
		n++
		cur := slices.Clone(snaps)
		cur[edited] = psi.Parse(snaps[edited].Path(), strings.Replace(text, "    fun bump(by: Int): Int {\n", "    fun bump(by: Int): Int {\n        val kcEdit = "+strconv.Itoa(n)+"\n", 1))
		if _, err := s.Update(ctx, cur, Options{Warnings: true}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkB255Search(b *testing.B) {
	lib, snaps, _, _ := benchSetup(b)
	ctx := context.Background()
	decl := map[string]bool{}
	for _, s := range snaps {
		if !words(s, false)["compute7"] {
			decl[s.Path()] = true
		}
	}
	for b.Loop() {
		if _, err := lib.Analyze(ctx, snaps, Options{Warnings: true, Declared: decl}); err != nil {
			b.Fatal(err)
		}
	}
}

func heapNow() (alloc, total uint64) {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc, m.TotalAlloc
}

// TestMem255 measures the heap a Session retains today, and what its
// updates and kcls's searches allocate.
func TestMem255(t *testing.T) {
	dir := os.Getenv("BENCH255_DIR")
	if dir == "" {
		t.Skip("BENCH255_DIR not set")
	}
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	lib, err := OpenLibrary(Config{ClassPath: []string{jar}, Jobs: runtime.NumCPU()})
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ents, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	sort.Strings(ents)
	var snaps []*psi.Snapshot
	edited, text := -1, ""
	for _, p := range ents {
		b, _ := os.ReadFile(p)
		if filepath.Base(p) == "File7.kt" {
			edited, text = len(snaps), string(b)
		}
		snaps = append(snaps, psi.Parse(p, string(b)))
	}
	ctx := context.Background()
	opts := Options{Warnings: true}
	mb := func(b uint64) string { return fmt.Sprintf("%7.1f MB", float64(b)/(1<<20)) }
	// Warm the class table.
	if _, err := lib.Analyze(ctx, snaps, opts); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("module: %d files\n", len(snaps))
	base, _ := heapNow()
	fmt.Printf("%-66s %s\n", "heap: library (warm) + parsed snapshots", mb(base))
	sess := lib.Session()
	res, err := sess.Update(ctx, snaps, opts)
	if err != nil {
		t.Fatal(err)
	}
	_ = res
	h1, _ := heapNow()
	fmt.Printf("%-66s %s\n", "session state retained today (after a full update)", mb(h1-base))
	cur := slices.Clone(snaps)
	var allocs []uint64
	for k := range 6 {
		cur = slices.Clone(cur)
		cur[edited] = psi.Parse(snaps[edited].Path(), strings.Replace(text, "    fun bump(by: Int): Int {\n", "    fun bump(by: Int): Int {\n        val kcEdit = "+strconv.Itoa(k)+"\n", 1))
		_, t0 := heapNow()
		r, err := sess.Update(ctx, cur, opts)
		if err != nil {
			t.Fatal(err)
		}
		_, t1 := heapNow()
		allocs = append(allocs, t1-t0)
		_ = r
	}
	h2, _ := heapNow()
	sort.Slice(allocs, func(i, j int) bool { return allocs[i] < allocs[j] })
	fmt.Printf("%-66s %s\n", "session state retained after 6 body edits", mb(h2-base))
	fmt.Printf("%-66s %s\n", "allocated per body-edit Update", mb(allocs[len(allocs)/2]))
	decl := map[string]bool{}
	for _, s := range snaps {
		if !words(s, false)["compute7"] {
			decl[s.Path()] = true
		}
	}
	_, t0 := heapNow()
	if _, err := lib.Analyze(ctx, snaps, Options{Warnings: true, Declared: decl}); err != nil {
		t.Fatal(err)
	}
	_, t1 := heapNow()
	fmt.Printf("%-66s %s\n", "allocated per kcls search (Analyze, 2 checked)", mb(t1-t0))
	_, t0 = heapNow()
	if _, err := lib.Analyze(ctx, snaps, opts); err != nil {
		t.Fatal(err)
	}
	_, t1 = heapNow()
	fmt.Printf("%-66s %s\n", "allocated per full Analyze", mb(t1-t0))
	runtime.KeepAlive(sess)
}

// TestB255Same checks, on BENCH255_DIR's module, that a Session's
// incremental updates have the result Analyze has: after a body edit, a
// signature edit, and one that adds a conflicting declaration.
func TestB255Same(t *testing.T) {
	dir := os.Getenv("BENCH255_DIR")
	if dir == "" {
		t.Skip("BENCH255_DIR not set")
	}
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	lib := openLib(t, Config{ClassPath: []string{jar}, Jobs: runtime.NumCPU()})
	ents, _ := filepath.Glob(filepath.Join(dir, "*.kt"))
	sort.Strings(ents)
	var snaps []*psi.Snapshot
	edited, text := -1, ""
	for _, p := range ents {
		b, _ := os.ReadFile(p)
		if filepath.Base(p) == "File7.kt" {
			edited, text = len(snaps), string(b)
		}
		snaps = append(snaps, psi.Parse(p, string(b)))
	}
	ctx := context.Background()
	opts := Options{Warnings: true}
	sess := lib.Session()
	if _, err := sess.Update(ctx, snaps, opts); err != nil {
		t.Fatal(err)
	}
	edits := []struct{ name, text string }{
		{"body", strings.Replace(text, "    fun bump(by: Int): Int {\n", "    fun bump(by: Int): Int {\n        val kcEdit = compute3(2)\n", 1)},
		{"signature", text + "\nfun kcEdit7(): Int = compute3(1).toInt()\n"},
		{"conflict", text + "\nfun helper7(s: String?): Int = 1\nclass Item7Dup { fun bump(by: Int): Int = 1\n fun bump(by: Int): Int = 2 }\n"},
		{"body again", strings.Replace(text, "    fun bump(by: Int): Int {\n", "    fun bump(by: Int): Int {\n        val kcEdit = undefinedThing\n", 1)},
	}
	before := sess.Stats().Incremental
	for _, e := range edits {
		cur := slices.Clone(snaps)
		cur[edited] = psi.Parse(snaps[edited].Path(), e.text)
		got, err := sess.Update(ctx, cur, opts)
		if err != nil {
			t.Fatal(err)
		}
		sameAsAnalyze(t, lib, got, cur, opts, e.name)
	}
	t.Logf("incremental updates: %d of %d", sess.Stats().Incremental-before, len(edits))
}
