package vm

import (
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// java.lang.invoke's method handles: MethodType, MethodHandles.Lookup's
// find and unreflect methods, and MethodHandle, whose invokeExact and
// invoke are signature polymorphic: each call site has its own
// descriptor, which resolveMethod gives a method of its own (see
// polymorphicMethod).

// mtype is the payload of a MethodType.
type mtype struct {
	ret    *Class
	params []*Class
}

func (m *mtype) desc() string {
	var b strings.Builder
	b.WriteByte('(')
	for _, p := range m.params {
		b.WriteString(p.Descriptor())
	}
	b.WriteByte(')')
	b.WriteString(m.ret.Descriptor())
	return b.String()
}

// String is MethodType.toString: (int,String)int.
func (m *mtype) String() string {
	ps := make([]string, len(m.params))
	for i, p := range m.params {
		ps[i] = p.SimpleName()
	}
	return "(" + strings.Join(ps, ",") + ")" + m.ret.SimpleName()
}

func (m *mtype) equal(o *mtype) bool {
	if m.ret != o.ret || len(m.params) != len(o.params) {
		return false
	}
	for i, p := range m.params {
		if o.params[i] != p {
			return false
		}
	}
	return true
}

func (m *mtype) with(ret *Class, params []*Class) *mtype { return &mtype{ret: ret, params: params} }

// descType returns the MethodType of a method descriptor.
func (vm *VM) descType(desc string) (*mtype, error) {
	r := desc[strings.IndexByte(desc, ')')+1:]
	ret, err := vm.descClass(r)
	if err != nil {
		return nil, err
	}
	m := &mtype{ret: ret}
	for _, p := range paramTypes(desc) {
		c, err := vm.descClass(p)
		if err != nil {
			return nil, err
		}
		m.params = append(m.params, c)
	}
	return m, nil
}

func (t *Thread) newMType(m *mtype) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/lang/invoke/MethodType"))
	o.native = m
	return o
}

func mtypeOf(o *Object) *mtype {
	if o == nil {
		return nil
	}
	m, _ := o.native.(*mtype)
	return m
}

// The kinds of method handles.
const (
	mhStatic    = iota // a static method
	mhVirtual          // an instance method, selected by the receiver
	mhSpecial          // an instance method, not selected
	mhCtor             // a constructor: allocates the object
	mhGet              // reads an instance field
	mhPut              // writes one
	mhGetStatic        // reads a static field
	mhPutStatic        // writes one
	mhInsert           // next, with vals inserted at pos
	mhAsType           // next, its arguments and result converted
	mhConst            // returns vals[0]
	mhIdentity         // returns its argument
)

// mhandle is the payload of a MethodHandle.
type mhandle struct {
	typ  *mtype
	kind int
	m    *Method
	f    *Field
	next *mhandle
	vals []Value
	pos  int
}

func (h *mhandle) String() string { return "MethodHandle" + h.typ.String() }

const mhClass = "java/lang/invoke/DirectMethodHandle"

func (t *Thread) newHandle(h *mhandle) *Object { return t.vm.newGo(mhClass, h) }

func (t *Thread) handleOf(o *Object) (*mhandle, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	h, ok := o.native.(*mhandle)
	if !ok {
		return nil, t.throwNew("java/lang/UnsupportedOperationException", "kc run: not a method handle: "+o.class.JavaName())
	}
	return h, nil
}

// callHandle calls a handle with one value of each of its parameter
// types, and returns one of its return type.
func (t *Thread) callHandle(h *mhandle, args []Value) (Value, *Object) {
	switch h.kind {
	case mhStatic:
		return t.Invoke(h.m, args...)
	case mhVirtual, mhSpecial:
		recv := args[0].R
		if recv == nil {
			return void, t.npe("")
		}
		m := h.m
		if h.kind == mhVirtual {
			if m = recv.class.findVirtual(h.m.Name + h.m.Desc); m == nil {
				return void, t.throwNew("java/lang/AbstractMethodError", recv.class.JavaName()+"."+h.m.Name+h.m.Desc)
			}
		}
		return t.Invoke(m, args...)
	case mhCtor:
		c := h.m.Class
		if exc := t.initClass(c); exc != nil {
			return void, exc
		}
		o := t.vm.alloc(c)
		if _, exc := t.Invoke(h.m, append([]Value{Ref(o)}, args...)...); exc != nil {
			return void, exc
		}
		return Ref(o), nil
	case mhGet, mhPut:
		o := args[0].R
		if o == nil {
			return void, t.npe("")
		}
		if h.kind == mhGet {
			return o.fields[h.f.slot], nil
		}
		o.fields[h.f.slot] = args[1]
		return void, nil
	case mhGetStatic, mhPutStatic:
		if exc := t.initClass(h.f.Class); exc != nil {
			return void, exc
		}
		if h.kind == mhGetStatic {
			return h.f.Class.statics[h.f.slot], nil
		}
		h.f.Class.statics[h.f.slot] = args[0]
		return void, nil
	case mhInsert:
		all := make([]Value, 0, len(args)+len(h.vals))
		all = append(append(append(all, args[:h.pos]...), h.vals...), args[h.pos:]...)
		return t.callHandle(h.next, all)
	case mhAsType:
		conv := make([]Value, len(args))
		for i, v := range args {
			c, exc := t.mhConvert(v, h.typ.params[i], h.next.typ.params[i])
			if exc != nil {
				return void, exc
			}
			conv[i] = c
		}
		v, exc := t.callHandle(h.next, conv)
		if exc != nil {
			return void, exc
		}
		return t.mhConvert(v, h.next.typ.ret, h.typ.ret)
	case mhConst:
		return h.vals[0], nil
	case mhIdentity:
		return args[0], nil
	}
	return void, t.throwNew("java/lang/InternalError", "kc run: bad method handle")
}

// wrapperOf returns the wrapper class of a primitive class.
func (vm *VM) wrapperOf(c *Class) *Class {
	if c.prim == 'V' {
		return vm.mustLoad("java/lang/Void")
	}
	return vm.mustLoad(boxClasses[c.prim])
}

// primOf returns the primitive a wrapper class wraps, or 0.
func primOf(c *Class) byte {
	for k, n := range boxClasses {
		if n == c.Name {
			return k
		}
	}
	return 0
}

// canConvert reports whether asType converts a value of class from to
// class to.
func (vm *VM) canConvert(from, to *Class) bool {
	switch {
	case from == to || to.prim == 'V' || from.prim == 'V':
		return true
	case from.prim != 0 && to.prim != 0:
		return from.prim != 'Z' && to.prim != 'Z' && widens(from.prim, to.prim)
	case from.prim != 0:
		return vm.wrapperOf(from).SubclassOf(to)
	case to.prim != 0:
		if k := primOf(from); k != 0 {
			return k == to.prim || k != 'Z' && to.prim != 'Z' && widens(k, to.prim)
		}
		return vm.wrapperOf(to).SubclassOf(from)
	}
	return true
}

// convert converts a value as asType does.
func (t *Thread) mhConvert(v Value, from, to *Class) (Value, *Object) {
	switch {
	case from == to:
		return v, nil
	case to.prim == 'V':
		return void, nil
	case from.prim == 'V':
		return Value{}, nil
	case from.prim != 0 && to.prim != 0:
		return widen(v, from.prim, to.prim), nil
	case from.prim != 0:
		return Ref(t.vm.box(v, from.prim)), nil
	case to.prim != 0:
		o := v.R
		if o == nil {
			return void, t.npe("")
		}
		k, pv := unbox(o)
		if k == 0 || !widens(k, to.prim) {
			return void, t.throwNew("java/lang/ClassCastException", "Cannot cast "+o.class.JavaName()+" to "+t.vm.wrapperOf(to).JavaName())
		}
		return widen(pv, k, to.prim), nil
	}
	if o := v.R; o != nil && !o.class.SubclassOf(to) {
		return void, t.throwNew("java/lang/ClassCastException", "Cannot cast "+o.class.JavaName()+" to "+to.JavaName())
	}
	return v, nil
}

// asType is MethodHandle.asType.
func (t *Thread) asType(h *mhandle, typ *mtype) (*mhandle, *Object) {
	if h.typ.equal(typ) {
		return h, nil
	}
	ok := len(typ.params) == len(h.typ.params) && t.vm.canConvert(h.typ.ret, typ.ret)
	for i := 0; ok && i < len(typ.params); i++ {
		ok = typ.params[i].prim != 'V' && t.vm.canConvert(typ.params[i], h.typ.params[i])
	}
	if !ok {
		return nil, t.throwNew("java/lang/invoke/WrongMethodTypeException", "cannot convert "+h.String()+" to "+typ.String())
	}
	return &mhandle{typ: typ, kind: mhAsType, next: h}, nil
}

// spread turns a call's arguments, two slots for a long or a double, into
// one value per parameter.
func spread(slots []Value, ps []*Class) []Value {
	vs := make([]Value, len(ps))
	i := 0
	for j, p := range ps {
		vs[j] = slots[i]
		i++
		if p.prim == 'J' || p.prim == 'D' {
			i++
		}
	}
	return vs
}

// polymorphicMethod returns the method of a call site of
// MethodHandle.invokeExact or invoke, whose descriptor is the site's.
func (t *Thread) polymorphicMethod(c *Class, name, desc string) (*Method, *Object) {
	site, err := t.vm.descType(desc)
	if err != nil {
		return nil, t.linkError(err)
	}
	m := &Method{Class: c, Name: name, Desc: desc, Access: cf.AccPublic | cf.AccFinal | cf.AccNative | cf.AccVarargs}
	m.slots, m.ret = argSlots(desc)
	m.slots++
	exact := name == "invokeExact"
	m.native = func(t *Thread, a []Value) (Value, *Object) {
		h, exc := t.handleOf(a[0].R)
		if exc != nil {
			return void, exc
		}
		if !h.typ.equal(site) {
			if exact {
				return void, t.throwNew("java/lang/invoke/WrongMethodTypeException", "handle's method type "+h.typ.String()+" but found "+site.String())
			}
			if h, exc = t.asType(h, site); exc != nil {
				return void, exc
			}
		}
		return t.callHandle(h, spread(a[1:], site.params))
	}
	return m, nil
}

// invokeWith is invokeWithArguments.
func (t *Thread) invokeWith(h *mhandle, args []*Object) (Value, *Object) {
	if len(args) != len(h.typ.params) {
		obj := t.vm.mustLoad("java/lang/Object")
		g := &mtype{ret: obj, params: make([]*Class, len(args))}
		for i := range g.params {
			g.params[i] = obj
		}
		return void, t.throwNew("java/lang/invoke/WrongMethodTypeException", "cannot convert "+h.String()+" to "+g.String())
	}
	obj := t.vm.mustLoad("java/lang/Object")
	vs := make([]Value, len(args))
	for i, a := range args {
		v, exc := t.mhConvert(Ref(a), obj, h.typ.params[i])
		if exc != nil {
			return void, exc
		}
		vs[i] = v
	}
	v, exc := t.callHandle(h, vs)
	if exc != nil {
		return void, exc
	}
	return t.mhConvert(v, h.typ.ret, obj)
}

// lookup is the payload of a MethodHandles.Lookup.
type lookup struct {
	cls  *Class
	full bool // false: publicLookup's
}

const (
	lookupPublic  = 1
	lookupPrivate = 2
	lookupProt    = 4
	lookupPackage = 8
	lookupModule  = 16
	lookupUncond  = 32
	lookupOrig    = 64
)

func (t *Thread) newLookup(l *lookup) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/lang/invoke/MethodHandles$Lookup"))
	o.native = l
	return o
}

func lookupOf(o *Object) *lookup {
	l, _ := o.native.(*lookup)
	if l == nil {
		l = &lookup{cls: o.class.vm.mustLoad("java/lang/Object")}
	}
	return l
}

// memberRef is how Lookup's messages name a member: C.name(int)int/invokeStatic.
func memberRef(c *Class, name, typ, how string) string {
	return c.JavaName() + "." + name + typ + "/" + how
}

// access checks that a lookup can reach a member of class c.
func (t *Thread) lookupAccess(l *lookup, c *Class, access uint16, ref string) *Object {
	pub := c.Access&cf.AccPublic != 0 && access&cf.AccPublic != 0
	if !l.full {
		if pub {
			return nil
		}
		return t.throwNew("java/lang/IllegalAccessException", "member is not public: "+ref+", from class java.lang.Object")
	}
	samePkg := packageOf(l.cls.Name) == packageOf(c.Name)
	ok := false
	switch {
	case access&cf.AccPrivate != 0:
		ok = l.cls.outermost() == c.outermost()
	case access&cf.AccPublic != 0:
		ok = c.Access&cf.AccPublic != 0 || samePkg
	case access&cf.AccProtected != 0:
		ok = samePkg || l.cls.SubclassOf(c)
	default:
		ok = samePkg
	}
	if ok {
		return nil
	}
	what := "is not accessible"
	if access&cf.AccPrivate != 0 {
		what = "is private"
	}
	return t.throwNew("java/lang/IllegalAccessException", "member "+what+": "+ref+", from class "+l.cls.JavaName())
}

// findMethod is Lookup.findStatic, findVirtual and findSpecial.
func (t *Thread) findMethod(l *lookup, cls, nameObj, typObj *Object, kind int) (*mhandle, *Object) {
	if cls == nil || nameObj == nil || typObj == nil {
		return nil, t.npe("")
	}
	c, name, typ := classOf(cls), GoString(nameObj), mtypeOf(typObj)
	how := map[int]string{mhStatic: "invokeStatic", mhVirtual: "invokeVirtual", mhSpecial: "invokeSpecial"}[kind]
	if kind == mhVirtual && c.IsInterface() {
		how = "invokeInterface"
	}
	ref := memberRef(c, name, typ.String(), how)
	if name == "<init>" || name == "<clinit>" {
		return nil, t.throwNew("java/lang/NoSuchMethodException", "illegal method name: "+name)
	}
	m := c.method(name + typ.desc())
	if m == nil {
		return nil, t.throwNew("java/lang/NoSuchMethodException", "no such method: "+ref)
	}
	if m.Static() != (kind == mhStatic) {
		return nil, t.throwNew("java/lang/IllegalAccessException", "no such method: "+ref)
	}
	if exc := t.lookupAccess(l, m.Class, m.Access, ref); exc != nil {
		return nil, exc
	}
	h := &mhandle{kind: kind, m: m, typ: typ}
	if kind != mhStatic {
		h.typ = typ.with(typ.ret, append([]*Class{c}, typ.params...))
	}
	if kind == mhVirtual && m.Access&(cf.AccPrivate|cf.AccFinal) != 0 {
		h.kind = mhSpecial
	}
	return h, nil
}

// findField is Lookup's find getters and setters.
func (t *Thread) findField(l *lookup, cls, nameObj, typeObj *Object, kind int) (*mhandle, *Object) {
	if cls == nil || nameObj == nil || typeObj == nil {
		return nil, t.npe("")
	}
	c, name, ft := classOf(cls), GoString(nameObj), classOf(typeObj)
	how := map[int]string{mhGet: "getField", mhPut: "putField", mhGetStatic: "getStatic", mhPutStatic: "putStatic"}[kind]
	ref := c.JavaName() + "." + name + "/" + ft.SimpleName() + "/" + how
	f := c.field(name, ft.Descriptor())
	if f == nil {
		return nil, t.throwNew("java/lang/NoSuchFieldException", "no such field: "+ref)
	}
	static := kind == mhGetStatic || kind == mhPutStatic
	if f.Static() != static {
		return nil, t.throwNew("java/lang/IllegalAccessException", "no such field: "+ref)
	}
	if exc := t.lookupAccess(l, f.Class, f.Access, ref); exc != nil {
		return nil, exc
	}
	if (kind == mhPut || kind == mhPutStatic) && f.Access&cf.AccFinal != 0 {
		return nil, t.throwNew("java/lang/IllegalAccessException", "member is final: "+ref)
	}
	return t.fieldHandle(f, c, kind), nil
}

func (t *Thread) fieldHandle(f *Field, c *Class, kind int) *mhandle {
	ft, err := t.vm.descClass(f.Desc)
	if err != nil {
		ft = t.vm.mustLoad("java/lang/Object")
	}
	v := t.vm.primitive('V')
	typ := map[int]*mtype{
		mhGet:       {ret: ft, params: []*Class{c}},
		mhPut:       {ret: v, params: []*Class{c, ft}},
		mhGetStatic: {ret: ft},
		mhPutStatic: {ret: v, params: []*Class{ft}},
	}[kind]
	return &mhandle{kind: kind, f: f, typ: typ}
}

// classesOf returns the classes of a Class[] or a List of Classes.
func (t *Thread) classesOf(o *Object) ([]*Class, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	var xs []*Object
	if arr, ok := o.native.([]*Object); ok && o.class.IsArray() {
		xs = arr
	} else {
		v, exc := t.vcall(o, "toArray", "()[Ljava/lang/Object;")
		if exc != nil {
			return nil, exc
		}
		xs = v.R.native.([]*Object)
	}
	cs := make([]*Class, len(xs))
	for i, x := range xs {
		if x == nil {
			return nil, t.npe("")
		}
		cs[i] = classOf(x)
	}
	return cs, nil
}

func (t *Thread) checkParams(ps []*Class) *Object {
	for _, p := range ps {
		if p.prim == 'V' {
			return t.throwNew("java/lang/IllegalArgumentException", "parameter type cannot be void")
		}
	}
	return nil
}

func init() {
	const (
		cls  = "Ljava/lang/Class;"
		clsA = "[Ljava/lang/Class;"
		str  = "Ljava/lang/String;"
		obj  = "Ljava/lang/Object;"
		objA = "[Ljava/lang/Object;"
		list = "Ljava/util/List;"
		mt   = "Ljava/lang/invoke/MethodType;"
		mhD  = "Ljava/lang/invoke/MethodHandle;"
		lk   = "Ljava/lang/invoke/MethodHandles$Lookup;"
		mtC  = "java/lang/invoke/MethodType"
		mhC  = "java/lang/invoke/MethodHandle"
		lkC  = "java/lang/invoke/MethodHandles$Lookup"
		mhsC = "java/lang/invoke/MethodHandles"
		refl = "Ljava/lang/reflect/"
	)
	mtOf := func(a []Value) *mtype { return mtypeOf(a[0].R) }
	newMT := func(t *Thread, ret *Class, ps []*Class) (Value, *Object) {
		if exc := t.checkParams(ps); exc != nil {
			return void, exc
		}
		return Ref(t.newMType(&mtype{ret: ret, params: ps})), nil
	}
	retOf := func(t *Thread, o *Object) (*Class, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		return classOf(o), nil
	}
	classArray := func(t *Thread, cs []*Class) *Object {
		ms := make([]*Object, len(cs))
		for i, c := range cs {
			ms[i] = c.Mirror()
		}
		return t.vm.NewObjectArray("java/lang/Class", ms)
	}
	mapTypes := func(m *mtype, f func(c *Class) *Class) *mtype {
		ps := make([]*Class, len(m.params))
		for i, p := range m.params {
			ps[i] = f(p)
		}
		return &mtype{ret: f(m.ret), params: ps}
	}
	index := func(t *Thread, m *mtype, i int32, end bool) *Object {
		n := len(m.params)
		if end {
			n++
		}
		if i < 0 || int(i) >= n {
			return t.throwNew("java/lang/IndexOutOfBoundsException", itoa(int(i)))
		}
		return nil
	}
	insert := func(t *Thread, m *mtype, at int32, o *Object) (Value, *Object) {
		if exc := index(t, m, at, true); exc != nil {
			return void, exc
		}
		cs, exc := t.classesOf(o)
		if exc != nil {
			return void, exc
		}
		ps := append(append(append([]*Class{}, m.params[:at]...), cs...), m.params[at:]...)
		return newMT(t, m.ret, ps)
	}
	reg(mtC,
		"methodType("+cls+clsA+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			ps, exc := t.classesOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, ps)
		}),
		"methodType("+cls+list+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			ps, exc := t.classesOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, ps)
		}),
		"methodType("+cls+cls+clsA+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			p0, exc := retOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			ps, exc := t.classesOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, append([]*Class{p0}, ps...))
		}),
		"methodType("+cls+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, nil)
		}),
		"methodType("+cls+cls+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			p0, exc := retOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, []*Class{p0})
		}),
		"methodType("+cls+mt+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			m := mtypeOf(a[1].R)
			if m == nil {
				return void, t.npe("")
			}
			return newMT(t, r, m.params)
		}),
		"genericMethodType(I)"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.mustLoad("java/lang/Object")
			n := int(a[0].I())
			if n < 0 || n > 255 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bad parameter count "+itoa(n))
			}
			ps := make([]*Class, n)
			for i := range ps {
				ps[i] = o
			}
			return newMT(t, o, ps)
		}),
		"genericMethodType(IZ)"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.mustLoad("java/lang/Object")
			n := int(a[0].I())
			if n < 0 || n > 254 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bad parameter count "+itoa(n))
			}
			ps := make([]*Class, n)
			for i := range ps {
				ps[i] = o
			}
			if a[1].Z() {
				ps = append(ps, t.vm.mustLoad("[Ljava/lang/Object;"))
			}
			return newMT(t, o, ps)
		}),
		"parameterType(I)"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			if exc := index(t, m, a[1].I(), false); exc != nil {
				return void, exc
			}
			return Ref(m.params[a[1].I()].Mirror()), nil
		}),
		"parameterCount()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(mtOf(a).params))), nil }),
		"returnType()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(mtOf(a).ret.Mirror()), nil }),
		"parameterArray()"+clsA, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(classArray(t, mtOf(a).params)), nil }),
		"parameterList()"+list, nat(func(t *Thread, a []Value) (Value, *Object) {
			ms := make([]*Object, len(mtOf(a).params))
			for i, p := range mtOf(a).params {
				ms[i] = p.Mirror()
			}
			return Ref(t.newFixedList(ms, true)), nil
		}),
		"changeReturnType("+cls+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := retOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			return newMT(t, r, mtOf(a).params)
		}),
		"changeParameterType(I"+cls+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			if exc := index(t, m, a[1].I(), false); exc != nil {
				return void, exc
			}
			p, exc := retOf(t, a[2].R)
			if exc != nil {
				return void, exc
			}
			ps := append([]*Class{}, m.params...)
			ps[a[1].I()] = p
			return newMT(t, m.ret, ps)
		}),
		"insertParameterTypes(I"+clsA+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return insert(t, mtOf(a), a[1].I(), a[2].R)
		}),
		"insertParameterTypes(I"+list+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return insert(t, mtOf(a), a[1].I(), a[2].R)
		}),
		"appendParameterTypes("+clsA+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return insert(t, mtOf(a), int32(len(mtOf(a).params)), a[1].R)
		}),
		"appendParameterTypes("+list+")"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return insert(t, mtOf(a), int32(len(mtOf(a).params)), a[1].R)
		}),
		"dropParameterTypes(II)"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			s, e := a[1].I(), a[2].I()
			if s < 0 || e < s || int(e) > len(m.params) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "start="+itoa(int(s))+" end="+itoa(int(e)))
			}
			ps := append(append([]*Class{}, m.params[:s]...), m.params[e:]...)
			return newMT(t, m.ret, ps)
		}),
		"hasPrimitives()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			has := m.ret.prim != 0
			for _, p := range m.params {
				has = has || p.prim != 0
			}
			return Bool(has), nil
		}),
		"hasWrappers()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			has := primOf(m.ret) != 0 || m.ret.Name == "java/lang/Void"
			for _, p := range m.params {
				has = has || primOf(p) != 0
			}
			return Bool(has), nil
		}),
		"erase()"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.mustLoad("java/lang/Object")
			return Ref(t.newMType(mapTypes(mtOf(a), func(c *Class) *Class {
				if c.prim != 0 {
					return c
				}
				return o
			}))), nil
		}),
		"generic()"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.mustLoad("java/lang/Object")
			return Ref(t.newMType(mapTypes(mtOf(a), func(*Class) *Class { return o }))), nil
		}),
		"wrap()"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newMType(mapTypes(mtOf(a), func(c *Class) *Class {
				if c.prim != 0 {
					return t.vm.wrapperOf(c)
				}
				return c
			}))), nil
		}),
		"unwrap()"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newMType(mapTypes(mtOf(a), func(c *Class) *Class {
				if k := primOf(c); k != 0 {
					return t.vm.primitive(k)
				}
				if c.Name == "java/lang/Void" {
					return t.vm.primitive('V')
				}
				return c
			}))), nil
		}),
		"toMethodDescriptorString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(mtOf(a).desc()), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(mtOf(a).String()), nil }),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := mtypeOf(a[1].R)
			return Bool(o != nil && mtOf(a).equal(o)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mtOf(a)
			h := int32(31) + m.ret.Mirror().IdentityHash()
			for _, p := range m.params {
				h = 31*h + p.Mirror().IdentityHash()
			}
			return Int(h), nil
		}),
	)

	// Lookups.
	reg(mhsC,
		"lookup()"+lk, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := t.callerClass()
			if c == nil {
				c = t.vm.mustLoad("java/lang/Object")
			}
			return Ref(t.newLookup(&lookup{cls: c, full: true})), nil
		}),
		"publicLookup()"+lk, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newLookup(&lookup{cls: t.vm.mustLoad("java/lang/Object")})), nil
		}),
		"privateLookupIn("+cls+lk+")"+lk, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			c := classOf(a[0].R)
			if c.prim != 0 || c.IsArray() {
				return void, t.throwNew("java/lang/IllegalArgumentException", c.JavaName()+" is a primitive or array class")
			}
			return Ref(t.newLookup(&lookup{cls: c, full: true})), nil
		}),
		"constant("+cls+obj+")"+mhD, nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if c.prim == 'V' {
				return void, t.throwNew("java/lang/IllegalArgumentException", "void type")
			}
			from := t.vm.mustLoad("java/lang/Object")
			if a[1].R != nil && c.prim != 0 {
				from = a[1].R.class
			}
			v, exc := t.mhConvert(a[1], from, c)
			if exc != nil {
				return void, exc
			}
			return Ref(t.newHandle(&mhandle{kind: mhConst, vals: []Value{v}, typ: &mtype{ret: c}})), nil
		}),
		"identity("+cls+")"+mhD, nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := retOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if c.prim == 'V' {
				return void, t.throwNew("java/lang/IllegalArgumentException", "void type")
			}
			return Ref(t.newHandle(&mhandle{kind: mhIdentity, typ: &mtype{ret: c, params: []*Class{c}}})), nil
		}),
		"insertArguments("+mhD+"I"+objA+")"+mhD, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[2].R == nil {
				return void, t.npe("")
			}
			xs := a[2].R.native.([]*Object)
			pos := int(a[1].I())
			if pos < 0 || pos+len(xs) > len(h.typ.params) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "no argument type to append")
			}
			obj := t.vm.mustLoad("java/lang/Object")
			vs := make([]Value, len(xs))
			for i, x := range xs {
				v, exc := t.mhConvert(Ref(x), obj, h.typ.params[pos+i])
				if exc != nil {
					return void, exc
				}
				vs[i] = v
			}
			ps := append(append([]*Class{}, h.typ.params[:pos]...), h.typ.params[pos+len(xs):]...)
			return Ref(t.newHandle(&mhandle{kind: mhInsert, next: h, pos: pos, vals: vs, typ: &mtype{ret: h.typ.ret, params: ps}})), nil
		}),
	)
	lkOf := func(a []Value) *lookup { return lookupOf(a[0].R) }
	handle := func(f func(t *Thread, a []Value) (*mhandle, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			h, exc := f(t, a)
			if exc != nil {
				return void, exc
			}
			return Ref(t.newHandle(h)), nil
		}
	}
	memberOfObj := func(t *Thread, o *Object) (*member, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		mb, ok := o.native.(*member)
		if !ok {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "not a member")
		}
		return mb, nil
	}
	methodHandleOf := func(t *Thread, l *lookup, mb *member, kind int) (*mhandle, *Object) {
		m := mb.m
		typ, err := t.vm.descType(m.Desc)
		if err != nil {
			return nil, t.linkError(err)
		}
		if !mb.accessible {
			if exc := t.lookupAccess(l, m.Class, m.Access, memberRef(m.Class, m.Name, typ.String(), "invoke")); exc != nil {
				return nil, exc
			}
		}
		h := &mhandle{kind: kind, m: m, typ: typ}
		switch {
		case kind == mhCtor:
			h.typ = typ.with(m.Class, typ.params)
		case m.Static():
			h.kind = mhStatic
		default:
			h.typ = typ.with(typ.ret, append([]*Class{m.Class}, typ.params...))
			if kind == mhVirtual && m.Access&(cf.AccPrivate|cf.AccFinal) != 0 {
				h.kind = mhSpecial
			}
		}
		return h, nil
	}
	fieldOf := func(t *Thread, l *lookup, o *Object, set bool) (*mhandle, *Object) {
		mb, exc := memberOfObj(t, o)
		if exc != nil {
			return nil, exc
		}
		f := mb.f
		if f == nil {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "not a field")
		}
		ref := f.Class.JavaName() + "." + f.Name
		if !mb.accessible {
			if exc := t.lookupAccess(l, f.Class, f.Access, ref); exc != nil {
				return nil, exc
			}
		}
		kind := mhGet
		switch {
		case f.Static() && set:
			kind = mhPutStatic
		case f.Static():
			kind = mhGetStatic
		case set:
			kind = mhPut
		}
		if set && f.Access&cf.AccFinal != 0 && (f.Static() || !mb.accessible) {
			return nil, t.throwNew("java/lang/IllegalAccessException", "member is final: "+ref)
		}
		return t.fieldHandle(f, f.Class, kind), nil
	}
	reg(lkC,
		"lookupClass()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(lkOf(a).cls.Mirror()), nil }),
		"lookupModes()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if lkOf(a).full {
				return Int(lookupPublic | lookupPrivate | lookupProt | lookupPackage | lookupModule | lookupOrig), nil
			}
			return Int(lookupUncond), nil
		}),
		"in("+cls+")"+lk, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			l := lkOf(a)
			c := classOf(a[1].R)
			full := l.full && c.outermost() == l.cls.outermost()
			return Ref(t.newLookup(&lookup{cls: c, full: full})), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := lkOf(a)
			if !l.full {
				return t.str(l.cls.JavaName() + "/publicLookup"), nil
			}
			return t.str(l.cls.JavaName()), nil
		}),
		"findClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return t.forName(a[1].R, false) }),
		"findStatic("+cls+str+mt+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findMethod(lkOf(a), a[1].R, a[2].R, a[3].R, mhStatic)
		}),
		"findVirtual("+cls+str+mt+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findMethod(lkOf(a), a[1].R, a[2].R, a[3].R, mhVirtual)
		}),
		"findSpecial("+cls+str+mt+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			h, exc := t.findMethod(lkOf(a), a[1].R, a[2].R, a[3].R, mhSpecial)
			if exc != nil {
				return nil, exc
			}
			if a[4].R == nil {
				return nil, t.npe("")
			}
			h.typ = h.typ.with(h.typ.ret, append([]*Class{classOf(a[4].R)}, h.typ.params[1:]...))
			return h, nil
		}),
		"findConstructor("+cls+mt+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return nil, t.npe("")
			}
			c, typ := classOf(a[1].R), mtypeOf(a[2].R)
			ref := c.JavaName() + ".<init>" + typ.String() + "/newInvokeSpecial"
			if typ.ret.prim != 'V' {
				return nil, t.throwNew("java/lang/NoSuchMethodException", "no such constructor: "+ref)
			}
			m := c.methods["<init>"+typ.desc()]
			if m == nil || c.IsInterface() || c.Access&cf.AccAbstract != 0 || c.IsArray() || c.prim != 0 {
				return nil, t.throwNew("java/lang/NoSuchMethodException", "no such constructor: "+ref)
			}
			if exc := t.lookupAccess(lkOf(a), c, m.Access, ref); exc != nil {
				return nil, exc
			}
			return &mhandle{kind: mhCtor, m: m, typ: typ.with(c, typ.params)}, nil
		}),
		"findGetter("+cls+str+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findField(lkOf(a), a[1].R, a[2].R, a[3].R, mhGet)
		}),
		"findSetter("+cls+str+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findField(lkOf(a), a[1].R, a[2].R, a[3].R, mhPut)
		}),
		"findStaticGetter("+cls+str+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findField(lkOf(a), a[1].R, a[2].R, a[3].R, mhGetStatic)
		}),
		"findStaticSetter("+cls+str+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return t.findField(lkOf(a), a[1].R, a[2].R, a[3].R, mhPutStatic)
		}),
		"unreflect("+refl+"Method;)"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			mb, exc := memberOfObj(t, a[1].R)
			if exc != nil {
				return nil, exc
			}
			return methodHandleOf(t, lkOf(a), mb, mhVirtual)
		}),
		"unreflectSpecial("+refl+"Method;"+cls+")"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			mb, exc := memberOfObj(t, a[1].R)
			if exc != nil {
				return nil, exc
			}
			h, exc := methodHandleOf(t, lkOf(a), mb, mhSpecial)
			if exc != nil {
				return nil, exc
			}
			if a[2].R != nil && h.kind != mhStatic {
				h.typ = h.typ.with(h.typ.ret, append([]*Class{classOf(a[2].R)}, h.typ.params[1:]...))
			}
			return h, nil
		}),
		"unreflectConstructor("+refl+"Constructor;)"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			mb, exc := memberOfObj(t, a[1].R)
			if exc != nil {
				return nil, exc
			}
			if mb.m.Class.Access&cf.AccAbstract != 0 {
				return nil, t.throwNew("java/lang/InstantiationException", "Can't instantiate abstract class "+mb.m.Class.JavaName())
			}
			return methodHandleOf(t, lkOf(a), mb, mhCtor)
		}),
		"unreflectGetter("+refl+"Field;)"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return fieldOf(t, lkOf(a), a[1].R, false)
		}),
		"unreflectSetter("+refl+"Field;)"+mhD, handle(func(t *Thread, a []Value) (*mhandle, *Object) {
			return fieldOf(t, lkOf(a), a[1].R, true)
		}),
	)

	// MethodHandle.
	hOf := func(a []Value) *mhandle { h, _ := a[0].R.native.(*mhandle); return h }
	unsupported := nat(func(t *Thread, a []Value) (Value, *Object) {
		return void, t.throwNew("java/lang/UnsupportedOperationException", "cannot reflectively invoke MethodHandle")
	})
	reg(mhC,
		"type()"+mt, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.newMType(h.typ)), nil
		}),
		"invokeExact("+objA+")"+obj, unsupported,
		"invoke("+objA+")"+obj, unsupported,
		"invokeWithArguments("+objA+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			var xs []*Object
			if a[1].R != nil {
				xs = a[1].R.native.([]*Object)
			}
			return t.invokeWith(h, xs)
		}),
		"invokeWithArguments("+list+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			v, exc := t.vcall(a[1].R, "toArray", "()"+objA)
			if exc != nil {
				return void, exc
			}
			return t.invokeWith(h, v.R.native.([]*Object))
		}),
		"asType("+mt+")"+mhD, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			typ := mtypeOf(a[1].R)
			if typ == nil {
				return void, t.npe("")
			}
			n, exc := t.asType(h, typ)
			if exc != nil {
				return void, exc
			}
			if n == h {
				return a[0], nil
			}
			return Ref(t.newHandle(n)), nil
		}),
		"bindTo("+obj+")"+mhD, nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.handleOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if len(h.typ.params) == 0 || h.typ.params[0].prim != 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "no leading reference parameter")
			}
			if o := a[1].R; o != nil && !o.class.SubclassOf(h.typ.params[0]) {
				return void, t.throwNew("java/lang/ClassCastException", "Cannot cast "+o.class.JavaName()+" to "+h.typ.params[0].JavaName())
			}
			return Ref(t.newHandle(&mhandle{kind: mhInsert, next: h, vals: []Value{a[1]}, typ: &mtype{ret: h.typ.ret, params: h.typ.params[1:]}})), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if h := hOf(a); h != nil {
				return t.str(h.String()), nil
			}
			return t.str("MethodHandle"), nil
		}),
	)
	defGoClass(mhClass, mhC, nil)

	self := nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil })
	for _, c := range []string{"Integer", "Long", "Float", "Double", "String"} {
		reg("java/lang/"+c, "resolveConstantDesc("+lk+")Ljava/lang/"+c+";", self)
	}
}
