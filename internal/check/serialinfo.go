package check

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Annotations that formats read from descriptors.
//
// An annotation class annotated @SerialInfo (or @InheritableSerialInfo,
// or @MetaSerializable), as kotlinx.serialization.json's @JsonNames and
// protobuf's @ProtoNumber, is one that formats read from serial
// descriptors. The plugin copies its instances into the descriptors that
// it writes: a property's, written on it with the property target, after
// the property's element (pushAnnotation), and the class's, after all
// elements (pushClassAnnotation), with the @InheritableSerialInfo ones of
// its superclasses and superinterfaces that it hasn't of its own. An enum's
// and an object's serializer, and a sealed or abstract class's, take the
// class's as an array, and an enum's those of its entries too.
//
// kc writes them as instantiations of the annotation classes, which
// codegen compiles as kotlinc does (annotationimpl.go), with the
// arguments as written.
//
// The plugin also gives such an annotation class a nested class Impl that
// implements it, which kotlinc's code no longer uses: codegen writes it
// (serialInfoImpl) for the classes the checker marks SerialImpl.

// serialImpls marks the annotation classes among decls, and those nested
// in them, that the plugin gives an Impl, once their annotations are
// resolved.
func (c *Checker) serialImpls(decls []syntax.Decl) {
	if !c.u.serialization {
		return
	}
	for _, d := range decls {
		if cd, ok := d.(*syntax.ClassDecl); ok {
			cd.SerialImpl = cd.Annotation && cd.Sym != nil && isSerialInfo(cd.Sym)
			c.serialImpls(cd.Members)
		}
	}
}

// serialInfoClasses are the meta-annotations that make an annotation one
// that the plugin copies into descriptors.
var serialInfoClasses = []string{
	"kotlinx/serialization/SerialInfo",
	"kotlinx/serialization/InheritableSerialInfo",
	"kotlinx/serialization/MetaSerializable",
}

// hasAnnotationClass reports whether class cls is annotated with the
// annotation class named name.
func hasAnnotationClass(cls *types.ClassSym, name string) bool {
	cls.Ensure()
	return slices.ContainsFunc(cls.Annotations, func(a *types.ClassSym) bool { return a.Name == name })
}

// serialAnnotationClass returns the class of annotation a, written on a
// declaration whose annotations see scope's names, or nil.
func (c *Checker) serialAnnotationClass(a *syntax.Annotation, scope *types.ClassSym) *types.ClassSym {
	if a.Class != nil {
		return a.Class
	}
	if a.Source != nil {
		return a.Source
	}
	if a.Name == "" {
		return nil
	}
	saved := c.lookupCls
	c.lookupCls = scope
	cls := c.lookupClass(a.Name)
	c.lookupCls = saved
	if cls == nil {
		return nil
	}
	cls.Ensure() // a class path class loads on Ensure
	if !cls.Annotation && cls.Retention == types.NoRetention {
		return nil // a class path annotation class has a retention
	}
	return cls
}

// isSerialInfo reports whether annotation class cls is one that the plugin
// copies into descriptors.
func isSerialInfo(cls *types.ClassSym) bool {
	for _, n := range serialInfoClasses {
		if hasAnnotationClass(cls, n) {
			return true
		}
	}
	return false
}

// serialInfo is an annotation that the plugin copies into a descriptor:
// its class, and the source of an instance of it.
type serialInfoAnno struct {
	cls *types.ClassSym
	src string
}

// propSerialInfo returns the instances of the annotations among as, a
// property's in class owner, that the plugin copies into its element of
// the descriptor: those that go to the property, as written.
func (c *Checker) propSerialInfo(as []syntax.Annotation, owner *types.ClassSym) []string {
	var out []string
	for i := range as {
		a := &as[i]
		if a.Target != "" && a.Target != "property" || a.Accessor || a.OnAccessor || a.OnField {
			continue
		}
		cls := c.serialAnnotationClass(a, owner)
		if cls == nil || !isSerialInfo(cls) || a.Target == "" && cls.Targets&types.TargetProperty == 0 {
			continue
		}
		if s, ok := c.annotationInstance(a, cls, owner); ok {
			out = append(out, s)
		}
	}
	return out
}

// classSerialInfo returns the instances of the annotations of class cd
// that the plugin copies into its descriptor: its own, grouped by class as
// the plugin groups them, and then the @InheritableSerialInfo ones of its
// supertypes, the program's, of classes that it hasn't.
func (c *Checker) classSerialInfo(cd *syntax.ClassDecl) []string {
	var order []*types.ClassSym
	byClass := map[*types.ClassSym][]string{}
	add := func(as []syntax.Annotation, scope *types.ClassSym, inherited bool) {
		for i := range as {
			a := &as[i]
			if a.Target != "" {
				continue
			}
			cls := c.serialAnnotationClass(a, scope)
			if cls == nil {
				continue
			}
			if inherited {
				if !hasAnnotationClass(cls, "kotlinx/serialization/InheritableSerialInfo") {
					continue
				}
				if _, ok := byClass[cls]; ok {
					continue // its own, or a nearer supertype's
				}
			} else if !isSerialInfo(cls) {
				continue
			}
			s, ok := c.annotationInstance(a, cls, scope)
			if !ok {
				continue
			}
			if _, ok := byClass[cls]; !ok {
				order = append(order, cls)
			}
			byClass[cls] = append(byClass[cls], s)
		}
	}
	var scope *types.ClassSym
	if cd.Sym != nil {
		scope = cd.Sym.Outer
	}
	add(c.serialClassAnnotations(cd), scope, false)
	if cd.Sym != nil {
		seen := map[*types.ClassSym]bool{}
		var supers func(cls *types.ClassSym)
		supers = func(cls *types.ClassSym) {
			for _, s := range append([]*types.ClassSym{cls.Super}, cls.Interfaces...) {
				if s == nil || seen[s] {
					continue
				}
				seen[s] = true
				if sd, ok := s.Decl.(*syntax.ClassDecl); ok {
					add(sd.Annotations, s.Outer, true)
				}
				supers(s)
			}
		}
		supers(cd.Sym)
	}
	var out []string
	for _, cls := range order {
		out = append(out, byClass[cls]...)
	}
	return out
}

// annotationArray returns the source of an array of annotations srcs, or
// "null" if there are none and nullable is set.
func annotationArray(srcs []string, nullable bool) string {
	if len(srcs) == 0 && nullable {
		return "null"
	}
	return "arrayOf<kotlin.Annotation>(" + strings.Join(srcs, ", ") + ")"
}

// annotationInstance returns the source of an instance of annotation a of
// class cls, as written: a call of its constructor, with an array literal
// [x, y] as the array its parameter takes. It reports false for arguments
// it can't write so.
func (c *Checker) annotationInstance(a *syntax.Annotation, cls *types.ClassSym, scope *types.ClassSym) (string, bool) {
	var toks [][]syntax.Token
	var names []string
	for _, arg := range a.Args {
		if arg.X != nil {
			return "", false
		}
		toks = append(toks, arg.Toks)
		names = append(names, arg.Name)
	}
	return c.annotationCall(cls, names, toks, scope)
}

// annotationCall returns the source of a call of annotation class cls's
// constructor with arguments toks, named names.
func (c *Checker) annotationCall(cls *types.ClassSym, names []string, toks [][]syntax.Token, scope *types.ClassSym) (string, bool) {
	params := c.annotationParams(cls)
	var b strings.Builder
	b.WriteString(fqName(cls))
	b.WriteString("(")
	for i, arg := range toks {
		var param *types.VarSym
		switch {
		case names[i] != "":
			for _, p := range params {
				if p.Name == names[i] {
					param = p
				}
			}
		case i < len(params) && !params[i].Vararg:
			param = params[i]
		default:
			// The arguments of a vararg parameter, which is the last
			// one that positional arguments may reach.
			for _, p := range params[:min(i+1, len(params))] {
				if p.Vararg {
					param = p
				}
			}
		}
		if i > 0 {
			b.WriteString(", ")
		}
		if names[i] != "" {
			// A vararg parameter's named argument is an array, which an
			// annotation class's constructor takes without a spread.
			b.WriteString(names[i] + " = ")
		}
		s, ok := c.annotationArgSrc(arg, param, scope)
		if !ok {
			return "", false
		}
		b.WriteString(s)
	}
	b.WriteString(")")
	return b.String(), true
}

// annotationArgSrc returns the source of an annotation's argument, toks,
// for parameter param, or nil if unknown: an array literal [x, y] becomes
// a call of the function that makes the parameter's array, and a nested
// annotation, A(x), a call of its class's constructor.
func (c *Checker) annotationArgSrc(toks []syntax.Token, param *types.VarSym, scope *types.ClassSym) (string, bool) {
	if len(toks) == 0 {
		return "", false
	}
	if toks[0].Kind == syntax.LBRACK && closingBracket(toks, 0) == len(toks)-1 {
		f, ok := arrayOfFun(param)
		if !ok {
			return "", false
		}
		var elems []string
		for _, e := range splitArgs(toks[1 : len(toks)-1]) {
			s, ok := c.annotationArgSrc(e, nil, scope)
			if !ok {
				return "", false
			}
			elems = append(elems, s)
		}
		return f + "(" + strings.Join(elems, ", ") + ")", true
	}
	// A nested annotation: a.b.A(x).
	i := 0
	for i < len(toks) && toks[i].Kind == syntax.IDENT && (i+1 < len(toks) && toks[i+1].Kind == syntax.DOT) {
		i += 2
	}
	if i < len(toks)-1 && toks[i].Kind == syntax.IDENT && toks[i+1].Kind == syntax.LPAREN && closingBracket(toks, i+1) == len(toks)-1 {
		name := tokensText(toks[:i+1])
		if cls := c.serialAnnotationClass(&syntax.Annotation{Name: name}, scope); cls != nil {
			var names []string
			var args [][]syntax.Token
			for _, arg := range splitArgs(toks[i+2 : len(toks)-1]) {
				n := ""
				if len(arg) > 2 && arg[0].Kind == syntax.IDENT && arg[1].Kind == syntax.ASSIGN {
					n, arg = arg[0].Text, arg[2:]
				}
				names, args = append(names, n), append(args, arg)
			}
			return c.annotationCall(cls, names, args, scope)
		}
	}
	var b strings.Builder
	for i, t := range toks {
		if i > 0 {
			b.WriteString(" ")
		}
		switch t.Kind {
		case syntax.LBRACK, syntax.RBRACK:
			return "", false // an array literal inside an expression
		case syntax.STRING:
			b.WriteString(strings.Repeat("$", t.Prefix) + t.Text)
		default:
			b.WriteString(t.Text)
		}
	}
	return b.String(), true
}

// closingBracket returns the index of the bracket that closes the one at toks[i],
// or -1.
func closingBracket(toks []syntax.Token, i int) int {
	depth := 0
	for j := i; j < len(toks); j++ {
		switch toks[j].Kind {
		case syntax.LPAREN, syntax.LBRACK, syntax.LBRACE:
			depth++
		case syntax.RPAREN, syntax.RBRACK, syntax.RBRACE:
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// splitArgs splits toks at the commas outside brackets.
func splitArgs(toks []syntax.Token) [][]syntax.Token {
	var out [][]syntax.Token
	depth, start := 0, 0
	for j, t := range toks {
		switch t.Kind {
		case syntax.LPAREN, syntax.LBRACK, syntax.LBRACE:
			depth++
		case syntax.RPAREN, syntax.RBRACK, syntax.RBRACE:
			depth--
		case syntax.COMMA:
			if depth == 0 {
				out = append(out, toks[start:j])
				start = j + 1
			}
		}
	}
	if start < len(toks) {
		out = append(out, toks[start:])
	}
	return out
}

// arrayOfFun returns the function that makes the array that annotation
// parameter param takes: arrayOf<T> for an Array<T>, intArrayOf for an
// IntArray. A vararg parameter's type is its array's, or its elements'.
func arrayOfFun(param *types.VarSym) (string, bool) {
	if param == nil {
		return "", false
	}
	t := param.Type
	if param.Vararg && !t.IsArray() {
		// Of the elements' type: an Int's array is an IntArray.
		if t.IsPrimitive() {
			name, ok := kotlinType(t)
			if !ok {
				return "", false
			}
			name = name[strings.LastIndexByte(name, '.')+1:]
			return "kotlin." + strings.ToLower(name[:1]) + name[1:] + "ArrayOf", true
		}
		elem, ok := kotlinTypeOf(t, false)
		if !ok {
			return "", false
		}
		return "kotlin.arrayOf<" + elem + ">", true
	}
	if t.K != types.Class || t.C == nil {
		return "", false
	}
	if t.C == types.ArrayClass {
		if t.A == nil || len(t.A.List) != 1 {
			return "", false
		}
		elem, ok := kotlinTypeOf(t.A.List[0].T, false)
		if !ok {
			return "", false
		}
		return "kotlin.arrayOf<" + elem + ">", true
	}
	// A primitive array, kotlin/IntArray, or an unsigned one.
	id := t.C.Name
	if t.C.KotlinName != "" {
		id = t.C.KotlinName
	}
	name := id[strings.LastIndexByte(id, '/')+1:]
	if !strings.HasSuffix(name, "Array") || !strings.HasPrefix(id, "kotlin/") {
		return "", false
	}
	r := []rune(name)
	r[0] = unicode.ToLower(r[0])
	return fmt.Sprintf("kotlin.%sOf", string(r)), true
}
