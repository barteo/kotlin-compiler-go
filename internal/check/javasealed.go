package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Java's sealed classes and interfaces, as K2 sees them in Kotlin 2.5.

// javaOpenSealed reports whether cls is a sealed Java class that isn't
// abstract, whose own instances, as its permitted subclasses', a when
// over it must cover: with ProperExhaustivenessCheckForJavaOpenSealedClass
// (on since 2.4) its subclasses alone don't make the when exhaustive, and
// it needs an is check of the class itself, or else.
func javaOpenSealed(cls *types.ClassSym) bool {
	return cls.JavaSealed && !cls.Abstract && !cls.Interface
}

// javaSealedCtorCall reports a call at p of a constructor of cls, a
// sealed abstract Java class, SEALED_CLASS_CONSTRUCTOR_CALL, and reports
// whether it did. One that isn't abstract can be instantiated, with
// AllowCallingJavaOpenSealedClassConstructor (on since 2.3).
func (c *Checker) javaSealedCtorCall(cls *types.ClassSym, p syntax.Pos) bool {
	if !cls.JavaSealed || !cls.Abstract || cls.Interface {
		return false
	}
	c.errorf(p, "SEALED_CLASS_CONSTRUCTOR_CALL", "sealed types cannot be instantiated")
	return true
}

// javaSealedInterface reports whether cls is a sealed Java interface,
// which isn't a functional interface to K2, whatever its methods: no
// lambda converts to it and it has no SAM constructor.
func javaSealedInterface(cls *types.ClassSym) bool {
	return cls.External && cls.JavaSealed && cls.Interface
}
