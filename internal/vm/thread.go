package vm

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"unsafe"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// Thread is a Java thread: a goroutine running Java code.
type Thread struct {
	vm     *VM
	stack  []Value // the current chunk of the value stack
	sp     int
	chunks []chunk // earlier chunks, which deeper frames didn't fit in
	frames []*frame
	free   []*frame
	obj    *Object // the java.lang.Thread
	// interrupted is the thread's interrupt status; wake wakes it from
	// sleep, wait and join when another thread interrupts it.
	interrupted atomic.Bool
	wake        chan struct{}
	park        chan struct{}
}

type chunk struct {
	stack []Value
	sp    int
}

// frame is a method's activation, for stack traces.
type frame struct {
	m  *Method
	pc int
}

// maxDepth is how deep calls nest before StackOverflowError.
const maxDepth = 9000

func (vm *VM) newThread() *Thread {
	return &Thread{vm: vm, stack: make([]Value, 1<<14), park: make(chan struct{}, 1), wake: make(chan struct{}, 1)}
}

// alloc returns n slots of the value stack for a frame.
func (t *Thread) alloc(n int) []Value {
	if t.sp+n > len(t.stack) {
		t.chunks = append(t.chunks, chunk{t.stack, t.sp})
		t.stack = make([]Value, max(len(t.stack), n, 1<<14))
		t.sp = 0
	}
	f := t.stack[t.sp : t.sp+n : t.sp+n]
	t.sp += n
	return f
}

// release frees the n slots alloc returned last.
func (t *Thread) release(f []Value) {
	clear(f)
	t.sp -= len(f)
	if t.sp == 0 && len(t.chunks) > 0 {
		c := t.chunks[len(t.chunks)-1]
		t.chunks = t.chunks[:len(t.chunks)-1]
		t.stack, t.sp = c.stack, c.sp
	}
}

// invoke runs method m with arguments args (this first, for an instance
// method), which it doesn't keep, and returns its result or the
// exception it throws.
// KC_TRACE is a debugging aid: a comma-separated list of methods, as
// owner.name, whose calls kc run prints to stderr with their callers.
var (
	traceMethods = strings.Split(os.Getenv("KC_TRACE"), ",")
	traceOn      = os.Getenv("KC_TRACE") != ""
)

func (t *Thread) traceCall(m *Method, args []Value) {
	name := m.Class.Name + "." + m.Name
	for _, tm := range traceMethods {
		if tm != "" && name == tm {
			var b strings.Builder
			fmt.Fprintf(&b, "TRACE %s [%p] %s", name, t, m.Desc)
			for _, a := range args {
				if a.R != nil {
					fmt.Fprintf(&b, " %s@%x", a.R.class.Name, uint32(a.R.IdentityHash()))
				} else {
					fmt.Fprintf(&b, " %d", a.N)
				}
			}
			for i := len(t.frames) - 1; i >= 0 && i >= len(t.frames)-8; i-- {
				fmt.Fprintf(&b, "\n    %s.%s", t.frames[i].m.Class.Name, t.frames[i].m.Name)
			}
			fmt.Fprintln(os.Stderr, b.String())
		}
	}
}

func (t *Thread) invoke(m *Method, args []Value) (Value, *Object) {
	if traceOn {
		t.traceCall(m, args)
	}
	if !m.ready.Load() {
		// Another thread may be decoding m: read code and native only
		// after prepare's once, never before.
		if err := m.prepare(); err != nil {
			return Value{}, t.methodError(m, err)
		}
	}
	if m.native != nil {
		fr := t.push(m)
		v, exc := m.native(t, args)
		t.pop(fr)
		return v, exc
	}
	if len(t.frames) >= maxDepth {
		return Value{}, t.throwNew("java/lang/StackOverflowError", "")
	}
	if t.vm.halted.Load() {
		return Value{}, t.halt()
	}
	fr := t.push(m)
	n := m.maxLocals + m.maxStack + 1
	if base := t.argsAt(args); base >= 0 && base+n <= len(t.stack) {
		// The arguments are the caller's operand stack, on this chunk:
		// the callee's locals start there, as on a JVM, and its frame
		// takes the caller's free slots above them.
		sp := t.sp
		t.sp = base + n
		f := t.stack[base:t.sp:t.sp]
		var v Value
		var exc *Object
		if m.Access&cf.AccSynchronized == 0 {
			v, exc = t.run(m, f, fr)
		} else {
			v, exc = t.runSync(m, f, fr, args)
		}
		clear(f)
		t.sp = sp
		t.pop(fr)
		return v, exc
	}
	f := t.alloc(n)
	copy(f, args)
	v, exc := t.runSync(m, f, fr, args)
	t.release(f)
	t.pop(fr)
	return v, exc
}

// argsAt returns where args starts in the current chunk of the value
// stack, or -1 if it's elsewhere, as a native's arguments are.
func (t *Thread) argsAt(args []Value) int {
	if len(args) == 0 || len(t.stack) == 0 {
		return -1
	}
	off := uintptr(unsafe.Pointer(&args[0])) - uintptr(unsafe.Pointer(&t.stack[0]))
	if off >= uintptr(t.sp)*unsafe.Sizeof(Value{}) {
		return -1
	}
	return int(off / unsafe.Sizeof(Value{}))
}

// runSync runs m in frame f, holding its monitor if it's synchronized.
func (t *Thread) runSync(m *Method, f []Value, fr *frame, args []Value) (Value, *Object) {
	if m.Access&cf.AccSynchronized != 0 {
		lock := t.syncObject(m, args)
		lock.monitor().enter(t)
		defer lock.monitor().exit(t)
	}
	return t.run(m, f, fr)
}

func (t *Thread) syncObject(m *Method, args []Value) *Object {
	if m.Static() {
		return m.Class.Mirror()
	}
	return args[0].R
}

func (t *Thread) push(m *Method) *frame {
	var fr *frame
	if n := len(t.free); n > 0 {
		fr = t.free[n-1]
		t.free = t.free[:n-1]
	} else {
		fr = &frame{}
	}
	fr.m, fr.pc = m, 0
	t.frames = append(t.frames, fr)
	return fr
}

func (t *Thread) pop(fr *frame) {
	t.frames = t.frames[:len(t.frames)-1]
	t.free = append(t.free, fr)
}

// Invoke calls a method, as natives call Java code.
func (t *Thread) Invoke(m *Method, args ...Value) (Value, *Object) {
	if m.Static() && m.Class.state.Load() != stateInitialized {
		if exc := t.initClass(m.Class); exc != nil {
			return Value{}, exc
		}
	}
	// Spread longs and doubles over two slots, as the code expects.
	slots := make([]Value, 0, m.slots)
	ps := paramTypes(m.Desc)
	i := 0
	if !m.Static() {
		slots = append(slots, args[0])
		i = 1
	}
	for _, p := range ps {
		slots = append(slots, args[i])
		if wide(p[0]) {
			slots = append(slots, Value{})
		}
		i++
	}
	return t.invoke(m, slots)
}

// InvokeVirtual calls an instance method on obj by name and descriptor,
// selecting it by obj's class.
func (t *Thread) InvokeVirtual(obj *Object, name, desc string, args ...Value) (Value, *Object) {
	if obj == nil {
		return Value{}, t.npe("Cannot invoke \"" + name + "\" because value is null")
	}
	m := obj.class.findVirtual(name + desc)
	if m == nil {
		return Value{}, t.throwNew("java/lang/AbstractMethodError", obj.class.JavaName()+"."+name+desc)
	}
	return t.Invoke(m, append([]Value{Ref(obj)}, args...)...)
}

// InvokeStatic calls a static method by class, name and descriptor.
func (t *Thread) InvokeStatic(class, name, desc string, args ...Value) (Value, *Object) {
	c, exc := t.LoadClass(class)
	if exc != nil {
		return Value{}, exc
	}
	m := c.method(name + desc)
	if m == nil || !m.Static() {
		return Value{}, t.throwNew("java/lang/NoSuchMethodError", c.JavaName()+"."+name+desc)
	}
	return t.Invoke(m, args...)
}

// LoadClass loads a class, or returns NoClassDefFoundError.
func (t *Thread) LoadClass(name string) (*Class, *Object) {
	c, err := t.vm.Load(name)
	if err != nil {
		return nil, t.linkError(err)
	}
	return c, nil
}

// methodError turns an error preparing a method into an exception.
func (t *Thread) methodError(m *Method, err error) *Object {
	var nn *errNoNative
	var ab *errAbstract
	switch {
	case errors.As(err, &nn):
		t.vm.missing(nn.Error())
		exc := t.throwNew("java/lang/UnsatisfiedLinkError", nn.Error())
		if c := nn.m.Class; isJDK(c.Name) && t.vm.isBase(c) {
			return missingAPI(exc, c.JavaName()+"."+nn.m.Name+"("+javaParams(nn.m.Desc)+")")
		}
		return exc
	case errors.As(err, &ab):
		return t.throwNew("java/lang/AbstractMethodError", ab.Error())
	}
	return t.throwNew("java/lang/VerifyError", err.Error())
}

// linkError turns an error loading a class into an exception.
func (t *Thread) linkError(err error) *Object {
	var nc *errNoClass
	if errors.As(err, &nc) {
		t.vm.missing("class " + nc.name)
		exc := t.throwNew("java/lang/NoClassDefFoundError", nc.name)
		if isJDK(nc.name) {
			n := strings.TrimSuffix(strings.TrimPrefix(strings.TrimLeft(nc.name, "["), "L"), ";")
			return missingAPI(exc, strings.ReplaceAll(n, "/", "."))
		}
		return exc
	}
	return t.throwNew("java/lang/ClassFormatError", err.Error())
}

// initClass runs a class's static initialization, as the JVM does
// before its first use.
func (t *Thread) initClass(c *Class) *Object {
	c.initMu.Lock()
	for c.state.Load() == stateInitializing && c.initThread != t {
		c.initCond.Wait()
	}
	switch {
	case c.state.Load() == stateInitialized, c.state.Load() == stateInitializing:
		c.initMu.Unlock()
		return nil
	case c.state.Load() == stateError:
		orig, thread := c.initErr, c.initErrThread
		c.initMu.Unlock()
		return t.initError(c, orig, thread)
	}
	c.state.Store(stateInitializing)
	c.initThread = t
	c.initMu.Unlock()

	fail := func(exc *Object) *Object {
		c.initMu.Lock()
		c.state.Store(stateError)
		c.initErr = exc
		c.initErrThread = t.name()
		c.initCond.Broadcast()
		c.initMu.Unlock()
		return exc
	}
	if c.Super != nil && !c.IsInterface() && c.Super.state.Load() != stateInitialized {
		if exc := t.initClass(c.Super); exc != nil {
			return fail(exc)
		}
	}
	if hook := t.vm.clinits[c.Name]; hook != nil && t.vm.base[c.Name] != nil {
		if exc := hook(t, c); exc != nil {
			return fail(exc)
		}
	} else if t.vm.base[c.Name] != nil && isEnum(c) {
		t.initBaseEnum(c)
	}
	if m := c.methods["<clinit>()V"]; m != nil {
		if _, exc := t.invoke(m, nil); exc != nil {
			if !exc.class.SubclassOf(t.vm.mustLoad("java/lang/Error")) {
				exc = t.newThrowable("java/lang/ExceptionInInitializerError", nil, exc)
			}
			return fail(exc)
		}
	}
	c.initMu.Lock()
	c.state.Store(stateInitialized)
	c.initCond.Broadcast()
	c.initMu.Unlock()
	return nil
}

// initError returns the NoClassDefFoundError of a use of class c, whose
// initialization failed with exc in the thread named thread. As the
// JDK's, its cause is an ExceptionInInitializerError naming what the
// static initializer threw, with that exception's stack trace.
func (t *Thread) initError(c *Class, exc *Object, thread string) *Object {
	ncdfe := t.throwNew("java/lang/NoClassDefFoundError", "Could not initialize class "+c.JavaName())
	if exc == nil || ncdfe.class.Name != "java/lang/NoClassDefFoundError" {
		return ncdfe
	}
	th := throwableOf(exc)
	if exc.class.Name == "java/lang/ExceptionInInitializerError" && th.cause != nil {
		exc, th = th.cause, throwableOf(th.cause)
	}
	msg := "Exception " + exc.class.JavaName()
	if th.message != nil {
		msg += ": " + GoString(th.message)
	}
	msg += " [in thread \"" + thread + "\"]"
	eiie := t.throwMessage("java/lang/ExceptionInInitializerError", msg)
	if eiie.class.Name != "java/lang/ExceptionInInitializerError" {
		return eiie
	}
	e := throwableOf(eiie)
	e.trace = append([]traceElem(nil), th.trace...)
	e.stackTrace = th.stackTrace
	n := throwableOf(ncdfe)
	n.cause, n.causeSet = eiie, true
	return ncdfe
}

// name returns the thread's name.
func (t *Thread) name() string {
	if t.obj != nil {
		if ts, ok := t.obj.native.(*threadState); ok {
			return ts.name
		}
	}
	return "main"
}

// findHandler returns where the handler of exception exc thrown at
// instruction pc starts, or -1 if m has none.
func (t *Thread) findHandler(m *Method, pc int, exc *Object) int {
	for i := range m.handlers {
		h := &m.handlers[i]
		if pc < h.start || pc >= h.end {
			continue
		}
		if h.catch == "" {
			return h.handler
		}
		c := h.class.Load()
		if c == nil {
			var err error
			if c, err = t.vm.Load(h.catch); err != nil {
				continue
			}
			h.class.Store(c)
		}
		if exc.class.SubclassOf(c) {
			return h.handler
		}
	}
	return -1
}

// resolveClass resolves an instruction's class reference.
func (t *Thread) resolveClass(s *symbol) (*Class, *Object) {
	if r := s.res.Load(); r != nil {
		return r.class, nil
	}
	c, err := t.vm.Load(s.class)
	if err != nil {
		return nil, t.linkError(err)
	}
	s.res.Store(&resolved{class: c})
	return c, nil
}

func (t *Thread) resolveField(s *symbol, static bool) (*resolved, *Object) {
	if r := s.res.Load(); r != nil {
		return r, nil
	}
	c, err := t.vm.Load(s.owner)
	if err != nil {
		return nil, t.linkError(err)
	}
	f := c.field(s.name, s.desc)
	if f == nil || f.Static() != static {
		if f == nil {
			t.vm.missing("field " + s.owner + "." + s.name + ":" + s.desc)
		}
		if f == nil {
			exc := t.throwNew("java/lang/NoSuchFieldError", s.name)
			if isJDK(c.Name) && t.vm.isBase(c) {
				missingAPI(exc, c.JavaName()+"."+s.name)
			}
			return nil, exc
		}
		return nil, t.throwNew("java/lang/IncompatibleClassChangeError", "Expected static field "+c.JavaName()+"."+s.name)
	}
	r := &resolved{field: f, slot: f.slot, wide: wide(f.Desc[0]), volatile: f.Access&cf.AccVolatile != 0}
	s.res.Store(r)
	return r, nil
}

func (t *Thread) resolveMethod(s *symbol, op byte) (*resolved, *Object) {
	if r := s.res.Load(); r != nil {
		return r, nil
	}
	c, err := t.vm.Load(s.owner)
	if err != nil {
		return nil, t.linkError(err)
	}
	key := s.name + s.desc
	var m *Method
	if c.IsArray() {
		c = t.vm.mustLoad("java/lang/Object")
	}
	if s.owner == "java/lang/invoke/MethodHandle" && (s.name == "invokeExact" || s.name == "invoke") && op == cf.INVOKEVIRTUAL {
		// Signature polymorphic: the site's descriptor is the call's.
		pm, exc := t.polymorphicMethod(c, s.name, s.desc)
		if exc != nil {
			return nil, exc
		}
		r := &resolved{method: pm, call: callDirect}
		s.res.Store(r)
		return r, nil
	}
	m = c.method(key)
	if m == nil {
		t.vm.missing("method " + s.owner + "." + key)
		exc := t.throwNew("java/lang/NoSuchMethodError", "'"+javaSignature(s)+"'")
		if isJDK(c.Name) && t.vm.isBase(c) {
			missingAPI(exc, c.JavaName()+"."+s.name+"("+javaParams(s.desc)+")")
		}
		return nil, exc
	}
	if op == cf.INVOKESPECIAL && s.name != "<init>" && m.Access&cf.AccPrivate == 0 {
		// A super call: the method its class's superclass selects,
		// unless it names an interface's method.
		if !c.IsInterface() {
			if sel := c.findVirtual(key); sel != nil {
				m = sel
			}
		}
	}
	r := &resolved{method: m}
	switch {
	case op == cf.INVOKESTATIC:
		r.call = callStatic
	case op != cf.INVOKESPECIAL && m.Access&cf.AccPrivate == 0 && m.Access&cf.AccFinal == 0 || m.Access&cf.AccAbstract != 0:
		r.call = callVirtual
		r.key = m.Name + m.Desc
	default:
		r.call = callDirect
	}
	s.res.Store(r)
	return r, nil
}

// cacheTarget records in a virtual call site's caches that class c
// selects method m: in its inline cache while that has room, then in a
// megamorphic cache.
func (t *Thread) cacheTarget(r *resolved, ic *icache, c *Class, m *Method) {
	mc := r.mega.Load()
	if mc == nil {
		if nc := ic.with(c, m); nc != nil {
			r.ic.Store(nc)
			return
		}
		r.mega.CompareAndSwap(nil, new(megaCache))
		mc = r.mega.Load()
	}
	mc.store(c, m)
}

// ldc loads a string, class, method type or method handle constant.
func (t *Thread) ldc(s *symbol) (Value, *Object) {
	if r := s.res.Load(); r != nil {
		return r.value, nil
	}
	var v Value
	switch s.kind {
	case cf.ConstString:
		v = Ref(t.vm.Intern(s.str))
	case cf.ConstClass:
		c, err := t.vm.Load(s.class)
		if err != nil {
			return Value{}, t.linkError(err)
		}
		v = Ref(c.Mirror())
	default:
		return Value{}, t.throwNew("java/lang/InternalError", "kc run: unsupported constant")
	}
	s.res.Store(&resolved{value: v})
	return v, nil
}

// javaMethodName names a method as HotSpot's helpful NullPointerException
// messages do: Owner.name().
func javaMethodName(s *symbol) string {
	return strings.ReplaceAll(s.owner, "/", ".") + "." + s.name + "(" + javaParams(s.desc) + ")"
}

func javaParams(desc string) string {
	var ps []string
	for _, p := range paramTypes(desc) {
		ps = append(ps, javaType(p))
	}
	return strings.Join(ps, ", ")
}

func javaSignature(s *symbol) string {
	return javaType(returnType(s.desc)) + " " + strings.ReplaceAll(s.owner, "/", ".") + "." + s.name + "(" + javaParams(s.desc) + ")"
}

// javaType writes a descriptor as Java source writes the type.
func javaType(d string) string {
	dims := 0
	for d[dims] == '[' {
		dims++
	}
	var t string
	if d[dims] == 'L' {
		t = strings.ReplaceAll(d[dims+1:len(d)-1], "/", ".")
	} else {
		t = primNames[d[dims]]
	}
	return t + strings.Repeat("[]", dims)
}

// castMessage is HotSpot's message of a ClassCastException.
func castMessage(from, to *Class) string {
	where := func(c *Class) string {
		if c.vm.isBase(c) {
			return "module java.base of loader 'bootstrap'"
		}
		return "unnamed module of loader 'app'"
	}
	f, d := from.JavaName(), to.JavaName()
	wf, wd := where(from), where(to)
	if wf == wd {
		return "class " + f + " cannot be cast to class " + d + " (" + f + " and " + d + " are in " + wf + ")"
	}
	return "class " + f + " cannot be cast to class " + d + " (" + f + " is in " + wf + "; " + d + " is in " + wd + ")"
}
