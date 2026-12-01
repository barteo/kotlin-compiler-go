package vm

import (
	"sync"
	"unsafe"
)

// The atomics of java.util.concurrent.atomic. Every atomic operation on
// a location holds one of a set of locks chosen by the object that
// holds it: an AtomicInteger's payload, or a field an updater updates.
var atomicLocks [256]sync.Mutex

func atomicLock(o *Object) *sync.Mutex {
	return &atomicLocks[(uintptr(unsafe.Pointer(o))>>4)%uintptr(len(atomicLocks))]
}

// atomicVal is the payload of an AtomicInteger, AtomicLong,
// AtomicBoolean or AtomicReference.
type atomicVal struct{ v Value }

// fieldUpd is the payload of a field updater: the field it updates.
type fieldUpd struct {
	f    *Field
	kind byte
}

// atomicLoc is an atomic location and the lock that guards it.
type atomicLoc struct {
	lock *sync.Mutex
	p    *Value
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const obj = "Ljava/lang/Object;"
	same := func(kind byte, x, y Value) bool {
		if kind == 'L' {
			return x.R == y.R
		}
		return x.N == y.N
	}
	// ops returns the natives of an atomic of a kind, whose location
	// loc finds from the arguments; skip is the number of arguments
	// before the operands (1 for an atomic, 2 for an updater's object).
	ops := func(kind byte, loc func(t *Thread, a []Value) (atomicLoc, *Object), skip int) []any {
		d := string(kind)
		if kind == 'L' {
			d = obj
		}
		pre := ""
		if skip == 2 {
			pre = obj
		}
		get := func(t *Thread, a []Value) (Value, *Object) {
			l, exc := loc(t, a)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			v := *l.p
			l.lock.Unlock()
			return v, nil
		}
		set := func(t *Thread, a []Value) (Value, *Object) {
			l, exc := loc(t, a)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			*l.p = a[skip]
			l.lock.Unlock()
			return void, nil
		}
		swap := func(t *Thread, a []Value) (Value, *Object) {
			l, exc := loc(t, a)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			old := *l.p
			*l.p = a[skip]
			l.lock.Unlock()
			return old, nil
		}
		cas := func(t *Thread, a []Value) (Value, *Object) {
			l, exc := loc(t, a)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			ok := same(kind, *l.p, a[skip])
			if ok {
				*l.p = a[skip+1]
			}
			l.lock.Unlock()
			return Bool(ok), nil
		}
		cax := func(t *Thread, a []Value) (Value, *Object) {
			l, exc := loc(t, a)
			if exc != nil {
				return void, exc
			}
			l.lock.Lock()
			old := *l.p
			if same(kind, old, a[skip]) {
				*l.p = a[skip+1]
			}
			l.lock.Unlock()
			return old, nil
		}
		out := []any{
			"get(" + pre + ")" + d, nat(get),
			"set(" + pre + d + ")V", nat(set),
			"lazySet(" + pre + d + ")V", nat(set),
			"getAndSet(" + pre + d + ")" + d, nat(swap),
			"compareAndSet(" + pre + d + d + ")Z", nat(cas),
			"weakCompareAndSet(" + pre + d + d + ")Z", nat(cas),
		}
		if skip == 1 {
			out = append(out,
				"getPlain()"+d, nat(get), "getOpaque()"+d, nat(get), "getAcquire()"+d, nat(get),
				"setPlain("+d+")V", nat(set), "setOpaque("+d+")V", nat(set), "setRelease("+d+")V", nat(set),
				"weakCompareAndSetPlain("+d+d+")Z", nat(cas), "weakCompareAndSetVolatile("+d+d+")Z", nat(cas),
				"weakCompareAndSetAcquire("+d+d+")Z", nat(cas), "weakCompareAndSetRelease("+d+d+")Z", nat(cas),
				"compareAndExchange("+d+d+")"+d, nat(cax), "compareAndExchangeAcquire("+d+d+")"+d, nat(cax),
				"compareAndExchangeRelease("+d+d+")"+d, nat(cax),
			)
		}
		if kind == 'I' || kind == 'J' {
			add := func(delta func(a []Value) int64, after bool) Native {
				return nat(func(t *Thread, a []Value) (Value, *Object) {
					l, exc := loc(t, a)
					if exc != nil {
						return void, exc
					}
					l.lock.Lock()
					old := *l.p
					var nv Value
					if kind == 'I' {
						nv = Int(old.I() + int32(delta(a)))
					} else {
						nv = Long(old.J() + delta(a))
					}
					*l.p = nv
					l.lock.Unlock()
					if after {
						return nv, nil
					}
					return old, nil
				})
			}
			arg := func(a []Value) int64 {
				if kind == 'I' {
					return int64(a[skip].I())
				}
				return a[skip].J()
			}
			one := func([]Value) int64 { return 1 }
			minus := func([]Value) int64 { return -1 }
			out = append(out,
				"getAndIncrement("+pre+")"+d, add(one, false),
				"getAndDecrement("+pre+")"+d, add(minus, false),
				"incrementAndGet("+pre+")"+d, add(one, true),
				"decrementAndGet("+pre+")"+d, add(minus, true),
				"getAndAdd("+pre+d+")"+d, add(arg, false),
				"addAndGet("+pre+d+")"+d, add(arg, true),
			)
		}
		if kind == 'L' {
			update := func(after, accumulate bool) Native {
				return nat(func(t *Thread, a []Value) (Value, *Object) {
					l, exc := loc(t, a)
					if exc != nil {
						return void, exc
					}
					f := a[skip]
					if accumulate {
						f = a[skip+1]
					}
					for {
						l.lock.Lock()
						old := *l.p
						l.lock.Unlock()
						var nv *Object
						if accumulate {
							nv, exc = t.apply2(f.R, old.R, a[skip].R)
						} else {
							nv, exc = t.apply(f.R, old.R)
						}
						if exc != nil {
							return void, exc
						}
						l.lock.Lock()
						ok := l.p.R == old.R
						if ok {
							*l.p = Ref(nv)
						}
						l.lock.Unlock()
						if ok {
							if after {
								return Ref(nv), nil
							}
							return old, nil
						}
					}
				})
			}
			out = append(out,
				"getAndUpdate("+pre+"Ljava/util/function/UnaryOperator;)"+obj, update(false, false),
				"updateAndGet("+pre+"Ljava/util/function/UnaryOperator;)"+obj, update(true, false),
				"getAndAccumulate("+pre+obj+"Ljava/util/function/BinaryOperator;)"+obj, update(false, true),
				"accumulateAndGet("+pre+obj+"Ljava/util/function/BinaryOperator;)"+obj, update(true, true),
			)
		}
		return out
	}

	// AtomicInteger, AtomicLong, AtomicBoolean, AtomicReference.
	self := func(t *Thread, a []Value) (atomicLoc, *Object) {
		p, ok := a[0].R.native.(*atomicVal)
		if !ok {
			p = &atomicVal{}
			a[0].R.native = p
		}
		return atomicLoc{atomicLock(a[0].R), &p.v}, nil
	}
	for _, k := range []struct {
		name string
		kind byte
	}{{"AtomicInteger", 'I'}, {"AtomicLong", 'J'}, {"AtomicBoolean", 'Z'}, {"AtomicReference", 'L'}} {
		k := k
		class := "java/util/concurrent/atomic/" + k.name
		d := string(k.kind)
		if k.kind == 'L' {
			d = obj
		}
		reg(class, ops(k.kind, self, 1)...)
		reg(class,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = &atomicVal{}
				return void, nil
			}),
			"<init>("+d+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = &atomicVal{a[1]}
				return void, nil
			}),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				l, _ := self(t, a)
				l.lock.Lock()
				v := *l.p
				l.lock.Unlock()
				if k.kind == 'L' {
					s, exc := t.toStringObj(v.R)
					return Ref(s), exc
				}
				return t.str(primString(v, k.kind)), nil
			}),
		)
		if k.kind == 'I' || k.kind == 'J' {
			num := func(f func(v Value) Value) Native {
				return nat(func(t *Thread, a []Value) (Value, *Object) {
					l, _ := self(t, a)
					l.lock.Lock()
					v := *l.p
					l.lock.Unlock()
					return f(v), nil
				})
			}
			wide := func(v Value) int64 {
				if k.kind == 'I' {
					return int64(v.I())
				}
				return v.J()
			}
			reg(class,
				"intValue()I", num(func(v Value) Value { return Int(int32(wide(v))) }),
				"longValue()J", num(func(v Value) Value { return Long(wide(v)) }),
				"floatValue()F", num(func(v Value) Value { return Float(float32(wide(v))) }),
				"doubleValue()D", num(func(v Value) Value { return Double(float64(wide(v))) }),
			)
		}
	}

	// The field updaters: newUpdater returns a Go subclass that updates
	// the field.
	upd := func(t *Thread, a []Value) (atomicLoc, *Object) {
		u := a[0].R.native.(*fieldUpd)
		o := a[1].R
		if o == nil {
			return atomicLoc{}, t.npe("")
		}
		if !o.class.SubclassOf(u.f.Class) {
			return atomicLoc{}, t.throwNew("java/lang/ClassCastException", "Cannot cast "+o.class.JavaName()+" to "+u.f.Class.JavaName())
		}
		return atomicLoc{atomicLock(o), &o.fields[u.f.slot]}, nil
	}
	for _, k := range []struct {
		name string
		kind byte
		desc string
	}{{"AtomicIntegerFieldUpdater", 'I', "I"}, {"AtomicLongFieldUpdater", 'J', "J"}, {"AtomicReferenceFieldUpdater", 'L', ""}} {
		k := k
		class := "java/util/concurrent/atomic/" + k.name
		impl := class + "$Impl"
		defGoClass(impl, class, nil, ops(k.kind, upd, 2)...)
		newUpd := func(t *Thread, mirror, name *Object) (Value, *Object) {
			if mirror == nil || name == nil {
				return void, t.npe("")
			}
			c := classOf(mirror)
			f := c.field(GoString(name), k.desc)
			if f == nil || f.Class != c || f.Static() {
				nsfe := t.throwNew("java/lang/NoSuchFieldException", GoString(name))
				return void, t.newThrowable("java/lang/RuntimeException", nil, nsfe)
			}
			if k.desc == "" && (f.Desc[0] != 'L' && f.Desc[0] != '[') {
				return void, t.throwNew("java/lang/ClassCastException", "")
			}
			return Ref(t.vm.newGo(impl, &fieldUpd{f, k.kind})), nil
		}
		reg(class, "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
		if k.kind == 'L' {
			reg(class, "newUpdater(Ljava/lang/Class;Ljava/lang/Class;Ljava/lang/String;)L"+class+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return newUpd(t, a[0].R, a[2].R)
			}))
		} else {
			reg(class, "newUpdater(Ljava/lang/Class;Ljava/lang/String;)L"+class+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				return newUpd(t, a[0].R, a[1].R)
			}))
		}
	}
}
