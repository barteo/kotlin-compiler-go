package vm

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

var threadCount atomic.Int64 // for Thread-N names
var threadIDs atomic.Int64

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }

	// Objects.
	reg("java/util/Objects",
		"equals(Ljava/lang/Object;Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.equals(a[0].R, a[1].R)
			return Bool(b), exc
		}),
		"deepEquals(Ljava/lang/Object;Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.deepEquals(a[0].R, a[1].R)
			return Bool(b), exc
		}),
		"hashCode(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.hashCode(a[0].R)
			return Int(h), exc
		}),
		"hash([Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Int(0), nil
			}
			h, exc := t.arrayHash(a[0].R, false)
			return Int(h), exc
		}),
		"toString(Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[0].R)
			return Ref(s), exc
		}),
		"toString(Ljava/lang/Object;Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return a[1], nil
			}
			s, exc := t.toStringObj(a[0].R)
			return Ref(s), exc
		}),
		"toIdentityString(Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return t.str(a[0].R.class.JavaName() + "@" + strconv.FormatUint(uint64(uint32(a[0].R.IdentityHash())), 16)), nil
		}),
		"compare(Ljava/lang/Object;Ljava/lang/Object;Ljava/util/Comparator;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Int(0), nil
			}
			return t.InvokeVirtual(a[2].R, "compare", "(Ljava/lang/Object;Ljava/lang/Object;)I", a[0], a[1])
		}),
		"requireNonNull(Ljava/lang/Object;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.throwNew("java/lang/NullPointerException", "")
			}
			return a[0], nil
		}),
		"requireNonNull(Ljava/lang/Object;Ljava/lang/String;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npeMsg(a[1].R)
			}
			return a[0], nil
		}),
		"requireNonNull(Ljava/lang/Object;Ljava/util/function/Supplier;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				var msg *Object
				if a[1].R != nil {
					v, exc := t.InvokeVirtual(a[1].R, "get", "()Ljava/lang/Object;")
					if exc != nil {
						return void, exc
					}
					msg = v.R
				}
				return void, t.npeMsg(msg)
			}
			return a[0], nil
		}),
		"requireNonNullElse(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R != nil {
				return a[0], nil
			}
			if a[1].R == nil {
				return void, t.throwNew("java/lang/NullPointerException", "defaultObj")
			}
			return a[1], nil
		}),
		"requireNonNullElseGet(Ljava/lang/Object;Ljava/util/function/Supplier;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R != nil {
				return a[0], nil
			}
			v, exc := t.InvokeVirtual(a[1].R, "get", "()Ljava/lang/Object;")
			if exc == nil && v.R == nil {
				return void, t.throwNew("java/lang/NullPointerException", "supplier.get()")
			}
			return v, exc
		}),
		"isNull(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R == nil), nil }),
		"nonNull(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R != nil), nil }),
		"checkIndex(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, n := a[0].I(), a[1].I()
			if i < 0 || i >= n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Index "+itoa(i)+" out of bounds for length "+itoa(n))
			}
			return Int(i), nil
		}),
		"checkFromToIndex(III)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, to, n := a[0].I(), a[1].I(), a[2].I()
			if f < 0 || f > to || to > n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(f)+", "+itoa(to)+") out of bounds for length "+itoa(n))
			}
			return Int(f), nil
		}),
		"checkFromIndexSize(III)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, size, n := a[0].I(), a[1].I(), a[2].I()
			if f < 0 || size < 0 || f > n-size {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(f)+", "+itoa(f)+" + "+itoa(size)+") out of bounds for length "+itoa(n))
			}
			return Int(f), nil
		}),
	)

	// Class.
	cls := func(a []Value) *Class { return classOf(a[0].R) }
	reg("java/lang/Class",
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.Intern(cls(a).JavaName())), nil }),
		"getTypeName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			dims := ""
			for c.IsArray() {
				c, dims = c.Elem, dims+"[]"
			}
			return t.str(c.JavaName() + dims), nil
		}),
		"getSimpleName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(cls(a).SimpleName()), nil }),
		"getCanonicalName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, ok := cls(a).canonicalName()
			if !ok {
				return void, nil
			}
			return t.str(n), nil
		}),
		"getPackageName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			for c.IsArray() {
				c = c.Elem
			}
			if c.prim != 0 {
				return t.str("java.lang"), nil
			}
			i := strings.LastIndexByte(c.Name, '/')
			if i < 0 {
				return t.str(""), nil
			}
			return t.str(dotted(c.Name[:i])), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			switch {
			case c.prim != 0:
				return t.str(c.Name), nil
			case c.IsInterface():
				return t.str("interface " + c.JavaName()), nil
			}
			return t.str("class " + c.JavaName()), nil
		}),
		"toGenericString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.IsInterface() {
				return t.str("public interface " + c.JavaName()), nil
			}
			return t.str("public class " + c.JavaName()), nil
		}),
		"descriptorString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(cls(a).Descriptor()), nil }),
		"isInstance(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			return Bool(o != nil && o.class.SubclassOf(cls(a))), nil
		}),
		"isAssignableFrom(Ljava/lang/Class;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			c, d := cls(a), classOf(a[1].R)
			if c.prim != 0 || d.prim != 0 {
				return Bool(c == d), nil
			}
			return Bool(d.SubclassOf(c)), nil
		}),
		"isInterface()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cls(a).IsInterface()), nil }),
		"isArray()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cls(a).IsArray()), nil }),
		"isPrimitive()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cls(a).prim != 0), nil }),
		"isAnnotation()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cls(a).Access&cf.AccAnnotation != 0), nil }),
		"isSynthetic()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cls(a).Access&cf.AccSynthetic != 0), nil }),
		"isHidden()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(strings.Contains(cls(a).Name, "$$Lambda")), nil
		}),
		"isEnum()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			return Bool(c.Access&cf.AccEnum != 0 && c.Super != nil && c.Super.Name == "java/lang/Enum"), nil
		}),
		"isRecord()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			return Bool(c.Super != nil && c.Super.Name == "java/lang/Record"), nil
		}),
		"isSealed()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(cls(a).info != nil && cls(a).info.Sealed), nil
		}),
		"isAnonymousClass()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			return Bool(c.info != nil && c.info.Inner != nil && c.info.Inner.Name == ""), nil
		}),
		"isLocalClass()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			return Bool(c.info != nil && c.info.Inner != nil && c.info.Inner.Name != "" && c.info.Inner.Outer == ""), nil
		}),
		"isMemberClass()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			return Bool(c.info != nil && c.info.Inner != nil && c.info.Inner.Outer != ""), nil
		}),
		"isUnnamedClass()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			acc := c.Access
			if c.info != nil && c.info.Inner != nil {
				acc = c.info.Inner.Access
			}
			if c.prim != 0 || c.IsArray() {
				return Int(cf.AccPublic | cf.AccFinal | cf.AccAbstract), nil
			}
			return Int(int32(acc &^ (cf.AccSuper | cf.AccSynthetic))), nil
		}),
		"getSuperclass()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.IsInterface() || c.prim != 0 || c.Super == nil {
				return void, nil
			}
			return Ref(c.Super.Mirror()), nil
		}),
		"getInterfaces()[Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			ms := make([]*Object, len(c.Interfaces))
			for i, k := range c.Interfaces {
				ms[i] = k.Mirror()
			}
			return Ref(t.vm.NewObjectArray("java/lang/Class", ms)), nil
		}),
		"getComponentType()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if e := cls(a).Elem; e != nil {
				return Ref(e.Mirror()), nil
			}
			return void, nil
		}),
		"componentType()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if e := cls(a).Elem; e != nil {
				return Ref(e.Mirror()), nil
			}
			return void, nil
		}),
		"arrayType()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ac, err := t.vm.arrayOf(cls(a))
			if err != nil {
				return void, t.linkError(err)
			}
			return Ref(ac.Mirror()), nil
		}),
		"getDeclaringClass()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.info == nil || c.info.Inner == nil || c.info.Inner.Outer == "" {
				return void, nil
			}
			o, exc := t.LoadClass(c.info.Inner.Outer)
			if exc != nil {
				return void, exc
			}
			return Ref(o.Mirror()), nil
		}),
		"getEnclosingClass()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.info == nil || c.info.Inner == nil {
				return void, nil
			}
			outer := c.info.Inner.Outer
			if outer == "" {
				i := strings.LastIndexByte(c.Name, '$')
				if i < 0 {
					return void, nil
				}
				outer = c.Name[:i]
			}
			o, exc := t.LoadClass(outer)
			if exc != nil {
				return void, exc
			}
			return Ref(o.Mirror()), nil
		}),
		"getNestHost()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			for c.info != nil && c.info.Inner != nil && c.info.Inner.Outer != "" {
				o, exc := t.LoadClass(c.info.Inner.Outer)
				if exc != nil {
					return void, exc
				}
				c = o
			}
			return Ref(c.Mirror()), nil
		}),
		"desiredAssertionStatus()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getEnumConstants()[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.Access&cf.AccEnum == 0 {
				return void, nil
			}
			cs, exc := t.enumConstants(c)
			if exc != nil {
				return void, exc
			}
			ac, err := t.vm.arrayOf(c)
			if err != nil {
				return void, t.linkError(err)
			}
			return Ref(&Object{class: ac, native: append([]*Object{}, cs...)}), nil
		}),
		"cast(Ljava/lang/Object;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o != nil && !o.class.SubclassOf(cls(a)) {
				return void, t.throwNew("java/lang/ClassCastException", "Cannot cast "+o.class.JavaName()+" to "+cls(a).JavaName())
			}
			return a[1], nil
		}),
		"asSubclass(Ljava/lang/Class;)Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if !cls(a).SubclassOf(classOf(a[1].R)) {
				return void, t.throwNew("java/lang/ClassCastException", cls(a).String())
			}
			return a[0], nil
		}),
		"forName(Ljava/lang/String;)Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.forName(a[0].R, true) }),
		"forName(Ljava/lang/String;ZLjava/lang/ClassLoader;)Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.forNameIn(a[0].R, a[1].Z(), a[2].R)
		}),
		"newInstance()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := cls(a)
			if c.IsInterface() || c.Access&cf.AccAbstract != 0 || c.prim != 0 || c.IsArray() {
				return void, t.throwNew("java/lang/InstantiationException", c.JavaName())
			}
			init := c.methods["<init>()V"]
			if init == nil {
				return void, t.throwNew("java/lang/InstantiationException", c.JavaName())
			}
			if exc := t.initClass(c); exc != nil {
				return void, exc
			}
			o := t.vm.alloc(c)
			if _, exc := t.Invoke(init, Ref(o)); exc != nil {
				return void, exc
			}
			return Ref(o), nil
		}),
	)
	clinits["java/lang/Class"] = func(t *Thread, c *Class) *Object { return nil }

	// Thread.
	ts := func(o *Object) *threadState {
		s, _ := o.native.(*threadState)
		if s == nil {
			s = &threadState{name: "Thread-" + strconv.FormatInt(threadCount.Add(1)-1, 10), priority: 5, done: make(chan struct{})}
			s.id = threadIDs.Add(1) + 1
			o.native = s
		}
		return s
	}
	threadInit := func(target, name int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			s := &threadState{priority: 5, done: make(chan struct{})}
			s.id = threadIDs.Add(1) + 1
			if target > 0 {
				s.target = a[target].R
			}
			if name > 0 {
				if a[name].R == nil {
					return void, t.throwNew("java/lang/NullPointerException", "'name' is null")
				}
				s.name = GoString(a[name].R)
			} else {
				s.name = "Thread-" + strconv.FormatInt(threadCount.Add(1)-1, 10)
			}
			if cur := t.obj; cur != nil {
				if cs, ok := cur.native.(*threadState); ok {
					s.daemon = cs.daemon
					s.ctxLoader, s.ctxSet = cs.ctxLoader, cs.ctxSet
				}
			}
			a[0].R.native = s
			return void, nil
		})
	}
	reg("java/lang/Thread",
		"<init>()V", threadInit(0, 0),
		"<init>(Ljava/lang/Runnable;)V", threadInit(1, 0),
		"<init>(Ljava/lang/String;)V", threadInit(0, 1),
		"<init>(Ljava/lang/Runnable;Ljava/lang/String;)V", threadInit(1, 2),
		"currentThread()Ljava/lang/Thread;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.obj), nil }),
		"yield()V", nat(func(t *Thread, a []Value) (Value, *Object) { yieldThread(); return void, nil }),
		"onSpinWait()V", nat(func(t *Thread, a []Value) (Value, *Object) { yieldThread(); return void, nil }),
		"sleep(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.sleep(a[0].J()) }),
		"sleep(JI)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.sleep(a[0].J()) }),
		"start()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.startThread(a[0].R) }),
		"run()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			if s.target != nil {
				_, exc := t.InvokeVirtual(s.target, "run", "()V")
				return void, exc
			}
			return void, nil
		}),
		"interrupt()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			if s.t == nil {
				return void, nil
			}
			s.t.interrupted.Store(true)
			select {
			case s.t.wake <- struct{}{}:
			default:
			}
			return void, nil
		}),
		"interrupted()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			select {
			case <-t.wake:
			default:
			}
			return Bool(t.interrupted.Swap(false)), nil
		}),
		"isInterrupted()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			return Bool(s.t != nil && s.t.interrupted.Load()), nil
		}),
		"isAlive()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			if s.main {
				return Bool(true), nil
			}
			if !s.started {
				return Bool(false), nil
			}
			select {
			case <-s.done:
				return Bool(false), nil
			default:
				return Bool(true), nil
			}
		}),
		// getState knows whether a thread has started and whether it has
		// ended; a live thread is RUNNABLE.
		"getState()Ljava/lang/Thread$State;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			state := "RUNNABLE"
			if !s.main {
				if !s.started {
					state = "NEW"
				} else {
					select {
					case <-s.done:
						state = "TERMINATED"
					default:
					}
				}
			}
			o, exc := t.staticRef("java/lang/Thread$State", state)
			return Ref(o), exc
		}),
		"setPriority(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := a[1].I()
			if p < 1 || p > 10 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			ts(a[0].R).priority = p
			return void, nil
		}),
		"getPriority()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(ts(a[0].R).priority), nil }),
		"setName(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/NullPointerException", "name cannot be null")
			}
			ts(a[0].R).name = GoString(a[1].R)
			return void, nil
		}),
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ts(a[0].R).name), nil }),
		"setDaemon(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			if s.started {
				return void, t.throwNew("java/lang/IllegalThreadStateException", "")
			}
			s.daemon = a[1].Z()
			return void, nil
		}),
		"isDaemon()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ts(a[0].R).daemon), nil }),
		"isVirtual()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"checkAccess()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getId()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(ts(a[0].R).id), nil }),
		"threadId()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(ts(a[0].R).id), nil }),
		"join()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.join(ts(a[0].R), 0) }),
		"join(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.join(ts(a[0].R), a[1].J()) }),
		"join(JI)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.join(ts(a[0].R), a[1].J()) }),
		"holdsLock(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			m := a[0].R.monitor()
			m.mu.Lock()
			defer m.mu.Unlock()
			return Bool(m.owner == t), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := ts(a[0].R)
			group := "main"
			if s.done != nil && s.started {
				select {
				case <-s.done:
					group = ""
				default:
				}
			}
			return t.str("Thread[#" + strconv.FormatInt(s.id, 10) + "," + s.name + "," + strconv.Itoa(int(s.priority)) + "," + group + "]"), nil
		}),
		"getStackTrace()[Ljava/lang/StackTraceElement;", nat(func(t *Thread, a []Value) (Value, *Object) {
			// Only the current thread's stack is known: another thread's
			// frames change under it.
			if s, _ := a[0].R.native.(*threadState); s == nil || s.t != t {
				return Ref(t.vm.NewObjectArray("java/lang/StackTraceElement", nil)), nil
			}
			return t.traceArray(t.currentTrace()), nil
		}),
		"dumpStack()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			exc := t.newThrowable("java/lang/Exception", t.vm.Intern("Stack trace"), nil)
			var b strings.Builder
			t.printStackTrace(exc, &b)
			t.vm.writeErr(b.String())
			return void, nil
		}),
		"activeCount()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(1), nil }),
	)
	clinits["java/lang/Thread"] = func(t *Thread, c *Class) *Object { return nil }

	// Arrays.
	regPrimArrays[int32]('I', func(v Value) int32 { return v.I() }, Int)
	regPrimArrays[int64]('J', func(v Value) int64 { return v.J() }, Long)
	regPrimArrays[int16]('S', func(v Value) int16 { return int16(v.I()) }, func(x int16) Value { return Int(int32(x)) })
	regPrimArrays[int8]('B', func(v Value) int8 { return int8(v.I()) }, func(x int8) Value { return Int(int32(x)) })
	regPrimArrays[int8]('Z', func(v Value) int8 { return int8(v.I()) }, func(x int8) Value { return Int(int32(x)) })
	regPrimArrays[uint16]('C', func(v Value) uint16 { return uint16(v.I()) }, func(x uint16) Value { return Int(int32(x)) })
	regPrimArrays[float32]('F', func(v Value) float32 { return v.F() }, Float)
	regPrimArrays[float64]('D', func(v Value) float64 { return v.D() }, Double)
	regObjectArrays()
}

func yieldThread() { time.Sleep(0) }

// npeMsg returns a NullPointerException whose message is a String, or
// none.
func (t *Thread) npeMsg(msg *Object) *Object {
	return t.newThrowable("java/lang/NullPointerException", msg, nil)
}

// sleep is Thread.sleep.
func (t *Thread) sleep(ms int64) *Object {
	if ms < 0 {
		return t.throwNew("java/lang/IllegalArgumentException", "timeout value is negative")
	}
	if t.interrupted.Swap(false) {
		return t.throwNew("java/lang/InterruptedException", "sleep interrupted")
	}
	t.vm.flushOut()
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-t.wake:
		t.interrupted.Store(false)
		return t.throwNew("java/lang/InterruptedException", "sleep interrupted")
	}
}

// join waits for a thread to end, or for ms milliseconds if positive.
func (t *Thread) join(s *threadState, ms int64) *Object {
	if ms < 0 {
		return t.throwNew("java/lang/IllegalArgumentException", "timeout value is negative")
	}
	if !s.started || s.main {
		return nil
	}
	var timeout <-chan time.Time
	if ms > 0 {
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-s.done:
		return nil
	case <-timeout:
		return nil
	case <-t.wake:
		t.interrupted.Store(false)
		return t.throwNew("java/lang/InterruptedException", "")
	}
}

// startThread is Thread.start: it runs the thread's run() in a goroutine.
func (t *Thread) startThread(o *Object) *Object {
	s, _ := o.native.(*threadState)
	if s == nil {
		s = &threadState{name: "Thread-" + strconv.FormatInt(threadCount.Add(1)-1, 10), priority: 5}
		s.id = threadIDs.Add(1) + 1
		o.native = s
	}
	if s.started {
		return t.throwNew("java/lang/IllegalThreadStateException", "")
	}
	if s.done == nil {
		s.done = make(chan struct{})
	}
	s.started = true
	nt := t.vm.newThread()
	nt.obj = o
	s.t = nt
	vm := t.vm
	if !s.daemon {
		vm.threads.Add(1)
	}
	vm.live.Store(o, struct{}{})
	go func() {
		defer func() {
			vm.live.Delete(o)
			close(s.done)
			if !s.daemon {
				vm.threads.Done()
			}
			if r := recover(); r != nil {
				if _, ok := r.(exit); !ok {
					panic(r)
				}
			}
		}()
		_, exc := nt.InvokeVirtual(o, "run", "()V")
		if exc != nil {
			vm.dispatchUncaught(nt, s, exc)
		}
	}()
	return nil
}

// SimpleName is Class.getSimpleName.
func (c *Class) SimpleName() string {
	if c.IsArray() {
		return c.Elem.SimpleName() + "[]"
	}
	if c.prim != 0 {
		return c.Name
	}
	if c.info != nil && c.info.Inner != nil {
		return c.info.Inner.Name
	}
	name := c.Name
	if i := strings.Index(name, "$$Lambda"); i >= 0 {
		return name[strings.LastIndexByte(name[:i], '/')+1:]
	}
	return name[strings.LastIndexByte(name, '/')+1:]
}

func (c *Class) canonicalName() (string, bool) {
	if c.IsArray() {
		n, ok := c.Elem.canonicalName()
		return n + "[]", ok
	}
	if c.prim != 0 {
		return c.Name, true
	}
	if c.info != nil && c.info.Inner != nil {
		if c.info.Inner.Outer == "" || c.info.Inner.Name == "" {
			return "", false
		}
		outer, err := c.vm.Load(c.info.Inner.Outer)
		if err != nil {
			return "", false
		}
		n, ok := outer.canonicalName()
		return n + "." + c.info.Inner.Name, ok
	}
	if strings.Contains(c.Name, "$$Lambda") {
		return "", false
	}
	return dotted(c.Name), true
}

// String returns the class's name, as Class.toString.
func (c *Class) String() string {
	if c.IsInterface() {
		return "interface " + c.JavaName()
	}
	return "class " + c.JavaName()
}

type arrayElem interface {
	int32 | int64 | int16 | int8 | uint16 | float32 | float64
}

// javaLess orders primitives as Arrays.sort does: floats with -0.0
// before 0.0 and NaN last.
func javaCmp[T arrayElem](x, y T) int {
	switch any(x).(type) {
	case float32, float64:
		fx, fy := float64(x), float64(y)
		if fx < fy {
			return -1
		}
		if fx > fy {
			return 1
		}
		size := 64
		if _, ok := any(x).(float32); ok {
			size = 32
		}
		return cmp.Compare(javaBits(fx, size), javaBits(fy, size))
	}
	return cmp.Compare(x, y)
}

func regPrimArrays[T arrayElem](k byte, get func(Value) T, mk func(T) Value) {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	d := "[" + string(k)
	e := string(k)
	arr := func(t *Thread, o *Object) ([]T, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		return o.native.([]T), nil
	}
	rng := func(t *Thread, n int, from, to int32) *Object {
		if from > to {
			return t.throwNew("java/lang/IllegalArgumentException", "fromIndex("+itoa(from)+") > toIndex("+itoa(to)+")")
		}
		if from < 0 {
			return t.aioobe(from, n)
		}
		if int(to) > n {
			return t.aioobe(to, n)
		}
		return nil
	}
	str := func(x T) string { return primString(mk(x), k) }
	hash := func(x T) int32 {
		switch k {
		case 'Z':
			return boolHash(x != 0)
		case 'J':
			l := int64(x)
			return int32(l ^ int64(uint64(l)>>32))
		case 'F':
			return int32(javaBits(float64(x), 32))
		case 'D':
			b := javaBits(float64(x), 64)
			return int32(b ^ int64(uint64(b)>>32))
		}
		return int32(x)
	}
	newArr := func(t *Thread, n int) *Object { return t.vm.newPrimArray(k, n) }
	reg("java/util/Arrays",
		"toString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Ref(t.vm.Intern("null")), nil
			}
			xs := a[0].R.native.([]T)
			var b strings.Builder
			b.WriteByte('[')
			for i, x := range xs {
				if i > 0 {
					b.WriteString(", ")
				}
				b.WriteString(str(x))
			}
			b.WriteByte(']')
			return t.str(b.String()), nil
		}),
		"hashCode("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Int(0), nil
			}
			h := int32(1)
			for _, x := range a[0].R.native.([]T) {
				h = 31*h + hash(x)
			}
			return Int(h), nil
		}),
		"equals("+d+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[0].R == nil || a[1].R == nil {
				return Bool(false), nil
			}
			x, y := a[0].R.native.([]T), a[1].R.native.([]T)
			if len(x) != len(y) {
				return Bool(false), nil
			}
			for i := range x {
				if javaCmp(x[i], y[i]) != 0 {
					return Bool(false), nil
				}
			}
			return Bool(true), nil
		}),
		"fill("+d+e+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			v := get(a[1])
			for i := range xs {
				xs[i] = v
			}
			return void, nil
		}),
		"fill("+d+"II"+e+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			v := get(a[3])
			for i := a[1].I(); i < a[2].I(); i++ {
				xs[i] = v
			}
			return void, nil
		}),
		"copyOf("+d+"I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			n := a[1].I()
			if n < 0 {
				return void, t.throwNew("java/lang/NegativeArraySizeException", itoa(n))
			}
			o := newArr(t, int(n))
			copy(o.native.([]T), xs)
			return Ref(o), nil
		}),
		"copyOfRange("+d+"II)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			from, to := a[1].I(), a[2].I()
			if from > to {
				return void, t.throwNew("java/lang/IllegalArgumentException", itoa(from)+" > "+itoa(to))
			}
			if from < 0 || int(from) > len(xs) {
				return void, t.aioobe(from, len(xs))
			}
			o := newArr(t, int(to-from))
			copy(o.native.([]T), xs[from:min(int(to), len(xs))])
			return Ref(o), nil
		}),
		"binarySearch("+d+e+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return Int(int32(binarySearch(xs, 0, len(xs), get(a[1])))), nil
		}),
		"binarySearch("+d+"II"+e+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			return Int(int32(binarySearch(xs, int(a[1].I()), int(a[2].I()), get(a[3])))), nil
		}),
	)
	if k != 'Z' {
		sorter := func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			slices.SortFunc(xs, javaCmp[T])
			return void, nil
		}
		rangeSorter := func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			slices.SortFunc(xs[a[1].I():a[2].I()], javaCmp[T])
			return void, nil
		}
		reg("java/util/Arrays",
			"sort("+d+")V", nat(sorter), "parallelSort("+d+")V", nat(sorter),
			"sort("+d+"II)V", nat(rangeSorter), "parallelSort("+d+"II)V", nat(rangeSorter),
		)
	}
}

func binarySearch[T arrayElem](xs []T, from, to int, key T) int {
	lo, hi := from, to-1
	for lo <= hi {
		mid := int(uint(lo+hi) >> 1)
		c := javaCmp(xs[mid], key)
		switch {
		case c < 0:
			lo = mid + 1
		case c > 0:
			hi = mid - 1
		default:
			return mid
		}
	}
	return -(lo + 1)
}

// arrayHash is Arrays.hashCode, or deepHashCode, of an Object[].
func (t *Thread) arrayHash(o *Object, deep bool) (int32, *Object) {
	h := int32(1)
	for _, e := range o.native.([]*Object) {
		var eh int32
		var exc *Object
		if deep && e != nil && e.class.IsArray() {
			eh, exc = t.deepHash(e)
		} else {
			eh, exc = t.hashCode(e)
		}
		if exc != nil {
			return 0, exc
		}
		h = 31*h + eh
	}
	return h, nil
}

func (t *Thread) deepHash(e *Object) (int32, *Object) {
	if _, ok := e.native.([]*Object); ok {
		return t.arrayHash(e, true)
	}
	v, exc := t.InvokeStatic("java/util/Arrays", "hashCode", "("+e.class.Name+")I", Ref(e))
	return v.I(), exc
}

// deepEquals is Objects.deepEquals.
func (t *Thread) deepEquals(x, y *Object) (bool, *Object) {
	if x == y {
		return true, nil
	}
	if x == nil || y == nil {
		return false, nil
	}
	if x.class.IsArray() && y.class.IsArray() {
		xs, ok1 := x.native.([]*Object)
		ys, ok2 := y.native.([]*Object)
		if ok1 && ok2 {
			if len(xs) != len(ys) {
				return false, nil
			}
			for i := range xs {
				eq, exc := t.deepEquals(xs[i], ys[i])
				if exc != nil || !eq {
					return false, exc
				}
			}
			return true, nil
		}
		if x.class != y.class {
			return false, nil
		}
		v, exc := t.InvokeStatic("java/util/Arrays", "equals", "("+x.class.Name+x.class.Name+")Z", Ref(x), Ref(y))
		return v.Z(), exc
	}
	return t.equals(x, y)
}

// deepToString appends Arrays.deepToString of an array.
func (t *Thread) deepToString(b *strings.Builder, o *Object, seen map[*Object]bool) *Object {
	if o == nil {
		b.WriteString("null")
		return nil
	}
	xs := o.native.([]*Object)
	seen[o] = true
	b.WriteByte('[')
	for i, e := range xs {
		if i > 0 {
			b.WriteString(", ")
		}
		switch {
		case e == nil:
			b.WriteString("null")
		case e.class.IsArray():
			if _, ok := e.native.([]*Object); ok {
				if seen[e] {
					b.WriteString("[...]")
				} else if exc := t.deepToString(b, e, seen); exc != nil {
					return exc
				}
			} else {
				v, exc := t.InvokeStatic("java/util/Arrays", "toString", "("+e.class.Name+")Ljava/lang/String;", Ref(e))
				if exc != nil {
					return exc
				}
				b.WriteString(GoString(v.R))
			}
		default:
			s, exc := t.toString(e)
			if exc != nil {
				return exc
			}
			b.WriteString(s)
		}
	}
	b.WriteByte(']')
	delete(seen, o)
	return nil
}

// sortObjects sorts elements stably with a comparison that may throw.
func (t *Thread) sortObjects(xs []*Object, compare func(x, y *Object) (int32, *Object)) *Object {
	var exc *Object
	slices.SortStableFunc(xs, func(x, y *Object) int {
		if exc != nil {
			return 0
		}
		c, e := compare(x, y)
		if e != nil {
			exc = e
		}
		return int(c)
	})
	return exc
}

func (t *Thread) comparator(c *Object) func(x, y *Object) (int32, *Object) {
	if c == nil {
		return func(x, y *Object) (int32, *Object) {
			if x == nil || y == nil {
				return 0, t.npe("")
			}
			if x.class == t.vm.stringClass && y.class == t.vm.stringClass {
				return compareChars(chars(x), chars(y)), nil
			}
			if k, xv := unbox(x); k != 0 && x.class == y.class {
				_, yv := unbox(y)
				switch k {
				case 'J':
					return cmp3(xv.J() < yv.J(), xv.J() > yv.J()), nil
				case 'F', 'D':
					return int32(javaCmp(widen(xv, k, 'D').D(), widen(yv, k, 'D').D())), nil
				case 'Z':
					return cmp3(!xv.Z() && yv.Z(), xv.Z() && !yv.Z()), nil
				}
				return cmp3(xv.I() < yv.I(), xv.I() > yv.I()), nil
			}
			cmpc := t.vm.mustLoad("java/lang/Comparable")
			if !x.class.SubclassOf(cmpc) {
				return 0, t.throwNew("java/lang/ClassCastException", "class "+x.class.JavaName()+" cannot be cast to class java.lang.Comparable")
			}
			return t.compareTo(x, y)
		}
	}
	return func(x, y *Object) (int32, *Object) {
		v, exc := t.InvokeVirtual(c, "compare", "(Ljava/lang/Object;Ljava/lang/Object;)I", Ref(x), Ref(y))
		return v.I(), exc
	}
}

func regObjectArrays() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const d = "[Ljava/lang/Object;"
	arr := func(t *Thread, o *Object) ([]*Object, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		return o.native.([]*Object), nil
	}
	rng := func(t *Thread, n int, from, to int32) *Object {
		if from > to {
			return t.throwNew("java/lang/IllegalArgumentException", "fromIndex("+itoa(from)+") > toIndex("+itoa(to)+")")
		}
		if from < 0 {
			return t.aioobe(from, n)
		}
		if int(to) > n {
			return t.aioobe(to, n)
		}
		return nil
	}
	storeCheck := func(t *Thread, a *Object, v *Object) *Object {
		if v != nil && !v.class.SubclassOf(a.class.Elem) {
			return t.throwNew("java/lang/ArrayStoreException", v.class.JavaName())
		}
		return nil
	}
	copyOf := func(t *Thread, src *Object, from, to int, ac *Class) *Object {
		xs := src.native.([]*Object)
		out := make([]*Object, to-from)
		copy(out, xs[from:min(to, len(xs))])
		return &Object{class: ac, native: out}
	}
	reg("java/util/Arrays",
		"toString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Ref(t.vm.Intern("null")), nil
			}
			var b strings.Builder
			b.WriteByte('[')
			for i, e := range a[0].R.native.([]*Object) {
				if i > 0 {
					b.WriteString(", ")
				}
				s, exc := t.toString(e)
				if exc != nil {
					return void, exc
				}
				b.WriteString(s)
			}
			b.WriteByte(']')
			return t.str(b.String()), nil
		}),
		"deepToString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			if exc := t.deepToString(&b, a[0].R, map[*Object]bool{}); exc != nil {
				return void, exc
			}
			return t.str(b.String()), nil
		}),
		"hashCode("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Int(0), nil
			}
			h, exc := t.arrayHash(a[0].R, false)
			return Int(h), exc
		}),
		"deepHashCode("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Int(0), nil
			}
			h, exc := t.arrayHash(a[0].R, true)
			return Int(h), exc
		}),
		"equals("+d+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[0].R == nil || a[1].R == nil {
				return Bool(false), nil
			}
			x, y := a[0].R.native.([]*Object), a[1].R.native.([]*Object)
			if len(x) != len(y) {
				return Bool(false), nil
			}
			for i := range x {
				eq, exc := t.equals(x[i], y[i])
				if exc != nil || !eq {
					return Bool(false), exc
				}
			}
			return Bool(true), nil
		}),
		"deepEquals("+d+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.deepEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"fill("+d+"Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := storeCheck(t, a[0].R, a[1].R); exc != nil {
				return void, exc
			}
			for i := range xs {
				xs[i] = a[1].R
			}
			return void, nil
		}),
		"fill("+d+"IILjava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			if exc := storeCheck(t, a[0].R, a[3].R); exc != nil {
				return void, exc
			}
			for i := a[1].I(); i < a[2].I(); i++ {
				xs[i] = a[3].R
			}
			return void, nil
		}),
		"copyOf("+d+"I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			n := a[1].I()
			if n < 0 {
				return void, t.throwNew("java/lang/NegativeArraySizeException", itoa(n))
			}
			return Ref(copyOf(t, a[0].R, 0, int(n), a[0].R.class)), nil
		}),
		"copyOf("+d+"ILjava/lang/Class;)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			n := a[1].I()
			if n < 0 {
				return void, t.throwNew("java/lang/NegativeArraySizeException", itoa(n))
			}
			return Ref(copyOf(t, a[0].R, 0, int(n), classOf(a[2].R))), nil
		}),
		"copyOfRange("+d+"II)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			from, to := a[1].I(), a[2].I()
			if from > to {
				return void, t.throwNew("java/lang/IllegalArgumentException", itoa(from)+" > "+itoa(to))
			}
			if from < 0 || int(from) > len(xs) {
				return void, t.aioobe(from, len(xs))
			}
			return Ref(copyOf(t, a[0].R, int(from), int(to), a[0].R.class)), nil
		}),
		"copyOfRange("+d+"IILjava/lang/Class;)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			from, to := a[1].I(), a[2].I()
			if from > to {
				return void, t.throwNew("java/lang/IllegalArgumentException", itoa(from)+" > "+itoa(to))
			}
			if from < 0 || int(from) > len(xs) {
				return void, t.aioobe(from, len(xs))
			}
			return Ref(copyOf(t, a[0].R, int(from), int(to), classOf(a[3].R))), nil
		}),
		"sort("+d+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return void, t.sortObjects(xs, t.comparator(nil))
		}),
		"sort("+d+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			return void, t.sortObjects(xs[a[1].I():a[2].I()], t.comparator(nil))
		}),
		"sort("+d+"Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return void, t.sortObjects(xs, t.comparator(a[1].R))
		}),
		"sort("+d+"IILjava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if exc := rng(t, len(xs), a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			return void, t.sortObjects(xs[a[1].I():a[2].I()], t.comparator(a[3].R))
		}),
		"binarySearch("+d+"Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			c := t.comparator(nil)
			lo, hi := 0, len(xs)-1
			for lo <= hi {
				mid := int(uint(lo+hi) >> 1)
				r, exc := c(xs[mid], a[1].R)
				if exc != nil {
					return void, exc
				}
				switch {
				case r < 0:
					lo = mid + 1
				case r > 0:
					hi = mid - 1
				default:
					return Int(int32(mid)), nil
				}
			}
			return Int(int32(-(lo + 1))), nil
		}),
		"binarySearch("+d+"Ljava/lang/Object;Ljava/util/Comparator;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := arr(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			c := t.comparator(a[2].R)
			lo, hi := 0, len(xs)-1
			for lo <= hi {
				mid := int(uint(lo+hi) >> 1)
				r, exc := c(xs[mid], a[1].R)
				if exc != nil {
					return void, exc
				}
				switch {
				case r < 0:
					lo = mid + 1
				case r > 0:
					hi = mid - 1
				default:
					return Int(int32(mid)), nil
				}
			}
			return Int(int32(-(lo + 1))), nil
		}),
	)
	_ = math.MaxInt
}

// forName is Class.forName: name is a binary name, as java.lang.String
// or [I.
func (t *Thread) forName(nameObj *Object, initialize bool) (Value, *Object) {
	if nameObj == nil {
		return void, t.npe("")
	}
	name := GoString(nameObj)
	internal := strings.ReplaceAll(name, ".", "/")
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, ";") || strings.HasPrefix(name, "[") && len(strings.TrimLeft(name, "[")) == 1 {
		internal = strings.ReplaceAll(name, ".", "/")
	}
	c, err := t.vm.Load(internal)
	if err != nil || strings.Contains(name, "/") || c.prim != 0 {
		return void, t.throwNew("java/lang/ClassNotFoundException", name)
	}
	if initialize {
		if exc := t.initClass(c); exc != nil {
			return void, exc
		}
	}
	return Ref(c.Mirror()), nil
}
