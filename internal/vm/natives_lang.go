package vm

import (
	"fmt"
	"os"
	"strings"
	"time"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

var startTime = time.Now()

func init() {
	reg("java/lang/Object",
		"<init>()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getClass()Ljava/lang/Class;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(a[0].R.class.Mirror()), nil }),
		"hashCode()I", Native(func(t *Thread, a []Value) (Value, *Object) { return Int(a[0].R.IdentityHash()), nil }),
		"equals(Ljava/lang/Object;)Z", Native(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R == a[1].R), nil }),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.hashCode(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.str(a[0].R.class.JavaName() + "@" + fmt.Sprintf("%x", uint32(h))), nil
		}),
		"clone()Ljava/lang/Object;", Native(func(t *Thread, a []Value) (Value, *Object) {
			o := a[0].R
			if !o.class.IsArray() && !o.class.implements(t.vm.mustLoad("java/lang/Cloneable")) {
				return void, t.throwNew("java/lang/CloneNotSupportedException", o.class.JavaName())
			}
			return Ref(cloneObject(o)), nil
		}),
		"notify()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, t.notify(a[0].R, false) }),
		"notifyAll()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, t.notify(a[0].R, true) }),
		"wait()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, t.wait(a[0].R, 0) }),
		"wait(J)V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, t.wait(a[0].R, a[1].J()) }),
		"wait(JI)V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, t.wait(a[0].R, a[1].J()) }),
		"finalize()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	clinits["java/lang/System"] = func(t *Thread, c *Class) *Object {
		ps := t.vm.mustLoad("java/io/PrintStream")
		out := t.vm.alloc(ps)
		out.native = &printStream{w: t.vm.stdout, vm: t.vm}
		errs := t.vm.alloc(ps)
		errs.native = &printStream{w: t.vm.stderr, vm: t.vm, autoFlush: true}
		setStatic(c, "out", Ref(out))
		setStatic(c, "err", Ref(errs))
		if is, err := t.vm.Load("java/io/InputStream"); err == nil {
			in := t.vm.alloc(is)
			in.native = &inputStream{r: t.vm.stdin}
			setStatic(c, "in", Ref(in))
		}
		return nil
	}
	reg("java/lang/System",
		"currentTimeMillis()J", Native(func(t *Thread, a []Value) (Value, *Object) { return Long(time.Now().UnixMilli()), nil }),
		"nanoTime()J", Native(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(time.Since(startTime))), nil }),
		"arraycopy(Ljava/lang/Object;ILjava/lang/Object;II)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.arraycopy(a[0].R, int(a[1].I()), a[2].R, int(a[3].I()), int(a[4].I()))
		}),
		"identityHashCode(Ljava/lang/Object;)I", Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Int(0), nil
			}
			return Int(a[0].R.IdentityHash()), nil
		}),
		"exit(I)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.runHooks(t)
			t.vm.Exit(int(a[0].I()))
			return void, nil
		}),
		"gc()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"lineSeparator()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.Intern("\n")), nil }),
		"getProperty(Ljava/lang/String;)Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("key can't be null")
			}
			if v, ok := t.vm.prop(jstr(a[0])); ok {
				return t.str(v), nil
			}
			return void, nil
		}),
		"getProperty(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			if v, ok := t.vm.prop(jstr(a[0])); ok {
				return t.str(v), nil
			}
			return a[1], nil
		}),
		"setProperty(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			v := jstr(a[1])
			old, ok := t.vm.setProp(jstr(a[0]), &v)
			if ok {
				return t.str(old), nil
			}
			return void, nil
		}),
		"getenv(Ljava/lang/String;)Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			if v, ok := os.LookupEnv(jstr(a[0])); ok {
				return t.str(v), nil
			}
			return void, nil
		}),
		"setOut(Ljava/io/PrintStream;)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			setStatic(t.vm.mustLoad("java/lang/System"), "out", a[0])
			return void, nil
		}),
		"setErr(Ljava/io/PrintStream;)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			setStatic(t.vm.mustLoad("java/lang/System"), "err", a[0])
			return void, nil
		}),
	)

	reg("java/lang/Runtime",
		"getRuntime()Ljava/lang/Runtime;", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.mu.Lock()
			defer t.vm.mu.Unlock()
			if t.vm.runtime == nil {
				t.vm.runtime = &Object{class: t.vm.classes["java/lang/Runtime"]}
			}
			return Ref(t.vm.runtime), nil
		}),
		"availableProcessors()I", Native(func(t *Thread, a []Value) (Value, *Object) { return Int(4), nil }),
		"maxMemory()J", Native(func(t *Thread, a []Value) (Value, *Object) { return Long(4 << 30), nil }),
		"totalMemory()J", Native(func(t *Thread, a []Value) (Value, *Object) { return Long(256 << 20), nil }),
		"freeMemory()J", Native(func(t *Thread, a []Value) (Value, *Object) { return Long(128 << 20), nil }),
		"gc()V", Native(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"exit(I)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.runHooks(t)
			t.vm.Exit(int(a[1].I()))
			return void, nil
		}),
		"halt(I)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.Exit(int(a[1].I()))
			return void, nil
		}),
	)

	// Throwable and its subclasses.
	reg("java/lang/Throwable",
		"getMessage()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
		"getLocalizedMessage()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return t.InvokeVirtual(a[0].R, "getMessage", "()Ljava/lang/String;")
		}),
		"getCause()Ljava/lang/Throwable;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).cause), nil }),
		"initCause(Ljava/lang/Throwable;)Ljava/lang/Throwable;", Native(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			if th.causeSet {
				return void, t.throwNew("java/lang/IllegalStateException", "Can't overwrite cause")
			}
			if a[1].R == a[0].R {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Self-causation not permitted")
			}
			th.cause, th.causeSet = a[1].R, true
			return a[0], nil
		}),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.InvokeVirtual(a[0].R, "getLocalizedMessage", "()Ljava/lang/String;")
			if exc != nil {
				return void, exc
			}
			s := a[0].R.class.JavaName()
			if m.R != nil {
				s += ": " + GoString(m.R)
			}
			return t.str(s), nil
		}),
		"fillInStackTrace()Ljava/lang/Throwable;", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.fillInStackTrace(a[0].R)
			return a[0], nil
		}),
		"printStackTrace()V", Native(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			t.printStackTrace(a[0].R, &b)
			t.vm.writeErr(b.String())
			return void, nil
		}),
		"printStackTrace(Ljava/io/PrintStream;)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			t.printStackTrace(a[0].R, &b)
			return t.InvokeVirtual(a[1].R, "print", "(Ljava/lang/String;)V", t.str(b.String()))
		}),
		"getStackTrace()[Ljava/lang/StackTraceElement;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return t.stackTraceArray(a[0].R)
		}),
		"setStackTrace([Ljava/lang/StackTraceElement;)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			if a[1].R == nil {
				return void, t.npe("")
			}
			th.stackTrace = cloneObject(a[1].R)
			return void, nil
		}),
		"addSuppressed(Ljava/lang/Throwable;)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Self-suppression not permitted")
			}
			if a[1].R == nil {
				return void, t.npe("Cannot suppress a null exception.")
			}
			th := throwableOf(a[0].R)
			th.suppressed = append(th.suppressed, a[1].R)
			return void, nil
		}),
		"getSuppressed()[Ljava/lang/Throwable;", Native(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			return Ref(t.vm.NewObjectArray("java/lang/Throwable", append([]*Object{}, th.suppressed...))), nil
		}),
	)
	patterns = append(patterns, throwableCtor)

	reg("java/lang/StackTraceElement",
		"<init>(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;I)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &stackElem{class: jstr(a[1]), method: jstr(a[2]), file: a[3].R, line: a[4].I()}
			return void, nil
		}),
		"getClassName()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return t.str(a[0].R.native.(*stackElem).class), nil }),
		"getMethodName()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return t.str(a[0].R.native.(*stackElem).method), nil }),
		"getFileName()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(a[0].R.native.(*stackElem).file), nil }),
		"getLineNumber()I", Native(func(t *Thread, a []Value) (Value, *Object) { return Int(a[0].R.native.(*stackElem).line), nil }),
		"isNativeMethod()Z", Native(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R.native.(*stackElem).line == -2), nil }),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) {
			e := a[0].R.native.(*stackElem)
			loc := "Unknown Source"
			switch {
			case e.line == -2:
				loc = "Native Method"
			case e.file != nil && e.line >= 0:
				loc = fmt.Sprintf("%s:%d", GoString(e.file), e.line)
			case e.file != nil:
				loc = GoString(e.file)
			}
			return t.str(e.class + "." + e.method + "(" + loc + ")"), nil
		}),
		"hashCode()I", Native(func(t *Thread, a []Value) (Value, *Object) {
			e := a[0].R.native.(*stackElem)
			return Int(stringHash(toUTF16(e.class))*31 + stringHash(toUTF16(e.method)) + e.line), nil
		}),
		"equals(Ljava/lang/Object;)Z", Native(func(t *Thread, a []Value) (Value, *Object) {
			e, ok := a[0].R.native.(*stackElem)
			o, ok2 := a[1].R.native.(*stackElem)
			return Bool(ok && ok2 && e.class == o.class && e.method == o.method && e.line == o.line && GoString(e.file) == GoString(o.file)), nil
		}),
	)

	// Enum.
	reg("java/lang/Enum",
		"<init>(Ljava/lang/String;I)V", Native(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &enumState{name: a[1].R, ordinal: a[2].I()}
			return void, nil
		}),
		"name()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(enumOf(a[0].R).name), nil }),
		"toString()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(enumOf(a[0].R).name), nil }),
		"ordinal()I", Native(func(t *Thread, a []Value) (Value, *Object) { return Int(enumOf(a[0].R).ordinal), nil }),
		"hashCode()I", Native(func(t *Thread, a []Value) (Value, *Object) { return Int(a[0].R.IdentityHash()), nil }),
		"equals(Ljava/lang/Object;)Z", Native(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R == a[1].R), nil }),
		"compareTo(Ljava/lang/Enum;)I", Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(enumOf(a[0].R).ordinal - enumOf(a[1].R).ordinal), nil
		}),
		"getDeclaringClass()Ljava/lang/Class;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(enumClass(a[0].R.class).Mirror()), nil
		}),
		"valueOf(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/Enum;", Native(func(t *Thread, a []Value) (Value, *Object) {
			c := classOf(a[0].R)
			consts, exc := t.enumConstants(c)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("Name is null")
			}
			name := jstr(a[1])
			for _, e := range consts {
				if GoString(enumOf(e).name) == name {
					return Ref(e), nil
				}
			}
			return void, t.throwNew("java/lang/IllegalArgumentException", "No enum constant "+strings.ReplaceAll(c.JavaName(), "$", ".")+"."+name)
		}),
		"clone()Ljava/lang/Object;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/CloneNotSupportedException", "")
		}),
	)
}

func setStatic(c *Class, name string, v Value) {
	if f := c.Field(name); f != nil && f.Static() {
		f.Class.statics[f.slot] = v
	}
}

// GetStatic reads a static field.
func (c *Class) GetStatic(name string) Value {
	if f := c.Field(name); f != nil && f.Static() {
		return f.Class.statics[f.slot]
	}
	return Value{}
}

type stackElem struct {
	class, method string
	file          *Object
	line          int32
}

type enumState struct {
	name    *Object
	ordinal int32
}

func enumOf(o *Object) *enumState {
	if e, ok := o.native.(*enumState); ok {
		return e
	}
	return &enumState{}
}

// enumClass returns an enum constant's enum class: its class, or the
// class its body's class extends.
func enumClass(c *Class) *Class {
	if c.Super != nil && c.Super.Name != "java/lang/Enum" && c.Super.Access&cf.AccEnum != 0 {
		return c.Super
	}
	return c
}

// enumConstants returns an enum class's constants, by its values().
func (t *Thread) enumConstants(c *Class) ([]*Object, *Object) {
	if c == nil || c.Access&cf.AccEnum == 0 {
		return nil, t.throwNew("java/lang/IllegalArgumentException", c.JavaName()+" is not an enum class")
	}
	m := c.methods["values()[L"+c.Name+";"]
	if m == nil {
		return nil, t.throwNew("java/lang/IllegalArgumentException", c.JavaName()+" is not an enum class")
	}
	v, exc := t.Invoke(m)
	if exc != nil {
		return nil, exc
	}
	return v.R.native.([]*Object), nil
}

// throwableCtor is the constructors of the runtime library's exceptions.
func throwableCtor(m *Method) Native {
	if m.Name != "<init>" || !m.Class.isSubclassOfName("java/lang/Throwable") {
		return nil
	}
	ps := paramTypes(m.Desc)
	class := m.Class.Name
	return func(t *Thread, a []Value) (Value, *Object) {
		o := a[0].R
		th := throwableOf(o)
		switch {
		case len(ps) == 0:
		case ps[0] == "Ljava/lang/String;":
			th.message = a[1].R
			if len(ps) >= 2 && ps[1] == "Ljava/lang/Throwable;" {
				th.cause, th.causeSet = a[2].R, true
			}
		case ps[0] == "Ljava/lang/Throwable;":
			th.cause, th.causeSet = a[1].R, true
			if class == "java/lang/reflect/InvocationTargetException" {
				// Its message is its own, not its target's.
				if len(ps) >= 2 {
					th.message = a[2].R
				}
			} else if a[1].R != nil {
				s, exc := t.toStringObj(a[1].R)
				if exc != nil {
					return void, exc
				}
				th.message = s
			}
		case ps[0] == "Ljava/lang/Exception;" && class == "java/security/PrivilegedActionException":
			th.cause, th.causeSet = a[1].R, true // super(null, exception)
		case ps[0] == "I" && class == "java/lang/ArrayIndexOutOfBoundsException":
			th.message = t.vm.NewString(fmt.Sprintf("Array index out of range: %d", a[1].I()))
		case ps[0] == "I" && class == "java/lang/StringIndexOutOfBoundsException":
			th.message = t.vm.NewString(fmt.Sprintf("String index out of range: %d", a[1].I()))
		case ps[0] == "I":
			th.message = t.vm.NewString(fmt.Sprintf("Index out of range: %d", a[1].I()))
		case ps[0] == "J":
			th.message = t.vm.NewString(fmt.Sprintf("Index out of range: %d", a[1].J()))
		case ps[0] == "Ljava/lang/Object;":
			// AssertionError(Object): its string, and its cause if it
			// is a Throwable.
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			th.message = s
			if a[1].R != nil && a[1].R.class.isSubclassOfName("java/lang/Throwable") {
				th.cause, th.causeSet = a[1].R, true
			}
		case len(ps) == 1:
			// AssertionError(boolean) and such: the value's string.
			th.message = t.vm.NewString(primString(a[1], ps[0][0]))
		}
		if m := o.class.findVirtual("fillInStackTrace()Ljava/lang/Throwable;"); m != nil && m.Access&cf.AccNative == 0 {
			// A subclass overrides it, often to skip the trace.
			_, exc := t.Invoke(m, Ref(o))
			return void, exc
		}
		t.fillInStackTrace(o)
		return void, nil
	}
}

// stackTraceArray returns an exception's stack trace as a new
// StackTraceElement[].
func (t *Thread) stackTraceArray(o *Object) (Value, *Object) {
	th := throwableOf(o)
	if th.stackTrace != nil {
		return Ref(cloneObject(th.stackTrace)), nil
	}
	return t.traceArray(th.trace), nil
}

// currentTrace is the thread's stack, innermost frame first.
func (t *Thread) currentTrace() []traceElem {
	var trace []traceElem
	for i := len(t.frames) - 1; i >= 0; i-- {
		fr := t.frames[i]
		line := -2
		if fr.m.native == nil {
			line = fr.m.line(fr.pc)
		}
		trace = append(trace, traceElem{fr.m, fr.pc, line})
	}
	return trace
}

// traceArray returns a trace as a new StackTraceElement[].
func (t *Thread) traceArray(trace []traceElem) Value {
	sec := t.vm.mustLoad("java/lang/StackTraceElement")
	elems := make([]*Object, len(trace))
	for i, e := range trace {
		var file *Object
		if e.m.Class.sourceFile != "" {
			file = t.vm.NewString(e.m.Class.sourceFile)
		}
		elems[i] = &Object{class: sec, native: &stackElem{class: e.className(), method: e.m.Name, file: file, line: int32(e.line)}}
	}
	return Ref(t.vm.NewObjectArray("java/lang/StackTraceElement", elems))
}

// cloneObject returns a shallow copy of an object or array.
func cloneObject(o *Object) *Object {
	c := &Object{class: o.class}
	if o.fields != nil {
		c = newObject(o.class, len(o.fields))
		copy(c.fields, o.fields)
	}
	switch a := o.native.(type) {
	case []*Object:
		c.native = append([]*Object(nil), a...)
	case []int32:
		c.native = append([]int32(nil), a...)
	case []int64:
		c.native = append([]int64(nil), a...)
	case []int8:
		c.native = append([]int8(nil), a...)
	case []uint16:
		c.native = append([]uint16(nil), a...)
	case []int16:
		c.native = append([]int16(nil), a...)
	case []float32:
		c.native = append([]float32(nil), a...)
	case []float64:
		c.native = append([]float64(nil), a...)
	case cloner:
		c.native = a.clone()
	default:
		c.native = o.native
	}
	return c
}

// cloner is a native payload Object.clone copies.
type cloner interface{ clone() any }

// arraycopy is System.arraycopy.
func (t *Thread) arraycopy(src *Object, sp int, dst *Object, dp, n int) *Object {
	if src == nil || dst == nil {
		return t.npe("")
	}
	if !src.class.IsArray() {
		return t.throwNew("java/lang/ArrayStoreException", "arraycopy: source type "+src.class.JavaName()+" is not an array")
	}
	if !dst.class.IsArray() {
		return t.throwNew("java/lang/ArrayStoreException", "arraycopy: destination type "+dst.class.JavaName()+" is not an array")
	}
	sl, dl := src.ArrayLength(), dst.ArrayLength()
	if n < 0 || sp < 0 || dp < 0 || sp+n > sl || dp+n > dl {
		switch {
		case sp < 0:
			return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("arraycopy: source index %d out of bounds for %s[%d]", sp, elemName(src), sl))
		case dp < 0:
			return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("arraycopy: destination index %d out of bounds for %s[%d]", dp, elemName(dst), dl))
		case n < 0:
			return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("arraycopy: length %d is negative", n))
		case sp+n > sl:
			return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("arraycopy: last source index %d out of bounds for %s[%d]", sp+n, elemName(src), sl))
		}
		return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("arraycopy: last destination index %d out of bounds for %s[%d]", dp+n, elemName(dst), dl))
	}
	switch s := src.native.(type) {
	case []*Object:
		d, ok := dst.native.([]*Object)
		if !ok {
			return t.throwNew("java/lang/ArrayStoreException", "arraycopy: type mismatch: can not copy object array[] into "+elemName(dst)+"[]")
		}
		if dst.class.Elem.Name != "java/lang/Object" && !src.class.Elem.SubclassOf(dst.class.Elem) {
			for i := range n {
				if e := s[sp+i]; e != nil && !e.class.SubclassOf(dst.class.Elem) {
					copy(d[dp:], s[sp:sp+i])
					return t.throwNew("java/lang/ArrayStoreException", "arraycopy: element type mismatch")
				}
			}
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []int32:
		d, ok := dst.native.([]int32)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []int64:
		d, ok := dst.native.([]int64)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []int8:
		d, ok := dst.native.([]int8)
		if !ok || src.class != dst.class {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []uint16:
		d, ok := dst.native.([]uint16)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []int16:
		d, ok := dst.native.([]int16)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []float32:
		d, ok := dst.native.([]float32)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	case []float64:
		d, ok := dst.native.([]float64)
		if !ok {
			return t.arrayMismatch(src, dst)
		}
		copy(d[dp:dp+n], s[sp:sp+n])
	}
	return nil
}

func (t *Thread) arrayMismatch(src, dst *Object) *Object {
	return t.throwNew("java/lang/ArrayStoreException", "arraycopy: type mismatch: can not copy "+elemName(src)+"[] into "+elemName(dst)+"[]")
}

func elemName(a *Object) string {
	if e := a.class.Elem; e.prim != 0 {
		return e.Name
	}
	return "object array"
}
