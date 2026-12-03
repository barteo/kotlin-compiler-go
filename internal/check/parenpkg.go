package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// parenthesizedPackage reports a package name in parentheses among the
// qualifiers of x, (kotlin.annotation).AnnotationTarget or
// (kotlin).annotation, which kotlinc 2.5 forbids
// (PARENTHESIZED_PACKAGE_QUALIFIER_ERROR,
// ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier), once.
func (c *Checker) parenthesizedPackage(x *syntax.Member) {
	for e := x.X; ; {
		grouped := false
		var next syntax.Expr
		switch q := e.(type) {
		case *syntax.Ident:
			grouped = q.Grouped
		case *syntax.Member:
			grouped, next = q.Grouped, q.X
		default:
			return
		}
		if grouped {
			if id, ok := e.(*syntax.Ident); ok && c.hasAnnotations(id) && c.lookupClass(id.Name) == nil {
				// (@A kotlin).annotation: an annotated expression,
				// which a package name can't be.
				c.unresolvedOnce(id.P, id.Name)
				return
			}
			if name := c.qualifiedName(e); c.packageName(name) && c.lookupClass(name) == nil {
				p := syntax.StartPos(e)
				if !slices.ContainsFunc(c.errs, func(o *syntax.Error) bool {
					return o.Pos == p && o.Name == "PARENTHESIZED_PACKAGE_QUALIFIER_ERROR"
				}) {
					c.errorf(p, "PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "wrapping package qualifiers in parentheses is not allowed")
				}
			}
			return
		}
		if next == nil {
			return
		}
		e = next
	}
}

// hasAnnotations reports whether the parser recorded annotations of x, in
// a body or in an annotation's argument.
func (c *Checker) hasAnnotations(x syntax.Expr) bool {
	if _, ok := c.file.Annotated[x]; ok {
		return true
	}
	return c.argAnnotated[x]
}

// unresolvedOnce reports name at p as an UNRESOLVED_REFERENCE, unless it
// is reported there already.
func (c *Checker) unresolvedOnce(p syntax.Pos, name string) {
	if !slices.ContainsFunc(c.errs, func(o *syntax.Error) bool {
		return o.Pos == p && o.Name == "UNRESOLVED_REFERENCE"
	}) {
		c.errorf(p, "UNRESOLVED_REFERENCE", "unresolved reference: %s", name)
	}
}
