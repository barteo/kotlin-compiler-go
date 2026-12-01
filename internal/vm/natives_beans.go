package vm

import (
	"sort"
	"strings"
)

// This file has java.beans' Introspector, FeatureDescriptor and
// PropertyDescriptor: JavaBean properties found by reflection over a
// class's public methods, as the JDK's Introspector finds them when no
// BeanInfo classes are present.

const beanInfoImpl = "java/beans/GenericBeanInfo"

// feature is the payload of a FeatureDescriptor or PropertyDescriptor.
type feature struct {
	name, display, short       string
	expert, hidden, preferred  bool
	values                     map[string]*Object
	keys                       []string // the order of values' keys
	typ, read, write, editor   *Object  // PropertyDescriptor's
	bound, constrained, isProp bool
}

func featureOf(o *Object) *feature {
	f, _ := o.native.(*feature)
	if f == nil {
		f = &feature{}
		o.native = f
	}
	return f
}

// decapitalize is Introspector.decapitalize.
func decapitalize(s string) string {
	if s == "" {
		return s
	}
	if len(s) > 1 && s[0] >= 'A' && s[0] <= 'Z' && s[1] >= 'A' && s[1] <= 'Z' {
		return s
	}
	if s[0] >= 'A' && s[0] <= 'Z' {
		return string(s[0]+'a'-'A') + s[1:]
	}
	return s
}

// beanMethod is what the Introspector needs of a public method.
type beanMethod struct {
	m       *Object
	name    string
	params  []*Object
	ret     *Object
	retVoid bool
}

// beanMethods lists a class's public instance methods, leaving out
// those declared in stop or its superclasses.
func (t *Thread) beanMethods(c, stop *Object) ([]beanMethod, *Object) {
	v, exc := t.vcall(c, "getMethods", "()[Ljava/lang/reflect/Method;")
	if exc != nil {
		return nil, exc
	}
	var out []beanMethod
	for _, m := range v.R.native.([]*Object) {
		mods, exc := t.vcall(m, "getModifiers", "()I")
		if exc != nil {
			return nil, exc
		}
		if mods.I()&0x8 != 0 { // static
			continue
		}
		if b, exc := t.vcall(m, "isBridge", "()Z"); exc != nil || b.Z() {
			if exc != nil {
				return nil, exc
			}
			continue
		}
		if stop != nil {
			d, exc := t.vcall(m, "getDeclaringClass", "()Ljava/lang/Class;")
			if exc != nil {
				return nil, exc
			}
			if dc := classOf(d.R); dc != nil && classOf(stop).isSubclassOfName(dc.Name) {
				continue
			}
		}
		name, exc := t.vcall(m, "getName", "()Ljava/lang/String;")
		if exc != nil {
			return nil, exc
		}
		ps, exc := t.vcall(m, "getParameterTypes", "()[Ljava/lang/Class;")
		if exc != nil {
			return nil, exc
		}
		ret, exc := t.vcall(m, "getReturnType", "()Ljava/lang/Class;")
		if exc != nil {
			return nil, exc
		}
		rc := classOf(ret.R)
		out = append(out, beanMethod{m: m, name: GoString(name.R), params: ps.R.native.([]*Object), ret: ret.R, retVoid: rc != nil && rc.prim == 'V'})
	}
	return out, nil
}

// assignable reports whether a value of class from can be stored in to.
func assignable(to, from *Object) bool {
	if to == from {
		return true
	}
	tc, fc := classOf(to), classOf(from)
	if tc == nil || fc == nil || tc.prim != 0 || fc.prim != 0 {
		return false
	}
	return fc.isSubclassOfName(tc.Name)
}

// beanProperties finds the JavaBean properties of a class, by name.
func (t *Thread) beanProperties(c, stop *Object) ([]*Object, *Object) {
	ms, exc := t.beanMethods(c, stop)
	if exc != nil {
		return nil, exc
	}
	type prop struct {
		getters, iss, setters []beanMethod
	}
	props := map[string]*prop{}
	get := func(n string) *prop {
		p := props[n]
		if p == nil {
			p = &prop{}
			props[n] = p
		}
		return p
	}
	for _, m := range ms {
		switch {
		case len(m.params) == 0 && !m.retVoid && strings.HasPrefix(m.name, "get") && len(m.name) > 3:
			get(decapitalize(m.name[3:])).getters = append(get(decapitalize(m.name[3:])).getters, m)
		case len(m.params) == 0 && classOf(m.ret) != nil && classOf(m.ret).prim == 'Z' && strings.HasPrefix(m.name, "is") && len(m.name) > 2:
			get(decapitalize(m.name[2:])).iss = append(get(decapitalize(m.name[2:])).iss, m)
		case len(m.params) == 1 && m.retVoid && strings.HasPrefix(m.name, "set") && len(m.name) > 3:
			get(decapitalize(m.name[3:])).setters = append(get(decapitalize(m.name[3:])).setters, m)
		}
	}
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	pd := t.vm.mustLoad("java/beans/PropertyDescriptor")
	var out []*Object
	for _, n := range names {
		p := props[n]
		var read, write *beanMethod
		switch {
		case len(p.iss) > 0:
			read = &p.iss[0]
		case len(p.getters) > 0:
			read = &p.getters[0]
		}
		for i := range p.setters {
			s := &p.setters[i]
			if read == nil || assignable(s.params[0], read.ret) {
				if write == nil || read != nil && s.params[0] == read.ret {
					write = s
				}
			}
		}
		if read == nil && write == nil {
			continue
		}
		f := &feature{name: n, display: n, isProp: true}
		if read != nil {
			f.read, f.typ = read.m, read.ret
		}
		if write != nil {
			f.write = write.m
			if f.typ == nil {
				f.typ = write.params[0]
			}
		}
		o := t.vm.alloc(pd)
		o.native = f
		out = append(out, o)
	}
	return out, nil
}

func init() {
	const cls = "Ljava/lang/Class;"
	const bi = "Ljava/beans/BeanInfo;"
	const meth = "Ljava/lang/reflect/Method;"
	defGoClass(beanInfoImpl, "", []string{"java/beans/BeanInfo"},
		"getPropertyDescriptors()[Ljava/beans/PropertyDescriptor;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ps := a[0].R.native.([]*Object)
			return Ref(t.vm.NewObjectArray("java/beans/PropertyDescriptor", append([]*Object(nil), ps...))), nil
		}),
		"getDefaultEventIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(-1), nil }),
		"getDefaultPropertyIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(-1), nil }),
		"getAdditionalBeanInfo()[Ljava/beans/BeanInfo;", nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, nil }),
	)
	beanInfo := func(t *Thread, c, stop *Object) (Value, *Object) {
		if c == nil {
			return Value{}, t.npe("")
		}
		if stop != nil && (stop == c || !classOf(c).isSubclassOfName(classOf(stop).Name)) {
			return Value{}, t.throwNew("java/beans/IntrospectionException",
				strings.ReplaceAll(classOf(stop).Name, "/", ".")+" not superclass of "+strings.ReplaceAll(classOf(c).Name, "/", "."))
		}
		ps, exc := t.beanProperties(c, stop)
		if exc != nil {
			return Value{}, exc
		}
		return Ref(t.vm.newGo(beanInfoImpl, ps)), nil
	}
	reg("java/beans/Introspector",
		"getBeanInfo("+cls+")"+bi, nat(func(t *Thread, a []Value) (Value, *Object) { return beanInfo(t, a[0].R, nil) }),
		"getBeanInfo("+cls+"I)"+bi, nat(func(t *Thread, a []Value) (Value, *Object) { return beanInfo(t, a[0].R, nil) }),
		"getBeanInfo("+cls+cls+")"+bi, nat(func(t *Thread, a []Value) (Value, *Object) { return beanInfo(t, a[0].R, a[1].R) }),
		"getBeanInfo("+cls+cls+"I)"+bi, nat(func(t *Thread, a []Value) (Value, *Object) { return beanInfo(t, a[0].R, a[1].R) }),
		"decapitalize(Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, nil
			}
			return t.str(decapitalize(jstr(a[0]))), nil
		}),
		"getBeanInfoSearchPath()[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.stringArray([][]uint16{toUTF16("sun.beans.infos")}), nil
		}),
		"setBeanInfoSearchPath([Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"flushCaches()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"flushFromCaches("+cls+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return void, nil
		}),
	)

	f := func(a []Value) *feature { return featureOf(a[0].R) }
	strOrNull := func(t *Thread, s string) Value {
		if s == "" {
			return Value{}
		}
		return t.str(s)
	}
	reg("java/beans/FeatureDescriptor",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { featureOf(a[0].R); return void, nil }),
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return strOrNull(t, f(a).name), nil }),
		"setName(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).name = GoString(a[1].R); return void, nil }),
		"getDisplayName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f(a).display == "" {
				return strOrNull(t, f(a).name), nil
			}
			return t.str(f(a).display), nil
		}),
		"setDisplayName(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).display = GoString(a[1].R); return void, nil }),
		"isExpert()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(f(a).expert), nil }),
		"setExpert(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).expert = a[1].Z(); return void, nil }),
		"isHidden()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(f(a).hidden), nil }),
		"setHidden(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).hidden = a[1].Z(); return void, nil }),
		"isPreferred()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(f(a).preferred), nil }),
		"setPreferred(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).preferred = a[1].Z(); return void, nil }),
		"getShortDescription()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f(a).short == "" {
				v, exc := t.vcall(a[0].R, "getDisplayName", "()Ljava/lang/String;")
				return v, exc
			}
			return t.str(f(a).short), nil
		}),
		"setShortDescription(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) { f(a).short = GoString(a[1].R); return void, nil }),
		"setValue(Ljava/lang/String;Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			ft, k := f(a), jstr(a[1])
			if ft.values == nil {
				ft.values = map[string]*Object{}
			}
			if _, ok := ft.values[k]; !ok {
				ft.keys = append(ft.keys, k)
			}
			ft.values[k] = a[2].R
			return void, nil
		}),
		"getValue(Ljava/lang/String;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, nil
			}
			return Ref(f(a).values[jstr(a[1])]), nil
		}),
		"attributeNames()Ljava/util/Enumeration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var ks []*Object
			for _, k := range f(a).keys {
				ks = append(ks, t.vm.NewString(k))
			}
			return Ref(t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: ks})), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := strings.ReplaceAll(a[0].R.class.Name, "/", ".") + "[name=" + f(a).name
			if ft := f(a); ft.isProp {
				if ft.typ != nil {
					s += "; propertyType=" + classDisplay(ft.typ)
				}
			}
			return t.str(s + "]"), nil
		}),
	)

	setMethods := func(t *Thread, ft *feature, c *Object, read, write string) *Object {
		ms, exc := t.beanMethods(c, nil)
		if exc != nil {
			return exc
		}
		for _, m := range ms {
			if read != "" && m.name == read && len(m.params) == 0 {
				ft.read, ft.typ = m.m, m.ret
			}
		}
		for _, m := range ms {
			if write != "" && m.name == write && len(m.params) == 1 && (ft.typ == nil || m.params[0] == ft.typ) {
				ft.write = m.m
				if ft.typ == nil {
					ft.typ = m.params[0]
				}
			}
		}
		if read != "" && ft.read == nil {
			return t.throwNew("java/beans/IntrospectionException", "Method not found: "+read)
		}
		if write != "" && ft.write == nil {
			return t.throwNew("java/beans/IntrospectionException", "Method not found: "+write)
		}
		return nil
	}
	ft := func(a []Value) *feature { return featureOf(a[0].R) }
	reg("java/beans/PropertyDescriptor",
		"<init>(Ljava/lang/String;"+cls+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || jstr(a[1]) == "" {
				return void, t.throwNew("java/beans/IntrospectionException", "bad property name")
			}
			n := jstr(a[1])
			x := &feature{name: n, isProp: true}
			a[0].R.native = x
			cap := strings.ToUpper(n[:1]) + n[1:]
			if exc := setMethods(t, x, a[2].R, "is"+cap, "set"+cap); exc == nil {
				return void, nil
			}
			x.read, x.write, x.typ = nil, nil, nil
			return void, setMethods(t, x, a[2].R, "get"+cap, "set"+cap)
		}),
		"<init>(Ljava/lang/String;"+cls+"Ljava/lang/String;Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || jstr(a[1]) == "" {
				return void, t.throwNew("java/beans/IntrospectionException", "bad property name")
			}
			x := &feature{name: jstr(a[1]), isProp: true}
			a[0].R.native = x
			return void, setMethods(t, x, a[2].R, GoString(a[3].R), GoString(a[4].R))
		}),
		"<init>(Ljava/lang/String;"+meth+meth+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || jstr(a[1]) == "" {
				return void, t.throwNew("java/beans/IntrospectionException", "bad property name")
			}
			x := &feature{name: jstr(a[1]), isProp: true, read: a[2].R, write: a[3].R}
			a[0].R.native = x
			if x.read != nil {
				v, exc := t.vcall(x.read, "getReturnType", "()Ljava/lang/Class;")
				if exc != nil {
					return void, exc
				}
				x.typ = v.R
			} else if x.write != nil {
				v, exc := t.vcall(x.write, "getParameterTypes", "()[Ljava/lang/Class;")
				if exc != nil {
					return void, exc
				}
				if ps := v.R.native.([]*Object); len(ps) == 1 {
					x.typ = ps[0]
				}
			}
			return void, nil
		}),
		"getPropertyType()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ft(a).typ), nil }),
		"getReadMethod()"+meth, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ft(a).read), nil }),
		"setReadMethod("+meth+")V", nat(func(t *Thread, a []Value) (Value, *Object) { ft(a).read = a[1].R; return void, nil }),
		"getWriteMethod()"+meth, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ft(a).write), nil }),
		"setWriteMethod("+meth+")V", nat(func(t *Thread, a []Value) (Value, *Object) { ft(a).write = a[1].R; return void, nil }),
		"isBound()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ft(a).bound), nil }),
		"setBound(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { ft(a).bound = a[1].Z(); return void, nil }),
		"isConstrained()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ft(a).constrained), nil }),
		"setConstrained(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { ft(a).constrained = a[1].Z(); return void, nil }),
		"setPropertyEditorClass("+cls+")V", nat(func(t *Thread, a []Value) (Value, *Object) { ft(a).editor = a[1].R; return void, nil }),
		"getPropertyEditorClass()"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ft(a).editor), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			if a[1].R == nil || !a[1].R.class.isSubclassOfName("java/beans/PropertyDescriptor") {
				return Bool(false), nil
			}
			x, y := ft(a), featureOf(a[1].R)
			return Bool(x.name == y.name && x.typ == y.typ && x.read == y.read && x.write == y.write &&
				x.bound == y.bound && x.constrained == y.constrained && x.editor == y.editor), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := ft(a)
			h := int32(7)
			for _, o := range []*Object{x.typ, x.read, x.write, x.editor} {
				var k int32
				if o != nil {
					v, exc := t.vcall(o, "hashCode", "()I")
					if exc != nil {
						return Value{}, exc
					}
					k = v.I()
				}
				h = 37*h + k
			}
			h = 37*h + javaStringHash(x.name)
			b := func(z bool) int32 {
				if z {
					return 1
				}
				return 0
			}
			h = 37*h + b(x.bound)
			h = 37*h + b(x.constrained)
			return Int(h), nil
		}),
	)
}

// classDisplay is Class.getName of a Class object.
func classDisplay(c *Object) string {
	if k := classOf(c); k != nil {
		return strings.ReplaceAll(k.Name, "/", ".")
	}
	return "?"
}
