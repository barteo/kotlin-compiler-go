package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// indyLambdaAnnotations warns of the RUNTIME-retention annotations of
// lambdas and anonymous functions compiled to invokedynamic, whose
// objects don't keep them (RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED,
// FirJvmIndyAnnotatedLambdaChecker): not of those inlined, which
// NON_SOURCE_ANNOTATION_ON_INLINED_LAMBDA_EXPRESSION reports, nor of
// suspend lambdas, which are always compiled to classes, nor of those
// annotated @JvmSerializableLambda, which asks for a class.
func (c *Checker) indyLambdaAnnotations() {
	for n, as := range c.file.Annotated {
		l, ok := n.(*syntax.Lambda)
		if !ok || l.Ref != nil || l.InlineArg || l.Suspend || l.SuspendMod {
			continue
		}
		var classes []*types.ClassSym
		serializable := false
		for i := range as {
			cls := c.lookupClass(as[i].Name)
			if cls != nil && cls.Name == "kotlin/jvm/JvmSerializableLambda" {
				serializable = true
			}
			classes = append(classes, cls)
		}
		if serializable {
			continue
		}
		for i, cls := range classes {
			if cls != nil && cls.Annotation && cls.Retention == types.RetentionRuntime {
				c.warnf(as[i].P, "RUNTIME_ANNOTATION_ON_LAMBDA_IS_NOT_RETAINED", "Annotation '%s' is not retained on the lambda instance at runtime, because the lambda is compiled to 'invokedynamic'. Annotate the lambda with '@JvmSerializableLambda' to generate a class for it and retain the annotation.", cls.DisplayName())
			}
		}
	}
}
