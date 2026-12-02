package vm

import (
	"slices"
	"strconv"
	"sync/atomic"
	"time"
)

// LinkedBlockingDeque, CopyOnWriteArraySet, ConcurrentHashMap's
// KeySetView and LongAdder. This file's init copies natives that
// natives_deque.go and natives_exec.go register, so its name must sort
// after theirs.

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj    = "Ljava/lang/Object;"
		coll   = "Ljava/util/Collection;"
		unit   = "Ljava/util/concurrent/TimeUnit;"
		lbd    = "java/util/concurrent/LinkedBlockingDeque"
		maxInt = 1<<31 - 1
		cows   = "java/util/concurrent/CopyOnWriteArraySet"
		kv     = "java/util/concurrent/ConcurrentHashMap$KeySetView"
	)

	// LinkedBlockingDeque: ArrayDeque's natives under the monitor, with a
	// capacity, and the blocking operations.
	copyNatives("java/util/ArrayDeque", lbd, syncAll)
	for _, k := range []string{"toString()Ljava/lang/String;", "containsAll(" + coll + ")Z"} {
		if n := natives["java/util/AbstractCollection."+k]; n != nil {
			natives[lbd+"."+k] = syncWrap(n)
		}
	}
	capacity := func(o *Object) int {
		if n, ok := lbqCapacity.Load(o); ok {
			return n.(int)
		}
		return maxInt
	}
	deadline := func(ns int64) time.Time {
		if ns > 0 {
			return time.Now().Add(time.Duration(ns))
		}
		return time.Time{}
	}
	// waitFor waits on o's monitor, which t holds, until the deadline: it
	// returns false if the time is up (ns 0 means don't wait, < 0 forever).
	waitFor := func(t *Thread, o *Object, ns int64, end time.Time) (bool, *Object) {
		ms := int64(0)
		if ns >= 0 {
			left := time.Until(end)
			if ns == 0 || left <= 0 {
				return false, nil
			}
			ms = max(int64(left/time.Millisecond), 1)
		}
		return true, t.wait(o, ms)
	}
	// insert adds x at the front or the back, waiting up to ns for room.
	insert := func(t *Thread, o, x *Object, front bool, ns int64) (bool, *Object) {
		if x == nil {
			return false, t.npe("")
		}
		m := o.monitor()
		m.enter(t)
		defer m.exit(t)
		end := deadline(ns)
		for {
			l := o.native.(*arrayList)
			if len(l.a) < capacity(o) {
				if front {
					l.a = slices.Insert(l.a, 0, x)
				} else {
					l.a = append(l.a, x)
				}
				t.notify(o, true)
				return true, nil
			}
			if ok, exc := waitFor(t, o, ns, end); !ok || exc != nil {
				return false, exc
			}
		}
	}
	// extract removes the first or last element, waiting up to ns for one.
	extract := func(t *Thread, o *Object, last bool, ns int64) (Value, *Object) {
		m := o.monitor()
		m.enter(t)
		defer m.exit(t)
		end := deadline(ns)
		for {
			if l := o.native.(*arrayList); len(l.a) > 0 {
				i := 0
				if last {
					i = len(l.a) - 1
				}
				x := l.a[i]
				l.a = slices.Delete(l.a, i, i+1)
				t.notify(o, true)
				return Ref(x), nil
			}
			if ok, exc := waitFor(t, o, ns, end); !ok || exc != nil {
				return void, exc
			}
		}
	}
	offer := func(front bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := insert(t, a[0].R, a[1].R, front, 0)
			return Bool(ok), exc
		})
	}
	timedOffer := func(front bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := insert(t, a[0].R, a[1].R, front, max(timeoutNanos(a[2].J(), a[3].R), 0))
			return Bool(ok), exc
		})
	}
	put := func(front bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := insert(t, a[0].R, a[1].R, front, -1)
			return void, exc
		})
	}
	add := func(front bool, z bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := insert(t, a[0].R, a[1].R, front, 0)
			if exc == nil && !ok {
				exc = t.throwNew("java/lang/IllegalStateException", "Deque full")
			}
			if z {
				return Bool(ok), exc
			}
			return void, exc
		})
	}
	take := func(last bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return extract(t, a[0].R, last, -1) })
	}
	timedPoll := func(last bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return extract(t, a[0].R, last, max(timeoutNanos(a[1].J(), a[2].R), 0))
		})
	}
	snapshot := func(t *Thread, o *Object) []*Object {
		m := o.monitor()
		m.enter(t)
		defer m.exit(t)
		return slices.Clone(o.native.(*arrayList).a)
	}
	reg(lbd,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &arrayList{}; return void, nil }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			a[0].R.native = &arrayList{}
			lbqCapacity.Store(a[0].R, int(a[1].I()))
			return void, nil
		}),
		"addAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			for _, x := range xs {
				if ok, exc := insert(t, a[0].R, x, false, 0); exc != nil {
					return void, exc
				} else if !ok {
					return void, t.throwNew("java/lang/IllegalStateException", "Deque full")
				}
			}
			return Bool(len(xs) > 0), nil
		}),
		"add("+obj+")Z", add(false, true),
		"addFirst("+obj+")V", add(true, false),
		"addLast("+obj+")V", add(false, false),
		"push("+obj+")V", add(true, false),
		"offer("+obj+")Z", offer(false),
		"offerFirst("+obj+")Z", offer(true),
		"offerLast("+obj+")Z", offer(false),
		"offer("+obj+"J"+unit+")Z", timedOffer(false),
		"offerFirst("+obj+"J"+unit+")Z", timedOffer(true),
		"offerLast("+obj+"J"+unit+")Z", timedOffer(false),
		"put("+obj+")V", put(false),
		"putFirst("+obj+")V", put(true),
		"putLast("+obj+")V", put(false),
		"take()"+obj, take(false),
		"takeFirst()"+obj, take(false),
		"takeLast()"+obj, take(true),
		"poll(J"+unit+")"+obj, timedPoll(false),
		"pollFirst(J"+unit+")"+obj, timedPoll(false),
		"pollLast(J"+unit+")"+obj, timedPoll(true),
		"remainingCapacity()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(capacity(a[0].R) - len(snapshot(t, a[0].R)))), nil
		}),
		"drainTo("+coll+")I", nat(func(t *Thread, a []Value) (Value, *Object) { return drainTo(t, a[0].R, a[1].R, maxInt) }),
		"drainTo("+coll+"I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return drainTo(t, a[0].R, a[1].R, int(a[2].I()))
		}),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(t.newFixedList(snapshot(t, a[0].R), true), "iterator", "()Ljava/util/Iterator;")
		}),
		"descendingIterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs := snapshot(t, a[0].R)
			slices.Reverse(xs)
			return t.vcall(t.newFixedList(xs, true), "iterator", "()Ljava/util/Iterator;")
		}),
		"spliterator()Ljava/util/Spliterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(t.newFixedList(snapshot(t, a[0].R), true), "spliterator", "()Ljava/util/Spliterator;")
		}),
	)

	// CopyOnWriteArraySet: CopyOnWriteArrayList's natives, adding only
	// what's absent.
	for _, k := range []string{
		"size()I", "isEmpty()Z", "contains(" + obj + ")Z", "containsAll(" + coll + ")Z",
		"toArray()[" + obj, "toArray([" + obj + ")[" + obj, "clear()V", "remove(" + obj + ")Z",
		"removeAll(" + coll + ")Z", "retainAll(" + coll + ")Z", "removeIf(Ljava/util/function/Predicate;)Z",
		"forEach(Ljava/util/function/Consumer;)V", "iterator()Ljava/util/Iterator;",
	} {
		if n := natives["java/util/concurrent/CopyOnWriteArrayList."+k]; n != nil {
			natives[cows+"."+k] = n
		}
	}
	addIfAbsent := natives["java/util/concurrent/CopyOnWriteArrayList.addIfAbsent("+obj+")Z"]
	addAllAbsent := natives["java/util/concurrent/CopyOnWriteArrayList.addAllAbsent("+coll+")I"]
	addAll := nat(func(t *Thread, a []Value) (Value, *Object) {
		n, exc := addAllAbsent(t, a)
		return Bool(exc == nil && n.I() > 0), exc
	})
	reg(cows,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &arrayList{}; return void, nil }),
		"<init>("+coll+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &arrayList{}
			_, exc := addAll(t, a)
			return void, exc
		}),
		"add("+obj+")Z", addIfAbsent,
		"addAll("+coll+")Z", addAll,
		"spliterator()Ljava/util/Spliterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(t.newFixedList(snapshot(t, a[0].R), true), "spliterator", "()Ljava/util/Spliterator;")
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			if a[1].R == nil || !a[1].R.class.implements(t.vm.mustLoad("java/util/Set")) {
				return Bool(false), nil
			}
			mine := snapshot(t, a[0].R)
			theirs, exc := t.elems(a[1].R)
			if exc != nil || len(mine) != len(theirs) {
				return Bool(false), exc
			}
			// Each of theirs matches one of mine not yet matched.
			used := make([]bool, len(mine))
		next:
			for _, x := range theirs {
				for i, y := range mine {
					if used[i] {
						continue
					}
					if eq, exc := t.keyEq(x, y); exc != nil {
						return void, exc
					} else if eq {
						used[i] = true
						continue next
					}
				}
				return Bool(false), nil
			}
			return Bool(true), nil
		}),
	)

	// ConcurrentHashMap's KeySetView: the HashMap key view of the map, under
	// its monitor, with the value that add puts.
	type keySetView struct {
		owner *Object // the ConcurrentHashMap
		keys  *Object // its HashMap$KeySet
		val   *Object // the value add maps keys to, or nil
	}
	ksv := func(a []Value) *keySetView { return a[0].R.native.(*keySetView) }
	newView := func(t *Thread, owner, val *Object) *Object {
		o := t.vm.alloc(t.vm.mustLoad(kv))
		o.native = &keySetView{owner, t.vm.newGo("java/util/HashMap$KeySet", &mapView{owner.native.(*hashMap), owner}), val}
		return o
	}
	delegate := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v := ksv(a)
			m := v.owner.monitor()
			m.enter(t)
			defer m.exit(t)
			return t.vcall(v.keys, name, desc, a[1:]...)
		})
	}
	putKey := func(t *Thread, v *keySetView, k *Object) (bool, *Object) {
		if v.val == nil {
			return false, t.uoe()
		}
		if k == nil {
			return false, t.npe("")
		}
		r, exc := t.vcall(v.owner, "putIfAbsent", "("+obj+obj+")"+obj, Ref(k), Ref(v.val))
		return exc == nil && r.R == nil, exc
	}
	var methods []any
	for _, md := range [][2]string{
		{"clear", "()V"}, {"contains", "(" + obj + ")Z"}, {"containsAll", "(" + coll + ")Z"},
		{"equals", "(" + obj + ")Z"}, {"hashCode", "()I"}, {"isEmpty", "()Z"},
		{"iterator", "()Ljava/util/Iterator;"}, {"remove", "(" + obj + ")Z"},
		{"removeAll", "(" + coll + ")Z"}, {"retainAll", "(" + coll + ")Z"}, {"size", "()I"},
		{"spliterator", "()Ljava/util/Spliterator;"}, {"toArray", "()[" + obj},
		{"toArray", "([" + obj + ")[" + obj}, {"toString", "()Ljava/lang/String;"},
		{"forEach", "(Ljava/util/function/Consumer;)V"},
	} {
		methods = append(methods, md[0]+md[1], delegate(md[0], md[1]))
	}
	reg(kv, methods...)
	reg(kv,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getMap()Ljava/util/concurrent/ConcurrentHashMap;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ksv(a).owner), nil }),
		"getMappedValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ksv(a).val), nil }),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := putKey(t, ksv(a), a[1].R)
			return Bool(ok), exc
		}),
		"addAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := ksv(a)
			if v.val == nil {
				return void, t.uoe()
			}
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			added := false
			for _, x := range xs {
				ok, exc := putKey(t, v, x)
				if exc != nil {
					return void, exc
				}
				added = added || ok
			}
			return Bool(added), nil
		}),
	)
	const chm = "java/util/concurrent/ConcurrentHashMap"
	newSet := func(t *Thread, n int) (Value, *Object) {
		var m *Object
		var exc *Object
		if n < 0 {
			m, exc = t.newInstance(chm)
		} else {
			m, exc = t.construct(chm, "(I)V", Int(int32(n)))
		}
		if exc != nil {
			return void, exc
		}
		return Ref(newView(t, m, t.boxResult(Bool(true), "Z"))), nil
	}
	reg(chm,
		"keySet()L"+kv+";", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(newView(t, a[0].R, nil)), nil }),
		"keySet("+obj+")L"+kv+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(newView(t, a[0].R, a[1].R)), nil
		}),
		"newKeySet()L"+kv+";", nat(func(t *Thread, a []Value) (Value, *Object) { return newSet(t, -1) }),
		"newKeySet(I)L"+kv+";", nat(func(t *Thread, a []Value) (Value, *Object) { return newSet(t, int(a[0].I())) }),
	)

	// ConcurrentHashMap's bulk operations with a transformer: a null
	// transform skips the entry.
	type kvPair struct{ k, v *Object }
	entries := func(t *Thread, o *Object) []kvPair {
		m := o.monitor()
		m.enter(t)
		defer m.exit(t)
		var out []kvPair
		for _, e := range o.native.(*hashMap).nodes() {
			out = append(out, kvPair{e.key, e.val})
		}
		return out
	}
	entry := func(t *Thread, p kvPair) (*Object, *Object) {
		return t.construct("java/util/AbstractMap$SimpleImmutableEntry", "("+obj+obj+")V", Ref(p.k), Ref(p.v))
	}
	// transformed calls f with each entry's transform that isn't null.
	transformed := func(t *Thread, o *Object, tr func(p kvPair) (Value, *Object), f func(x *Object) (bool, *Object)) *Object {
		for _, p := range entries(t, o) {
			x, exc := tr(p)
			if exc != nil {
				return exc
			}
			if x.R == nil {
				continue
			}
			if more, exc := f(x.R); exc != nil || !more {
				return exc
			}
		}
		return nil
	}
	fn1 := func(f *Object, pick func(t *Thread, p kvPair) (*Object, *Object)) func(t *Thread) func(p kvPair) (Value, *Object) {
		return func(t *Thread) func(p kvPair) (Value, *Object) {
			return func(p kvPair) (Value, *Object) {
				x, exc := pick(t, p)
				if exc != nil {
					return void, exc
				}
				return t.vcall(f, "apply", "("+obj+")"+obj, Ref(x))
			}
		}
	}
	key := func(t *Thread, p kvPair) (*Object, *Object) { return p.k, nil }
	val := func(t *Thread, p kvPair) (*Object, *Object) { return p.v, nil }
	forEachT := func(pick func(t *Thread, p kvPair) (*Object, *Object), two bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			tr := fn1(a[2].R, pick)(t)
			if two {
				tr = func(p kvPair) (Value, *Object) {
					return t.vcall(a[2].R, "apply", "("+obj+obj+")"+obj, Ref(p.k), Ref(p.v))
				}
			}
			return void, transformed(t, a[0].R, tr, func(x *Object) (bool, *Object) {
				_, exc := t.vcall(a[3].R, "accept", "("+obj+")V", Ref(x))
				return exc == nil, exc
			})
		})
	}
	const (
		fn  = "Ljava/util/function/Function;"
		bif = "Ljava/util/function/BiFunction;"
		con = "Ljava/util/function/Consumer;"
	)
	reduceWith := func(t *Thread, o *Object, tr func(p kvPair) (Value, *Object), r *Object) (Value, *Object) {
		var acc *Object
		exc := transformed(t, o, tr, func(x *Object) (bool, *Object) {
			if acc == nil {
				acc = x
				return true, nil
			}
			v, exc := t.vcall(r, "apply", "("+obj+obj+")"+obj, Ref(acc), Ref(x))
			acc = v.R
			return exc == nil, exc
		})
		return Ref(acc), exc
	}
	reg(chm,
		"forEach(J"+bif+con+")V", forEachT(nil, true),
		"forEachKey(J"+fn+con+")V", forEachT(key, false),
		"forEachValue(J"+fn+con+")V", forEachT(val, false),
		"forEachEntry(J"+fn+con+")V", forEachT(entry, false),
		"searchEntries(J"+fn+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			var found *Object
			exc := transformed(t, a[0].R, fn1(a[2].R, entry)(t), func(x *Object) (bool, *Object) {
				found = x
				return false, nil
			})
			return Ref(found), exc
		}),
		"reduceEntries(J"+bif+")Ljava/util/Map$Entry;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return reduceWith(t, a[0].R, func(p kvPair) (Value, *Object) {
				e, exc := entry(t, p)
				return Ref(e), exc
			}, a[2].R)
		}),
		"reduceEntries(J"+fn+bif+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			return reduceWith(t, a[0].R, fn1(a[2].R, entry)(t), a[3].R)
		}),
	)

	// LongAdder: one atomic cell.
	cell := func(a []Value) *atomic.Int64 {
		c, _ := a[0].R.native.(*atomic.Int64)
		if c == nil {
			c = new(atomic.Int64)
			a[0].R.native = c
		}
		return c
	}
	reg("java/util/concurrent/atomic/LongAdder",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = new(atomic.Int64); return void, nil }),
		"add(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { cell(a).Add(a[1].J()); return void, nil }),
		"increment()V", nat(func(t *Thread, a []Value) (Value, *Object) { cell(a).Add(1); return void, nil }),
		"decrement()V", nat(func(t *Thread, a []Value) (Value, *Object) { cell(a).Add(-1); return void, nil }),
		"sum()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(cell(a).Load()), nil }),
		"longValue()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(cell(a).Load()), nil }),
		"intValue()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(cell(a).Load())), nil }),
		"floatValue()F", nat(func(t *Thread, a []Value) (Value, *Object) { return Float(float32(cell(a).Load())), nil }),
		"doubleValue()D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(float64(cell(a).Load())), nil }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) { cell(a).Store(0); return void, nil }),
		"sumThenReset()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(cell(a).Swap(0)), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(strconv.FormatInt(cell(a).Load(), 10)), nil
		}),
	)
}
