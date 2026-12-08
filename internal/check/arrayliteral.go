package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
	"strings"
)

// arrayLiteralOutsideAnnotation reports collection literal x, [a, b],
// written outside an annotation's arguments and an annotation class's
// parameters' default values, which kotlinc 2.5 rejects: collection
// literals (CollectionLiterals) are experimental and off by default, and
// with ForbidArrayLiteralsInNonAnnotationContexts (since 2.4) its
// UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION is an error
// (FirUnsupportedCollectionLiteralWithArrayLiteralResolutionChecker). A
// literal passed to an annotation class's constructor called as a
// function, Ann([1]), is reported the same.
func (c *Checker) arrayLiteralOutsideAnnotation(x *syntax.Call) {
	if !x.Literal || c.annotDefault || c.annotArgs > 0 {
		return
	}
	p := x.Pos()
	for _, e := range c.errs {
		if e.Pos == p && e.Name == "UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR" {
			return
		}
	}
	c.errorf(p, "UNSUPPORTED_ARRAY_LITERAL_OUTSIDE_OF_ANNOTATION_ERROR", "array literals outside of annotations are unsupported")
	c.errorf(p, "UNSUPPORTED_FEATURE", "the feature \"collection literals\" is experimental and should be enabled explicitly. This can be done by supplying the compiler argument '-Xcollection-literals', but note that no stability guarantees are provided")
}

// legacyNestedLiterals checks the array literals spread into, or passed
// as the elements of, the array factory calls that annotation argument
// top, for a parameter of type t, is made of, as kotlinc checks them
// with neither CollectionLiterals nor
// CollectionLiteralsBasedAnnotationResolution, the defaults: such a
// literal is an Array, which a primitive or unsigned array's factory
// doesn't take, as *[1, 2] of intArrayOf(*[1, 2]), and, in a nested
// arrayOf call, has no expected type: its unqualified enum entries don't
// resolve, and an empty one is an Array<Any>. It reports whether there
// was no error.
func (c *Checker) legacyNestedLiterals(top syntax.Expr, t types.Type) bool {
	if c.clAnnotationResolution() {
		return true
	}
	ok, empty := true, false
	var walk func(x syntax.Expr, depth int)
	walk = func(x syntax.Expr, depth int) {
		if sp, spread := x.(*syntax.Spread); spread {
			x = sp.X
		}
		call, isCall := x.(*syntax.Call)
		if !isCall || call.Literal || !syntax.IsArrayOf(call) {
			return
		}
		name := arrayFactoryName(call)
		for i, a := range call.Args {
			named := i < len(call.Names) && call.Names[i] == "elements"
			sp, spread := a.(*syntax.Spread)
			inner := a
			if spread {
				inner = sp.X
			}
			if !spread && !named {
				continue
			}
			lit, isLit := inner.(*syntax.Call)
			if !isLit || !lit.Literal {
				walk(inner, depth+1)
				continue
			}
			switch {
			case name != "arrayOf" && name != "emptyArray":
				arr, elem := legacyFactoryTypes(name)
				if len(lit.Args) == 0 {
					elem = "Any"
				}
				c.errorf(lit.P, "ARGUMENT_TYPE_MISMATCH", "argument type mismatch: actual type is Array<%s> but %s was expected", elem, arr)
				ok = false
			case depth == 0:
			case len(lit.Args) == 0:
				empty = true
			default:
				bad := false
				for _, e := range lit.Args {
					if id, isID := e.(*syntax.Ident); isID && !c.resolvesAlone(id) {
						c.errorf(id.P, "UNRESOLVED_REFERENCE", "unresolved reference: %s", id.Name)
						bad = true
					}
				}
				if bad {
					c.errorf(lit.P, "ARGUMENT_TYPE_MISMATCH", "argument type mismatch: actual type is Array<???> but Array<out T> was expected")
					ok = false
				}
			}
		}
	}
	walk(top, 0)
	if empty && ok {
		if elem := types.VarargElem(t); t.K != types.Invalid && elem.K != types.Any {
			c.errorf(syntax.StartPos(top), "ARGUMENT_TYPE_MISMATCH", "argument type mismatch: actual type is Array<Any> but %s was expected", t)
			ok = false
		}
	}
	return ok
}

// arrayFactoryName returns the name of the array factory call x calls.
func arrayFactoryName(x *syntax.Call) string {
	switch f := x.Fun.(type) {
	case *syntax.Ident:
		return f.Name
	case *syntax.Member:
		return f.Name
	}
	return ""
}

// legacyFactoryTypes returns the names of the type that primitive or
// unsigned array factory name makes and of its elements: IntArray and
// Int of intArrayOf.
func legacyFactoryTypes(name string) (arr, elem string) {
	base := strings.TrimSuffix(name, "ArrayOf")
	if strings.HasPrefix(base, "u") {
		elem = "U" + strings.ToUpper(base[1:2]) + base[2:]
	} else {
		elem = strings.ToUpper(base[:1]) + base[1:]
	}
	return elem + "Array", elem
}

// resolvesAlone reports whether name id resolves without an expected
// type, which context-sensitive resolution would give it.
func (c *Checker) resolvesAlone(id *syntax.Ident) bool {
	n, sym, t := len(c.errs), id.Sym, id.T
	defer func() { c.errs, id.Sym, id.T = c.errs[:n], sym, t }()
	saved := c.annotArgs
	c.annotArgs = 0
	defer func() { c.annotArgs = saved }()
	c.value(&syntax.Ident{P: id.P, Name: id.Name}, noWant)
	for _, e := range c.errs[n:] {
		if e.Name == "UNRESOLVED_REFERENCE" {
			return false
		}
	}
	return true
}
