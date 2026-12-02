package vm

import (
	"fmt"
	"strings"
)

// throwable is the state of a java.lang.Throwable.
type throwable struct {
	message    *Object
	cause      *Object
	causeSet   bool // initCause or a constructor set cause
	trace      []traceElem
	stackTrace *Object // a StackTraceElement[] setStackTrace gave
	suppressed []*Object
	extra      any // a subclass's state, such as PatternSyntaxException's
	// missing names the JDK class or member that the runtime library
	// lacks, on a linkage error the VM threw for it.
	missing string
}

type traceElem struct {
	m    *Method
	pc   int
	line int
}

func throwableOf(o *Object) *throwable {
	if th, ok := o.native.(*throwable); ok {
		return th
	}
	th := &throwable{}
	o.native = th
	return th
}

// fillInStackTrace records the current stack in exception o, leaving
// out the frames of its construction.
func (t *Thread) fillInStackTrace(o *Object) {
	th := throwableOf(o)
	th.trace = th.trace[:0]
	frames := t.frames
	i := len(frames) - 1
	for ; i >= 0; i-- {
		m := frames[i].m
		if m.Name == "fillInStackTrace" || m.Name == "<init>" && o.class.SubclassOf(m.Class) {
			continue
		}
		break
	}
	for ; i >= 0; i-- {
		fr := frames[i]
		line := -1
		if fr.m.native == nil {
			line = fr.m.line(fr.pc)
		} else {
			line = -2
		}
		th.trace = append(th.trace, traceElem{fr.m, fr.pc, line})
	}
}

// throwNew returns a new exception of a class with a message, as the
// interpreter throws: one without a message if msg is "".
func (t *Thread) throwNew(class, msg string) *Object {
	var m *Object
	if msg != "" {
		m = t.vm.NewString(msg)
	}
	return t.newThrowable(class, m, nil)
}

// throwMessage makes an exception of a class with a message, without
// running a constructor, which might make a message of its own.
func (t *Thread) throwMessage(class, msg string) *Object {
	o := t.newThrowable(class, nil, nil)
	if o.class.Name == class {
		throwableOf(o).message = t.vm.NewString(msg)
	}
	return o
}

// newThrowable constructs an exception of a class with a message and a
// cause, either of which may be nil.
func (t *Thread) newThrowable(class string, msg, cause *Object) *Object {
	c, err := t.vm.Load(class)
	if err != nil {
		panic(fmt.Sprintf("kc run: the runtime has no %s", class))
	}
	if c.state.Load() != stateInitialized {
		if exc := t.initClass(c); exc != nil {
			return exc
		}
	}
	o := t.vm.alloc(c)
	var ctor *Method
	var args []Value
	switch {
	case cause != nil && msg == nil:
		if ctor = c.methods["<init>(Ljava/lang/Throwable;)V"]; ctor != nil {
			args = []Value{Ref(o), Ref(cause)}
		}
	case msg != nil:
		if ctor = c.methods["<init>(Ljava/lang/String;)V"]; ctor != nil {
			args = []Value{Ref(o), Ref(msg)}
		} else if ctor = c.methods["<init>(Ljava/lang/Object;)V"]; ctor != nil {
			args = []Value{Ref(o), Ref(msg)}
		}
	default:
		if ctor = c.methods["<init>()V"]; ctor != nil {
			args = []Value{Ref(o)}
		}
	}
	if ctor == nil {
		th := throwableOf(o)
		th.message = msg
		if cause != nil {
			th.cause, th.causeSet = cause, true
		}
		t.fillInStackTrace(o)
		return o
	}
	if _, exc := t.invoke(ctor, args); exc != nil {
		return exc
	}
	if cause != nil && msg != nil {
		th := throwableOf(o)
		th.cause, th.causeSet = cause, true
	}
	return o
}

// npe returns a NullPointerException.
func (t *Thread) npe(msg string) *Object {
	return t.throwNew("java/lang/NullPointerException", msg)
}

// aioobe returns the ArrayIndexOutOfBoundsException of index i of an
// array of length n.
func (t *Thread) aioobe(i int32, n int) *Object {
	return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", fmt.Sprintf("Index %d out of bounds for length %d", i, n))
}

// Throw returns a new exception of a class with a message, for natives.
func (t *Thread) Throw(class, msg string) *Object { return t.throwNew(class, msg) }

// uncaught prints an exception main didn't catch, as the JVM does.
func (vm *VM) uncaught(t *Thread, exc *Object) { vm.uncaughtIn(t, "main", exc) }

// uncaughtIn prints an exception a thread didn't catch.
func (vm *VM) uncaughtIn(t *Thread, name string, exc *Object) {
	vm.errMu.Lock()
	defer vm.errMu.Unlock()
	var b strings.Builder
	b.WriteString("Exception in thread \"" + name + "\" ")
	t.printStackTrace(exc, &b)
	seen := map[string]bool{}
	for e, n := exc, 0; e != nil && n < 100; e, n = t.causeOf(e), n+1 {
		if th, ok := e.native.(*throwable); ok && th.missing != "" && !seen[th.missing] {
			seen[th.missing] = true
			b.WriteString("kc run: " + th.missing + " is not in kc's runtime library yet (see docs/vm.md)\n")
		}
	}
	vm.writeErr(b.String())
}

// isJDK reports whether a class, by internal name, is the JDK's: one the
// runtime library stands in for.
func isJDK(name string) bool {
	name = strings.TrimLeft(name, "[")
	name = strings.TrimPrefix(name, "L")
	for _, p := range []string{"java/", "javax/", "jdk/", "sun/", "com/sun/", "org/w3c/", "org/xml/"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// missingAPI marks exc, a linkage error, as thrown for api, a JDK class
// or member the runtime library lacks, for the uncaught exception's
// report.
func missingAPI(exc *Object, api string) *Object {
	if exc != nil {
		throwableOf(exc).missing = api
	}
	return exc
}

type stringWriter interface{ WriteString(string) (int, error) }

// printStackTrace writes an exception's stack trace as
// Throwable.printStackTrace does.
func (t *Thread) printStackTrace(exc *Object, w stringWriter) {
	seen := map[*Object]bool{}
	var enclosing []string
	prefix := ""
	caption := ""
	for exc != nil && !seen[exc] {
		seen[exc] = true
		w.WriteString(prefix + caption + t.describe(exc) + "\n")
		trace := t.traceStrings(exc)
		// Frames in common with the enclosing trace are left out.
		common := 0
		for i, j := len(trace)-1, len(enclosing)-1; i >= 0 && j >= 0 && trace[i] == enclosing[j]; i, j = i-1, j-1 {
			common++
		}
		for _, s := range trace[:len(trace)-common] {
			w.WriteString(prefix + "\tat " + s + "\n")
		}
		if common > 0 {
			fmt.Fprintf(w.(interface {
				Write([]byte) (int, error)
			}), "%s\t... %d more\n", prefix, common)
		}
		for _, s := range throwableOf(exc).suppressed {
			w.WriteString(prefix + "\tSuppressed: " + t.describe(s) + "\n")
			for _, e := range t.traceStrings(s) {
				w.WriteString(prefix + "\t\tat " + e + "\n")
			}
		}
		enclosing = trace
		caption = "Caused by: "
		exc = t.causeOf(exc)
	}
}

// describe returns an exception's toString.
func (t *Thread) describe(exc *Object) string {
	v, e := t.InvokeVirtual(exc, "toString", "()Ljava/lang/String;")
	if e != nil {
		return exc.class.JavaName()
	}
	return GoString(v.R)
}

func (t *Thread) causeOf(exc *Object) *Object {
	v, e := t.InvokeVirtual(exc, "getCause", "()Ljava/lang/Throwable;")
	if e != nil {
		return nil
	}
	return v.R
}

// traceStrings returns the lines of an exception's stack trace, as
// StackTraceElement.toString writes them.
func (t *Thread) traceStrings(exc *Object) []string {
	th := throwableOf(exc)
	if th.stackTrace != nil {
		var out []string
		for _, e := range th.stackTrace.native.([]*Object) {
			v, x := t.InvokeVirtual(e, "toString", "()Ljava/lang/String;")
			if x == nil {
				out = append(out, GoString(v.R))
			}
		}
		return out
	}
	out := make([]string, len(th.trace))
	for i, e := range th.trace {
		out[i] = e.String()
	}
	return out
}

func (e traceElem) String() string {
	return e.className() + "." + e.m.Name + "(" + e.location() + ")"
}

func (e traceElem) className() string { return strings.ReplaceAll(e.m.Class.Name, "/", ".") }

func (e traceElem) location() string {
	switch {
	case e.line == -2:
		return "Native Method"
	case e.m.Class.sourceFile == "":
		return "Unknown Source"
	case e.line < 0:
		return e.m.Class.sourceFile
	}
	return fmt.Sprintf("%s:%d", e.m.Class.sourceFile, e.line)
}

// stackTrace returns an exception's stack trace as printStackTrace
// prints it.
func (t *Thread) stackTrace(exc *Object) string {
	var b strings.Builder
	t.printStackTrace(exc, &b)
	return b.String()
}
