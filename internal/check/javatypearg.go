package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// strictJavaTypeArg returns t, parameter type raw substituted with sub,
// the call's explicit type arguments, but where raw is the use of a Java
// method's type parameter whose only bound is Object annotated nullable,
// <E extends @Nullable Object> bar(E e), with that type argument as it is
// written, not made flexible: K2 makes an explicit type argument
// flexible only for a parameter with a flexible bound, so bar<T>(null)
// for a T : Any is ARGUMENT_TYPE_MISMATCH, though bar<T?>(null) and
// bar(null) aren't.
func strictJavaTypeArg(raw, t types.Type, tparams []*types.TypeParamSym, sub types.Subst, explicit bool) types.Type {
	if !explicit || raw.K != types.TypeParam || !raw.P {
		return t
	}
	p := raw.Param()
	if !p.JavaNullableBound || !slices.Contains(tparams, p) {
		return t
	}
	a, ok := sub[p]
	if !ok || a.V != types.Inv || a.T.P || a.T.K == types.Invalid {
		return t
	}
	return a.T
}
