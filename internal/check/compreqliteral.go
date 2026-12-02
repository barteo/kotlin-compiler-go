package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// compilerRequiredLiteralParams are the parameters of the annotations
// kotlinc reads before it evaluates constants that take only literals,
// by the annotation class's internal name: the LiteralParameters of its
// requiredAnnotationsWithArguments for the JVM, in order.
var compilerRequiredLiteralParams = map[string][]string{
	"kotlin/SinceKotlin":           {"version"},
	"kotlin/DeprecatedSinceKotlin": {"warningSince", "errorSince", "hiddenSince"},
	"kotlin/jvm/JvmName":           {"name"},
}

// compilerRequiredLiteralArgs reports the arguments of annotation a, of
// class cls, that must be literals but aren't, as a constant's name
// (COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR,
// ForbidNonLiteralStringArgumentsForCompilerRequiredAnnotationParameters
// since 2.5).
func (c *Checker) compilerRequiredLiteralArgs(a *syntax.Annotation, cls *types.ClassSym) {
	for i, name := range compilerRequiredLiteralParams[cls.Name] {
		arg := a.Arg(i, name)
		if arg == nil || arg.X != nil || len(arg.Toks) == 0 || literalArg(arg.Toks) {
			continue
		}
		c.errorf(arg.Toks[0].Pos, "COMPILER_REQUIRED_ANNOTATION_ARGUMENT_MUST_BE_LITERAL_ERROR", "The argument passed for parameter '%s' must be a literal: it can be requested before constant expressions are evaluated.", name)
	}
}

// literalArg reports whether the tokens of an annotation's argument are a
// literal, perhaps in parentheses: a string without templates or another
// single literal token.
func literalArg(toks []syntax.Token) bool {
	for len(toks) >= 3 && toks[0].Text == "(" && toks[len(toks)-1].Text == ")" {
		toks = toks[1 : len(toks)-1]
	}
	if len(toks) != 1 {
		return false
	}
	t := toks[0]
	switch t.Kind {
	case syntax.STRING:
		for _, p := range t.Parts {
			if p.IsExpr {
				return false
			}
		}
		return true
	case syntax.INT, syntax.DOUBLE, syntax.FLOAT, syntax.UNSIGNED, syntax.CHAR, syntax.TRUE, syntax.FALSE:
		return true
	}
	return false
}
