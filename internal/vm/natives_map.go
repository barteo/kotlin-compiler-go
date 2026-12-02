package vm

import (
	"math"
	"slices"
	"strings"
)

// hashMap is the payload of a HashMap, LinkedHashMap, HashSet and
// LinkedHashSet: Java's HashMap, bucket for bucket, so that iteration
// order is Java's. (Java turns long chains into trees, which changes the
// order within a bucket; this doesn't.)
type hashMap struct {
	table       []*hnode
	size        int
	threshold   int
	loadFactor  float32
	mod         int
	linked      bool // LinkedHashMap: iterate in head..tail order
	accessOrder bool
	head, tail  *hnode
	owner       *Object // the map, for LinkedHashMap.removeEldestEntry
	readOnly    bool
	chm         bool // a ConcurrentHashMap: its sizing, resizing and iterators
	identity    bool // an IdentityHashMap: keys compare by identity
}

type hnode struct {
	hash          int32
	key, val      *Object
	next          *hnode
	before, after *hnode
	obj           *Object // the node as a Map.Entry, once asked for
}

const maxCapacity = 1 << 30

func tableSizeFor(c int) int {
	n := 1
	for n < c {
		n <<= 1
	}
	if c <= 0 {
		return 1
	}
	return min(n, maxCapacity)
}

func newHashMap(capacity int, lf float32, linked bool) *hashMap {
	m := &hashMap{loadFactor: lf, linked: linked}
	if capacity >= 0 {
		m.threshold = tableSizeFor(capacity)
		if capacity == 0 {
			m.threshold = 1
		}
	}
	return m
}

func (m *hashMap) clone() any {
	c := &hashMap{loadFactor: m.loadFactor, linked: m.linked, accessOrder: m.accessOrder}
	c.putAllInit(m.size)
	for e := m.first(); e != nil; e = m.nextNode(e) {
		c.putNode(e.hash, e.key, e.val, nil)
	}
	return c
}

// putAllInit sizes an empty map for s mappings, as putMapEntries does.
func (m *hashMap) putAllInit(s int) {
	if s <= 0 {
		return
	}
	if m.table == nil {
		ft := float32(s)/m.loadFactor + 1
		t := maxCapacity
		if ft < maxCapacity {
			t = int(ft)
		}
		if t > m.threshold {
			m.threshold = tableSizeFor(t)
		}
	} else {
		for s > m.threshold && len(m.table) < maxCapacity {
			m.resize()
		}
	}
}

func (m *hashMap) resize() {
	oldCap, oldThr := len(m.table), m.threshold
	newCap, newThr := 0, 0
	switch {
	case oldCap > 0:
		if oldCap >= maxCapacity {
			m.threshold = math.MaxInt32
			return
		}
		newCap = oldCap << 1
		if newCap < maxCapacity && oldCap >= 16 {
			newThr = oldThr << 1
		}
	case oldThr > 0:
		newCap = oldThr
	default:
		newCap, newThr = 16, int(0.75*16)
	}
	if newThr == 0 {
		ft := float32(newCap) * m.loadFactor
		if newCap < maxCapacity && ft < maxCapacity {
			newThr = int(ft)
		} else {
			newThr = math.MaxInt32
		}
	}
	m.threshold = newThr
	tab := make([]*hnode, newCap)
	for j, e := range m.table {
		if e == nil {
			continue
		}
		if e.next == nil {
			tab[e.hash&int32(newCap-1)] = e
			continue
		}
		if m.chm {
			tab[j], tab[j+oldCap] = chmSplit(e, oldCap)
			continue
		}
		var loHead, loTail, hiHead, hiTail *hnode
		for ; e != nil; e = e.next {
			if e.hash&int32(oldCap) == 0 {
				if loTail == nil {
					loHead = e
				} else {
					loTail.next = e
				}
				loTail = e
			} else {
				if hiTail == nil {
					hiHead = e
				} else {
					hiTail.next = e
				}
				hiTail = e
			}
		}
		if loTail != nil {
			loTail.next = nil
			tab[j] = loHead
		}
		if hiTail != nil {
			hiTail.next = nil
			tab[j+oldCap] = hiHead
		}
	}
	m.table = tab
}

// chmSplit splits a bin of a ConcurrentHashMap's table as its transfer
// does: the last run of nodes going to the same new bin stays in order,
// and the nodes before it are pushed on the front of their new bins.
func chmSplit(head *hnode, n int) (lo, hi *hnode) {
	runBit := head.hash & int32(n)
	lastRun := head
	for p := head.next; p != nil; p = p.next {
		if b := p.hash & int32(n); b != runBit {
			runBit, lastRun = b, p
		}
	}
	if runBit == 0 {
		lo = lastRun
	} else {
		hi = lastRun
	}
	for p := head; p != lastRun; {
		next := p.next
		if p.hash&int32(n) == 0 {
			p.next, lo = lo, p
		} else {
			p.next, hi = hi, p
		}
		p = next
	}
	return lo, hi
}

// spread is HashMap.hash.
func (t *Thread) spread(key *Object) (int32, *Object) {
	if key == nil {
		return 0, nil
	}
	h, exc := t.hashCode(key)
	return h ^ int32(uint32(h)>>16), exc
}

func (t *Thread) keyEq(key, k *Object) (bool, *Object) {
	if key == k {
		return true, nil
	}
	if key == nil || k == nil {
		return false, nil
	}
	return t.equals(key, k)
}

// keyHash is a key's hash in a map.
func (t *Thread) keyHash(m *hashMap, key *Object) (int32, *Object) {
	if m.identity {
		if key == nil {
			return 0, nil
		}
		h := key.IdentityHash()
		return h ^ int32(uint32(h)>>16), nil
	}
	return t.spread(key)
}

// sameKey reports whether a map's keys are equal.
func (t *Thread) sameKey(m *hashMap, key, k *Object) (bool, *Object) {
	if m.identity {
		return key == k, nil
	}
	return t.keyEq(key, k)
}

func (t *Thread) getNode(m *hashMap, key *Object) (*hnode, *Object) {
	if m.size == 0 {
		return nil, nil
	}
	h, exc := t.keyHash(m, key)
	if exc != nil {
		return nil, exc
	}
	for e := m.table[h&int32(len(m.table)-1)]; e != nil; e = e.next {
		if e.hash == h {
			eq, exc := t.sameKey(m, key, e.key)
			if exc != nil {
				return nil, exc
			}
			if eq {
				return e, nil
			}
		}
	}
	return nil, nil
}

// get is HashMap.get, with LinkedHashMap's access order.
func (t *Thread) mapGet(m *hashMap, key *Object) (*hnode, *Object) {
	e, exc := t.getNode(m, key)
	if e != nil && m.accessOrder {
		m.moveToEnd(e)
	}
	return e, exc
}

// putNode adds a mapping to a map that has no mapping of key, or sets
// e's value. It returns the old value.
func (m *hashMap) putNode(h int32, key, val *Object, e *hnode) *hnode {
	if m.table == nil {
		m.resize()
	}
	n := &hnode{hash: h, key: key, val: val}
	i := h & int32(len(m.table)-1)
	if p := m.table[i]; p == nil {
		m.table[i] = n
	} else {
		for p.next != nil {
			p = p.next
		}
		p.next = n
	}
	if m.linked {
		if m.tail == nil {
			m.head = n
		} else {
			m.tail.after = n
			n.before = m.tail
		}
		m.tail = n
	}
	m.mod++
	m.size++
	if m.size > m.threshold || m.chm && m.size >= m.threshold {
		m.resize()
	}
	return n
}

// put is HashMap.putVal: it returns the old value and whether there was
// a mapping.
func (t *Thread) mapPut(m *hashMap, key, val *Object, onlyIfAbsent bool) (*Object, bool, *Object) {
	if m.readOnly {
		return nil, false, t.uoe()
	}
	h, exc := t.keyHash(m, key)
	if exc != nil {
		return nil, false, exc
	}
	if m.table != nil {
		for e := m.table[h&int32(len(m.table)-1)]; e != nil; e = e.next {
			if e.hash == h {
				eq, exc := t.sameKey(m, key, e.key)
				if exc != nil {
					return nil, false, exc
				}
				if eq {
					old := e.val
					if !onlyIfAbsent || old == nil {
						e.val = val
					}
					if m.accessOrder {
						m.moveToEnd(e)
					}
					return old, true, nil
				}
			}
		}
	}
	m.putNode(h, key, val, nil)
	return nil, false, t.afterInsertion(m)
}

// afterInsertion asks a LinkedHashMap subclass whether to remove its
// eldest entry.
func (t *Thread) afterInsertion(m *hashMap) *Object {
	if !m.linked || m.owner == nil || m.head == nil {
		return nil
	}
	meth := m.owner.class.findVirtual("removeEldestEntry(Ljava/util/Map$Entry;)Z")
	if meth == nil || meth.Class.Name == "java/util/LinkedHashMap" {
		return nil
	}
	first := m.head
	r, exc := t.Invoke(meth, Ref(m.owner), Ref(t.entryObj(first)))
	if exc != nil {
		return exc
	}
	if r.Z() {
		m.removeNode(first)
	}
	return nil
}

func (m *hashMap) moveToEnd(e *hnode) {
	if m.tail == e {
		return
	}
	m.unlink(e)
	e.after = nil
	e.before = m.tail
	if m.tail == nil {
		m.head = e
	} else {
		m.tail.after = e
	}
	m.tail = e
	m.mod++
}

func (m *hashMap) unlink(e *hnode) {
	if e.before == nil {
		m.head = e.after
	} else {
		e.before.after = e.after
	}
	if e.after == nil {
		m.tail = e.before
	} else {
		e.after.before = e.before
	}
}

// removeNode removes a node of the map.
func (m *hashMap) removeNode(n *hnode) {
	i := n.hash & int32(len(m.table)-1)
	if m.table[i] == n {
		m.table[i] = n.next
	} else {
		p := m.table[i]
		for p.next != n {
			p = p.next
		}
		p.next = n.next
	}
	if m.linked {
		m.unlink(n)
	}
	m.mod++
	m.size--
}

func (t *Thread) mapRemove(m *hashMap, key *Object) (*hnode, *Object) {
	if m.readOnly {
		return nil, t.uoe()
	}
	e, exc := t.getNode(m, key)
	if e != nil {
		m.removeNode(e)
	}
	return e, exc
}

func (m *hashMap) clear() {
	if m.size > 0 {
		clear(m.table)
		m.size = 0
	}
	m.head, m.tail = nil, nil
	m.mod++
}

// first returns the first node in iteration order.
func (m *hashMap) first() *hnode {
	if m.linked {
		return m.head
	}
	for _, e := range m.table {
		if e != nil {
			return e
		}
	}
	return nil
}

// nextNode returns the node after e in iteration order.
func (m *hashMap) nextNode(e *hnode) *hnode {
	if m.linked {
		return e.after
	}
	if e.next != nil {
		return e.next
	}
	for i := int(e.hash&int32(len(m.table)-1)) + 1; i < len(m.table); i++ {
		if m.table[i] != nil {
			return m.table[i]
		}
	}
	return nil
}

func (m *hashMap) nodes() []*hnode {
	out := make([]*hnode, 0, m.size)
	for e := m.first(); e != nil; e = m.nextNode(e) {
		out = append(out, e)
	}
	return out
}

func (m *hashMap) keys() []*Object {
	out := make([]*Object, 0, m.size)
	for e := m.first(); e != nil; e = m.nextNode(e) {
		out = append(out, e.key)
	}
	return out
}

func (m *hashMap) values() []*Object {
	out := make([]*Object, 0, m.size)
	for e := m.first(); e != nil; e = m.nextNode(e) {
		out = append(out, e.val)
	}
	return out
}

// entryObj returns a node as a Map.Entry.
func (t *Thread) entryObj(e *hnode) *Object {
	if e.obj == nil {
		e.obj = t.vm.newGo("java/util/HashMap$Node", e)
	}
	return e.obj
}

// mapView is the payload of a map's key set, values or entry set, and
// hashIter of their iterators.
type mapView struct {
	m     *hashMap
	owner *Object
}

type hashIter struct {
	m        *hashMap
	next     *hnode
	current  *hnode
	mod      int
	kind     byte // 'k', 'v' or 'e'
	readOnly bool
}

func (t *Thread) newHashIter(m *hashMap, kind byte) *Object {
	return t.vm.newGo("java/util/HashMap$HashIterator", &hashIter{m: m, next: m.first(), mod: m.mod, kind: kind, readOnly: m.readOnly})
}

// entryKV returns the key and value of a Map.Entry.
func (t *Thread) entryKV(e *Object) (*Object, *Object, *Object) {
	if n, ok := e.native.(*hnode); ok {
		return n.key, n.val, nil
	}
	k, exc := t.vcall(e, "getKey", "()Ljava/lang/Object;")
	if exc != nil {
		return nil, nil, exc
	}
	v, exc := t.vcall(e, "getValue", "()Ljava/lang/Object;")
	return k.R, v.R, exc
}

// mapEntries returns the keys and values of any Map, in its order.
func (t *Thread) mapEntries(o *Object) ([]*Object, []*Object, *Object) {
	if o == nil {
		return nil, nil, t.npe("")
	}
	if m, ok := o.native.(*hashMap); ok && t.isMap(o) {
		return m.keys(), m.values(), nil
	}
	es, exc := t.vcall(o, "entrySet", "()Ljava/util/Set;")
	if exc != nil {
		return nil, nil, exc
	}
	var ks, vs []*Object
	exc = t.forEach(es.R, func(e *Object) *Object {
		k, v, exc := t.entryKV(e)
		ks, vs = append(ks, k), append(vs, v)
		return exc
	})
	return ks, vs, exc
}

// mapString is AbstractMap.toString.
func (t *Thread) mapString(self *Object, ks, vs []*Object) (Value, *Object) {
	b := []uint16{'{'}
	for i := range ks {
		if i > 0 {
			b = append(b, ',', ' ')
		}
		for j, x := range []*Object{ks[i], vs[i]} {
			if j == 1 {
				b = append(b, '=')
			}
			if x == self {
				b = append(b, toUTF16("(this Map)")...)
				continue
			}
			s, exc := t.toStringObj(x)
			if exc != nil {
				return void, exc
			}
			b = append(b, chars(s)...)
		}
	}
	b = append(b, '}')
	return t.newString(b), nil
}

func (t *Thread) entryHash(k, v *Object) (int32, *Object) {
	kh, exc := t.hashCode(k)
	if exc != nil {
		return 0, exc
	}
	vh, exc := t.hashCode(v)
	return kh ^ vh, exc
}

// mapEquals is AbstractMap.equals.
func (t *Thread) mapEquals(self, o *Object) (bool, *Object) {
	if self == o {
		return true, nil
	}
	if !t.isMap(o) {
		return false, nil
	}
	ks, vs, exc := t.mapEntries(self)
	if exc != nil {
		return false, exc
	}
	n, exc := t.collSize(o)
	if exc != nil || n != len(ks) {
		return false, exc
	}
	for i, k := range ks {
		ov, exc := t.vcall(o, "get", "(Ljava/lang/Object;)Ljava/lang/Object;", Ref(k))
		if exc != nil {
			return false, exc
		}
		if vs[i] == nil {
			if ov.R != nil {
				return false, nil
			}
			has, exc := t.vcall(o, "containsKey", "(Ljava/lang/Object;)Z", Ref(k))
			if exc != nil || !has.Z() {
				return false, exc
			}
			continue
		}
		eq, exc := t.equals(vs[i], ov.R)
		if exc != nil || !eq {
			return false, exc
		}
	}
	return true, nil
}

func (t *Thread) mapHash(ks, vs []*Object) (int32, *Object) {
	var h int32
	for i := range ks {
		eh, exc := t.entryHash(ks[i], vs[i])
		if exc != nil {
			return 0, exc
		}
		h += eh
	}
	return h, nil
}

// cmpFunc is the payload of a Comparator implemented in Go.
type cmpFunc func(t *Thread, x, y *Object) (int32, *Object)

// newComparator returns a Comparator implemented by a Go function.
func (vm *VM) newComparator(f cmpFunc) *Object {
	return vm.newGo("java/util/Comparators$GoComparator", f)
}

// goCmp returns a Go comparator's function.
func goCmp(c *Object) (cmpFunc, bool) {
	if c == nil {
		return nil, false
	}
	f, ok := c.native.(cmpFunc)
	return f, ok
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		objs = "[Ljava/lang/Object;"
		coll = "Ljava/util/Collection;"
		mp   = "Ljava/util/Map;"
		bif  = "Ljava/util/function/BiFunction;"
	)
	hm := func(a []Value) *hashMap { return a[0].R.native.(*hashMap) }

	// The map algorithms, for HashMap and LinkedHashMap.
	mapNatives := []any{
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(hm(a).size)), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(hm(a).size == 0), nil }),
		"get(" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.mapGet(hm(a), a[1].R)
			if e == nil {
				return void, exc
			}
			return Ref(e.val), exc
		}),
		"getOrDefault(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.mapGet(hm(a), a[1].R)
			if e == nil {
				return a[2], exc
			}
			return Ref(e.val), exc
		}),
		"containsKey(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.getNode(hm(a), a[1].R)
			return Bool(e != nil), exc
		}),
		"containsValue(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.indexIn(hm(a).values(), a[1].R)
			return Bool(i >= 0), exc
		}),
		"put(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			old, _, exc := t.mapPut(hm(a), a[1].R, a[2].R, false)
			return Ref(old), exc
		}),
		"putIfAbsent(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			old, _, exc := t.mapPut(hm(a), a[1].R, a[2].R, true)
			return Ref(old), exc
		}),
		"remove(" + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.mapRemove(hm(a), a[1].R)
			if e == nil {
				return void, exc
			}
			return Ref(e.val), exc
		}),
		"remove(" + obj + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			e, exc := t.getNode(m, a[1].R)
			if e == nil || exc != nil {
				return Bool(false), exc
			}
			eq, exc := t.keyEq(a[2].R, e.val)
			if !eq || exc != nil {
				return Bool(false), exc
			}
			if m.readOnly {
				return void, t.uoe()
			}
			m.removeNode(e)
			return Bool(true), nil
		}),
		"replace(" + obj + obj + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			e, exc := t.getNode(m, a[1].R)
			if e == nil || exc != nil {
				return void, exc
			}
			if m.readOnly {
				return void, t.uoe()
			}
			old := e.val
			e.val = a[2].R
			if m.accessOrder {
				m.moveToEnd(e)
			}
			return Ref(old), nil
		}),
		"replace(" + obj + obj + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			e, exc := t.getNode(m, a[1].R)
			if e == nil || exc != nil {
				return Bool(false), exc
			}
			eq, exc := t.keyEq(e.val, a[2].R)
			if !eq || exc != nil {
				return Bool(false), exc
			}
			if m.readOnly {
				return void, t.uoe()
			}
			e.val = a[3].R
			if m.accessOrder {
				m.moveToEnd(e)
			}
			return Bool(true), nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if hm(a).readOnly {
				return void, t.uoe()
			}
			hm(a).clear()
			return void, nil
		}),
		"putAll(" + mp + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			m := hm(a)
			m.putAllInit(len(ks))
			for i, k := range ks {
				if _, _, exc := t.mapPut(m, k, vs[i], false); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"keySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/HashMap$KeySet", &mapView{hm(a), a[0].R})), nil
		}),
		"values()" + coll, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/HashMap$Values", &mapView{hm(a), a[0].R})), nil
		}),
		"entrySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/HashMap$EntrySet", &mapView{hm(a), a[0].R})), nil
		}),
		"forEach(Ljava/util/function/BiConsumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			mod := m.mod
			for e := m.first(); e != nil && (m.mod == mod || m.chm); e = m.nextNode(e) {
				if _, exc := t.vcall(a[1].R, "accept", "("+obj+obj+")V", Ref(e.key), Ref(e.val)); exc != nil {
					return void, exc
				}
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			return void, nil
		}),
		"replaceAll(" + bif + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			if m.readOnly {
				return void, t.uoe()
			}
			mod := m.mod
			for e := m.first(); e != nil; e = m.nextNode(e) {
				v, exc := t.apply2(a[1].R, e.key, e.val)
				if exc != nil {
					return void, exc
				}
				e.val = v
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			return void, nil
		}),
		"computeIfAbsent(" + obj + "Ljava/util/function/Function;)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			e, exc := t.mapGet(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			if e != nil && e.val != nil {
				return Ref(e.val), nil
			}
			mod := m.mod
			v, exc := t.apply(a[2].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			if v == nil {
				return void, nil
			}
			if e != nil {
				e.val = v
				return Ref(v), nil
			}
			if _, _, exc := t.mapPut(m, a[1].R, v, false); exc != nil {
				return void, exc
			}
			return Ref(v), nil
		}),
		"computeIfPresent(" + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			e, exc := t.mapGet(m, a[1].R)
			if exc != nil || e == nil || e.val == nil {
				return void, exc
			}
			mod := m.mod
			v, exc := t.apply2(a[2].R, a[1].R, e.val)
			if exc != nil {
				return void, exc
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			if v == nil {
				m.removeNode(e)
				return void, nil
			}
			e.val = v
			return Ref(v), nil
		}),
		"compute(" + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			e, exc := t.mapGet(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			var old *Object
			if e != nil {
				old = e.val
			}
			mod := m.mod
			v, exc := t.apply2(a[2].R, a[1].R, old)
			if exc != nil {
				return void, exc
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			switch {
			case e != nil && v == nil:
				m.removeNode(e)
			case e != nil:
				e.val = v
			case v != nil:
				if _, _, exc := t.mapPut(m, a[1].R, v, false); exc != nil {
					return void, exc
				}
			}
			return Ref(v), nil
		}),
		"merge(" + obj + obj + bif + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil || a[3].R == nil {
				return void, t.npe("")
			}
			m := hm(a)
			e, exc := t.mapGet(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			if e == nil || e.val == nil {
				if e != nil {
					e.val = a[2].R
				} else if _, _, exc := t.mapPut(m, a[1].R, a[2].R, false); exc != nil {
					return void, exc
				}
				return a[2], nil
			}
			mod := m.mod
			v, exc := t.apply2(a[3].R, e.val, a[2].R)
			if exc != nil {
				return void, exc
			}
			if m.mod != mod && !m.chm {
				return void, t.cme()
			}
			if v == nil {
				m.removeNode(e)
			} else {
				e.val = v
			}
			return Ref(v), nil
		}),
		"clone()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := cloneObject(a[0].R)
			o.native.(*hashMap).owner = o
			return Ref(o), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			return t.mapString(a[0].R, m.keys(), m.values())
		}),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			eq, exc := t.mapEquals(a[0].R, a[1].R)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			h, exc := t.mapHash(m.keys(), m.values())
			return Int(h), exc
		}),
	}
	ctor := func(class string, linked, identity bool) {
		init := func(t *Thread, a []Value, capacity int, lf float32, access bool) *Object {
			if capacity < 0 {
				return t.throwNew("java/lang/IllegalArgumentException", "Illegal initial capacity: "+itoa(capacity))
			}
			if lf <= 0 || lf != lf {
				return t.throwNew("java/lang/IllegalArgumentException", "Illegal load factor: "+javaFloat(float64(lf), 32))
			}
			m := newHashMap(capacity, lf, linked)
			m.identity = identity
			m.accessOrder = access
			m.owner = a[0].R
			a[0].R.native = m
			return nil
		}
		reg(class,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				m := newHashMap(-1, 0.75, linked)
				m.identity = identity
				m.owner = a[0].R
				a[0].R.native = m
				return void, nil
			}),
			"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, init(t, a, int(a[1].I()), 0.75, false) }),
			"<init>(IF)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, init(t, a, int(a[1].I()), a[2].F(), false) }),
			"<init>(IFZ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, init(t, a, int(a[1].I()), a[2].F(), a[3].Z())
			}),
			"<init>("+mp+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				ks, vs, exc := t.mapEntries(a[1].R)
				if exc != nil {
					return void, exc
				}
				m := newHashMap(-1, 0.75, linked)
				m.identity = identity
				m.owner = a[0].R
				a[0].R.native = m
				m.putAllInit(len(ks))
				for i, k := range ks {
					if _, _, exc := t.mapPut(m, k, vs[i], false); exc != nil {
						return void, exc
					}
				}
				return void, nil
			}),
		)
		reg(class, mapNatives...)
	}
	ctor("java/util/HashMap", false, false)
	ctor("java/util/LinkedHashMap", true, false)
	ctor("java/util/IdentityHashMap", false, true)
	ctor("java/util/WeakHashMap", false, false)
	ctor("java/util/Hashtable", false, false)
	ctor("java/util/Properties", false, false)
	regHashtable()
	reg("java/util/WeakHashMap", "newWeakHashMap(I)Ljava/util/WeakHashMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o, exc := t.allocInit("java/util/WeakHashMap")
		if exc != nil {
			return void, exc
		}
		m := newHashMap(int(a[0].I()), 0.75, false)
		m.owner = o
		o.native = m
		return Ref(o), nil
	}))
	regConcurrentHashMap(mapNatives)
	reg("java/util/LinkedHashMap",
		"removeEldestEntry(Ljava/util/Map$Entry;)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"putLast("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := hm(a)
			e, exc := t.getNode(m, a[1].R)
			if exc != nil {
				return void, exc
			}
			if e != nil {
				old := e.val
				e.val = a[2].R
				m.moveToEnd(e)
				return Ref(old), nil
			}
			old, _, exc := t.mapPut(m, a[1].R, a[2].R, false)
			return Ref(old), exc
		}),
	)
	reg("java/util/HashMap", "newHashMap(I)Ljava/util/HashMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o := t.vm.alloc(t.vm.mustLoad("java/util/HashMap"))
		m := newHashMap(int(math.Ceil(float64(a[0].I())/0.75)), 0.75, false)
		m.owner = o
		o.native = m
		return Ref(o), nil
	}))
	reg("java/util/LinkedHashMap", "newLinkedHashMap(I)Ljava/util/LinkedHashMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o := t.vm.alloc(t.vm.mustLoad("java/util/LinkedHashMap"))
		m := newHashMap(int(math.Ceil(float64(a[0].I())/0.75)), 0.75, true)
		m.owner = o
		o.native = m
		return Ref(o), nil
	}))

	// Entries.
	node := func(a []Value) *hnode { return a[0].R.native.(*hnode) }
	defGoClass("java/util/HashMap$Node", "", []string{"java/util/Map$Entry"},
		"getKey()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(node(a).key), nil }),
		"getValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(node(a).val), nil }),
		"setValue("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := node(a)
			old := n.val
			n.val = a[1].R
			return Ref(old), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == a[0].R {
				return Bool(true), nil
			}
			if o == nil || !o.class.SubclassOf(t.vm.mustLoad("java/util/Map$Entry")) {
				return Bool(false), nil
			}
			k, v, exc := t.entryKV(o)
			if exc != nil {
				return void, exc
			}
			n := node(a)
			eq, exc := t.keyEq(n.key, k)
			if !eq || exc != nil {
				return Bool(false), exc
			}
			eq, exc = t.keyEq(n.val, v)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.entryHash(node(a).key, node(a).val)
			return Int(h), exc
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			k, exc := t.toString(node(a).key)
			if exc != nil {
				return void, exc
			}
			v, exc := t.toString(node(a).val)
			if exc != nil {
				return void, exc
			}
			return t.str(k + "=" + v), nil
		}),
	)

	// Iterators.
	hi := func(a []Value) *hashIter { return a[0].R.native.(*hashIter) }
	defGoClass("java/util/HashMap$HashIterator", "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(hi(a).next != nil), nil }),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := hi(a)
			if it.m.mod != it.mod && !it.m.chm {
				return void, t.cme()
			}
			e := it.next
			if e == nil {
				return void, t.nsee("")
			}
			it.current = e
			it.next = it.m.nextNode(e)
			switch it.kind {
			case 'k':
				return Ref(e.key), nil
			case 'v':
				return Ref(e.val), nil
			}
			return Ref(t.entryObj(e)), nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := hi(a)
			if it.readOnly {
				return void, t.uoe()
			}
			if it.current == nil {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			if it.m.mod != it.mod && !it.m.chm {
				return void, t.cme()
			}
			if e, _ := t.getNode(it.m, it.current.key); e == it.current {
				it.m.removeNode(it.current)
			}
			it.current = nil
			it.mod = it.m.mod
			return void, nil
		}),
	)

	// Views.
	view := func(a []Value) *mapView { return a[0].R.native.(*mapView) }
	viewCommon := func(kind byte) []any {
		return []any{
			"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(view(a).m.size)), nil }),
			"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if view(a).m.readOnly {
					return void, t.uoe()
				}
				view(a).m.clear()
				return void, nil
			}),
			"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newHashIter(view(a).m, kind)), nil }),
		}
	}
	defGoClass("java/util/HashMap$KeySet", "java/util/AbstractSet", nil, append(viewCommon('k'),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.getNode(view(a).m, a[1].R)
			return Bool(e != nil), exc
		}),
		"remove("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.mapRemove(view(a).m, a[1].R)
			return Bool(e != nil), exc
		}),
		"toArray()"+objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(view(a).m.keys()), nil }),
		"toArray("+objs+")"+objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(view(a).m.keys(), a[1].R) }),
	)...)
	defGoClass("java/util/HashMap$Values", "java/util/AbstractCollection", nil, append(viewCommon('v'),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.indexIn(view(a).m.values(), a[1].R)
			return Bool(i >= 0), exc
		}),
		"toArray()"+objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(view(a).m.values()), nil }),
		"toArray("+objs+")"+objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(view(a).m.values(), a[1].R) }),
	)...)
	entryLookup := func(t *Thread, m *hashMap, o *Object) (*hnode, *Object) {
		if o == nil || !o.class.SubclassOf(t.vm.mustLoad("java/util/Map$Entry")) {
			return nil, nil
		}
		k, v, exc := t.entryKV(o)
		if exc != nil {
			return nil, exc
		}
		e, exc := t.getNode(m, k)
		if e == nil || exc != nil {
			return nil, exc
		}
		eq, exc := t.keyEq(e.val, v)
		if !eq || exc != nil {
			return nil, exc
		}
		return e, nil
	}
	defGoClass("java/util/HashMap$EntrySet", "java/util/AbstractSet", nil, append(viewCommon('e'),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := entryLookup(t, view(a).m, a[1].R)
			return Bool(e != nil), exc
		}),
		"remove("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := view(a).m
			e, exc := entryLookup(t, m, a[1].R)
			if e == nil || exc != nil {
				return Bool(false), exc
			}
			if m.readOnly {
				return void, t.uoe()
			}
			m.removeNode(e)
			return Bool(true), nil
		}),
	)...)

	// HashSet and LinkedHashSet.
	present := func(t *Thread) *Object { return t.vm.Intern("") } // the value of every key
	setNatives := []any{
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(hm(a).size)), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(hm(a).size == 0), nil }),
		"contains(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.getNode(hm(a), a[1].R)
			return Bool(e != nil), exc
		}),
		"add(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, had, exc := t.mapPut(hm(a), a[1].R, present(t), false)
			return Bool(!had), exc
		}),
		"remove(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.mapRemove(hm(a), a[1].R)
			return Bool(e != nil), exc
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if hm(a).readOnly {
				return void, t.uoe()
			}
			hm(a).clear()
			return void, nil
		}),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newHashIter(hm(a), 'k')), nil }),
		"toArray()" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.objectArray(hm(a).keys()), nil }),
		"toArray(" + objs + ")" + objs, nat(func(t *Thread, a []Value) (Value, *Object) { return t.toArrayInto(hm(a).keys(), a[1].R) }),
		"clone()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
	}
	setCtor := func(class string, linked bool) {
		init := func(t *Thread, a []Value, capacity int, lf float32) *Object {
			if capacity < 0 {
				return t.throwNew("java/lang/IllegalArgumentException", "Illegal initial capacity: "+itoa(capacity))
			}
			a[0].R.native = newHashMap(capacity, lf, linked)
			return nil
		}
		reg(class,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = newHashMap(-1, 0.75, linked)
				return void, nil
			}),
			"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, init(t, a, int(a[1].I()), 0.75) }),
			"<init>(IF)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, init(t, a, int(a[1].I()), a[2].F()) }),
			"<init>("+coll+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				xs, exc := t.elems(a[1].R)
				if exc != nil {
					return void, exc
				}
				capacity := max(int(float32(len(xs))/0.75)+1, 16)
				if linked {
					capacity = max(2*len(xs), 11)
				}
				m := newHashMap(capacity, 0.75, linked)
				a[0].R.native = m
				for _, x := range slices.Clone(xs) {
					if _, _, exc := t.mapPut(m, x, present(t), false); exc != nil {
						return void, exc
					}
				}
				return void, nil
			}),
		)
		reg(class, setNatives...)
	}
	setCtor("java/util/HashSet", false)
	setCtor("java/util/LinkedHashSet", true)
	reg("java/util/HashSet", "newHashSet(I)Ljava/util/HashSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o := t.vm.alloc(t.vm.mustLoad("java/util/HashSet"))
		o.native = newHashMap(int(math.Ceil(float64(a[0].I())/0.75)), 0.75, false)
		return Ref(o), nil
	}))

	// AbstractMap: everything by entrySet.
	reg("java/util/AbstractMap",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			es, exc := t.vcall(a[0].R, "entrySet", "()Ljava/util/Set;")
			if exc != nil {
				return void, exc
			}
			n, exc := t.collSize(es.R)
			return Int(int32(n)), exc
		}),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.collSize(a[0].R)
			return Bool(n == 0), exc
		}),
		"containsKey("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, _, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			i, exc := t.indexIn(ks, a[1].R)
			return Bool(i >= 0), exc
		}),
		"containsValue("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			i, exc := t.indexIn(vs, a[1].R)
			return Bool(i >= 0), exc
		}),
		"get("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			i, exc := t.indexIn(ks, a[1].R)
			if i < 0 || exc != nil {
				return void, exc
			}
			return Ref(vs[i]), nil
		}),
		"put("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"remove("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			es, exc := t.vcall(a[0].R, "entrySet", "()Ljava/util/Set;")
			if exc != nil {
				return void, exc
			}
			var old *Object
			done := false
			_, exc = t.removeWhere(es.R, func(e *Object) (bool, *Object) {
				if done {
					return false, nil
				}
				k, v, exc := t.entryKV(e)
				if exc != nil {
					return false, exc
				}
				eq, exc := t.keyEq(a[1].R, k)
				if eq {
					old, done = v, true
				}
				return eq, exc
			})
			return Ref(old), exc
		}),
		"putAll("+mp+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[1].R)
			if exc != nil {
				return void, exc
			}
			for i, k := range ks {
				if _, exc := t.vcall(a[0].R, "put", "("+obj+obj+")"+obj, Ref(k), Ref(vs[i])); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			es, exc := t.vcall(a[0].R, "entrySet", "()Ljava/util/Set;")
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(es.R, "clear", "()V")
			return void, exc
		}),
		"keySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractMap$KeySet", &wrapped{a[0].R})), nil
		}),
		"values()"+coll, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/AbstractMap$Values", &wrapped{a[0].R})), nil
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
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.mapString(a[0].R, ks, vs)
		}),
		"clone()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
	)
	wr := func(a []Value) *Object { return a[0].R.native.(*wrapped).o }
	absView := func(kind byte) []any {
		return []any{
			"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(wr(a), "size", "()I") }),
			"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(wr(a), "clear", "()V") }),
			"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
				es, exc := t.vcall(wr(a), "entrySet", "()Ljava/util/Set;")
				if exc != nil {
					return void, exc
				}
				it, exc := t.vcall(es.R, "iterator", "()Ljava/util/Iterator;")
				if exc != nil {
					return void, exc
				}
				return Ref(t.vm.newGo("java/util/AbstractMap$ViewIterator", &viewIter{it.R, kind})), nil
			}),
		}
	}
	defGoClass("java/util/AbstractMap$KeySet", "java/util/AbstractSet", nil, append(absView('k'),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(wr(a), "containsKey", "("+obj+")Z", a[1])
		}))...)
	defGoClass("java/util/AbstractMap$Values", "java/util/AbstractCollection", nil, append(absView('v'),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(wr(a), "containsValue", "("+obj+")Z", a[1])
		}))...)
	vi := func(a []Value) *viewIter { return a[0].R.native.(*viewIter) }
	defGoClass("java/util/AbstractMap$ViewIterator", "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(vi(a).it, "hasNext", "()Z") }),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.vcall(vi(a).it, "next", "()"+obj)
			if exc != nil {
				return void, exc
			}
			k, v, exc := t.entryKV(e.R)
			if vi(a).kind == 'k' {
				return Ref(k), exc
			}
			return Ref(v), exc
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(vi(a).it, "remove", "()V") }),
	)

	// Map's default methods, by get, containsKey, put and remove.
	get := func(t *Thread, m, k *Object) (*Object, *Object) {
		v, exc := t.vcall(m, "get", "("+obj+")"+obj, Ref(k))
		return v.R, exc
	}
	has := func(t *Thread, m, k *Object) (bool, *Object) {
		v, exc := t.vcall(m, "containsKey", "("+obj+")Z", Ref(k))
		return v.Z(), exc
	}
	put := func(t *Thread, m, k, v *Object) (*Object, *Object) {
		r, exc := t.vcall(m, "put", "("+obj+obj+")"+obj, Ref(k), Ref(v))
		return r.R, exc
	}
	del := func(t *Thread, m, k *Object) *Object {
		_, exc := t.vcall(m, "remove", "("+obj+")"+obj, Ref(k))
		return exc
	}
	reg("java/util/Map",
		"getOrDefault("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			if v == nil {
				ok, exc := has(t, a[0].R, a[1].R)
				if exc != nil || !ok {
					return a[2], exc
				}
			}
			return Ref(v), nil
		}),
		"forEach(Ljava/util/function/BiConsumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			for i, k := range ks {
				if _, exc := t.vcall(a[1].R, "accept", "("+obj+obj+")V", Ref(k), Ref(vs[i])); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"replaceAll("+bif+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			es, exc := t.vcall(a[0].R, "entrySet", "()Ljava/util/Set;")
			if exc != nil {
				return void, exc
			}
			return void, t.forEach(es.R, func(e *Object) *Object {
				k, v, exc := t.entryKV(e)
				if exc != nil {
					return exc
				}
				nv, exc := t.apply2(a[1].R, k, v)
				if exc != nil {
					return exc
				}
				_, exc = t.vcall(e, "setValue", "("+obj+")"+obj, Ref(nv))
				return exc
			})
		}),
		"putIfAbsent("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			if v == nil {
				v, exc = put(t, a[0].R, a[1].R, a[2].R)
			}
			return Ref(v), exc
		}),
		"remove("+obj+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			eq, exc := t.keyEq(v, a[2].R)
			if exc != nil || !eq {
				return Bool(false), exc
			}
			if v == nil {
				if ok, exc := has(t, a[0].R, a[1].R); exc != nil || !ok {
					return Bool(false), exc
				}
			}
			return Bool(true), del(t, a[0].R, a[1].R)
		}),
		"replace("+obj+obj+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			eq, exc := t.keyEq(v, a[2].R)
			if exc != nil || !eq {
				return Bool(false), exc
			}
			if v == nil {
				if ok, exc := has(t, a[0].R, a[1].R); exc != nil || !ok {
					return Bool(false), exc
				}
			}
			_, exc = put(t, a[0].R, a[1].R, a[3].R)
			return Bool(true), exc
		}),
		"replace("+obj+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			if v != nil {
				v, exc = put(t, a[0].R, a[1].R, a[2].R)
			} else if ok, exc2 := has(t, a[0].R, a[1].R); exc2 != nil {
				return void, exc2
			} else if ok {
				v, exc = put(t, a[0].R, a[1].R, a[2].R)
			}
			return Ref(v), exc
		}),
		"computeIfAbsent("+obj+"Ljava/util/function/Function;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil || v != nil {
				return Ref(v), exc
			}
			nv, exc := t.apply(a[2].R, a[1].R)
			if exc != nil || nv == nil {
				return void, exc
			}
			_, exc = put(t, a[0].R, a[1].R, nv)
			return Ref(nv), exc
		}),
		"computeIfPresent("+obj+bif+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil || v == nil {
				return void, exc
			}
			nv, exc := t.apply2(a[2].R, a[1].R, v)
			if exc != nil {
				return void, exc
			}
			if nv == nil {
				return void, del(t, a[0].R, a[1].R)
			}
			_, exc = put(t, a[0].R, a[1].R, nv)
			return Ref(nv), exc
		}),
		"compute("+obj+bif+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			nv, exc := t.apply2(a[2].R, a[1].R, v)
			if exc != nil {
				return void, exc
			}
			if nv == nil {
				if v != nil {
					return void, del(t, a[0].R, a[1].R)
				}
				if ok, exc := has(t, a[0].R, a[1].R); exc != nil || !ok {
					return void, exc
				}
				return void, del(t, a[0].R, a[1].R)
			}
			_, exc = put(t, a[0].R, a[1].R, nv)
			return Ref(nv), exc
		}),
		"merge("+obj+obj+bif+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := get(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			nv := a[2].R
			if v != nil {
				if nv, exc = t.apply2(a[3].R, v, a[2].R); exc != nil {
					return void, exc
				}
			}
			if nv == nil {
				return void, del(t, a[0].R, a[1].R)
			}
			_, exc = put(t, a[0].R, a[1].R, nv)
			return Ref(nv), exc
		}),
	)

	// Immutable maps and sets: Map.of, Set.of, Collections.emptyMap and
	// the like, in insertion order (Java's order is randomized per run).
	immMap := func(t *Thread, ks, vs []*Object, dupCheck bool) (Value, *Object) {
		o := t.vm.newGo("java/util/ImmutableCollections$MapN", nil)
		m := newHashMap(len(ks), 0.75, true)
		for i, k := range ks {
			if k == nil || vs[i] == nil {
				return void, t.npe("")
			}
			_, had, exc := t.mapPut(m, k, vs[i], false)
			if exc != nil {
				return void, exc
			}
			if had && dupCheck {
				s, _ := t.toString(k)
				return void, t.throwNew("java/lang/IllegalArgumentException", "duplicate key: "+s)
			}
		}
		m.readOnly = true
		o.native = m
		return Ref(o), nil
	}
	immSet := func(t *Thread, xs []*Object, dupCheck bool) (Value, *Object) {
		o := t.vm.newGo("java/util/ImmutableCollections$SetN", nil)
		m := newHashMap(len(xs), 0.75, true)
		for _, x := range xs {
			if x == nil {
				return void, t.npe("")
			}
			_, had, exc := t.mapPut(m, x, present(t), false)
			if exc != nil {
				return void, exc
			}
			if had && dupCheck {
				s, _ := t.toString(x)
				return void, t.throwNew("java/lang/IllegalArgumentException", "duplicate element: "+s)
			}
		}
		m.readOnly = true
		o.native = m
		return Ref(o), nil
	}
	ro := nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() })
	defGoClass("java/util/ImmutableCollections$MapN", "java/util/AbstractMap", nil, append(slices.Clone(mapNatives),
		"put("+obj+obj+")"+obj, ro, "putAll("+mp+")V", ro, "computeIfAbsent("+obj+"Ljava/util/function/Function;)"+obj, ro,
		"compute("+obj+bif+")"+obj, ro, "merge("+obj+obj+bif+")"+obj, ro, "putIfAbsent("+obj+obj+")"+obj, ro)...)
	defGoClass("java/util/ImmutableCollections$SetN", "java/util/AbstractSet", nil, append(slices.Clone(setNatives),
		"add("+obj+")Z", ro, "addAll("+coll+")Z", ro, "removeIf(Ljava/util/function/Predicate;)Z", ro,
		"removeAll("+coll+")Z", ro, "retainAll("+coll+")Z", ro)...)
	reg("java/util/Map",
		"of()"+mp, nat(func(t *Thread, a []Value) (Value, *Object) { return immMap(t, nil, nil, true) }),
		"ofEntries([Ljava/util/Map$Entry;)"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			var ks, vs []*Object
			for _, e := range a[0].R.native.([]*Object) {
				if e == nil {
					return void, t.npe("")
				}
				k, v, exc := t.entryKV(e)
				if exc != nil {
					return void, exc
				}
				ks, vs = append(ks, k), append(vs, v)
			}
			return immMap(t, ks, vs, true)
		}),
		"copyOf("+mp+")"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs, exc := t.mapEntries(a[0].R)
			if exc != nil {
				return void, exc
			}
			return immMap(t, ks, vs, false)
		}),
		"entry("+obj+obj+")Ljava/util/Map$Entry;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(t.entryObj(&hnode{key: a[0].R, val: a[1].R})), nil
		}),
	)
	for n := 1; n <= 10; n++ {
		n := n
		reg("java/util/Map", "of("+strings.Repeat(obj+obj, n)+")"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			ks, vs := make([]*Object, n), make([]*Object, n)
			for i := range ks {
				ks[i], vs[i] = a[2*i].R, a[2*i+1].R
			}
			return immMap(t, ks, vs, true)
		}))
		reg("java/util/Set", "of("+strings.Repeat(obj, n)+")Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs := make([]*Object, n)
			for i := range xs {
				xs[i] = a[i].R
			}
			return immSet(t, xs, true)
		}))
	}
	reg("java/util/Set",
		"of()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) { return immSet(t, nil, true) }),
		"of("+objs+")Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return immSet(t, slices.Clone(a[0].R.native.([]*Object)), true)
		}),
		"copyOf("+coll+")Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return void, exc
			}
			return immSet(t, xs, false)
		}),
	)
	clinits["java/util/Collections"] = func(t *Thread, c *Class) *Object {
		m, exc := immMap(t, nil, nil, false)
		if exc != nil {
			return exc
		}
		set, exc := immSet(t, nil, false)
		if exc != nil {
			return exc
		}
		setStatic(c, "EMPTY_MAP", m)
		setStatic(c, "EMPTY_SET", set)
		setStatic(c, "EMPTY_LIST", Ref(t.newFixedList(nil, true)))
		return nil
	}
	reg("java/util/Collections",
		// One instance each, as the JDK's: code compares with them by
		// identity (IntelliJ's "list == Collections.emptyList()").
		"emptyMap()"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vm.mustLoad("java/util/Collections").GetStatic("EMPTY_MAP"), nil
		}),
		"emptySet()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vm.mustLoad("java/util/Collections").GetStatic("EMPTY_SET"), nil
		}),
		"singleton("+obj+")Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.newGo("java/util/ImmutableCollections$SetN", nil)
			m := newHashMap(1, 0.75, true)
			if _, _, exc := t.mapPut(m, a[0].R, present(t), false); exc != nil {
				return void, exc
			}
			m.readOnly = true
			o.native = m
			return Ref(o), nil
		}),
		"singletonMap("+obj+obj+")"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.newGo("java/util/ImmutableCollections$MapN", nil)
			m := newHashMap(1, 0.75, true)
			if _, _, exc := t.mapPut(m, a[0].R, a[1].R, false); exc != nil {
				return void, exc
			}
			m.readOnly = true
			o.native = m
			return Ref(o), nil
		}),
		"unmodifiableSet(Ljava/util/Set;)Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableSet", &wrapped{a[0].R})), nil
		}),
		"unmodifiableMap("+mp+")"+mp, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableMap", &wrapped{a[0].R})), nil
		}),
		"unmodifiableSortedMap(Ljava/util/SortedMap;)Ljava/util/SortedMap;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableSortedMap", &wrapped{a[0].R})), nil
		}),
		"unmodifiableSortedSet(Ljava/util/SortedSet;)Ljava/util/SortedSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return Ref(t.vm.newGo("java/util/Collections$UnmodifiableSortedSet", &wrapped{a[0].R})), nil
		}),
		"newSetFromMap("+mp+")Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.alloc(t.vm.mustLoad("java/util/LinkedHashSet"))
			o.native = newHashMap(-1, 0.75, true)
			return Ref(o), nil
		}),
	)
	delegate := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(wr(a), name, desc, a[1:]...) })
	}
	unmodView := func(name, desc, class string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(wr(a), name, desc)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(class, &wrapped{v.R})), nil
		})
	}
	unmodMap := []any{
		"size()I", delegate("size", "()I"),
		"isEmpty()Z", delegate("isEmpty", "()Z"),
		"containsKey(" + obj + ")Z", delegate("containsKey", "("+obj+")Z"),
		"containsValue(" + obj + ")Z", delegate("containsValue", "("+obj+")Z"),
		"get(" + obj + ")" + obj, delegate("get", "("+obj+")"+obj),
		"getOrDefault(" + obj + obj + ")" + obj, delegate("getOrDefault", "("+obj+obj+")"+obj),
		"keySet()Ljava/util/Set;", unmodView("keySet", "()Ljava/util/Set;", "java/util/Collections$UnmodifiableSet"),
		"values()" + coll, unmodView("values", "()"+coll, "java/util/Collections$UnmodifiableCollection"),
		"entrySet()Ljava/util/Set;", unmodView("entrySet", "()Ljava/util/Set;", "java/util/Collections$UnmodifiableSet"),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			return t.vcall(wr(a), "equals", "("+obj+")Z", a[1])
		}),
		"hashCode()I", delegate("hashCode", "()I"),
		"toString()Ljava/lang/String;", delegate("toString", "()Ljava/lang/String;"),
		"put(" + obj + obj + ")" + obj, ro, "remove(" + obj + ")" + obj, ro, "putAll(" + mp + ")V", ro, "clear()V", ro,
		"putIfAbsent(" + obj + obj + ")" + obj, ro, "computeIfAbsent(" + obj + "Ljava/util/function/Function;)" + obj, ro,
		"computeIfPresent(" + obj + bif + ")" + obj, ro, "compute(" + obj + bif + ")" + obj, ro, "merge(" + obj + obj + bif + ")" + obj, ro,
		"replaceAll(" + bif + ")V", ro, "remove(" + obj + obj + ")Z", ro, "replace(" + obj + obj + ")" + obj, ro, "replace(" + obj + obj + obj + ")Z", ro,
	}
	defGoClass("java/util/Collections$UnmodifiableMap", "", []string{mp[1 : len(mp)-1], "java/io/Serializable"}, unmodMap...)
	const smap = "java/util/Collections$UnmodifiableSortedMap"
	sortedMapView := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(wr(a), name, desc, a[1:]...)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(smap, &wrapped{v.R})), nil
		})
	}
	const sm = "Ljava/util/SortedMap;"
	defGoClass(smap, "", []string{"java/util/SortedMap", "java/io/Serializable"}, append(slices.Clone(unmodMap),
		"comparator()Ljava/util/Comparator;", delegate("comparator", "()Ljava/util/Comparator;"),
		"firstKey()"+obj, delegate("firstKey", "()"+obj),
		"lastKey()"+obj, delegate("lastKey", "()"+obj),
		"subMap("+obj+obj+")"+sm, sortedMapView("subMap", "("+obj+obj+")"+sm),
		"headMap("+obj+")"+sm, sortedMapView("headMap", "("+obj+")"+sm),
		"tailMap("+obj+")"+sm, sortedMapView("tailMap", "("+obj+")"+sm),
		"putFirst("+obj+obj+")"+obj, ro, "putLast("+obj+obj+")"+obj, ro)...)

	// Comparators. A Go comparator's function takes the calling thread:
	// a comparator may be shared by threads.
	defGoClass("java/util/Comparators$GoComparator", "", []string{"java/util/Comparator", "java/io/Serializable"},
		"compare("+obj+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := a[0].R.native.(cmpFunc)(t, a[1].R, a[2].R)
			return Int(r), exc
		}),
	)
	// by compares with Comparator c, natural order if nil.
	by := func(c *Object) cmpFunc {
		if f, ok := goCmp(c); ok {
			return f
		}
		return func(t *Thread, x, y *Object) (int32, *Object) { return t.comparator(c)(x, y) }
	}
	rev := func(f cmpFunc) cmpFunc {
		return func(t *Thread, x, y *Object) (int32, *Object) { return f(t, y, x) }
	}
	keyCmp := func(key, c *Object) cmpFunc {
		compare := by(c)
		return func(t *Thread, x, y *Object) (int32, *Object) {
			kx, exc := t.apply(key, x)
			if exc != nil {
				return 0, exc
			}
			ky, exc := t.apply(key, y)
			if exc != nil {
				return 0, exc
			}
			return compare(t, kx, ky)
		}
	}
	then := func(first, second cmpFunc) cmpFunc {
		return func(t *Thread, x, y *Object) (int32, *Object) {
			r, exc := first(t, x, y)
			if exc != nil || r != 0 {
				return r, exc
			}
			return second(t, x, y)
		}
	}
	nulls := func(c *Object, first bool) cmpFunc {
		compare := by(c)
		return func(t *Thread, x, y *Object) (int32, *Object) {
			switch {
			case x == nil && y == nil:
				return 0, nil
			case x == nil:
				if first {
					return -1, nil
				}
				return 1, nil
			case y == nil:
				if first {
					return 1, nil
				}
				return -1, nil
			case c == nil:
				return 0, nil
			}
			return compare(t, x, y)
		}
	}
	keyed := func(prim byte, name, desc string) func(key *Object) cmpFunc {
		return func(key *Object) cmpFunc {
			return func(t *Thread, x, y *Object) (int32, *Object) {
				kx, exc := t.vcall(key, name, desc, Ref(x))
				if exc != nil {
					return 0, exc
				}
				ky, exc := t.vcall(key, name, desc, Ref(y))
				if exc != nil {
					return 0, exc
				}
				switch prim {
				case 'J':
					return cmp3(kx.J() < ky.J(), kx.J() > ky.J()), nil
				case 'D':
					return int32(javaCmp(kx.D(), ky.D())), nil
				}
				return cmp3(kx.I() < ky.I(), kx.I() > ky.I()), nil
			}
		}
	}
	comparingInt := keyed('I', "applyAsInt", "("+obj+")I")
	comparingLong := keyed('J', "applyAsLong", "("+obj+")J")
	comparingDouble := keyed('D', "applyAsDouble", "("+obj+")D")
	mk := func(t *Thread, f cmpFunc) (Value, *Object) { return Ref(t.vm.newComparator(f)), nil }
	reg("java/util/Comparator",
		"reversed()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, rev(by(a[0].R))) }),
		"thenComparing(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return mk(t, then(by(a[0].R), by(a[1].R)))
		}),
		"thenComparing(Ljava/util/function/Function;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, then(by(a[0].R), keyCmp(a[1].R, nil)))
		}),
		"thenComparing(Ljava/util/function/Function;Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, then(by(a[0].R), keyCmp(a[1].R, a[2].R)))
		}),
		"thenComparingInt(Ljava/util/function/ToIntFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, then(by(a[0].R), comparingInt(a[1].R)))
		}),
		"thenComparingLong(Ljava/util/function/ToLongFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, then(by(a[0].R), comparingLong(a[1].R)))
		}),
		"thenComparingDouble(Ljava/util/function/ToDoubleFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, then(by(a[0].R), comparingDouble(a[1].R)))
		}),
		"naturalOrder()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, by(nil)) }),
		"reverseOrder()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, rev(by(nil))) }),
		"comparing(Ljava/util/function/Function;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return mk(t, keyCmp(a[0].R, nil))
		}),
		"comparing(Ljava/util/function/Function;Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			return mk(t, keyCmp(a[0].R, a[1].R))
		}),
		"comparingInt(Ljava/util/function/ToIntFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, comparingInt(a[0].R))
		}),
		"comparingLong(Ljava/util/function/ToLongFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, comparingLong(a[0].R))
		}),
		"comparingDouble(Ljava/util/function/ToDoubleFunction;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, comparingDouble(a[0].R))
		}),
		"nullsFirst(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, nulls(a[0].R, true)) }),
		"nullsLast(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, nulls(a[0].R, false)) }),
	)
	reg("java/util/Collections",
		"reverseOrder()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, rev(by(nil))) }),
		"reverseOrder(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return mk(t, rev(by(nil)))
			}
			return mk(t, rev(by(a[0].R)))
		}),
	)
	byEntry := func(c *Object, key bool) cmpFunc {
		compare := by(c)
		return func(t *Thread, x, y *Object) (int32, *Object) {
			kx, vx, exc := t.entryKV(x)
			if exc != nil {
				return 0, exc
			}
			ky, vy, exc := t.entryKV(y)
			if exc != nil {
				return 0, exc
			}
			if key {
				return compare(t, kx, ky)
			}
			return compare(t, vx, vy)
		}
	}
	reg("java/util/Map$Entry",
		"comparingByKey()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, byEntry(nil, true)) }),
		"comparingByValue()Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) { return mk(t, byEntry(nil, false)) }),
		"comparingByKey(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, byEntry(a[0].R, true))
		}),
		"comparingByValue(Ljava/util/Comparator;)Ljava/util/Comparator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return mk(t, byEntry(a[0].R, false))
		}),
		"copyOf(Ljava/util/Map$Entry;)Ljava/util/Map$Entry;", nat(func(t *Thread, a []Value) (Value, *Object) {
			k, v, exc := t.entryKV(a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.entryObj(&hnode{key: k, val: v})), nil
		}),
	)
}

type viewIter struct {
	it   *Object
	kind byte
}
