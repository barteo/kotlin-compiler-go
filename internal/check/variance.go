package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// checkClassVariance checks that a class's out type parameters occur only
// in out positions (property and return types) and in parameters only in
// in positions (parameter types). A var property is both.
func (c *Checker) checkClassVariance(d *syntax.ClassDecl) {
	if !variantClass(d.Sym) {
		return
	}
	// In scope for errorArgsType.
	saved := c.tparams
	c.tparams = slices.Concat(d.Sym.TypeParams, saved)
	defer func() { c.tparams = saved }()
	// As in Kotlin, private members aren't checked: only this class's
	// code, which knows its type arguments, sees them. Those that break
	// the variance are private to this (see markPrivateToThis); the
	// types inferred later are looked at when they are.
	for _, cp := range d.CtorParams {
		if cp.IsProp {
			c.propVariance(cp.PropSym, cp.Type, cp.Mutable, cp.Visibility != syntax.Private)
		}
	}
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.PropDecl:
			if m.Recv == nil && (m.Type != nil || m.Visibility == syntax.Private && m.Sym.Resolved) {
				c.propVariance(m.Sym, m.Type, m.Mutable, m.Visibility != syntax.Private)
			}
			if m.Recv != nil && m.Visibility != syntax.Private {
				if m.Type != nil {
					c.propVariance(m.Sym, m.Type, m.Mutable, true)
				}
				if g := m.Getter; g != nil && g.Sym != nil {
					c.checkVariance(g.Sym.Recv, m.Recv, types.In, true)
				}
			}
			if m.Visibility != syntax.Private {
				c.boundsVariance(m.TypeParams)
			}
		case *syntax.FunDecl:
			if m.SelfStatic {
				// serialization's write$Self, a static function of its own
				// type parameters in kotlinc's code.
				continue
			}
			if m.Recv == nil && (m.Visibility != syntax.Private || m.Sym.Resolved || m.Sym.Infer == nil) {
				c.funVariance(m, m.Visibility != syntax.Private)
			}
			if m.Recv != nil && m.Visibility != syntax.Private {
				c.funVariance(m, true)
				c.checkVariance(m.Sym.Recv, m.Recv, types.In, true)
			}
			if m.Visibility != syntax.Private {
				c.boundsVariance(m.TypeParams)
			}
		}
	}
}

// boundsVariance checks the upper bounds of a member's type parameters,
// which are in in position: what a call passes for the parameter is
// checked against them.
func (c *Checker) boundsVariance(tps []*syntax.TypeParam) {
	for _, tp := range tps {
		if tp.Sym == nil {
			continue
		}
		for i, b := range tp.Sym.Bounds {
			if i < len(tp.Bounds) {
				c.checkVariance(b, tp.Bounds[i], types.In, true)
			}
		}
	}
}

// variantClass reports whether cls has in or out type parameters.
func variantClass(cls *types.ClassSym) bool {
	return cls != nil && slices.ContainsFunc(cls.TypeParams, func(p *types.TypeParamSym) bool { return p.Var != types.Inv })
}

// propVariance checks the type of property v, written as ref (nil if it
// is inferred), with report, or marks v PrivateToThis if it breaks the
// variance.
func (c *Checker) propVariance(v *types.VarSym, ref *syntax.TypeRef, mutable, report bool) {
	pos := types.Out
	if mutable {
		pos = types.Inv
	}
	if !c.checkVariance(v.Type, ref, pos, report) && !report {
		v.PrivateToThis = true
	}
}

// funVariance checks the parameter and return types of member function
// d, as propVariance does.
func (c *Checker) funVariance(d *syntax.FunDecl, report bool) {
	saved := c.tparams
	c.tparams = slices.Concat(d.Sym.TypeParams, saved)
	defer func() { c.tparams = saved }()
	ok := true
	for _, p := range d.Params {
		ok = c.checkVariance(p.Sym.Type, p.Type, types.In, report) && ok
	}
	// The context parameters, in in position as kotlinc has them
	// (KT-77417).
	for _, p := range d.Contexts {
		ok = c.checkVariance(p.Sym.Type, p.Type, types.In, report) && ok
	}
	if d.Ret != nil || !report {
		ok = c.checkVariance(d.Sym.Ret, d.Ret, types.Out, report) && ok
	}
	if !ok && !report {
		d.Sym.PrivateToThis = true
	}
}

// markPrivateToThis marks a private member of a class with in or out
// type parameters private to this, once its inferred type is known, if
// the type breaks their variance.
func (c *Checker) markPrivateToThis(d syntax.Decl, owner *types.ClassSym) {
	if !variantClass(owner) {
		return
	}
	switch d := d.(type) {
	case *syntax.PropDecl:
		if d.Visibility == syntax.Private && d.Recv == nil {
			c.propVariance(d.Sym, d.Type, d.Mutable, false)
		} else if d.Visibility != syntax.Private && d.Type == nil && d.DelegateOf == nil {
			// A type inferred from the initializer or the delegate,
			// which breaks the variance as a written one would.
			pos := types.Out
			if d.Mutable {
				pos = types.Inv
			}
			c.checkVariance1(d.Sym.Type, d.Sym.Type, nil, pos, d.P, true)
		}
	case *syntax.FunDecl:
		if d.Visibility == syntax.Private && d.Recv == nil && d.AccessorOf == nil {
			c.funVariance(d, false)
		} else if d.Visibility != syntax.Private && d.Ret == nil && d.AccessorOf == nil && d.Sym != nil {
			c.checkVariance1(d.Sym.Ret, d.Sym.Ret, nil, types.Out, d.P, true)
		}
	}
}

var positionNames = map[types.Variance]string{types.Out: "out", types.In: "in", types.Inv: "invariant"}

// checkVariance checks type t, written as ref, in position pos, and
// reports whether its type parameters occur only where their variance
// allows; with report, it reports where they don't. The parts of ref
// annotated @UnsafeVariance aren't checked.
func (c *Checker) checkVariance(t types.Type, ref *syntax.TypeRef, pos types.Variance, report bool) bool {
	at := syntax.Pos{}
	if ref != nil {
		at = ref.P
	}
	return c.checkVariance1(t, t, ref, pos, at, report)
}

func (c *Checker) checkVariance1(whole, t types.Type, ref *syntax.TypeRef, pos types.Variance, at syntax.Pos, report bool) bool {
	return c.checkVariance2(whole, t, ref, pos, at, report, false, -1)
}

// checkSuperVariance is checkVariance for supertype t, written as ref,
// where only a typealias at its top expands as one (see checkVariance2).
func (c *Checker) checkSuperVariance(t types.Type, ref *syntax.TypeRef) {
	at := syntax.Pos{}
	if ref != nil {
		at = ref.P
	}
	c.checkVariance2(t, t, ref, types.Out, at, true, false, 1)
}

// checkVariance2 is checkVariance1 for t, an argument of a typealias's
// expansion if expanded, whose conflicts K2 reports as
// TYPE_VARIANCE_CONFLICT_IN_EXPANDED_TYPE: S of A1<S> for typealias
// A1<S> = I1<S>. Typealiases expand at every level of t if aliases is
// negative, at its top only if 1, else not at all.
func (c *Checker) checkVariance2(whole, t types.Type, ref *syntax.TypeRef, pos types.Variance, at syntax.Pos, report, expanded bool, aliases int) bool {
	if ref != nil && ref.UnsafeVariance {
		return true
	}
	alias := false
	if r := c.aliasRef(ref); r != nil {
		// A typealias's right side, whose @UnsafeVariance parts aren't
		// checked either.
		ref, alias = r, aliases != 0
	}
	if aliases > 0 {
		aliases = 0
	}
	if t.K == types.Invalid {
		if u, r := c.errorArgsType(ref); r != nil {
			if whole.K == types.Invalid {
				whole = u
			}
			t, ref = u, r
		}
	}
	ok := true
	switch t.K {
	case types.TypeParam:
		if v := t.Param().Var; v != types.Inv && v != pos {
			if report {
				name := "TYPE_VARIANCE_CONFLICT_ERROR"
				if expanded {
					name = "TYPE_VARIANCE_CONFLICT_IN_EXPANDED_TYPE"
				}
				c.errorf(at, name, "type parameter %s is declared as '%s' but occurs in '%s' position in type %s", t.Param().Name, positionNames[v], positionNames[pos], whole)
			}
			ok = false
		}
	case types.Class:
		if t.A == nil {
			return true
		}
		refs := argRefs(ref, len(t.A.List))
		for i, a := range t.A.List {
			v := a.V
			if v == types.Star {
				continue
			}
			if v == types.Inv && i < len(t.C.TypeParams) {
				v = t.C.TypeParams[i].Var
			}
			p := pos
			switch v {
			case types.Inv:
				p = types.Inv
			case types.In:
				switch pos {
				case types.Out:
					p = types.In
				case types.In:
					p = types.Out
				}
			}
			ok = c.checkVariance2(whole, a.T, refs[i], p, at, report, alias, aliases) && ok
		}
	}
	return ok
}

// aliasRef returns the right side of the program's typealias that ref
// names, with ref's type arguments in place of its type parameters, or
// nil.
func (c *Checker) aliasRef(ref *syntax.TypeRef) *syntax.TypeRef {
	if ref == nil || ref.Name == "" || ref.Ret != nil || ref.Known != nil {
		return nil
	}
	a := c.lookupAlias(ref.Name)
	if a == nil {
		return nil
	}
	d, ok := a.Decl.(*syntax.TypeAliasDecl)
	if !ok || d.Type == nil || len(ref.Args) != len(d.TypeParams) {
		return nil
	}
	args := map[string]*syntax.TypeRef{}
	for i, tp := range d.TypeParams {
		args[tp.Name] = ref.Args[i].Type
	}
	var subst func(r *syntax.TypeRef) *syntax.TypeRef
	subst = func(r *syntax.TypeRef) *syntax.TypeRef {
		if r == nil {
			return nil
		}
		if u, ok := args[r.Name]; ok && len(r.Args) == 0 && r.Ret == nil {
			if u == nil {
				return r
			}
			cp := *u
			cp.UnsafeVariance = cp.UnsafeVariance || r.UnsafeVariance
			return &cp
		}
		cp := *r
		list := func(rs []*syntax.TypeRef) []*syntax.TypeRef {
			if rs == nil {
				return nil
			}
			out := make([]*syntax.TypeRef, len(rs))
			for i, x := range rs {
				out[i] = subst(x)
			}
			return out
		}
		cp.Params, cp.Contexts = list(r.Params), list(r.Contexts)
		cp.Ret, cp.Recv, cp.Outer = subst(r.Ret), subst(r.Recv), subst(r.Outer)
		if r.Args != nil {
			cp.Args = make([]*syntax.TypeArg, len(r.Args))
			for i, x := range r.Args {
				y := *x
				y.Type = subst(x.Type)
				cp.Args[i] = &y
			}
		}
		return &cp
	}
	return subst(d.Type)
}

// argRefs returns the type references that type ref writes its n type
// arguments as: a function type's receiver, parameters and result, or
// nils if they aren't known.
func argRefs(ref *syntax.TypeRef, n int) []*syntax.TypeRef {
	var refs []*syntax.TypeRef
	switch {
	case ref == nil:
	case ref.Ret != nil:
		refs = append(refs, ref.Contexts...)
		if ref.Recv != nil {
			refs = append(refs, ref.Recv)
		}
		refs = append(append(refs, ref.Params...), ref.Ret)
	default:
		for _, a := range ref.Args {
			refs = append(refs, a.Type)
		}
	}
	if len(refs) != n {
		refs = make([]*syntax.TypeRef, n)
	}
	return refs
}

// errorArgsType resolves ref, a class type some of whose arguments are
// errors, with stars for those, and returns it with the reference it
// resolved, or nil. It reports nothing, as ref's resolution has: kotlinc
// keeps the class and checks the variance of the other arguments, O of
// Pair<O, Inv> for a generic Inv.
func (c *Checker) errorArgsType(ref *syntax.TypeRef) (types.Type, *syntax.TypeRef) {
	if ref == nil || len(ref.Args) == 0 || ref.Known != nil || ref.Ret != nil || ref.And != nil || ref.Union != nil {
		return types.InvalidType, nil
	}
	r := *ref
	r.Args = slices.Clone(ref.Args)
	starred := false
	for i, a := range r.Args {
		if a.Variance != types.Star && a.Type != nil && c.resolveTypeQuiet(a.Type).K == types.Invalid {
			r.Args[i] = &syntax.TypeArg{P: a.P, Variance: types.Star}
			starred = true
		}
	}
	if !starred {
		return types.InvalidType, nil
	}
	t := c.resolveTypeQuiet(&r)
	if t.K == types.Invalid {
		return t, nil
	}
	return t, &r
}
