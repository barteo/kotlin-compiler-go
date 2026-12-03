package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// arrayLiteralOutsideAnnotation reports collection literal x, [a, b],
// written outside an annotation's arguments and an annotation class's
// parameters' default values, which kotlinc 2.5 rejects: collection
// literals (CollectionLiterals) are experimental and off by default, and
// with ForbidArrayLiteralsInNonAnnotationContexts (since 2.4) its
// UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION is an error
// (FirUnsupportedCollectionLiteralWithArrayLiteralResolutionChecker). A
// literal passed to an annotation class's constructor called as a
// function, Ann([1]), is reported the same.
func (c *Checker) arrayLiteralOutsideAnnotation(x *syntax.Call) {
	if !x.Literal || c.annotDefault || c.annotArgs > 0 {
		return
	}
	p := x.Pos()
	for _, e := range c.errs {
		if e.Pos == p && e.Name == "UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR" {
			return
		}
	}
	c.errorf(p, "UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR", "array literals outside of annotations are unsupported")
	c.errorf(p, "UNSUPPORTED_FEATURE", "the feature \"collection literals\" is experimental and should be enabled explicitly. This can be done by supplying the compiler argument '-Xcollection-literals', but note that no stability guarantees are provided")
}
