package ka

import (
	"fmt"
	"slices"

	"github.com/barteo/kotlin-compiler-go/analysis"
	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// factBuild builds a model's facts (Model.Facts) from its check, as
// package analysis builds its own: despite the errors the checker finds,
// for what it resolved, but with no facts of the files package analysis
// has none of. Those are the files with syntax errors, which the checker
// may have left out, and those that use a feature kc doesn't support; a
// feature error placed in no file stops the facts. A file with errors
// keeps its facts: rules then see what kc resolved there, and what the
// checker reported unresolved is marked so (analysis.Fact.Unresolved),
// as FIR marks it.
type factBuild struct {
	snaps     []*psi.Snapshot
	files     []*syntax.File
	provs     []*lower.Provenance
	rec       facts.Recorder
	cp        *classpath.Path
	checkErrs []*syntax.Error // the check's

	skip   []bool // the files with no facts of their own
	errs   []bool // the files with errors
	anyErr bool   // whether the sources have errors at all
	stop   bool   // an error placed in no file stops the facts

	res    *analysis.Result
	failed string // why the facts couldn't be built, if they couldn't
}

// newFactBuild is the build of the facts of files, which a check reported
// to rec with errors checkErrs, with broken the files with syntax errors
// and diags the model's diagnostics so far.
func newFactBuild(snaps []*psi.Snapshot, files []*syntax.File, provs []*lower.Provenance, rec facts.Recorder, cp *classpath.Path, checkErrs []*syntax.Error, broken map[int]bool, diags []Diagnostic) *factBuild {
	b := &factBuild{snaps: snaps, files: files, provs: provs, rec: rec, cp: cp, checkErrs: checkErrs,
		skip: make([]bool, len(snaps)), errs: make([]bool, len(snaps))}
	for i := range broken {
		b.skip[i], b.errs[i] = true, true
	}
	byPath := make(map[string]int, len(snaps))
	for i, s := range snaps {
		byPath[s.Path()] = i
	}
	for _, d := range diags {
		b.anyErr = true
		i, ok := byPath[d.Path]
		switch {
		case ok:
			b.errs[i] = true
			if d.Feature != "" {
				b.skip[i] = true
			}
		case d.Feature != "":
			// Not in a Kotlin file: the module's (metro). A Java
			// source's errors are its own.
			b.stop = true
		}
	}
	return b
}

// run builds the facts. If the builder panics on sources with errors, it
// tries again without the facts of the files with errors, and then gives
// up, which apply reports; on sources without errors, the panic is kc's
// bug and is passed on.
func (b *factBuild) run() {
	if b.stop {
		return
	}
	res, p := b.try(b.skip)
	if p == nil {
		b.res = res
		return
	}
	if !b.anyErr {
		panic(p)
	}
	skip := slices.Clone(b.skip)
	for i, e := range b.errs {
		skip[i] = skip[i] || e
	}
	if res, p2 := b.try(skip); p2 == nil {
		b.res, b.skip = res, skip
		return
	}
	b.failed = fmt.Sprint(p)
}

func (b *factBuild) try(skip []bool) (res *analysis.Result, p any) {
	defer func() {
		if v := recover(); v != nil {
			res, p = nil, v
		}
	}()
	return facts.Build(b.snaps, b.files, b.provs, b.rec, b.cp, skip, b.checkErrs).(*analysis.Result), nil
}

// apply gives m the facts and each file's FactStatus, and a diagnostic if
// the facts couldn't be built. m's files are those of the build.
func (b *factBuild) apply(m *Model) {
	m.Facts = b.res
	for i, f := range m.Files {
		switch {
		case b.res == nil || b.skip[i]:
			f.Facts = FactsNone
		case b.errs[i]:
			f.Facts = FactsPartial
		default:
			f.Facts = FactsComplete
		}
	}
	if b.failed != "" {
		// Not an error in the sources: a note, as an unsupported
		// feature's is.
		m.Diagnostics = append(m.Diagnostics, Diagnostic{Message: "kc can't build the facts of sources with errors: " + b.failed, Feature: "facts"})
	}
}
