package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The warnings of warn_java.go where the nullability, for warnings, of a
// Java value reaches past the expression that reads it, as kotlinc's
// enhanced type for warnings does, an attribute of the type that
// inference carries: to the receiver of a lambda that a call passes it to,
// with(j) { foo() } or j.run { foo() }, and to its parameter, j.let {
// it.foo() }, which are then judged as implicit receivers, context
// arguments and values; and to the parameters of a call whose explicit
// type arguments say that they don't take null, checkSubtype<J>(j).

// noteLambdaWarns records the nullability, for warnings, of the values
// that call x of f gives the lambdas it is passed: a lambda's receiver or
// parameter of a type parameter of f, T.() -> R or (T) -> R, gets that
// of the value passed for T, the call's receiver of an extension on T,
// j.run { }, or its argument for a parameter of type T, with(j) { }.
func (c *Checker) noteLambdaWarns(x *syntax.Call, f *types.FunSym) {
	if len(f.TypeParams) == 0 {
		return
	}
	for k, a := range x.Args {
		l, ok := unchecked(a).(*syntax.Lambda)
		if !ok {
			continue
		}
		p := callParam(x, f, k)
		if p == nil || !p.Type.IsFunc() {
			continue
		}
		ft := p.Type
		args := ft.A.List
		first := ft.Contexts()
		if first >= len(args)-1 {
			continue // no receiver or parameter
		}
		in := args[first].T
		if !in.IsParam() || in.N || !ownTypeParam(f, in.Param()) {
			continue
		}
		w := c.warnOfTypeParam(x, f, in.Param(), k)
		if w != types.WarnNullable {
			continue
		}
		var v *types.VarSym
		switch {
		case ft.E:
			v = l.Recv
		case l.It != nil:
			v = l.It
		case len(l.Params) > 0:
			v = l.Params[0].Sym
		}
		if v != nil && v.Type.P {
			if c.warnVars == nil {
				c.warnVars = map[*types.VarSym]types.WarnNull{}
			}
			c.warnVars[v] = w
		}
	}
}

// warnOfTypeParam returns the nullability, for warnings, of the value
// that call x of f passes for its type parameter tp: its receiver, if f
// is an extension on tp, or else its one argument, other than argument
// skip, for a parameter of type tp.
func (c *Checker) warnOfTypeParam(x *syntax.Call, f *types.FunSym, tp *types.TypeParamSym, skip int) types.WarnNull {
	if f.Ext && f.Recv.IsParam() && !f.Recv.N && f.Recv.Param() == tp {
		if m, ok := x.Fun.(*syntax.Member); ok && !m.Safe && m.X != nil {
			return c.warnOfExpr(m.X)
		}
		return types.WarnNone
	}
	w := types.WarnNone
	for k, a := range x.Args {
		if k == skip {
			continue
		}
		p := callParam(x, f, k)
		if p == nil || !p.Type.IsParam() || p.Type.N || p.Type.Param() != tp {
			continue
		}
		if w != types.WarnNone {
			return types.WarnNone // more than one
		}
		w = c.warnOfExpr(a)
	}
	return w
}

// callParam returns the parameter of f that argument k of call x is
// passed to, or nil for a vararg one or none.
func callParam(x *syntax.Call, f *types.FunSym, k int) *types.VarSym {
	i := k
	if x.ArgMap != nil {
		if k >= len(x.ArgMap) {
			return nil
		}
		i = x.ArgMap[k]
	}
	if i < 0 || i >= len(f.Params) || f.Params[i].Vararg {
		return nil
	}
	return f.Params[i]
}

// ownTypeParam reports whether tp is a type parameter of f.
func ownTypeParam(f *types.FunSym, tp *types.TypeParamSym) bool {
	for _, p := range f.TypeParams {
		if p == tp {
			return true
		}
	}
	return false
}

// contextWarnings warns of call x's context arguments, implicit values
// that may be null by Java annotations, passed for context parameters
// of f that don't take null.
func (c *Checker) contextWarnings(x *syntax.Call, f *types.FunSym) {
	for k, a := range x.Ctx {
		if k < len(f.Contexts) {
			c.typeMismatchWarningAt(a, types.WarnNone, f.Contexts[k].Type, x)
		}
	}
}

// explicitArgType returns the type of parameter p of call x of f, t, with
// the call's explicit type arguments, if t is one of f's type parameters
// that they give, checkSubtype<J>(j)'s J: the Kotlin type it is then.
func (c *Checker) explicitArgType(x *syntax.Call, f *types.FunSym, t types.Type) types.Type {
	if !t.IsParam() || t.P || t.N || t.D || len(x.TypeArgs) != len(f.TypeParams) {
		return t
	}
	targs := c.callTypeArgs[x]
	if len(targs) != len(f.TypeParams) {
		return t
	}
	for i, tp := range f.TypeParams {
		if tp == t.Param() {
			if a := targs[i]; a.K != types.Invalid && !hasInvalid(a, 0) {
				return a
			}
			return t
		}
	}
	return t
}

// delegateWarnings warns of delegated property d's delegate, if it is
// nullable by Java annotations and the operators its accessors call on
// it, getValue and setValue, need a receiver that isn't null: once for
// each.
func (c *Checker) delegateWarnings(d *syntax.PropDecl) {
	if d.Field == nil || d.Field.Init == nil {
		return
	}
	x := d.Field.Init
	if !c.nullableForWarning(x) {
		return
	}
	for _, acc := range []*syntax.FunDecl{d.Getter, d.Setter} {
		if acc == nil {
			continue
		}
		var body any = acc.ExprBody
		if acc.Body != nil {
			body = acc.Body
		}
		if body == nil {
			continue
		}
		syntax.Inspect(body, func(n any) bool {
			call, ok := n.(*syntax.Call)
			if !ok || call.Sym == nil || call.Sym.Name != "getValue" && call.Sym.Name != "setValue" {
				return true
			}
			if takesNonNullReceiver(call.Sym) {
				c.receiverWarningAt(x, syntax.StartPos(x))
			}
			return false
		})
	}
}

// warnArgType returns the type argument that the type of parameter p
// (types.VarSym.WarnArg) of call x stands for, which the type of the
// call's explicit receiver gives, and whether it is a Kotlin type that
// null isn't of: String of a Callback<String>'s onResult(T).
func (c *Checker) warnArgType(x *syntax.Call, p *types.VarSym) (types.Type, bool) {
	m, ok := x.Fun.(*syntax.Member)
	if !ok || m.Safe || m.X == nil || m.Static != nil {
		return types.Type{}, false
	}
	tp := p.Type.Param()
	cls, ok := tp.Owner.(*types.ClassSym)
	if !ok {
		return types.Type{}, false
	}
	rt := unchecked(m.X).Type()
	if rt.P || rt.K != types.Class {
		return types.Type{}, false
	}
	sup, ok := c.asSuper(rt.NonNull(), cls)
	if !ok || sup.A == nil || tp.Index >= sup.A.Len() {
		return types.Type{}, false
	}
	a := sup.A.List[tp.Index]
	if a.V != types.Inv || !kotlinNonNull(a.T) {
		return types.Type{}, false
	}
	return a.T, true
}

// warnParamType returns the type that parameter p of call x of f, of a
// Java type parameter's type (types.VarSym.WarnArg), stands for, which
// argument a is passed for: the type argument that the call's explicit
// receiver's type gives a class's type parameter, or that the call gives
// f's explicitly, or else a's type.
func (c *Checker) warnParamType(x *syntax.Call, f *types.FunSym, p *types.VarSym, a syntax.Expr) types.Type {
	if t := c.explicitArgType(x, f, p.Type); t != p.Type {
		return t
	}
	tp := p.Type.Param()
	if cls, ok := tp.Owner.(*types.ClassSym); ok {
		if m, ok := x.Fun.(*syntax.Member); ok && m.X != nil && m.Static == nil {
			if rt := unchecked(m.X).Type(); rt.K == types.Class {
				if sup, ok := c.asSuper(rt.NonNull(), cls); ok && sup.A != nil && tp.Index < sup.A.Len() {
					if arg := sup.A.List[tp.Index]; arg.V == types.Inv && !arg.T.HasVars() && !hasInvalid(arg.T, 0) {
						return arg.T
					}
				}
			}
		}
	}
	return a.Type()
}

// warnNullableSuperArg reports whether parameter p of call x, of a Java
// class's type parameter's type, stands for a type argument of a Java
// supertype of the call's explicit receiver's type that Java annotations
// kotlinc only warns by make nullable (types.ClassSym.WarnSupers): a
// call that kotlinc doesn't warn of, as foo(null) on an AKN of class AKN
// extends SelfType<@Nullable AK>, whose T the call's foo(T) takes.
func (c *Checker) warnNullableSuperArg(x *syntax.Call, p *types.VarSym) bool {
	tp := p.Type.Param()
	cls, ok := tp.Owner.(*types.ClassSym)
	m, mok := x.Fun.(*syntax.Member)
	if !ok || !mok || m.X == nil || m.Static != nil {
		return false
	}
	rt := unchecked(m.X).Type()
	if rt.K != types.Class {
		return false
	}
	sup, ok := c.asSuper(rt.NonNull(), cls)
	if !ok || sup.A == nil || tp.Index >= sup.A.Len() || !sup.A.List[tp.Index].T.P {
		return false
	}
	wsup, ok := c.warnAsSuper(rt.NonNull(), cls, 0)
	return ok && wsup.A != nil && tp.Index < wsup.A.Len() && wsup.A.List[tp.Index].T.N && !wsup.A.List[tp.Index].T.P
}

// warnAsSuper returns t's supertype of class cls as the Java annotations
// kotlinc only warns by make the type arguments of Java classes'
// supertypes (types.ClassSym.WarnSupers), and whether t has one; depth
// bounds the classes followed.
func (c *Checker) warnAsSuper(t types.Type, cls *types.ClassSym, depth int) (types.Type, bool) {
	if t.K != types.Class || t.C == nil || depth > 32 {
		return types.Type{}, false
	}
	if t.C == cls {
		return t, true
	}
	supers := t.C.WarnSupers
	if supers == nil {
		supers = t.C.Supers
	}
	s := classSubst(t)
	for _, st := range supers {
		if r, ok := c.warnAsSuper(s.Apply(st), cls, depth+1); ok {
			return r, true
		}
	}
	return types.Type{}, false
}

// elemsWarning warns of argument a passed for parameter p, whose type for
// warnings, p.WarnElems, Java annotations kotlinc only warns by make not
// null inside, if a's Kotlin type is of p's type but not of that one:
// arrayOf("chrome", null) for a String @Nullable [] in Chromium's
// null-marked code.
func (c *Checker) elemsWarning(a syntax.Expr, p *types.VarSym) {
	t := unchecked(a).Type()
	if t.K != types.Class || t.HasVars() || hasInvalid(t, 0) || t.Has(func(u types.Type) bool { return u.P }) {
		return
	}
	if c.subtype(t, p.Type) && !c.subtype(t, *p.WarnElems) {
		c.warnf(syntax.StartPos(a), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
			"Java type mismatch: inferred type is '%s', but '%s' was expected.", t, *p.WarnElems)
	}
}

// concurrentMapWarnings warns of the arguments of call x of extension f
// on a ConcurrentMap<K, V> of its own type parameters, on a
// ConcurrentHashMap or ConcurrentSkipListMap of Kotlin types null isn't
// of, that are null for a parameter of type K or V: K2 sees those classes
// as purely implementing ConcurrentMap<K!, V!> (KTLC-416), which the call
// infers K and V from, and warns until language version 2.6 makes it an
// error.
func (c *Checker) concurrentMapWarnings(x *syntax.Call, f *types.FunSym) {
	if !f.Ext || f.Recv.K != types.Class || f.Recv.N || len(x.TypeArgs) > 0 {
		return
	}
	cm := c.u.ext.class("java/util/concurrent/ConcurrentMap")
	if cm == nil || f.Recv.C != cm || f.Recv.A == nil || f.Recv.A.Len() != 2 {
		return
	}
	var tps [2]*types.TypeParamSym
	for i, a := range f.Recv.A.List {
		if a.V != types.Inv || !a.T.IsParam() || a.T.N || !ownTypeParam(f, a.T.Param()) {
			return
		}
		tps[i] = a.T.Param()
	}
	m, ok := x.Fun.(*syntax.Member)
	if !ok || m.X == nil || m.Static != nil {
		return
	}
	rt := unchecked(m.X).Type()
	if rt.P || rt.K != types.Class {
		return
	}
	// The map class's own K and V, as the receiver's type gives them,
	// which are ConcurrentMap's.
	var sup types.Type
	for _, name := range []string{"java/util/concurrent/ConcurrentHashMap", "java/util/concurrent/ConcurrentSkipListMap"} {
		if impl := c.u.ext.class(name); impl != nil {
			if t, ok := c.asSuper(rt.NonNull(), impl); ok {
				sup = t
				break
			}
		}
	}
	if sup.A == nil || sup.A.Len() != 2 {
		return
	}
	for k, a := range x.Args {
		p := callParam(x, f, k)
		if p == nil || !p.Type.IsParam() || p.Type.N {
			continue
		}
		for i, tp := range tps {
			if p.Type.Param() != tp {
				continue
			}
			want := sup.A.List[i]
			if want.V != types.Inv || !kotlinNonNull(want.T) {
				continue
			}
			t := unchecked(a).Type()
			if t.P || !t.N || t.K == types.Invalid {
				continue
			}
			c.warnf(syntax.StartPos(a), "NULLABILITY_MISMATCH_BASED_ON_EXPLICIT_TYPE_ARGUMENTS_FOR_JAVA",
				"Java type mismatch because of nullable type argument '%s', as not-null '%s' was expected. This will become an error in language version 2.6. See: https://youtrack.jetbrains.com/issue/KTLC-416.", t, want.T)
		}
	}
}
