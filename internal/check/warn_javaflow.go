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
