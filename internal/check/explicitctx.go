package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// With ExplicitContextArguments, a call may pass context arguments by
// name, needsA(a = A()), as kotlinc's FirCallArgumentsProcessor looks up
// a named argument's parameter among the value parameters and then the
// context parameters. kc resolves such a call against a view of each
// candidate (ctxView) whose value parameters end with the context
// parameters the call names: its arguments are checked, inferred and
// converted as any other, and the view's own contexts are the others,
// passed implicitly. Once checked, such a call calls the function
// itself, with the explicit arguments among its context arguments (see
// unviewCalls).

// ctxViewKey is a function and the set of its context parameters that
// a view of it takes as value parameters.
type ctxViewKey struct {
	f    *types.FunSym
	mask uint64
}

// ctxView returns the view of f that call x resolves against, if x
// passes some of f's context arguments by name and the feature is on;
// otherwise f. A name that a value parameter has is that parameter's,
// and an unnamed context parameter, _, has none.
func (c *Checker) ctxView(f *types.FunSym, x *syntax.Call) *types.FunSym {
	if x.Names == nil || len(f.Contexts) == 0 || f.ViewOf != nil || len(f.Contexts) > 64 || !c.u.features.On(langfeat.ExplicitContextArguments) {
		return f
	}
	var mask uint64
	for i := range x.Args {
		name := x.Name(i)
		if name == "" || paramIndex(f.Params, name) >= 0 {
			continue
		}
		if k := contextIndex(f.Contexts, name); k >= 0 {
			mask |= 1 << k
		}
	}
	if mask == 0 {
		return f
	}
	key := ctxViewKey{f, mask}
	if v := c.ctxViews[key]; v != nil {
		return v
	}
	v := *f
	v.ViewOf = f
	v.Params = slices.Clip(f.Params)
	v.Contexts = nil
	for k, cp := range f.Contexts {
		if mask&(1<<k) != 0 {
			v.Params = append(v.Params, cp)
			v.ViewCtx = append(v.ViewCtx, k)
		} else {
			v.Contexts = append(v.Contexts, cp)
		}
	}
	if c.ctxViews == nil {
		c.ctxViews = map[ctxViewKey]*types.FunSym{}
	}
	c.ctxViews[key] = &v
	return &v
}

// contextIndex returns the index of the context parameter named name
// among ps, or -1: an unnamed one, _, is never found.
func contextIndex(ps []*types.VarSym, name string) int {
	if name == "_" {
		return -1
	}
	return paramIndex(ps, name)
}

// positional returns how many of f's parameters positional arguments and
// a trailing lambda may take: in a view, not the context parameters,
// which only named arguments take.
func positional(f *types.FunSym) int {
	return len(f.Params) - len(f.ViewCtx)
}

// unviewCalls rewrites the calls in file that resolved to views (see
// ctxView) as calls of the functions themselves: the arguments passed for
// context parameters move from Args to Ctx, among the implicit ones, and
// CtxAt keeps where they were written.
func unviewCalls(file *syntax.File) {
	walkCode(file.Decls, func(n any) bool {
		if x, ok := n.(*syntax.Call); ok && x.Sym != nil && x.Sym.ViewOf != nil {
			unviewCall(x)
		}
		return true
	})
}

func unviewCall(x *syntax.Call) {
	v := x.Sym
	f := v.ViewOf
	n := len(f.Params)
	ctx := make([]syntax.Expr, len(f.Contexts))
	at := make([]int, len(f.Contexts))
	implicit := x.Ctx // of v.Contexts, f's that aren't in ViewCtx, in order
	for k := range f.Contexts {
		at[k] = -1
		if !slices.Contains(v.ViewCtx, k) && len(implicit) > 0 {
			ctx[k], implicit = implicit[0], implicit[1:]
		}
	}
	var args []syntax.Expr
	var names []string
	amap := []int{}
	named := false
	for i, a := range x.Args {
		j := i
		if x.ArgMap != nil {
			j = x.ArgMap[i]
		}
		if j >= n {
			k := v.ViewCtx[j-n]
			ctx[k], at[k] = a, i
			continue
		}
		args = append(args, a)
		names = append(names, x.Name(i))
		named = named || x.Name(i) != ""
		amap = append(amap, j)
	}
	if !named {
		names = nil
	}
	x.Sym, x.Args, x.Names, x.ArgMap, x.Ctx, x.CtxAt = f, args, names, amap, ctx, at
}
