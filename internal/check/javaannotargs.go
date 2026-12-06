package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// javaPositionalArgs reports the positional arguments of annotation a of
// Java annotation class cls but those for its value method: Java names
// an annotation's other elements, and Kotlin does too, as it knows no
// order for them (POSITIONED_VALUE_ARGUMENT_FOR_JAVA_ANNOTATION).
//
// Kotlin 2.5 only warns of them (an error from 2.6, with
// EnforceMissingNamedArgumentsOnJavaAnnotation, KTLC-418) where K2 used to
// miss them: through a typealias, which aliased reports, and with the
// use-site targets get, set and setparam.
func (c *Checker) javaPositionalArgs(a *syntax.Annotation, cls *types.ClassSym, aliased func() bool) {
	if !javaAnnotation(cls) || !c.u.ext.kotlin {
		return // without the standard library, @Deprecated is Java's
	}
	args := make([]javaArg, len(a.Args))
	for i := range a.Args {
		arg := &a.Args[i]
		args[i] = javaArg{named: arg.Name != "", p: a.P}
		if len(arg.Toks) > 0 {
			args[i].p = arg.Toks[0].Pos
		}
	}
	warn := -1 // undecided
	c.javaPositional(cls, args, func() bool {
		if warn < 0 {
			warn = 0
			switch {
			case (a.Target == "get" || a.Target == "set" || a.Target == "setparam") && !a.Accessor:
				warn = 1
			case aliased():
				warn = 1
			}
		}
		return warn == 1
	})
}

// javaArg is an argument of a Java annotation, of an annotation entry or
// an instantiation: whether it is named, and where it is.
type javaArg struct {
	named bool
	p     syntax.Pos
}

// javaPositional reports the positional arguments args of Java annotation
// class cls that aren't its value method's, as the warning if warn says
// so, which it is asked only once there is one.
func (c *Checker) javaPositional(cls *types.ClassSym, args []javaArg, warn func() bool) {
	ps := c.annotationParams(cls)
	named := false
	for i, arg := range args {
		if arg.named {
			named = true
			continue
		}
		switch {
		case named:
			// A Java annotation's parameters have no order for a
			// positional argument after a named one to follow.
			c.errorf(arg.p, "MIXING_NAMED_AND_POSITIONAL_ARGUMENTS", "mixing named and positional arguments is not allowed")
		case len(ps) > 0 && ps[0].Name == "value" && (i == 0 || ps[0].Vararg):
		case warn():
			c.warnf(arg.p, "POSITIONED_VALUE_ARGUMENT_FOR_JAVA_ANNOTATION_WARNING", "only named arguments are available for Java annotations. This will become an error in language version 2.6. See: https://youtrack.jetbrains.com/issue/KTLC-418")
		default:
			c.errorf(arg.p, "POSITIONED_VALUE_ARGUMENT_FOR_JAVA_ANNOTATION", "only named arguments are available for Java annotations")
		}
	}
}

// javaAnnotation reports whether cls is a Java annotation class, whose
// parameters are its methods.
func javaAnnotation(cls *types.ClassSym) bool {
	return !cls.Annotation && cls.AnnotationParams == nil && len(cls.Ctors) == 0 && isJavaClass(cls)
}
