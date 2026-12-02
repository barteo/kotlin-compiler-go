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
// type is its return type, if it is in an inline lambda of the body. It
// is an error as of Kotlin 2.5, as one in the body itself
// (RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_AND_IMPLICIT_TYPE; 2.4 warned,
// RETURN_IN_FUNCTION_WITH_EXPRESSION_BODY_WARNING), but kotlinc still
// takes it to return a value of the type the body infers, which it
// doesn't take part in: test2() = run { ... return { "1" }; { "2" } }
// returns a () -> String.
func (c *Checker) exprBodyReturn(x *syntax.Jump) bool {
	if c.exprRets == nil || len(c.lambdas) <= c.base {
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
// return type, ret, of function fn, once its body infers it. A Nothing,
// of a body that only returns, needs to be written: fun f() = run {
// return 1 }.
func (c *Checker) checkExprReturns(rets []exprRet, ret types.Type, fn string) {
	for _, r := range rets {
		switch {
		case ret.K == types.Invalid || r.t.K == types.Invalid:
		case ret.K == types.Nothing && !ret.N:
			c.errorf(r.x.P, "RETURN_TYPE_MISMATCH", "'return' needs an explicit return type on '%s'", fn)
		case r.x.X != nil:
			c.assignableExpr(r.t, ret, r.x.X, syntax.StartPos(r.x.X), "RETURN_TYPE_MISMATCH")
		case ret.K != types.Unit:
			c.errorf(r.x.P, "RETURN_TYPE_MISMATCH", "return type mismatch: expected %s, actual Unit", ret)
		}
	}
}
