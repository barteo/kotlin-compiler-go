package vm

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// This file has java.lang.reflect's Method, Constructor, Field and
// Parameter, Class's member lookups, annotations and Proxy.

// member is the payload of a Method, Constructor or Field.
type member struct {
	m          *Method
	f          *Field
	accessible bool
}

// param is the payload of a Parameter.
type param struct {
	exec *Object
	m    *Method
	i    int
}

// reflectInfo returns a class's reflection details, or an empty set for
// a class without a class file.
func (c *Class) reflectInfo() *cf.Reflect {
	c.vm.reflMu.Lock()
	defer c.vm.reflMu.Unlock()
	if c.vm.refl == nil {
		c.vm.refl = map[*Class]*cf.Reflect{}
	}
	if r := c.vm.refl[c]; r != nil {
		return r
	}
	var r *cf.Reflect
	if c.prim == 0 && !c.IsArray() && !c.isGo() {
		if data, err := c.vm.classBytes(c.Name); err == nil {
			r, _ = cf.ParseReflect(data)
		}
	}
	if r == nil {
		r = &cf.Reflect{Fields: map[string]*cf.ReflectMember{}, Methods: map[string]*cf.ReflectMember{}}
	}
	c.vm.refl[c] = r
	return r
}

func (c *Class) methodInfo(m *Method) *cf.ReflectMember {
	if r := c.reflectInfo().Methods[m.Name+m.Desc]; r != nil {
		return r
	}
	return &cf.ReflectMember{}
}

// descClass returns the class of a type descriptor.
func (vm *VM) descClass(d string) (*Class, error) {
	switch d[0] {
	case 'L':
		return vm.Load(d[1 : len(d)-1])
	case '[':
		return vm.Load(d)
	}
	return vm.primitive(d[0]), nil
}

func (t *Thread) descMirror(d string) (*Object, *Object) {
	c, err := t.vm.descClass(d)
	if err != nil {
		return nil, t.linkError(err)
	}
	return c.Mirror(), nil
}

func (t *Thread) classArray(ds []string) (*Object, *Object) {
	cs := make([]*Object, len(ds))
	for i, d := range ds {
		m, exc := t.descMirror(d)
		if exc != nil {
			return nil, exc
		}
		cs[i] = m
	}
	return t.vm.NewObjectArray("java/lang/Class", cs), nil
}

// declaredMethods returns a class's methods in class-file order, which
// constructors are if ctors.
func (c *Class) declaredMethods(ctors bool) []*Method {
	var out []*Method
	add := func(m *Method) {
		if m == nil || m.Name == "<clinit>" || (m.Name == "<init>") != ctors {
			return
		}
		out = append(out, m)
	}
	if c.info != nil {
		for _, im := range c.info.Methods {
			add(c.methods[im.Name+im.Desc])
		}
		return out
	}
	keys := make([]string, 0, len(c.methods))
	for k := range c.methods {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		add(c.methods[k])
	}
	return out
}

func (t *Thread) methodObj(m *Method) *Object {
	class := "java/lang/reflect/Method"
	if m.Name == "<init>" {
		class = "java/lang/reflect/Constructor"
	}
	o := t.vm.alloc(t.vm.mustLoad(class))
	o.native = &member{m: m}
	return o
}

func (t *Thread) fieldObj(f *Field) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/lang/reflect/Field"))
	o.native = &member{f: f}
	return o
}

// publicMethods are a class's public methods and its supertypes', the
// first by name and descriptor, as getMethods has them.
func (c *Class) publicMethods() []*Method {
	var out []*Method
	seen := map[string]bool{}
	var walk func(k *Class, ifaces bool)
	walk = func(k *Class, ifaces bool) {
		for _, m := range k.declaredMethods(false) {
			key := m.Name + m.Desc
			if m.Access&cf.AccPublic == 0 || seen[key] || ifaces && m.Static() {
				continue
			}
			seen[key] = true
			out = append(out, m)
		}
	}
	for k := c; k != nil; k = k.Super {
		walk(k, false)
	}
	var walkIfaces func(k *Class)
	walkIfaces = func(k *Class) {
		for _, i := range k.Interfaces {
			walk(i, true)
			walkIfaces(i)
		}
	}
	for k := c; k != nil; k = k.Super {
		walkIfaces(k)
	}
	return out
}

func (c *Class) publicFields() []*Field {
	var out []*Field
	var walk func(k *Class)
	walk = func(k *Class) {
		for _, f := range k.fields {
			if f.Access&cf.AccPublic != 0 {
				out = append(out, f)
			}
		}
		for _, i := range k.Interfaces {
			walk(i)
		}
		if k.Super != nil {
			walk(k.Super)
		}
	}
	walk(c)
	return out
}

// methodsArray returns Method or Constructor objects.
func (t *Thread) methodsArray(ms []*Method, ctors bool) *Object {
	os := make([]*Object, len(ms))
	for i, m := range ms {
		os[i] = t.methodObj(m)
	}
	class := "java/lang/reflect/Method"
	if ctors {
		class = "java/lang/reflect/Constructor"
	}
	return t.vm.NewObjectArray(class, os)
}

// paramDescs returns the descriptors of an array of classes.
func (t *Thread) paramDescs(arr *Object) []string {
	if arr == nil {
		return nil
	}
	cs := arr.native.([]*Object)
	ds := make([]string, len(cs))
	for i, m := range cs {
		if m == nil {
			ds[i] = "?"
		} else {
			ds[i] = classOf(m).Descriptor()
		}
	}
	return ds
}

func methodToString(c *Class, name string, arr *Object) string {
	var ns []string
	if arr != nil {
		for _, m := range arr.native.([]*Object) {
			if m == nil {
				ns = append(ns, "null")
			} else {
				ns = append(ns, classOf(m).JavaName())
			}
		}
	}
	return c.JavaName() + "." + name + "(" + strings.Join(ns, ",") + ")"
}

func sameParams(m *Method, ds []string) bool {
	return slices.Equal(paramTypes(m.Desc), ds)
}

// pickMethod chooses among methods of the same parameters the one with
// the most specific return type, as getMethod does.
func pickMethod(ms []*Method) *Method {
	var best *Method
	for _, m := range ms {
		if best == nil {
			best = m
			continue
		}
		br, err1 := best.Class.vm.descClass(retDesc(best.Desc))
		mr, err2 := m.Class.vm.descClass(retDesc(m.Desc))
		if err1 == nil && err2 == nil && mr != br && mr.SubclassOf(br) {
			best = m
		}
	}
	return best
}

func retDesc(desc string) string { return desc[strings.IndexByte(desc, ')')+1:] }

// typeName is Class.getTypeName.
func (c *Class) typeName() string {
	if c.IsArray() {
		return c.Elem.typeName() + "[]"
	}
	return c.JavaName()
}

func descTypeName(vm *VM, d string) string {
	if c, err := vm.descClass(d); err == nil {
		return c.typeName()
	}
	return javaTypeName(d)
}

const (
	methodModifiers      = 0xD3F
	constructorModifiers = 0x7
	fieldModifiers       = 0xDF
)

func (m *member) modifiers() int32 {
	if m.f != nil {
		return int32(m.f.Access & fieldModifiers)
	}
	if m.m.Name == "<init>" {
		return int32(m.m.Access & constructorModifiers)
	}
	return int32(m.m.Access & methodModifiers)
}

// memberString is Method's, Constructor's or Field's toString.
func (vm *VM) memberString(mb *member) string {
	var b strings.Builder
	mods := mb.modifiers()
	if mb.m != nil && mb.m.Name != "<init>" && mb.m.Class.IsInterface() && mb.m.Access&(cf.AccAbstract|cf.AccStatic) == 0 && mb.m.Access&cf.AccPublic != 0 {
		mods &^= 0 // a default method
		if s := modifierString(mods); s != "" {
			b.WriteString(s + " ")
		}
		b.WriteString("default ")
	} else if mb.m != nil && mb.m.Class.IsInterface() {
		if s := modifierString(mods &^ cf.AccAbstract); s != "" {
			b.WriteString(s + " ")
		}
		if mods&cf.AccAbstract != 0 {
			b.Reset()
			if s := modifierString(mods); s != "" {
				b.WriteString(s + " ")
			}
		}
	} else if s := modifierString(mods); s != "" {
		b.WriteString(s + " ")
	}
	if mb.f != nil {
		b.WriteString(descTypeName(vm, mb.f.Desc) + " " + mb.f.Class.typeName() + "." + mb.f.Name)
		return b.String()
	}
	m := mb.m
	if m.Name == "<init>" {
		b.WriteString(m.Class.typeName())
	} else {
		b.WriteString(descTypeName(vm, retDesc(m.Desc)) + " " + m.Class.typeName() + "." + m.Name)
	}
	var ps []string
	for _, p := range paramTypes(m.Desc) {
		ps = append(ps, descTypeName(vm, p))
	}
	b.WriteString("(" + strings.Join(ps, ",") + ")")
	if ex := m.Class.methodInfo(m).Exceptions; len(ex) > 0 {
		var es []string
		for _, e := range ex {
			es = append(es, strings.ReplaceAll(e, "/", "."))
		}
		b.WriteString(" throws " + strings.Join(es, ","))
	}
	return b.String()
}

// callerClass is the class of the method that called the native running.
func (t *Thread) callerClass() *Class {
	for i := len(t.frames) - 2; i >= 0; i-- {
		c := t.frames[i].m.Class
		if !strings.HasPrefix(c.Name, "java/lang/reflect/") {
			return c
		}
	}
	return nil
}

// checkAccess is reflection's access check of a member.
func (t *Thread) checkAccess(mb *member, c *Class, access uint16) *Object {
	if mb.accessible || access&cf.AccPrivate == 0 {
		return nil
	}
	caller := t.callerClass()
	if caller == nil || caller == c || caller.outermost() == c.outermost() {
		return nil
	}
	return t.throwNew("java/lang/IllegalAccessException", "class "+caller.JavaName()+" cannot access a member of class "+
		c.JavaName()+" with modifiers \""+modifierString(int32(access&(fieldModifiers|methodModifiers)))+"\"")
}

func (c *Class) outermost() *Class {
	k := c
	for k.info != nil && k.info.Inner != nil && k.info.Inner.Outer != "" {
		o, err := c.vm.Load(k.info.Inner.Outer)
		if err != nil {
			break
		}
		k = o
	}
	return k
}

// unboxArg converts an argument to a parameter of descriptor d.
func (t *Thread) unboxArg(o *Object, d string) (Value, *Object) {
	if d[0] == 'L' || d[0] == '[' {
		if o != nil {
			c, err := t.vm.descClass(d)
			if err != nil {
				return void, t.linkError(err)
			}
			if !o.class.SubclassOf(c) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
			}
		}
		return Ref(o), nil
	}
	if o == nil {
		return void, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	k, v := unbox(o)
	if k == 0 || !widens(k, d[0]) {
		return void, t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
	}
	return widen(v, k, d[0]), nil
}

func (t *Thread) boxResult(v Value, d string) *Object {
	switch d[0] {
	case 'V':
		return nil
	case 'L', '[':
		return v.R
	}
	return t.vm.box(v, d[0])
}

// invokeMember calls a method or constructor reflectively.
func (t *Thread) invokeMember(mb *member, recv *Object, argArr *Object, construct bool) (Value, *Object) {
	m := mb.m
	c := m.Class
	if exc := t.checkAccess(mb, c, m.Access); exc != nil {
		return void, exc
	}
	var args []*Object
	if argArr != nil {
		args = argArr.native.([]*Object)
	}
	ps := paramTypes(m.Desc)
	if len(args) != len(ps) {
		return void, t.throwNew("java/lang/IllegalArgumentException", "wrong number of arguments: "+strconv.Itoa(len(args))+" expected: "+strconv.Itoa(len(ps)))
	}
	vals := make([]Value, 0, len(ps)+1)
	target := m
	switch {
	case construct:
		if c.Access&cf.AccAbstract != 0 {
			return void, t.throwNew("java/lang/InstantiationException", "")
		}
		if exc := t.initClass(c); exc != nil {
			return void, exc
		}
		recv = t.vm.alloc(c)
		vals = append(vals, Ref(recv))
	case m.Static():
		if exc := t.initClass(c); exc != nil {
			return void, exc
		}
	default:
		if recv == nil {
			return void, t.npe("Cannot invoke \"Object.getClass()\" because \"obj\" is null")
		}
		if !recv.class.SubclassOf(c) {
			return void, t.throwNew("java/lang/IllegalArgumentException", "object is not an instance of declaring class")
		}
		if m.Access&cf.AccPrivate == 0 {
			if v := recv.class.findVirtual(m.Name + m.Desc); v != nil {
				target = v
			}
		}
		vals = append(vals, Ref(recv))
	}
	for i, p := range ps {
		v, exc := t.unboxArg(args[i], p)
		if exc != nil {
			return void, exc
		}
		vals = append(vals, v)
	}
	v, exc := t.Invoke(target, vals...)
	if exc != nil {
		return void, t.newThrowable("java/lang/reflect/InvocationTargetException", nil, exc)
	}
	if construct {
		return Ref(recv), nil
	}
	return Ref(t.boxResult(v, retDesc(m.Desc))), nil
}

// fieldLoc returns where a field's value is, checking the object.
func (t *Thread) fieldLoc(mb *member, o *Object) (*Value, *Object) {
	f := mb.f
	if f.Static() {
		if exc := t.initClass(f.Class); exc != nil {
			return nil, exc
		}
		return &f.Class.statics[f.slot], nil
	}
	if o == nil {
		return nil, t.npe("Cannot invoke \"Object.getClass()\" because \"obj\" is null")
	}
	if !o.class.SubclassOf(f.Class) {
		return nil, t.throwNew("java/lang/IllegalArgumentException", "Can not get "+f.Class.JavaName()+" field "+
			f.Class.JavaName()+"."+f.Name+" on "+o.class.JavaName())
	}
	return &o.fields[f.slot], nil
}

// ---- Annotations ----

// annotationObj returns an annotation's instance, or nil if its class
// isn't there.
func (t *Thread) annotationObj(a cf.Annotation) (*Object, *Object) {
	c, err := t.vm.descClass(a.Type)
	if err != nil || !c.IsInterface() {
		return nil, nil
	}
	vals := map[string]Value{}
	var names []string
	for _, m := range c.declaredMethods(false) {
		if m.Static() || m.Access&cf.AccAbstract == 0 {
			continue
		}
		ret := retDesc(m.Desc)
		var ev *cf.ElementValue
		for i := range a.Values {
			if a.Values[i].Name == m.Name {
				ev = &a.Values[i].Value
			}
		}
		if ev == nil {
			ev = c.methodInfo(m).Default
		}
		if ev == nil {
			continue
		}
		v, exc := t.elementValue(*ev, ret)
		if exc != nil {
			return nil, exc
		}
		vals[m.Name] = v
		names = append(names, m.Name)
	}
	cls := annotationProxy(c)
	return t.vm.newGo(cls, &annotation{c: c, names: names, vals: vals}), nil
}

// annotation is the payload of an annotation's instance.
type annotation struct {
	c     *Class
	names []string
	vals  map[string]Value
}

func (t *Thread) elementValue(ev cf.ElementValue, d string) (Value, *Object) {
	switch ev.Tag {
	case 'B', 'C', 'I', 'S':
		return Int(int32(ev.Const.(int64))), nil
	case 'Z':
		return Bool(ev.Const.(int64) != 0), nil
	case 'J':
		return Long(ev.Const.(int64)), nil
	case 'F':
		return Float(ev.Const.(float32)), nil
	case 'D':
		return Double(ev.Const.(float64)), nil
	case 's':
		return Ref(t.vm.Intern(ev.Const.(string))), nil
	case 'c':
		m, exc := t.descMirror(ev.Class)
		return Ref(m), exc
	case 'e':
		c, err := t.vm.descClass(ev.Enum[0])
		if err != nil {
			return void, t.linkError(err)
		}
		if exc := t.initClass(c); exc != nil {
			return void, exc
		}
		f := c.field(ev.Enum[1], "")
		if f == nil {
			return void, t.throwNew("java/lang/EnumConstantNotPresentException", c.JavaName()+"."+ev.Enum[1])
		}
		return f.Class.statics[f.slot], nil
	case '@':
		o, exc := t.annotationObj(*ev.Ann)
		return Ref(o), exc
	case '[':
		ac, err := t.vm.descClass(d)
		if err != nil || !ac.IsArray() {
			return void, t.throwNew("java/lang/annotation/AnnotationTypeMismatchException", d)
		}
		arr := t.vm.NewArray(ac, len(ev.Elems))
		ed := d[1:]
		for i, e := range ev.Elems {
			v, exc := t.elementValue(e, ed)
			if exc != nil {
				return void, exc
			}
			k := ed[0]
			if k == '[' {
				k = 'L'
			}
			if exc := t.setArrayElem(arr, int32(i), v, k); exc != nil {
				return void, exc
			}
		}
		return Ref(arr), nil
	}
	return void, nil
}

var annotationClasses sync.Map // annotation class name -> proxy class name

// annotationProxy defines the Go class of an annotation's instances.
func annotationProxy(c *Class) string {
	if n, ok := annotationClasses.Load(c.Name); ok {
		return n.(string)
	}
	name := c.Name + "$$Annotation"
	var methods []any
	for _, m := range c.declaredMethods(false) {
		if m.Static() || m.Access&cf.AccAbstract == 0 {
			continue
		}
		elem := m.Name
		methods = append(methods, m.Name+m.Desc, Native(func(t *Thread, a []Value) (Value, *Object) {
			an := a[0].R.native.(*annotation)
			v := an.vals[elem]
			if v.R != nil && v.R.class.IsArray() {
				v = Ref(cloneObject(v.R))
			}
			return v, nil
		}))
	}
	methods = append(methods,
		"annotationType()Ljava/lang/Class;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(a[0].R.native.(*annotation).c.Mirror()), nil
		}),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.annotationString(a[0].R.native.(*annotation))
			return t.str(s), exc
		}),
		"hashCode()I", Native(func(t *Thread, a []Value) (Value, *Object) {
			an := a[0].R.native.(*annotation)
			var h int32
			for _, n := range an.names {
				vh, exc := t.memberHash(an.vals[n], an.c, n)
				if exc != nil {
					return void, exc
				}
				h += (127 * javaStringHash(n)) ^ vh
			}
			return Int(h), nil
		}),
		"equals(Ljava/lang/Object;)Z", Native(func(t *Thread, a []Value) (Value, *Object) {
			x, _ := a[0].R.native.(*annotation)
			o := a[1].R
			if o == nil || !o.class.SubclassOf(x.c) {
				return Bool(false), nil
			}
			if o == a[0].R {
				return Bool(true), nil
			}
			for _, n := range x.names {
				m := x.c.methods[n+"()"+x.c.retOf(n)]
				if m == nil {
					return Bool(false), nil
				}
				v, exc := t.InvokeVirtual(o, n, "()"+retDesc(m.Desc))
				if exc != nil {
					return void, exc
				}
				eq, exc := t.memberEquals(x.vals[n], v, retDesc(m.Desc))
				if exc != nil || !eq {
					return Bool(false), exc
				}
			}
			return Bool(true), nil
		}),
	)
	defGoClass(name, "", []string{c.Name, "java/lang/annotation/Annotation"}, methods...)
	annotationClasses.Store(c.Name, name)
	return name
}

func (c *Class) retOf(name string) string {
	for _, m := range c.declaredMethods(false) {
		if m.Name == name && strings.HasPrefix(m.Desc, "()") {
			return retDesc(m.Desc)
		}
	}
	return "V"
}

func javaStringHash(s string) int32 {
	var h int32
	for _, c := range toUTF16(s) {
		h = 31*h + int32(c)
	}
	return h
}

func (t *Thread) memberHash(v Value, c *Class, name string) (int32, *Object) {
	d := c.retOf(name)
	switch d[0] {
	case 'L':
		if v.R == nil {
			return 0, nil
		}
		return t.hashCode(v.R)
	case '[':
		r, exc := t.InvokeStatic("java/util/Arrays", "hashCode", "("+arrayParam(d)+")I", v)
		return r.I(), exc
	}
	return t.hashCode(t.vm.box(v, d[0]))
}

func arrayParam(d string) string {
	if d[1] == 'L' || d[1] == '[' {
		return "[Ljava/lang/Object;"
	}
	return d
}

func (t *Thread) memberEquals(x, y Value, d string) (bool, *Object) {
	switch d[0] {
	case 'L':
		return t.keyEq(x.R, y.R)
	case '[':
		r, exc := t.InvokeStatic("java/util/Arrays", "equals", "("+arrayParam(d)+arrayParam(d)+")Z", x, y)
		return r.Z(), exc
	case 'F':
		return x.F() == y.F() || x.F() != x.F() && y.F() != y.F(), nil
	case 'D':
		return x.D() == y.D() || x.D() != x.D() && y.D() != y.D(), nil
	}
	return x.N == y.N, nil
}

// annotationString is an annotation's toString, as Java 21's.
func (t *Thread) annotationString(an *annotation) (string, *Object) {
	var b strings.Builder
	b.WriteString("@")
	if n, ok := an.c.canonicalName(); ok {
		b.WriteString(n)
	} else {
		b.WriteString("<no canonical name>")
	}
	b.WriteString("(")
	for i, n := range an.names {
		if i > 0 {
			b.WriteString(", ")
		}
		if len(an.names) != 1 || n != "value" {
			b.WriteString(n + "=")
		}
		s, exc := t.valueString(an.vals[n], an.c.retOf(n))
		if exc != nil {
			return "", exc
		}
		b.WriteString(s)
	}
	b.WriteString(")")
	return b.String(), nil
}

func (t *Thread) valueString(v Value, d string) (string, *Object) {
	switch d[0] {
	case 'Z':
		return strconv.FormatBool(v.Z()), nil
	case 'B':
		return "(byte)0x" + strings.ToLower(strconv.FormatUint(uint64(uint8(v.I())), 16)), nil
	case 'S', 'I':
		return strconv.Itoa(int(v.I())), nil
	case 'J':
		return strconv.FormatInt(v.J(), 10) + "L", nil
	case 'C':
		return "'" + quoteJava(string(rune(v.I())), '\'') + "'", nil
	case 'F':
		f := v.F()
		switch {
		case f != f:
			return "0.0f/0.0f", nil
		case f > 3.4e38:
			return "1.0f/0.0f", nil
		case f < -3.4e38:
			return "-1.0f/0.0f", nil
		}
		return javaFloat(float64(f), 32) + "f", nil
	case 'D':
		f := v.D()
		switch {
		case f != f:
			return "0.0/0.0", nil
		case f > 1.7e308:
			return "1.0/0.0", nil
		case f < -1.7e308:
			return "-1.0/0.0", nil
		}
		return javaFloat(f, 64), nil
	case '[':
		var parts []string
		n := arrayLen(v.R)
		for i := 0; i < n; i++ {
			e, _, exc := t.arrayElem(v.R, int32(i))
			if exc != nil {
				return "", exc
			}
			if d[1] != 'L' && d[1] != '[' {
				_, e = unbox(e.R)
			}
			s, exc := t.valueString(e, d[1:])
			if exc != nil {
				return "", exc
			}
			parts = append(parts, s)
		}
		return "{" + strings.Join(parts, ", ") + "}", nil
	}
	o := v.R
	if o == nil {
		return "null", nil
	}
	switch {
	case o.class == t.vm.stringClass:
		return "\"" + quoteJava(GoString(o), '"') + "\"", nil
	case o.class.Name == "java/lang/Class":
		c := classOf(o)
		n, ok := c.canonicalName()
		if !ok {
			n = "<no canonical name>"
		}
		return n + ".class", nil
	case isEnum(o.class):
		return GoString(enumOf(o).name), nil
	}
	s, exc := t.toStringObj(o)
	if exc != nil {
		return "", exc
	}
	return GoString(s), nil
}

func quoteJava(s string, q byte) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == rune(q) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString("\\n")
		case r == '\t':
			b.WriteString("\\t")
		case r == '\r':
			b.WriteString("\\r")
		case r < 0x20 || r > 0x7e:
			b.WriteString("\\u" + strings.ToUpper(strconv.FormatInt(int64(0x10000+r), 16)[1:]))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// annotations returns the instances of annotations.
func (t *Thread) annotations(as []cf.Annotation) ([]*Object, *Object) {
	var out []*Object
	for _, a := range as {
		o, exc := t.annotationObj(a)
		if exc != nil {
			return nil, exc
		}
		if o != nil {
			out = append(out, o)
		}
	}
	return out, nil
}

// inheritedAnnotations are a class's annotations and its superclasses'
// @Inherited ones.
func (t *Thread) classAnnotations(c *Class, inherited bool) ([]*Object, *Object) {
	os, exc := t.annotations(c.reflectInfo().Annots)
	if exc != nil || !inherited {
		return os, exc
	}
	have := map[*Class]bool{}
	for _, o := range os {
		have[o.native.(*annotation).c] = true
	}
	for k := c.Super; k != nil; k = k.Super {
		sup, exc := t.annotations(k.reflectInfo().Annots)
		if exc != nil {
			return nil, exc
		}
		for _, o := range sup {
			ac := o.native.(*annotation).c
			if have[ac] || !isInherited(ac) {
				continue
			}
			have[ac] = true
			os = append(os, o)
		}
	}
	return os, nil
}

func isInherited(c *Class) bool {
	for _, a := range c.reflectInfo().Annots {
		if a.Type == "Ljava/lang/annotation/Inherited;" {
			return true
		}
	}
	return false
}

// annotationNatives are the AnnotatedElement methods over a function
// returning the annotations.
func annotationNatives(get func(t *Thread, a []Value) ([]*Object, *Object), declared func(t *Thread, a []Value) ([]*Object, *Object)) []any {
	const ann = "Ljava/lang/annotation/Annotation;"
	find := func(f func(t *Thread, a []Value) ([]*Object, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			os, exc := f(t, a)
			if exc != nil {
				return void, exc
			}
			want := classOf(a[1].R)
			for _, o := range os {
				if o.native.(*annotation).c == want {
					return Ref(o), nil
				}
			}
			return void, nil
		}
	}
	byType := func(f func(t *Thread, a []Value) ([]*Object, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			os, exc := f(t, a)
			if exc != nil {
				return void, exc
			}
			want := classOf(a[1].R)
			var out []*Object
			for _, o := range os {
				if o.native.(*annotation).c == want {
					out = append(out, o)
				}
			}
			return Ref(t.vm.NewObjectArray(want.Name, out)), nil
		}
	}
	all := func(f func(t *Thread, a []Value) ([]*Object, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			os, exc := f(t, a)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.NewObjectArray("java/lang/annotation/Annotation", os)), nil
		}
	}
	return []any{
		"getAnnotation(Ljava/lang/Class;)" + ann, find(get),
		"getDeclaredAnnotation(Ljava/lang/Class;)" + ann, find(declared),
		"isAnnotationPresent(Ljava/lang/Class;)Z", Native(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := find(get)(t, a)
			return Bool(v.R != nil), exc
		}),
		"getAnnotationsByType(Ljava/lang/Class;)[" + ann, byType(get),
		"getDeclaredAnnotationsByType(Ljava/lang/Class;)[" + ann, byType(declared),
		"getAnnotations()[" + ann, all(get),
		"getDeclaredAnnotations()[" + ann, all(declared),
	}
}

// ---- Proxy ----

// proxy is the payload of a Proxy instance.
type proxy struct {
	h *Object
}

var proxyCount atomic.Int64
var proxyClasses sync.Map // interfaces, joined -> class name

func (t *Thread) proxyClass(ifaces []*Class) string {
	var names []string
	for _, i := range ifaces {
		names = append(names, i.Name)
	}
	key := strings.Join(names, ",")
	if n, ok := proxyClasses.Load(key); ok {
		return n.(string)
	}
	name := "jdk/proxy1/$Proxy" + strconv.FormatInt(proxyCount.Add(1)-1, 10)
	var methods []any
	seen := map[string]bool{}
	add := func(m *Method) {
		key := m.Name + m.Desc
		if seen[key] || m.Static() || m.Name == "<init>" || m.Name == "<clinit>" {
			return
		}
		seen[key] = true
		ps := paramTypes(m.Desc)
		ret := retDesc(m.Desc)
		methods = append(methods, key, Native(func(t *Thread, a []Value) (Value, *Object) {
			p := a[0].R.native.(*proxy)
			var args *Object
			if len(ps) > 0 {
				os := make([]*Object, len(ps))
				for i, d := range ps {
					os[i] = t.boxResult(a[i+1], d)
				}
				args = t.vm.NewObjectArray("java/lang/Object", os)
			}
			v, exc := t.vcall(p.h, "invoke", "(Ljava/lang/Object;Ljava/lang/reflect/Method;[Ljava/lang/Object;)Ljava/lang/Object;",
				a[0], Ref(t.methodObj(m)), Ref(args))
			if exc != nil {
				if !exc.class.isSubclassOfName("java/lang/RuntimeException") && !exc.class.isSubclassOfName("java/lang/Error") {
					declared := false
					for _, e := range m.Class.methodInfo(m).Exceptions {
						if exc.class.isSubclassOfName(e) {
							declared = true
						}
					}
					if !declared {
						exc = t.newThrowable("java/lang/reflect/UndeclaredThrowableException", nil, exc)
					}
				}
				return void, exc
			}
			switch ret[0] {
			case 'V':
				return void, nil
			case 'L', '[':
				if v.R != nil {
					c, err := t.vm.descClass(ret)
					if err == nil && !v.R.class.SubclassOf(c) {
						return void, t.throwNew("java/lang/ClassCastException", "class "+v.R.class.JavaName()+" cannot be cast to class "+c.JavaName())
					}
				}
				return v, nil
			}
			if v.R == nil {
				return void, t.npe("")
			}
			k, pv := unbox(v.R)
			if k != ret[0] {
				return void, t.throwNew("java/lang/ClassCastException", "class "+v.R.class.JavaName()+" cannot be cast to class "+boxClasses[ret[0]])
			}
			return pv, nil
		}))
	}
	obj := t.vm.mustLoad("java/lang/Object")
	for _, k := range []string{"hashCode()I", "equals(Ljava/lang/Object;)Z", "toString()Ljava/lang/String;"} {
		if m := obj.methods[k]; m != nil {
			add(m)
		}
	}
	var walk func(c *Class)
	walk = func(c *Class) {
		for _, m := range c.declaredMethods(false) {
			add(m)
		}
		for _, i := range c.Interfaces {
			walk(i)
		}
	}
	for _, i := range ifaces {
		walk(i)
	}
	defGoClass(name, "java/lang/reflect/Proxy", names, methods...)
	proxyClasses.Store(key, name)
	return name
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		cls  = "Ljava/lang/Class;"
		clss = "[Ljava/lang/Class;"
		str  = "Ljava/lang/String;"
		ann  = "Ljava/lang/annotation/Annotation;"
	)
	mb := func(a []Value) *member { return a[0].R.native.(*member) }
	klass := func(a []Value) *Class { return classOf(a[0].R) }

	// Class.
	findDeclared := func(t *Thread, c *Class, name string, types *Object, ctors bool) (Value, *Object) {
		if name == "" && !ctors {
			return void, t.npe("")
		}
		ds := t.paramDescs(types)
		var ms []*Method
		for _, m := range c.declaredMethods(ctors) {
			if (ctors || m.Name == name) && sameParams(m, ds) {
				ms = append(ms, m)
			}
		}
		if len(ms) == 0 {
			if ctors {
				name = "<init>"
			}
			return void, t.throwNew("java/lang/NoSuchMethodException", methodToString(c, name, types))
		}
		return Ref(t.methodObj(pickMethod(ms))), nil
	}
	reg("java/lang/Class",
		"getDeclaredMethods()[Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.methodsArray(klass(a).declaredMethods(false), false)), nil
		}),
		"getDeclaredConstructors()[Ljava/lang/reflect/Constructor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.methodsArray(klass(a).declaredMethods(true), true)), nil
		}),
		"getDeclaredFields()[Ljava/lang/reflect/Field;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := klass(a)
			os := make([]*Object, len(c.fields))
			for i, f := range c.fields {
				os[i] = t.fieldObj(f)
			}
			return Ref(t.vm.NewObjectArray("java/lang/reflect/Field", os)), nil
		}),
		"getDeclaredMethod("+str+clss+")Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return findDeclared(t, klass(a), GoString(a[1].R), a[2].R, false)
		}),
		"getDeclaredConstructor("+clss+")Ljava/lang/reflect/Constructor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return findDeclared(t, klass(a), "", a[1].R, true)
		}),
		"getConstructor("+clss+")Ljava/lang/reflect/Constructor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := findDeclared(t, klass(a), "", a[1].R, true)
			if exc == nil && v.R.native.(*member).m.Access&cf.AccPublic == 0 {
				return void, t.throwNew("java/lang/NoSuchMethodException", methodToString(klass(a), "<init>", a[1].R))
			}
			return v, exc
		}),
		"getConstructors()[Ljava/lang/reflect/Constructor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var ms []*Method
			for _, m := range klass(a).declaredMethods(true) {
				if m.Access&cf.AccPublic != 0 {
					ms = append(ms, m)
				}
			}
			return Ref(t.methodsArray(ms, true)), nil
		}),
		"getDeclaredField("+str+")Ljava/lang/reflect/Field;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			name := GoString(a[1].R)
			for _, f := range klass(a).fields {
				if f.Name == name {
					return Ref(t.fieldObj(f)), nil
				}
			}
			return void, t.throwNew("java/lang/NoSuchFieldException", name)
		}),
		"getField("+str+")Ljava/lang/reflect/Field;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			name := GoString(a[1].R)
			for _, f := range klass(a).publicFields() {
				if f.Name == name {
					return Ref(t.fieldObj(f)), nil
				}
			}
			return void, t.throwNew("java/lang/NoSuchFieldException", name)
		}),
		"getFields()[Ljava/lang/reflect/Field;", nat(func(t *Thread, a []Value) (Value, *Object) {
			fs := klass(a).publicFields()
			os := make([]*Object, len(fs))
			for i, f := range fs {
				os[i] = t.fieldObj(f)
			}
			return Ref(t.vm.NewObjectArray("java/lang/reflect/Field", os)), nil
		}),
		"getMethods()[Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.methodsArray(klass(a).publicMethods(), false)), nil
		}),
		"getMethod("+str+clss+")Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			name := GoString(a[1].R)
			ds := t.paramDescs(a[2].R)
			var ms []*Method
			for _, m := range klass(a).publicMethods() {
				if m.Name == name && sameParams(m, ds) {
					ms = append(ms, m)
				}
			}
			if len(ms) == 0 {
				return void, t.throwNew("java/lang/NoSuchMethodException", methodToString(klass(a), name, a[2].R))
			}
			return Ref(t.methodObj(pickMethod(ms))), nil
		}),
		"getEnclosingMethod()Ljava/lang/reflect/Method;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enclosing(klass(a), false)
		}),
		"getEnclosingConstructor()Ljava/lang/reflect/Constructor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enclosing(klass(a), true)
		}),
		"getPermittedSubclasses()"+clss, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := klass(a)
			if c.info == nil || !c.info.Sealed {
				return void, nil
			}
			var ds []string
			for _, p := range c.info.Permitted {
				ds = append(ds, "L"+p+";")
			}
			arr, exc := t.classArray(ds)
			return Ref(arr), exc
		}),
		"getSigners()[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)
	reg("java/lang/Class", annotationNatives(
		func(t *Thread, a []Value) ([]*Object, *Object) { return t.classAnnotations(klass(a), true) },
		func(t *Thread, a []Value) ([]*Object, *Object) { return t.classAnnotations(klass(a), false) },
	)...)

	// AccessibleObject and its subclasses.
	memberAnnots := func(t *Thread, a []Value) ([]*Object, *Object) {
		m := mb(a)
		if m.f != nil {
			return t.annotations(fieldAnnots(m.f))
		}
		return t.annotations(m.m.Class.methodInfo(m.m).Annots)
	}
	accessNatives := []any{
		"setAccessible(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { mb(a).accessible = a[1].Z(); return void, nil }),
		"trySetAccessible()Z", nat(func(t *Thread, a []Value) (Value, *Object) { mb(a).accessible = true; return Bool(true), nil }),
		"isAccessible()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(mb(a).accessible), nil }),
		"canAccess(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			if m.accessible {
				return Bool(true), nil
			}
			access, c := uint16(0), (*Class)(nil)
			if m.f != nil {
				access, c = m.f.Access, m.f.Class
			} else {
				access, c = m.m.Access, m.m.Class
			}
			return Bool(t.checkAccess(m, c, access) == nil), nil
		}),
	}
	reg("java/lang/reflect/AccessibleObject", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	reg("java/lang/reflect/AccessibleObject", accessNatives...)
	reg("java/lang/reflect/AccessibleObject", annotationNatives(memberAnnots, memberAnnots)...)
	reg("java/lang/reflect/AccessibleObject", "setAccessible([Ljava/lang/reflect/AccessibleObject;Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		for _, o := range a[0].R.native.([]*Object) {
			if m, ok := o.native.(*member); ok {
				m.accessible = a[1].Z()
			}
		}
		return void, nil
	}))
	execNatives := []any{
		"getDeclaringClass()" + cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			if m := mb(a); m.f != nil {
				return Ref(m.f.Class.Mirror()), nil
			}
			return Ref(mb(a).m.Class.Mirror()), nil
		}),
		"getName()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			switch {
			case m.f != nil:
				return Ref(t.vm.Intern(m.f.Name)), nil
			case m.m.Name == "<init>":
				return t.str(m.m.Class.JavaName()), nil
			}
			return Ref(t.vm.Intern(m.m.Name)), nil
		}),
		"getModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(mb(a).modifiers()), nil }),
		"isSynthetic()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			if m.f != nil {
				return Bool(m.f.Access&cf.AccSynthetic != 0), nil
			}
			return Bool(m.m.Access&cf.AccSynthetic != 0), nil
		}),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := mb(a)
			y, ok := a[1].R.nativeMember()
			return Bool(ok && x.m == y.m && x.f == y.f), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			if m.f != nil {
				return Int(javaStringHash(m.f.Class.JavaName()) ^ javaStringHash(m.f.Name)), nil
			}
			if m.m.Name == "<init>" {
				return Int(javaStringHash(m.m.Class.JavaName())), nil
			}
			return Int(javaStringHash(m.m.Class.JavaName()) ^ javaStringHash(m.m.Name)), nil
		}),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a))), nil }),
		"toGenericString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(t.vm.memberString(mb(a))), nil }),
		"setAccessible(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { mb(a).accessible = a[1].Z(); return void, nil }),
	}
	paramNatives := []any{
		"getParameterTypes()" + clss, nat(func(t *Thread, a []Value) (Value, *Object) {
			arr, exc := t.classArray(paramTypes(mb(a).m.Desc))
			return Ref(arr), exc
		}),
		"getGenericParameterTypes()[Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			arr, exc := t.classArray(paramTypes(mb(a).m.Desc))
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.NewObjectArray("java/lang/reflect/Type", arr.native.([]*Object))), nil
		}),
		"getParameterCount()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(paramTypes(mb(a).m.Desc)))), nil }),
		"getExceptionTypes()" + clss, nat(func(t *Thread, a []Value) (Value, *Object) {
			var ds []string
			for _, e := range mb(a).m.Class.methodInfo(mb(a).m).Exceptions {
				ds = append(ds, "L"+e+";")
			}
			arr, exc := t.classArray(ds)
			return Ref(arr), exc
		}),
		"getGenericExceptionTypes()[Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var ds []string
			for _, e := range mb(a).m.Class.methodInfo(mb(a).m).Exceptions {
				ds = append(ds, "L"+e+";")
			}
			arr, exc := t.classArray(ds)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.NewObjectArray("java/lang/reflect/Type", arr.native.([]*Object))), nil
		}),
		"isVarArgs()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(mb(a).m.Access&0x80 != 0), nil }),
		"getParameterAnnotations()[[" + ann, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			ps := paramTypes(m.Desc)
			info := m.Class.methodInfo(m)
			rows := make([]*Object, len(ps))
			off := len(ps) - len(info.Params)
			for i := range ps {
				var os []*Object
				if j := i - off; j >= 0 && j < len(info.Params) {
					var exc *Object
					if os, exc = t.annotations(info.Params[j]); exc != nil {
						return void, exc
					}
				}
				rows[i] = t.vm.NewObjectArray("java/lang/annotation/Annotation", os)
			}
			return Ref(t.vm.NewObjectArray("[Ljava/lang/annotation/Annotation;", rows)), nil
		}),
		"getParameters()[Ljava/lang/reflect/Parameter;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			ps := paramTypes(m.Desc)
			os := make([]*Object, len(ps))
			for i := range ps {
				o := t.vm.alloc(t.vm.mustLoad("java/lang/reflect/Parameter"))
				o.native = &param{exec: a[0].R, m: m, i: i}
				os[i] = o
			}
			return Ref(t.vm.NewObjectArray("java/lang/reflect/Parameter", os)), nil
		}),
	}
	reg("java/lang/reflect/Executable", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	reg("java/lang/reflect/Executable", paramNatives...)
	reg("java/lang/reflect/Executable", annotationNatives(memberAnnots, memberAnnots)...)
	for _, c := range []string{"java/lang/reflect/Method", "java/lang/reflect/Constructor"} {
		reg(c, execNatives...)
		reg(c, paramNatives...)
		reg(c, annotationNatives(memberAnnots, memberAnnots)...)
	}
	reg("java/lang/reflect/Field", execNatives...)
	reg("java/lang/reflect/Field", annotationNatives(memberAnnots, memberAnnots)...)
	reg("java/lang/reflect/Method",
		"getReturnType()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.descMirror(retDesc(mb(a).m.Desc))
			return Ref(m), exc
		}),
		"getGenericReturnType()Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.descMirror(retDesc(mb(a).m.Desc))
			return Ref(m), exc
		}),
		"invoke("+obj+"[Ljava/lang/Object;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.invokeMember(mb(a), a[1].R, a[2].R, false)
		}),
		"isBridge()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(mb(a).m.Access&cf.AccVolatile != 0), nil }),
		"isDefault()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			return Bool(m.Class.IsInterface() && m.Access&(cf.AccAbstract|cf.AccStatic|cf.AccPublic) == cf.AccPublic), nil
		}),
		"getDefaultValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a).m
			d := m.Class.methodInfo(m).Default
			if d == nil {
				return void, nil
			}
			ret := retDesc(m.Desc)
			v, exc := t.elementValue(*d, ret)
			if exc != nil {
				return void, exc
			}
			return Ref(t.boxResult(v, ret)), nil
		}),
	)
	reg("java/lang/reflect/Constructor",
		"newInstance([Ljava/lang/Object;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.invokeMember(mb(a), nil, a[1].R, true)
		}),
	)

	// Field.
	getField := func(kind byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			if exc := t.checkAccess(m, m.f.Class, m.f.Access); exc != nil {
				return void, exc
			}
			p, exc := t.fieldLoc(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			d := m.f.Desc
			v := *p
			if kind == 'L' {
				return Ref(t.boxResult(v, d)), nil
			}
			if d[0] == 'L' || d[0] == '[' || !widens(d[0], kind) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Attempt to get "+descTypeName(t.vm, d)+" field \""+
					m.f.Class.JavaName()+"."+m.f.Name+"\" with illegal data type conversion to "+primNames[kind])
			}
			return widen(v, d[0], kind), nil
		})
	}
	setField := func(kind byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mb(a)
			f := m.f
			if exc := t.checkAccess(m, f.Class, f.Access); exc != nil {
				return void, exc
			}
			if f.Access&cf.AccFinal != 0 && (!m.accessible || f.Static()) {
				mods := modifierString(int32(f.Access & fieldModifiers))
				return void, t.throwNew("java/lang/IllegalAccessException", "Can not set "+mods+" "+descTypeName(t.vm, f.Desc)+
					" field "+f.Class.JavaName()+"."+f.Name+" to "+fieldValueDesc(t, a[2], kind))
			}
			p, exc := t.fieldLoc(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			var v Value
			if kind == 'L' {
				v, exc = t.unboxArg(a[2].R, f.Desc)
			} else if f.Desc[0] == 'L' || f.Desc[0] == '[' || !widens(kind, f.Desc[0]) {
				exc = t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
			} else {
				v = widen(a[2], kind, f.Desc[0])
			}
			if exc != nil {
				return void, exc
			}
			*p = v
			return void, nil
		})
	}
	reg("java/lang/reflect/Field",
		"getType()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.descMirror(mb(a).f.Desc)
			return Ref(m), exc
		}),
		"getGenericType()Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.descMirror(mb(a).f.Desc)
			return Ref(m), exc
		}),
		"isEnumConstant()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(mb(a).f.Access&0x4000 != 0), nil }),
		"get("+obj+")"+obj, getField('L'),
		"getBoolean("+obj+")Z", getField('Z'),
		"getByte("+obj+")B", getField('B'),
		"getChar("+obj+")C", getField('C'),
		"getShort("+obj+")S", getField('S'),
		"getInt("+obj+")I", getField('I'),
		"getLong("+obj+")J", getField('J'),
		"getFloat("+obj+")F", getField('F'),
		"getDouble("+obj+")D", getField('D'),
		"set("+obj+obj+")V", setField('L'),
		"setBoolean("+obj+"Z)V", setField('Z'),
		"setByte("+obj+"B)V", setField('B'),
		"setChar("+obj+"C)V", setField('C'),
		"setShort("+obj+"S)V", setField('S'),
		"setInt("+obj+"I)V", setField('I'),
		"setLong("+obj+"J)V", setField('J'),
		"setFloat("+obj+"F)V", setField('F'),
		"setDouble("+obj+"D)V", setField('D'),
	)

	// Parameter.
	pa := func(a []Value) *param { return a[0].R.native.(*param) }
	paramName := func(p *param) (string, bool) {
		info := p.m.Class.methodInfo(p.m)
		if p.i < len(info.ParamNames) && info.ParamNames[p.i] != "" {
			return info.ParamNames[p.i], true
		}
		return "arg" + strconv.Itoa(p.i), false
	}
	paramAccess := func(p *param) int32 {
		info := p.m.Class.methodInfo(p.m)
		if p.i < len(info.ParamAccess) {
			return int32(info.ParamAccess[p.i])
		}
		return 0
	}
	paramAnnots := func(t *Thread, a []Value) ([]*Object, *Object) {
		p := pa(a)
		info := p.m.Class.methodInfo(p.m)
		off := len(paramTypes(p.m.Desc)) - len(info.Params)
		if j := p.i - off; j >= 0 && j < len(info.Params) {
			return t.annotations(info.Params[j])
		}
		return nil, nil
	}
	reg("java/lang/reflect/Parameter",
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			q, ok := a[1].R.native.(*param)
			p := pa(a)
			return Bool(ok && q.m == p.m && q.i == p.i), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pa(a)
			return Int(javaStringHash(p.m.Class.JavaName()) ^ javaStringHash(p.m.Name) ^ int32(p.i)), nil
		}),
		"isNamePresent()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, ok := paramName(pa(a))
			return Bool(ok), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pa(a)
			n, _ := paramName(p)
			s := descTypeName(t.vm, paramTypes(p.m.Desc)[p.i]) + " " + n
			if mods := modifierString(paramAccess(p) & 0x10); mods != "" {
				s = mods + " " + s
			}
			return t.str(s), nil
		}),
		"getDeclaringExecutable()Ljava/lang/reflect/Executable;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pa(a).exec), nil }),
		"getModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(paramAccess(pa(a))), nil }),
		"getName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, _ := paramName(pa(a))
			return t.str(n), nil
		}),
		"getParameterizedType()Ljava/lang/reflect/Type;", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pa(a)
			m, exc := t.descMirror(paramTypes(p.m.Desc)[p.i])
			return Ref(m), exc
		}),
		"getType()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pa(a)
			m, exc := t.descMirror(paramTypes(p.m.Desc)[p.i])
			return Ref(m), exc
		}),
		"isImplicit()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(paramAccess(pa(a))&0x8000 != 0), nil }),
		"isSynthetic()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(paramAccess(pa(a))&0x1000 != 0), nil }),
		"isVarArgs()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pa(a)
			return Bool(p.m.Access&0x80 != 0 && p.i == len(paramTypes(p.m.Desc))-1), nil
		}),
	)
	reg("java/lang/reflect/Parameter", annotationNatives(paramAnnots, paramAnnots)...)

	// Proxy.
	reg("java/lang/reflect/Proxy",
		"newProxyInstance(Ljava/lang/ClassLoader;"+clss+"Ljava/lang/reflect/InvocationHandler;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			var ifaces []*Class
			for _, m := range a[1].R.native.([]*Object) {
				if m == nil {
					return void, t.npe("")
				}
				c := classOf(m)
				if !c.IsInterface() {
					return void, t.throwNew("java/lang/IllegalArgumentException", c.JavaName()+" is not an interface")
				}
				ifaces = append(ifaces, c)
			}
			return Ref(t.vm.newGo(t.proxyClass(ifaces), &proxy{h: a[2].R})), nil
		}),
		"getProxyClass(Ljava/lang/ClassLoader;"+clss+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			var ifaces []*Class
			for _, m := range a[1].R.native.([]*Object) {
				ifaces = append(ifaces, classOf(m))
			}
			return Ref(t.vm.goClass(t.proxyClass(ifaces)).Mirror()), nil
		}),
		"isProxyClass("+cls+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(strings.HasPrefix(classOf(a[0].R).Name, "jdk/proxy1/$Proxy")), nil
		}),
		"getInvocationHandler("+obj+")Ljava/lang/reflect/InvocationHandler;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			p, ok := a[0].R.native.(*proxy)
			if !ok {
				return void, t.throwNew("java/lang/IllegalArgumentException", "not a proxy instance")
			}
			return Ref(p.h), nil
		}),
	)
}

func fieldAnnots(f *Field) []cf.Annotation {
	if r := f.Class.reflectInfo().Fields[f.Name]; r != nil {
		return r.Annots
	}
	return nil
}

func (o *Object) nativeMember() (*member, bool) {
	if o == nil {
		return nil, false
	}
	m, ok := o.native.(*member)
	return m, ok
}

func fieldValueDesc(t *Thread, v Value, kind byte) string {
	if kind != 'L' {
		return primNames[kind]
	}
	if v.R == nil {
		return "null value"
	}
	return v.R.class.JavaName()
}

// enclosing is Class.getEnclosingMethod or getEnclosingConstructor.
func (t *Thread) enclosing(c *Class, ctor bool) (Value, *Object) {
	r := c.reflectInfo()
	if r.EnclosingName == "" || (r.EnclosingName == "<init>") != ctor {
		return void, nil
	}
	ec, err := t.vm.Load(r.EnclosingClass)
	if err != nil {
		return void, t.linkError(err)
	}
	m := ec.methods[r.EnclosingName+r.EnclosingDesc]
	if m == nil {
		return void, t.throwNew("java/lang/InternalError", "Enclosing method not found")
	}
	return Ref(t.methodObj(m)), nil
}
