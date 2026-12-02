package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// accessorTargets warns of the annotations of member property name, with
// modifiers m, that target an accessor the property doesn't get: kotlinc
// writes none for a private property's default accessors, nor for a
// const or @JvmField property's (ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR,
// FirJvmAnnotationsTargetNonExistentAccessorChecker). getter and setter
// tell whether the accessors have bodies, and delegated whether the
// property is delegated. It is called once the annotations are checked,
// so that those class files keep have their classes.
func (c *Checker) accessorTargets(name string, m *syntax.Modifiers, getter, setter, delegated bool) {
	if m.Visibility != syntax.Private && !m.Const && m.Find("", "JvmField") == nil {
		return
	}
	if getter && setter || delegated {
		return
	}
	for _, a := range m.Annotations {
		if a.Class == nil {
			continue // SOURCE retention, or not an annotation
		}
		if a.Target == "get" && !getter || (a.Target == "set" || a.Target == "setparam") && !setter {
			c.warnf(a.P, "ANNOTATION_TARGETS_NON_EXISTENT_ACCESSOR", "An accessor will not be generated for '%s', so the annotation will not be written to the class file.", name)
		}
	}
}
