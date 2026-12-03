package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// valueRecursionViaTypeParams reports the parameter of value class d, of
// type t, that is a type parameter bounded, directly or through other
// type parameters, by d itself, as T of value class V<T : V<T>>(val x: T)
// (VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR, Kotlin 2.5's
// ForbidValueClassRecursionViaTypeParameters). kotlinc's
// getValueClassTypeRecursionType takes the least upper bound of the
// type parameter for its class.
func (c *Checker) valueRecursionViaTypeParams(d *syntax.ClassDecl, t types.Type) {
	if t.K != types.TypeParam || d.CtorParams[0].Type == nil {
		return
	}
	seen := map[*types.TypeParamSym]bool{}
	for t.K == types.TypeParam {
		p := t.Param()
		if seen[p] || len(p.Bounds) == 0 {
			return
		}
		seen[p] = true
		t = p.Bounds[0]
	}
	if t.K == types.Class && t.C == d.Sym {
		c.errorf(d.CtorParams[0].Type.P, "VALUE_CLASS_CANNOT_BE_RECURSIVE_VIA_TYPE_PARAMETERS_ERROR", "Value class cannot be recursive.")
	}
}
