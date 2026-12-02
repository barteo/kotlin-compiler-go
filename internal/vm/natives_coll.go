package vm

import (
	"math/rand"
	"slices"
	"strings"
)

// The java.util collections: generic algorithms over the Collection,
// List and Iterator interfaces, which call back into Java with virtual
// calls (AbstractCollection, AbstractList and the interfaces' default
// methods), and ArrayList, Arrays.asList and immutable lists, whose
// elements are a Go slice.

// arrayList is an ArrayList's payload. Its modCount is AbstractList's
// field, as subclasses see it.
type arrayList struct{ a []*Object }

func (l *arrayList) clone() any { return &arrayList{a: slices.Clone(l.a)} }

// fixedList is the payload of Arrays.asList's list, and of the
// immutable lists: a slice it doesn't grow. Arrays.asList's shares the
// array's.
type fixedList struct {
	a        []*Object
	readOnly bool
}

// listItr is an iterator over a list: of an ArrayList, by its payload,
// or of any list, by get and size.
type listItr struct {
	list    *Object
	cursor  int
	lastRet int
	mod     int32
	// The bounds of a sublist's iterator over its root: from offset,
	// size elements.
}

func (t *Thread) modCount(o *Object) int32 {
	if s := t.vm.modCountSlot(o.class); s >= 0 {
		return o.fields[s].I()
	}
	return 0
}

func (t *Thread) bumpMod(o *Object) {
	if s := t.vm.modCountSlot(o.class); s >= 0 {
		o.fields[s] = Int(o.fields[s].I() + 1)
	}
}

// modCountSlot returns the slot of AbstractList.modCount in objects of
// c, or -1 if c isn't an AbstractList.
func (vm *VM) modCountSlot(c *Class) int {
	vm.modOnce.Do(func() {
		vm.modSlot = -1
		if al, err := vm.Load("java/util/AbstractList"); err == nil {
			if f := al.field("modCount", "I"); f != nil {
				vm.modSlot = f.slot
				vm.abstractList = al
			}
		}
	})
	if vm.modSlot < 0 || !c.SubclassOf(vm.abstractList) {
		return -1
	}
	return vm.modSlot
}

func (t *Thread) cme() *Object {
	return t.throwNew("java/util/ConcurrentModificationException", "")
}

func (t *Thread) uoe() *Object { return t.throwNew("java/lang/UnsupportedOperationException", "") }

func (t *Thread) ioobe(i, n int) *Object {
	return t.throwNew("java/lang/IndexOutOfBoundsException", "Index "+itoa(i)+" out of bounds for length "+itoa(n))
}

func (t *Thread) nsee(msg string) *Object {
	return t.throwNew("java/util/NoSuchElementException", msg)
}

func (t *Thread) vcall(o *Object, name, desc string, args ...Value) (Value, *Object) {
	if o == nil {
		return Value{}, t.npe("")
	}
	return t.InvokeVirtual(o, name, desc, args...)
}

func (t *Thread) collSize(o *Object) (int, *Object) {
	switch p := o.nativeOrNil().(type) {
	case *arrayList:
		return len(p.a), nil
	case *fixedList:
		return len(p.a), nil
	case *hashMap:
		return p.size, nil
	}
	v, exc := t.vcall(o, "size", "()I")
	return int(v.I()), exc
}

// elems returns the elements of a collection, in iteration order.
func (t *Thread) elems(o *Object) ([]*Object, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	switch p := o.native.(type) {
	case *arrayList:
		if m := o.class.findVirtual("iterator()Ljava/util/Iterator;"); m == nil || m.Class.Name == "java/util/ArrayList" {
			return p.a, nil
		}
	case *fixedList:
		return p.a, nil
	}
	var out []*Object
	exc := t.forEach(o, func(e *Object) *Object {
		out = append(out, e)
		return nil
	})
	return out, exc
}

// get calls list.get(i).
func (t *Thread) listGet(o *Object, i int) (*Object, *Object) {
	v, exc := t.vcall(o, "get", "(I)Ljava/lang/Object;", Int(int32(i)))
	return v.R, exc
}

func (t *Thread) isList(o *Object) bool {
	return o != nil && o.class.SubclassOf(t.vm.mustLoad("java/util/List"))
}

func (t *Thread) isSet(o *Object) bool {
	return o != nil && o.class.SubclassOf(t.vm.mustLoad("java/util/Set"))
}

func (t *Thread) isMap(o *Object) bool {
	return o != nil && o.class.SubclassOf(t.vm.mustLoad("java/util/Map"))
}

// contains calls c.contains(o).
func (t *Thread) contains(c, o *Object) (bool, *Object) {
	v, exc := t.vcall(c, "contains", "(Ljava/lang/Object;)Z", Ref(o))
	return v.Z(), exc
}

// indexIn returns the index of o in xs by equals, or -1.
func (t *Thread) indexIn(xs []*Object, o *Object) (int, *Object) {
	for i, x := range xs {
		eq, exc := t.equals(o, x)
		if exc != nil {
			return -1, exc
		}
		if eq {
			return i, nil
		}
	}
	return -1, nil
}

// collString is AbstractCollection.toString.
func (t *Thread) collString(self *Object, xs []*Object) (Value, *Object) {
	var b []uint16
	b = append(b, '[')
	for i, e := range xs {
		if i > 0 {
			b = append(b, ',', ' ')
		}
		if e == self {
			b = append(b, toUTF16("(this Collection)")...)
			continue
		}
		s, exc := t.toStringObj(e)
		if exc != nil {
			return void, exc
		}
		b = append(b, chars(s)...)
	}
	b = append(b, ']')
	return t.newString(b), nil
}

// toArrayInto is Collection.toArray(T[]).
func (t *Thread) toArrayInto(xs []*Object, a *Object) (Value, *Object) {
	if a == nil {
		return void, t.npe("")
	}
	dst := a.native.([]*Object)
	for _, x := range xs {
		if x != nil && !x.class.SubclassOf(a.class.Elem) {
			return void, t.throwNew("java/lang/ArrayStoreException", "arraycopy: element type mismatch")
		}
	}
	if len(dst) >= len(xs) {
		copy(dst, xs)
		if len(dst) > len(xs) {
			dst[len(xs)] = nil
		}
		return Ref(a), nil
	}
	return Ref(&Object{class: a.class, native: slices.Clone(xs)}), nil
}

func (t *Thread) objectArray(xs []*Object) Value {
	return Ref(t.vm.NewObjectArray("java/lang/Object", slices.Clone(xs)))
}

// listEquals is AbstractList.equals.
func (t *Thread) listEquals(self, o *Object) (bool, *Object) {
	if self == o {
		return true, nil
	}
	if !t.isList(o) {
		return false, nil
	}
	xs, exc := t.elems(self)
	if exc != nil {
		return false, exc
	}
	ys, exc := t.elems(o)
	if exc != nil || len(xs) != len(ys) {
		return false, exc
	}
	for i := range xs {
		eq, exc := t.equals(xs[i], ys[i])
		if exc != nil || !eq {
			return false, exc
		}
	}
	return true, nil
}

func (t *Thread) listHash(xs []*Object) (int32, *Object) {
	h := int32(1)
	for _, x := range xs {
		eh, exc := t.hashCode(x)
		if exc != nil {
			return 0, exc
		}
		h = 31*h + eh
	}
	return h, nil
}

// setEquals is AbstractSet.equals.
func (t *Thread) setEquals(self, o *Object) (bool, *Object) {
	if self == o {
		return true, nil
	}
	if !t.isSet(o) {
		return false, nil
	}
	n, exc := t.collSize(self)
	if exc != nil {
		return false, exc
	}
	m, exc := t.collSize(o)
	if exc != nil || n != m {
		return false, exc
	}
	v, exc := t.vcall(self, "containsAll", "(Ljava/util/Collection;)Z", Ref(o))
	if exc != nil && exc.class.isSubclassOfName("java/lang/ClassCastException") {
		return false, nil
	}
	return v.Z(), exc
}

func (t *Thread) setHash(xs []*Object) (int32, *Object) {
	var h int32
	for _, x := range xs {
		eh, exc := t.hashCode(x)
		if exc != nil {
			return 0, exc
		}
		h += eh
	}
	return h, nil
}

func (t *Thread) newArrayList(xs []*Object) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/util/ArrayList"))
	o.native = &arrayList{a: xs}
	return o
}

func (t *Thread) newFixedList(xs []*Object, readOnly bool) *Object {
	if readOnly {
		return t.vm.newGo("java/util/ImmutableCollections$ListN", &fixedList{a: xs, readOnly: true})
	}
	return t.vm.newGo("java/util/Arrays$ArrayList", &fixedList{a: xs})
}

// removeWhere removes the elements of a collection for which keep says
// false, through its iterator, and reports whether it removed any.
func (t *Thread) removeWhere(c *Object, remove func(e *Object) (bool, *Object)) (bool, *Object) {
	it, exc := t.vcall(c, "iterator", "()Ljava/util/Iterator;")
	if exc != nil {
		return false, exc
	}
	changed := false
	for {
		has, exc := t.vcall(it.R, "hasNext", "()Z")
		if exc != nil {
			return changed, exc
		}
		if !has.Z() {
			return changed, nil
		}
		e, exc := t.vcall(it.R, "next", "()Ljava/lang/Object;")
		if exc != nil {
			return changed, exc
		}
		r, exc := remove(e.R)
		if exc != nil {
			return changed, exc
		}
		if r {
			if _, exc := t.vcall(it.R, "remove", "()V"); exc != nil {
				return changed, exc
			}
			changed = true
		}
	}
}

func (t *Thread) test(pred *Object, e *Object) (bool, *Object) {
	v, exc := t.vcall(pred, "test", "(Ljava/lang/Object;)Z", Ref(e))
	return v.Z(), exc
}

func (t *Thread) apply(f *Object, e *Object) (*Object, *Object) {
	v, exc := t.vcall(f, "apply", "(Ljava/lang/Object;)Ljava/lang/Object;", Ref(e))
	return v.R, exc
}

func (t *Thread) apply2(f *Object, x, y *Object) (*Object, *Object) {
	v, exc := t.vcall(f, "apply", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", Ref(x), Ref(y))
	return v.R, exc
}

func (t *Thread) accept(f *Object, e *Object) *Object {
	_, exc := t.vcall(f, "accept", "(Ljava/lang/Object;)V", Ref(e))
	return exc
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		coll = "Ljava/util/Collection;"
		objs = "[Ljava/lang/Object;"
	)

	// Iterable, Collection and Iterator default methods.
	reg("java/lang/Iterable", "forEach(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		return void, t.forEach(a[0].R, func(e *Object) *Object { return t.accept(a[1].R, e) })
	}))
	reg("java/util/Collection", "removeIf(Ljava/util/function/Predicate;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		r, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) { return t.test(a[1].R, e) })
		return Bool(r), exc
	}))
	reg("java/util/Iterator",
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "remove")
		}),
		"forEachRemaining(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			for {
				has, exc := t.vcall(a[0].R, "hasNext", "()Z")
				if exc != nil || !has.Z() {
					return void, exc
				}
				e, exc := t.vcall(a[0].R, "next", "()Ljava/lang/Object;")
				if exc != nil {
					return void, exc
				}
				if exc := t.accept(a[1].R, e.R); exc != nil {
					return void, exc
				}
			}
		}),
	)

	// AbstractCollection.
	reg("java/util/AbstractCollection",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			return Bool(n == 0), exc
		}),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			i, exc := t.indexIn(xs, a[1].R)
			return Bool(i >= 0), exc
		}),
		"toArray()"+objs, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.objectArray(xs), nil
		}),
		"toArray("+objs+")"+objs, nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.toArrayInto(xs, a[1].R)
		}),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"remove("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			done := false
			r, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) {
				if done {
					return false, nil
				}
				eq, exc := t.equals(a[1].R, e)
				done = eq
				return eq, exc
			})
			return Bool(r), exc
		}),
		"containsAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			for _, x := range xs {
				ok, exc := t.contains(a[0].R, x)
				if exc != nil || !ok {
					return Bool(false), exc
				}
			}
			return Bool(true), nil
		}),
		"addAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			changed := false
			for _, x := range slices.Clone(xs) {
				v, exc := t.vcall(a[0].R, "add", "("+obj+")Z", Ref(x))
				if exc != nil {
					return void, exc
				}
				changed = changed || v.Z()
			}
			return Bool(changed), nil
		}),
		"removeAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			r, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) { return t.contains(a[1].R, e) })
			return Bool(r), exc
		}),
		"retainAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			r, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) {
				ok, exc := t.contains(a[1].R, e)
				return !ok, exc
			})
			return Bool(r), exc
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) { return true, nil })
			return void, exc
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.collString(a[0].R, xs)
		}),
	)
	reg("java/util/AbstractSet",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.setEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			h, exc := t.setHash(xs)
			return Int(h), exc
		}),
		"removeAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			r, exc := t.removeWhere(a[0].R, func(e *Object) (bool, *Object) { return t.contains(a[1].R, e) })
			return Bool(r), exc
		}),
	)

	// AbstractList: everything by get, size, set, add(int, E) and
	// remove(int).
	reg("java/util/AbstractList",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "add", "(I"+obj+")V", Int(int32(n)), a[1])
			return Bool(exc == nil), exc
		}),
		"add(I"+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"set(I"+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"remove(I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"indexOf("+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			i, exc := t.indexIn(xs, a[1].R)
			return Int(int32(i)), exc
		}),
		"lastIndexOf("+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			for i := len(xs) - 1; i >= 0; i-- {
				eq, exc := t.equals(a[1].R, xs[i])
				if exc != nil {
					return void, exc
				}
				if eq {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "removeRange", "(II)V", Int(0), Int(int32(n)))
			return void, exc
		}),
		"removeRange(II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			from, to := int(a[1].I()), int(a[2].I())
			for i := from; i < to; i++ {
				if _, exc := t.vcall(a[0].R, "remove", "(I)"+obj, Int(int32(from))); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"addAll(I"+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[2].R)
			if exc != nil {
				return void, exc
			}
			i := a[1].I()
			for _, x := range slices.Clone(xs) {
				if _, exc := t.vcall(a[0].R, "add", "(I"+obj+")V", Int(i), Ref(x)); exc != nil {
					return void, exc
				}
				i++
			}
			return Bool(len(xs) > 0), nil
		}),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractList$Itr", &listItr{list: a[0].R, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"listIterator()Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"listIterator(I)Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			i := int(a[1].I())
			if i < 0 || i > n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Index: "+itoa(i))
			}
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, cursor: i, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"subList(II)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.subList(a[0].R, int(a[1].I()), int(a[2].I()))
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.listEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			h, exc := t.listHash(xs)
			return Int(h), exc
		}),
	)

	// The iterators of lists by get and size.
	itr := func(a []Value) *listItr { return a[0].R.native.(*listItr) }
	checkMod := func(t *Thread, it *listItr) *Object {
		if t.modCount(it.list) != it.mod {
			return t.cme()
		}
		return nil
	}
	hasNext := nat(func(t *Thread, a []Value) (Value, *Object) {
		it := itr(a)
		n, exc := t.collSize(it.list)
		return Bool(it.cursor < n), exc
	})
	next := nat(func(t *Thread, a []Value) (Value, *Object) {
		it := itr(a)
		if exc := checkMod(t, it); exc != nil {
			return void, exc
		}
		n, exc := t.collSize(it.list)
		if exc != nil {
			return void, exc
		}
		if it.cursor >= n {
			return void, t.nsee("")
		}
		e, exc := t.listGet(it.list, it.cursor)
		if exc != nil {
			if exc.class.isSubclassOfName("java/lang/IndexOutOfBoundsException") {
				return void, t.cme()
			}
			return void, exc
		}
		it.lastRet = it.cursor
		it.cursor++
		return Ref(e), nil
	})
	remove := nat(func(t *Thread, a []Value) (Value, *Object) {
		it := itr(a)
		if it.lastRet < 0 {
			return void, t.throwNew("java/lang/IllegalStateException", "")
		}
		if exc := checkMod(t, it); exc != nil {
			return void, exc
		}
		if _, exc := t.vcall(it.list, "remove", "(I)"+obj, Int(int32(it.lastRet))); exc != nil {
			return void, exc
		}
		if it.lastRet < it.cursor {
			it.cursor--
		}
		it.lastRet = -1
		it.mod = t.modCount(it.list)
		return void, nil
	})
	defGoClass("java/util/AbstractList$Itr", "", []string{"java/util/Iterator"},
		"hasNext()Z", hasNext, "next()"+obj, next, "remove()V", remove)
	defGoClass("java/util/AbstractList$ListItr", "", []string{"java/util/ListIterator"},
		"hasNext()Z", hasNext, "next()"+obj, next, "remove()V", remove,
		"hasPrevious()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(itr(a).cursor > 0), nil }),
		"previous()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			if exc := checkMod(t, it); exc != nil {
				return void, exc
			}
			if it.cursor <= 0 {
				return void, t.nsee("")
			}
			e, exc := t.listGet(it.list, it.cursor-1)
			if exc != nil {
				return void, exc
			}
			it.cursor--
			it.lastRet = it.cursor
			return Ref(e), nil
		}),
		"nextIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(itr(a).cursor)), nil }),
		"previousIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(itr(a).cursor - 1)), nil }),
		"set("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			if it.lastRet < 0 {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			if exc := checkMod(t, it); exc != nil {
				return void, exc
			}
			_, exc := t.vcall(it.list, "set", "(I"+obj+")"+obj, Int(int32(it.lastRet)), a[1])
			it.mod = t.modCount(it.list)
			return void, exc
		}),
		"add("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			if exc := checkMod(t, it); exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(it.list, "add", "(I"+obj+")V", Int(int32(it.cursor)), a[1]); exc != nil {
				return void, exc
			}
			it.cursor++
			it.lastRet = -1
			it.mod = t.modCount(it.list)
			return void, nil
		}),
	)

	// Sublists: views of a range of a list, by its get, set, add, remove
	// and size.
	sub := func(a []Value) *subListData { return a[0].R.native.(*subListData) }
	subCheck := func(t *Thread, s *subListData) *Object {
		if t.modCount(s.root) != s.mod {
			return t.cme()
		}
		return nil
	}
	defGoClass("java/util/AbstractList$SubList", "java/util/AbstractList", []string{"java/util/RandomAccess"},
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sub(a)
			if exc := subCheck(t, s); exc != nil {
				return void, exc
			}
			return Int(int32(s.size)), nil
		}),
		"get(I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sub(a)
			i := int(a[1].I())
			if i < 0 || i >= s.size {
				return void, t.ioobe(i, s.size)
			}
			if exc := subCheck(t, s); exc != nil {
				return void, exc
			}
			e, exc := t.listGet(s.root, s.offset+i)
			return Ref(e), exc
		}),
		"set(I"+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sub(a)
			i := int(a[1].I())
			if i < 0 || i >= s.size {
				return void, t.ioobe(i, s.size)
			}
			if exc := subCheck(t, s); exc != nil {
				return void, exc
			}
			return t.vcall(s.root, "set", "(I"+obj+")"+obj, Int(int32(s.offset+i)), a[2])
		}),
		"add(I"+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sub(a)
			i := int(a[1].I())
			if i < 0 || i > s.size {
				return void, t.ioobe(i, s.size)
			}
			if exc := subCheck(t, s); exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(s.root, "add", "(I"+obj+")V", Int(int32(s.offset+i)), a[2]); exc != nil {
				return void, exc
			}
			s.size++
			s.mod = t.modCount(s.root)
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"remove(I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sub(a)
			i := int(a[1].I())
			if i < 0 || i >= s.size {
				return void, t.ioobe(i, s.size)
			}
			if exc := subCheck(t, s); exc != nil {
				return void, exc
			}
			v, exc := t.vcall(s.root, "remove", "(I)"+obj, Int(int32(s.offset+i)))
			if exc != nil {
				return void, exc
			}
			s.size--
			s.mod = t.modCount(s.root)
			t.bumpMod(a[0].R)
			return v, nil
		}),
	)

	// ArrayList.
	al := func(a []Value) *arrayList { return a[0].R.native.(*arrayList) }
	alInit := func(t *Thread, a []Value, xs []*Object) { a[0].R.native = &arrayList{a: xs} }
	alNatives := []any{
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { alInit(t, a, nil); return void, nil }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].I()
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal Capacity: "+itoa(n))
			}
			alInit(t, a, make([]*Object, 0, n))
			return void, nil
		}),
		"<init>(" + coll + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			alInit(t, a, slices.Clone(xs))
			return void, nil
		}),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(al(a).a))), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(al(a).a) == 0), nil }),
		"get(I)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := al(a), int(a[1].I())
			if i < 0 || i >= len(l.a) {
				return void, t.ioobe(i, len(l.a))
			}
			return Ref(l.a[i]), nil
		}),
		"getFirst()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			if len(l.a) == 0 {
				return void, t.nsee("")
			}
			return Ref(l.a[0]), nil
		}),
		"getLast()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			if len(l.a) == 0 {
				return void, t.nsee("")
			}
			return Ref(l.a[len(l.a)-1]), nil
		}),
		"set(I" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := al(a), int(a[1].I())
			if i < 0 || i >= len(l.a) {
				return void, t.ioobe(i, len(l.a))
			}
			old := l.a[i]
			l.a[i] = a[2].R
			return Ref(old), nil
		}),
		"add(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			t.bumpMod(a[0].R)
			l.a = append(l.a, a[1].R)
			return Bool(true), nil
		}),
		"addLast(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			t.bumpMod(a[0].R)
			l.a = append(l.a, a[1].R)
			return void, nil
		}),
		"add(I" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := al(a), int(a[1].I())
			if i < 0 || i > len(l.a) {
				return void, t.ioobe(i, len(l.a))
			}
			t.bumpMod(a[0].R)
			l.a = slices.Insert(l.a, i, a[2].R)
			return void, nil
		}),
		"addFirst(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			t.bumpMod(a[0].R)
			l.a = slices.Insert(l.a, 0, a[1].R)
			return void, nil
		}),
		"remove(I)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := al(a), int(a[1].I())
			if i < 0 || i >= len(l.a) {
				return void, t.ioobe(i, len(l.a))
			}
			t.bumpMod(a[0].R)
			old := l.a[i]
			l.a = slices.Delete(l.a, i, i+1)
			return Ref(old), nil
		}),
		"removeFirst()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			if len(l.a) == 0 {
				return void, t.nsee("")
			}
			t.bumpMod(a[0].R)
			old := l.a[0]
			l.a = slices.Delete(l.a, 0, 1)
			return Ref(old), nil
		}),
		"removeLast()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			if len(l.a) == 0 {
				return void, t.nsee("")
			}
			t.bumpMod(a[0].R)
			old := l.a[len(l.a)-1]
			l.a = l.a[:len(l.a)-1]
			return Ref(old), nil
		}),
		"remove(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			i, exc := t.indexIn(l.a, a[1].R)
			if exc != nil || i < 0 {
				return Bool(false), exc
			}
			t.bumpMod(a[0].R)
			l.a = slices.Delete(l.a, i, i+1)
			return Bool(true), nil
		}),
		"removeRange(II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, from, to := al(a), int(a[1].I()), int(a[2].I())
			if from > to {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "From Index: "+itoa(from)+" > To Index: "+itoa(to))
			}
			if from < 0 || to > len(l.a) {
				return void, t.ioobe(max(-from, to), len(l.a))
			}
			t.bumpMod(a[0].R)
			l.a = slices.Delete(l.a, from, to)
			return void, nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			t.bumpMod(a[0].R)
			clear(l.a)
			l.a = l.a[:0]
			return void, nil
		}),
		"addAll(" + coll + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			l := al(a)
			t.bumpMod(a[0].R)
			l.a = append(l.a, slices.Clone(xs)...)
			return Bool(len(xs) > 0), nil
		}),
		"addAll(I" + coll + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := al(a), int(a[1].I())
			if i < 0 || i > len(l.a) {
				return void, t.ioobe(i, len(l.a))
			}
			xs, exc := t.elems(a[2].R)
			if exc != nil {
				return void, exc
			}
			t.bumpMod(a[0].R)
			l.a = slices.Insert(l.a, i, slices.Clone(xs)...)
			return Bool(len(xs) > 0), nil
		}),
		"contains(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.indexIn(al(a).a, a[1].R)
			return Bool(i >= 0), exc
		}),
		"indexOf(" + obj + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.indexIn(al(a).a, a[1].R)
			return Int(int32(i)), exc
		}),
		"lastIndexOf(" + obj + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs := al(a).a
			for i := len(xs) - 1; i >= 0; i-- {
				eq, exc := t.equals(a[1].R, xs[i])
				if exc != nil {
					return void, exc
				}
				if eq {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"toArray()" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(al(a).a), nil }),
		"toArray(" + objs + ")" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(al(a).a, a[1].R) }),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/ArrayList$Itr", &listItr{list: a[0].R, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"listIterator()Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"listIterator(I)Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			i := int(a[1].I())
			if i < 0 || i > len(al(a).a) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Index: "+itoa(i))
			}
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, cursor: i, lastRet: -1, mod: t.modCount(a[0].R)})), nil
		}),
		"subList(II)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.subList(a[0].R, int(a[1].I()), int(a[2].I()))
		}),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.listEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.listHash(al(a).a)
			return Int(h), exc
		}),
		"clone()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := cloneObject(a[0].R)
			if s := t.vm.modCountSlot(o.class); s >= 0 {
				o.fields[s] = Int(0)
			}
			return Ref(o), nil
		}),
		"ensureCapacity(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"trimToSize()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"forEach(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			l := al(a)
			mod := t.modCount(a[0].R)
			n := len(l.a)
			for i := 0; i < n && t.modCount(a[0].R) == mod; i++ {
				if exc := t.accept(a[1].R, l.a[i]); exc != nil {
					return void, exc
				}
			}
			if t.modCount(a[0].R) != mod {
				return void, t.cme()
			}
			return void, nil
		}),
		"removeIf(Ljava/util/function/Predicate;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			l := al(a)
			mod := t.modCount(a[0].R)
			var remove []bool
			any := false
			for _, e := range l.a {
				r, exc := t.test(a[1].R, e)
				if exc != nil {
					return void, exc
				}
				remove = append(remove, r)
				any = any || r
			}
			if t.modCount(a[0].R) != mod {
				return void, t.cme()
			}
			if !any {
				return Bool(false), nil
			}
			kept := l.a[:0]
			for i, e := range l.a {
				if !remove[i] {
					kept = append(kept, e)
				}
			}
			clear(l.a[len(kept):])
			l.a = kept
			t.bumpMod(a[0].R)
			return Bool(true), nil
		}),
		"removeAll(" + coll + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.batchRemove(a[0].R, a[1].R, false)
		}),
		"retainAll(" + coll + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.batchRemove(a[0].R, a[1].R, true)
		}),
		"replaceAll(Ljava/util/function/UnaryOperator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			l := al(a)
			for i, e := range l.a {
				r, exc := t.apply(a[1].R, e)
				if exc != nil {
					return void, exc
				}
				l.a[i] = r
			}
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"sort(Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := al(a)
			mod := t.modCount(a[0].R)
			if exc := t.sortObjects(l.a, t.comparator(a[1].R)); exc != nil {
				return void, exc
			}
			if t.modCount(a[0].R) != mod {
				return void, t.cme()
			}
			t.bumpMod(a[0].R)
			return void, nil
		}),
	}
	reg("java/util/ArrayList", alNatives...)
	reg("java/util/LinkedList", alNatives...)
	reg("java/util/ArrayDeque", alNatives...)
	// ArrayList's iterator, by its payload.
	defGoClass("java/util/ArrayList$Itr", "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			return Bool(it.cursor != len(it.list.native.(*arrayList).a)), nil
		}),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			if exc := checkMod(t, it); exc != nil {
				return void, exc
			}
			xs := it.list.native.(*arrayList).a
			if it.cursor >= len(xs) {
				return void, t.nsee("")
			}
			it.lastRet = it.cursor
			it.cursor++
			return Ref(xs[it.lastRet]), nil
		}),
		"remove()V", remove,
		"forEachRemaining(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := itr(a)
			for {
				xs := it.list.native.(*arrayList).a
				if it.cursor >= len(xs) {
					return void, nil
				}
				if exc := checkMod(t, it); exc != nil {
					return void, exc
				}
				e := xs[it.cursor]
				it.lastRet = it.cursor
				it.cursor++
				if exc := t.accept(a[1].R, e); exc != nil {
					return void, exc
				}
			}
		}),
	)

	// Arrays.asList and the immutable lists.
	fl := func(a []Value) *fixedList { return a[0].R.native.(*fixedList) }
	fixedMethods := func(name string, extra ...any) {
		methods := []any{
			"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(fl(a).a))), nil }),
			"get(I)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
				l, i := fl(a), int(a[1].I())
				if i < 0 || i >= len(l.a) {
					return void, t.ioobe(i, len(l.a))
				}
				return Ref(l.a[i]), nil
			}),
			"set(I" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
				l, i := fl(a), int(a[1].I())
				if l.readOnly {
					return void, t.uoe()
				}
				if i < 0 || i >= len(l.a) {
					return void, t.aioobe(int32(i), len(l.a))
				}
				old := l.a[i]
				l.a[i] = a[2].R
				return Ref(old), nil
			}),
			"toArray()" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(fl(a).a), nil }),
			"toArray(" + objs + ")" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(fl(a).a, a[1].R) }),
			"contains(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				i, exc := t.indexIn(fl(a).a, a[1].R)
				return Bool(i >= 0), exc
			}),
			"indexOf(" + obj + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				i, exc := t.indexIn(fl(a).a, a[1].R)
				return Int(int32(i)), exc
			}),
			"sort(Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if fl(a).readOnly {
					return void, t.uoe()
				}
				return void, t.sortObjects(fl(a).a, t.comparator(a[1].R))
			}),
			"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				h, exc := t.listHash(fl(a).a)
				return Int(h), exc
			}),
		}
		defGoClass(name, "java/util/AbstractList", []string{"java/util/RandomAccess", "java/io/Serializable"}, append(methods, extra...)...)
	}
	fixedMethods("java/util/Arrays$ArrayList")
	readOnly := func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }
	fixedMethods("java/util/ImmutableCollections$ListN",
		"add("+obj+")Z", nat(readOnly), "add(I"+obj+")V", nat(readOnly), "remove(I)"+obj, nat(readOnly),
		"remove("+obj+")Z", nat(readOnly), "clear()V", nat(readOnly), "addAll("+coll+")Z", nat(readOnly),
		"removeIf(Ljava/util/function/Predicate;)Z", nat(readOnly), "removeAll("+coll+")Z", nat(readOnly),
		"retainAll("+coll+")Z", nat(readOnly), "replaceAll(Ljava/util/function/UnaryOperator;)V", nat(readOnly))
	reg("java/util/Arrays", "asList("+objs+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		return Ref(t.newFixedList(a[0].R.native.([]*Object), false)), nil
	}))

	// List's default and static methods.
	listOf := func(t *Thread, xs []*Object) (Value, *Object) {
		for _, x := range xs {
			if x == nil {
				return void, t.npe("")
			}
		}
		return Ref(t.newFixedList(xs, true)), nil
	}
	reg("java/util/List",
		"of()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return listOf(t, nil) }),
		"of("+objs+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return listOf(t, slices.Clone(a[0].R.native.([]*Object)))
		}),
		"copyOf("+coll+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			return listOf(t, slices.Clone(xs))
		}),
		"sort(Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs = slices.Clone(xs)
			if exc := t.sortObjects(xs, t.comparator(a[1].R)); exc != nil {
				return void, exc
			}
			return void, t.setAll(a[0].R, xs)
		}),
		"replaceAll(Ljava/util/function/UnaryOperator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			out := make([]*Object, len(xs))
			for i, x := range xs {
				if out[i], exc = t.apply(a[1].R, x); exc != nil {
					return void, exc
				}
			}
			return void, t.setAll(a[0].R, out)
		}),
		"getFirst()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			if n == 0 {
				return void, t.nsee("")
			}
			return t.vcall(a[0].R, "get", "(I)"+obj, Int(0))
		}),
		"getLast()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			if n == 0 {
				return void, t.nsee("")
			}
			return t.vcall(a[0].R, "get", "(I)"+obj, Int(int32(n-1)))
		}),
		"removeFirst()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			if n == 0 {
				return void, t.nsee("")
			}
			return t.vcall(a[0].R, "remove", "(I)"+obj, Int(0))
		}),
		"removeLast()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			if n == 0 {
				return void, t.nsee("")
			}
			return t.vcall(a[0].R, "remove", "(I)"+obj, Int(int32(n-1)))
		}),
		"addFirst("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "add", "(I"+obj+")V", Int(0), a[1])
			return void, exc
		}),
		"addLast("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "add", "("+obj+")Z", a[1])
			return void, exc
		}),
		"reversed()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs = slices.Clone(xs)
			slices.Reverse(xs)
			return Ref(t.newFixedList(xs, true)), nil
		}),
	)
	for n := 1; n <= 10; n++ {
		n := n
		reg("java/util/List", "of("+strings.Repeat(obj, n)+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs := make([]*Object, n)
			for i := range xs {
				xs[i] = a[i].R
			}
			return listOf(t, xs)
		}))
	}

	// Collections.
	reg("java/util/Collections",
		"emptyList()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vm.mustLoad("java/util/Collections").GetStatic("EMPTY_LIST"), nil
		}),
		"singletonList("+obj+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newFixedList([]*Object{a[0].R}, true)), nil
		}),
		"nCopies(I"+obj+")Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[0].I()
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "List length = "+itoa(n))
			}
			xs := make([]*Object, n)
			for i := range xs {
				xs[i] = a[1].R
			}
			return Ref(t.newFixedList(xs, true)), nil
		}),
		"unmodifiableList(Ljava/util/List;)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableList", &wrapped{a[0].R})), nil
		}),
		"unmodifiableCollection("+coll+")"+coll, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableCollection", &wrapped{a[0].R})), nil
		}),
		"synchronizedList(Ljava/util/List;)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"synchronizedCollection("+coll+")"+coll, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"synchronizedSet(Ljava/util/Set;)Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"synchronizedMap(Ljava/util/Map;)Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"checkedList(Ljava/util/List;Ljava/lang/Class;)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"checkedCollection("+coll+"Ljava/lang/Class;)"+coll, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"checkedSet(Ljava/util/Set;Ljava/lang/Class;)Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"checkedMap(Ljava/util/Map;Ljava/lang/Class;Ljava/lang/Class;)Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"sort(Ljava/util/List;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "sort", "(Ljava/util/Comparator;)V", Ref(nil))
			return void, exc
		}),
		"sort(Ljava/util/List;Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "sort", "(Ljava/util/Comparator;)V", a[1])
			return void, exc
		}),
		"reverse(Ljava/util/List;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs = slices.Clone(xs)
			slices.Reverse(xs)
			return void, t.setAll(a[0].R, xs)
		}),
		"shuffle(Ljava/util/List;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs = slices.Clone(xs)
			rand.Shuffle(len(xs), func(i, j int) { xs[i], xs[j] = xs[j], xs[i] })
			return void, t.setAll(a[0].R, xs)
		}),
		"swap(Ljava/util/List;II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := t.vcall(a[0].R, "get", "(I)"+obj, a[1])
			if exc != nil {
				return void, exc
			}
			y, exc := t.vcall(a[0].R, "set", "(I"+obj+")"+obj, a[2], x)
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "set", "(I"+obj+")"+obj, a[1], y)
			return void, exc
		}),
		"rotate(Ljava/util/List;I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil || len(xs) == 0 {
				return void, exc
			}
			n := len(xs)
			d := ((int(a[1].I()) % n) + n) % n
			out := append(slices.Clone(xs[n-d:]), xs[:n-d]...)
			return void, t.setAll(a[0].R, out)
		}),
		"fill(Ljava/util/List;"+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs := make([]*Object, n)
			for i := range xs {
				xs[i] = a[1].R
			}
			return void, t.setAll(a[0].R, xs)
		}),
		"frequency("+coll+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			n := 0
			for _, x := range xs {
				eq, exc := t.equals(a[1].R, x)
				if exc != nil {
					return void, exc
				}
				if eq {
					n++
				}
			}
			return Int(int32(n)), nil
		}),
		"disjoint("+coll+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			for _, x := range xs {
				ok, exc := t.contains(a[1].R, x)
				if exc != nil || ok {
					return Bool(false), exc
				}
			}
			return Bool(true), nil
		}),
		"addAll("+coll+objs+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			changed := false
			for _, x := range a[1].R.native.([]*Object) {
				v, exc := t.vcall(a[0].R, "add", "("+obj+")Z", Ref(x))
				if exc != nil {
					return void, exc
				}
				changed = changed || v.Z()
			}
			return Bool(changed), nil
		}),
		"max("+coll+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.extreme(a[0].R, nil, 1) }),
		"min("+coll+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.extreme(a[0].R, nil, -1) }),
		"max("+coll+"Ljava/util/Comparator;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.extreme(a[0].R, a[1].R, 1) }),
		"min("+coll+"Ljava/util/Comparator;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return t.extreme(a[0].R, a[1].R, -1) }),
		"binarySearch(Ljava/util/List;"+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.listBinarySearch(a[0].R, a[1].R, nil)
		}),
		"binarySearch(Ljava/util/List;"+obj+"Ljava/util/Comparator;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.listBinarySearch(a[0].R, a[1].R, a[2].R)
		}),
		"emptyIterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(t.newFixedList(nil, true), "iterator", "()Ljava/util/Iterator;")
		}),
		"emptyListIterator()Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(t.newFixedList(nil, true), "listIterator", "()Ljava/util/ListIterator;")
		}),
		"replaceAll(Ljava/util/List;"+obj+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			xs = slices.Clone(xs)
			changed := false
			for i, x := range xs {
				eq, exc := t.equals(a[1].R, x)
				if exc != nil {
					return void, exc
				}
				if eq {
					xs[i] = a[2].R
					changed = true
				}
			}
			return Bool(changed), t.setAll(a[0].R, xs)
		}),
		"copy(Ljava/util/List;Ljava/util/List;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			src, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			n, exc := t.collSize(a[0].R)
			if exc != nil {
				return void, exc
			}
			if len(src) > n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Source does not fit in dest")
			}
			for i, x := range src {
				if _, exc := t.vcall(a[0].R, "set", "(I"+obj+")"+obj, Int(int32(i)), Ref(x)); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
	)

	// Unmodifiable views.
	wr := func(a []Value) *Object { return a[0].R.native.(*wrapped).o }
	delegate := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(wr(a), name, desc, a[1:]...)
		})
	}
	ro := nat(readOnly)
	unmodColl := []any{
		"size()I", delegate("size", "()I"),
		"isEmpty()Z", delegate("isEmpty", "()Z"),
		"contains(" + obj + ")Z", delegate("contains", "("+obj+")Z"),
		"containsAll(" + coll + ")Z", delegate("containsAll", "("+coll+")Z"),
		"toArray()" + objs, delegate("toArray", "()"+objs),
		"toArray(" + objs + ")" + objs, delegate("toArray", "("+objs+")"+objs),
		"toString()Ljava/lang/String;", delegate("toString", "()Ljava/lang/String;"),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			it, exc := t.vcall(wr(a), "iterator", "()Ljava/util/Iterator;")
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableIterator", &wrapped{it.R})), nil
		}),
		"add(" + obj + ")Z", ro, "remove(" + obj + ")Z", ro, "addAll(" + coll + ")Z", ro, "removeAll(" + coll + ")Z", ro,
		"retainAll(" + coll + ")Z", ro, "clear()V", ro, "removeIf(Ljava/util/function/Predicate;)Z", ro,
	}
	defGoClass("java/util/Collections$UnmodifiableCollection", "", []string{"java/util/Collection", "java/io/Serializable"}, unmodColl...)
	unmodSet := append(slices.Clone(unmodColl),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			return t.vcall(wr(a), "equals", "("+obj+")Z", a[1])
		}),
		"hashCode()I", delegate("hashCode", "()I"))
	defGoClass("java/util/Collections$UnmodifiableSet", "", []string{"java/util/Set", "java/io/Serializable"}, unmodSet...)
	// sortedView wraps a SortedSet view of the wrapped set.
	const sset = "java/util/Collections$UnmodifiableSortedSet"
	sortedView := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(wr(a), name, desc, a[1:]...)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(sset, &wrapped{v.R})), nil
		})
	}
	defGoClass(sset, "", []string{"java/util/SortedSet", "java/io/Serializable"}, append(slices.Clone(unmodSet),
		"comparator()Ljava/util/Comparator;", delegate("comparator", "()Ljava/util/Comparator;"),
		"first()"+obj, delegate("first", "()"+obj),
		"last()"+obj, delegate("last", "()"+obj),
		"subSet("+obj+obj+")Ljava/util/SortedSet;", sortedView("subSet", "("+obj+obj+")Ljava/util/SortedSet;"),
		"headSet("+obj+")Ljava/util/SortedSet;", sortedView("headSet", "("+obj+")Ljava/util/SortedSet;"),
		"tailSet("+obj+")Ljava/util/SortedSet;", sortedView("tailSet", "("+obj+")Ljava/util/SortedSet;"),
		"removeFirst()"+obj, ro, "removeLast()"+obj, ro, "addFirst("+obj+")V", ro, "addLast("+obj+")V", ro)...)
	defGoClass("java/util/Collections$UnmodifiableList", "", []string{"java/util/List", "java/util/RandomAccess", "java/io/Serializable"}, append(slices.Clone(unmodColl),
		"get(I)"+obj, delegate("get", "(I)"+obj),
		"indexOf("+obj+")I", delegate("indexOf", "("+obj+")I"),
		"lastIndexOf("+obj+")I", delegate("lastIndexOf", "("+obj+")I"),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			return t.vcall(wr(a), "equals", "("+obj+")Z", a[1])
		}),
		"hashCode()I", delegate("hashCode", "()I"),
		"listIterator()Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, lastRet: -1})), nil
		}),
		"listIterator(I)Ljava/util/ListIterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractList$ListItr", &listItr{list: a[0].R, cursor: int(a[1].I()), lastRet: -1})), nil
		}),
		"subList(II)Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.vcall(wr(a), "subList", "(II)Ljava/util/List;", a[1], a[2])
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableList", &wrapped{s.R})), nil
		}),
		"set(I"+obj+")"+obj, ro, "add(I"+obj+")V", ro, "remove(I)"+obj, ro, "addAll(I"+coll+")Z", ro,
		"sort(Ljava/util/Comparator;)V", ro, "replaceAll(Ljava/util/function/UnaryOperator;)V", ro)...)
	defGoClass("java/util/Collections$UnmodifiableIterator", "", []string{"java/util/Iterator"},
		"hasNext()Z", delegate("hasNext", "()Z"),
		"next()"+obj, delegate("next", "()"+obj),
		"remove()V", ro)
}

// wrapped is the payload of a view of another object.
type wrapped struct{ o *Object }

// subListData is a sublist's payload.
type subListData struct {
	root         *Object
	offset, size int
	mod          int32
}

func (t *Thread) subList(o *Object, from, to int) (Value, *Object) {
	n, exc := t.collSize(o)
	if exc != nil {
		return void, exc
	}
	switch {
	case from < 0:
		return void, t.throwNew("java/lang/IndexOutOfBoundsException", "fromIndex = "+itoa(from))
	case to > n:
		return void, t.throwNew("java/lang/IndexOutOfBoundsException", "toIndex = "+itoa(to))
	case from > to:
		return void, t.throwNew("java/lang/IllegalArgumentException", "fromIndex("+itoa(from)+") > toIndex("+itoa(to)+")")
	}
	root := o
	if s, ok := o.native.(*subListData); ok {
		root, from = s.root, from+s.offset
	}
	sl := t.vm.newGo("java/util/AbstractList$SubList", &subListData{root: root, offset: from, size: to - from, mod: t.modCount(root)})
	return Ref(sl), nil
}

// setAll sets a list's elements to xs, as a list iterator's set.
func (t *Thread) setAll(list *Object, xs []*Object) *Object {
	switch p := list.native.(type) {
	case *arrayList:
		if len(p.a) == len(xs) {
			copy(p.a, xs)
			t.bumpMod(list)
			return nil
		}
	case *fixedList:
		if p.readOnly {
			return t.uoe()
		}
		copy(p.a, xs)
		return nil
	}
	for i, x := range xs {
		if _, exc := t.vcall(list, "set", "(ILjava/lang/Object;)Ljava/lang/Object;", Int(int32(i)), Ref(x)); exc != nil {
			return exc
		}
	}
	return nil
}

// batchRemove is ArrayList.removeAll (or retainAll if retain).
func (t *Thread) batchRemove(list, c *Object, retain bool) (Value, *Object) {
	if c == nil {
		return void, t.npe("")
	}
	l := list.native.(*arrayList)
	kept := make([]*Object, 0, len(l.a))
	for _, e := range l.a {
		in, exc := t.contains(c, e)
		if exc != nil {
			return void, exc
		}
		if in == retain {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(l.a) {
		return Bool(false), nil
	}
	l.a = kept
	t.bumpMod(list)
	return Bool(true), nil
}

func (t *Thread) extreme(c, cmp *Object, sign int32) (Value, *Object) {
	xs, exc := t.elems(c)
	if exc != nil {
		return void, exc
	}
	if len(xs) == 0 {
		return void, t.nsee("")
	}
	compare := t.comparator(cmp)
	best := xs[0]
	for _, x := range xs[1:] {
		r, exc := compare(x, best)
		if exc != nil {
			return void, exc
		}
		if r*sign > 0 {
			best = x
		}
	}
	return Ref(best), nil
}

func (t *Thread) listBinarySearch(list, key, cmp *Object) (Value, *Object) {
	xs, exc := t.elems(list)
	if exc != nil {
		return void, exc
	}
	compare := t.comparator(cmp)
	lo, hi := 0, len(xs)-1
	for lo <= hi {
		mid := int(uint(lo+hi) >> 1)
		r, exc := compare(xs[mid], key)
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
}

// AbstractSequentialList: the positional operations by listIterator(int).
func init() {
	const (
		obj = "Ljava/lang/Object;"
		li  = "(I)Ljava/util/ListIterator;"
	)
	seq := "java/util/AbstractSequentialList"
	// at returns a list iterator at index i, which has a next element.
	at := func(t *Thread, list *Object, i int32) (*Object, *Object) {
		it, exc := t.vcall(list, "listIterator", li, Int(i))
		if exc != nil {
			return nil, exc
		}
		return it.R, nil
	}
	next := func(t *Thread, it *Object, i int32) (Value, *Object) {
		v, exc := t.vcall(it, "next", "()"+obj)
		if exc != nil && exc.class.isSubclassOfName("java/util/NoSuchElementException") {
			return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Index: "+itoa(int(i)))
		}
		return v, exc
	}
	reg(seq,
		"iterator()Ljava/util/Iterator;", Native(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "listIterator", "()Ljava/util/ListIterator;")
		}),
		"get(I)"+obj, Native(func(t *Thread, a []Value) (Value, *Object) {
			it, exc := at(t, a[0].R, a[1].I())
			if exc != nil {
				return void, exc
			}
			return next(t, it, a[1].I())
		}),
		"set(I"+obj+")"+obj, Native(func(t *Thread, a []Value) (Value, *Object) {
			it, exc := at(t, a[0].R, a[1].I())
			if exc != nil {
				return void, exc
			}
			old, exc := next(t, it, a[1].I())
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(it, "set", "("+obj+")V", a[2])
			return old, exc
		}),
		"add(I"+obj+")V", Native(func(t *Thread, a []Value) (Value, *Object) {
			it, exc := at(t, a[0].R, a[1].I())
			if exc != nil {
				return void, exc
			}
			return t.vcall(it, "add", "("+obj+")V", a[2])
		}),
		"remove(I)"+obj, Native(func(t *Thread, a []Value) (Value, *Object) {
			it, exc := at(t, a[0].R, a[1].I())
			if exc != nil {
				return void, exc
			}
			old, exc := next(t, it, a[1].I())
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(it, "remove", "()V")
			return old, exc
		}),
		"addAll(ILjava/util/Collection;)Z", Native(func(t *Thread, a []Value) (Value, *Object) {
			es, exc := t.elems(a[2].R)
			if exc != nil {
				return void, exc
			}
			it, exc := at(t, a[0].R, a[1].I())
			if exc != nil {
				return void, exc
			}
			for _, e := range es {
				if _, exc := t.vcall(it, "add", "("+obj+")V", Ref(e)); exc != nil {
					return void, exc
				}
			}
			return Bool(len(es) > 0), nil
		}),
	)
}
