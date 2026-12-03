package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Type arguments that don't fit a typealias in a class literal.
//
// kotlinc 2.5 only warns of Yes2<Int, String>::class, for typealias
// Yes2<T> = String, whose expansion takes no type arguments, or of an
// array a class literal may name: WRONG_NUMBER_OF_TYPE_ARGUMENTS_IN_GET_CLASS_WARNING,
// an error from Kotlin 2.6 (ForbidUselessTypeArgumentsIn26,
// FirClassLiteralChecker.reportWrongNumberOfTypeArguments). Other
// typealiases keep WRONG_NUMBER_OF_TYPE_ARGUMENTS.

// getClassArgsWarning reports whether class literal ref::class names a
// typealias with a wrong number of type arguments of which kotlinc only
// warns, warns of them, and returns the typealias's expansion.
func (c *Checker) getClassArgsWarning(ref *syntax.TypeRef) (types.Type, bool) {
	if ref.Outer != nil || len(ref.Args) == 0 {
		return types.Type{}, false
	}
	a := c.lookupAlias(ref.Name)
	if a == nil || len(a.TypeParams) == len(ref.Args) {
		return types.Type{}, false
	}
	stars := make([]*syntax.TypeArg, len(a.TypeParams))
	for i := range stars {
		stars[i] = &syntax.TypeArg{P: ref.P, Variance: types.Star}
	}
	n := len(c.errs)
	t := c.resolveType(&syntax.TypeRef{P: ref.P, Name: ref.Name, Args: stars, Nullable: ref.Nullable})
	if len(c.errs) != n || t.K == types.Invalid || t.N {
		c.errs = c.errs[:n]
		return types.Type{}, false
	}
	if t.A.Len() > 0 && !(t.IsArray() && classLitArray(t)) {
		return types.Type{}, false
	}
	p := ref.P
	if ref.ArgsP.Line > 0 {
		p = ref.ArgsP
	}
	c.warnf(p, "WRONG_NUMBER_OF_TYPE_ARGUMENTS_IN_GET_CLASS_WARNING", "%s expected for 'typealias %s%s = %s'. This will become an error in language version 2.6. See: https://youtrack.jetbrains.com/issue/KTLC-390", countArgs(len(a.TypeParams)), a.Name, types.TypeParamsString(a.TypeParams), t)
	return t, true
}
