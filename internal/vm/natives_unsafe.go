package vm

import (
	"encoding/binary"
	"strings"
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// sun.misc.Unsafe over objects' fields and arrays' elements. An instance
// field's offset is its slot; a static field's is its slot tagged with
// unsafeStatic, with its class's mirror as the base; an array element's
// is unsafeArrayBase + index * scale, the scales a 64-bit JVM with
// compressed references has, so libraries' offset arithmetic maps back
// to an index. Off-heap memory (raw addresses, allocateMemory,
// copyMemory) is left out: those methods throw, and krt doesn't declare
// most of them, so libraries that probe for them take their portable
// paths.

const (
	unsafeArrayBase = 16
	unsafeStatic    = 1 << 32
)

// unsafeScale is the index scale of an array class's elements.
func unsafeScale(c *Class) int {
	switch c.elemKind {
	case 'Z', 'B':
		return 1
	case 'C', 'S':
		return 2
	case 'I', 'F':
		return 4
	case 'J', 'D':
		return 8
	}
	return 4
}

// unsafeSize is the size of an access of a kind.
func unsafeSize(k byte) int {
	switch k {
	case 'Z', 'B':
		return 1
	case 'C', 'S':
		return 2
	case 'J', 'D':
		return 8
	}
	return 4
}

// unsafeNorm gives a value read or written as kind k its canonical form.
func unsafeNorm(k byte, v Value) Value {
	switch k {
	case 'Z':
		return Bool(v.N&0xff != 0)
	case 'B':
		return Int(int32(int8(v.N)))
	case 'S':
		return Int(int32(int16(v.N)))
	case 'C':
		return Int(int32(uint16(v.N)))
	case 'I', 'F':
		return Value{N: uint64(uint32(v.N))}
	case 'L':
		return Ref(v.R)
	}
	return Value{N: v.N}
}

// unsafeLoc is the location an Unsafe access names: a field's slot, or
// an array's element (or, in a byte array, its bytes).
type unsafeLoc struct {
	lock *sync.Mutex
	p    *Value  // a field
	arr  *Object // or an array
	i    int     // the element's index, or the byte's in a byte array
	k    byte    // the access's kind
}

func (l *unsafeLoc) get() Value {
	if l.p != nil {
		return unsafeNorm(l.k, *l.p)
	}
	switch a := l.arr.native.(type) {
	case []int8:
		if n := unsafeSize(l.k); n > 1 {
			b := make([]byte, n)
			for j := range b {
				b[j] = byte(a[l.i+j])
			}
			if n == 2 {
				return unsafeNorm(l.k, Value{N: uint64(binary.LittleEndian.Uint16(b))})
			} else if n == 4 {
				return unsafeNorm(l.k, Value{N: uint64(binary.LittleEndian.Uint32(b))})
			}
			return Value{N: binary.LittleEndian.Uint64(b)}
		}
		return unsafeNorm(l.k, Value{N: uint64(a[l.i])})
	case []uint16:
		return unsafeNorm(l.k, Value{N: uint64(a[l.i])})
	case []int16:
		return unsafeNorm(l.k, Value{N: uint64(uint16(a[l.i]))})
	case []int32:
		return Int(a[l.i])
	case []float32:
		return Float(a[l.i])
	case []int64:
		return Long(a[l.i])
	case []float64:
		return Double(a[l.i])
	case []*Object:
		return Ref(a[l.i])
	}
	return Value{}
}

func (l *unsafeLoc) set(v Value) {
	v = unsafeNorm(l.k, v)
	if l.p != nil {
		*l.p = v
		return
	}
	switch a := l.arr.native.(type) {
	case []int8:
		n := unsafeSize(l.k)
		b := make([]byte, 8)
		binary.LittleEndian.PutUint64(b, v.N)
		for j := 0; j < n; j++ {
			a[l.i+j] = int8(b[j])
		}
	case []uint16:
		a[l.i] = uint16(v.N)
	case []int16:
		a[l.i] = int16(v.N)
	case []int32:
		a[l.i] = v.I()
	case []float32:
		a[l.i] = v.F()
	case []int64:
		a[l.i] = v.J()
	case []float64:
		a[l.i] = v.D()
	case []*Object:
		a[l.i] = v.R
	}
}

func (t *Thread) unsafeBad(o *Object, off int64) *Object {
	return t.throwNew("java/lang/InternalError", "kc run: no Unsafe location at offset "+itoa(int(off))+" of "+o.class.JavaName())
}

// unsafeAt finds the location of an access of kind k at an offset of an
// object.
func (t *Thread) unsafeAt(o *Object, off int64, k byte) (unsafeLoc, *Object) {
	if o == nil {
		return unsafeLoc{}, t.npe("")
	}
	if o.class.IsArray() {
		scale, n := unsafeScale(o.class), unsafeSize(k)
		rel := off - unsafeArrayBase
		if rel < 0 || rel%int64(scale) != 0 {
			return unsafeLoc{}, t.unsafeBad(o, off)
		}
		i := int(rel / int64(scale))
		ln := arrayLen(o)
		if scale != n && !(scale == 1 && o.class.elemKind == 'B' && n > 1) || i < 0 || i+n/scale > ln || (k == 'L') != (o.class.elemKind == 'L' || o.class.elemKind == '[') {
			return unsafeLoc{}, t.unsafeBad(o, off)
		}
		return unsafeLoc{lock: atomicLock(o), arr: o, i: i, k: k}, nil
	}
	if off&unsafeStatic != 0 && o.class.Name == "java/lang/Class" {
		c := classOf(o)
		slot := int(off &^ unsafeStatic)
		if slot < 0 || slot >= len(c.statics) {
			return unsafeLoc{}, t.unsafeBad(o, off)
		}
		return unsafeLoc{lock: slotLock(&c.statics[slot]), p: &c.statics[slot], k: k}, nil
	}
	if off < 0 || off >= int64(len(o.fields)) {
		return unsafeLoc{}, t.unsafeBad(o, off)
	}
	return unsafeLoc{lock: atomicLock(o), p: &o.fields[off], k: k}, nil
}

// unsafeNative throws for the Unsafe methods kc run leaves out.
func unsafeNative(m *Method) Native {
	if m.Class.Name != "sun/misc/Unsafe" {
		return nil
	}
	return func(t *Thread, a []Value) (Value, *Object) {
		return void, t.throwNew("java/lang/UnsupportedOperationException", "kc run: Unsafe."+m.Name+" needs off-heap memory, which kc run doesn't have")
	}
}

func init() {
	const (
		u     = "sun/misc/Unsafe"
		obj   = "Ljava/lang/Object;"
		field = "Ljava/lang/reflect/Field;"
		cls   = "Ljava/lang/Class;"
	)
	patterns = append(patterns, unsafeNative)
	clinits[u] = func(t *Thread, c *Class) *Object {
		setStatic(c, "theUnsafe", Ref(t.vm.alloc(c)))
		for _, k := range []struct {
			name string
			kind byte
		}{{"BOOLEAN", 'Z'}, {"BYTE", 'B'}, {"SHORT", 'S'}, {"CHAR", 'C'}, {"INT", 'I'}, {"LONG", 'J'}, {"FLOAT", 'F'}, {"DOUBLE", 'D'}, {"OBJECT", 'L'}} {
			setStatic(c, "ARRAY_"+k.name+"_BASE_OFFSET", Int(unsafeArrayBase))
			setStatic(c, "ARRAY_"+k.name+"_INDEX_SCALE", Int(int32(unsafeSize(k.kind))))
		}
		setStatic(c, "ADDRESS_SIZE", Int(8))
		setStatic(c, "INVALID_FIELD_OFFSET", Int(-1))
		return nil
	}
	reg(u, "allocateInstance("+cls+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return Value{}, t.npe("")
		}
		c := classOf(a[1].R)
		if c.prim != 0 || c.IsArray() || c.Access&(cf.AccAbstract|cf.AccInterface) != 0 || c.Name == "java/lang/Class" {
			return Value{}, t.throwNew("java/lang/InstantiationException", strings.ReplaceAll(c.Name, "/", "."))
		}
		if exc := t.initClass(c); exc != nil {
			return Value{}, exc
		}
		return Ref(t.vm.alloc(c)), nil
	}))

	fieldOf := func(t *Thread, o *Object, static bool) (*Field, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		mb, ok := o.native.(*member)
		if !ok || mb.f == nil {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "not a field")
		}
		if mb.f.Static() != static {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "kc run: Unsafe offset of a field of the wrong kind")
		}
		return mb.f, nil
	}
	arrayClass := func(t *Thread, o *Object) (*Class, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		c := classOf(o)
		if !c.IsArray() {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "not an array class: "+c.JavaName())
		}
		return c, nil
	}
	reg(u,
		"objectFieldOffset("+field+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := fieldOf(t, a[1].R, false)
			if exc != nil {
				return void, exc
			}
			return Long(int64(f.slot)), nil
		}),
		"staticFieldOffset("+field+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := fieldOf(t, a[1].R, true)
			if exc != nil {
				return void, exc
			}
			return Long(unsafeStatic | int64(f.slot)), nil
		}),
		"staticFieldBase("+field+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := fieldOf(t, a[1].R, true)
			if exc != nil {
				return void, exc
			}
			return Ref(f.Class.Mirror()), nil
		}),
		"arrayBaseOffset("+cls+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := arrayClass(t, a[1].R); exc != nil {
				return void, exc
			}
			return Int(unsafeArrayBase), nil
		}),
		"arrayIndexScale("+cls+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := arrayClass(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			return Int(int32(unsafeScale(c))), nil
		}),
		"addressSize()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(8), nil }),
		"pageSize()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(4096), nil }),
		"throwException(Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, a[1].R
		}),
		"shouldBeInitialized("+cls+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Bool(classOf(a[1].R).state.Load() != stateInitialized), nil
		}),
		"ensureClassInitialized("+cls+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, t.initClass(classOf(a[1].R))
		}),
	)
	fence := nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil })
	reg(u, "fullFence()V", fence, "loadFence()V", fence, "storeFence()V", fence)

	// The accesses: for each kind, get and put, their volatile and
	// ordered forms, and the atomic updates.
	access := func(k byte, f func(t *Thread, l *unsafeLoc, a []Value) Value) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			l, exc := t.unsafeAt(a[1].R, a[2].J(), k)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			v := f(t, &l, a)
			l.lock.Unlock()
			return v, nil
		}
	}
	get := func(t *Thread, l *unsafeLoc, a []Value) Value { return l.get() }
	put := func(t *Thread, l *unsafeLoc, a []Value) Value { l.set(a[3]); return void }
	same := func(k byte, x, y Value) bool {
		if k == 'L' {
			return x.R == y.R
		}
		return x.N == unsafeNorm(k, y).N
	}
	for _, k := range []struct {
		name string
		kind byte
	}{{"Int", 'I'}, {"Long", 'J'}, {"Object", 'L'}, {"Boolean", 'Z'}, {"Byte", 'B'}, {"Short", 'S'}, {"Char", 'C'}, {"Float", 'F'}, {"Double", 'D'}} {
		d := string(k.kind)
		if k.kind == 'L' {
			d = obj
		}
		kind := k.kind
		reg(u,
			"get"+k.name+"("+obj+"J)"+d, access(kind, get),
			"put"+k.name+"("+obj+"J"+d+")V", access(kind, put),
			"get"+k.name+"Volatile("+obj+"J)"+d, access(kind, get),
			"put"+k.name+"Volatile("+obj+"J"+d+")V", access(kind, put),
		)
		if kind != 'I' && kind != 'J' && kind != 'L' {
			continue
		}
		reg(u,
			"putOrdered"+k.name+"("+obj+"J"+d+")V", access(kind, put),
			"compareAndSwap"+k.name+"("+obj+"J"+d+d+")Z", access(kind, func(t *Thread, l *unsafeLoc, a []Value) Value {
				if !same(kind, l.get(), a[3]) {
					return Bool(false)
				}
				l.set(a[4])
				return Bool(true)
			}),
			"getAndSet"+k.name+"("+obj+"J"+d+")"+d, access(kind, func(t *Thread, l *unsafeLoc, a []Value) Value {
				old := l.get()
				l.set(a[3])
				return old
			}),
		)
		if kind == 'L' {
			continue
		}
		reg(u, "getAndAdd"+k.name+"("+obj+"J"+d+")"+d, access(kind, func(t *Thread, l *unsafeLoc, a []Value) Value {
			old := l.get()
			l.set(Value{N: old.N + a[3].N})
			return old
		}))
	}
}
