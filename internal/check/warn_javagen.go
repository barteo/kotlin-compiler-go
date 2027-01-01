package check

import (
	"maps"
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The warnings of warn_java.go where the nullability, for warnings, of a
// Java value, or of its type arguments, reaches the values of generic
// calls that take it in, as kotlinc's enhanced type for warnings does
// through inference: the element first() returns of a List<@Nullable
// String> that jSpecify's annotations at warn level make, the parameter
// of the lambda forEach passes it to, the variable of a for loop over it,
// and the results of id(j.nullable()), listOf(j.nullable()) and
// run { j.nullable() }.

// warnSubst returns the substitution, for warnings, of the type
// parameters of f's receiver type by rt, the type for warnings of the
// receiver f is called on: of its class's, for a member, and of f's own
// that its extension receiver's type has as arguments, or is, for an
// extension: T of let's T, and C and the T of its bound Iterable<T> of
// onEach's C. Nil if there is none.
func (c *Checker) warnSubst(f *types.FunSym, rt types.Type) types.Subst {
	if rt.K != types.Class || hasInvalid(rt, 0) || rt.HasVars() || f.Static {
		return nil
	}
	if !f.Ext {
		if f.Owner == nil {
			return nil
		}
		return c.memberSubst(rt.NonNull(), f.Owner)
	}
	s := types.Subst{}
	r := f.Recv
	if r.IsParam() && !r.N && ownTypeParam(f, r.Param()) {
		s[r.Param()] = types.Arg{T: rt}
		if bs := r.Param().Bounds; len(bs) == 1 {
			c.bindWarnArgs(f, bs[0], rt, s)
		}
	} else {
		c.bindWarnArgs(f, r, rt, s)
	}
	if len(s) == 0 {
		return nil
	}
	return s
}

// bindWarnArgs adds to s the type arguments of rt, as a supertype of
// class type r's class, for the type parameters of f that are r's
// arguments.
func (c *Checker) bindWarnArgs(f *types.FunSym, r, rt types.Type, s types.Subst) {
	if r.K != types.Class || r.A == nil {
		return
	}
	sup, ok := c.asSuper(rt.NonNull(), r.C)
	if !ok || sup.A == nil || sup.A.Len() != r.A.Len() {
		return
	}
	for i, a := range r.A.List {
		b := sup.A.List[i]
		if !a.T.IsParam() || a.T.N || !ownTypeParam(f, a.T.Param()) || b.Raw || b.V == types.Star || b.T.HasVars() || hasInvalid(b.T, 0) {
			continue
		}
		if _, ok := s[a.T.Param()]; !ok {
			s[a.T.Param()] = b
		}
	}
}

// A warnSource is a type that a call's argument, or its receiver, gives
// one of its function's own type parameters, as K2 infers the parameter
// from the types of the values that flow into it.
type warnSource struct {
	t types.Type
	// info is set where t has the attribute of a type for warnings: the
	// type for warnings of the value, or one that is nullable for warnings.
	info bool
	// exact is set where the value fixes the type parameter, an
	// invariant argument of the receiver's type: K of a MutableMap<K, V>.
	exact bool
	// unknown is set where the value constrains the type parameter in a
	// way warnSources doesn't follow.
	unknown bool
}

// warnArgType returns the type of the value of e, with the attribute of
// its type for warnings: its type for warnings (warnTypeOfExpr), or its
// type nullable, not a platform type, if it is nullable for warnings. And
// whether it has one.
func (c *Checker) warnArgType(e syntax.Expr) (types.Type, bool) {
	if wt := c.warnTypeOfExpr(e); wt != nil {
		return *wt, true
	}
	t := unchecked(e).Type()
	if c.warnOfExpr(e) == types.WarnNullable {
		t = t.Nullable()
		t.P = false
		return t, true
	}
	return t, false
}

// warnSources adds to src the types that a value of type a, passed for a
// parameter or receiver of type p, gives the type parameters of f that p
// has where a value flows in, as a lower bound or fixing them: not those
// of an in position, as Comparator<in T>. Those of the receiver's type's
// invariant arguments, inv, fix them.
func (c *Checker) warnSources(f *types.FunSym, p, a types.Type, info, inv bool, src map[*types.TypeParamSym][]warnSource) {
	c.warnSourcesIn(f, p, a, info, inv, false, src)
}

// warnSourcesIn is warnSources of p, a type argument of the parameter's
// type if nested, where those of invariant ones, exact, fix them.
func (c *Checker) warnSourcesIn(f *types.FunSym, p, a types.Type, info, inv, nested bool, src map[*types.TypeParamSym][]warnSource) {
	switch {
	case p.IsParam():
		tp := p.Param()
		if !ownTypeParam(f, tp) {
			return
		}
		if p.N || a.HasVars() || hasInvalid(a, 0) || a.K == types.Invalid {
			src[tp] = append(src[tp], warnSource{unknown: true})
			return
		}
		src[tp] = append(src[tp], warnSource{t: a, info: info, exact: inv && nested})
	case p.K == types.Class && p.A != nil:
		sup, ok := c.asSuper(a.NonNull(), p.C)
		for i, pa := range p.A.List {
			v := pa.V
			if v == types.Inv && i < len(p.C.TypeParams) {
				v = p.C.TypeParams[i].Var
			}
			if v == types.In || v == types.Star {
				continue
			}
			if !ok || sup.A == nil || sup.A.Len() != p.A.Len() || sup.A.List[i].V == types.Star || sup.A.List[i].Raw {
				c.unknownSources(f, pa.T, src)
				continue
			}
			sa := sup.A.List[i]
			c.warnSourcesIn(f, pa.T, sa.T, info, inv && v == types.Inv && sa.V == types.Inv, true, src)
		}
	}
}

// unknownSources adds an unknown source to src for each type parameter of
// f that t has.
func (c *Checker) unknownSources(f *types.FunSym, t types.Type, src map[*types.TypeParamSym][]warnSource) {
	for _, tp := range f.TypeParams {
		if mentionsParam(t, tp) {
			src[tp] = append(src[tp], warnSource{unknown: true})
		}
	}
}

// warnSubstOf returns the substitution, for warnings, of the type
// parameters of call x of f: of its class's by the type for warnings of
// its receiver, for a member, and of f's own by the types that its
// receiver and arguments give them (warnSources). As K2 infers a type
// parameter with the attribute of a type for warnings, a type parameter
// gets the type of its only source, or that of a receiver that fixes it:
// T of l.first() and of listOf(x), not of listOf(x, "a"), nor of the
// getOrElse that its default lambda's result also gives. With lambdas,
// their results are sources too, which needs their parameters' types
// first: without, a type parameter that a lambda's result gives has
// none, as for the lambdas' parameters (noteLambdaWarnTypes). Nil if no
// type parameter gets a type with the attribute.
func (c *Checker) warnSubstOf(x *syntax.Call, f *types.FunSym, lambdas bool) types.Subst {
	f = c.warnFun(x, f)
	k := warnSubstKey{x, f, lambdas}
	if s, ok := c.warnSubsts[k]; ok {
		return s
	}
	if c.warnSubsts == nil {
		c.warnSubsts = map[warnSubstKey]types.Subst{}
	}
	c.warnSubsts[k] = nil // a call that asks for its own gets none
	s := c.warnSubstOfCall(x, f, lambdas)
	c.warnSubsts[k] = s
	return s
}

// A warnSubstKey is a call, of a function, that warnSubstOf works out
// the substitution of, with or without its lambdas' results.
type warnSubstKey struct {
	x       *syntax.Call
	f       *types.FunSym
	lambdas bool
}

func (c *Checker) warnSubstOfCall(x *syntax.Call, f *types.FunSym, lambdas bool) types.Subst {
	if len(x.TypeArgs) > 0 || x.Invoke || x.Value != nil || x.Ctor != nil && f.Name != "<init>" {
		return nil
	}
	s := types.Subst{}
	info := false
	var recv syntax.Expr
	switch m := x.Fun.(type) {
	case *syntax.Member:
		if m.Safe || m.X == nil || m.Static != nil {
			return nil
		}
		recv = m.X
	case *syntax.Ident:
		if f.Ext || f.Owner != nil && !f.Static && x.Ctor == nil {
			return nil
		}
	default:
		return nil
	}
	src := map[*types.TypeParamSym][]warnSource{}
	if recv != nil {
		rt, ri := c.warnArgType(recv)
		if !f.Ext {
			if f.Owner == nil || f.Static {
				return nil
			}
			if ri && rt.K == types.Class && !rt.HasVars() && !hasInvalid(rt, 0) {
				for tp, a := range c.memberSubst(rt.NonNull(), f.Owner) {
					s[tp] = a
					info = true
				}
			}
		} else {
			c.warnSources(f, f.Recv, rt, ri, true, src)
			if r := f.Recv; r.IsParam() && !r.N && ownTypeParam(f, r.Param()) {
				// T of onEach's C : Iterable<T>.
				for _, b := range r.Param().Bounds {
					c.warnSources(f, b, rt, ri, false, src)
				}
			}
		}
	}
	if lambdas {
		// Before the walk reaches x, whose receiver this is.
		c.noteLambdaWarns(x, f)
		c.noteLambdaWarnTypes(x, f)
	}
	for k, a := range x.Args {
		p := callParamOrVararg(x, f, k)
		if p == nil || !p.Type.HasParams() {
			continue
		}
		if sp, ok := a.(*syntax.Spread); ok {
			// *arr, an Array<out T> of its elements.
			if at, ai := c.warnArgType(sp.X); p.Vararg && ai {
				c.warnSources(f, p.Type, at, ai, false, src)
			} else {
				c.unknownSources(f, p.Type, src)
			}
			continue
		}
		if l, ok := unchecked(a).(*syntax.Lambda); ok {
			_, ret, isFunc := funcParts(p.Type)
			if !isFunc || !ret.HasParams() {
				continue
			}
			var last syntax.Expr
			switch {
			case l.Ref != nil:
				// A reference, whose function's result is the value:
				// run(J::nullable) as run { J.nullable() }.
				if lambdas && l.SAM == nil && !l.KFunAdapted && l.KProp == nil {
					last = refResult(l)
				}
			case lambdas && l.SAM == nil && (!l.Anon || l.AnonExpr) && !c.lambdaReturns(l):
				last = lastExpr(l.Body)
			}
			if last == nil {
				c.unknownSources(f, ret, src)
				continue
			}
			lt, li := c.warnArgType(last)
			c.warnSources(f, ret, lt, li, false, src)
			continue
		}
		if p.Type.IsFunc() {
			c.unknownSources(f, p.Type, src)
			continue
		}
		pt := p.Type
		if p.Vararg {
			// Each argument is an element of Array<out T>.
			if pt.K != types.Class || !pt.C.Array || pt.A == nil || pt.A.Len() != 1 {
				continue
			}
			pt = pt.A.List[0].T
		}
		at, ai := c.warnArgType(a)
		c.warnSources(f, pt, at, ai, false, src)
	}
	for tp, ss := range src {
		var pick *warnSource
		for i := range ss {
			if ss[i].exact && !ss[i].unknown {
				pick = &ss[i]
				break
			}
		}
		if pick == nil && len(ss) == 1 && !ss[0].unknown {
			pick = &ss[0]
		}
		if pick == nil && len(ss) > 1 && !slices.ContainsFunc(ss, func(s warnSource) bool {
			// Values that all have the same type for warnings, as two
			// j.nullable(), whose common supertype keeps it.
			return s.unknown || !s.info || !c.sameType(s.t, ss[0].t)
		}) {
			pick = &ss[0]
		}
		if pick != nil {
			s[tp] = types.Arg{T: pick.t}
			info = info || pick.info
		}
	}
	if !info {
		return nil
	}
	return s
}

// callParamOrVararg returns the parameter of f that argument k of call x
// is passed to, a vararg one too, or nil.
func callParamOrVararg(x *syntax.Call, f *types.FunSym, k int) *types.VarSym {
	if p := callParam(x, f, k); p != nil {
		return p
	}
	i := k
	if x.ArgMap != nil {
		if k >= len(x.ArgMap) {
			return nil
		}
		i = x.ArgMap[k]
	} else if n := len(f.Params); n > 0 && f.Params[n-1].Vararg && i >= n-1 {
		i = n - 1
	}
	if i < 0 || i >= len(f.Params) || !f.Params[i].Vararg {
		return nil
	}
	return f.Params[i]
}

// warnResultSubst returns warnSubstOf's substitution of call x of f, with
// its lambdas' results, and with f's own type parameters that it leaves
// in f's result type the type arguments of x's type in their place
// (bindResultArgs).
func (c *Checker) warnResultSubst(x *syntax.Call, f *types.FunSym) types.Subst {
	f = c.warnFun(x, f)
	s := c.warnSubstOf(x, f, true)
	if s == nil {
		return nil
	}
	s = maps.Clone(s)
	bindResultArgs(f, f.Ret, x.T, s)
	return s
}

// bindResultArgs adds to s, for the type parameters of f that t, a type
// in f's result type, has and s doesn't substitute, the types in their
// place in xt, the type in x's type in t's place.
func bindResultArgs(f *types.FunSym, t, xt types.Type, s types.Subst) {
	switch {
	case t.IsParam():
		tp := t.Param()
		if _, ok := s[tp]; ok || t.N || !ownTypeParam(f, tp) || xt.HasVars() || hasInvalid(xt, 0) {
			return
		}
		s[tp] = types.Arg{T: xt}
	case t.K == types.Class && xt.K == types.Class && t.C == xt.C && t.A != nil && xt.A != nil && t.A.Len() == xt.A.Len():
		for i, a := range t.A.List {
			if b := xt.A.List[i]; b.V != types.Star && !b.Raw {
				bindResultArgs(f, a.T, b.T, s)
			}
		}
	}
}

// warnApply returns t, a type of a declaration whose type parameters s
// substitutes, substituted, or nil if a type parameter is left.
func warnApply(s types.Subst, t types.Type) *types.Type {
	if len(s) == 0 || !t.HasParams() {
		return nil
	}
	u := s.Apply(t)
	if u.HasParams() || u.HasVars() || hasInvalid(u, 0) {
		return nil
	}
	return &u
}

// warnTypeOfGeneric returns the type, for warnings, of the result of call
// x of a generic member or extension, by the types its receiver and
// arguments give its type parameters (warnResultSubst): List<String?> of
// l.subList(0, 1) for an l whose type for warnings is a List<String?>.
// Nil if it has no such type of x's type's class.
func (c *Checker) warnTypeOfGeneric(x *syntax.Call) *types.Type {
	f := c.warnFun(x, x.Sym)
	t := warnApply(c.warnResultSubst(x, f), f.Ret)
	if t == nil || t.K != types.Class || x.T.K != types.Class || t.C != x.T.C {
		return nil
	}
	return t
}

// warnOfGenericRet returns the nullability, for warnings, of the result
// of call x of a generic function whose result is a type parameter's
// type, by the types its receiver and arguments give its type parameters
// (warnResultSubst): nullable for the first() of a List<String?>, and
// for run { j.nullable() }.
func (c *Checker) warnOfGenericRet(x *syntax.Call) types.WarnNull {
	f := x.Sym
	if f.Ret.K != types.TypeParam || f.Ret.N || !x.T.P {
		return types.WarnNone
	}
	if t := warnApply(c.warnResultSubst(x, f), f.Ret); t != nil && t.N && !t.P {
		return types.WarnNullable
	}
	return types.WarnNone
}

// lambdaReturns reports whether lambda l has a return to it, whose value
// also gives its result.
func (c *Checker) lambdaReturns(l *syntax.Lambda) bool {
	found := false
	syntax.Inspect(l.Body, func(n any) bool {
		if j, ok := n.(*syntax.Jump); ok && j.Kind == syntax.RETURN && j.Lambda == l {
			found = true
		}
		return !found
	})
	return found
}

// noteLambdaWarnTypes records the nullability and the types, for
// warnings, of the parameters of the lambdas that call x of f passes,
// where f's function type gives them its type parameters that x's
// receiver or other arguments give a type for warnings (warnSubstOf):
// it of l.forEach { } for an l whose type for warnings is a
// List<String?> is nullable, and e of m.forEach { e -> } a
// Map.Entry<String, String?> for a Map<String, String?>.
func (c *Checker) noteLambdaWarnTypes(x *syntax.Call, f *types.FunSym) {
	var s types.Subst
	looked := false
	for k, a := range x.Args {
		l, ok := unchecked(a).(*syntax.Lambda)
		if !ok || l.SAM != nil {
			continue
		}
		p := callParam(x, f, k)
		if p == nil || !p.Type.IsFunc() {
			continue
		}
		if !looked {
			s, looked = c.warnSubstOf(x, f, false), true
		}
		if len(s) == 0 {
			return
		}
		ft := p.Type
		args := ft.A.List
		first := ft.Contexts()
		var vs []*types.VarSym
		switch {
		case ft.E:
			vs = append(vs, l.Recv)
		case l.It != nil:
			vs = append(vs, l.It)
		default:
			for _, lp := range l.Params {
				if lp.Type != nil {
					vs = append(vs, nil)
					continue
				}
				vs = append(vs, lp.Sym)
			}
		}
		for i, v := range vs {
			if v == nil || first+i >= len(args)-1 || !v.Type.P && v.Type.K != types.Class {
				continue
			}
			t := warnApply(s, args[first+i].T)
			if t == nil {
				continue
			}
			c.noteWarnType(v, *t)
		}
	}
}

// noteWarnType records t as the type, for warnings, of variable v, whose
// type kc infers as a platform type or a class type of t's class: v's
// nullability for warnings is nullable if t is, and t is its type for
// reads of its members.
func (c *Checker) noteWarnType(v *types.VarSym, t types.Type) {
	if v.Type.P && t.N && !t.P {
		if c.warnVars == nil {
			c.warnVars = map[*types.VarSym]types.WarnNull{}
		}
		c.warnVars[v] = types.WarnNullable
	}
	if t.K == types.Class && v.Type.K == types.Class && t.C == v.Type.C && t.A != nil {
		if c.warnTypes == nil {
			c.warnTypes = map[*types.VarSym]types.Type{}
		}
		c.warnTypes[v] = t
	}
}

// noteLoopWarnType records the type, for warnings, of the variable of
// loop n over a value that has one: the type next() returns of the
// iterator() of the range's type for warnings, String? of a
// List<String?>, or the element of an array's.
func (c *Checker) noteLoopWarnType(n *syntax.For) {
	if n.Sym == nil || n.Range == nil {
		return
	}
	wt := c.warnTypeOfExpr(n.Range)
	if wt == nil || wt.K != types.Class {
		return
	}
	var elem *types.Type
	switch {
	case n.Iter != nil && n.Next != nil:
		it := warnApply(c.warnSubst(n.Iter, *wt), n.Iter.Ret)
		if it == nil {
			return
		}
		elem = warnApply(c.warnSubst(n.Next, *it), n.Next.Ret)
	case n.Iter == nil && wt.C.Array && wt.A != nil && wt.A.Len() == 1:
		elem = &wt.A.List[0].T
	}
	if elem != nil {
		c.noteWarnType(n.Sym, *elem)
	}
}

// warnTypeOfMember returns the type, for warnings, of read m of a member
// property of a generic class, by the type for warnings of its receiver:
// Collection<String?> of map.values for a Map<String, String?>, or nil.
func (c *Checker) warnTypeOfMember(m *syntax.Member) *types.Type {
	if m.Safe || m.X == nil || m.Static != nil {
		return nil
	}
	wt := c.warnTypeOfExpr(m.X)
	if wt == nil {
		return nil
	}
	var t *types.Type
	switch {
	case m.Getter != nil:
		t = warnApply(c.warnSubst(m.Getter, *wt), m.Getter.Ret)
	case m.Prop != nil && m.Prop.Owner != nil && m.Prop.Kind == types.Prop:
		t = warnApply(c.memberSubst(wt.NonNull(), m.Prop.Owner), m.Prop.Type)
	}
	return t
}

// delegateWarnType records the nullability, for warnings, of local
// delegated property n's value, by the type for warnings of its
// delegate: the T its getValue returns of a Lazy<String?> that lazy {
// j.nullable() } gives.
func (c *Checker) delegateWarnType(n *syntax.VarStmt) {
	if n.Sym == nil || n.Get == nil || n.Get.Sym == nil || n.Type != nil {
		return
	}
	wt := c.warnTypeOfExpr(n.Delegate)
	if wt == nil {
		wt = c.lambdaWarnType(n.Delegate)
	}
	if wt == nil {
		return
	}
	if t := warnApply(c.warnSubst(n.Get.Sym, *wt), n.Get.Sym.Ret); t != nil {
		c.noteWarnType(n.Sym, *t)
	}
}

// warnFun returns f, the function call x calls, as warnSubstOf sees it:
// a generic class's constructor as a function of the class's type
// parameters that returns the class's type, Pair<A, B> of Pair(a, b).
func (c *Checker) warnFun(x *syntax.Call, f *types.FunSym) *types.FunSym {
	if x.Ctor == nil || f.Name != "<init>" || f.Owner == nil || len(f.Owner.TypeParams) == 0 || slices.Contains(f.TypeParams, f.Owner.TypeParams[0]) {
		return f
	}
	if g, ok := c.ctorViews[f]; ok {
		return g
	}
	g := *f
	g.TypeParams = append(slices.Clip(f.Owner.TypeParams), f.TypeParams...)
	g.Ret = ownType(f.Owner)
	if c.ctorViews == nil {
		c.ctorViews = map[*types.FunSym]*types.FunSym{}
	}
	c.ctorViews[f] = &g
	return &g
}

// refResult returns the call or property read that callable reference l
// makes, whose value is its result, or nil.
func refResult(l *syntax.Lambda) syntax.Expr {
	if l.Body == nil || len(l.Body.Stmts) != 1 {
		return nil
	}
	if es, ok := l.Body.Stmts[0].(*syntax.ExprStmt); ok {
		return es.X
	}
	return nil
}
