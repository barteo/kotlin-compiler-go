package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// inferredBound is a type argument a call infers out of a bound of its
// type parameter: K2's UPPER_BOUND_VIOLATED_DEPRECATION_WARNING.
type inferredBound struct {
	tp              *types.TypeParamSym
	bound, inferred types.Type
}

// noteInferredBounds records call x, once its system s is solved, if one
// of the type parameters tps it infers, through sub, is out of one of its
// bounds over it and others of the call's type parameters all. K2
// doesn't check a fixed variable against such a bound, B : Builder<B,
// S>, as it checks it against a proper one, one over the variable alone,
// B : Builder<B>, or one over the others alone, T : IBar<S>: it checks
// the inferred arguments against them once the call is complete, which
// only warned before Kotlin 2.5: removeTraitIfPresent() of KT-85405
// compiles. kc warns where it is certain: not of platform types,
// of captured stars it approximates, or of a plugin's code.
func (c *Checker) noteInferredBounds(x *syntax.Call, tps, all []*types.TypeParamSym, sub types.Subst, s *system) {
	if c.state.plugin {
		return
	}
	for _, tp := range tps {
		if b, t, ok := c.outOfSelfBound(tp, all, sub, s); ok {
			if c.inferredBounds == nil {
				c.inferredBounds = map[*syntax.Call]inferredBound{}
			}
			c.inferredBounds[x] = inferredBound{tp, b, t}
			return
		}
	}
	delete(c.inferredBounds, x)
}

// outOfSelfBound returns the bound over type parameter tp and others of
// all that the type argument t that system s infers for tp, through sub,
// is out of, if kc is certain it is (see noteInferredBounds).
func (c *Checker) outOfSelfBound(tp *types.TypeParamSym, all []*types.TypeParamSym, sub types.Subst, s *system) (b, t types.Type, ok bool) {
	tv := s.varOf(sub[tp].T)
	if tv != nil && tv.outerBound.K != types.Invalid {
		// Out of a bound by an outer call's variable (see fix).
		return s.final(tv.outerBound), s.final(sub.Apply(types.ParamType(tp))), true
	}
	if tv == nil || tv.uninferred || tv.argOut || tv.boundErr || tv.approx || tv.star || tv.proj || tv.synth || tv.capt.V != types.Inv {
		return b, t, false
	}
	if t = s.final(sub.Apply(types.ParamType(tp))); !certainType(t) {
		return b, t, false
	}
	for _, b := range tp.Bounds {
		if !tv.warnBounds && !selfDependentBound(b, tp, all) {
			// A proper bound, or one over tp alone or over the others
			// alone, is a constraint of K2's: out of it, the call is an
			// error (see fix), or the type argument is the intersection
			// with it, which kc approximates, empty or not (see
			// noteEmptyIntersection).
			continue
		}
		if b = s.final(sub.Apply(b)); certainType(b) && !c.subtype(t, b) {
			return b, t, true
		}
	}
	return b, t, false
}

// underscoreBounds checks the type arguments call x, of candidate cd,
// infers for its arguments _ against their bounds over the call's other
// type parameters, once its system s is solved. One written _ is an
// explicit type argument to K2: out of such a bound, the call is an
// error, but as of Kotlin 2.5 K2 takes it with the bound, as an inferred
// one (see inferredBoundsError): makeC<_, _>("") into a C<*, *> compiles. One kc adds for an argument the call is
// given too few of is inferred, and only warned of (see
// noteInferredBounds).
func (c *Checker) underscoreBounds(x *syntax.Call, cd *candidate, s *system) {
	if c.state.plugin {
		return
	}
	var padded []*types.TypeParamSym
	for j, tp := range cd.tparams {
		switch {
		case j >= len(x.TypeArgs) || !x.TypeArgs[j].Underscore:
		case x.TypeArgs[j].Padded:
			padded = append(padded, tp)
		default:
			if b, t, ok := c.outOfSelfBound(tp, cd.tparams, cd.sub, s); ok && !c.subtype(allStars(b), allStars(t)) {
				c.errorf(x.TypeArgs[j].P, "UPPER_BOUND_VIOLATED", "type argument is not within its bounds: type parameter '%s' must be subtype of '%s', but actual: '%s'", tp.Name, b, t)
			}
		}
	}
	c.noteInferredBounds(x, padded, cd.tparams, cd.sub, s)
}

// certainType reports whether t is a type kc judges bounds of as K2
// does: known, without variables or platform types.
func certainType(t types.Type) bool {
	return t.K != types.Invalid && !t.HasVars() && !t.Has(func(u types.Type) bool { return u.K == types.Invalid || u.P })
}

// inferredBoundErrors reports the calls of the file whose inferred type
// arguments are out of their bounds (see inferredBoundsError and
// inferredAliasBounds).
func (c *Checker) inferredBoundErrors() {
	if len(c.inferredBounds) == 0 && len(c.inferAliasArgs) == 0 {
		return
	}
	walkCode(c.file.Decls, func(n any) bool {
		if x, ok := n.(*syntax.Call); ok && !c.inferredBoundsError(x, delegateAt(x, calleePos(x))) {
			c.inferredAliasBounds(x)
		}
		return true
	})
}

// inferredBoundsError reports the type argument out of its bound that
// call x infers (see noteInferredBounds) at p, and whether there is one.
//
// Kotlin 2.5 (DontIgnoreUpperBoundViolatedOnImplicitArguments) makes it
// an error, but K2 then takes the type argument with the bound, inferred
// & Captured(*): it is out of it only if the bound's class isn't a
// subtype of the inferred type's, as String of E : C<E, S>, or Sh<T> of
// Q : C<Q, T>, Sh<T>; not Any, nor SmithyBuilder<S> of B :
// AbstractShapeBuilder<B, S>, an AbstractShapeBuilder<B, S> :
// SmithyBuilder<S>.
func (c *Checker) inferredBoundsError(x *syntax.Call, p syntax.Pos) bool {
	e, ok := c.inferredBounds[x]
	if ok && !c.subtype(allStars(e.bound), allStars(e.inferred)) {
		c.errorf(p, "UPPER_BOUND_VIOLATED", "type argument is not within its bounds: type parameter '%s' must be subtype of '%s', but actual: '%s'", e.tp.Name, e.bound, e.inferred)
	}
	return ok
}

// allStars returns class type t with stars for all its type arguments,
// or t if it isn't a class type.
func allStars(t types.Type) types.Type {
	if t.K != types.Class || t.C == nil || len(t.C.TypeParams) == 0 {
		return t
	}
	args := make([]types.Arg, len(t.C.TypeParams))
	for i := range args {
		args[i] = types.Arg{V: types.Star}
	}
	u := types.GenericType(t.C, args)
	u.N = t.N
	return u
}

// selfDependentBound reports whether bound b of type parameter tp, one of
// tps, mentions tp and another of tps, B : Builder<B, S>.
func selfDependentBound(b types.Type, tp *types.TypeParamSym, tps []*types.TypeParamSym) bool {
	return b.Has(func(u types.Type) bool { return u.IsParam() && u.Param() == tp }) &&
		b.Has(func(u types.Type) bool { return u.IsParam() && u.Param() != tp && slices.Contains(tps, u.Param()) })
}
