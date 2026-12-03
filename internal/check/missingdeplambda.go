package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The type annotations of a class the class path doesn't have, on the
// types of a lambda's implicit parameters, as K2's
// FirMissingDependencyClassForParameterChecker reports them: a lambda
// that isn't inlined is a function object whose parameters' types are
// written out, annotations and all, and one that names a missing
// annotation class is MISSING_DEPENDENCY_IN_INFERRED_TYPE_ANNOTATION_ERROR,
// at the lambda for it, at a parameter written without a type for
// itself. A lambda inlined, for a parameter of an inline function that
// isn't noinline, crossinline ones included, is not reported.
//
// kc's types don't carry annotations, so the annotation is followed from
// where it comes from: a call of a function of the class path whose
// result type has it (MissingAnno), and a local variable without a
// declared type initialized by one, to the type parameter of the called
// function whose type the receiver or an argument gives, and from there
// to the lambda parameters of that type: x.accept { } for a
// fun <T> T.accept(arg: (T) -> Unit), with a val x = f() of a
// f(): @Anno String.

// annoCarriers are the local variables whose types carry a missing type
// annotation, by the annotation class's name.
type annoCarriers map[*types.VarSym]string

// note records v, a local variable declared without a type, if its
// initializer's type carries a missing type annotation.
func (a annoCarriers) note(s *syntax.VarStmt) {
	if s.Type != nil || s.Sym == nil || s.Init == nil {
		return
	}
	if name := a.of(s.Init); name != "" {
		a[s.Sym] = name
	}
}

// of returns the name of the missing annotation class the type of e
// carries, or "".
func (a annoCarriers) of(e syntax.Expr) string {
	switch x := e.(type) {
	case *syntax.NotNull:
		return a.of(x.X)
	case *syntax.Call:
		if x.Sym != nil && !x.Invoke && x.Ctor == nil {
			return x.Sym.MissingAnno
		}
	case *syntax.Ident:
		if x.Sym != nil && x.Call == nil && x.Getter == nil && x.Member == nil {
			return a[x.Sym]
		}
	}
	return ""
}

// lambdaMissingAnno reports, by report, the lambdas passed to call x
// that aren't inlined whose implicit parameters' types carry a missing
// type annotation (see above).
func (c *Checker) lambdaMissingAnno(x *syntax.Call, a annoCarriers, report func(syntax.Pos, string)) {
	f := x.Sym
	if f == nil || x.Invoke || x.Ctor != nil || len(f.TypeParams) == 0 {
		return
	}
	// The annotation of each type parameter, by the receiver and the
	// arguments of exactly its type.
	bound := map[*types.TypeParamSym]string{}
	bind := func(t types.Type, e syntax.Expr) {
		if t.K != types.TypeParam || e == nil {
			return
		}
		if name := a.of(e); name != "" {
			bound[t.Param()] = name
		}
	}
	if m, ok := x.Fun.(*syntax.Member); ok && f.Ext {
		bind(f.Recv, m.X)
	}
	argParam := func(i int) int {
		if x.ArgMap != nil && i < len(x.ArgMap) {
			return x.ArgMap[i]
		}
		return i
	}
	for i, arg := range x.Args {
		if j := argParam(i); j >= 0 && j < len(f.Params) {
			bind(f.Params[j].Type, arg)
		}
	}
	if len(bound) == 0 {
		return
	}
	for i, arg := range x.Args {
		l, ok := arg.(*syntax.Lambda)
		j := argParam(i)
		if !ok || j < 0 || j >= len(f.Params) || inlineParam(f, j) {
			continue
		}
		ft := f.Params[j].Type.Flex()
		if !ft.IsFunc() {
			continue
		}
		params := funcParams(ft)
		if l.It != nil && len(params) == 1 && params[0].K == types.TypeParam {
			if name := bound[params[0].Param()]; name != "" {
				report(l.P, name)
			}
			continue
		}
		for k, lp := range l.Params {
			if lp.Type != nil || k >= len(params) || params[k].K != types.TypeParam {
				continue
			}
			if name := bound[params[k].Param()]; name != "" {
				report(lp.P, name)
			}
		}
	}
}

// funcParams returns the value parameters' types of function type t,
// without its context parameters and receiver.
func funcParams(t types.Type) []types.Type {
	from := t.Contexts()
	if t.IsExtFunc() {
		from++
	}
	var out []types.Type
	for i := from; i < t.A.Len()-1; i++ {
		out = append(out, t.A.Get(i).T)
	}
	return out
}
