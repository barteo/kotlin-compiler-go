package ka

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/barteo/kotlin-compiler-go/analysis"
	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/check"
	"github.com/barteo/kotlin-compiler-go/internal/driver"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// Fragment is a source set of a multiplatform module, as Gradle's
// multiplatform compilations have them: common, jvm, and so on. A file
// is in the fragment whose root it is under; each fragment refines the
// fragments Refines names, whose declarations it sees. K2 checks each
// fragment on its own, against the expect declarations of the fragments
// it refines whose actual ones it doesn't see. A session checks the
// module as one platform compilation, where the actual declarations stand
// for the expect ones (keepExpects): its facts session, given fragments,
// then checks the files of each fragment that doesn't see all the actual
// declarations again, with those expect declarations in their place, and
// their facts are that check's.
type Fragment struct {
	Name    string
	Roots   []string
	Refines []string
}

// fragmentOf returns the index of the fragment of each of snaps, -1 if it
// is under no fragment's root: the one with the longest such root.
func fragmentOf(fragments []Fragment, snaps []*psi.Snapshot) []int {
	out := make([]int, len(snaps))
	for i, snap := range snaps {
		out[i] = -1
		best := -1
		path := filepath.Clean(snap.Path())
		for k, f := range fragments {
			for _, r := range f.Roots {
				r = filepath.Clean(r)
				if (path == r || strings.HasPrefix(path, r+string(filepath.Separator))) && len(r) > best {
					out[i], best = k, len(r)
				}
			}
		}
	}
	return out
}

// closure returns the fragments fragment k sees: itself and those it
// refines, directly or not.
func closure(fragments []Fragment, k int) map[int]bool {
	byName := make(map[string]int, len(fragments))
	for i, f := range fragments {
		byName[f.Name] = i
	}
	seen := map[int]bool{k: true}
	work := []int{k}
	for len(work) > 0 {
		f := fragments[work[len(work)-1]]
		work = work[:len(work)-1]
		for _, r := range f.Refines {
			if j, ok := byName[r]; ok && !seen[j] {
				seen[j] = true
				work = append(work, j)
			}
		}
	}
	return seen
}

// fragmentFacts gives the files of each of the session's fragments that
// doesn't see all the actual declarations the facts of their own view
// (Fragment): m.Facts is the facts of the whole module's check. A view
// whose check fails leaves the facts as they are, and so does one that
// finds errors in a file that the module's check didn't.
func (s *Session) fragmentFacts(ctx context.Context, m *Model, snaps []*psi.Snapshot, lib *check.Library, java *driver.JavaSources, jobs int, base check.Options, first []*syntax.File) {
	if m.Facts == nil || len(s.fragments) == 0 {
		return
	}
	of := fragmentOf(s.fragments, snaps)
	errPaths := map[string]bool{}
	for _, d := range m.Diagnostics {
		errPaths[d.Path] = true
	}
	for k := range s.fragments {
		sees := closure(s.fragments, k)
		visible := make([]bool, len(snaps))
		has := false
		for i, f := range of {
			visible[i] = f >= 0 && sees[f]
			has = has || f == k
		}
		if !has {
			continue
		}
		files, provs, broken, ex := lowerView(snaps, nil, jobs, false, true, visible)
		if !ex.hidden {
			continue // it sees them all: the module's view
		}
		v := view{files: files, provs: provs, broken: broken, in: func(i int) bool { return of[i] == k }}
		viewFacts(ctx, m, snaps, lib, java, jobs, base, first, v, func(path string, viewErr bool) bool {
			return !viewErr || errPaths[path]
		})
	}
}

// plainFacts gives every file the facts of the plain view of the
// module's sources (plainView), as one module of all its fragments is to
// FIR: a session without fragments is stock detekt-cli's single module.
// Its errors, which that view is expected to have, don't stop them.
func plainFacts(ctx context.Context, m *Model, snaps []*psi.Snapshot, lib *check.Library, java *driver.JavaSources, jobs int, base check.Options, first []*syntax.File) {
	if m.Facts == nil {
		return
	}
	files, provs, broken, _ := lowerAll(snaps, nil, jobs, false, true)
	changed, ambiguous := plainView(files)
	if !changed {
		return
	}
	base.Ambiguous = ambiguous
	v := view{files: files, provs: provs, broken: broken, in: func(int) bool { return true }}
	viewFacts(ctx, m, snaps, lib, java, jobs, base, first, v, func(string, bool) bool { return true })
}

// view is another lowering of a model's sources, whose check gives the
// files in it facts of their own.
type view struct {
	files  []*syntax.File
	provs  []*lower.Provenance
	broken map[int]bool
	in     func(i int) bool // the files whose facts are the view's
}

// viewFacts checks the files in v and grafts their facts into m.Facts:
// those of each file keep reports, given the file's path and whether the
// view's check found errors in it. A check that fails leaves m.Facts as
// it is. first are the model's own files, which the Java sources get
// back.
func viewFacts(ctx context.Context, m *Model, snaps []*psi.Snapshot, lib *check.Library, java *driver.JavaSources, jobs int, base check.Options, first []*syntax.File, v view, keep func(path string, viewErr bool) bool) {
	only := map[*syntax.File]bool{}
	skip := map[int]bool{}
	all := true
	for i, f := range v.files {
		if v.in(i) && !v.broken[i] {
			only[f] = true
		} else {
			skip[i] = true
			all = false
		}
	}
	if all {
		only = nil
	}
	if java != nil {
		java.SetKotlin(v.files)
	}
	rec, errs, err := checkFiles(ctx, v.files, lib, jobs, base, only, namesIn(snaps, v.files, only), true, false)
	if java != nil {
		java.SetKotlin(first)
	}
	if err != nil || rec.facts == nil {
		return
	}
	viewErrs := map[string]bool{}
	for _, e := range errs {
		if !e.IsWarning() {
			viewErrs[e.File] = true
		}
	}
	fb := newFactBuild(snaps, v.files, v.provs, rec.facts, m.lib.cp, errs, skip, m.Diagnostics)
	fb.run()
	if fb.res == nil {
		return
	}
	from := map[psi.SnapshotID]bool{}
	for i, snap := range snaps {
		if v.in(i) && !fb.skip[i] && keep(snap.Path(), viewErrs[snap.Path()]) {
			from[snap.ID()] = true
		}
	}
	if len(from) > 0 {
		m.Facts = facts.Graft(m.Facts, fb.res, from).(*analysis.Result)
	}
}
