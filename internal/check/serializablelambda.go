package check

import "github.com/barteo/kotlin-compiler-go/internal/syntax"

// serializableLambdaAnnotations checks where @JvmSerializableLambda is
// written on expressions, as kotlinc's FirJvmSerializableLambdaChecker:
// only on a lambda or an anonymous function (WRONG_ANNOTATION_TARGET of
// another expression, whose target EXPRESSION the annotation class has),
// and not on one that is inlined, passed for an inline or crossinline
// parameter of an inline function
// (JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR,
// ForbidJvmSerializableLambdaOnInlinedFunctionLiterals since 2.3). The
// annotation on a declaration is reported by annotationTarget.
func (c *Checker) serializableLambdaAnnotations() {
	for n, as := range c.file.Annotated {
		if _, ok := n.(syntax.Expr); !ok {
			continue
		}
		l, _ := n.(*syntax.Lambda)
		for i := range as {
			a := &as[i]
			if a.Target != "" {
				continue
			}
			cls := c.lookupClass(a.Name)
			if cls == nil || cls.Name != "kotlin/jvm/JvmSerializableLambda" {
				continue
			}
			switch {
			case l == nil || l.Ref != nil:
				c.errorf(a.P, "WRONG_ANNOTATION_TARGET", "This annotation is not applicable to target 'expression'. Applicable targets: lambda expression")
			case l.InlineArg:
				c.errorf(a.P, "JVM_SERIALIZABLE_LAMBDA_ON_INLINED_FUNCTION_LITERALS_ERROR", "'@JvmSerializableLambda' is not applicable to inlined function literals.")
			}
		}
	}
}

// serializableLambda reports whether lambda x is annotated
// @JvmSerializableLambda.
func (c *Checker) serializableLambda(x *syntax.Lambda) bool {
	for _, a := range c.file.Annotated[x] {
		if a.Target != "" {
			continue
		}
		if cls := c.lookupClass(a.Name); cls != nil && cls.Name == "kotlin/jvm/JvmSerializableLambda" {
			return true
		}
	}
	return false
}
