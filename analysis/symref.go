package analysis

import (
	"weak"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// A symRef refers to a checker's symbol, a *types.VarSym, *types.FunSym or
// *types.ClassSym, without keeping it alive: what a Session keeps for its
// next update (state.syms), and a Result for facts.Graft (Result.built),
// to give the symbols a later check finds the numbers of the same ones.
//
// Only the symbols of the long-lived check.Library can be found again by
// a later check: a check makes its sources' symbols anew, and those it
// derives from them, as a library member substituted with a source class
// or a data class's componentN. Those point into the check's syntax trees
// (a symbol's Decl, a ClassSym's), which a strong reference would keep
// alive with them, most of the check's memory. A weak one keeps nothing:
// the library keeps its own symbols alive, which their references still
// find, and the others are collected with the check that made them, as no
// later check could have found them. So symbols are matched just as
// strong references would match them.
//
// Two symRefs are equal if they refer to the same symbol, even after it
// is collected; the zero symRef refers to none.
type symRef struct {
	v weak.Pointer[types.VarSym]
	f weak.Pointer[types.FunSym]
	c weak.Pointer[types.ClassSym]
}

// refOf returns the reference of p, a builder's symbol (builder.syms); the
// zero symRef if p is nil or not a symbol.
func refOf(p any) symRef {
	switch p := p.(type) {
	case *types.VarSym:
		if p != nil {
			return symRef{v: weak.Make(p)}
		}
	case *types.FunSym:
		if p != nil {
			return symRef{f: weak.Make(p)}
		}
	case *types.ClassSym:
		if p != nil {
			return symRef{c: weak.Make(p)}
		}
	}
	return symRef{}
}

// refsOf returns the references of syms.
func refsOf(syms []any) []symRef {
	out := make([]symRef, len(syms))
	for i, p := range syms {
		out[i] = refOf(p)
	}
	return out
}

// valid reports whether r refers to a symbol, alive or not.
func (r symRef) valid() bool { return r != symRef{} }
