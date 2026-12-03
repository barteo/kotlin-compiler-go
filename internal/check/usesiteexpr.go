package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// useSiteOnExpr checks annotation a, of class cls, with a use-site
// target, on an expression or another statement, site, as kotlinc's
// FirExpressionAnnotationChecker: an annotation class that doesn't target
// expressions isn't applicable there, but on a control structure's block,
// and else the use-site target is an error
// (ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR,
// ForbidAnnotationsWithUseSiteTargetOnExpressions since 2.3).
func (c *Checker) useSiteOnExpr(a *syntax.Annotation, cls *types.ClassSym, site annotSite) {
	if !site.block && cls.Targets&types.TargetExpression == 0 {
		c.errorf(a.P, "WRONG_ANNOTATION_TARGET", "this annotation is not applicable to target '%s'", site.name)
		return
	}
	c.errorf(a.P, "ANNOTATION_WITH_USE_SITE_TARGET_ON_EXPRESSION_ERROR", "use-site targets are forbidden in annotations on expressions")
}

// blockAnnotations checks the annotations with use-site targets of b, a
// control structure's block (see syntax.UseSiteAnnotations).
func (c *Checker) blockAnnotations(b *syntax.Block) {
	if as, ok := c.file.Annotated[b]; ok {
		c.localAnnotations(as, blockSite)
	}
}
