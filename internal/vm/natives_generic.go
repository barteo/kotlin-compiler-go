package vm

import (
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// This file has generic signatures (JVMS 4.7.9.1) as java.lang.reflect
// has them: Class's type parameters and generic supertypes, the generic
// types of methods and fields, the Type classes ParameterizedType,
// TypeVariable, WildcardType and GenericArrayType, and toGenericString.

// gtype is a type of a generic signature.
type gtype struct {
	// kind is 'L' a class type, 'T' a type variable, '[' an array, a
	// primitive's descriptor, or a wildcard: '*' ?, '+' ? extends, '-' ?
	// super.
	kind  byte
	name  string   // a class's internal name, or a type variable's name
	args  []*gtype // a class type's arguments
	owner *gtype   // the parameterized class a class type is inner to
	elem  *gtype   // an array's element, or a bounded wildcard's bound
}

// gformal is a formal type parameter.
type gformal struct {
	name   string
	class  *gtype // its class bound, or nil
	ifaces []*gtype
}

type gsig struct {
	formals []gformal
	super   *gtype   // a class's
	ifaces  []*gtype // a class's
	params  []*gtype // a method's
	ret     *gtype   // a method's
	throws  []*gtype // a method's
	field   *gtype   // a field's
}

type sigReader struct {
	s  string
	i  int
	ok bool
}

func (r *sigReader) peek() byte {
	if r.i < len(r.s) {
		return r.s[r.i]
	}
	return 0
}

func (r *sigReader) next() byte {
	c := r.peek()
	if c == 0 {
		r.ok = false
		return 0
	}
	r.i++
	return c
}

func (r *sigReader) until(delims string) string {
	start := r.i
	for r.i < len(r.s) && !strings.ContainsRune(delims, rune(r.s[r.i])) {
		r.i++
	}
	if r.i >= len(r.s) {
		r.ok = false
	}
	return r.s[start:r.i]
}

func (r *sigReader) formals() []gformal {
	if r.peek() != '<' {
		return nil
	}
	r.i++
	var fs []gformal
	for r.ok && r.peek() != '>' {
		f := gformal{name: r.until(":")}
		r.next()
		if c := r.peek(); c != ':' && c != '>' {
			f.class = r.ref()
		}
		for r.ok && r.peek() == ':' {
			r.i++
			f.ifaces = append(f.ifaces, r.ref())
		}
		fs = append(fs, f)
	}
	r.next()
	return fs
}

func (r *sigReader) ref() *gtype {
	switch c := r.next(); c {
	case 'L':
		var g *gtype
		name := ""
		for r.ok {
			part := r.until("<.;")
			if name == "" {
				name = part
			} else {
				name += "$" + part
			}
			cur := &gtype{kind: 'L', name: name, owner: g}
			if r.peek() == '<' {
				r.i++
				for r.ok && r.peek() != '>' {
					cur.args = append(cur.args, r.arg())
				}
				r.next()
			}
			g = cur
			if r.next() != '.' {
				break
			}
		}
		// An owner without arguments is no parameterized owner.
		if g != nil && g.owner != nil && !g.owner.generic() {
			g.owner = nil
		}
		return g
	case 'T':
		g := &gtype{kind: 'T', name: r.until(";")}
		r.next()
		return g
	case '[':
		return &gtype{kind: '[', elem: r.ref()}
	case 'B', 'C', 'D', 'F', 'I', 'J', 'S', 'Z', 'V':
		return &gtype{kind: c}
	}
	r.ok = false
	return &gtype{kind: 'L', name: "java/lang/Object"}
}

func (r *sigReader) arg() *gtype {
	switch c := r.peek(); c {
	case '*':
		r.i++
		return &gtype{kind: '*'}
	case '+', '-':
		r.i++
		return &gtype{kind: c, elem: r.ref()}
	}
	return r.ref()
}

func (g *gtype) generic() bool {
	switch g.kind {
	case 'L':
		return len(g.args) > 0 || g.owner != nil
	case '[':
		return g.elem.generic()
	case 'T', '*', '+', '-':
		return true
	}
	return false
}

func parseClassSig(s string) *gsig {
	r := &sigReader{s: s, ok: true}
	g := &gsig{formals: r.formals(), super: r.ref()}
	for r.ok && r.i < len(s) {
		g.ifaces = append(g.ifaces, r.ref())
	}
	if !r.ok {
		return nil
	}
	return g
}

func parseMethodSig(s string) *gsig {
	r := &sigReader{s: s, ok: true}
	g := &gsig{formals: r.formals()}
	if r.next() != '(' {
		return nil
	}
	for r.ok && r.peek() != ')' {
		g.params = append(g.params, r.ref())
	}
	r.next()
	g.ret = r.ref()
	for r.ok && r.peek() == '^' {
		r.i++
		g.throws = append(g.throws, r.ref())
	}
	if !r.ok {
		return nil
	}
	return g
}

func parseFieldSig(s string) *gsig {
	r := &sigReader{s: s, ok: true}
	g := &gsig{field: r.ref()}
	if !r.ok {
		return nil
	}
	return g
}

// descType is the gtype of a descriptor.
func descType(d string) *gtype {
	r := &sigReader{s: d, ok: true}
	return r.ref()
}

// typeName is Type.getTypeName of a gtype.
func (g *gtype) typeName() string {
	switch g.kind {
	case 'L':
		var b strings.Builder
		if g.owner != nil {
			b.WriteString(g.owner.typeName() + "$" + strings.ReplaceAll(strings.TrimPrefix(g.name, g.owner.name+"$"), "/", "."))
		} else {
			b.WriteString(strings.ReplaceAll(g.name, "/", "."))
		}
		if len(g.args) > 0 {
			b.WriteString("<")
			for i, a := range g.args {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(a.typeName())
			}
			b.WriteString(">")
		}
		return b.String()
	case 'T':
		return g.name
	case '[':
		return g.elem.typeName() + "[]"
	case '*':
		return "?"
	case '+':
		if g.elem.kind == 'L' && g.elem.name == "java/lang/Object" && len(g.elem.args) == 0 {
			return "?"
		}
		return "? extends " + g.elem.typeName()
	case '-':
		return "? super " + g.elem.typeName()
	}
	return primNames[g.kind]
}

// gscope is where a signature's type variables are declared.
type gscope struct {
	formals []gformal
	decl    *Object // the GenericDeclaration: a Class or an Executable
	parent  *gscope
}

func (vm *VM) classSig(c *Class) *gsig {
	if c.info == nil || c.info.Sig == "" {
		return nil
	}
	return parseClassSig(c.info.Sig)
}

func memberSig(c *Class, name, desc string, field bool) string {
	if c.info == nil {
		return ""
	}
	ms := c.info.Methods
	if field {
		ms = c.info.Fields
	}
	for _, m := range ms {
		if m.Name == name && (field || m.Desc == desc) {
			return m.Sig
		}
	}
	return ""
}

func methodSig(m *Method) *gsig {
	if s := memberSig(m.Class, m.Name, m.Desc, false); s != "" {
		return parseMethodSig(s)
	}
	return nil
}

func (t *Thread) classScope(c *Class) *gscope {
	sc := &gscope{decl: c.Mirror()}
	if g := t.vm.classSig(c); g != nil {
		sc.formals = g.formals
	}
	r := c.reflectInfo()
	switch {
	case r.EnclosingClass != "":
		if ec, err := t.vm.Load(r.EnclosingClass); err == nil {
			if m := ec.methods[r.EnclosingName+r.EnclosingDesc]; m != nil {
				sc.parent = t.methodScope(m, nil)
			} else {
				sc.parent = t.classScope(ec)
			}
		}
	case c.info != nil && c.info.Inner != nil && c.info.Inner.Outer != "":
		if oc, err := t.vm.Load(c.info.Inner.Outer); err == nil {
			sc.parent = t.classScope(oc)
		}
	}
	return sc
}

func (t *Thread) methodScope(m *Method, decl *Object) *gscope {
	if decl == nil {
		decl = t.methodObj(m)
	}
	sc := &gscope{decl: decl, parent: t.classScope(m.Class)}
	if g := methodSig(m); g != nil {
		sc.formals = g.formals
	}
	return sc
}

// typeRef is the payload of the Type objects: a gtype in its scope.
type typeRef struct {
	g  *gtype
	sc *gscope
	f  *gformal // a TypeVariable's declaration, or nil
}

// typeObj returns the java.lang.reflect.Type of a gtype.
func (t *Thread) typeObj(g *gtype, sc *gscope) (*Object, *Object) {
	switch g.kind {
	case 'L':
		if len(g.args) == 0 && g.owner == nil {
			c, err := t.vm.Load(g.name)
			if err != nil {
				return nil, t.linkError(err)
			}
			return c.Mirror(), nil
		}
		return t.vm.newGo("java/lang/reflect/ParameterizedType$Impl", &typeRef{g: g, sc: sc}), nil
	case '[':
		if !g.generic() {
			c, err := t.vm.descClass(g.descriptor())
			if err != nil {
				return nil, t.linkError(err)
			}
			return c.Mirror(), nil
		}
		return t.vm.newGo("java/lang/reflect/GenericArrayType$Impl", &typeRef{g: g, sc: sc}), nil
	case 'T':
		var f *gformal
		decl := sc
		for s := sc; s != nil && f == nil; s = s.parent {
			for i := range s.formals {
				if s.formals[i].name == g.name {
					f, decl = &s.formals[i], s
					break
				}
			}
		}
		return t.vm.newGo("java/lang/reflect/TypeVariable$Impl", &typeRef{g: g, sc: decl, f: f}), nil
	case '*', '+', '-':
		return t.vm.newGo("java/lang/reflect/WildcardType$Impl", &typeRef{g: g, sc: sc}), nil
	}
	return t.vm.primitive(g.kind).Mirror(), nil
}

func (g *gtype) descriptor() string {
	switch g.kind {
	case 'L':
		return "L" + g.name + ";"
	case '[':
		return "[" + g.elem.descriptor()
	case 'T', '*', '+', '-':
		return "Ljava/lang/Object;"
	}
	return string(g.kind)
}

func (t *Thread) typeArray(gs []*gtype, sc *gscope, elem string) (*Object, *Object) {
	os := make([]*Object, len(gs))
	for i, g := range gs {
		o, exc := t.typeObj(g, sc)
		if exc != nil {
			return nil, exc
		}
		os[i] = o
	}
	return t.vm.NewObjectArray(elem, os), nil
}

const typeD = "Ljava/lang/reflect/Type;"

var objectType = &gtype{kind: 'L', name: "java/lang/Object"}

// bounds are a type parameter's bounds, as TypeVariable.getBounds.
func (f *gformal) bounds() []*gtype {
	var bs []*gtype
	if f.class != nil {
		bs = append(bs, f.class)
	}
	bs = append(bs, f.ifaces...)
	if len(bs) == 0 {
		bs = []*gtype{objectType}
	}
	return bs
}

// formalString is Executable.typeVarBounds.
func formalString(f gformal) string {
	bs := f.bounds()
	if len(bs) == 1 && bs[0].kind == 'L' && bs[0].name == "java/lang/Object" && len(bs[0].args) == 0 {
		return f.name
	}
	var ns []string
	for _, b := range bs {
		ns = append(ns, b.typeName())
	}
	return f.name + " extends " + strings.Join(ns, " & ")
}

// execTypes are an executable's generic parameter, return and exception
// types, or its descriptor's if it has no signature.
type execTypes struct {
	formals []gformal
	params  []*gtype // as getGenericParameterTypes
	all     []*gtype // as getAllGenericParameterTypes
	ret     *gtype
	throws  []*gtype
}

func execTypesOf(m *Method) *execTypes {
	var raw []*gtype
	for _, p := range paramTypes(m.Desc) {
		raw = append(raw, descType(p))
	}
	e := &execTypes{params: raw, all: raw, ret: descType(retDesc(m.Desc))}
	for _, ex := range m.Class.methodInfo(m).Exceptions {
		e.throws = append(e.throws, &gtype{kind: 'L', name: ex})
	}
	g := methodSig(m)
	if g == nil {
		return e
	}
	e.formals, e.params, e.ret = g.formals, g.params, g.ret
	if len(g.throws) > 0 {
		e.throws = g.throws
	}
	info := m.Class.methodInfo(m)
	switch {
	case len(info.ParamAccess) == len(raw):
		e.all = make([]*gtype, len(raw))
		j := 0
		for i := range raw {
			if info.ParamAccess[i]&(cf.AccSynthetic|0x8000) != 0 || j >= len(g.params) {
				e.all[i] = raw[i]
			} else {
				e.all[i] = g.params[j]
				j++
			}
		}
	case len(g.params) == len(raw):
		e.all = g.params
	}
	return e
}

// printModifiers is Executable.printModifiersIfNonzero.
func printModifiers(b *strings.Builder, mod int32, isDefault bool) {
	if mod != 0 && !isDefault {
		b.WriteString(modifierString(mod) + " ")
		return
	}
	if access := mod & 7; access != 0 {
		b.WriteString(modifierString(access) + " ")
	}
	if isDefault {
		b.WriteString("default ")
	}
	if mod &^= 7; mod != 0 {
		b.WriteString(modifierString(mod) + " ")
	}
}

func isDefaultMethod(m *Method) bool {
	return m.Name != "<init>" && m.Class.IsInterface() && m.Access&(cf.AccAbstract|cf.AccStatic|cf.AccPublic) == cf.AccPublic
}

// memberString is Method's, Constructor's or Field's toString, or its
// toGenericString if generic.
func (vm *VM) memberString(mb *member, generic bool) string {
	var b strings.Builder
	if f := mb.f; f != nil {
		printModifiers(&b, int32(f.Access&fieldModifiers), false)
		typ := descType(f.Desc)
		if generic {
			if s := memberSig(f.Class, f.Name, f.Desc, true); s != "" {
				if g := parseFieldSig(s); g != nil {
					typ = g.field
				}
			}
		}
		b.WriteString(typ.typeName() + " " + f.Class.typeName() + "." + f.Name)
		return b.String()
	}
	m := mb.m
	ctor := m.Name == "<init>"
	mask := int32(methodModifiers)
	if ctor {
		mask = constructorModifiers
	}
	printModifiers(&b, int32(m.Access)&mask, isDefaultMethod(m))
	e := execTypesOf(m)
	params := e.all
	if !generic {
		params = nil
		for _, p := range paramTypes(m.Desc) {
			params = append(params, descType(p))
		}
		e.ret = descType(retDesc(m.Desc))
		e.throws = nil
		for _, ex := range m.Class.methodInfo(m).Exceptions {
			e.throws = append(e.throws, &gtype{kind: 'L', name: ex})
		}
	} else if len(e.formals) > 0 {
		var fs []string
		for _, f := range e.formals {
			fs = append(fs, formalString(f))
		}
		b.WriteString("<" + strings.Join(fs, ",") + "> ")
	}
	if ctor {
		b.WriteString(m.Class.typeName())
	} else {
		b.WriteString(e.ret.typeName() + " " + m.Class.typeName() + "." + m.Name)
	}
	var ps []string
	for i, p := range params {
		s := p.typeName()
		if generic && m.Access&0x80 != 0 && i == len(params)-1 && strings.HasSuffix(s, "[]") {
			s = s[:len(s)-2] + "..."
		}
		ps = append(ps, s)
	}
	b.WriteString("(" + strings.Join(ps, ",") + ")")
	if len(e.throws) > 0 {
		var es []string
		for _, ex := range e.throws {
			es = append(es, ex.typeName())
		}
		b.WriteString(" throws " + strings.Join(es, ","))
	}
	return b.String()
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj   = "Ljava/lang/Object;"
		str   = "Ljava/lang/String;"
		types = "[Ljava/lang/reflect/Type;"
		tvars = "[Ljava/lang/reflect/TypeVariable;"
	)
	ref := func(a []Value) *typeRef { return a[0].R.native.(*typeRef) }
	typeString := nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ref(a).g.typeName()), nil })
	typeHash := nat(func(t *Thread, a []Value) (Value, *Object) { return Int(javaStringHash(ref(a).g.typeName())), nil })
	sameType := func(kind string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil || o.class.Name != kind {
				return Bool(false), nil
			}
			x, y := ref(a), o.native.(*typeRef)
			return Bool(x.g.typeName() == y.g.typeName() && x.sc.decl == y.sc.decl), nil
		})
	}

	pt := "java/lang/reflect/ParameterizedType$Impl"
	defGoClass(pt, "", []string{"java/lang/reflect/ParameterizedType", "java/lang/reflect/Type"},
		"getActualTypeArguments()"+types, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			arr, exc := t.typeArray(r.g.args, r.sc, "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"getRawType()"+typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			c, err := t.vm.Load(ref(a).g.name)
			if err != nil {
				return void, t.linkError(err)
			}
			return Ref(c.Mirror()), nil
		}),
		"getOwnerType()"+typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			if r.g.owner != nil {
				o, exc := t.typeObj(r.g.owner, r.sc)
				return Ref(o), exc
			}
			c, err := t.vm.Load(r.g.name)
			if err != nil {
				return void, t.linkError(err)
			}
			if c.info != nil && c.info.Inner != nil && c.info.Inner.Outer != "" {
				if oc, err := t.vm.Load(c.info.Inner.Outer); err == nil {
					return Ref(oc.Mirror()), nil
				}
			}
			return void, nil
		}),
		"getTypeName()"+str, typeString,
		"toString()"+str, typeString,
		"hashCode()I", typeHash,
		"equals("+obj+")Z", sameType(pt),
	)
	ga := "java/lang/reflect/GenericArrayType$Impl"
	defGoClass(ga, "", []string{"java/lang/reflect/GenericArrayType", "java/lang/reflect/Type"},
		"getGenericComponentType()"+typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			o, exc := t.typeObj(r.g.elem, r.sc)
			return Ref(o), exc
		}),
		"getTypeName()"+str, typeString,
		"toString()"+str, typeString,
		"hashCode()I", typeHash,
		"equals("+obj+")Z", sameType(ga),
	)
	wt := "java/lang/reflect/WildcardType$Impl"
	defGoClass(wt, "", []string{"java/lang/reflect/WildcardType", "java/lang/reflect/Type"},
		"getUpperBounds()"+types, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			b := objectType
			if r.g.kind == '+' {
				b = r.g.elem
			}
			arr, exc := t.typeArray([]*gtype{b}, r.sc, "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"getLowerBounds()"+types, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			var bs []*gtype
			if r.g.kind == '-' {
				bs = []*gtype{r.g.elem}
			}
			arr, exc := t.typeArray(bs, r.sc, "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"getTypeName()"+str, typeString,
		"toString()"+str, typeString,
		"hashCode()I", typeHash,
		"equals("+obj+")Z", sameType(wt),
	)
	tv := "java/lang/reflect/TypeVariable$Impl"
	defGoClass(tv, "", []string{"java/lang/reflect/TypeVariable", "java/lang/reflect/Type"},
		"getBounds()"+types, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			bs := []*gtype{objectType}
			if r.f != nil {
				bs = r.f.bounds()
			}
			arr, exc := t.typeArray(bs, r.sc, "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"getGenericDeclaration()Ljava/lang/reflect/GenericDeclaration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(ref(a).sc.decl), nil
		}),
		"getName()"+str, typeString,
		"getTypeName()"+str, typeString,
		"toString()"+str, typeString,
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := ref(a)
			h, exc := t.hashCode(r.sc.decl)
			return Int(h ^ javaStringHash(r.g.name)), exc
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil || o.class.Name != tv {
				return Bool(false), nil
			}
			x, y := ref(a), o.native.(*typeRef)
			if x.g.name != y.g.name {
				return Bool(false), nil
			}
			eq, exc := t.keyEq(x.sc.decl, y.sc.decl)
			return Bool(eq), exc
		}),
		"getAnnotations()[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/lang/annotation/Annotation", nil)), nil
		}),
		"getDeclaredAnnotations()[Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/lang/annotation/Annotation", nil)), nil
		}),
		"getAnnotation(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)
	formalsArray := func(t *Thread, fs []gformal, sc *gscope) *Object {
		os := make([]*Object, len(fs))
		for i := range fs {
			os[i] = t.vm.newGo(tv, &typeRef{g: &gtype{kind: 'T', name: fs[i].name}, sc: sc, f: &fs[i]})
		}
		return t.vm.NewObjectArray("java/lang/reflect/TypeVariable", os)
	}

	// Class.
	klass := func(a []Value) *Class { return classOf(a[0].R) }
	reg("java/lang/Class",
		"getTypeParameters()"+tvars, nat(func(t *Thread, a []Value) (Value, *Object) {
			sc := t.classScope(klass(a))
			return Ref(formalsArray(t, sc.formals, sc)), nil
		}),
		"getGenericSuperclass()"+typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := klass(a)
			if c.IsInterface() || c.Super == nil || c.prim != 0 {
				return void, nil
			}
			g := t.vm.classSig(c)
			if g == nil {
				return Ref(c.Super.Mirror()), nil
			}
			o, exc := t.typeObj(g.super, t.classScope(c))
			return Ref(o), exc
		}),
		"getGenericInterfaces()"+types, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := klass(a)
			g := t.vm.classSig(c)
			if g == nil {
				os := make([]*Object, len(c.Interfaces))
				for i, k := range c.Interfaces {
					os[i] = k.Mirror()
				}
				return Ref(t.vm.NewObjectArray("java/lang/reflect/Type", os)), nil
			}
			arr, exc := t.typeArray(g.ifaces, t.classScope(c), "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
	)

	// Method, Constructor, Field and Parameter.
	mb := func(a []Value) *member { return a[0].R.native.(*member) }
	exec := []any{
		"getTypeParameters()" + tvars, nat(func(t *Thread, a []Value) (Value, *Object) {
			sc := t.methodScope(mb(a).m, a[0].R)
			return Ref(formalsArray(t, sc.formals, sc)), nil
		}),
		"getGenericParameterTypes()" + types, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			arr, exc := t.typeArray(execTypesOf(m).params, t.methodScope(m, a[0].R), "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"getGenericExceptionTypes()" + types, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			arr, exc := t.typeArray(execTypesOf(m).throws, t.methodScope(m, a[0].R), "java/lang/reflect/Type")
			return Ref(arr), exc
		}),
		"toGenericString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a), true)), nil }),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a), false)), nil }),
	}
	genericNatives = map[string][]any{
		"java/lang/reflect/Executable":  exec,
		"java/lang/reflect/Constructor": exec,
		"java/lang/reflect/Method": append(cloneAny(exec),
			"getGenericReturnType()"+typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
				m := mb(a).m
				o, exc := t.typeObj(execTypesOf(m).ret, t.methodScope(m, a[0].R))
				return Ref(o), exc
			}),
		),
		"java/lang/reflect/Field": {
			"getGenericType()" + typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
				f := mb(a).f
				g := descType(f.Desc)
				if s := memberSig(f.Class, f.Name, f.Desc, true); s != "" {
					if fg := parseFieldSig(s); fg != nil {
						g = fg.field
					}
				}
				o, exc := t.typeObj(g, t.classScope(f.Class))
				return Ref(o), exc
			}),
			"toGenericString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a), true)), nil }),
			"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a), false)), nil }),
		},
		"java/lang/reflect/Parameter": {
			"getParameterizedType()" + typeD, nat(func(t *Thread, a []Value) (Value, *Object) {
				p := a[0].R.native.(*param)
				e := execTypesOf(p.m)
				g := descType(paramTypes(p.m.Desc)[p.i])
				if p.i < len(e.all) {
					g = e.all[p.i]
				}
				o, exc := t.typeObj(g, t.methodScope(p.m, p.exec))
				return Ref(o), exc
			}),
		},
	}
}

func cloneAny(xs []any) []any { return append([]any(nil), xs...) }

// genericNatives are registered by natives_reflect2.go's init, after its
// own natives, which they replace.
var genericNatives map[string][]any

func regGenericNatives() {
	for c, ns := range genericNatives {
		reg(c, ns...)
	}
}
