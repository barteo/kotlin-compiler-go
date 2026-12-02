package vm

import (
	"strconv"
	"sync"
)

// FilterReader, FilterWriter, SequenceInputStream, the java.io
// exceptions that carry more than a message, ThreadGroup and
// PhantomReference.

// tgroup is a ThreadGroup's payload.
type tgroup struct {
	mu        sync.Mutex
	name      string
	parent    *Object
	maxPri    int32
	daemon    bool
	destroyed bool
	kids      []*Object // subgroups
}

func tgroupOf(o *Object) *tgroup {
	g, _ := o.native.(*tgroup)
	if g == nil {
		g = &tgroup{maxPri: 10}
		o.native = g
	}
	return g
}

// groups returns the ThreadGroups "system" and its child "main".
func (vm *VM) groups() (*Object, *Object) {
	vm.groupsOnce.Do(func() {
		c := vm.mustLoad("java/lang/ThreadGroup")
		vm.sysGroup = vm.alloc(c)
		vm.sysGroup.native = &tgroup{name: "system", maxPri: 10}
		vm.mainGroup = vm.alloc(c)
		vm.mainGroup.native = &tgroup{name: "main", parent: vm.sysGroup, maxPri: 10}
		sys := vm.sysGroup.native.(*tgroup)
		sys.kids = append(sys.kids, vm.mainGroup)
	})
	return vm.sysGroup, vm.mainGroup
}

// threadGroup is a thread's group: the one it was made in, or main's.
func (t *Thread) threadGroup(s *threadState) *Object {
	if s != nil && s.group != nil {
		return s.group
	}
	_, main := t.vm.groups()
	return main
}

// inGroup reports whether group g is h or one of h's descendants.
func inGroup(g, h *Object) bool {
	for ; g != nil; g = tgroupOf(g).parent {
		if g == h {
			return true
		}
	}
	return false
}

// liveThreads returns the started threads that haven't ended, the main
// thread first, in g or (if recurse) its subgroups.
func (t *Thread) liveThreads(g *Object, recurse bool) []*Object {
	var out []*Object
	consider := func(o *Object) {
		s, _ := o.native.(*threadState)
		tg := t.threadGroup(s)
		if tg == g || recurse && inGroup(tg, g) {
			out = append(out, o)
		}
	}
	if main := t.vm.mainThread(); main != nil {
		consider(main)
	}
	t.vm.live.Range(func(k, _ any) bool {
		consider(k.(*Object))
		return true
	})
	return out
}

// mainThread returns the main thread's object.
func (vm *VM) mainThread() *Object {
	return vm.mainObj
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		tg   = "java/lang/ThreadGroup"
		tgD  = "Ljava/lang/ThreadGroup;"
		thD  = "Ljava/lang/Thread;"
		str  = "Ljava/lang/String;"
		obj  = "Ljava/lang/Object;"
		rdr  = "Ljava/io/Reader;"
		wtr  = "Ljava/io/Writer;"
		isD  = "Ljava/io/InputStream;"
		osD  = "Ljava/io/OutputStream;"
		uehD = "(Ljava/lang/Thread;Ljava/lang/Throwable;)V"
	)

	// Filters: the field in or out, which the natives delegate to.
	filter := func(name, field, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].R.class.field(field, "")
			var d *Object
			if f != nil {
				d = a[0].R.fields[f.slot].R
			}
			if d == nil {
				return void, t.npe("")
			}
			return t.vcall(d, name, desc, a[1:]...)
		})
	}
	setField := func(field string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if f := a[0].R.class.field(field, ""); f != nil {
				a[0].R.fields[f.slot] = a[1]
			}
			if f := a[0].R.class.field("lock", ""); f != nil {
				a[0].R.fields[f.slot] = a[1]
			}
			return void, nil
		})
	}
	reg("java/io/FilterReader",
		"<init>("+rdr+")V", setField("in"),
		"read()I", filter("read", "in", "()I"),
		"read([CII)I", filter("read", "in", "([CII)I"),
		"skip(J)J", filter("skip", "in", "(J)J"),
		"ready()Z", filter("ready", "in", "()Z"),
		"markSupported()Z", filter("markSupported", "in", "()Z"),
		"mark(I)V", filter("mark", "in", "(I)V"),
		"reset()V", filter("reset", "in", "()V"),
		"close()V", filter("close", "in", "()V"),
	)
	reg("java/io/FilterWriter",
		"<init>("+wtr+")V", setField("out"),
		"write(I)V", filter("write", "out", "(I)V"),
		"write([CII)V", filter("write", "out", "([CII)V"),
		"write("+str+"II)V", filter("write", "out", "("+str+"II)V"),
		"flush()V", filter("flush", "out", "()V"),
		"close()V", filter("close", "out", "()V"),
	)

	// SequenceInputStream.
	type seqIn struct {
		in   *Object // the current stream, or nil at the end
		e    *Object // the Enumeration of the rest, or nil
		rest []*Object
	}
	seq := func(o *Object) *seqIn {
		s, _ := o.native.(*seqIn)
		if s == nil {
			s = &seqIn{}
			o.native = s
		}
		return s
	}
	// next closes the current stream and moves to the next one.
	next := func(t *Thread, s *seqIn) *Object {
		if s.in != nil {
			if _, exc := t.vcall(s.in, "close", "()V"); exc != nil {
				return exc
			}
		}
		s.in = nil
		if s.e == nil {
			if len(s.rest) > 0 {
				s.in, s.rest = s.rest[0], s.rest[1:]
			}
			return nil
		}
		more, exc := t.vcall(s.e, "hasMoreElements", "()Z")
		if exc != nil || !more.Z() {
			return exc
		}
		n, exc := t.vcall(s.e, "nextElement", "()"+obj)
		if exc != nil {
			return exc
		}
		if n.R == nil {
			return t.npe("")
		}
		s.in = n.R
		return nil
	}
	reg("java/io/SequenceInputStream",
		"<init>("+isD+isD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			a[0].R.native = &seqIn{in: a[1].R, rest: []*Object{a[2].R}}
			return void, nil
		}),
		"<init>(Ljava/util/Enumeration;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s := &seqIn{e: a[1].R}
			a[0].R.native = s
			return void, next(t, s)
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := seq(a[0].R)
			if s.in == nil {
				return Int(0), nil
			}
			return t.vcall(s.in, "available", "()I")
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := seq(a[0].R)
			for s.in != nil {
				c, exc := t.vcall(s.in, "read", "()I")
				if exc != nil || c.I() != -1 {
					return c, exc
				}
				if exc := next(t, s); exc != nil {
					return void, exc
				}
			}
			return Int(-1), nil
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := seq(a[0].R)
			if s.in == nil {
				return Int(-1), nil
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			off, n, l := a[2].I(), a[3].I(), int32(a[1].R.ArrayLength())
			if off < 0 || n < 0 || n > l-off {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(off)+", "+itoa(off)+" + "+itoa(n)+") out of bounds for length "+itoa(l))
			}
			if n == 0 {
				return Int(0), nil
			}
			for s.in != nil {
				r, exc := t.vcall(s.in, "read", "([BII)I", a[1], a[2], a[3])
				if exc != nil || r.I() > 0 {
					return r, exc
				}
				if exc := next(t, s); exc != nil {
					return void, exc
				}
			}
			return Int(-1), nil
		}),
		"transferTo("+osD+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("out")
			}
			s := seq(a[0].R)
			var total int64
			for s.in != nil {
				n, exc := t.vcall(s.in, "transferTo", "("+osD+")J", a[1])
				if exc != nil {
					return void, exc
				}
				total += n.J()
				if exc := next(t, s); exc != nil {
					return void, exc
				}
			}
			return Long(total), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := seq(a[0].R)
			var first *Object
			for s.in != nil {
				if exc := next(t, s); exc != nil {
					if first == nil {
						first = exc
					} else {
						throwableOf(first).suppressed = append(throwableOf(first).suppressed, exc)
					}
					if s.e == nil && s.in == nil && len(s.rest) > 0 {
						continue
					}
				}
			}
			return void, first
		}),
	)

	// InvalidClassException: its class name, which its message starts with.
	icx := func(name bool, cause bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			i := 1
			if name {
				if f := a[0].R.class.field("classname", ""); f != nil {
					a[0].R.fields[f.slot] = a[1]
				}
				i = 2
			}
			th.message = a[i].R
			if cause {
				th.cause, th.causeSet = a[i+1].R, true
			}
			return void, nil
		})
	}
	reg("java/io/InvalidClassException",
		"<init>("+str+")V", icx(false, false),
		"<init>("+str+str+")V", icx(true, false),
		"<init>("+str+"Ljava/lang/Throwable;)V", icx(false, true),
		"<init>("+str+str+"Ljava/lang/Throwable;)V", icx(true, true),
		"getMessage()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			msg := throwableOf(a[0].R).message
			f := a[0].R.class.field("classname", "")
			if f == nil || a[0].R.fields[f.slot].R == nil {
				return Ref(msg), nil
			}
			m := "null"
			if msg != nil {
				m = GoString(msg)
			}
			return t.str(GoString(a[0].R.fields[f.slot].R) + "; " + m), nil
		}),
	)

	// PhantomReference: get is always null.
	reg("java/lang/ref/PhantomReference",
		"<init>("+obj+"Ljava/lang/ref/ReferenceQueue;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &reference{v: a[1].R}
			return void, nil
		}),
		"get()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// ThreadGroup.
	g := func(a []Value) *tgroup { return tgroupOf(a[0].R) }
	newGroup := func(t *Thread, o, parent, name *Object) *Object {
		if parent == nil {
			return t.npe("")
		}
		p := tgroupOf(parent)
		p.mu.Lock()
		defer p.mu.Unlock()
		n := ""
		if name != nil {
			n = GoString(name)
		}
		o.native = &tgroup{name: n, parent: parent, maxPri: p.maxPri, daemon: p.daemon}
		p.kids = append(p.kids, o)
		return nil
	}
	curGroup := func(t *Thread) *Object {
		s, _ := t.obj.native.(*threadState)
		return t.threadGroup(s)
	}
	var subgroups func(o *Object, recurse bool) []*Object
	subgroups = func(o *Object, recurse bool) []*Object {
		gr := tgroupOf(o)
		gr.mu.Lock()
		kids := append([]*Object(nil), gr.kids...)
		gr.mu.Unlock()
		var out []*Object
		for _, k := range kids {
			out = append(out, k)
			if recurse {
				out = append(out, subgroups(k, true)...)
			}
		}
		return out
	}
	enumerate := func(t *Thread, list []*Object, arr *Object) (Value, *Object) {
		if arr == nil {
			return void, t.npe("")
		}
		dst := arr.native.([]*Object)
		n := copy(dst, list)
		return Int(int32(n)), nil
	}
	noop := nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil })
	unsupported := nat(func(t *Thread, a []Value) (Value, *Object) {
		return void, t.throwNew("java/lang/UnsupportedOperationException", "")
	})
	reg(tg,
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newGroup(t, a[0].R, curGroup(t), a[1].R)
		}),
		"<init>("+tgD+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newGroup(t, a[0].R, a[1].R, a[2].R)
		}),
		"getName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(g(a).name), nil }),
		"getParent()"+tgD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(g(a).parent), nil }),
		"getMaxPriority()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(g(a).maxPri), nil }),
		"setMaxPriority(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[1].I()
			if p < 1 || p > 10 {
				return void, nil
			}
			if par := g(a).parent; par != nil && p > tgroupOf(par).maxPri {
				p = tgroupOf(par).maxPri
			}
			g(a).maxPri = p
			for _, k := range subgroups(a[0].R, true) {
				if tgroupOf(k).maxPri > p {
					tgroupOf(k).maxPri = p
				}
			}
			return void, nil
		}),
		"isDaemon()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(g(a).daemon), nil }),
		"setDaemon(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { g(a).daemon = a[1].Z(); return void, nil }),
		"isDestroyed()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"destroy()V", noop,
		"checkAccess()V", noop,
		"parentOf("+tgD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(inGroup(a[1].R, a[0].R)), nil }),
		"activeCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(len(t.liveThreads(a[0].R, true)))), nil
		}),
		"activeGroupCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(len(subgroups(a[0].R, true)))), nil
		}),
		"enumerate([Ljava/lang/Thread;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumerate(t, t.liveThreads(a[0].R, true), a[1].R)
		}),
		"enumerate([Ljava/lang/Thread;Z)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumerate(t, t.liveThreads(a[0].R, a[2].Z()), a[1].R)
		}),
		"enumerate([Ljava/lang/ThreadGroup;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumerate(t, subgroups(a[0].R, true), a[1].R)
		}),
		"enumerate([Ljava/lang/ThreadGroup;Z)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumerate(t, subgroups(a[0].R, a[2].Z()), a[1].R)
		}),
		"interrupt()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			for _, th := range t.liveThreads(a[0].R, true) {
				if _, exc := t.vcall(th, "interrupt", "()V"); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"stop()V", unsupported,
		"suspend()V", unsupported,
		"resume()V", unsupported,
		"list()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			var b []byte
			var walk func(o *Object, indent int)
			walk = func(o *Object, indent int) {
				pad := func() {
					for i := 0; i < indent; i++ {
						b = append(b, ' ')
					}
				}
				gr := tgroupOf(o)
				pad()
				b = append(b, "java.lang.ThreadGroup[name="+gr.name+",maxpri="+strconv.Itoa(int(gr.maxPri))+"]\n"...)
				indent += 4
				for _, th := range t.liveThreads(o, false) {
					s, exc := t.toStringObj(th)
					if exc == nil {
						pad()
						b = append(b, GoString(s)+"\n"...)
					}
				}
				for _, k := range subgroups(o, false) {
					walk(k, indent)
				}
			}
			walk(a[0].R, 0)
			t.vm.flushOut()
			out, exc := t.getStatic(t.vm.mustLoad("java/lang/System"), "out")
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(out.R, "print", "("+str+")V", t.str(string(b)))
			return void, exc
		}),
		"uncaughtException("+thD+"Ljava/lang/Throwable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := g(a).parent; p != nil {
				return t.vcall(p, "uncaughtException", uehD, a[1], a[2])
			}
			t.vm.mu.Lock()
			d := t.vm.defaultUEH
			t.vm.mu.Unlock()
			if d != nil {
				return t.vcall(d, "uncaughtException", uehD, a[1], a[2])
			}
			if a[2].R != nil && a[2].R.class.isSubclassOfName("java/lang/ThreadDeath") {
				return void, nil
			}
			name := "?"
			if s, ok := a[1].R.native.(*threadState); ok {
				name = s.name
			}
			t.vm.uncaughtIn(t, name, a[2].R)
			return void, nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("java.lang.ThreadGroup[name=" + g(a).name + ",maxpri=" + strconv.Itoa(int(g(a).maxPri)) + "]"), nil
		}),
	)

	reg("java/lang/SecurityManager",
		"checkAccess("+tgD+")V", noop,
		"getThreadGroup()"+tgD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(curGroup(t)), nil }),
	)

	// Thread's ThreadGroup members.
	withGroup := func(base string, nargs int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			init := natives["java/lang/Thread."+base]
			args := append([]Value{a[0]}, a[2:2+nargs]...)
			if _, exc := init(t, args); exc != nil {
				return void, exc
			}
			grp := a[1].R
			if grp == nil {
				grp = curGroup(t)
			}
			if s, ok := a[0].R.native.(*threadState); ok {
				s.group = grp
				if gp := tgroupOf(grp); s.priority > gp.maxPri {
					s.priority = gp.maxPri
				}
			}
			return void, nil
		})
	}
	reg("java/lang/Thread",
		"<init>("+tgD+"Ljava/lang/Runnable;)V", withGroup("<init>(Ljava/lang/Runnable;)V", 1),
		"<init>("+tgD+str+")V", withGroup("<init>("+str+")V", 1),
		"<init>("+tgD+"Ljava/lang/Runnable;"+str+")V", withGroup("<init>(Ljava/lang/Runnable;"+str+")V", 2),
		"<init>("+tgD+"Ljava/lang/Runnable;"+str+"J)V", withGroup("<init>(Ljava/lang/Runnable;"+str+")V", 2),
		"<init>("+tgD+"Ljava/lang/Runnable;"+str+"JZ)V", withGroup("<init>(Ljava/lang/Runnable;"+str+")V", 2),
		"getThreadGroup()"+tgD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _ := a[0].R.native.(*threadState)
			if s != nil && s.started && !s.main {
				select {
				case <-s.done:
					return void, nil
				default:
				}
			}
			return Ref(t.threadGroup(s)), nil
		}),
		"enumerate([Ljava/lang/Thread;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return enumerate(t, t.liveThreads(curGroup(t), true), a[0].R)
		}),
		"countStackFrames()I", unsupported,
		"stop()V", unsupported,
		"suspend()V", unsupported,
		"resume()V", unsupported,
		"clone()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/CloneNotSupportedException", "")
		}),
		"startVirtualThread(Ljava/lang/Runnable;)"+thD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			o, exc := t.construct("java/lang/Thread", "(Ljava/lang/Runnable;)V", a[0])
			if exc != nil {
				return void, exc
			}
			return Ref(o), t.startThread(o)
		}),
		"getAllStackTraces()Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.newInstance("java/util/HashMap")
			if exc != nil {
				return void, exc
			}
			sys, _ := t.vm.groups()
			for _, th := range t.liveThreads(sys, true) {
				arr := t.vm.NewArray(t.vm.mustLoad("[Ljava/lang/StackTraceElement;"), 0)
				if _, exc := t.vcall(m, "put", "("+obj+obj+")"+obj, Ref(th), Ref(arr)); exc != nil {
					return void, exc
				}
			}
			return Ref(m), nil
		}),
	)
}
