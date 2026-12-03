package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// unresolvedAnnotationTargets drops from the targets of the program's
// annotation classes those of the arguments of their @Target that don't
// resolve to an AnnotationTarget entry, which kotlinc's
// FirAnnotationHelpers skips: one with type arguments on its qualifier,
// kotlin<Int>.annotation.AnnotationTarget.FIELD, or one whose qualifier
// starts with an annotated package name in parentheses,
// (@A kotlin).annotation.(...), which isn't an expression. An annotation class whose arguments are all
// such has no targets, and each use of it is a WRONG_ANNOTATION_TARGET.
// declaredAnnotation read the targets from the arguments' names alone.
func (c *Checker) unresolvedAnnotationTargets() {
	saved := c.lookupCls
	defer func() { c.lookupCls = saved }()
	for _, d := range c.classes {
		if !d.Annotation || d.Sym == nil {
			continue
		}
		c.lookupCls = d.Sym.Outer
		for i := range d.Annotations {
			a := &d.Annotations[i]
			if a.Target != "" || a.Name != "Target" && a.Name != "kotlin.annotation.Target" {
				continue
			}
			var names []string
			dropped := false
			for _, arg := range a.Args {
				if c.unresolvedTargetArg(arg.Toks) {
					dropped = true
					continue
				}
				for _, t := range arg.Toks {
					if t.Kind == syntax.IDENT {
						names = append(names, t.Text)
					}
				}
			}
			if dropped {
				d.Sym.Targets &= types.KotlinTargets(names)
			}
		}
	}
}

// unresolvedTargetArg reports whether toks, an argument of @Target, can't
// resolve to an AnnotationTarget entry (see unresolvedAnnotationTargets).
func (c *Checker) unresolvedTargetArg(toks []syntax.Token) bool {
	for _, t := range toks {
		if t.Kind == syntax.LT {
			return true
		}
	}
	if len(toks) == 0 || toks[0].Kind != syntax.LPAREN {
		return false
	}
	// (@A @B name).rest: name, past the annotations, alone in the
	// parentheses, which must be a class to be an expression.
	// Without annotations, (kotlin).annotation.(...) is a package
	// qualifier, which kotlinc resolves, if with an error
	// (PARENTHESIZED_PACKAGE_QUALIFIER).
	var inner []syntax.Token
	annotated := false
	for j := 1; j < len(toks) && toks[j].Kind != syntax.RPAREN; j++ {
		if toks[j].Kind == syntax.AT && j+1 < len(toks) && toks[j+1].Kind == syntax.IDENT {
			annotated = true
			j++
			continue
		}
		inner = append(inner, toks[j])
	}
	return annotated && len(inner) == 1 && inner[0].Kind == syntax.IDENT && c.lookupClass(inner[0].Text) == nil
}
