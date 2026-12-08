package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Generic signatures of Java classes, methods and fields (the Signature
// attribute, JVMS 4.7.9.1), mapped to types as Kotlin sees them: reference
// types are platform types, also in type arguments, and wildcards become
// projections (? extends T is out T, ? super T is in T, ? is *).
//
// Signatures are parsed when a class is loaded. Parsing may refer to
// other classes but must not load them, since loading runs inside
// ClassSym.Ensure and classes refer to each other.

type sigParser struct {
	t     *classTable
	s     string
	i     int
	scope []*types.TypeParamSym // method type parameters, then the class's
	ok    bool                  // false if a type kc doesn't support was seen
	// foreign, if set, is the class of the program's Java sources whose
	// signature this is, which may name a type variable of an enclosing
	// class where it isn't in scope, as a static nested interface's
	// method does T of its outer class's (javac rejects it, kotlinc keeps
	// T): such names are parameters that nothing substitutes.
	foreign  *types.ClassSym
	foreigns map[string]*types.TypeParamSym
	// inBound is set while parsing the bound a star stands for (see
	// forcedStars), whose own stars stay stars, and marked in jSpecify's
	// null-marked code, whose default nullability K2 prefers to a forced
	// flexibility: its stars stay stars too.
	inBound, marked bool
	// boundNulls are the nullability type annotations inside the bounds
	// of the type parameters typeParams parses (classfile.TypeNull).
	boundNulls []classfile.TypeNull
}

// declaredVariance overrides the variance of Java type parameters that
// Kotlin maps to its own types: java.lang.Comparable is kotlin.Comparable<in T>.
var declaredVariance = map[string]types.Variance{
	"java/lang/Comparable": types.In,
}

func (p *sigParser) peek() byte {
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *sigParser) fail() {
	p.ok = false
	p.i = len(p.s)
}

func (p *sigParser) expect(b byte) {
	if p.peek() != b {
		p.fail()
		return
	}
	p.i++
}

// ident reads an identifier ending at one of the given delimiters.
func (p *sigParser) ident(delims string) string {
	start := p.i
	for p.i < len(p.s) {
		for j := 0; j < len(delims); j++ {
			if p.s[p.i] == delims[j] {
				return p.s[start:p.i]
			}
		}
		p.i++
	}
	p.fail()
	return ""
}

// sourceOwner reports whether a type parameter's owner is, or is a member
// of, a class of a check's Java sources, which doesn't live as long as the
// library.
func sourceOwner(owner any) bool {
	switch o := owner.(type) {
	case *types.ClassSym:
		return o.Source
	case *types.FunSym:
		return o.Owner != nil && o.Owner.Source
	}
	return false
}

// typeParams parses <T:bound;U::bound;> and returns the parameters. The
// parameters are in scope in their own bounds. annots are the descriptors
// of the type annotations on their bounds, by parameter
// (classfile.Info.BoundAnnotations). In jSpecify's null-marked code,
// marked, a bound without one isn't null, Object too.
func (p *sigParser) typeParams(owner any, annots [][]string, marked bool) []*types.TypeParamSym {
	if p.peek() != '<' {
		return nil
	}
	p.i++
	// Parameters are declared before their bounds are parsed, so bounds
	// such as E extends Enum<E> can refer to them.
	start := p.i
	var ps []*types.TypeParamSym
	for p.ok && p.peek() != '>' {
		ps = append(ps, &types.TypeParamSym{Name: p.ident(":"), Index: len(ps), Owner: owner, Library: !sourceOwner(owner)})
		for p.ok && p.peek() == ':' {
			p.i++
			if p.isTypeStart() {
				p.skipRef()
			}
		}
	}
	p.i = start
	p.scope = append(ps[:len(ps):len(ps)], p.scope...)
	marked = marked && p.t.javaTypes
	for i, tp := range ps {
		p.ident(":")
		n := 0 // bounds, Object too
		for k := 0; p.ok && p.peek() == ':'; k++ {
			p.i++
			if !p.isTypeStart() {
				continue
			}
			n++
			b := p.refType()
			if u := p.boundUse(i, k, marked); u.active() {
				b = u.apply(b, nil, false)
			}
			if b.K == types.Any || b.K == types.Invalid {
				continue // Object, which is no bound in Kotlin
			}
			tp.Bounds = append(tp.Bounds, b)
		}
		var as []string
		if i < len(annots) {
			as = annots[i]
		}
		if p.t.javaTypes {
			// T extends @Unmodifiable List<String>: the read-only List.
			for j, b := range tp.Bounds {
				tp.Bounds[j] = withMutability(as, b)
			}
		}
		if marked {
			// Null-marked: T and T extends @NonNull Object are T : Any,
			// and T extends @Nullable Object is T : Any?, whose uses are
			// still as its argument is, not platform types (see
			// nullMarkedType).
			notNull, nullable := boundNullability(as)
			switch {
			case nullable && len(tp.Bounds) == 0:
				tp.JavaNullableBound = true
			case nullable:
				for j, b := range tp.Bounds {
					tp.Bounds[j] = b.Nullable()
				}
			case notNull || nullKindOf(as) != nullUnspecified:
				tp.JavaNotNull, tp.JavaMarked = true, !notNull
				if len(tp.Bounds) == 0 {
					tp.Bounds = []types.Type{types.AnyType}
				}
			}
			continue
		}
		if n == 1 && i < len(annots) && p.t.javaTypes && len(tp.Bounds) == 0 {
			_, nullable := boundNullability(annots[i])
			tp.JavaNullableBound = nullable
		}
		if n == 1 && i < len(annots) && p.t.javaTypes && notNullBound(annots[i], tp) {
			// T extends @NotNull Object is T : Any. Of several bounds, K2
			// doesn't treat a not-null one alike for every argument.
			tp.JavaNotNull = true
			if len(tp.Bounds) == 0 {
				tp.Bounds = []types.Type{types.AnyType}
			} else {
				tp.Bounds[0] = tp.Bounds[0].NonNull()
			}
		}
	}
	p.expect('>')
	return ps
}

// boundUse returns the typeUse of bound k of type parameter i, its
// place among the bounds as a class file's type annotations count them:
// the annotations inside it, as Collection<@NotNull Object> of K extends
// Collection<@NotNull Object>, which K2 enhances it by, and jSpecify's
// null-marked code as marked says. The top of the bound is typeParams'.
func (p *sigParser) boundUse(i, k int, marked bool) typeUse {
	u := typeUse{marked: marked}
	if !p.t.javaTypes {
		return u
	}
	for _, n := range p.boundNulls {
		if (n.Target == classfile.TargetClassTypeParamBound || n.Target == classfile.TargetTypeParamBound) &&
			n.Index == i && n.Bound == k && len(n.Path) > 0 {
			u.add(n.Path, n.Desc, false)
		}
	}
	return u
}

// notNullBound reports whether annotations as, of the only bound of Java
// type parameter tp, make it non-null: a not-null one and no nullable
// one, on a bound that is a class type, String's too, not a type
// parameter.
func notNullBound(as []string, tp *types.TypeParamSym) bool {
	if len(tp.Bounds) > 0 && tp.Bounds[0].K == types.TypeParam {
		return false
	}
	notNull, _ := boundNullability(as)
	return notNull
}

// boundNullability reports whether the annotations as of a type
// parameter's bound make it not-null, or nullable: one or the other,
// neither if they say both.
func boundNullability(as []string) (notNull, nullable bool) {
	for _, a := range as {
		if nn, ok := javaNullability[a]; ok {
			notNull, nullable = notNull || nn, nullable || !nn
		}
	}
	return notNull && !nullable, nullable && !notNull
}

// javaParamType returns the type of a use of Java type parameter tp in a
// signature: a platform type, unless its bound is annotated not-null.
func javaParamType(tp *types.TypeParamSym) types.Type {
	if tp.JavaNotNull && !tp.JavaMarked {
		return types.ParamType(tp)
	}
	return types.ParamType(tp).Platform()
}

// isTypeStart reports whether a bound follows a ':' in type parameters.
// A class bound may be empty when interface bounds follow.
func (p *sigParser) isTypeStart() bool {
	switch p.peek() {
	case 'L', 'T', '[':
		return true
	}
	return false
}

// skipRef skips a reference type without resolving it.
func (p *sigParser) skipRef() {
	switch p.peek() {
	case 'T':
		p.ident(";")
		p.expect(';')
	case '[':
		p.i++
		if p.isTypeStart() {
			p.skipRef()
		} else {
			p.i++
		}
	case 'L':
		depth := 0
		for ; p.i < len(p.s); p.i++ {
			switch p.s[p.i] {
			case '<':
				depth++
			case '>':
				depth--
			case ';':
				if depth == 0 {
					p.i++
					return
				}
			}
		}
		p.fail()
	default:
		p.fail()
	}
}

// javaType parses any type, including primitives.
func (p *sigParser) javaType() types.Type {
	c := p.peek()
	p.i++
	if k := types.DescKind(c); k != types.Invalid {
		return types.Type{K: k} // a primitive, or V
	}
	p.i--
	return p.refType()
}

// refType parses a class type, type variable or array type.
func (p *sigParser) refType() types.Type {
	switch p.peek() {
	case 'T':
		p.i++
		name := p.ident(";")
		p.expect(';')
		for _, tp := range p.scope {
			if tp.Name == name {
				return javaParamType(tp)
			}
		}
		if p.foreign != nil {
			tp := p.foreigns[name]
			if tp == nil {
				tp = &types.TypeParamSym{Name: name, Owner: p.foreign}
				if p.foreigns == nil {
					p.foreigns = map[string]*types.TypeParamSym{}
				}
				p.foreigns[name] = tp
			}
			return types.ParamType(tp).Platform()
		}
		p.ok = false // a type variable of an enclosing class
		return types.InvalidType
	case '[':
		p.i++
		elem := p.javaType()
		if !p.ok || elem.K == types.Unit {
			p.ok = false
			return types.InvalidType
		}
		return types.ArrayOf(elem).Platform()
	case 'L':
		p.i++
		name := p.ident("<;.")
		var args []types.Arg
		if p.peek() == '<' {
			args = p.typeArgs()
		}
		for p.ok && p.peek() == '.' { // an inner class of a generic class
			p.i++
			name += "$" + p.ident("<;.")
			var own []types.Arg
			if p.peek() == '<' {
				own = p.typeArgs()
			}
			// Its own arguments, then its outer classes', as its type
			// parameters are under Library.JavaTypes.
			args = append(own, args...)
			if !p.t.javaTypes {
				p.ok = false
			}
		}
		p.expect(';')
		if !p.ok {
			return types.InvalidType
		}
		if p.t.javaTypes && !p.inBound && !p.marked && slices.ContainsFunc(args, func(a types.Arg) bool { return a.V == types.Star }) {
			p.t.forcedStars(name, args)
		}
		return p.t.classType(name, args)
	}
	p.fail()
	return types.InvalidType
}

func (p *sigParser) typeArgs() []types.Arg {
	p.expect('<')
	var args []types.Arg
	for p.ok && p.peek() != '>' {
		switch p.peek() {
		case '*':
			p.i++
			args = append(args, types.Arg{V: types.Star})
		case '+':
			p.i++
			args = append(args, types.Arg{V: types.Out, T: p.refType()})
		case '-':
			p.i++
			args = append(args, types.Arg{V: types.In, T: p.refType()})
		default:
			args = append(args, types.Arg{T: p.refType()})
		}
	}
	p.expect('>')
	return args
}

// forcedStars replaces the stars among args, the arguments of Java class
// name, its own first, for its type parameters whose bounds have
// nullability annotations that are jSpecify's alone or make it nullable:
// as K2's enhancement has it (FORCE_FLEXIBILITY), C<?> is then C<out B!>
// for the parameter's first bound B, or C<out Any!> where B names C's
// type parameters. So a call's variable for a C<?> parameter is bounded
// by B: u.boxId(Box.make()) infers V of Box<V extends @Nullable Object>.
func (t *classTable) forcedStars(name string, args []types.Arg) {
	if t.cp == nil {
		return
	}
	// jSpecify's annotations on the bounds force it at report level warn
	// too, as in K2, though they don't make the bounds' types: only
	// ignored are they absent.
	info, err := t.cp.Load(name)
	if err == nil && t.jspecify == LevelIgnore {
		info = t.javaView(info)
	}
	if err != nil || info.Kotlin != nil || len(info.BoundAnnotations) == 0 || !strings.HasPrefix(info.Sig, "<") {
		return
	}
	p := &sigParser{t: t, s: info.Sig, i: 1, ok: true, inBound: true}
	for i := 0; p.ok && p.peek() != '>'; i++ {
		p.ident(":")
		var bounds []string
		for p.ok && p.peek() == ':' {
			p.i++
			if !p.isTypeStart() {
				continue
			}
			start := p.i
			p.skipRef()
			bounds = append(bounds, p.s[start:p.i])
		}
		if i >= len(args) || args[i].V != types.Star || i >= len(info.BoundAnnotations) || !forcesFlexibility(info.BoundAnnotations[i]) {
			continue
		}
		// A bound that names a type parameter, which a sigParser without
		// a scope fails on, makes it Any.
		b := types.AnyType
		for j, bs := range bounds {
			bp := &sigParser{t: t, s: bs, ok: true, inBound: true}
			bt := bp.refType()
			if !bp.ok || bt.K == types.Invalid {
				b = types.AnyType
				break
			}
			if j == 0 {
				b = bt.NonNull()
			}
		}
		args[i] = types.Arg{V: types.Out, T: b.Platform()}
	}
}

// forcesFlexibility reports whether the annotations as of a Java type
// parameter's bounds make a star of it a flexible out projection of its
// bound (see forcedStars): nullability annotations that are all
// jSpecify's, which don't make the parameter's uses non-null, or that
// make it nullable.
func forcesFlexibility(as []string) bool {
	any, jspecify := false, true
	for _, a := range as {
		if _, ok := javaNullability[a]; ok {
			any = true
			jspecify = jspecify && strings.HasPrefix(a, "Lorg/jspecify/")
		}
	}
	return any && (jspecify || nullKindOf(as) == nullNullable)
}

// classType maps a Java class type to the platform type Kotlin sees.
func (t *classTable) classType(name string, args []types.Arg) types.Type {
	switch name {
	case "java/lang/String":
		return types.StringType.Platform()
	case "java/lang/Object":
		return types.AnyType.Platform()
	}
	if k := types.BoxKind(name); k != types.Invalid {
		return types.Type{K: k}.Nullable().Platform()
	}
	c := t.class(name)
	if c == nil {
		return types.InvalidType
	}
	if covariantMapped[name] {
		// Iterable<? super T> is a (Mutable)Iterable<in T>, which
		// conflicts with its out T: a star projection.
		for i, a := range args {
			if a.V == types.In {
				args[i] = types.Arg{V: types.Star}
			}
		}
	}
	return types.GenericType(c, args).Platform()
}

// covariantMapped are the Java classes Kotlin maps to classes whose type
// parameter is out in both their read-only and mutable forms.
var covariantMapped = map[string]bool{"java/lang/Iterable": true, "java/util/Iterator": true}

// classSignature reads a class's type parameters and generic supertypes.
// An inner class's outer type parameters, outer, are in scope and are its
// last ones.
// In jSpecify's null-marked code, marked, a bound without a nullability
// annotation isn't null, and the supertypes' arguments are as
// nullability type annotations, nulls, and null-marked code make them.
func (t *classTable) classSignature(cls *types.ClassSym, sig string, outer []*types.TypeParamSym, bounds [][]string, nulls []classfile.TypeNull, marked bool) {
	p := &sigParser{t: t, s: sig, ok: true, scope: outer, marked: marked, boundNulls: nulls}
	ps := p.typeParams(cls, bounds, marked)
	var supers, warnSupers []types.Type
	for n := 0; p.ok && p.i < len(p.s); n++ {
		st := p.refType()
		if st.K == types.Class {
			wt := st
			if t.javaTypes {
				// The superclass, then the interfaces, as their indexes.
				index := n - 1
				if n == 0 {
					index = 65535
				}
				u := t.typeUseOf(nulls, classfile.TargetSupertype, index, nil, 0, false, marked, nil)
				if u.active() {
					st = u.apply(st, nil, false)
				}
				wt = st
				if w := warnSuperUse(nulls, index); w.active() {
					wt = w.apply(st, nil, false)
				}
			}
			supers = append(supers, st.NonNull())
			warnSupers = append(warnSupers, wt.NonNull())
		}
	}
	if !p.ok {
		return // keep the raw supertypes
	}
	if v, ok := declaredVariance[cls.Name]; ok && len(ps) == 1 {
		ps[0].Var = v
	}
	if len(outer) > 0 {
		ps = append(ps[:len(ps):len(ps)], outer...)
		cls.OuterParams = len(outer)
	}
	cls.TypeParams = ps
	if sig != "" {
		cls.Supers = supers
		if !slices.Equal(supers, warnSupers) {
			cls.WarnSupers = warnSupers
		}
	}
}

// javaNullableDesc is a nullability annotation's that kotlinc always
// reads, which makes a type nullable.
const javaNullableDesc = "Lorg/jetbrains/annotations/Nullable;"

// warnSuperUse returns the typeUse that makes nullable the type arguments
// of a class's supertype with index that Chromium's @Nullable annotates,
// and jSpecify's at warn, which jspecifyView makes Chromium's: the
// supertype for warnings (types.ClassSym.WarnSupers).
func warnSuperUse(nulls []classfile.TypeNull, index int) typeUse {
	var u typeUse
	for _, n := range nulls {
		if n.Target == classfile.TargetSupertype && n.Index == index && len(n.Path) > 0 && n.Desc == chromiumNullable {
			u.add(n.Path, javaNullableDesc, false)
		}
	}
	return u
}

// methodSignature fills in a method's type parameters, parameter types
// and return type from its signature, and reports whether kc supports
// them. nparams is the number of parameters in the descriptor, and
// bounds and nulls the type annotations of its type parameters' bounds.
// In jSpecify's null-marked code, marked, a bound without a nullability
// annotation isn't null.
func (t *classTable) methodSignature(f *types.FunSym, cls *types.ClassSym, sig string, nparams int, bounds [][]string, nulls []classfile.TypeNull, marked bool) bool {
	p := &sigParser{t: t, s: sig, ok: true, scope: cls.TypeParams, marked: marked, boundNulls: nulls}
	if f.Static {
		p.scope = nil
	}
	if cls.Source || t.cp != nil && t.cp.IsSource(cls.Name) {
		p.foreign = cls
	}
	f.TypeParams = p.typeParams(f, bounds, marked)
	p.expect('(')
	var params []*types.VarSym
	for p.ok && p.peek() != ')' {
		params = append(params, &types.VarSym{Name: "p", Type: p.javaType(), Kind: types.Param})
	}
	p.expect(')')
	ret := p.javaType()
	if !p.ok || len(params) != nparams {
		return false
	}
	f.Params, f.Ret = params, ret
	return true
}

// fieldSignature returns the type of a field from its signature, which
// may mention the type parameters scope: an instance field's class's, as
// T element of Ref.ObjectRef<T>. marked is set in jSpecify's null-marked
// code.
func (t *classTable) fieldSignature(sig string, scope []*types.TypeParamSym, marked bool) (types.Type, bool) {
	p := &sigParser{t: t, s: sig, ok: true, scope: scope, marked: marked}
	ft := p.refType()
	return ft, p.ok && p.i == len(p.s)
}

// varargElem removes the array of a varargs method's last parameter from
// its descriptor or signature, so that the parameter is read as the
// element type. It reports false if the last parameter is not an array.
func varargElem(s string) (string, bool) {
	p := &sigParser{s: s, ok: true}
	if p.peek() == '<' {
		for depth := 0; p.i < len(p.s); p.i++ {
			if p.s[p.i] == '<' {
				depth++
			} else if p.s[p.i] == '>' {
				if depth--; depth == 0 {
					p.i++
					break
				}
			}
		}
	}
	p.expect('(')
	last := -1
	for p.ok && p.peek() != ')' {
		last = p.i
		switch p.peek() {
		case 'L', 'T', '[':
			p.skipRef()
		default:
			p.i++
		}
	}
	if !p.ok || last < 0 || s[last] != '[' {
		return s, false
	}
	return s[:last] + s[last+1:], true
}
