package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// parenthesizedPackage reports a package name in parentheses among the
// qualifiers of x, a member read or the callee of a call,
// (kotlin.annotation).AnnotationTarget, (kotlin).annotation or
// (p1.p2).foo(), which kotlinc 2.5 forbids
// (PARENTHESIZED_PACKAGE_QUALIFIER_ERROR,
// ForbidAnnotationsTypeArgumentsAndParenthesesForPackageQualifier), once.
// A class qualifier in parentheses, ((p1.p2).Outer).Nested, is looked
// into. The annotations of a qualifier in parentheses, (@A p1.C).D, are
// checked, as no check of an expression reaches them.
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
			if name := c.qualifiedName(e); c.hasAnnotations(e) && c.file.Annotated != nil && (c.packageName(name) || c.lookupClass(name) != nil) {
				// A qualifier's, which no check of a value reaches.
				c.annotatedExpr(e)
			}
			if id, ok := e.(*syntax.Ident); ok && c.hasAnnotations(id) && c.lookupClass(id.Name) == nil && c.packageName(id.Name) {
				// (@A kotlin).annotation: an annotated expression,
				// which a package name can't be.
				c.unresolvedOnce(id.P, id.Name)
				return
			}
			if m, ok := e.(*syntax.Member); ok && c.hasAnnotations(m) && c.annotatedPackage(m) {
				return // (@A p1.p2).p3: p2 isn't a value
			}
			if name := c.qualifiedName(e); c.packageName(name) && c.lookupClass(name) == nil {
				p := syntax.StartPos(e)
				if !slices.ContainsFunc(c.errs, func(o *syntax.Error) bool {
					return o.Pos == p && o.Name == "PARENTHESIZED_PACKAGE_QUALIFIER_ERROR"
				}) {
					c.errorf(p, "PARENTHESIZED_PACKAGE_QUALIFIER_ERROR", "wrapping package qualifiers in parentheses is not allowed")
				}
				return
			}
		}
		if next == nil {
			return
		}
		e = next
	}
}

// annotatedPackage reports x, an annotated package name, @A p1.p2, as
// kotlinc does: an annotated expression, whose last name isn't a value
// (UNRESOLVED_REFERENCE), not a package qualifier.
func (c *Checker) annotatedPackage(x *syntax.Member) bool {
	if name := c.qualifiedName(x); !c.packageName(name) || c.lookupClass(name) != nil {
		return false
	}
	c.unresolvedOnce(x.P, x.Name)
	return true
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
