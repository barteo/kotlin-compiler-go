package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The warnings of warn_java.go of the arguments of a call passed for a
// parameter of a type parameter's type, T, where T stands for a type
// null isn't of: as K2 judges an argument against its parameter's type
// with the call's type arguments, a value nullable by Java annotations
// kotlinc only warns by is reported where T is fixed to a Kotlin type
// that isn't nullable, String of l.add(j.nullable()) for an l of type
// MutableList<String>, or of maxOf(j.nullable(), "a").

// inferred is what a call without explicit type arguments infers for
// its type parameters, sub, with the type expected of its value, want.
type inferred struct {
	sub  types.Subst
	want types.Type
}

// paramOfTypeParam reports whether a parameter of f, or the elements of
// a vararg one, has the type of one of tparams, the type parameters a
// call of f infers, or a generic class type that has them: T of
// maxOf(a: T), and Pair<K, V> of mapOf(vararg pairs: Pair<K, V>).
func paramOfTypeParam(f *types.FunSym, tparams []*types.TypeParamSym) bool {
	for _, p := range f.Params {
		t := p.Type
		if p.Vararg && t.K == types.Class && t.A != nil && t.A.Len() == 1 {
			t = t.A.List[0].T
		}
		switch {
		case t.IsParam():
			if !t.N && slices.Contains(tparams, t.Param()) {
				return true
			}
		case t.K == types.Class && t.A != nil && !t.IsFunc():
			if slices.ContainsFunc(tparams, func(tp *types.TypeParamSym) bool { return mentionsParam(t, tp) }) {
				return true
			}
		}
	}
	return false
}

// noteArgCalls records the calls that are the arguments of call x, whose
// type expected by x's parameter, kotlinc doesn't fix their type
// parameters to (see fixedNonFlex), before the walk reaches them.
func (c *Checker) noteArgCalls(x *syntax.Call) {
	for _, a := range x.Args {
		if y, ok := unchecked(a).(*syntax.Call); ok {
			if c.argCalls == nil {
				c.argCalls = map[*syntax.Call]bool{}
			}
			c.argCalls[y] = true
		}
	}
}

// inferredArgWarnings warns of the arguments of call x of f, without
// explicit type arguments, passed for a parameter of type T, a type
// parameter the call infers, if they may be null by Java annotations
// where K2 fixes T to a Kotlin type that isn't nullable (fixedNonFlex).
// Not where T has the type, for warnings, of its only value (warnSubstOf),
// which the call's result then has, unless the expected type fixes it:
// one(j.nullable()) is judged as a value of its own, but not
// Inv(j.nullable()) where an Inv<String> is expected. An argument for a
// parameter of a generic type that has T, Pair<K, V> of mapOf's, is
// judged as a whole against it, with the types K2 fixes its type
// parameters to (typeArgsMismatchWarning): j.nullable() to "a", a
// Pair<String?, String> for warnings, where a Map<String, String> is
// expected.
func (c *Checker) inferredArgWarnings(x *syntax.Call, f *types.FunSym) {
	in, ok := c.inferredArgs[x]
	if !ok {
		return
	}
	var attr types.Subst
	looked := false
	fixed := func(tp *types.TypeParamSym) (types.Type, bool) {
		if !looked {
			attr, looked = c.warnSubstOf(x, f, true), true
		}
		_, hasAttr := attr[tp]
		u, exact, ok := c.fixedNonFlex(x, f, tp, in)
		return u, ok && (exact || !hasAttr)
	}
	for k, a := range x.Args {
		l, isLambda := unchecked(a).(*syntax.Lambda)
		if _, spread := unchecked(a).(*syntax.Spread); spread || isLambda && l.Ref == nil {
			continue
		}
		p := callParamOrVararg(x, f, k)
		if p == nil {
			continue
		}
		if isLambda {
			if !p.Vararg {
				c.inferredRefWarning(x, f, l, p.Type, in, fixed)
			}
			continue
		}
		pt := p.Type
		if p.Vararg {
			if pt.K != types.Class || !pt.C.Array || pt.A == nil || pt.A.Len() != 1 {
				continue
			}
			pt = pt.A.List[0].T
		}
		switch {
		case pt.IsParam():
			tp := pt.Param()
			if _, ok := in.sub[tp]; !ok || p.Vararg || pt.N || pt.P || !c.nullableForWarning(a) {
				continue
			}
			if u, ok := fixed(tp); ok {
				c.typeMismatchWarningIn(a, types.WarnNone, true, u, a)
			}
		case pt.K == types.Class && pt.A != nil && pt.HasParams():
			if c.warnTypeOfExpr(a) == nil {
				continue
			}
			s := types.Subst{}
			for tp, arg := range in.sub {
				if !mentionsParam(pt, tp) {
					continue
				}
				if u, ok := fixed(tp); ok {
					s[tp] = types.Arg{T: u}
				} else {
					s[tp] = arg
				}
			}
			if t := s.Apply(pt); !t.HasParams() {
				c.typeArgsMismatchWarning(a, t, a)
			}
		}
	}
}

// inferredRefWarning warns of callable reference l, passed for a
// parameter of type pt of call x of f, as refNullWarning does, against
// the function type K2 checks it against: pt with the types K2 fixes the
// call's type parameters to (fixed). A reference that is T's only value,
// id(J::nullable), fixes T to its own function type in kc, and to the
// call's expected function type in K2, where T is in an out position of
// the result (fixedNonFlex), which is then the type judged.
func (c *Checker) inferredRefWarning(x *syntax.Call, f *types.FunSym, l *syntax.Lambda, pt types.Type, in inferred, fixed func(*types.TypeParamSym) (types.Type, bool)) {
	if pt.IsParam() {
		tp := pt.Param()
		t := in.sub[tp].T
		if pt.N || pt.P || !t.IsFunc() || in.want.K == types.Invalid {
			return
		}
		ret := f.Ret
		if f.Name == "<init>" && f.Owner != nil {
			ret = ownType(f.Owner)
		}
		var ft types.Type
		c.expectedBounds(tp, ret, in.want, false, !c.argCalls[x], func(v types.Type, eq bool) {
			if ft.K == types.Invalid && v.IsFunc() && v.C == t.C && !v.N && !v.HasVars() && !v.Has(func(u types.Type) bool { return u.P }) {
				ft = v
			}
		})
		// K2 reports the call, whose value has T's type.
		c.refNullWarning(l, ft, syntax.StartPos(x))
		return
	}
	if !pt.HasParams() || !pt.IsFunc() && !samInterface(pt.NonNull()) {
		return
	}
	s := types.Subst{}
	for tp := range in.sub {
		if !mentionsParam(pt, tp) {
			continue
		}
		u, ok := fixed(tp)
		if !ok {
			return
		}
		s[tp] = types.Arg{T: u}
	}
	ft := s.Apply(pt)
	if !ft.IsFunc() {
		// Converted to a fun interface, Supplier<T> of Supplier(J::f):
		// judged against its method's function type.
		_, ft = c.samTarget(ft.NonNull())
	}
	c.refNullWarning(l, ft, syntax.Pos{})
}

// fixedNonFlex returns the Kotlin type, not a platform one, that K2 fixes
// type parameter tp of call x of f to, where kc infers it as a platform
// type, String!, of a Java value: as K2 intersects the common supertype
// of a variable's lower bounds with its upper bounds of the same type, a
// type null isn't of that is that platform type's Kotlin type fixes it.
// Such a bound is the call's expected type where tp is in an invariant
// position of its result's type (Inv<String> of Inv(j.nullable())), or,
// where the call isn't another call's argument, in an out one
// (val s: String = two(j.nullable(), "a")); or the argument of a bound
// of tp's own that takes it in, Comparable<T>, that another value of tp
// has (String of maxOf(j.nullable(), "a")).
func (c *Checker) fixedNonFlex(x *syntax.Call, f *types.FunSym, tp *types.TypeParamSym, in inferred) (u types.Type, exact, ok bool) {
	t := in.sub[tp].T
	if t.K == types.Invalid || t.HasVars() || hasInvalid(t, 0) {
		return types.Type{}, false, false
	}
	if !t.P {
		return t, false, kotlinNonNull(t)
	}
	tf := t.Flex()
	fits := func(u types.Type) bool {
		return !u.P && kotlinNonNull(u) && !u.HasVars() && !hasInvalid(u, 0) && !u.Has(func(v types.Type) bool { return v.P }) &&
			c.subtype(u, tf) && c.subtype(tf, u)
	}
	upper := func(v types.Type, eq bool) {
		if (!ok || eq && !exact) && fits(v) {
			u, exact, ok = v, eq, true
		}
	}
	ret := f.Ret
	if f.Name == "<init>" && f.Owner != nil {
		ret = ownType(f.Owner)
	}
	if want := in.want; want.K != types.Invalid {
		c.expectedBounds(tp, ret, want, false, !c.argCalls[x], upper)
	}
	if m, isMember := x.Fun.(*syntax.Member); isMember && f.Ext && !m.Safe && m.X != nil && f.Recv.K == types.Class && f.Recv.A != nil {
		// K and V of m.set(k, v), an extension on MutableMap<K, V>, which
		// the receiver's type's invariant arguments fix.
		rt := unchecked(m.X).Type()
		if sup, found := c.asSuper(rt.NonNull(), f.Recv.C); found && !rt.P && sup.A != nil && sup.A.Len() == f.Recv.A.Len() {
			for i, a := range f.Recv.A.List {
				v := a.V
				if v == types.Inv && i < len(f.Recv.C.TypeParams) {
					v = f.Recv.C.TypeParams[i].Var
				}
				if b := sup.A.List[i]; v == types.Inv && b.V == types.Inv && !b.Raw && a.T.IsParam() && a.T.Param() == tp && !a.T.N {
					upper(b.T, true)
				}
			}
		}
	}
	for _, b := range tp.Bounds {
		if b.K != types.Class || b.A == nil {
			continue
		}
		for i, ba := range b.A.List {
			v := ba.V
			if v == types.Inv && i < len(b.C.TypeParams) {
				v = b.C.TypeParams[i].Var
			}
			if v != types.In || !ba.T.IsParam() || ba.T.Param() != tp || ba.T.N {
				continue
			}
			for _, s := range c.valuesOf(x, f, tp) {
				if s.P || s.K == types.Invalid || s.IsParam() {
					continue
				}
				if sup, found := c.asSuper(s.NonNull(), b.C); found && sup.A != nil && i < sup.A.Len() && sup.A.List[i].V != types.Star {
					upper(sup.A.List[i].T, false)
				}
			}
		}
	}
	return u, exact, ok
}

// expectedBounds calls upper with the types of want, a call's expected
// type, in the places of type parameter tp in t, the call's result type:
// those in invariant positions, which fix it (eq), and, if out, those in
// out positions, which bound it from above.
func (c *Checker) expectedBounds(tp *types.TypeParamSym, t, want types.Type, inv, out bool, upper func(types.Type, bool)) {
	switch {
	case t.IsParam():
		if t.Param() == tp && !t.N && (inv || out) {
			upper(want, inv)
		}
	case t.K == types.Class && t.A != nil && want.K == types.Class && want.A != nil:
		sup, ok := c.asSuper(t, want.C)
		if !ok || sup.A == nil || sup.A.Len() != want.A.Len() {
			return
		}
		for i, a := range sup.A.List {
			w := want.A.List[i]
			if w.V == types.Star || w.Raw || a.V == types.Star {
				continue
			}
			v := w.V
			if v == types.Inv && i < len(want.C.TypeParams) {
				v = want.C.TypeParams[i].Var
			}
			if a.V != types.Inv {
				v = a.V
			}
			switch v {
			case types.Inv:
				c.expectedBounds(tp, a.T, w.T, true, out, upper)
			case types.Out:
				c.expectedBounds(tp, a.T, w.T, false, out && !inv, upper)
			}
		}
	}
}

// valuesOf returns the types of the values that call x of f passes for
// its parameters, or its receiver, of type tp: a and b of maxOf(a, b).
func (c *Checker) valuesOf(x *syntax.Call, f *types.FunSym, tp *types.TypeParamSym) []types.Type {
	var ts []types.Type
	if m, ok := x.Fun.(*syntax.Member); ok && f.Ext && f.Recv.IsParam() && f.Recv.Param() == tp && !m.Safe && m.X != nil {
		ts = append(ts, unchecked(m.X).Type())
	}
	for k, a := range x.Args {
		p := callParam(x, f, k)
		if p == nil || !p.Type.IsParam() || p.Type.Param() != tp {
			continue
		}
		if _, ok := unchecked(a).(*syntax.Lambda); ok {
			continue
		}
		ts = append(ts, unchecked(a).Type())
	}
	return ts
}

// typeArgsMismatchWarning warns of value x, passed or assigned where
// Kotlin type t is expected, at the start of at, if its type for
// warnings (warnTypeOfExpr) isn't of t, though its type is: a type
// argument that Java annotations kotlinc only warns by make nullable,
// Pair<String?, Int> of Pair(j.nullable(), 1) where a Pair<String, Int>
// is expected. Only in an out position: an invariant one, as of
// mutableListOf(j.nullable()) where a MutableList<String> is expected,
// fixes the call's type argument to the expected one, whose arguments
// are then judged (inferredArgWarnings). It reports whether it did.
func (c *Checker) typeArgsMismatchWarning(x syntax.Expr, t types.Type, at syntax.Expr) bool {
	if t.K != types.Class || t.A == nil || t.P || t.HasVars() || hasInvalid(t, 0) {
		return false
	}
	wt := c.warnTypeOfExpr(x)
	if wt == nil || wt.K != types.Class || wt.A == nil {
		return false
	}
	xt := unchecked(x).Type()
	if xt.K == types.Invalid || !c.subtype(xt, t) || !c.outArgsMismatch(*wt, t) {
		return false
	}
	c.warnf(syntax.StartPos(unchecked(at)), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred type is '%s', but '%s' was expected.", *wt, t)
	return true
}

// outArgsMismatch reports whether wt, a type for warnings, has a type
// argument in an out position of t's class, as t's own or its class's
// declared variance makes it, that isn't of t's argument there.
func (c *Checker) outArgsMismatch(wt, t types.Type) bool {
	sup, ok := c.asSuper(wt.NonNull(), t.C)
	if !ok || sup.A == nil || sup.A.Len() != t.A.Len() {
		return false
	}
	for i, a := range t.A.List {
		v := a.V
		if v == types.Inv && i < len(t.C.TypeParams) {
			v = t.C.TypeParams[i].Var
		}
		b := sup.A.List[i]
		if v != types.Out || a.Raw || b.Raw || b.V == types.Star {
			continue
		}
		if !c.subtype(b.T, a.T) {
			return true
		}
	}
	return false
}

// classParamOf reports whether parameter p of member f has the type of a
// type parameter of a class, T, which a call's receiver's type gives:
// String of l.add(x) for an l of type MutableList<String>.
func classParamOf(f *types.FunSym, p *types.VarSym) bool {
	if f.Ext || f.Static || f.Owner == nil || !p.Type.IsParam() || p.Type.N || p.Type.P {
		return false
	}
	_, ok := p.Type.Param().Owner.(*types.ClassSym)
	return ok
}

// memberPropType returns the type of the property m reads, with the
// type arguments of its receiver's type for its class's type
// parameters: String of b.t for a b of type Box<String>, whose t is a T.
func (c *Checker) memberPropType(m *syntax.Member) types.Type {
	t := m.Prop.Type
	if !t.IsParam() || t.N || m.Safe || m.X == nil || m.Static != nil {
		return t
	}
	cls, ok := t.Param().Owner.(*types.ClassSym)
	rt := unchecked(m.X).Type()
	if !ok || rt.P || rt.K != types.Class {
		return t
	}
	sup, found := c.asSuper(rt.NonNull(), cls)
	if !found || sup.A == nil || t.Param().Index >= sup.A.Len() {
		return t
	}
	if a := sup.A.List[t.Param().Index]; a.V == types.Inv && !a.Raw && !a.T.HasVars() && !hasInvalid(a.T, 0) {
		return a.T
	}
	return t
}

// inferredBoundWarnings warns of the type parameters of call x of f,
// without explicit type arguments, that the call infers with a type, for
// warnings, of a value nullable by Java annotations (warnSubstOf), where
// their bound that names them doesn't take null: T of
// listOf(j.nullable()).sorted(), bounded by Comparable<T>. K2 judges the
// bounds of the type arguments it infers, at the callee's name, as
// UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS, not those that don't
// name them, T : Any.
func (c *Checker) inferredBoundWarnings(x *syntax.Call, f *types.FunSym) {
	if !slices.ContainsFunc(f.TypeParams, func(tp *types.TypeParamSym) bool {
		return slices.ContainsFunc(tp.Bounds, func(b types.Type) bool { return mentionsParam(b, tp) })
	}) {
		return
	}
	s := c.warnSubstOf(x, f, true)
	for _, tp := range f.TypeParams {
		a, ok := s[tp]
		if !ok || !a.T.N || a.T.P || a.T.K == types.Invalid {
			continue
		}
		for _, b := range tp.Bounds {
			if b.N || b.P || !mentionsParam(b, tp) {
				continue
			}
			p := x.Fun.Pos()
			if m, ok := x.Fun.(*syntax.Member); ok {
				p = m.P
			}
			inferred := a.T.Platform()
			c.warnf(p, "UPPER_BOUND_VIOLATED_BASED_ON_JAVA_ANNOTATIONS",
				"type argument is not within its bounds: type parameter '%s (of %s)' must be subtype of '%s', but actual: '%s'.",
				tp.Name, funDeclName(f), types.Subst{tp: types.Arg{T: inferred}}.Apply(b), inferred)
			break
		}
	}
}

// funDeclName renders function f as kotlinc's diagnostics name the
// declaration of its type parameters: fun <T : Comparable<T>>
// Iterable<T>.sorted.
func funDeclName(f *types.FunSym) string {
	s := "fun " + typeParamList(f.TypeParams) + " "
	if f.Ext {
		s += f.Recv.String() + "."
	}
	return s + f.Name
}
