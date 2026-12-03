package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// jvmNameInValueClass reports @JvmName on a member of a value class,
// whose JVM names are mangled (INAPPLICABLE_JVM_NAME), as kotlinc's
// FirJvmNameChecker does for the members of an inline class that requires
// mangling: all of the program's. An override, or an accessor of an
// overridable property, is reported by jvmMemberAnnotations.
func (c *Checker) jvmNameInValueClass(d syntax.Decl, owner *types.ClassSym) {
	if owner == nil || !owner.Value {
		return
	}
	var as []*syntax.Annotation
	switch d := d.(type) {
	case *syntax.FunDecl:
		if renamesVirtual(d.Modifiers, owner) {
			return
		}
		as = append(as, d.Find("", "JvmName"))
	case *syntax.PropDecl:
		if overridable(d.Modifiers, owner) {
			return
		}
		as = append(as, d.Find("get", "JvmName"), d.Find("set", "JvmName"))
		for _, acc := range []*syntax.FunDecl{d.Getter, d.Setter} {
			if acc != nil {
				as = append(as, acc.Find("", "JvmName"))
			}
		}
	}
	for _, a := range as {
		if a != nil {
			c.errorf(a.P, "INAPPLICABLE_JVM_NAME", inapplicableJvmName)
		}
	}
}
