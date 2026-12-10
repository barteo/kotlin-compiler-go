package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// provideDelegate makes the delegate of property p, the initializer of
// its field d of type t, the result of t's provideDelegate operator, if it
// has one: d.provideDelegate(thisRef, property), as clikt's options and
// arguments register themselves with their command. Its result is
// expected to be of type want. If inferred, t is inferred with the
// delegate's operators (see providing).
func (c *Checker) provideDelegate(d, p *syntax.PropDecl, t, want types.Type, inferred bool) types.Type {
	pos := d.Init.Pos()
	var this syntax.Expr
	if p.Ref.Recv {
		t := &syntax.This{}
		t.P = pos
		this = t
	} else {
		n := &syntax.NullLit{}
		n.P = pos
		this = n
	}
	m := &syntax.Member{X: checked(d.Init, t), Name: "provideDelegate"}
	m.P = pos
	call := &syntax.Call{Fun: m, Args: []syntax.Expr{this, p.Ref}, Operator: true}
	call.P = pos
	if !c.providesDelegate(t, call) {
		return t
	}
	d.Init = call
	return c.providedDelegate(call, want, inferred, p.Mutable, d.P)
}

// providedDelegate checks call, a delegated property's provideDelegate
// operator call, whose result is expected to be of type want, and returns
// its type. If inferred, the delegate's type is inferred with its
// operators, and, as in K2, a type argument of call out of its bounds is
// only warned of (see providing), but its result has no getValue, nor
// setValue if mutable, which it reports at by
// (successfulProvideDelegateLeadsToRedGetValue of KT-61077).
func (c *Checker) providedDelegate(call *syntax.Call, want types.Type, inferred, mutable bool, by syntax.Pos) types.Type {
	if !inferred {
		return c.value(call, want)
	}
	defer func(p *syntax.Call) { c.providing = p }(c.providing)
	c.providing = call
	t := c.value(call, want)
	if _, ok := c.inferredBounds[call]; !ok {
		return t
	}
	c.errorf(by, "DELEGATE_SPECIAL_FUNCTION_NONE_APPLICABLE", "property delegate must have a 'getValue' method: none applies to what its provideDelegate returns with a type argument out of its bounds")
	if mutable {
		c.errorf(by, "DELEGATE_SPECIAL_FUNCTION_NONE_APPLICABLE", "property delegate must have a 'setValue' method: none applies to what its provideDelegate returns with a type argument out of its bounds")
	}
	return types.InvalidType
}

// delegateWant returns the type a delegated property's delegate is
// expected to have, for its type arguments to be inferred from the
// property's type: Lazy<T> for val x: T by lazy { ... }. For other
// delegates, it returns noWant.
func (c *Checker) delegateWant(d *syntax.PropDecl) types.Type {
	p := d.DelegateOf
	if p != nil {
		if t := c.kpropDelegateWant(d.Init); t.K != types.Invalid {
			return t
		}
	}
	if !delegateTyped(p) {
		return noWant
	}
	return c.delegateExprWant(d.Init, p.Sym.Type, c.delegateThis(p))
}

// delegateTyped reports whether delegated property p's type is declared.
func delegateTyped(p *syntax.PropDecl) bool {
	return p != nil && p.Sym != nil && p.Sym.Resolved && p.Type != nil && p.Sym.Type.K != types.Invalid
}

// delegateThis returns the type of the thisRef that delegated property p
// passes its delegate: its receiver's, or null for a top-level property.
func (c *Checker) delegateThis(p *syntax.PropDecl) types.Type {
	if p.Getter != nil && p.Getter.Sym != nil && p.Getter.Sym.Recv.K != types.Invalid {
		return p.Getter.Sym.Recv
	}
	if owner := p.Sym.Owner; owner != nil {
		return owner.This()
	}
	return types.NothingType.Nullable()
}

// kpropDelegateWant returns KProperty<*> if delegate x is a property
// reference, val y by ::x, which is then a KProperty object, whose
// getValue and setValue are the standard library's, or else noWant.
func (c *Checker) kpropDelegateWant(x syntax.Expr) types.Type {
	l, ok := x.(*syntax.Lambda)
	if !ok || l.Ref == nil {
		return noWant
	}
	if r := l.Ref; r.X == nil && r.Type == nil {
		// by ::f, of a function: a function value, whose provideDelegate
		// extension supplies the delegate.
		sym, _ := c.scope.find(r.Name)
		prop := sym != nil || c.topVar(r.Name) != nil || c.cls != nil && c.memberProp(c.cls, r.Name) != nil
		if !prop && len(c.topFuns(r.Name)) > 0 {
			return noWant
		}
	}
	cls := c.u.ext.class("kotlin/reflect/KProperty")
	if cls == nil {
		return noWant
	}
	return types.GenericType(cls, []types.Arg{{V: types.Star}})
}

// delegateExprWant returns the type that delegate x of a property of type
// t, in a class whose this is of type this, is expected to have.
func (c *Checker) delegateExprWant(x syntax.Expr, t, this types.Type) types.Type {
	call, ok := x.(*syntax.Call)
	if !ok {
		return noWant
	}
	id, ok := call.Fun.(*syntax.Ident)
	if !ok {
		return noWant
	}
	if cls := c.findClass(id.Name); cls != nil && len(cls.TypeParams) > 0 && id.Name != "lazy" {
		// A generic class's constructor, of a ReadOnlyProperty (or a
		// ReadWriteProperty): its type arguments are inferred from the
		// property's type, as for clikt's NullableLateinit<T>.
		rop := c.u.ext.class("kotlin/properties/ReadOnlyProperty")
		if rop == nil {
			return noWant
		}
		found := false
		cls.Supertypes(func(s *types.ClassSym) bool {
			found = s == rop
			return !found
		})
		if !found {
			return noWant
		}
		return types.GenericType(rop, []types.Arg{{T: this}, {T: t}})
	}
	if l := c.passedThrough(call, id.Name); l != nil {
		// remember { mutableStateOf(null) }: the lambda's result is.
		if n := len(l.Body.Stmts); n > 0 {
			if e, ok := l.Body.Stmts[n-1].(*syntax.ExprStmt); ok {
				return c.delegateExprWant(e.X, t, this)
			}
		}
		return noWant
	}
	lazy := c.u.ext.class("kotlin/Lazy")
	if id.Name != "lazy" || lazy == nil || !c.stdlibLazy() {
		return c.delegateFunWant(id.Name, t)
	}
	return types.GenericType(lazy, []types.Arg{{T: t}})
}

// stdlibLazy reports whether lazy is the standard library's, which returns
// a Lazy, and not a function of the program's or imported that hides it.
func (c *Checker) stdlibLazy() bool {
	for _, f := range c.topFuns("lazy") {
		ensureFun(f)
		if f.Ret.K != types.Class || f.Ret.C.Name != "kotlin/Lazy" {
			return false
		}
	}
	return true
}

// passedThrough returns call's trailing lambda if every function with its
// name returns what the lambda returns: the type parameter T of Compose's
// remember(calculation: () -> T): T.
func (c *Checker) passedThrough(call *syntax.Call, name string) *syntax.Lambda {
	if !call.Trailing() {
		return nil
	}
	l, ok := call.Args[len(call.Args)-1].(*syntax.Lambda)
	if !ok || l.Ref != nil {
		return nil
	}
	fs := append(c.topFuns(name), c.kotlinFuns(name, false)...)
	if len(fs) == 0 {
		return nil
	}
	for _, f := range fs {
		ensureFun(f)
		if !f.Ret.IsParam() || !slices.Contains(f.TypeParams, f.Ret.Param()) || len(f.Params) == 0 {
			return nil
		}
		ft := f.Params[len(f.Params)-1].Type
		if !ft.IsFunc() {
			return nil
		}
		r := ft.A.Get(ft.A.Len() - 1).T
		if !r.IsParam() || r.Param() != f.Ret.Param() {
			return nil
		}
	}
	return l
}

// delegateFunWant returns the type that a call of the generic functions
// with a name is expected to have as the delegate of a property of type
// t: C<t>, if they return a C<T> for their type parameter T and C's
// getValue returns its type parameter. ktor's var interceptors: List<...>?
// by atomic(null) is an AtomicRef<List<...>?>, not an AtomicRef<Nothing?>.
// A property of a primitive type is left to the overloads that take one,
// if there are any: atomic(0) for an AtomicInt.
func (c *Checker) delegateFunWant(name string, t types.Type) types.Type {
	if t.K == types.Invalid {
		return noWant
	}
	var out *types.ClassSym
	plain := false // an overload that isn't generic
	fs := append(c.topFuns(name), c.kotlinFuns(name, false)...)
	if c.cls != nil {
		// Extensions of this: a Fragment's viewModels().
		for _, cl := range c.extCallees(name, c.cls.This()) {
			fs = append(fs, cl.f)
		}
	}
	lazy := c.u.ext.class("kotlin/Lazy")
	for _, f := range fs {
		ensureFun(f)
		r := f.Ret
		if r.K != types.Class || r.A.Len() != 1 || !r.A.Get(0).T.IsParam() || !slices.Contains(f.TypeParams, r.A.Get(0).T.Param()) {
			plain = plain || len(f.TypeParams) == 0
			continue
		}
		cls := r.C
		cls.Ensure()
		if len(cls.TypeParams) != 1 {
			continue
		}
		// getValue returns the class's type parameter: a member's, or
		// Lazy's extension for a Lazy of it.
		ofLazy := false
		if lazy != nil {
			l, ok := c.asSuper(types.GenericType(cls, []types.Arg{{T: types.ParamType(cls.TypeParams[0])}}), lazy)
			ofLazy = ok && l.A.Get(0).T.IsParam() && l.A.Get(0).T.Param() == cls.TypeParams[0]
		}
		if !ofLazy && !slices.ContainsFunc(c.javaMethods(cls, "getValue"), func(g *types.FunSym) bool {
			ensureFun(g)
			return len(g.Params) == 2 && g.Ret.IsParam() && g.Ret.Param() == cls.TypeParams[0]
		}) && !c.extGetsParam(cls) {
			continue
		}
		if out != nil && out != cls {
			return noWant
		}
		out = cls
	}
	if out == nil || plain && t.IsPrimitive() {
		return noWant
	}
	return types.GenericType(out, []types.Arg{{T: t}})
}

// extGetsParam reports whether an extension getValue in scope returns
// generic class cls's type parameter: Compose's State<T>.getValue, for
// a MutableState<T>.
func (c *Checker) extGetsParam(cls *types.ClassSym) bool {
	p := cls.TypeParams[0]
	t := types.GenericType(cls, []types.Arg{{T: types.ParamType(p)}})
	return slices.ContainsFunc(c.extCallees("getValue", t), func(cl callee) bool {
		g := cl.f
		ensureFun(g)
		if len(g.Params) != 2 || !g.Ret.IsParam() || g.Recv.K != types.Class || g.Recv.A.Len() != 1 {
			return false
		}
		a := g.Recv.A.Get(0).T
		if !a.IsParam() || a.Param() != g.Ret.Param() {
			return false
		}
		s, ok := c.asSuper(t, g.Recv.C)
		return ok && s.A.Len() == 1 && s.A.Get(0).T.IsParam() && s.A.Get(0).T.Param() == p
	})
}

// funTypeParams lists the type parameters visible in a function: its own,
// then its class's.
func funTypeParams(f *types.FunSym, cls *types.ClassSym) []*types.TypeParamSym {
	if cls == nil || len(cls.TypeParams) == 0 {
		return f.TypeParams
	}
	return append(f.TypeParams[:len(f.TypeParams):len(f.TypeParams)], cls.TypeParams...)
}
