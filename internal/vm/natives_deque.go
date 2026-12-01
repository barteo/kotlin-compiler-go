package vm

import (
	"slices"
)

// pqueue is the payload of a PriorityQueue: Java's binary heap, so that
// iteration order and toString are Java's.
type pqueue struct {
	q   []*Object
	cmp *Object
	mod int
}

func (t *Thread) siftUp(p *pqueue, k int, x *Object) *Object {
	compare := t.comparator(p.cmp)
	for k > 0 {
		parent := (k - 1) >> 1
		e := p.q[parent]
		c, exc := compare(x, e)
		if exc != nil {
			return exc
		}
		if c >= 0 {
			break
		}
		p.q[k] = e
		k = parent
	}
	p.q[k] = x
	return nil
}

func (t *Thread) siftDown(p *pqueue, k int, x *Object) *Object {
	compare := t.comparator(p.cmp)
	n := len(p.q)
	half := n >> 1
	for k < half {
		child := k<<1 + 1
		c := p.q[child]
		if right := child + 1; right < n {
			r, exc := compare(c, p.q[right])
			if exc != nil {
				return exc
			}
			if r > 0 {
				child = right
				c = p.q[child]
			}
		}
		r, exc := compare(x, c)
		if exc != nil {
			return exc
		}
		if r <= 0 {
			break
		}
		p.q[k] = c
		k = child
	}
	p.q[k] = x
	return nil
}

func (t *Thread) pqOffer(p *pqueue, x *Object) *Object {
	if x == nil {
		return t.npe("")
	}
	p.mod++
	p.q = append(p.q, nil)
	if len(p.q) == 1 {
		if p.cmp == nil {
			// Java checks the element is Comparable.
			if _, exc := t.comparator(nil)(x, x); exc != nil {
				p.q = p.q[:0]
				return exc
			}
		}
		p.q[0] = x
		return nil
	}
	return t.siftUp(p, len(p.q)-1, x)
}

func (t *Thread) pqRemoveAt(p *pqueue, i int) *Object {
	p.mod++
	s := len(p.q) - 1
	if s == i {
		p.q = p.q[:s]
		return nil
	}
	moved := p.q[s]
	p.q = p.q[:s]
	if exc := t.siftDown(p, i, moved); exc != nil {
		return exc
	}
	if p.q[i] == moved {
		return t.siftUp(p, i, moved)
	}
	return nil
}

func (t *Thread) pqPoll(p *pqueue) (*Object, *Object) {
	if len(p.q) == 0 {
		return nil, nil
	}
	r := p.q[0]
	p.mod++
	s := len(p.q) - 1
	x := p.q[s]
	p.q = p.q[:s]
	if s > 0 {
		if exc := t.siftDown(p, 0, x); exc != nil {
			return nil, exc
		}
	}
	return r, nil
}

// heapify is PriorityQueue.heapify.
func (t *Thread) heapify(p *pqueue) *Object {
	for i := len(p.q)>>1 - 1; i >= 0; i-- {
		if exc := t.siftDown(p, i, p.q[i]); exc != nil {
			return exc
		}
	}
	return nil
}

type pqIter struct {
	p       *pqueue
	cursor  int
	lastRet int
	mod     int
}

type descItr struct {
	list    *Object
	cursor  int // the index next returns
	lastRet int
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		coll = "Ljava/util/Collection;"
	)
	// The deque operations of LinkedList and ArrayDeque, on their
	// ArrayList payload; ArrayDeque rejects nulls.
	l := func(a []Value) *arrayList { return a[0].R.native.(*arrayList) }
	deque := func(class string, nullOK bool) {
		check := func(t *Thread, x *Object) *Object {
			if x == nil && !nullOK {
				return t.npe("")
			}
			return nil
		}
		addAt := func(first bool) func(t *Thread, a []Value) *Object {
			return func(t *Thread, a []Value) *Object {
				if exc := check(t, a[1].R); exc != nil {
					return exc
				}
				d := l(a)
				if first {
					d.a = slices.Insert(d.a, 0, a[1].R)
				} else {
					d.a = append(d.a, a[1].R)
				}
				t.bumpMod(a[0].R)
				return nil
			}
		}
		addFirst, addLast := addAt(true), addAt(false)
		take := func(last, remove, throw bool) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				d := l(a)
				if len(d.a) == 0 {
					if throw {
						return void, t.nsee("")
					}
					return void, nil
				}
				i := 0
				if last {
					i = len(d.a) - 1
				}
				x := d.a[i]
				if remove {
					d.a = slices.Delete(d.a, i, i+1)
					t.bumpMod(a[0].R)
				}
				return Ref(x), nil
			})
		}
		occurrence := func(last bool) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				d := l(a)
				for k := range d.a {
					i := k
					if last {
						i = len(d.a) - 1 - k
					}
					eq, exc := t.keyEq(a[1].R, d.a[i])
					if exc != nil {
						return void, exc
					}
					if eq {
						d.a = slices.Delete(d.a, i, i+1)
						t.bumpMod(a[0].R)
						return Bool(true), nil
					}
				}
				return Bool(false), nil
			})
		}
		void1 := func(f func(t *Thread, a []Value) *Object) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) { return void, f(t, a) })
		}
		true1 := func(f func(t *Thread, a []Value) *Object) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				if exc := f(t, a); exc != nil {
					return void, exc
				}
				return Bool(true), nil
			})
		}
		reg(class,
			"addFirst("+obj+")V", void1(addFirst),
			"addLast("+obj+")V", void1(addLast),
			"push("+obj+")V", void1(addFirst),
			"add("+obj+")Z", true1(addLast),
			"offer("+obj+")Z", true1(addLast),
			"offerFirst("+obj+")Z", true1(addFirst),
			"offerLast("+obj+")Z", true1(addLast),
			"getFirst()"+obj, take(false, false, true),
			"getLast()"+obj, take(true, false, true),
			"element()"+obj, take(false, false, true),
			"peek()"+obj, take(false, false, false),
			"peekFirst()"+obj, take(false, false, false),
			"peekLast()"+obj, take(true, false, false),
			"poll()"+obj, take(false, true, false),
			"pollFirst()"+obj, take(false, true, false),
			"pollLast()"+obj, take(true, true, false),
			"pop()"+obj, take(false, true, true),
			"remove()"+obj, take(false, true, true),
			"removeFirst()"+obj, take(false, true, true),
			"removeLast()"+obj, take(true, true, true),
			"removeFirstOccurrence("+obj+")Z", occurrence(false),
			"removeLastOccurrence("+obj+")Z", occurrence(true),
			"descendingIterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Ref(t.vm.newGo("java/util/LinkedList$DescendingIterator", &descItr{a[0].R, len(l(a).a) - 1, -1})), nil
			}),
			"clone()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
				o := cloneObject(a[0].R)
				o.native = &arrayList{a: slices.Clone(l(a).a)}
				return Ref(o), nil
			}),
			"clone()L"+class+";", nat(func(t *Thread, a []Value) (Value, *Object) {
				o := cloneObject(a[0].R)
				o.native = &arrayList{a: slices.Clone(l(a).a)}
				return Ref(o), nil
			}),
		)
		if !nullOK {
			reg(class,
				"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
					a[0].R.native = &arrayList{}
					return void, nil
				}),
				"<init>("+coll+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
					xs, exc := t.elems(a[1].R)
					if exc != nil {
						return void, exc
					}
					for _, x := range xs {
						if x == nil {
							return void, t.npe("")
						}
					}
					a[0].R.native = &arrayList{a: slices.Clone(xs)}
					return void, nil
				}),
				"addAll("+coll+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
					xs, exc := t.elems(a[1].R)
					if exc != nil {
						return void, exc
					}
					for _, x := range xs {
						if x == nil {
							return void, t.npe("")
						}
					}
					l(a).a = append(l(a).a, xs...)
					return Bool(len(xs) > 0), nil
				}),
			)
		}
	}
	deque("java/util/LinkedList", true)
	deque("java/util/ArrayDeque", false)
	reg("java/util/AbstractSequentialList", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	reg("java/util/AbstractQueue", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	di := func(a []Value) *descItr { return a[0].R.native.(*descItr) }
	defGoClass("java/util/LinkedList$DescendingIterator", "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(di(a).cursor >= 0), nil }),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := di(a)
			xs := it.list.native.(*arrayList).a
			if it.cursor < 0 || it.cursor >= len(xs) {
				return void, t.nsee("")
			}
			it.lastRet = it.cursor
			it.cursor--
			return Ref(xs[it.lastRet]), nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := di(a)
			if it.lastRet < 0 {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			d := it.list.native.(*arrayList)
			d.a = slices.Delete(d.a, it.lastRet, it.lastRet+1)
			it.lastRet = -1
			return void, nil
		}),
	)

	// PriorityQueue.
	pq := func(a []Value) *pqueue { return a[0].R.native.(*pqueue) }
	initPQ := func(t *Thread, a []Value, cmp *Object, xs []*Object) *Object {
		p := &pqueue{cmp: cmp, q: slices.Clone(xs)}
		a[0].R.native = p
		for _, x := range xs {
			if x == nil {
				return t.npe("")
			}
		}
		return t.heapify(p)
	}
	fromColl := func(t *Thread, a []Value) (Value, *Object) {
		var cmp *Object
		c := a[1].R
		if c == nil {
			return void, t.npe("")
		}
		if p, ok := c.native.(*pqueue); ok {
			cmp = p.cmp
		} else if c.class.SubclassOf(t.vm.mustLoad("java/util/SortedSet")) {
			r, exc := t.vcall(c, "comparator", "()Ljava/util/Comparator;")
			if exc != nil {
				return void, exc
			}
			cmp = r.R
		}
		xs, exc := t.elems(c)
		if exc != nil {
			return void, exc
		}
		return void, initPQ(t, a, cmp, xs)
	}
	reg("java/util/PriorityQueue",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, initPQ(t, a, nil, nil) }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 1 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			return void, initPQ(t, a, nil, nil)
		}),
		"<init>(Ljava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, initPQ(t, a, a[1].R, nil) }),
		"<init>(ILjava/util/Comparator;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 1 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			return void, initPQ(t, a, a[2].R, nil)
		}),
		"<init>("+coll+")V", nat(fromColl),
		"<init>(Ljava/util/PriorityQueue;)V", nat(fromColl),
		"<init>(Ljava/util/SortedSet;)V", nat(fromColl),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(pq(a).q))), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(pq(a).q) == 0), nil }),
		"comparator()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pq(a).cmp), nil }),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), t.pqOffer(pq(a), a[1].R) }),
		"offer("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), t.pqOffer(pq(a), a[1].R) }),
		"peek()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if len(pq(a).q) == 0 {
				return void, nil
			}
			return Ref(pq(a).q[0]), nil
		}),
		"element()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if len(pq(a).q) == 0 {
				return void, t.nsee("")
			}
			return Ref(pq(a).q[0]), nil
		}),
		"poll()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := t.pqPoll(pq(a))
			return Ref(x), exc
		}),
		"remove()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if len(pq(a).q) == 0 {
				return void, t.nsee("")
			}
			x, exc := t.pqPoll(pq(a))
			return Ref(x), exc
		}),
		"remove("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pq(a)
			for i, x := range p.q {
				eq, exc := t.keyEq(a[1].R, x)
				if exc != nil {
					return void, exc
				}
				if eq && a[1].R != nil {
					return Bool(true), t.pqRemoveAt(p, i)
				}
			}
			return Bool(false), nil
		}),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.indexIn(pq(a).q, a[1].R)
			return Bool(i >= 0 && a[1].R != nil), exc
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			pq(a).q = nil
			pq(a).mod++
			return void, nil
		}),
		"toArray()[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(pq(a).q), nil }),
		"toArray([Ljava/lang/Object;)[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(pq(a).q, a[1].R) }),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/PriorityQueue$Itr", &pqIter{p: pq(a), lastRet: -1, mod: pq(a).mod})), nil
		}),
		"forEach(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pq(a)
			mod := p.mod
			for _, x := range slices.Clone(p.q) {
				if exc := t.accept(a[1].R, x); exc != nil {
					return void, exc
				}
			}
			if p.mod != mod {
				return void, t.cme()
			}
			return void, nil
		}),
		"removeIf(Ljava/util/function/Predicate;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pq(a)
			var keep []*Object
			for _, x := range p.q {
				ok, exc := t.test(a[1].R, x)
				if exc != nil {
					return void, exc
				}
				if !ok {
					keep = append(keep, x)
				}
			}
			if len(keep) == len(p.q) {
				return Bool(false), nil
			}
			p.q = keep
			p.mod++
			return Bool(true), t.heapify(p)
		}),
	)
	pi := func(a []Value) *pqIter { return a[0].R.native.(*pqIter) }
	defGoClass("java/util/PriorityQueue$Itr", "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(pi(a).cursor < len(pi(a).p.q)), nil }),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := pi(a)
			if it.mod != it.p.mod {
				return void, t.cme()
			}
			if it.cursor >= len(it.p.q) {
				return void, t.nsee("")
			}
			it.lastRet = it.cursor
			it.cursor++
			return Ref(it.p.q[it.lastRet]), nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := pi(a)
			if it.lastRet < 0 {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			if it.mod != it.p.mod {
				return void, t.cme()
			}
			exc := t.pqRemoveAt(it.p, it.lastRet)
			it.cursor = it.lastRet
			it.lastRet = -1
			it.mod = it.p.mod
			return void, exc
		}),
	)
}
