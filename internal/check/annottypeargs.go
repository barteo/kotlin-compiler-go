package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// annotationTypeArgs resolves the explicit type arguments of annotation
// a, @A<T>(..), which its arguments use only in collection literals (see
// literalAnnotations), and reports those that don't resolve
// (UNRESOLVED_REFERENCE), with which kotlinc finds no applicable
// constructor of the annotation class (INAPPLICABLE_CANDIDATE), as of
// @Deprecated<Unresolved>("") of a generic annotation class Deprecated.
// They are resolved where the annotation's class is (annotationClassOf):
// those on a member of class owner, or its parameters, see its nested
// classes.
func (c *Checker) annotationTypeArgs(a *syntax.Annotation, owner *types.ClassSym, site annotSite, local bool) {
	if len(a.TypeArgs) == 0 {
		return
	}
	saved := c.lookupCls
	if !local && c.cls == nil && c.scope == nil {
		c.lookupCls = annotationScope(owner, c.lookupCls, site)
	}
	defer func() { c.lookupCls = saved }()
	unresolved := false
	for _, ta := range a.TypeArgs {
		if ta.Type == nil {
			continue
		}
		n := len(c.errs)
		c.resolveType(ta.Type)
		for _, e := range c.errs[n:] {
			unresolved = unresolved || e.Name == "UNRESOLVED_REFERENCE"
		}
	}
	if unresolved {
		c.errorf(annotationNamePos(a), "INAPPLICABLE_CANDIDATE", "inapplicable candidate(s): %s", a.Name)
	}
}
