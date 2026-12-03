package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// reifiedIntersection reports t, inferred for reified type parameter tp,
// if it is an intersection type, A & B, which has no class of its own:
// kotlinc's TYPE_INTERSECTION_AS_REIFIED, an error since Kotlin 2.4
// (ProhibitIntersectionReifiedTypeParameter). A definitely non-null or
// flexible one is reifiedDeprecated's. It reports whether it did.
func (c *Checker) reifiedIntersection(pos syntax.Pos, tp string, t types.Type) bool {
	if !t.IsIntersection() || t.D || t.P {
		return false
	}
	c.errorf(pos, "TYPE_INTERSECTION_AS_REIFIED_ERROR", "type argument for reified type parameter '%s' was inferred to the intersection of [%s]. Reification of an intersection type results in the common supertype being used. This may lead to subtle issues and an explicit type argument is encouraged", tp, intersectedNames(t))
	return true
}

// intersectedNames renders the components of intersection t as kotlinc's
// diagnostics list them: 'A' & 'T (of fun <T> f) & Any'.
func intersectedNames(t types.Type) string {
	var names []string
	for _, b := range t.Param().Bounds {
		names = append(names, "'"+ownedTypeString(b)+"'")
	}
	return strings.Join(names, " & ")
}

// ownedTypeString renders t as kotlinc's diagnostics do, a type parameter
// with the declaration it is of: T (of fun <T> f), T (of class Box<T>).
func ownedTypeString(t types.Type) string {
	if !t.IsParam() || t.IsIntersection() {
		return t.String()
	}
	p := t.Param()
	var owner string
	switch o := p.Owner.(type) {
	case *types.FunSym:
		owner = "fun " + typeParamList(o.TypeParams) + " " + o.Name
	case *types.ClassSym:
		owner = "class " + o.DisplayName() + typeParamList(o.TypeParams)
	default:
		return t.String()
	}
	s := p.Name + " (of " + owner + ")"
	switch {
	case t.D:
		s += " & Any"
	case t.N:
		s += "?"
	}
	return s
}

// typeParamList renders type parameters as a declaration lists them:
// <K : Comparable<K>, in V>.
func typeParamList(tps []*types.TypeParamSym) string {
	if len(tps) == 0 {
		return ""
	}
	var parts []string
	for _, tp := range tps {
		s := tp.Name
		if tp.Var != types.Inv {
			s = tp.Var.String() + " " + s
		}
		if len(tp.Bounds) == 1 && !isNullableAny(tp.Bounds[0]) {
			s += " : " + tp.Bounds[0].String()
		}
		parts = append(parts, s)
	}
	return "<" + strings.Join(parts, ", ") + ">"
}

func isNullableAny(t types.Type) bool { return t.K == types.Any && t.N }
