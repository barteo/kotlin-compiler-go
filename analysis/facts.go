package analysis

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/analysis/internal/facts"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/psi"
)

// The hooks analysis/ka builds facts from its own check with.
func init() {
	facts.NewRecorder = func() facts.Recorder { return newRecorder() }
	facts.Build = func(snaps []*psi.Snapshot, files []*syntax.File, provs []*lower.Provenance, rec facts.Recorder, cp *classpath.Path, skip []bool, errs []*syntax.Error) any {
		res := &Result{}
		b := newBuilder(res, snaps, files, provs, rec.(*recorder))
		b.cp = cp
		b.broken = skip
		b.setErrors(errs)
		b.build()
		res.built = refsOf(b.syms)
		return res
	}
	facts.Graft = func(dst, src any, from map[psi.SnapshotID]bool) any {
		return graft(dst.(*Result), src.(*Result), from)
	}
}

// graft is facts.Graft. A symbol declared in a file in from is src's,
// with the ID of dst's symbol of that declaration, if it has one.
func graft(dst, src *Result, from map[psi.SnapshotID]bool) *Result {
	out := &Result{symbols: slices.Clone(dst.symbols), index: dst.index, diags: dst.diags, completion: dst.completion, built: dst.built}
	byPtr := make(map[symRef]uint32, len(dst.built))
	for i, p := range dst.built {
		if p.valid() {
			byPtr[p] = uint32(i + 1)
		}
	}
	byDecl := map[declKey]uint32{}
	for _, s := range dst.symbols {
		if s.Declaration != nil {
			byDecl[declKey{*s.Declaration, s.Kind, s.Name}] = s.ID
		}
	}
	ids := make([]uint32, len(src.symbols))
	renumber := func(id uint32) uint32 {
		if id == 0 || int(id) > len(ids) {
			return 0
		}
		if n := ids[id-1]; n != 0 {
			return n
		}
		s := src.symbols[id-1]
		s.Name = strings.TrimSuffix(s.Name, facts.Hidden)
		s.QualifiedName = strings.ReplaceAll(s.QualifiedName, facts.Hidden, "")
		var n uint32
		if int(id) <= len(src.built) && src.built[id-1].valid() {
			n = byPtr[src.built[id-1]]
		}
		if n == 0 && s.Declaration != nil {
			n = byDecl[declKey{*s.Declaration, s.Kind, s.Name}]
			if n != 0 && from[s.Declaration.Snapshot] {
				// Declared in a file whose facts are src's: as src's
				// check has it, its type an error one where that check
				// couldn't resolve it.
				s.ID = n
				out.symbols[n-1] = s
			}
		}
		if n == 0 {
			n = uint32(len(out.symbols) + 1)
			s.ID = n
			out.symbols = append(out.symbols, s)
			out.built = append(out.built[:len(out.built):len(out.built)], symRef{})
		}
		ids[id-1] = n
		return n
	}
	out.files = slices.Clone(dst.files)
	for i := range out.files {
		snap := out.files[i].snap
		j, ok := src.index[snap]
		if !from[snap] || !ok {
			continue
		}
		ff := src.files[j].own()
		ff.renumber(renumber)
		out.files[i] = ff
	}
	return out
}
