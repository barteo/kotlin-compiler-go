package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Collection literals (CollectionLiterals, -Xcollection-literals), as
// kotlinc 2.5's CollectionLiteralResolution.kt has them: [a, b] is a call
// that its expected type chooses. Where a C is expected, it is C's
// operator fun of(a, b), of C's companion object or companion block, if
// C has one the code can see; else, for List, MutableList, Set,
// MutableSet, Sequence and the arrays, the stdlib factory, listOf(a, b),
// setOf(a, b), intArrayOf(a, b); else, if a List could be expected,
// listOf(a, b), and an UNRESOLVED_COLLECTION_LITERAL if not. The checker
// writes the call into the literal's Fun, and codegen generates it as any
// call.

// clOn reports whether collection literals are on.
func (c *Checker) clOn() bool {
	return c.u.features.On(langfeat.CollectionLiterals)
}

// clStdlibFactories are the stdlib's factories that a collection literal
// of each of its collection types calls, by its Kotlin class id.
var clStdlibFactories = map[string]string{
	"kotlin/collections/List":        "kotlin.collections.listOf",
	"kotlin/collections/MutableList": "kotlin.collections.mutableListOf",
	"kotlin/collections/Set":         "kotlin.collections.setOf",
	"kotlin/collections/MutableSet":  "kotlin.collections.mutableSetOf",
	"kotlin/sequences/Sequence":      "kotlin.sequences.sequenceOf",
}

// clFactory returns the qualified name of the stdlib factory that a
// collection literal where cls is expected calls, or "".
func clFactory(cls *types.ClassSym) string {
	if cls == types.ArrayClass {
		return "kotlin.arrayOf"
	}
	if cls.Array && cls.Elem.IsPrimitive() {
		// IntArray: intArrayOf.
		name := strings.TrimPrefix(cls.KotlinName, "kotlin/")
		return "kotlin." + strings.ToLower(name[:1]) + name[1:] + "Of"
	}
	if types.IsUnsignedArray(cls) {
		// UIntArray: uintArrayOf.
		name := strings.TrimPrefix(cls.Name, "kotlin/")
		return "kotlin." + strings.ToLower(name[:2]) + name[2:] + "Of"
	}
	if cls.KotlinName != "" {
		return clStdlibFactories[cls.KotlinName]
	}
	return ""
}

// clClass returns the class whose operator of a collection literal where
// t is expected calls, as csrClass does for context-sensitive resolution:
// that of a class type, of a type parameter's single bound, or of the
// most specific component of an intersection.
func (c *Checker) clClass(t types.Type) *types.ClassSym {
	switch t.K {
	case types.Class, types.TypeParam:
		return c.csrClass(t)
	}
	return nil
}

// clCompanion returns the receiver of the call of the operator of of cls
// that a collection literal at p makes, and the object or class it
// stands for: cls's companion object, if it declares a visible operator
// of, else cls itself, if a companion block of it does. It returns nil
// if cls has neither.
func (c *Checker) clCompanion(cls *types.ClassSym) (comp *types.ClassSym, static bool) {
	declares := func(fs []*types.FunSym, block bool) bool {
		for _, f := range fs {
			if f.Operator && !f.Hidden && !f.Ext && (!block || f.CompanionBlock) {
				return c.funVisible(f)
			}
		}
		return false
	}
	cls.Ensure()
	if obj := cls.Companion; obj != nil {
		obj.Ensure()
		if declares(obj.Methods["of"], false) {
			return obj, false
		}
	}
	if c.u.features.On(langfeat.CompanionBlocks) && declares(cls.Statics["of"], true) {
		return cls, true
	}
	return nil, false
}

// clDeclaresOf reports whether a collection literal can be resolved
// through cls: whether cls has an operator of, or a stdlib factory.
func (c *Checker) clDeclaresOf(cls *types.ClassSym) bool {
	if comp, _ := c.clCompanion(cls); comp != nil {
		return true
	}
	return clFactory(cls) != ""
}

// clListOfNothing reports whether a List<Nothing> could be where t is
// expected, which a collection literal without an operator of falls back
// to then.
func (c *Checker) clListOfNothing(t types.Type) bool {
	var list *types.ClassSym
	if c.u.ext.kotlin {
		list = c.u.ext.kclass("kotlin/collections/List")
	} else {
		list = c.u.ext.class("java/util/List") // no stdlib: a Kotlin List is one
	}
	if list == nil {
		return true
	}
	switch t.K {
	case types.Invalid, types.TypeVar, types.Nothing:
		return t.K != types.Nothing || t.N
	case types.Class:
		if t.HasVars() {
			return list == t.C || list.IsSubclassOf(t.C)
		}
	case types.TypeParam:
		if t.HasVars() {
			return true
		}
	}
	return c.subtype(types.GenericType(list, []types.Arg{{T: types.NothingType}}), t)
}

// collectionLiteral checks collection literal x, where want is expected,
// as the call it makes.
func (c *Checker) collectionLiteral(x *syntax.Call, want types.Type, sink *system) types.Type {
	x.CL, x.Literal, x.Operator = true, false, false
	x.Sym, x.Builtin, x.ArgMap, x.Vararg = nil, 0, nil, types.InvalidType
	w := want
	if w.P {
		w = w.NonNull()
	}
	if cls := c.clClass(w); cls != nil {
		if comp, static := c.clCompanion(cls); comp != nil {
			x.Operator = true
			if static {
				id := &syntax.Ident{Name: cls.DisplayName(), Implicit: true}
				id.P = x.P
				m := &syntax.Member{X: id, Name: "of"}
				m.P = x.P
				x.Fun = m
				return c.staticCall(x, m, cls, want, sink)
			}
			m := &syntax.Member{X: implicitObject(comp, x.P), Name: "of"}
			m.P = x.P
			x.Fun = m
			return c.call(x, want, sink)
		}
		if f := clFactory(cls); f != "" {
			x.Fun = clCallee(f, x.P)
			return c.call(x, want, sink)
		}
	}
	if !c.clListOfNothing(w) {
		c.errorf(x.P, "UNRESOLVED_COLLECTION_LITERAL", "collection literal cannot be resolved: no operator 'of' in '%s', and 'List' is not its subtype", want)
		x.Fun = clCallee("kotlin.collections.listOf", x.P)
		for _, a := range x.Args {
			c.value(a, noWant)
		}
		return types.InvalidType
	}
	x.Fun = clCallee("kotlin.collections.listOf", x.P)
	return c.call(x, want, sink)
}

// clCallee returns the callee of a stdlib factory's call, by its
// qualified name, which no declaration of the code shadows.
func clCallee(name string, p syntax.Pos) syntax.Expr {
	parts := strings.Split(name, ".")
	id := &syntax.Ident{Name: parts[0], Implicit: true}
	id.P = p
	var e syntax.Expr = id
	for _, n := range parts[1:] {
		m := &syntax.Member{X: e, Name: n}
		m.P = p
		e = m
	}
	return e
}
