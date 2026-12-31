package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// This file reports the warnings of kotlinc's
// FirExtensionShadowedByMemberChecker about an extension that a member of
// its receiver's class always wins over, so that no call of it on a
// receiver of that class can call it: EXTENSION_SHADOWED_BY_MEMBER, and
// EXTENSION_FUNCTION_SHADOWED_BY_MEMBER_PROPERTY_WITH_INVOKE for a member
// property whose value's invoke operator wins over an extension
// function. As kotlinc, it judges the receiver's class's members as its
// own declarations give them, and its supertypes' as it inherits them,
// not by the receiver's type arguments. A Java method has no stable
// parameter names, so only one without parameters shadows an extension;
// a Java field shadows an extension property, and a getter, whose
// synthetic property isn't a member, doesn't. The built-in types'
// members are Kotlin's (builtinMembers), and those of the Java classes
// Kotlin maps to its own are the Kotlin classes' (mappedProps).

// shadowWarnings reports the extensions declared in the file, in its
// classes and, through localWarnings, in its functions that members
// shadow.
func (c *Checker) shadowWarnings() {
	for _, d := range c.file.Decls {
		c.extShadowed(d)
	}
	for _, cd := range c.classes {
		for _, m := range cd.Members {
			c.extShadowed(m)
		}
	}
}

// extShadowed reports extension d, a function or a property, if a member
// shadows it.
func (c *Checker) extShadowed(d syntax.Decl) {
	switch d := d.(type) {
	case *syntax.FunDecl:
		if d.Sym != nil && d.Sym.CompanionRecv != nil && !d.Sym.Ext && !d.Generated && d.Name != "" && d.Name != noName {
			c.companionExtShadowed(d)
			return
		}
		if d.Recv == nil || d.Sym == nil || !d.Sym.Ext || d.Generated || d.Name == "" || d.Name == noName {
			return
		}
		if !c.shadowable(&d.Modifiers, d.Sym.Recv) {
			return
		}
		c.extFunShadowed(d)
	case *syntax.PropDecl:
		if d.Recv == nil || d.Getter == nil || d.Getter.Sym == nil || d.Generated {
			return
		}
		if !c.shadowable(&d.Modifiers, d.Getter.Sym.Recv) {
			return
		}
		if _, ok := c.shadowingProp(d.Getter.Sym.Recv, d.Name); ok || c.builtinPropShadows(d.Getter.Sym.Recv, d.Name) {
			c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
		}
	}
}

// companionExtShadowed reports companion extension function d, companion
// fun C.f(), if a function of C's companion blocks that is visible
// everywhere shadows it: C.f() calls that one. C's instance members
// don't.
func (c *Checker) companionExtShadowed(d *syntax.FunDecl) {
	e := d.Sym
	if d.Expect || d.Actual || d.Find("", "internal.HidesMembers") != nil || d.Find("", "HidesMembers") != nil {
		return
	}
	ensureFun(e)
	for _, m := range e.CompanionRecv.Statics[d.Name] {
		if m.CompanionBlock && !m.Private && !m.Protected && c.funShadows(m, nil, e) {
			c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
			return
		}
	}
}

// shadowable reports whether an extension with modifiers m and receiver
// type recv may be shadowed: it isn't expect, actual or an override, nor
// annotated @HidesMembers, and its receiver is a class's type, not
// nullable, of the number of type arguments its class takes.
func (c *Checker) shadowable(m *syntax.Modifiers, recv types.Type) bool {
	if m.Expect || m.Actual || m.Override || m.Find("", "internal.HidesMembers") != nil || m.Find("", "HidesMembers") != nil {
		return false
	}
	if !certainCastType(recv) || types.MayBeNull(recv) || recv.IsParam() {
		return false
	}
	if recv.K == types.Class && (recv.C == nil || recv.A.Len() != len(recv.C.TypeParams)) {
		return false
	}
	return true
}

// shadowClass returns the class whose members kc judges for receiver
// type recv, or nil.
func shadowClass(recv types.Type) *types.ClassSym {
	cls := recv.C
	if recv.K != types.Class || cls == nil {
		return nil
	}
	cls.Ensure()
	return cls
}

// isJavaShadowClass reports whether cls is a Java class, of the class
// path or of the program's Java sources.
func isJavaShadowClass(cls *types.ClassSym) bool {
	return cls.External && !cls.FromKotlin || cls.Java != nil
}

// ownType returns cls's type with its own type parameters as arguments,
// the type its members are declared on.
func ownType(cls *types.ClassSym) types.Type {
	args := make([]types.Arg, len(cls.TypeParams))
	for i, p := range cls.TypeParams {
		args[i] = types.Arg{T: types.ParamType(p)}
	}
	return types.GenericType(cls, args)
}

// shadowProp is a member property that shadows extensions: its type,
// the class that declares it, and whether it has context parameters.
type shadowProp struct {
	typ   types.Type
	owner *types.ClassSym
	ctx   bool
}

// shadowingProp returns a property of recv's class, declared or
// inherited, that is visible everywhere and isn't an extension: a
// property of name that an extension of recv can never be called over.
func (c *Checker) shadowingProp(recv types.Type, name string) (shadowProp, bool) {
	cls := shadowClass(recv)
	if cls == nil {
		return shadowProp{}, false
	}
	var found shadowProp
	ok := false
	cls.Supertypes(func(s *types.ClassSym) bool {
		switch {
		case s.Name == "java/lang/Enum" || s.Name == "kotlin/Enum":
			// An enum class's name and ordinal.
			if name == "name" || name == "ordinal" {
				found, ok = shadowProp{typ: types.StringType, owner: s}, true
				if name == "ordinal" {
					found.typ = types.IntType
				}
			}
		case isJavaShadowClass(s):
			if mappedProps[s.Name][name] {
				found, ok = shadowProp{typ: types.InvalidType, owner: s}, true
			} else if f := s.JavaFields[name]; f != nil && !f.Protected {
				found, ok = shadowProp{typ: f.Type, owner: s}, true
			}
		case s.External:
			if p := s.KProps[name]; p != nil && p.Getter != nil && !p.Getter.Ext && !p.Getter.Hidden && !p.Getter.Protected && p.Getter.Module == "" {
				found, ok = shadowProp{typ: p.Getter.Ret, owner: s}, true
			}
		default:
			if p := s.Prop(name); p != nil && p.Kind == types.Prop && everywhereProp(p) {
				ensureVar(p) // a check of only some files may not have inferred it
				found, ok = shadowProp{typ: p.Type, owner: s, ctx: len(p.Contexts) > 0}, true
			}
		}
		return !ok
	})
	return found, ok
}

// everywhereProp reports whether property p of the program is public or
// internal and not deprecated with level HIDDEN.
func everywhereProp(p *types.VarSym) bool {
	v, ok := propVisibility(p)
	if !ok || v != syntax.Public && v != syntax.Internal || p.InheritsProtected {
		return false
	}
	switch d := p.Decl.(type) {
	case *syntax.PropDecl:
		return d.Recv == nil && !d.Hidden()
	case *syntax.CtorParam:
		return !d.Hidden()
	}
	return false
}

// extFunShadowed reports extension function d if a member function of
// its receiver's class shadows it, or else a member property whose value
// has an invoke operator that does.
func (c *Checker) extFunShadowed(d *syntax.FunDecl) {
	e := d.Sym
	ensureFun(e)
	if c.anyMemberShadows(e) || c.builtinMemberShadows(e) || c.numberConversionShadows(e) {
		c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
		return
	}
	if e.Recv == types.StringType {
		// String's Java methods are hidden but those it inherits from
		// CharSequence, as its default chars() and isEmpty().
		if cs := c.u.ext.class("java/lang/CharSequence"); cs != nil {
			for _, m := range c.javaShadowingFuns(cs, ownType(cs), d.Name) {
				if c.funShadows(m.f, m.subst, e) {
					c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
					return
				}
			}
		}
		return
	}
	cls := shadowClass(e.Recv)
	if cls == nil {
		return
	}
	this := ownType(cls)
	for _, m := range c.inheritedFuns(cls, this, d.Name) {
		if c.funShadows(m.f, m.subst, e) {
			c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
			return
		}
	}
	for _, m := range c.javaShadowingFuns(cls, this, d.Name) {
		if c.funShadows(m.f, m.subst, e) {
			c.warnf(d.P, "EXTENSION_SHADOWED_BY_MEMBER", "extension is shadowed by a member: %s", d.Name)
			return
		}
	}
	p, ok := c.shadowingProp(e.Recv, d.Name)
	if !ok || p.ctx {
		return
	}
	pc := shadowClass(c.memberSubst(this, p.owner).Apply(p.typ))
	if pc == nil || isJavaShadowClass(pc) {
		return
	}
	for _, m := range c.inheritedFuns(pc, ownType(pc), "invoke") {
		if m.f.Operator && c.funShadows(m.f, m.subst, e) {
			c.warnf(d.P, "EXTENSION_FUNCTION_SHADOWED_BY_MEMBER_PROPERTY_WITH_INVOKE", "extension is shadowed by a member property %s with an invoke operator", d.Name)
			return
		}
	}
}

// memberFun is a member function, with the substitution of its owner's
// type parameters that the class it is a member of inherits it with.
type memberFun struct {
	f     *types.FunSym
	subst types.Subst
}

// inheritedFuns returns the member functions name of cls, whose type is
// this, declared or inherited, that are visible everywhere and not
// deprecated with level HIDDEN, of the program's classes and the Kotlin
// ones of the class path.
func (c *Checker) inheritedFuns(cls *types.ClassSym, this types.Type, name string) []memberFun {
	var out []memberFun
	cls.Supertypes(func(s *types.ClassSym) bool {
		if s.External && !s.FromKotlin || s.Java != nil {
			return true
		}
		for _, f := range s.Methods[name] {
			if f.Static || f.Ext || f.Hidden || f.Unsupported || f.Protected || f.Private || f.PackagePrivate {
				continue
			}
			if v := memberVisibility(f); v != syntax.Public && v != syntax.Internal {
				continue
			}
			if s.External && f.Module != "" {
				continue // internal to another module
			}
			if len(f.Params) > 0 && c.javaOverrides(cls, this, f) {
				continue // the Java override's parameter names aren't stable
			}
			out = append(out, memberFun{f, c.memberSubst(this, s)})
		}
		return true
	})
	return out
}

// javaOverrides reports whether a Java class among cls, whose type is
// this, and its supertypes overrides Kotlin member function f.
func (c *Checker) javaOverrides(cls *types.ClassSym, this types.Type, f *types.FunSym) bool {
	for _, g := range c.javaMethods(cls, f.Name) {
		if o := g.Owner; o != nil && o != f.Owner && isJavaShadowClass(o) && f.Owner != nil && o.IsSubclassOf(f.Owner) && c.sameParams(this, g, f) {
			return true
		}
	}
	return false
}

// anyMemberShadows reports whether one of Any's members, which every
// class has, shadows extension function e: equals(other: Any?),
// hashCode() and toString().
func (c *Checker) anyMemberShadows(e *types.FunSym) bool {
	if len(e.TypeParams) > 0 || e.Infix || slices.ContainsFunc(e.Params, func(p *types.VarSym) bool { return p.Default || p.Vararg }) {
		return false
	}
	switch e.Name {
	case "equals":
		return len(e.Params) == 1 && e.Params[0].Name == "other" && certainCastType(e.Params[0].Type)
	case "hashCode", "toString":
		return len(e.Params) == 0 && !e.Operator
	}
	return false
}

// builtinPropShadows reports whether a member property name of the
// built-in type recv shadows an extension property: the size of a
// collection, a map or an array, and the length of a string or another
// CharSequence.
func (c *Checker) builtinPropShadows(recv types.Type, name string) bool {
	switch name {
	case "size":
		return recv.K == types.Class && recv.C != nil && (recv.IsArray() || c.isSubclassOfJava(recv.C, "java/util/Collection") || c.isSubclassOfJava(recv.C, "java/util/Map"))
	case "length":
		return recv.K == types.String || recv.K == types.Class && recv.C != nil && c.isSubclassOfJava(recv.C, "java/lang/CharSequence")
	}
	return false
}

// mappedProps are the member properties of the Kotlin classes that Java
// classes map to, by the Java class: a Java subclass has them too, as an
// ArrayList's size or an exception's message.
var mappedProps = map[string]map[string]bool{
	"java/lang/Throwable":    {"message": true, "cause": true},
	"java/lang/CharSequence": {"length": true},
	"java/util/Collection":   {"size": true},
	"java/util/Map":          {"size": true, "keys": true, "values": true, "entries": true},
	"java/util/Map$Entry":    {"key": true, "value": true},
}

// mappedAccessors are the Java methods of the classes Kotlin maps to its
// own that are the Kotlin classes' properties, or another function, and
// no members of their name, in those classes and their subclasses.
var mappedAccessors = map[string][]string{
	"java/lang/Throwable":    {"getMessage", "getCause"},
	"java/lang/CharSequence": {"length", "charAt"},
	"java/lang/Enum":         {"name", "ordinal"},
	"java/util/Collection":   {"size"},
	"java/util/Map":          {"size", "keySet", "values", "entrySet"},
	"java/util/Map$Entry":    {"getKey", "getValue"},
}

// mappedAccessor reports whether name is one of mappedAccessors' methods
// of a class cls is or extends.
func (c *Checker) mappedAccessor(cls *types.ClassSym, name string) bool {
	for m, names := range mappedAccessors {
		if slices.Contains(names, name) && c.isSubclassOfJava(cls, m) {
			return true
		}
	}
	return false
}

// javaShadowingFuns returns the member functions name of cls, whose type
// is this, that Java classes declare and that shadow extensions, as
// javaMethods gives them, an override hiding those it overrides: those
// visible everywhere without parameters, as a Java method's parameter
// names aren't stable, and those of a Java class Kotlin maps to its own,
// whose parameters have the Kotlin class's names (List.get(index)).
func (c *Checker) javaShadowingFuns(cls *types.ClassSym, this types.Type, name string) []memberFun {
	if c.mappedAccessor(cls, name) {
		return nil
	}
	var out []memberFun
	for _, f := range c.javaMethods(cls, name) {
		o := f.Owner
		if o == nil || !isJavaShadowClass(o) || f.Static || f.Ext || f.Hidden || f.Unsupported || f.Protected || f.Private || f.PackagePrivate {
			continue
		}
		if len(f.Params) > 0 && !stableParamNames(f) {
			continue
		}
		out = append(out, memberFun{f, c.memberSubst(this, o)})
	}
	return out
}

// numberConversionShadows reports whether one of the conversions of
// Kotlin's Number, which a Java subclass of java.lang.Number has too,
// shadows extension function e: BigDecimal.toDouble().
func (c *Checker) numberConversionShadows(e *types.FunSym) bool {
	if _, _, ok := conversion(e.Name); !ok || len(e.Params) > 0 || len(e.TypeParams) > 0 || e.Infix {
		return false
	}
	cls := shadowClass(e.Recv)
	return cls != nil && c.isSubclassOfJava(cls, "java/lang/Number")
}

// builtinMember is a member function of a built-in type: the types and
// names of its parameters, and whether it is an operator and infix.
type builtinMember struct {
	params       []types.Type
	names        []string
	op, infix    bool
	onlyNothing1 bool // Array<T>.set(index, value: T): only a Nothing is a T
}

// builtinMembers returns the member functions name of built-in type
// recv, as Kotlin's built-in declarations give them: those of the
// numbers, Char, Boolean, String and the arrays. Any's are anyMemberShadows'.
func builtinMembers(recv types.Type, name string) []builtinMember {
	other := func(op, infix bool, ts ...types.Type) []builtinMember {
		var ms []builtinMember
		for _, t := range ts {
			ms = append(ms, builtinMember{params: []types.Type{t}, names: []string{"other"}, op: op, infix: infix})
		}
		return ms
	}
	none := func(op bool) []builtinMember { return []builtinMember{{op: op}} }
	numbers := []types.Type{types.ByteType, types.ShortType, types.IntType, types.LongType, types.FloatType, types.DoubleType}
	integral := numbers[:4]
	switch {
	case recv.IsNumeric():
		if _, _, ok := conversion(name); ok {
			return none(false)
		}
		switch name {
		case "plus", "minus", "times", "div", "rem", "compareTo":
			return other(true, false, numbers...)
		case "inc", "dec", "unaryPlus", "unaryMinus":
			return none(true)
		case "rangeTo", "rangeUntil":
			if slices.Contains(integral, recv) {
				return other(true, false, integral...)
			}
		case "and", "or", "xor":
			if recv == types.IntType || recv == types.LongType {
				return other(false, true, recv)
			}
		case "shl", "shr", "ushr":
			if recv == types.IntType || recv == types.LongType {
				return []builtinMember{{params: []types.Type{types.IntType}, names: []string{"bitCount"}, infix: true}}
			}
		case "inv":
			if recv == types.IntType || recv == types.LongType {
				return none(false)
			}
		}
	case recv == types.CharType:
		if _, _, ok := conversion(name); ok {
			return none(false)
		}
		switch name {
		case "compareTo", "rangeTo", "rangeUntil":
			return other(true, false, types.CharType)
		case "plus":
			return other(true, false, types.IntType)
		case "minus":
			return other(true, false, types.CharType, types.IntType)
		case "inc", "dec":
			return none(true)
		}
	case recv == types.BoolType:
		switch name {
		case "not":
			return none(true)
		case "and", "or", "xor":
			return other(false, true, types.BoolType)
		case "compareTo":
			return other(true, false, types.BoolType)
		}
	case recv == types.StringType:
		switch name {
		case "get":
			return []builtinMember{{params: []types.Type{types.IntType}, names: []string{"index"}, op: true}}
		case "plus":
			return other(true, false, types.AnyType.Nullable())
		case "compareTo":
			return other(true, false, types.StringType)
		case "subSequence":
			return []builtinMember{{params: []types.Type{types.IntType, types.IntType}, names: []string{"startIndex", "endIndex"}}}
		}
	case recv.IsArray():
		switch name {
		case "get":
			return []builtinMember{{params: []types.Type{types.IntType}, names: []string{"index"}, op: true}}
		case "iterator":
			return none(true)
		case "set":
			if recv.C == types.ArrayClass {
				return []builtinMember{{params: []types.Type{types.IntType, types.NothingType}, names: []string{"index", "value"}, op: true, onlyNothing1: true}}
			}
			return []builtinMember{{params: []types.Type{types.IntType, types.ArrayElem(recv)}, names: []string{"index", "value"}, op: true}}
		}
	}
	return nil
}

// builtinMemberShadows reports whether a member function of the built-in
// type of extension function e's receiver shadows it, as funShadows
// judges a member: Int.toLong(), Char.minus(other: Int), String.get(index:
// Int), IntArray.set(index: Int, value: Int), and a CharSequence's
// get(index: Int).
func (c *Checker) builtinMemberShadows(e *types.FunSym) bool {
	if len(e.TypeParams) > 0 || e.Recv.N {
		return false
	}
	ms := builtinMembers(e.Recv, e.Name)
	if cls := shadowClass(e.Recv); e.Name == "get" && cls != nil && c.isSubclassOfJava(cls, "java/lang/CharSequence") &&
		!slices.ContainsFunc(c.javaMethods(cls, "charAt"), func(f *types.FunSym) bool {
			return f.Owner != nil && f.Owner.Name != "java/lang/CharSequence" && isJavaShadowClass(f.Owner)
		}) {
		// CharSequence's get(index), Java's charAt, unless a Java class
		// overrides it, as StringBuilder does.
		ms = builtinMembers(types.StringType, "get")
	}
	for _, m := range ms {
		if len(m.params) != len(e.Params) || e.Operator && !m.op || e.Infix && !m.infix {
			continue
		}
		ok := true
		for i, p := range e.Params {
			if p.Default || p.Vararg || p.Name != m.names[i] || !certainCastType(p.Type) {
				ok = false
				break
			}
			if m.onlyNothing1 && i == 1 {
				ok = p.Type.K == types.Nothing && !p.Type.N
			} else {
				ok = c.subtype(p.Type, m.params[i])
			}
			if !ok {
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// funShadows reports whether member function m, its owner's type
// parameters substituted by sub, shadows extension function e, as
// kotlinc's shadows decides: m takes the parameters e does, by name,
// default values and varargs, at least as generally, and needs no
// context parameter e doesn't have, and m is an operator and infix if e
// is.
func (c *Checker) funShadows(m *types.FunSym, sub types.Subst, e *types.FunSym) bool {
	ensureFun(m)
	switch {
	case m.Ext, len(m.Params) != len(e.Params), len(m.TypeParams) != len(e.TypeParams),
		e.Operator && !m.Operator, e.Infix && !m.Infix:
		return false
	}
	for i, ep := range e.Params {
		mp := m.Params[i]
		if ep.Vararg != mp.Vararg || ep.Default && !mp.Default || ep.Name != mp.Name || ep.Name == "" {
			return false
		}
		if !certainCastType(ep.Type) || hasInvalid(mp.Type, 0) || mp.Type.K == types.Invalid {
			return false
		}
	}
	sys := newSystem(c)
	vars := sys.fresh(m.TypeParams, sub, syntax.Pos{})
	for _, p := range m.TypeParams {
		v := vars[p].T
		for _, b := range p.Bounds {
			sys.sub(v, vars.ApplyIn(b))
		}
	}
	for i, ep := range e.Params {
		sys.sub(ep.Type, vars.ApplyIn(m.Params[i].Type))
	}
	if !sys.ok {
		return false
	}
	// Each of m's context parameters needs one of e's that is at least as
	// specific.
	for _, mc := range m.Contexts {
		mt := vars.ApplyIn(mc.Type)
		if mt.Has(func(t types.Type) bool { return t.K == types.TypeVar }) {
			return false
		}
		if !slices.ContainsFunc(e.Contexts, func(ec *types.VarSym) bool { return c.subtype(ec.Type, mt) }) {
			return false
		}
	}
	return true
}
