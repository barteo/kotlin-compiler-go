package vm

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// Class is a loaded class, interface, array class or primitive type.
type Class struct {
	vm         *VM
	Name       string // internal name: java/lang/String, [I, int for a primitive
	Access     uint16
	Super      *Class
	Interfaces []*Class
	info       *cf.Info
	reader     *cf.MethodReader
	methods    map[string]*Method // declared, by name+desc
	fields     []*Field           // declared
	nslots     int                // instance field slots, the superclass's too
	statics    []Value
	vcache     sync.Map                            // name+desc -> *Method: see findVirtual
	ifaces     atomic.Pointer[map[*Class]struct{}] // every interface, built by implements
	num        atomic.Uint32                       // see number
	sourceFile string

	// Array classes: the element class and its descriptor's first
	// character (I, L, [ ...). Primitive classes: prim is the descriptor.
	Elem     *Class
	elemKind byte
	prim     byte

	mirrorOnce sync.Once
	mirror     *Object

	// loader is the ClassLoader that defined the class, or nil for the
	// VM's own: see natives_loader.go.
	loader atomic.Pointer[Object]

	initMu        sync.Mutex
	initCond      *sync.Cond
	state         atomic.Int32 // initState; read without initMu on the fast paths
	initThread    *Thread
	initErr       *Object
	initErrThread string // the name of the thread whose initialization failed
}

const (
	stateLinked = iota
	stateInitializing
	stateInitialized
	stateError
)

// Field is a field of a class.
type Field struct {
	Class    *Class
	Name     string
	Desc     string
	Access   uint16
	slot     int // instance: index in Object.fields; static: in Class.statics
	constant any
}

// Static reports whether the field is static.
func (f *Field) Static() bool { return f.Access&cf.AccStatic != 0 }

// Method is a method of a class.
type Method struct {
	Class  *Class
	Name   string
	Desc   string
	Access uint16
	slots  int  // the arguments' slots, this included
	ret    byte // the return type's descriptor's first character

	once      sync.Once
	ready     atomic.Bool // prepare has run: code or native is set
	err       error
	maxLocals int
	maxStack  int
	code      []instr
	handlers  []handler
	lines     [][2]int // pc (instruction index) -> line
	native    Native
	// field is the field symbol of a method that only reads a field of
	// this, or only writes its argument to one (accessor says which): an
	// invoke of it reads or writes the field without running the method.
	field    *symbol
	accessor byte // 'g' for a getter, 's' for a setter
}

// Static reports whether the method is static.
func (m *Method) Static() bool { return m.Access&cf.AccStatic != 0 }

func (m *Method) String() string { return m.Class.Name + "." + m.Name + m.Desc }

// IsInterface reports whether the class is an interface.
func (c *Class) IsInterface() bool { return c.Access&cf.AccInterface != 0 }

// IsArray reports whether the class is an array class.
func (c *Class) IsArray() bool { return c.Elem != nil }

// JavaName returns the class's name as Class.getName has it.
func (c *Class) JavaName() string {
	if c.prim != 0 || c.IsArray() {
		return strings.ReplaceAll(c.Name, "/", ".")
	}
	return strings.ReplaceAll(c.Name, "/", ".")
}

// Load loads a class by internal name, or returns NoClassDefFoundError.
func (vm *VM) Load(name string) (*Class, error) {
	vm.mu.Lock()
	if c, ok := vm.classes[name]; ok {
		vm.mu.Unlock()
		return c, nil
	}
	vm.mu.Unlock()
	c, err := vm.define(name)
	if err != nil {
		return nil, err
	}
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if prev, ok := vm.classes[name]; ok {
		return prev, nil
	}
	vm.classes[name] = c
	return c, nil
}

// errNoClass is the error of a class that isn't on the class path.
type errNoClass struct{ name string }

func (e *errNoClass) Error() string { return strings.ReplaceAll(e.name, "/", ".") }

func (vm *VM) define(name string) (*Class, error) {
	if name[0] == '[' {
		return vm.arrayClass(name)
	}
	if c, err := vm.defineGo(name); c != nil || err != nil {
		return c, err
	}
	data, loader, err := vm.classSource(name)
	if err != nil {
		return nil, &errNoClass{name}
	}
	info, err := cf.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	reader, err := cf.NewMethodReader(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	c := &Class{vm: vm, Name: name, Access: info.Access, info: info, reader: reader, methods: map[string]*Method{}}
	c.initCond = sync.NewCond(&c.initMu)
	if loader != nil {
		c.loader.Store(loader)
	}
	c.sourceFile = sourceFile(data)
	if info.Super != "" {
		if c.Super, err = vm.Load(info.Super); err != nil {
			return nil, err
		}
		c.nslots = c.Super.nslots
	}
	for _, i := range info.Interfaces {
		ic, err := vm.Load(i)
		if err != nil {
			return nil, err
		}
		c.Interfaces = append(c.Interfaces, ic)
	}
	nstatic := 0
	for _, f := range info.Fields {
		fd := &Field{Class: c, Name: f.Name, Desc: f.Desc, Access: f.Access, constant: f.Constant}
		if fd.Static() {
			fd.slot = nstatic
			nstatic++
		} else {
			fd.slot = c.nslots
			c.nslots++
		}
		c.fields = append(c.fields, fd)
	}
	c.statics = make([]Value, nstatic)
	for _, f := range c.fields {
		if f.Static() && f.constant != nil {
			c.statics[f.slot] = vm.constantValue(f.constant)
		}
	}
	for _, m := range info.Methods {
		md := &Method{Class: c, Name: m.Name, Desc: m.Desc, Access: m.Access}
		md.slots, md.ret = argSlots(m.Desc)
		if !md.Static() {
			md.slots++
		}
		c.methods[m.Name+m.Desc] = md
	}
	return c, nil
}

func (vm *VM) classBytes(name string) ([]byte, error) {
	data, _, err := vm.classSource(name)
	return data, err
}

// classSource returns a class's bytes and the ClassLoader that defines
// it, nil for the VM's own: the classes ClassLoader.defineClass defined,
// the program's, the runtime library's, the class path's, then those of
// the URLClassLoaders.
func (vm *VM) classSource(name string) ([]byte, *Object, error) {
	if d, ok := vm.defined.Load(name); ok {
		d := d.(*definedClass)
		return d.data, d.loader, nil
	}
	data, err := vm.vmClassBytes(name)
	if err == nil {
		return data, nil, nil
	}
	if data, loader := vm.urlLoaderBytes(name); data != nil {
		return data, loader, nil
	}
	return nil, nil, err
}

// vmClassBytes returns a class's bytes from the program, the runtime
// library or the class path.
func (vm *VM) vmClassBytes(name string) ([]byte, error) {
	if data, ok := vm.mem[name]; ok {
		return data, nil
	}
	if data, ok := vm.base[name]; ok {
		return data, nil
	}
	if vm.cp == nil {
		return nil, fmt.Errorf("class %s not found", name)
	}
	return vm.cp.Bytes(name)
}

func (vm *VM) constantValue(c any) Value {
	switch x := c.(type) {
	case int32:
		return Int(x)
	case int64:
		return Long(x)
	case float32:
		return Float(x)
	case float64:
		return Double(x)
	case string:
		return Ref(vm.Intern(x))
	}
	return Value{}
}

// arrayClass makes the class of an array type.
func (vm *VM) arrayClass(name string) (*Class, error) {
	object, err := vm.Load("java/lang/Object")
	if err != nil {
		return nil, err
	}
	c := &Class{vm: vm, Name: name, Access: cf.AccPublic | cf.AccFinal | cf.AccAbstract, Super: object, methods: map[string]*Method{}}
	c.initCond = sync.NewCond(&c.initMu)
	c.state.Store(stateInitialized)
	for _, i := range []string{"java/lang/Cloneable", "java/io/Serializable"} {
		if ic, err := vm.Load(i); err == nil {
			c.Interfaces = append(c.Interfaces, ic)
		}
	}
	elem := name[1:]
	c.elemKind = elem[0]
	switch elem[0] {
	case 'L':
		if c.Elem, err = vm.Load(elem[1 : len(elem)-1]); err != nil {
			return nil, err
		}
	case '[':
		if c.Elem, err = vm.Load(elem); err != nil {
			return nil, err
		}
	default:
		c.Elem = vm.primitive(elem[0])
	}
	return c, nil
}

// primitive returns the class of a primitive type by descriptor.
func (vm *VM) primitive(desc byte) *Class {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	if c := vm.prims[desc]; c != nil {
		return c
	}
	c := &Class{vm: vm, Name: primNames[desc], Access: cf.AccPublic | cf.AccFinal | cf.AccAbstract, prim: desc, methods: map[string]*Method{}}
	c.initCond = sync.NewCond(&c.initMu)
	c.state.Store(stateInitialized)
	vm.prims[desc] = c
	return c
}

var primNames = map[byte]string{'Z': "boolean", 'B': "byte", 'C': "char", 'S': "short", 'I': "int", 'J': "long", 'F': "float", 'D': "double", 'V': "void"}

// arrayOf returns the class of arrays of c.
func (vm *VM) arrayOf(c *Class) (*Class, error) {
	switch {
	case c.prim != 0:
		return vm.Load("[" + string(c.prim))
	case c.IsArray():
		return vm.Load("[" + c.Name)
	}
	return vm.Load("[L" + c.Name + ";")
}

// Descriptor returns the class's type descriptor.
func (c *Class) Descriptor() string {
	switch {
	case c.prim != 0:
		return string(c.prim)
	case c.IsArray():
		return c.Name
	}
	return "L" + c.Name + ";"
}

// field finds a field by name and descriptor, as the JVM resolves one:
// in the class, its interfaces, then its superclass.
func (c *Class) field(name, desc string) *Field {
	for _, f := range c.fields {
		if f.Name == name && (desc == "" || f.Desc == desc) {
			return f
		}
	}
	for _, i := range c.Interfaces {
		if f := i.field(name, desc); f != nil {
			return f
		}
	}
	if c.Super != nil {
		return c.Super.field(name, desc)
	}
	return nil
}

// Field returns a field by name, declared in the class or inherited.
func (c *Class) Field(name string) *Field { return c.field(name, "") }

// method finds a method by name and descriptor, as the JVM resolves a
// method reference: in the class and its superclasses, then in its
// interfaces.
func (c *Class) method(key string) *Method {
	for k := c; k != nil; k = k.Super {
		if m := k.methods[key]; m != nil {
			return m
		}
	}
	return c.interfaceMethod(key, map[*Class]bool{})
}

func (c *Class) interfaceMethod(key string, seen map[*Class]bool) *Method {
	var abstract *Method
	for k := c; k != nil; k = k.Super {
		for _, i := range k.Interfaces {
			if seen[i] {
				continue
			}
			seen[i] = true
			if m := i.methods[key]; m != nil && m.Access&cf.AccAbstract == 0 {
				return m
			} else if m != nil && abstract == nil {
				abstract = m
			}
			if m := i.interfaceMethod(key, seen); m != nil && m.Access&cf.AccAbstract == 0 {
				return m
			} else if m != nil && abstract == nil {
				abstract = m
			}
		}
	}
	return abstract
}

// maximallySpecific selects the interface method of key that a class c
// without one of its own inherits, as the JVM does: of the superinterfaces
// of c that declare it, the ones none of the others extend, preferring
// one with a body. (The order of the search breaks a tie, which javac
// and kotlinc reject.)
func (c *Class) maximallySpecific(key string) *Method {
	var cands []*Method
	seen := map[*Class]bool{}
	var walk func(i *Class)
	walk = func(i *Class) {
		if seen[i] {
			return
		}
		seen[i] = true
		if m := i.methods[key]; m != nil && m.Access&(cf.AccStatic|cf.AccPrivate) == 0 {
			cands = append(cands, m)
		}
		for _, j := range i.Interfaces {
			walk(j)
		}
	}
	for k := c; k != nil; k = k.Super {
		for _, i := range k.Interfaces {
			walk(i)
		}
	}
	var abstract *Method
	for _, m := range cands {
		specific := true
		for _, o := range cands {
			if o != m && o.Class != m.Class && o.Class.implements(m.Class) {
				specific = false
				break
			}
		}
		if !specific {
			continue
		}
		if m.Access&cf.AccAbstract == 0 {
			return m
		}
		if abstract == nil {
			abstract = m
		}
	}
	if abstract == nil && len(cands) > 0 {
		return cands[0]
	}
	return abstract
}

// findVirtual selects the method a virtual or interface call of key
// runs on an object of class c.
func (c *Class) findVirtual(key string) *Method {
	if m, ok := c.vcache.Load(key); ok {
		return m.(*Method)
	}
	var found *Method
	for k := c; k != nil; k = k.Super {
		if m := k.methods[key]; m != nil && m.Access&cf.AccStatic == 0 {
			if m.Access&cf.AccAbstract == 0 {
				found = m
				break
			}
			if found == nil {
				found = m
			}
			break
		}
	}
	if found == nil || found.Access&cf.AccAbstract != 0 {
		if m := c.maximallySpecific(key); m != nil && (found == nil || m.Access&cf.AccAbstract == 0) {
			found = m
		}
	}
	if found == nil || found.Access&cf.AccAbstract != 0 {
		if m := c.bridgeTarget(key, nil); m != nil {
			found = m
		}
	} else if found.Class != c && c.vm.isBase(found.Class) && c.vm.isBase(c) {
		// A runtime library class below the one found may have the method
		// a bridge would call, as EnumMap.put(Enum, Object) is Map.put's.
		if m := c.bridgeTarget(key, found.Class); m != nil {
			found = m
		}
	}
	if found != nil {
		c.vcache.Store(key, found)
	}
	return found
}

// bridgeTarget stands in for the bridge methods javac would generate in
// the runtime library's classes, whose declarations have none: a call of
// key with no implementation runs the native method of the same name
// whose parameters erase to the same kinds, preferring exact parameters
// (a covariant return, as StringBuilder.append(CharSequence)Appendable)
// and then the only loose match (a generic parameter, as
// Integer.compareTo(Object)).
//
// The search stops at class stop, if not nil.
func (c *Class) bridgeTarget(key string, stop *Class) *Method {
	i := strings.IndexByte(key, '(')
	name, desc := key[:i], key[i:]
	params := desc[:strings.IndexByte(desc, ')')+1]
	want := paramKinds(params)
	for k := c; k != nil && k != stop && !k.IsInterface(); k = k.Super {
		var loose *Method
		n := 0
		for _, m := range k.methods {
			if m.Name != name || m.Access&(cf.AccNative|cf.AccStatic|cf.AccAbstract) != cf.AccNative {
				continue
			}
			if strings.HasPrefix(m.Desc, params) {
				return m
			}
			if paramKinds(m.Desc[:strings.IndexByte(m.Desc, ')')+1]) == want && retKind(m.Desc) == retKind(desc) &&
				bridgeable(paramTypes(desc), paramTypes(m.Desc)) {
				loose = m
				n++
			}
		}
		if n == 1 {
			return loose
		}
	}
	return nil
}

// bridgeable reports whether a bridge with parameters from could call a
// method with parameters to: an array parameter erases only to itself or
// to Object, as byte[] is not CRC32.update(ByteBuffer)'s.
func bridgeable(from, to []string) bool {
	for i := range from {
		f, t := from[i], to[i]
		if f == t || f == "Ljava/lang/Object;" {
			continue
		}
		if f[0] == '[' || t[0] == '[' {
			return false
		}
	}
	return true
}

// paramKinds maps a parameter list to its kinds: primitives as
// themselves, references as L.
func paramKinds(params string) string {
	var b strings.Builder
	for i := 1; i < len(params) && params[i] != ')'; i++ {
		switch params[i] {
		case 'L':
			i = strings.IndexByte(params[i:], ';') + i
			b.WriteByte('L')
		case '[':
			for params[i] == '[' {
				i++
			}
			if params[i] == 'L' {
				i = strings.IndexByte(params[i:], ';') + i
			}
			b.WriteByte('L')
		default:
			b.WriteByte(params[i])
		}
	}
	return b.String()
}

func retKind(desc string) byte {
	r := desc[strings.IndexByte(desc, ')')+1]
	if r == '[' {
		return 'L'
	}
	return r
}

// Method returns the method of name and descriptor that a virtual call
// runs on objects of the class.
func (c *Class) Method(name, desc string) *Method { return c.findVirtual(name + desc) }

// DeclaredMethod returns a method the class declares.
func (c *Class) DeclaredMethod(name, desc string) *Method { return c.methods[name+desc] }

// SubclassOf reports whether objects of c are instances of d.
func (c *Class) SubclassOf(d *Class) bool {
	if c == d {
		return true
	}
	if c.IsArray() {
		if d.IsArray() {
			if c.Elem.prim != 0 || d.Elem.prim != 0 {
				return c.Elem == d.Elem
			}
			return c.Elem.SubclassOf(d.Elem)
		}
		return d.Name == "java/lang/Object" || d.Name == "java/lang/Cloneable" || d.Name == "java/io/Serializable"
	}
	if d.IsInterface() {
		return c.implements(d)
	}
	for k := c.Super; k != nil; k = k.Super {
		if k == d {
			return true
		}
	}
	return false
}

// classNumbers numbers classes for megamorphic call sites' caches.
var classNumbers atomic.Uint32

// number returns a small number for c, given the first time it's asked
// for, so classes that a call site sees one after another get different
// cache entries.
func (c *Class) number() uint32 {
	if n := c.num.Load(); n != 0 {
		return n
	}
	n := classNumbers.Add(1)
	if !c.num.CompareAndSwap(0, n) {
		return c.num.Load()
	}
	return n
}

// implements reports whether c implements interface d. It builds the set
// of c's interfaces the first time: a class's interfaces are fixed
// before anything can reach it.
func (c *Class) implements(d *Class) bool {
	set := c.ifaces.Load()
	if set == nil {
		m := map[*Class]struct{}{}
		var add func(k *Class)
		add = func(k *Class) {
			for _, i := range k.Interfaces {
				if _, ok := m[i]; !ok {
					m[i] = struct{}{}
					add(i)
				}
			}
		}
		for k := c; k != nil; k = k.Super {
			add(k)
		}
		c.ifaces.Store(&m)
		set = &m
	}
	_, ok := (*set)[d]
	return ok
}

// sourceFile reads a class file's SourceFile attribute.
func sourceFile(data []byte) string {
	info, err := cf.ReadSourceFile(data)
	if err != nil {
		return ""
	}
	return info
}
