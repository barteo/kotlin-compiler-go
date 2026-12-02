package vm

import (
	"fmt"
	"strings"
	"sync/atomic"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// instr is a decoded instruction, as the interpreter runs it.
type instr struct {
	op  byte
	x   byte    // a superinstruction's second load's width
	a   int32   // a local, a branch target (an instruction index), an int constant, newarray's type, dimensions
	b   int32   // iinc's increment, a superinstruction's second local or constant
	c   int32   // a superinstruction's branch target
	sym *symbol // what a field, method, class or constant instruction refers to
}

// symbol is an instruction's symbolic reference and, once resolved, what
// it refers to.
type symbol struct {
	owner, name, desc string
	iface             bool
	class             string // new, anewarray, checkcast, instanceof, multianewarray, ldc of a class
	kind              cf.ConstKind
	value             Value // ldc of a primitive
	str               string
	handle            *cf.Handle
	bsm               *cf.Bootstrap
	keys              []int32 // switches
	targets           []int32
	res               atomic.Pointer[resolved]
}

// resolved is what a symbol refers to.
type resolved struct {
	class  *Class
	field  *Field
	method *Method
	value  Value // ldc of a string or class
	// inline cache of a virtual or interface call: the receiver classes
	// seen, and the methods they selected.
	ic atomic.Pointer[icache]
	// mega replaces ic at a site that has seen more classes than ic holds.
	mega atomic.Pointer[megaCache]
	// key is a virtual call's method's name and descriptor.
	key string
	// site is an invokedynamic call site's linkage.
	site *callSite
	// call is how an invoke selects method: callStatic, callDirect or
	// callVirtual.
	call byte
	// slot, wide and volatile are field's, for the field instructions.
	slot     int
	wide     bool
	volatile bool
}

// The kinds of call sites.
const (
	callStatic  = iota // invokestatic: the class may need initializing
	callDirect         // a constructor, private, final or super method
	callVirtual        // selected by the receiver's class, as is an abstract method
)

// icSize is how many receiver classes a call site's inline cache holds.
const icSize = 4

// icache is a call site's inline cache. It's replaced, never changed,
// since threads share it.
type icache struct {
	n       int
	classes [icSize]*Class
	methods [icSize]*Method
}

// lookupOrNil returns the method the cache holds for class c, or nil,
// as it does for a nil cache.
func (ic *icache) lookupOrNil(c *Class) *Method {
	if ic == nil {
		return nil
	}
	for i := range ic.n {
		if ic.classes[i] == c {
			return ic.methods[i]
		}
	}
	return nil
}

// megaSize is how many entries a megamorphic call site's cache has.
const megaSize = 256

// megaCache is the inline cache of a call site that sees many receiver
// classes, as a visitor's accept does: entries by the class's number,
// each replaced, never changed.
type megaCache [megaSize]atomic.Pointer[icEntry]

type icEntry struct {
	class  *Class
	method *Method
}

// lookupOrNil returns the method the cache holds for c, or nil, as it
// does for a nil cache.
func (mc *megaCache) lookupOrNil(c *Class) *Method {
	if mc == nil {
		return nil
	}
	if e := mc[c.number()%megaSize].Load(); e != nil && e.class == c {
		return e.method
	}
	return nil
}

func (mc *megaCache) store(c *Class, m *Method) {
	mc[c.number()%megaSize].Store(&icEntry{c, m})
}

// with returns a cache that also holds c's method m, or nil once the
// cache is full: a site that sees more classes looks each one up.
func (ic *icache) with(c *Class, m *Method) *icache {
	nc := &icache{}
	if ic != nil {
		if ic.n == icSize {
			return nil
		}
		*nc = *ic
	}
	nc.classes[nc.n], nc.methods[nc.n] = c, m
	nc.n++
	return nc
}

// handler is an exception table entry, by instruction index.
type handler struct {
	start, end, handler int
	catch               string
	class               atomic.Pointer[Class]
}

// prepare decodes a method's code, or finds its native.
func (m *Method) prepare() error {
	m.once.Do(func() {
		if m.native != nil {
			return
		}
		if m.Access&cf.AccNative != 0 {
			m.native = m.Class.vm.findNative(m)
			if m.native == nil {
				m.err = &errNoNative{m}
			}
			return
		}
		if m.Access&cf.AccAbstract != 0 {
			m.err = &errAbstract{m}
			return
		}
		raw, err := m.Class.reader.ReadMethod(m.Name, m.Desc)
		if err != nil {
			m.err = err
			return
		}
		m.err = m.decode(raw)
	})
	if m.err != nil {
		// Every call reports the error: none may run the method.
		return m.err
	}
	m.ready.Store(true)
	return nil
}

type errNoNative struct{ m *Method }

func (e *errNoNative) Error() string {
	m := e.m
	if _, ok := m.Class.vm.base[m.Class.Name]; ok || m.Class.isGo() {
		return "kc run has no native " + m.Class.Name + "." + m.Name + m.Desc
	}
	// HotSpot's message, for a program's native methods.
	ps := paramTypes(m.Desc)
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = javaTypeName(p)
	}
	ret := m.Desc[strings.IndexByte(m.Desc, ')')+1:]
	return "'" + javaTypeName(ret) + " " + m.Class.JavaName() + "." + m.Name + "(" + strings.Join(names, ", ") + ")'"
}

// javaTypeName is a descriptor's type as Java source names it.
func javaTypeName(d string) string {
	switch d[0] {
	case '[':
		return javaTypeName(d[1:]) + "[]"
	case 'L':
		return strings.ReplaceAll(d[1:len(d)-1], "/", ".")
	}
	return map[byte]string{'Z': "boolean", 'B': "byte", 'C': "char", 'S': "short", 'I': "int", 'J': "long", 'F': "float", 'D': "double", 'V': "void"}[d[0]]
}

type errAbstract struct{ m *Method }

func (e *errAbstract) Error() string { return e.m.Class.JavaName() + "." + e.m.Name + e.m.Desc }

func (m *Method) decode(raw *cf.Method) error {
	insns, err := raw.DecodeAll()
	if err != nil {
		return fmt.Errorf("%s: %w", m, err)
	}
	index := make(map[int]int32, len(insns)+1)
	for i, in := range insns {
		index[in.Off] = int32(i)
	}
	index[len(raw.Code)] = int32(len(insns))
	target := func(off int) int32 {
		i, ok := index[off]
		if !ok {
			panic(fmt.Sprintf("%s: branch to %d", m, off))
		}
		return i
	}
	m.maxLocals, m.maxStack = raw.MaxLocals, raw.MaxStack
	m.code = make([]instr, len(insns))
	for i := range insns {
		in := &insns[i]
		out := &m.code[i]
		out.op = in.Op
		switch op := in.Op; {
		case op == cf.BIPUSH || op == cf.SIPUSH:
			out.a = int32(in.Int)
		case op == cf.LDC:
			s := &symbol{kind: in.Const, str: in.Str, class: in.Class, handle: in.Handle}
			switch in.Const {
			case cf.ConstInt:
				s.value = Int(int32(in.Int))
			case cf.ConstLong:
				s.value = Long(in.Int)
			case cf.ConstFloat:
				s.value = Float(float32(in.Float))
			case cf.ConstDouble:
				s.value = Double(in.Float)
			}
			out.sym = s
		case op >= cf.ILOAD && op <= cf.ALOAD, op >= cf.ISTORE && op <= cf.ASTORE, op == cf.RET:
			out.a = int32(in.Local)
		case op == cf.IINC:
			out.a, out.b = int32(in.Local), int32(in.Int)
		case op >= cf.IFEQ && op <= cf.GOTO, op == cf.IFNULL || op == cf.IFNONNULL:
			out.a = target(in.Target)
		case op == cf.TABLESWITCH || op == cf.LOOKUPSWITCH:
			s := &symbol{keys: in.Keys}
			for _, t := range in.Targets {
				s.targets = append(s.targets, target(t))
			}
			out.a = target(in.Target)
			out.sym = s
		case op >= cf.GETSTATIC && op <= cf.INVOKEINTERFACE:
			out.sym = &symbol{owner: in.Owner, name: in.Name, desc: in.Desc, iface: in.Iface}
		case op == cf.INVOKEDYNAMIC:
			out.sym = &symbol{name: in.Name, desc: in.Desc, bsm: in.Bootstrap}
		case op == cf.NEW || op == cf.ANEWARRAY || op == cf.CHECKCAST || op == cf.INSTANCEOF:
			out.sym = &symbol{class: in.Class}
		case op == cf.MULTIANEWARRAY:
			out.sym = &symbol{class: in.Class}
			out.a = int32(in.Int)
		case op == cf.NEWARRAY:
			out.a = int32(in.Int)
		case op >= cf.ICONST_M1 && op <= cf.ICONST_5:
			out.a = int32(in.Int)
		}
	}
	m.findAccessor()
	m.fuse()
	for _, h := range raw.Handlers {
		m.handlers = append(m.handlers, handler{start: int(target(h.Start)), end: int(target(h.End)), handler: int(target(h.Handler)), catch: h.Catch})
	}
	for _, l := range raw.Lines {
		if i, ok := index[l[0]]; ok {
			m.lines = append(m.lines, [2]int{int(i), l[1]})
		}
	}
	return nil
}

// findAccessor sets m.field if m is an instance method that only returns
// a field of this, as aload_0; getfield; return, or only stores its one
// argument in a field of this, as aload_0; load_1; putfield; return.
func (m *Method) findAccessor() {
	if m.Access&(cf.AccStatic|cf.AccSynchronized) != 0 {
		return
	}
	c := m.code
	switch {
	case len(c) == 3 && c[0].op == cf.ALOAD && c[0].a == 0 && c[1].op == cf.GETFIELD && c[2].op >= cf.IRETURN && c[2].op <= cf.ARETURN:
		m.field, m.accessor = c[1].sym, 'g'
	case len(c) == 4 && c[0].op == cf.ALOAD && c[0].a == 0 && c[1].op >= cf.ILOAD && c[1].op <= cf.ALOAD && c[1].a == 1 &&
		c[2].op == cf.PUTFIELD && c[3].op == cf.RETURN && m.slots == 2+btoi(wide(c[2].sym.desc[0])):
		m.field, m.accessor = c[2].sym, 's'
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// line returns the source line of instruction pc, or -1.
func (m *Method) line(pc int) int {
	line := -1
	best := -1
	for _, l := range m.lines {
		if l[0] <= pc && l[0] > best {
			best, line = l[0], l[1]
		}
	}
	return line
}
