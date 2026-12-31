package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// emptyInter is a type argument a call infers that is an intersection
// that is or may be empty.
type emptyInter struct {
	tp       *types.TypeParamSym
	comps    []types.Type // the intersection's components
	possible bool         // only may be empty: a final class and an interface it doesn't implement
}

// noteEmptyIntersection records call x, once its system s is solved, if
// one of the type parameters tps it infers, through sub, is an
// intersection of types no value can be (see emptyIntersection), or may
// not be (see mayBeEmptyIntersection), as K2's
// checkInferredEmptyIntersection finds it when it fixes the variable:
// an intersection kc infers, or one of a variable's upper constraints and
// its declared bounds. The last check of x decides.
func (c *Checker) noteEmptyIntersection(x *syntax.Call, tps []*types.TypeParamSym, sub types.Subst, s *system) {
	for _, tp := range tps {
		t := s.final(sub.Apply(types.ParamType(tp)))
		tv := s.varOf(sub[tp].T)
		if tv != nil {
			if e := c.interLowEmpty(tp, tv); e != nil {
				if c.emptyInters == nil {
					c.emptyInters = map[*syntax.Call]emptyInter{}
				}
				c.emptyInters[x] = *e
				return
			}
		}
		if t.K == types.Invalid || tv == nil {
			continue
		}
		low := s.lowerIntersection(tv, t)
		if !ownUpper(tv) && low.K == types.Invalid {
			// Without a constraint of its own, a variable is a captured
			// star in K2, not the intersection of its bounds.
			continue
		}
		comps := []types.Type{t}
		if low.K != types.Invalid {
			comps = low.Param().Bounds
		} else if t.IsIntersection() {
			comps = t.Param().Bounds
		}
		if s.onlyUpper(tv) {
			// Fixed from its upper constraints alone, a variable is the
			// intersection of them with its declared bounds, as in K2:
			// those kc's fixing couldn't intersect its value with, which
			// it isn't below, are listed too.
			var bounds []types.Type
			for _, b := range tp.Bounds {
				if b = s.final(sub.Apply(b)); b.K != types.Invalid && !b.HasVars() && !c.subtype(t, b) && !slices.Contains(comps, b) {
					bounds = append(bounds, b)
				}
			}
			comps = append(bounds, comps...) // as kotlinc lists them
		}
		if len(comps) < 2 {
			continue
		}
		var e *emptyInter
		for i, a := range comps {
			for _, b := range comps[i+1:] {
				if a.HasVars() || b.HasVars() || a.K == types.Invalid || b.K == types.Invalid {
					continue
				}
				switch {
				case c.emptyIntersection(a, b):
					e = &emptyInter{tp: tp, comps: comps}
				case e == nil && c.mayBeEmptyIntersection(a, b):
					e = &emptyInter{tp: tp, comps: comps, possible: true}
				}
			}
		}
		if e != nil {
			if c.emptyInters == nil {
				c.emptyInters = map[*syntax.Call]emptyInter{}
			}
			c.emptyInters[x] = *e
			return
		}
	}
	delete(c.emptyInters, x)
}

// noteUnitIntersection records call x, the last of a lambda that a bare
// return@label leaves too, whose type parameter tp K2 infers as the
// intersection of Unit and its declared bound, which kc infers as
// bound alone (see bareTail): as noteEmptyIntersection, if no value can
// be both, or may not be.
func (c *Checker) noteUnitIntersection(x *syntax.Call, tp *types.TypeParamSym, bound types.Type) {
	if bound.K == types.Invalid || bound.K == types.Nothing || bound.HasVars() {
		return
	}
	comps := []types.Type{bound, types.UnitType}
	// Unit is a final object that implements no interface: a class
	// bound can't be it, an interface one may not be.
	var e *emptyInter
	for _, b := range c.boundClasses(bound, nil, 0) {
		if !b.Interface {
			e = &emptyInter{tp: tp, comps: comps}
			break
		}
		if e == nil {
			e = &emptyInter{tp: tp, comps: comps, possible: true}
		}
	}
	if e == nil {
		return
	}
	if c.unitInters == nil {
		c.unitInters = map[*syntax.Call]emptyInter{}
	}
	c.unitInters[x] = *e
}

// emptyIntersectionWarningAt warns at p of call x if
// noteEmptyIntersection recorded it: INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING, an
// error in a later language version, or, if the intersection only may
// be empty, INFERRED_TYPE_VARIABLE_INTO_POSSIBLE_EMPTY_INTERSECTION.
func (c *Checker) emptyIntersectionWarningAt(x *syntax.Call, p syntax.Pos) {
	e, ok := c.emptyInters[x]
	if !ok {
		// The call's own system finds no empty intersection: the one
		// a bare return adds Unit to (see noteUnitIntersection).
		if e, ok = c.unitInters[x]; !ok {
			return
		}
	}
	if c.failedCallAt(p) || c.failedCallAt(x.P) || c.failedCallAt(syntax.StartPos(x)) {
		// A call reported as a mismatch, or whose other type arguments
		// aren't inferred: K2's candidate failed, and its variables
		// aren't fixed as the warning says.
		return
	}
	var names []string
	for _, t := range e.comps {
		names = append(names, t.Flex().String())
	}
	if e.possible {
		c.warnf(p, "INFERRED_TYPE_VARIABLE_INTO_POSSIBLE_EMPTY_INTERSECTION", "type argument for type parameter '%s' has possible incompatible upper bounds: %s (final class and interface)", e.tp.Name, strings.Join(names, ", "))
		return
	}
	c.warnf(p, "INFERRED_TYPE_VARIABLE_INTO_EMPTY_INTERSECTION_WARNING", "type argument for type parameter '%s' cannot be inferred because it has incompatible upper bounds: %s (multiple incompatible classes). This will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-51221", e.tp.Name, strings.Join(names, ", "))
}

// failedCallAt reports whether an error at p says that a call there
// failed: not one that K2 reports beside the warning, of the reified
// intersection the call infers or of a class missing from the class
// path.
func (c *Checker) failedCallAt(p syntax.Pos) bool {
	for _, e := range c.errs {
		if e.Pos == p && !strings.HasPrefix(e.Msg, "type argument for reified type parameter ") &&
			!strings.HasPrefix(e.Msg, "cannot access class ") && !strings.HasPrefix(e.Msg, "cannot read class ") {
			return true
		}
	}
	return false
}

// varOf returns the variable of system s that t is, or nil.
func (s *system) varOf(t types.Type) *tvar {
	if t.K != types.TypeVar {
		return nil
	}
	return s.byVar[t.Param()]
}

// onlyUpper reports whether variable tv of solved system s had only upper
// constraints: no lower one but Nothing, no integer literal, and it
// stands for no captured projection.
func (s *system) onlyUpper(tv *tvar) bool {
	if tv.star || tv.proj || tv.synth || len(tv.lits) > 0 || len(tv.upper) == 0 {
		return false
	}
	for _, l := range tv.lower {
		if s.final(l).K != types.Nothing {
			return false
		}
	}
	return true
}

// ownUpper reports whether variable tv has an upper constraint that
// isn't a declared bound, its own or another variable's.
func ownUpper(tv *tvar) bool {
	for _, u := range tv.upper {
		if !slices.Contains(tv.declUp, u) && !slices.Contains(tv.boundUp, u) {
			return true
		}
	}
	return false
}

// delegateAt returns the position kotlinc reports call x at if it is a
// delegated property's operator call, x$delegate.getValue(this, ref),
// which isn't written: its delegate's, as the start of the delegate of
// its provideDelegate call; p otherwise.
func delegateAt(x *syntax.Call, p syntax.Pos) syntax.Pos {
	m, ok := x.Fun.(*syntax.Member)
	if !ok || !x.Operator {
		return p
	}
	if m.Name == "provideDelegate" {
		if ch, ok := m.X.(*syntax.Checked); ok {
			return syntax.StartPos(ch.X)
		}
		return syntax.StartPos(m.X)
	}
	var v *types.VarSym
	switch f := m.X.(type) {
	case *syntax.Ident:
		v = f.Sym
	case *syntax.Member:
		v = f.Prop
	}
	if v == nil {
		return p
	}
	if d, ok := v.Decl.(*syntax.PropDecl); ok && d.DelegateOf != nil && d.Init != nil {
		return syntax.StartPos(d.Init)
	}
	return p
}

// noteInterArgs records, for a variable that is a type argument of b,
// the intersection of the arguments that sups, the instances of b's class
// of an intersection's components, have in its place, as K2's type
// checker takes them when all of the class's parameters are out
// (AbstractTypeChecker.isSubtypeOfForSingleClassifierType), before it
// forks over the components: Int & Double of T for IntRange &
// List<Double> <: Iterable<T>.
func (s *system) noteInterArgs(sups []types.Type, b types.Type) {
	if b.A == nil {
		return
	}
	for _, tp := range b.C.TypeParams {
		if tp.Var != types.Out {
			return
		}
	}
	for i, ba := range b.A.List {
		if ba.V != types.Inv {
			continue
		}
		tv := s.varOf(ba.T)
		if tv == nil {
			continue
		}
		var comps []types.Type
		for _, sup := range sups {
			if sup.A == nil || i >= sup.A.Len() || sup.A.Get(i).V != types.Inv {
				comps = nil
				break
			}
			if t := sup.A.Get(i).T; !slices.Contains(comps, t) {
				comps = append(comps, t)
			}
		}
		if len(comps) > 1 {
			tv.interLow = append(tv.interLow, comps)
		}
	}
}

// interLowEmpty returns what is empty of the intersections that variable
// tv was constrained from below by (see noteInterArgs), or nil.
func (c *Checker) interLowEmpty(tp *types.TypeParamSym, tv *tvar) *emptyInter {
	var e *emptyInter
	for _, comps := range tv.interLow {
		for i, a := range comps {
			for _, b := range comps[i+1:] {
				if a.HasVars() || b.HasVars() || a.K == types.Invalid || b.K == types.Invalid {
					continue
				}
				switch {
				case c.emptyIntersection(a, b):
					return &emptyInter{tp: tp, comps: sortedTypes(comps)}
				case e == nil && c.mayBeEmptyIntersection(a, b):
					e = &emptyInter{tp: tp, comps: sortedTypes(comps), possible: true}
				}
			}
		}
	}
	return e
}

// sortedTypes returns ts in the order of their names, as kotlinc lists the
// components of an intersection it makes.
func sortedTypes(ts []types.Type) []types.Type {
	ts = slices.Clone(ts)
	slices.SortFunc(ts, func(a, b types.Type) int { return strings.Compare(a.String(), b.String()) })
	return ts
}

// statementInters returns what records, once pending, the generic calls
// that are branches of an if or a when whose value isn't used, are
// complete, the calls of them that K2 infers into an empty intersection:
// its synthetic call's variable is fixed first, to the other branches'
// type, of which a call's variable that nothing else constrains is then
// a subtype, besides its declared bounds: T of fun <T : JsonNode> set()
// in when (v) { null -> node.set() else -> Unit } is JsonNode & Unit.
// kc infers such a call on its own instead (see unusedJoin), the Unit of
// the other branches left out. bodies are the branches; an if without an
// else has a nil one, and no synthetic call.
func (c *Checker) statementInters(pending []pendingBranch, bodies ...*syntax.Block) func() {
	type cand struct {
		x     *syntax.Call
		tv    *tvar
		s     *system
		bound []types.Type
	}
	var cands []cand
	for _, p := range pending {
		if p.sys == nil || !p.unused || len(p.sys.lambdas) > 0 || len(p.body.Stmts) == 0 {
			continue
		}
		es, ok := p.body.Stmts[len(p.body.Stmts)-1].(*syntax.ExprStmt)
		if !ok {
			continue
		}
		x, ok := es.X.(*syntax.Call)
		tv := p.sys.varOf(p.t.Flex())
		if !ok || tv == nil || tv.star || tv.proj || tv.synth || len(tv.lower) > 0 || len(tv.lits) > 0 || ownUpper(tv) {
			continue
		}
		var bound []types.Type
		for _, b := range append(slices.Clip(tv.declUp), tv.v.Bounds...) {
			if b = p.sys.apply(b); !slices.Contains(bound, b) && !b.HasVars() && b.K != types.Invalid && !(b.K == types.Any && b.N) {
				bound = append(bound, b)
			}
		}
		if len(bound) > 0 {
			cands = append(cands, cand{x, tv, p.sys, bound})
		}
	}
	if len(cands) == 0 {
		return func() {}
	}
	other := types.NothingType
	for _, b := range bodies {
		if b == nil {
			return func() {}
		}
		if slices.ContainsFunc(pending, func(p pendingBranch) bool { return p.body == b }) {
			continue
		}
		switch t := b.T; {
		case t.K == types.Invalid || t.HasVars():
			return func() {}
		case t.K == types.Nothing:
		case other.K == types.Nothing:
			other = t
		default:
			j, ok := c.join(other, t)
			if !ok {
				return func() {}
			}
			other = j
		}
	}
	if other.K == types.Nothing || other.K == types.Null {
		return func() {}
	}
	return func() {
		for _, cd := range cands {
			comps := append(slices.Clip(cd.bound), other)
			var e *emptyInter
			for _, b := range cd.bound {
				switch {
				case c.emptyIntersection(b, other):
					e = &emptyInter{tp: cd.tv.v, comps: comps}
				case e == nil && c.mayBeEmptyIntersection(b, other):
					e = &emptyInter{tp: cd.tv.v, comps: comps, possible: true}
				}
				if e != nil && !e.possible {
					break
				}
			}
			if e == nil {
				continue
			}
			if c.emptyInters == nil {
				c.emptyInters = map[*syntax.Call]emptyInter{}
			}
			c.emptyInters[cd.x] = *e
		}
	}
}

// lowerIntersection returns the intersection that variable tv of solved
// system s, of value t, is fixed to from below, as K2 fixes it to the
// common supertype of its lower constraints: an intersection one is the
// only one, as T of flexible(x) for an x smart cast to Inv<Unit> &
// String, or t, an intersection of supertypes of several, as A & B of
// select(c, d) for classes C : A, B and D : A, B. Otherwise it is the
// invalid type.
func (s *system) lowerIntersection(tv *tvar, t types.Type) types.Type {
	var lows []types.Type
	for _, l := range tv.lower {
		if l = s.final(l); l.K != types.Nothing {
			lows = append(lows, l)
		}
	}
	switch {
	case len(lows) == 0 || len(tv.lits) > 0:
		return types.InvalidType
	case len(lows) == 1 && lows[0].NonNull().IsIntersection():
		return lows[0].NonNull()
	case t.NonNull().IsIntersection():
		return t.NonNull()
	}
	return types.InvalidType
}

// lambdaBranchInters moves the warnings of the branches of when x that
// are calls with lambdas, which K2 completes together with the when, onto
// the first of them, keeping the last one's: K2 reports the variables
// those calls infer at the first one, a later report replacing an earlier
// one.
func (c *Checker) lambdaBranchInters(x *syntax.When) {
	var first *syntax.Call
	var last *emptyInter
	for _, b := range x.Branches {
		if b.Body == nil || len(b.Body.Stmts) == 0 {
			continue
		}
		es, ok := b.Body.Stmts[len(b.Body.Stmts)-1].(*syntax.ExprStmt)
		if !ok {
			continue
		}
		call, ok := es.X.(*syntax.Call)
		if !ok || !slices.ContainsFunc(call.Args, func(a syntax.Expr) bool { _, ok := a.(*syntax.Lambda); return ok }) {
			continue
		}
		if first == nil {
			first = call
		}
		if e, ok := c.emptyInters[call]; ok {
			last = &e
			delete(c.emptyInters, call)
		}
	}
	if last != nil {
		c.emptyInters[first] = *last
	}
}
