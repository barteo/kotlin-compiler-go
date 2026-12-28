package check

import "github.com/barteo/kotlin-compiler-go/internal/syntax"

// repeatRank orders the annotations of a property that land on its
// accessors' elements (target get, set or setparam) as kotlinc lists
// them on the element, of which FirRepeatableAnnotationChecker reports
// the later of two: those written on a default accessor, @A get, first,
// then those moved from the property by an explicit use-site target,
// then those of @all:, then those written on an accessor with a body,
// @A get() = x. On a field, those of @field: come first, then those
// without a use-site target, then those of @all:. On the other elements,
// the order is the source's.
func (c *Checker) repeatRank(a *syntax.Annotation, target string) int {
	body := false
	switch target {
	case "field":
		switch a.Target {
		case "":
			return 1
		case "all":
			return 2
		}
		return 0
	case "get":
		body = c.accessorBodies[0]
	case "set", "setparam":
		body = c.accessorBodies[1]
	default:
		return 0
	}
	switch {
	case a.Accessor && body:
		return 3
	case a.Accessor:
		return 0
	case a.Target == "all":
		return 2
	}
	return 1
}

// laterRepeat returns the later of a, just seen, and prev, seen before
// it (nil if none), on the element of target, in kotlinc's order.
func (c *Checker) laterRepeat(a, prev *syntax.Annotation, target string) *syntax.Annotation {
	if prev != nil && c.repeatRank(prev, target) > c.repeatRank(a, target) {
		return prev
	}
	return a
}

// repeatedAt reports REPEATED_ANNOTATION on the later of annotations a
// and prev, of the same class on the element of target, and returns it:
// @get:A on a property whose default getter is annotated @A, on the
// property's.
func (c *Checker) repeatedAt(a, prev *syntax.Annotation, target string) *syntax.Annotation {
	at := c.laterRepeat(a, prev, target)
	c.errorf(at.P, "REPEATED_ANNOTATION", "this annotation is not repeatable")
	return at
}
