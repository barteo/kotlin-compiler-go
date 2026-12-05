package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// A nullable mark on the left side of a reference to an object's member.
//
// K2 resolves X?::m, for a class X with a companion object that has an
// m or for an object X, as X::m: a reference bound to the object, not
// one whose receiver is an X?. It warns of the ? there
// (INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC, a warning
// until ProhibitCallableReferencesToStaticsWithTypeArgumentsOrNullMarkInLhs):
// String?::hashCode is String.Companion's hashCode.

// nullableObjectLHS returns the expression naming the object that
// reference r, X?::m, is bound to, with the warning reported, or nil if
// r isn't one: its left side isn't a nullable class name without type
// arguments, or names neither an object nor a class whose companion has
// a callable m.
func (c *Checker) nullableObjectLHS(r *syntax.CallableRef) syntax.Expr {
	ref := r.Type
	if ref == nil || !ref.Nullable || len(ref.Args) > 0 || ref.Outer != nil || ref.Name == "" {
		return nil
	}
	name := ref.Name
	switch cls := c.lookupClass(ref.Name); {
	case cls != nil && ensured(cls).Object:
	case cls != nil && cls.Companion != nil && c.hasCallable(cls.Companion, r.Name):
	case cls == nil && c.lookupAlias(ref.Name) == nil:
		// A built-in type's companion: String.Companion.
		name = strings.TrimPrefix(name, "kotlin.")
		obj := c.builtinCompanion(name)
		if obj == nil || !c.hasCallable(obj, r.Name) || name != ref.Name && (c.lookupClass(name) != nil || c.lookupAlias(name) != nil) {
			return nil
		}
	default:
		return nil
	}
	c.warnf(ref.P, "INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING",
		"qualifiers in left-hand side of bound callable reference cannot have type arguments or '?'. This will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-84956")
	return qualifiedExpr(name, ref.P)
}

// staticQualifierLHS reports the ? or type arguments on the left side of
// reference r, X?::m or X<*>::m, to a static member m of Java class
// static: K2 resolves X there as a qualifier, without them
// (INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING).
// A reference that may name an instance method of X isn't one.
func (c *Checker) staticQualifierLHS(r *syntax.CallableRef, static *types.ClassSym) {
	ref := r.Type
	if !ref.Nullable && len(ref.Args) == 0 {
		return
	}
	if c.staticFieldOf(static, r.Name) == nil {
		if len(javaStatics(static, r.Name)) == 0 {
			return
		}
		for _, f := range c.javaMethods(static, r.Name) {
			if !f.Static {
				return
			}
		}
	}
	c.warnf(ref.P, "INVALID_QUALIFIER_IN_LHS_OF_CALLABLE_REFERENCE_TO_STATIC_WARNING",
		"qualifiers in left-hand side of callable reference to static cannot have type arguments or '?'. This will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-84956")
}

// javaQualifier returns the expression that names Java class cls as a
// qualifier, by its own name, which an alias of it isn't: a.b.C.Nested.
func javaQualifier(cls *types.ClassSym, p syntax.Pos) syntax.Expr {
	return qualifiedExpr(strings.NewReplacer("/", ".", "$", ".").Replace(cls.Name), p)
}
