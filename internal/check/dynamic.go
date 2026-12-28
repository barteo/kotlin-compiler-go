package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// dynamicRecvCall checks call x of simple name id whose nearest implicit
// receiver is of Kotlin/JS's dynamic type, the receiver of fun
// dynamic.f(), and reports true if it did. As K2's dynamic scope, that
// receiver has a member of every name, which takes any arguments, so the
// call is its, before the members of the receivers outside and the
// top-level functions, unless a local variable or function has the name:
// its arguments are checked, and only a named argument passed twice
// makes it inapplicable (ARGUMENT_PASSED_TWICE), among the other
// candidates of the name (NONE_APPLICABLE) if there are some.
func (c *Checker) dynamicRecvCall(x *syntax.Call, id *syntax.Ident) bool {
	if len(c.recvs) == 0 || !isDynamic(c.recvs[len(c.recvs)-1].sym.Type) {
		return false
	}
	if _, _, isVar := c.scope.lookup(id.Name); isVar {
		return false
	}
	if fs, _ := c.scope.findFunsFor(id.Name, func([]*types.FunSym) bool { return true }); len(fs) > 0 {
		return false
	}
	others := false
	if argPassedTwice(x) >= 0 {
		others = len(c.topFuns(id.Name)) > 0
		if c.cls != nil {
			// and the class's Java methods, and one the class can't see
			others = others || len(c.javaMethods(c.cls, id.Name)) > 0 || hiddenMethod(c.cls, id.Name, false) != nil
		}
	}
	c.dynamicArgs(x, id.Name, id.P, others)
	return true
}

// dynamicMemberCall checks call x of fn.Name on a receiver of the
// dynamic type, d.f(x), whose member it is, as dynamicRecvCall's. Among
// the call's candidates are the receiver's own, so a named argument
// passed twice makes none applicable.
func (c *Checker) dynamicMemberCall(x *syntax.Call, fn *syntax.Member) types.Type {
	c.dynamicArgs(x, fn.Name, fn.P, true)
	return dynamicType
}

// argPassedTwice returns the index of the first argument of call x
// named as one before it, or -1.
func argPassedTwice(x *syntax.Call) int {
	seen := map[string]bool{}
	for i := range x.Args {
		if name := x.Name(i); name != "" {
			if seen[name] {
				return i
			}
			seen[name] = true
		}
	}
	return -1
}

// dynamicArgs checks the arguments of dynamic call x of name, which only a
// named argument passed twice makes inapplicable (ARGUMENT_PASSED_TWICE):
// with others, among the name's other candidates (NONE_APPLICABLE).
func (c *Checker) dynamicArgs(x *syntax.Call, name string, p syntax.Pos, others bool) {
	if twice := argPassedTwice(x); twice >= 0 {
		if others {
			c.errorf(p, "NONE_APPLICABLE", "none of the following candidates is applicable: the dynamic call %s and its other candidates", name)
		} else {
			c.errorf(p, "INAPPLICABLE_CANDIDATE", "inapplicable candidate: the dynamic call %s", name)
		}
		c.errorf(x.Args[twice].Pos(), "ARGUMENT_PASSED_TWICE", "an argument is already passed for this parameter: %s", x.Name(twice))
	}
	c.args(x, nil)
	x.SetType(dynamicType)
}

// isIndex reports whether x is an indexed access, a[i].
func isIndex(x syntax.Expr) bool {
	_, ok := x.(*syntax.Index)
	return ok
}
