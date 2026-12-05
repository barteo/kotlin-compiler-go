package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// sinceKotlinHidden reports whether f, a function of the program, is
// annotated @SinceKotlin with a version later than the API version, which
// hides it from calls as kotlinc's resolution does (UNRESOLVED_REFERENCE).
// As kotlinc, which reads @SinceKotlin before it evaluates constants,
// only a literal version counts: @SinceKotlin(CONST) hides nothing, and
// is reported by compilerRequiredLiteralArgs.
func (c *Checker) sinceKotlinHidden(f *types.FunSym) bool {
	d, ok := f.Decl.(*syntax.FunDecl)
	if !ok {
		return false
	}
	a := d.Find("", "SinceKotlin")
	if a == nil {
		return false
	}
	v, ok := a.Str("version")
	return ok && c.newerThanAPI(v)
}
