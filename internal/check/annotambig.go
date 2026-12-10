package check

import (
	"cmp"
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// compilerRequiredEnumParams are the parameters of the annotations that
// kotlinc reads before it resolves their arguments, whose values are
// entries of an enum class: the EnumParameters of its
// requiredAnnotationsWithArguments for the JVM, by the annotation class's
// internal name, with the parameter's name and the enum class's.
var compilerRequiredEnumParams = map[string][2]string{
	"kotlin/annotation/Target":    {"allowedTargets", "kotlin/annotation/AnnotationTarget"},
	"kotlin/Deprecated":           {"level", "kotlin/DeprecationLevel"},
	"java/lang/annotation/Target": {"value", "java/lang/annotation/ElementType"},
}

// ambiguousRequiredArgs reports the arguments of an annotation of class
// cls for the parameter of compilerRequiredEnumParams, args, that resolve
// to something else than the entry of the parameter's enum class that
// their names name, as kotlinc's AMBIGUOUS_ANNOTATION_ARGUMENT: before it
// resolves types, kotlinc takes a name for that entry (or one imported
// under it), and it reports the arguments whose resolution then differs
// (FirExpressionsResolveTransformer's
// reportAmbiguouslyResolvedCompilerRequiredArguments).
func (c *Checker) ambiguousRequiredArgs(cls *types.ClassSym, params []*types.VarSym, byParam [][]annotArg) {
	if cls.Name == "kotlin/NumericClass" {
		c.ambiguousRequiredClassArgs(params, byParam)
		return
	}
	p, ok := compilerRequiredEnumParams[cls.Name]
	if !ok {
		return
	}
	j := slices.IndexFunc(params, func(v *types.VarSym) bool { return v.Name == p[0] })
	if j < 0 {
		return
	}
	enum := c.u.ext.class(p[1]) // not a class of the code that shadows it
	if enum == nil {
		return // without the standard library
	}
	for _, arg := range byParam[j] {
		var leaves []syntax.Expr
		for _, e := range arg.elems {
			leaves = flattenAnnotArg(e, leaves, 0)
		}
		for _, x := range leaves {
			c.ambiguousRequiredArg(x, enum)
		}
	}
}

// flattenAnnotArg appends to leaves the values in x, as kotlinc's
// unwrapAndFlattenArgument with arrays flattened: the arguments of a
// call, of an array's factory or another, and the elements of a
// collection literal, without spreads.
func flattenAnnotArg(x syntax.Expr, leaves []syntax.Expr, depth int) []syntax.Expr {
	if depth > 64 {
		return leaves
	}
	switch x := x.(type) {
	case *syntax.Spread:
		return flattenAnnotArg(x.X, leaves, depth+1)
	case *syntax.Checked:
		return flattenAnnotArg(x.X, leaves, depth+1)
	case *syntax.Call:
		if _, ok := x.Fun.(*syntax.Member); ok && !syntax.IsArrayOf(x) && !x.Literal {
			// a.f(b): kotlinc's raw call has the receiver too, which
			// isn't an argument; leave it.
			return append(leaves, x)
		}
		for _, a := range x.Args {
			leaves = flattenAnnotArg(a, leaves, depth+1)
		}
		return leaves
	}
	return append(leaves, x)
}

// ambiguousRequiredArg reports x, a value of a compiler-required
// annotation's enum parameter, if it reads a property, a variable or an
// enum entry other than an entry of enum.
func (c *Checker) ambiguousRequiredArg(x syntax.Expr, enum *types.ClassSym) {
	var v *types.VarSym
	var getter *types.FunSym
	name, pos := "", syntax.Pos{}
	switch x := x.(type) {
	case *syntax.Ident:
		name, pos = x.Name, x.P
		switch {
		case x.Sym != nil:
			v = x.Sym
		case x.Member != nil:
			v, getter = cmp.Or(x.Member.Field, x.Member.Prop), x.Member.Getter
		default:
			getter = x.Getter
		}
	case *syntax.Member:
		if x.Object != nil || x.Static != nil && x.Field == nil && x.Prop == nil {
			return
		}
		name, pos = x.Name, x.P // at its name
		v, getter = cmp.Or(x.Field, x.Prop), x.Getter
	default:
		return
	}
	if v == nil && getter == nil {
		return // unresolved, an object or a class: something else is reported
	}
	if v != nil && v.Owner != nil && enum != nil && v.Owner == enum && slices.Contains(enum.Entries, v.Name) {
		return
	}
	var cands []string
	if enum != nil && slices.Contains(enum.Entries, name) {
		cands = append(cands, "enum entry "+name+": "+enum.DisplayName())
	}
	switch {
	case v != nil && v.Owner != nil && v.Kind == types.Static && slices.Contains(v.Owner.Entries, v.Name):
		cands = append(cands, "enum entry "+v.Name+": "+v.Owner.DisplayName())
	case v != nil:
		kw := "val"
		if v.Mutable {
			kw = "var"
		}
		cands = append(cands, kw+" "+v.Name+": "+v.Type.String())
	default:
		cands = append(cands, "val "+name+": "+getter.Ret.String())
	}
	c.errorf(pos, "AMBIGUOUS_ANNOTATION_ARGUMENT", "resolution of the annotation argument is ambiguous between the following candidates: %s; use a fully qualified name as argument", strings.Join(cands, ", "))
}

// ambiguousRequiredClassArgs reports the class literals of
// kotlin.NumericClass's actualizations, a compiler-required parameter of
// classes, that name another class than kotlinc takes for them before it
// resolves types (AMBIGUOUS_ANNOTATION_ARGUMENT): it looks a simple name
// up in the file's imports, its package and the default imports, not in
// the classes the annotation is in nor their supertypes, and a qualified
// name a.b.X as top-level class X of package a.b (AbstractFirSpecific-
// AnnotationResolveTransformer's resolveQualifierFromImports).
func (c *Checker) ambiguousRequiredClassArgs(params []*types.VarSym, byParam [][]annotArg) {
	j := slices.IndexFunc(params, func(v *types.VarSym) bool { return v.Name == "actualizations" })
	if j < 0 {
		return
	}
	for _, arg := range byParam[j] {
		var leaves []syntax.Expr
		for _, e := range arg.elems {
			leaves = flattenAnnotArg(e, leaves, 0)
		}
		for _, x := range leaves {
			cl, ok := x.(*syntax.ClassLit)
			if !ok || cl.Bound || cl.Ref != nil || cl.Class.C == nil {
				continue
			}
			var guess *types.ClassSym
			switch r := cl.X.(type) {
			case *syntax.Ident:
				k := c.findClassifier1(r.Name)
				guess = k.cls
				if k.alias != nil {
					guess = c.aliasClass(k.alias)
				}
			case *syntax.Member:
				if pkg := c.qualifiedName(r.X); pkg != "" {
					guess = c.userClass(pkg, r.Name)
					if guess == nil {
						guess = c.u.ext.class(strings.ReplaceAll(pkg, ".", "/") + "/" + r.Name)
					}
				}
			default:
				continue
			}
			if guess == cl.Class.C {
				continue
			}
			cands := "class " + cl.Class.C.DisplayName()
			if guess != nil {
				cands = "class " + guess.DisplayName() + ", " + cands
			}
			c.errorf(syntax.StartPos(cl.X), "AMBIGUOUS_ANNOTATION_ARGUMENT", "resolution of the annotation argument is ambiguous between the following candidates: %s; use a fully qualified name as argument", cands)
		}
	}
}
