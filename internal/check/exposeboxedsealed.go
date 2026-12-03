package check

import "github.com/barteo/kotlin-compiler-go/internal/syntax"

// exposeBoxedSealedCtors reports @JvmExposeBoxed written on a constructor
// of sealed class d, primary or secondary, which Java can't call to
// inherit from the class (JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR).
// The annotation on the class itself only propagates to its
// constructors, which kotlinc doesn't judge.
func (c *Checker) exposeBoxedSealedCtors(d *syntax.ClassDecl) {
	if !d.Sealed {
		return
	}
	report := func(a *syntax.Annotation) {
		if a != nil {
			c.errorf(a.P, "JVM_EXPOSE_BOXED_CANNOT_EXPOSE_SEALED_CONSTRUCTOR", "'@JvmExposeBoxed' cannot expose a constructor of a sealed class: Java code cannot inherit from it.")
		}
	}
	report(d.CtorMods.Find("", "JvmExposeBoxed"))
	for _, sc := range d.Secondaries() {
		report(sc.Find("", "JvmExposeBoxed"))
	}
}
