package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// exprRet is a return, from an inline lambda, of a function with an
// expression body and no return type: the type of its value and where.
type exprRet struct {
	t types.Type
	x *syntax.Jump
}

// exprBodyReturn checks return x of a function whose expression body's
// type is its return type, in the body or in an inline lambda of it. It
// is an error (RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE),
// but kotlinc still takes it to return a value of the type the body
// infers, which it doesn't take part in: test2() = run { ... return {
// "1" }; { "2" } } returns a () -> String, and f() = return 1 a Nothing,
// which 1 isn't.
func (c *Checker) exprBodyReturn(x *syntax.Jump) bool {
	if c.exprRets == nil {
		return false
	}
	c.errorf(x.P, "RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE", "'return' needs an explicit return type on '%s'", c.fn.Name)
	t := types.UnitType
	if x.X != nil {
		t = c.value(x.X, noWant)
	}
	*c.exprRets = append(*c.exprRets, exprRet{t, x})
	return true
}

// checkExprReturns checks the returns exprBodyReturn took against the
// return type, ret, of a function, once its body infers it. A Nothing,
// of a body that only returns, needs to be written: fun f() = run {
// return 1 }.
func (c *Checker) checkExprReturns(rets []exprRet, ret types.Type) {
	for _, r := range rets {
		switch {
		case ret.K == types.Invalid || r.t.K == types.Invalid:
		case ret.K == types.Nothing && !ret.N && r.x.X != nil:
			c.errorf(syntax.StartPos(r.x.X), "RETURN_TYPE_MISMATCH", "return type mismatch: expected Nothing, actual %s", r.t)
		case ret.K == types.Nothing && !ret.N:
			c.errorf(r.x.P, "RETURN_TYPE_MISMATCH", "return type mismatch: expected Nothing, actual Unit")
		case r.x.X != nil:
			c.assignableExpr(r.t, ret, r.x.X, syntax.StartPos(r.x.X), "RETURN_TYPE_MISMATCH")
		case ret.K != types.Unit:
			c.errorf(r.x.P, "RETURN_TYPE_MISMATCH", "return type mismatch: expected %s, actual Unit", ret)
		}
	}
}

// implicitGetter reports whether d is the getter, with an expression body
// and no return type, of a property without a written type, whose type
// its initializer gives: var x = 1 get() = return 1 needs one to return.
func implicitGetter(d *syntax.FunDecl) bool {
	p := d.AccessorOf
	if p == nil || d.ExprBody == nil || d.Ret != nil || len(d.Params) > 0 {
		return false
	}
	pd, ok := p.Decl.(*syntax.PropDecl)
	return ok && pd.Getter == d && pd.Type == nil
}

// anonExprReturn reports a return from anonymous function f, if f has an
// expression body and no return type: fun() = return 1, as kotlinc's
// RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE.
func (c *Checker) anonExprReturn(f *syntax.Lambda, x *syntax.Jump) {
	if f != nil && f.Anon && f.AnonExpr && f.AnonRet == nil {
		c.errorf(x.P, "RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE", "'return' needs an explicit return type on the anonymous function")
	}
}
