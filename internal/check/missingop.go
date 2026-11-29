package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// missingOpFuns maps the binary operators that call a function to it, for
// missingOperand.
var missingOpFuns = map[syntax.Kind]string{
	syntax.PLUS: "plus", syntax.MINUS: "minus", syntax.STAR: "times", syntax.SLASH: "div", syntax.PERCENT: "rem",
	syntax.RANGE: "rangeTo", syntax.RANGE_LT: "rangeUntil", syntax.IN: "contains", syntax.NOT_IN: "contains",
	syntax.LT: "compareTo", syntax.GT: "compareTo", syntax.LE: "compareTo", syntax.GE: "compareTo",
}

// missingOperand checks x, a binary operator that calls a function, if a
// syntax error left one of its operands out (File.MissingOperands), and
// reports whether it did. As K2 resolves the call: with its receiver
// missing, the operator is unresolved, a + or ~/ b; with its argument
// missing, the function is looked for on the receiver, as for arg + of a
// class with no plus.
func (c *Checker) missingOperand(x *syntax.Binary) (types.Type, bool) {
	name, ok := missingOpFuns[x.Op]
	if !ok || !c.file.MissingOperands[x.X] && !c.file.MissingOperands[x.Y] {
		return types.Type{}, false
	}
	recv, arg := x.X, x.Y
	if x.Op == syntax.IN || x.Op == syntax.NOT_IN {
		recv, arg = x.Y, x.X // b.contains(a)
	}
	if c.file.MissingOperands[recv] {
		c.errorf(x.P, "UNRESOLVED_REFERENCE", "unresolved reference: %s", x.Op)
		c.value(arg, noWant)
		return types.InvalidType, true
	}
	m := &syntax.Member{X: recv, Name: name}
	m.P = x.P
	call := &syntax.Call{Fun: m, Args: []syntax.Expr{arg}}
	call.P = x.P
	c.expr(call, noWant)
	return types.InvalidType, true
}
