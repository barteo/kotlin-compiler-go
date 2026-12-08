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

// sinceKotlinClassVersion returns the @SinceKotlin version of cls, a
// class of the program, if it is later than the API version, or "": as
// K2's FutureApiDeprecationInfo, resolution skips such an object, and
// uses it only if it finds nothing else (API_NOT_AVAILABLE). Only a
// literal version counts, as for functions (see sinceKotlinHidden).
func (c *Checker) sinceKotlinClassVersion(cls *types.ClassSym) string {
	if cls == nil {
		return ""
	}
	d, ok := cls.Decl.(*syntax.ClassDecl)
	if !ok {
		return ""
	}
	a := d.Find("", "SinceKotlin")
	if a == nil {
		return ""
	}
	if v, ok := a.Str("version"); ok && c.newerThanAPI(v) {
		return v
	}
	return ""
}

// sinceKotlinClassHidden reports whether cls is a class of the program
// whose @SinceKotlin version is later than the API version.
func (c *Checker) sinceKotlinClassHidden(cls *types.ClassSym) bool {
	return c.sinceKotlinClassVersion(cls) != ""
}
