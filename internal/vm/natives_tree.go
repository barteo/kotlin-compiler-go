package vm

import (
	"slices"
)

// treeMap holds the mappings of a TreeMap or TreeSet, sorted by key.
// (A sorted slice, not a red-black tree: inserting is linear, which is
// fine for the programs kc run runs.)
type treeMap struct {
	nodes []*hnode
	cmp   *Object // the Comparator, or nil for natural ordering
	mod   int
	isSet bool // a TreeSet's: its views may add keys
	// keyType is an EnumMap's enum class, whose constants alone are keys.
	keyType *Class
	// conc is a ConcurrentSkipListMap's own object, whose monitor locks
	// the map and its views. Its views are the ConcurrentSkipListMap
	// classes, its iterators are weakly consistent (they never throw
	// ConcurrentModificationException) and its entries are immutable
	// snapshots.
	conc *Object
}

// csmPrefix is the prefix of the ConcurrentSkipListMap view classes.
const csmPrefix = "java/util/concurrent/ConcurrentSkipListMap$"

// viewClass is the class of a view of tm: the TreeMap one or, for a
// ConcurrentSkipListMap, its own.
func (tm *treeMap) viewClass(name string) string {
	if tm.conc != nil {
		if name == "NavigableSubMap" {
			name = "SubMap"
		}
		return csmPrefix + name
	}
	return "java/util/TreeMap$" + name
}

// immutableEntry is an AbstractMap.SimpleImmutableEntry of n's mapping.
func (t *Thread) immutableEntry(n *hnode) (*Object, *Object) {
	return t.construct("java/util/AbstractMap$SimpleImmutableEntry", "(Ljava/lang/Object;Ljava/lang/Object;)V", Ref(n.key), Ref(n.val))
}

// treeView is the payload of a TreeMap, a TreeSet and their views: the
// keys of t in a range, ascending or descending. A TreeMap or TreeSet is
// the view of its whole range.
type treeView struct {
	t              *treeMap
	lo, hi         *Object
	hasLo, hasHi   bool
	loIncl, hiIncl bool
	desc           bool
}

func (t *Thread) tcmp(tm *treeMap, x, y *Object) (int32, *Object) {
	if tm.cmp == nil && (x == nil || y == nil) {
		return 0, t.npe("")
	}
	return t.comparator(tm.cmp)(x, y)
}

// bound returns the index of the first node whose key is at least key
// (above false) or greater than key (above true).
func (t *Thread) bound(tm *treeMap, key *Object, above bool) (int, *Object) {
	lo, hi := 0, len(tm.nodes)
	for lo < hi {
		mid := (lo + hi) / 2
		c, exc := t.tcmp(tm, tm.nodes[mid].key, key)
		if exc != nil {
			return 0, exc
		}
		if c < 0 || above && c == 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, nil
}

// find returns the node of key, or nil.
func (t *Thread) tfind(tm *treeMap, key *Object) (int, *hnode, *Object) {
	if len(tm.nodes) == 0 {
		// Java compares the key with itself to check its type.
		_, exc := t.tcmp(tm, key, key)
		return 0, nil, exc
	}
	i, exc := t.bound(tm, key, false)
	if exc != nil || i == len(tm.nodes) {
		return i, nil, exc
	}
	c, exc := t.tcmp(tm, tm.nodes[i].key, key)
	if exc != nil || c != 0 {
		return i, nil, exc
	}
	return i, tm.nodes[i], nil
}

// span returns the view's nodes' indices in t.nodes: [a, b).
func (t *Thread) span(v *treeView) (int, int, *Object) {
	a, b := 0, len(v.t.nodes)
	var exc *Object
	if v.hasLo {
		if a, exc = t.bound(v.t, v.lo, !v.loIncl); exc != nil {
			return 0, 0, exc
		}
	}
	if v.hasHi {
		if b, exc = t.bound(v.t, v.hi, v.hiIncl); exc != nil {
			return 0, 0, exc
		}
	}
	return a, max(a, b), nil
}

// viewNodes returns the view's nodes in its order.
func (t *Thread) viewNodes(v *treeView) ([]*hnode, *Object) {
	a, b, exc := t.span(v)
	if exc != nil {
		return nil, exc
	}
	ns := slices.Clone(v.t.nodes[a:b])
	if v.desc {
		slices.Reverse(ns)
	}
	return ns, nil
}

func (t *Thread) inRange(v *treeView, key *Object) (bool, *Object) {
	if v.hasLo {
		c, exc := t.tcmp(v.t, key, v.lo)
		if exc != nil || c < 0 || c == 0 && !v.loIncl {
			return false, exc
		}
	}
	if v.hasHi {
		c, exc := t.tcmp(v.t, key, v.hi)
		if exc != nil || c > 0 || c == 0 && !v.hiIncl {
			return false, exc
		}
	}
	return true, nil
}

func (t *Thread) tget(v *treeView, key *Object) (*hnode, *Object) {
	ok, exc := t.inRange(v, key)
	if exc != nil || !ok {
		return nil, exc
	}
	_, n, exc := t.tfind(v.t, key)
	return n, exc
}

// tput maps key to val; it returns the old value and whether there was
// a mapping.
func (t *Thread) tput(v *treeView, key, val *Object, onlyIfAbsent bool) (*Object, bool, *Object) {
	ok, exc := t.inRange(v, key)
	if exc != nil {
		return nil, false, exc
	}
	if !ok {
		return nil, false, t.throwNew("java/lang/IllegalArgumentException", "key out of range")
	}
	tm := v.t
	i, n, exc := t.tfind(tm, key)
	if exc != nil {
		return nil, false, exc
	}
	if n != nil {
		old := n.val
		if !onlyIfAbsent || old == nil {
			n.val = val
		}
		return old, true, nil
	}
	tm.nodes = slices.Insert(tm.nodes, i, &hnode{key: key, val: val})
	tm.mod++
	return nil, false, nil
}

func (t *Thread) tremove(v *treeView, key *Object) (*hnode, *Object) {
	ok, exc := t.inRange(v, key)
	if exc != nil || !ok {
		return nil, exc
	}
	i, n, exc := t.tfind(v.t, key)
	if n != nil {
		v.t.nodes = slices.Delete(v.t.nodes, i, i+1)
		v.t.mod++
	}
	return n, exc
}

func (tm *treeMap) removeNode(n *hnode) {
	if i := slices.Index(tm.nodes, n); i >= 0 {
		tm.nodes = slices.Delete(tm.nodes, i, i+1)
		tm.mod++
	}
}

// nav finds the node nearest key in the view: the greatest below it
// (lower, floor) or the least above it (higher, ceiling), in the view's
// order.
func (t *Thread) nav(v *treeView, key *Object, above, incl bool) (*hnode, *Object) {
	if key == nil && v.t.cmp == nil {
		return nil, t.npe("")
	}
	if v.desc {
		above = !above
	}
	a, b, exc := t.span(v)
	if exc != nil {
		return nil, exc
	}
	var i int
	if above {
		// The first node > key (>= if incl).
		if i, exc = t.bound(v.t, key, !incl); exc != nil {
			return nil, exc
		}
		i = max(i, a)
		if i >= b {
			return nil, nil
		}
		return v.t.nodes[i], nil
	}
	// The last node < key (<= if incl).
	if i, exc = t.bound(v.t, key, incl); exc != nil {
		return nil, exc
	}
	i = min(i, b) - 1
	if i < a {
		return nil, nil
	}
	return v.t.nodes[i], nil
}

// end returns the view's first or last node, or nil.
func (t *Thread) end(v *treeView, last bool) (*hnode, *Object) {
	a, b, exc := t.span(v)
	if exc != nil || a == b {
		return nil, exc
	}
	if last != v.desc {
		return v.t.nodes[b-1], nil
	}
	return v.t.nodes[a], nil
}

// sub returns a view of a view: the keys from lo to hi, in its order.
func (v *treeView) sub(lo *Object, hasLo, loIncl bool, hi *Object, hasHi, hiIncl bool) *treeView {
	w := *v
	if v.desc {
		lo, hasLo, loIncl, hi, hasHi, hiIncl = hi, hasHi, hiIncl, lo, hasLo, loIncl
	}
	if hasLo {
		w.lo, w.hasLo, w.loIncl = lo, true, loIncl
	}
	if hasHi {
		w.hi, w.hasHi, w.hiIncl = hi, true, hiIncl
	}
	return &w
}

// treeIter is the payload of a TreeMap's iterators: a snapshot of the
// view's nodes, checked against modification.
type treeIter struct {
	t       *treeMap
	nodes   []*hnode
	i       int
	mod     int
	current *hnode
	kind    byte // 'k', 'v' or 'e'
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		mp   = "Ljava/util/Map;"
		bif  = "Ljava/util/function/BiFunction;"
		ent  = "Ljava/util/Map$Entry;"
		cmpD = "Ljava/util/Comparator;"
		coll = "Ljava/util/Collection;"
	)
	tv := func(a []Value) *treeView { return a[0].R.native.(*treeView) }
	newIter := func(t *Thread, v *treeView, kind byte) (Value, *Object) {
		ns, exc := t.viewNodes(v)
		if exc != nil {
			return void, exc
		}
		return Ref(t.vm.newGo(v.t.viewClass("Iter"), &treeIter{t: v.t, nodes: ns, mod: v.t.mod, kind: kind})), nil
	}
	snapshot := func(t *Thread, v *treeView, n *hnode) Value {
		if n == nil {
			return void
		}
		if v.t.conc != nil {
			e, _ := t.immutableEntry(n)
			return Ref(e)
		}
		return Ref(t.entryObj(&hnode{key: n.key, val: n.val}))
	}
	keyOf := func(n *hnode) Value {
		if n == nil {
			return void
		}
		return Ref(n.key)
	}
	mapView := func(t *Thread, v *treeView) Value {
		return Ref(t.vm.newGo(v.t.viewClass("NavigableSubMap"), v))
	}
	setView := func(t *Thread, v *treeView) Value {
		return Ref(t.vm.newGo(v.t.viewClass("KeySet"), v))
	}
	size := nat(func(t *Thread, a []Value) (Value, *Object) {
		a0, b, exc := t.span(tv(a))
		return Int(int32(b - a0)), exc
	})
	isEmpty := nat(func(t *Thread, a []Value) (Value, *Object) {
		a0, b, exc := t.span(tv(a))
		return Bool(a0 == b), exc
	})
	clearN := nat(func(t *Thread, a []Value) (Value, *Object) {
		v := tv(a)
		a0, b, exc := t.span(v)
		if exc != nil {
			return void, exc
		}
		v.t.nodes = slices.Delete(v.t.nodes, a0, b)
		v.t.mod++
		return void, nil
	})
	comparator := nat(func(t *Thread, a []Value) (Value, *Object) {
		v := tv(a)
		if v.desc {
			c := v.t.cmp
			return Ref(t.vm.newComparator(func(t *Thread, x, y *Object) (int32, *Object) { return t.comparator(c)(y, x) })), nil
		}
		return Ref(v.t.cmp), nil
	})
	noSuch := func(t *Thread) *Object { return t.nsee("") }
	navigation := func(entry bool) []any {
		var out []any
		for _, n := range []struct {
			name        string
			above, incl bool
		}{{"lower", false, false}, {"floor", false, true}, {"ceiling", true, true}, {"higher", true, false}} {
			n := n
			if entry {
				out = append(out, n.name+"Entry("+obj+")"+ent, nat(func(t *Thread, a []Value) (Value, *Object) {
					x, exc := t.nav(tv(a), a[1].R, n.above, n.incl)
					return snapshot(t, tv(a), x), exc
				}), n.name+"Key("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
					x, exc := t.nav(tv(a), a[1].R, n.above, n.incl)
					return keyOf(x), exc
				}))
			} else {
				out = append(out, n.name+"("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
					x, exc := t.nav(tv(a), a[1].R, n.above, n.incl)
					return keyOf(x), exc
				}))
			}
		}
		return out
	}
	poll := func(t *Thread, v *treeView, last bool) (*hnode, *Object) {
		n, exc := t.end(v, last)
		if n != nil {
			v.t.removeNode(n)
		}
		return n, exc
	}

	// The map natives, for TreeMap and its sub-maps.
	mapNatives := []any{
		"size()I", size,
		"isEmpty()Z", isEmpty,
		"clear()V", clearN,
		"comparator()" + cmpD, comparator,
		"containsKey(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			return Bool(n != nil), exc
		}),
		"containsValue(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, exc := t.viewNodes(tv(a))
			if exc != nil {
				return void, exc
			}
			for _, n := range ns {
				if eq, exc := t.keyEq(a[1].R, n.val); exc != nil || eq {
					return Bool(eq), exc
				}
			}
			return Bool(false), nil
		}),
		"get(" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if n == nil {
				return void, exc
			}
			return Ref(n.val), nil
		}),
		"put(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			old, _, exc := t.tput(tv(a), a[1].R, a[2].R, false)
			return Ref(old), exc
		}),
		"putIfAbsent(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			old, _, exc := t.tput(tv(a), a[1].R, a[2].R, true)
			return Ref(old), exc
		}),
		"putAll(" + mp + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			for i, k := range ks {
				if _, _, exc := t.tput(tv(a), k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"remove(" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tremove(tv(a), a[1].R)
			if n == nil {
				return void, exc
			}
			return Ref(n.val), nil
		}),
		"firstKey()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.end(tv(a), false)
			if n == nil && exc == nil {
				exc = noSuch(t)
			}
			return keyOf(n), exc
		}),
		"lastKey()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.end(tv(a), true)
			if n == nil && exc == nil {
				exc = noSuch(t)
			}
			return keyOf(n), exc
		}),
		"firstEntry()" + ent, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.end(tv(a), false)
			return snapshot(t, tv(a), n), exc
		}),
		"lastEntry()" + ent, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.end(tv(a), true)
			return snapshot(t, tv(a), n), exc
		}),
		"pollFirstEntry()" + ent, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := poll(t, tv(a), false)
			return snapshot(t, tv(a), n), exc
		}),
		"pollLastEntry()" + ent, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := poll(t, tv(a), true)
			return snapshot(t, tv(a), n), exc
		}),
		"keySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) { return setView(t, tv(a)), nil }),
		"navigableKeySet()Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) { return setView(t, tv(a)), nil }),
		"descendingKeySet()Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			w := *tv(a)
			w.desc = !w.desc
			return setView(t, &w), nil
		}),
		"values()" + coll, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo(tv(a).t.viewClass("Values"), tv(a))), nil
		}),
		"entrySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo(tv(a).t.viewClass("EntrySet"), tv(a))), nil
		}),
		"descendingMap()Ljava/util/NavigableMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			w := *tv(a)
			w.desc = !w.desc
			return mapView(t, &w), nil
		}),
		"subMap(" + obj + "Z" + obj + "Z)Ljava/util/NavigableMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(a[1].R, true, a[2].Z(), a[3].R, true, a[4].Z())), nil
		}),
		"headMap(" + obj + "Z)Ljava/util/NavigableMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(nil, false, false, a[1].R, true, a[2].Z())), nil
		}),
		"tailMap(" + obj + "Z)Ljava/util/NavigableMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(a[1].R, true, a[2].Z(), nil, false, false)), nil
		}),
		"subMap(" + obj + obj + ")Ljava/util/SortedMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(a[1].R, true, true, a[2].R, true, false)), nil
		}),
		"headMap(" + obj + ")Ljava/util/SortedMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(nil, false, false, a[1].R, true, false)), nil
		}),
		"tailMap(" + obj + ")Ljava/util/SortedMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mapView(t, tv(a).sub(a[1].R, true, true, nil, false, false)), nil
		}),
		"forEach(Ljava/util/function/BiConsumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			ns, exc := t.viewNodes(v)
			if exc != nil {
				return void, exc
			}
			mod := v.t.mod
			for _, n := range ns {
				if _, exc := t.vcall(a[1].R, "accept", "("+obj+obj+")V", Ref(n.key), Ref(n.val)); exc != nil {
					return void, exc
				}
				if v.t.mod != mod && v.t.conc == nil {
					return void, t.cme()
				}
			}
			return void, nil
		}),
		"replaceAll(" + bif + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, exc := t.viewNodes(tv(a))
			if exc != nil {
				return void, exc
			}
			for _, n := range ns {
				nv, exc := t.apply2(a[1].R, n.key, n.val)
				if exc != nil {
					return void, exc
				}
				n.val = nv
			}
			return void, nil
		}),
		"replace(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if n == nil {
				return void, exc
			}
			old := n.val
			n.val = a[2].R
			return Ref(old), nil
		}),
		"replace(" + obj + obj + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if n == nil {
				return Bool(false), exc
			}
			if eq, exc := t.keyEq(n.val, a[2].R); exc != nil || !eq {
				return Bool(false), exc
			}
			n.val = a[3].R
			return Bool(true), nil
		}),
		"computeIfAbsent(" + obj + "Ljava/util/function/Function;)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			if n != nil && n.val != nil {
				return Ref(n.val), nil
			}
			v, exc := t.apply(a[2].R, a[1].R)
			if exc != nil || v == nil {
				return void, exc
			}
			_, _, exc = t.tput(tv(a), a[1].R, v, false)
			return Ref(v), exc
		}),
		"computeIfPresent(" + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if exc != nil || n == nil || n.val == nil {
				return void, exc
			}
			v, exc := t.apply2(a[2].R, a[1].R, n.val)
			if exc != nil {
				return void, exc
			}
			if v == nil {
				tv(a).t.removeNode(n)
				return void, nil
			}
			n.val = v
			return Ref(v), nil
		}),
		"compute(" + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			var old *Object
			if n != nil {
				old = n.val
			}
			v, exc := t.apply2(a[2].R, a[1].R, old)
			if exc != nil {
				return void, exc
			}
			switch {
			case n != nil && v == nil:
				tv(a).t.removeNode(n)
			case n != nil:
				n.val = v
			case v != nil:
				_, _, exc = t.tput(tv(a), a[1].R, v, false)
			}
			return Ref(v), exc
		}),
		"merge(" + obj + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			n, exc := t.tget(tv(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			if n == nil || n.val == nil {
				if n != nil {
					n.val = a[2].R
					return a[2], nil
				}
				_, _, exc = t.tput(tv(a), a[1].R, a[2].R, false)
				return a[2], exc
			}
			v, exc := t.apply2(a[3].R, n.val, a[2].R)
			if exc != nil {
				return void, exc
			}
			if v == nil {
				tv(a).t.removeNode(n)
			} else {
				n.val = v
			}
			return Ref(v), nil
		}),
		"putFirst(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"putLast(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
	}
	mapNatives = append(mapNatives, navigation(true)...)
	cloneTree := func(t *Thread, a []Value) (Value, *Object) {
		v := tv(a)
		ns, exc := t.viewNodes(&treeView{t: v.t})
		if exc != nil {
			return void, exc
		}
		for i, n := range ns {
			ns[i] = &hnode{key: n.key, val: n.val}
		}
		o := cloneObject(a[0].R)
		o.native = &treeView{t: &treeMap{nodes: ns, cmp: v.t.cmp, isSet: v.t.isSet}}
		return Ref(o), nil
	}
	newTree := func(o *Object, cmp *Object, isSet bool) *treeView {
		v := &treeView{t: &treeMap{cmp: cmp, isSet: isSet}}
		o.native = v
		return v
	}
	sortedComparator := func(t *Thread, o *Object) (*Object, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		c, exc := t.vcall(o, "comparator", "()"+cmpD)
		return c.R, exc
	}
	tm := "java/util/TreeMap"
	reg(tm, mapNatives...)
	reg(tm,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newTree(a[0].R, nil, false)
			return void, nil
		}),
		"<init>("+cmpD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newTree(a[0].R, a[1].R, false)
			return void, nil
		}),
		"<init>("+mp+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := newTree(a[0].R, nil, false)
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			for i, k := range ks {
				if _, _, exc := t.tput(v, k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"<init>(Ljava/util/SortedMap;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := sortedComparator(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			v := newTree(a[0].R, c, false)
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			for i, k := range ks {
				if _, _, exc := t.tput(v, k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"clone()"+obj, nat(cloneTree),
	)
	// EnumMap: a TreeMap of the enum's natural, ordinal, order.
	em := "java/util/EnumMap"
	reg(em, mapNatives...)
	isKey := func(v *treeView, k *Object) bool {
		_, ok := k.nativeEnum()
		return ok && enumClass(k.class) == v.t.keyType
	}
	enumMap := func(o *Object, kt *Class) *treeView {
		v := newTree(o, nil, false)
		v.t.keyType = kt
		return v
	}
	copyEnumMap := func(t *Thread, o, from *Object) *Object {
		src, ok := from.native.(*treeView)
		if !ok || src.t.keyType == nil {
			return nil
		}
		v := enumMap(o, src.t.keyType)
		ns, exc := t.viewNodes(src)
		if exc != nil {
			return exc
		}
		for _, n := range ns {
			v.t.nodes = append(v.t.nodes, &hnode{key: n.key, val: n.val})
		}
		return nil
	}
	reg(em,
		"<init>(Ljava/lang/Class;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			enumMap(a[0].R, classOf(a[1].R))
			return void, nil
		}),
		"<init>(Ljava/util/EnumMap;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, copyEnumMap(t, a[0].R, a[1].R)
		}),
		"<init>("+mp+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if src, ok := a[1].R.native.(*treeView); ok && src.t.keyType != nil {
				return void, copyEnumMap(t, a[0].R, a[1].R)
			}
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			if len(ks) == 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Specified map is empty")
			}
			if ks[0] == nil {
				return void, t.npe("")
			}
			v := enumMap(a[0].R, enumClass(ks[0].class))
			for i, k := range ks {
				if k == nil {
					return void, t.npe("")
				}
				if _, _, exc := t.tput(v, k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"get("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			if a[1].R == nil || !isKey(v, a[1].R) {
				return void, nil
			}
			n, exc := t.tget(v, a[1].R)
			if n == nil {
				return void, exc
			}
			return Ref(n.val), exc
		}),
		"containsKey("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			if a[1].R == nil || !isKey(v, a[1].R) {
				return Bool(false), nil
			}
			n, exc := t.tget(v, a[1].R)
			return Bool(n != nil), exc
		}),
		"remove("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			if a[1].R == nil || !isKey(v, a[1].R) {
				return void, nil
			}
			n, exc := t.tremove(v, a[1].R)
			if n == nil {
				return void, exc
			}
			return Ref(n.val), exc
		}),
		"put(Ljava/lang/Enum;"+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v := tv(a)
			if a[1].R == nil {
				return void, t.npe("")
			}
			if !isKey(v, a[1].R) {
				return void, t.throwNew("java/lang/ClassCastException", "class "+a[1].R.class.JavaName()+" != class "+v.t.keyType.JavaName())
			}
			old, _, exc := t.tput(v, a[1].R, a[2].R, false)
			return Ref(old), exc
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.mapEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			h, exc := t.mapHash(ks, vs)
			return Int(h), exc
		}),
		"clone()Ljava/util/EnumMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := cloneObject(a[0].R)
			return Ref(o), copyEnumMap(t, o, a[0].R)
		}),
	)
	defGoClass("java/util/TreeMap$NavigableSubMap", "java/util/AbstractMap", []string{"java/util/NavigableMap", "java/io/Serializable"}, mapNatives...)

	// Iterators.
	ti := func(a []Value) *treeIter { return a[0].R.native.(*treeIter) }
	iterNatives := []any{
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ti(a).i < len(ti(a).nodes)), nil }),
		"next()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := ti(a)
			if it.t.mod != it.mod && it.t.conc == nil {
				return void, t.cme()
			}
			if it.i >= len(it.nodes) {
				return void, t.nsee("")
			}
			n := it.nodes[it.i]
			it.i++
			it.current = n
			switch it.kind {
			case 'k':
				return Ref(n.key), nil
			case 'v':
				return Ref(n.val), nil
			}
			if it.t.conc != nil {
				e, exc := t.immutableEntry(n)
				return Ref(e), exc
			}
			return Ref(t.entryObj(n)), nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := ti(a)
			if it.current == nil {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			if it.t.conc != nil {
				m := it.t.conc.monitor()
				m.enter(t)
				it.t.removeNode(it.current)
				m.exit(t)
				it.current = nil
				return void, nil
			}
			if it.t.mod != it.mod {
				return void, t.cme()
			}
			it.t.removeNode(it.current)
			it.current = nil
			it.mod = it.t.mod
			return void, nil
		}),
	}
	defGoClass("java/util/TreeMap$Iter", "", []string{"java/util/Iterator"}, iterNatives...)

	// The set natives, for TreeSet and the key sets of TreeMaps.
	present := func(t *Thread) *Object { return t.vm.Intern("") }
	add := func(t *Thread, v *treeView, x *Object) (bool, *Object) {
		if !v.t.isSet {
			return false, t.uoe()
		}
		_, had, exc := t.tput(v, x, present(t), false)
		return !had, exc
	}
	first := func(last bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.end(tv(a), last)
			if n == nil && exc == nil {
				exc = noSuch(t)
			}
			return keyOf(n), exc
		})
	}
	setNatives := []any{
		"size()I", size,
		"isEmpty()Z", isEmpty,
		"clear()V", clearN,
		"comparator()" + cmpD, comparator,
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return newIter(t, tv(a), 'k') }),
		"descendingIterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			w := *tv(a)
			w.desc = !w.desc
			return newIter(t, &w, 'k')
		}),
		"descendingSet()Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			w := *tv(a)
			w.desc = !w.desc
			return setView(t, &w), nil
		}),
		"contains(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tget(tv(a), a[1].R)
			return Bool(n != nil), exc
		}),
		"add(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ok, exc := add(t, tv(a), a[1].R)
			return Bool(ok), exc
		}),
		"addAll(" + coll + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			changed := false
			for _, x := range xs {
				ok, exc := add(t, tv(a), x)
				if exc != nil {
					return void, exc
				}
				changed = changed || ok
			}
			return Bool(changed), nil
		}),
		"remove(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.tremove(tv(a), a[1].R)
			return Bool(n != nil), exc
		}),
		"first()" + obj, first(false),
		"last()" + obj, first(true),
		"pollFirst()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := poll(t, tv(a), false)
			return keyOf(n), exc
		}),
		"pollLast()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := poll(t, tv(a), true)
			return keyOf(n), exc
		}),
		"subSet(" + obj + "Z" + obj + "Z)Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(a[1].R, true, a[2].Z(), a[3].R, true, a[4].Z())), nil
		}),
		"headSet(" + obj + "Z)Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(nil, false, false, a[1].R, true, a[2].Z())), nil
		}),
		"tailSet(" + obj + "Z)Ljava/util/NavigableSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(a[1].R, true, a[2].Z(), nil, false, false)), nil
		}),
		"subSet(" + obj + obj + ")Ljava/util/SortedSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(a[1].R, true, true, a[2].R, true, false)), nil
		}),
		"headSet(" + obj + ")Ljava/util/SortedSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(nil, false, false, a[1].R, true, false)), nil
		}),
		"tailSet(" + obj + ")Ljava/util/SortedSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return setView(t, tv(a).sub(a[1].R, true, true, nil, false, false)), nil
		}),
		"addFirst(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"addLast(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
	}
	setNatives = append(setNatives, navigation(false)...)
	ts := "java/util/TreeSet"
	reg(ts, setNatives...)
	reg(ts,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newTree(a[0].R, nil, true)
			return void, nil
		}),
		"<init>("+cmpD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			newTree(a[0].R, a[1].R, true)
			return void, nil
		}),
		"<init>("+coll+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := newTree(a[0].R, nil, true)
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			for _, x := range xs {
				if _, exc := add(t, v, x); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"<init>(Ljava/util/SortedSet;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := sortedComparator(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			v := newTree(a[0].R, c, true)
			xs, exc := t.elems(a[1].R)
			if exc != nil {
				return void, exc
			}
			for _, x := range xs {
				if _, exc := add(t, v, x); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"clone()"+obj, nat(cloneTree),
	)
	defGoClass("java/util/TreeMap$KeySet", "java/util/AbstractSet", []string{"java/util/NavigableSet"}, setNatives...)
	valuesNatives := []any{
		"size()I", size,
		"clear()V", clearN,
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return newIter(t, tv(a), 'v') }),
	}
	defGoClass("java/util/TreeMap$Values", "java/util/AbstractCollection", nil, valuesNatives...)
	entryOf := func(t *Thread, v *treeView, o *Object) (*hnode, *Object) {
		if o == nil || !o.class.SubclassOf(t.vm.mustLoad("java/util/Map$Entry")) {
			return nil, nil
		}
		k, val, exc := t.entryKV(o)
		if exc != nil {
			return nil, exc
		}
		n, exc := t.tget(v, k)
		if n == nil || exc != nil {
			return nil, exc
		}
		if eq, exc := t.keyEq(n.val, val); !eq || exc != nil {
			return nil, exc
		}
		return n, nil
	}
	entryNatives := []any{
		"size()I", size,
		"clear()V", clearN,
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return newIter(t, tv(a), 'e') }),
		"contains(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := entryOf(t, tv(a), a[1].R)
			return Bool(n != nil), exc
		}),
		"remove(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := entryOf(t, tv(a), a[1].R)
			if n != nil {
				tv(a).t.removeNode(n)
			}
			return Bool(n != nil), exc
		}),
	}
	defGoClass("java/util/TreeMap$EntrySet", "java/util/AbstractSet", nil, entryNatives...)
	regSkipListMap(skipListNatives{
		mapN: mapNatives, setN: setNatives, valuesN: valuesNatives, entryN: entryNatives, iterN: iterNatives,
		cmp: sortedComparator,
	})
}
