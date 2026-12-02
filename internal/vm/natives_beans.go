package vm

import (
	"sort"
	"strings"
	"sync"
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

// java.util.EventObject keeps its source in its protected field, as
// subclasses may read it; java.beans.PropertyChangeEvent and
// PropertyChangeSupport keep their state in Go payloads.

type propEvent struct {
	name                  *Object
	old, new, propagation *Object
}

type propSupport struct {
	mu     sync.Mutex
	source *Object
	all    []*Object
	named  map[string][]*Object
	names  []string // named's keys in the order they were first added
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj = "Ljava/lang/Object;"
		str = "Ljava/lang/String;"
		ev  = "java/beans/PropertyChangeEvent"
		lis = "Ljava/beans/PropertyChangeListener;"
		sup = "java/beans/PropertyChangeSupport"
	)
	source := func(o *Object) Value {
		if f := o.class.field("source", ""); f != nil {
			return o.fields[f.slot]
		}
		return Value{}
	}
	reg("java/util/EventObject",
		"<init>("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "null source")
			}
			setField(a[0].R, "source", a[1])
			return void, nil
		}),
		"getSource()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return source(a[0].R), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toString(source(a[0].R).R)
			if exc != nil {
				return void, exc
			}
			return t.str(a[0].R.class.JavaName() + "[source=" + s + "]"), nil
		}),
	)
	evOf := func(o *Object) *propEvent {
		e, _ := o.native.(*propEvent)
		if e == nil {
			e = &propEvent{}
			o.native = e
		}
		return e
	}
	reg(ev,
		"<init>("+obj+str+obj+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "null source")
			}
			setField(a[0].R, "source", a[1])
			*evOf(a[0].R) = propEvent{name: a[2].R, old: a[3].R, new: a[4].R}
			return void, nil
		}),
		"getPropertyName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(evOf(a[0].R).name), nil }),
		"getOldValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(evOf(a[0].R).old), nil }),
		"getNewValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(evOf(a[0].R).new), nil }),
		"getPropagationId()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(evOf(a[0].R).propagation), nil }),
		"setPropagationId("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			evOf(a[0].R).propagation = a[1].R
			return void, nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			e := evOf(a[0].R)
			var b strings.Builder
			b.WriteString(a[0].R.class.JavaName())
			for _, p := range []struct {
				k string
				v *Object
			}{{"[propertyName=", e.name}, {"; oldValue=", e.old}, {"; newValue=", e.new}, {"; propagationId=", e.propagation}, {"; source=", source(a[0].R).R}} {
				s, exc := t.toString(p.v)
				if exc != nil {
					return void, exc
				}
				b.WriteString(p.k + s)
			}
			return t.str(b.String() + "]"), nil
		}),
	)
	supOf := func(o *Object) *propSupport {
		s, _ := o.native.(*propSupport)
		if s == nil {
			s = &propSupport{named: map[string][]*Object{}}
			o.native = s
		}
		return s
	}
	without := func(ls []*Object, l *Object) []*Object {
		for i, x := range ls {
			if x == l {
				return append(ls[:i:i], ls[i+1:]...)
			}
		}
		return ls
	}
	// fire sends an event to the listeners for all properties, then to
	// those for its property, as the JDK does.
	fire := func(t *Thread, s *propSupport, e *Object, name *Object) *Object {
		s.mu.Lock()
		ls := append([]*Object(nil), s.all...)
		if name != nil {
			ls = append(ls, s.named[GoString(name)]...)
		}
		s.mu.Unlock()
		for _, l := range ls {
			if _, exc := t.InvokeVirtual(l, "propertyChange", "(Ljava/beans/PropertyChangeEvent;)V", Ref(e)); exc != nil {
				return exc
			}
		}
		return nil
	}
	fireValues := func(t *Thread, this, name, old, nu *Object) (Value, *Object) {
		if old != nil && nu != nil {
			if eq, exc := t.equals(old, nu); exc != nil || eq {
				return void, exc
			}
		}
		s := supOf(this)
		e, exc := t.construct(ev, "("+obj+str+obj+obj+")V", Ref(s.source), Ref(name), Ref(old), Ref(nu))
		if exc != nil {
			return void, exc
		}
		return void, fire(t, s, e, name)
	}
	listeners := func(t *Thread, ls []*Object) Value {
		return Ref(t.vm.NewObjectArray("java/beans/PropertyChangeListener", append([]*Object(nil), ls...)))
	}
	reg(sup,
		"<init>("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			supOf(a[0].R).source = a[1].R
			return void, nil
		}),
		"addPropertyChangeListener("+lis+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R != nil {
				s := supOf(a[0].R)
				s.mu.Lock()
				s.all = append(s.all, a[1].R)
				s.mu.Unlock()
			}
			return void, nil
		}),
		"removePropertyChangeListener("+lis+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := supOf(a[0].R)
			s.mu.Lock()
			s.all = without(s.all, a[1].R)
			s.mu.Unlock()
			return void, nil
		}),
		"addPropertyChangeListener("+str+lis+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R != nil && a[2].R != nil {
				s := supOf(a[0].R)
				n := GoString(a[1].R)
				s.mu.Lock()
				if _, ok := s.named[n]; !ok {
					s.names = append(s.names, n)
				}
				s.named[n] = append(s.named[n], a[2].R)
				s.mu.Unlock()
			}
			return void, nil
		}),
		"removePropertyChangeListener("+str+lis+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R != nil {
				s := supOf(a[0].R)
				n := GoString(a[1].R)
				s.mu.Lock()
				if ls, ok := s.named[n]; ok {
					s.named[n] = without(ls, a[2].R)
				}
				s.mu.Unlock()
			}
			return void, nil
		}),
		"getPropertyChangeListeners()[Ljava/beans/PropertyChangeListener;", nat(func(t *Thread, a []Value) (Value, *Object) {
			// The JDK wraps named listeners in PropertyChangeListenerProxy;
			// only the listeners for all properties are returned here.
			s := supOf(a[0].R)
			s.mu.Lock()
			defer s.mu.Unlock()
			return listeners(t, s.all), nil
		}),
		"getPropertyChangeListeners("+str+")[Ljava/beans/PropertyChangeListener;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := supOf(a[0].R)
			s.mu.Lock()
			defer s.mu.Unlock()
			if a[1].R == nil {
				return listeners(t, nil), nil
			}
			return listeners(t, s.named[GoString(a[1].R)]), nil
		}),
		"hasListeners("+str+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := supOf(a[0].R)
			s.mu.Lock()
			defer s.mu.Unlock()
			return Bool(len(s.all) > 0 || a[1].R != nil && len(s.named[GoString(a[1].R)]) > 0), nil
		}),
		"firePropertyChange("+str+obj+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return fireValues(t, a[0].R, a[1].R, a[2].R, a[3].R)
		}),
		"firePropertyChange("+str+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].I() == a[3].I() {
				return void, nil
			}
			return fireValues(t, a[0].R, a[1].R, t.vm.box(a[2], 'I'), t.vm.box(a[3], 'I'))
		}),
		"firePropertyChange("+str+"ZZ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].I() == a[3].I() {
				return void, nil
			}
			return fireValues(t, a[0].R, a[1].R, t.vm.box(a[2], 'Z'), t.vm.box(a[3], 'Z'))
		}),
		"firePropertyChange(Ljava/beans/PropertyChangeEvent;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			e := evOf(a[1].R)
			if e.old != nil && e.new != nil {
				if eq, exc := t.equals(e.old, e.new); exc != nil || eq {
					return void, exc
				}
			}
			return void, fire(t, supOf(a[0].R), a[1].R, e.name)
		}),
	)
}
