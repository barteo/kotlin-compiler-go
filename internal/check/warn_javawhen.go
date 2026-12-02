package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// javaWhenNull warns of exhaustive when x, whose subject is of a
// platform type, that no branch handles null of: Java code may give it
// null, and then no branch matches (WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA,
// FirJavaWhenExhaustivenessWarningChecker). A subject that Java
// annotations kotlinc only warns by say is nullable is reported as
// UNEXHAUSTIVE_WHEN_BASED_ON_JAVA_ANNOTATIONS instead, and one they say
// isn't null not at all. A subject smart cast to not null isn't of a
// platform type, nor is a when (val x: T = e)'s.
func (c *Checker) javaWhenNull(x *syntax.When) {
	if x.Subject == nil || x.SubjType != nil || !c.coveredWhens[x] {
		return
	}
	t := x.Subject.Type()
	if !t.P || t.K == types.Invalid {
		return
	}
	for _, br := range x.Branches {
		if br.Else || br.Guard == nil && handlesNull(br.Conds) {
			return
		}
	}
	switch c.warnOfExpr(x.Subject) {
	case types.WarnNotNull:
	case types.WarnNullable:
		e := t.NonNull()
		e.N = true
		c.warnf(x.P, "UNEXHAUSTIVE_WHEN_BASED_ON_JAVA_ANNOTATIONS", "'when' expression over subject of type '%s' does not handle 'null'. Add a 'null' or 'else' branch.", e)
	default:
		c.warnf(x.P, "WHEN_SUBJECT_CAN_BE_NULL_IN_JAVA", "'when' subject of type '%s' can be null in Java, but null is not handled in any branch. Consider adding a 'null' branch.", t)
	}
}

// handlesNull reports whether a branch with the conditions conds matches
// a null subject, as kotlinc judges it: an equality to a value of type
// Nothing?, as null, or an is check of a nullable type.
func handlesNull(conds []syntax.WhenCond) bool {
	for _, cond := range conds {
		switch {
		case cond.Is:
			if cond.Target.N || cond.Target.P {
				return true
			}
		case cond.NotIs || cond.In || cond.NotIn || cond.X == nil:
		default:
			if ct := cond.X.Type(); ct.K == types.Null || isNullLit(cond.X) {
				return true
			}
		}
	}
	return false
}
