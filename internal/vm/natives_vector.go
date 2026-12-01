package vm

import (
	"math/bits"
	"slices"
	"strings"
)

// Vector and Stack: ArrayList's algorithms, holding the vector's
// monitor, and BitSet, on a []uint64 payload.

func init() {
	const obj = "Ljava/lang/Object;"
	copyNatives("java/util/ArrayList", "java/util/Vector", syncAll)
	vec := func(a []Value) *arrayList { return a[0].R.native.(*arrayList) }
	at := func(t *Thread, l *arrayList, i int) *Object {
		if i < 0 || i >= len(l.a) {
			return t.throwNew("java/lang/ArrayIndexOutOfBoundsException", itoa(i)+" >= "+itoa(len(l.a)))
		}
		return nil
	}
	empty := func(t *Thread) *Object { return t.throwNew("java/util/NoSuchElementException", "") }
	vecNatives := []any{
		"<init>(II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal Capacity: "+itoa(a[1].I()))
			}
			a[0].R.native = &arrayList{a: make([]*Object, 0, a[1].I())}
			return void, nil
		}),
		"elementAt(I)" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if exc := at(t, l, int(a[1].I())); exc != nil {
				return void, exc
			}
			return Ref(l.a[a[1].I()]), nil
		}),
		"firstElement()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := vec(a); len(l.a) > 0 {
				return Ref(l.a[0]), nil
			}
			return void, empty(t)
		}),
		"lastElement()" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := vec(a); len(l.a) > 0 {
				return Ref(l.a[len(l.a)-1]), nil
			}
			return void, empty(t)
		}),
		"setElementAt(" + obj + "I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if exc := at(t, l, int(a[2].I())); exc != nil {
				return void, exc
			}
			l.a[a[2].I()] = a[1].R
			return void, nil
		}),
		"removeElementAt(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if exc := at(t, l, int(a[1].I())); exc != nil {
				return void, exc
			}
			l.a = slices.Delete(l.a, int(a[1].I()), int(a[1].I())+1)
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"insertElementAt(" + obj + "I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, i := vec(a), int(a[2].I())
			if i < 0 || i > len(l.a) {
				return void, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", itoa(i)+" > "+itoa(len(l.a)))
			}
			l.a = slices.Insert(l.a, i, a[1].R)
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"addElement(" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			l.a = append(l.a, a[1].R)
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"removeElement(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "remove", "("+obj+")Z", a[1])
		}),
		"removeAllElements()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			vec(a).a = nil
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"indexOf(" + obj + "I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			for i := max(0, int(a[2].I())); i < len(l.a); i++ {
				eq, exc := t.equalsNullable(a[1].R, l.a[i])
				if exc != nil {
					return void, exc
				}
				if eq {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"lastIndexOf(" + obj + "I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if int(a[2].I()) >= len(l.a) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", itoa(a[2].I())+" >= "+itoa(len(l.a)))
			}
			for i := int(a[2].I()); i >= 0; i-- {
				eq, exc := t.equalsNullable(a[1].R, l.a[i])
				if exc != nil {
					return void, exc
				}
				if eq {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"capacity()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(max(10, cap(vec(a).a)))), nil }),
		"setSize(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, n := vec(a), int(a[1].I())
			if n < 0 {
				return void, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", itoa(n))
			}
			if n < len(l.a) {
				clear(l.a[n:])
				l.a = l.a[:n]
			} else {
				l.a = append(l.a, make([]*Object, n-len(l.a))...)
			}
			t.bumpMod(a[0].R)
			return void, nil
		}),
		"copyInto([" + obj + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if a[1].R == nil {
				return void, t.npe("")
			}
			dst := a[1].R.native.([]*Object)
			if len(dst) < len(l.a) {
				return void, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "arraycopy: last destination index "+itoa(len(l.a))+" out of bounds for length "+itoa(len(dst)))
			}
			copy(dst, l.a)
			return void, nil
		}),
		"elements()Ljava/util/Enumeration;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: slices.Clone(vec(a).a)})), nil
		}),
	}
	for i := 1; i < len(vecNatives); i += 2 {
		if !strings.HasPrefix(vecNatives[i-1].(string), "<init>") {
			vecNatives[i] = syncWrap(vecNatives[i].(Native))
		}
	}
	reg("java/util/Vector", vecNatives...)
	for _, k := range []string{"containsAll(Ljava/util/Collection;)Z", "toString()Ljava/lang/String;"} {
		natives["java/util/Vector."+k] = syncWrap(natives["java/util/AbstractCollection."+k])
	}

	reg("java/util/Stack",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &arrayList{}; return void, nil }),
		"push("+obj+")"+obj, syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			l.a = append(l.a, a[1].R)
			t.bumpMod(a[0].R)
			return a[1], nil
		})),
		"pop()"+obj, syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if len(l.a) == 0 {
				return void, t.throwNew("java/util/EmptyStackException", "")
			}
			x := l.a[len(l.a)-1]
			l.a[len(l.a)-1] = nil
			l.a = l.a[:len(l.a)-1]
			t.bumpMod(a[0].R)
			return Ref(x), nil
		})),
		"peek()"+obj, syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			if len(l.a) == 0 {
				return void, t.throwNew("java/util/EmptyStackException", "")
			}
			return Ref(l.a[len(l.a)-1]), nil
		})),
		"empty()Z", syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(vec(a).a) == 0), nil })),
		"search("+obj+")I", syncWrap(nat(func(t *Thread, a []Value) (Value, *Object) {
			l := vec(a)
			for i := len(l.a) - 1; i >= 0; i-- {
				eq, exc := t.equalsNullable(a[1].R, l.a[i])
				if exc != nil {
					return void, exc
				}
				if eq {
					return Int(int32(len(l.a) - i)), nil
				}
			}
			return Int(-1), nil
		})),
	)
	regBitSet()
}

// equalsNullable is Objects.equals(a, b).
func (t *Thread) equalsNullable(a, b *Object) (bool, *Object) {
	if a == nil || b == nil {
		return a == b, nil
	}
	return t.equals(a, b)
}

// bitSet is a BitSet's payload: its words, without trailing zero words.
type bitSet struct{ w []uint64 }

func (b *bitSet) clone() any { return &bitSet{w: slices.Clone(b.w)} }

func (b *bitSet) trim() {
	n := len(b.w)
	for n > 0 && b.w[n-1] == 0 {
		n--
	}
	b.w = b.w[:n]
}

func (b *bitSet) get(i int) bool {
	return i>>6 < len(b.w) && b.w[i>>6]&(1<<(i&63)) != 0
}

func (b *bitSet) grow(words int) {
	if words > len(b.w) {
		b.w = append(b.w, make([]uint64, words-len(b.w))...)
	}
}

// apply sets (op 1), clears (op 0) or flips (op 2) bits [from, to).
func (b *bitSet) apply(from, to, op int) {
	if from >= to {
		return
	}
	if op != 0 {
		b.grow((to + 63) >> 6)
	}
	for i := from; i < to; {
		w := i >> 6
		if w >= len(b.w) {
			break
		}
		lo := i & 63
		hi := min(64, lo+to-i)
		var mask uint64
		if hi-lo == 64 {
			mask = ^uint64(0)
		} else {
			mask = (uint64(1)<<(hi-lo) - 1) << lo
		}
		switch op {
		case 0:
			b.w[w] &^= mask
		case 1:
			b.w[w] |= mask
		case 2:
			b.w[w] ^= mask
		}
		i += hi - lo
	}
	b.trim()
}

func (b *bitSet) length() int {
	if len(b.w) == 0 {
		return 0
	}
	return 64*(len(b.w)-1) + 64 - bits.LeadingZeros64(b.w[len(b.w)-1])
}

func (b *bitSet) nextSet(i int) int {
	for w := i >> 6; w < len(b.w); w++ {
		x := b.w[w]
		if w == i>>6 {
			x &= ^uint64(0) << (i & 63)
		}
		if x != 0 {
			return w*64 + bits.TrailingZeros64(x)
		}
	}
	return -1
}

func (b *bitSet) nextClear(i int) int {
	for ; b.get(i); i++ {
	}
	return i
}

func regBitSet() {
	const bs = "Ljava/util/BitSet;"
	const obj = "Ljava/lang/Object;"
	of := func(o *Object) *bitSet { return o.native.(*bitSet) }
	self := func(a []Value) *bitSet { return of(a[0].R) }
	idx := func(t *Thread, name string, i int32) *Object {
		if i < 0 {
			return t.throwNew("java/lang/IndexOutOfBoundsException", name+" < 0: "+itoa(i))
		}
		return nil
	}
	rng := func(t *Thread, from, to int32) *Object {
		if from < 0 {
			return t.throwNew("java/lang/IndexOutOfBoundsException", "fromIndex < 0: "+itoa(from))
		}
		if to < 0 {
			return t.throwNew("java/lang/IndexOutOfBoundsException", "toIndex < 0: "+itoa(to))
		}
		if from > to {
			return t.throwNew("java/lang/IndexOutOfBoundsException", "fromIndex: "+itoa(from)+" > toIndex: "+itoa(to))
		}
		return nil
	}
	op1 := func(op int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := idx(t, "bitIndex", a[1].I()); exc != nil {
				return void, exc
			}
			i := int(a[1].I())
			self(a).apply(i, i+1, op)
			return void, nil
		})
	}
	op2 := func(op int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := rng(t, a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			self(a).apply(int(a[1].I()), int(a[2].I()), op)
			return void, nil
		})
	}
	logic := func(f func(x, y uint64) uint64) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b, o := self(a), of(a[1].R)
			n := max(len(b.w), len(o.w))
			b.grow(n)
			for i := range n {
				var y uint64
				if i < len(o.w) {
					y = o.w[i]
				}
				b.w[i] = f(b.w[i], y)
			}
			b.trim()
			return void, nil
		})
	}
	newBS := func(t *Thread, w []uint64) *Object {
		o := t.vm.alloc(t.vm.mustLoad("java/util/BitSet"))
		b := &bitSet{w: w}
		b.trim()
		o.native = b
		return o
	}
	reg("java/util/BitSet",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &bitSet{}; return void, nil }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/NegativeArraySizeException", "nbits < 0: "+itoa(a[1].I()))
			}
			a[0].R.native = &bitSet{}
			return void, nil
		}),
		"set(I)V", op1(1),
		"set(IZ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := idx(t, "bitIndex", a[1].I()); exc != nil {
				return void, exc
			}
			i := int(a[1].I())
			op := 0
			if a[2].Z() {
				op = 1
			}
			self(a).apply(i, i+1, op)
			return void, nil
		}),
		"set(II)V", op2(1),
		"set(IIZ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := rng(t, a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			op := 0
			if a[3].Z() {
				op = 1
			}
			self(a).apply(int(a[1].I()), int(a[2].I()), op)
			return void, nil
		}),
		"clear(I)V", op1(0),
		"clear(II)V", op2(0),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) { self(a).w = nil; return void, nil }),
		"flip(I)V", op1(2),
		"flip(II)V", op2(2),
		"get(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := idx(t, "bitIndex", a[1].I()); exc != nil {
				return void, exc
			}
			return Bool(self(a).get(int(a[1].I()))), nil
		}),
		"get(II)"+bs, nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := rng(t, a[1].I(), a[2].I()); exc != nil {
				return void, exc
			}
			b := self(a)
			r := &bitSet{}
			for i := b.nextSet(int(a[1].I())); i >= 0 && i < int(a[2].I()); i = b.nextSet(i + 1) {
				j := i - int(a[1].I())
				r.apply(j, j+1, 1)
			}
			o := newBS(t, r.w)
			return Ref(o), nil
		}),
		"cardinality()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := 0
			for _, w := range self(a).w {
				n += bits.OnesCount64(w)
			}
			return Int(int32(n)), nil
		}),
		"length()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(self(a).length())), nil }),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(max(64, 64*len(self(a).w)))), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(self(a).w) == 0), nil }),
		"nextSetBit(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := idx(t, "fromIndex", a[1].I()); exc != nil {
				return void, exc
			}
			return Int(int32(self(a).nextSet(int(a[1].I())))), nil
		}),
		"nextClearBit(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := idx(t, "fromIndex", a[1].I()); exc != nil {
				return void, exc
			}
			return Int(int32(self(a).nextClear(int(a[1].I())))), nil
		}),
		"previousSetBit(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := self(a)
			for i := int(a[1].I()); i >= 0; i-- {
				if b.get(i) {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"previousClearBit(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := self(a)
			for i := int(a[1].I()); i >= 0; i-- {
				if !b.get(i) {
					return Int(int32(i)), nil
				}
			}
			return Int(-1), nil
		}),
		"and("+bs+")V", logic(func(x, y uint64) uint64 { return x & y }),
		"or("+bs+")V", logic(func(x, y uint64) uint64 { return x | y }),
		"xor("+bs+")V", logic(func(x, y uint64) uint64 { return x ^ y }),
		"andNot("+bs+")V", logic(func(x, y uint64) uint64 { return x &^ y }),
		"intersects("+bs+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, o := self(a), of(a[1].R)
			for i := range min(len(b.w), len(o.w)) {
				if b.w[i]&o.w[i] != 0 {
					return Bool(true), nil
				}
			}
			return Bool(false), nil
		}),
		"toLongArray()[J", nat(func(t *Thread, a []Value) (Value, *Object) {
			w := self(a).w
			arr := t.vm.newPrimArray('J', len(w))
			for i, x := range w {
				arr.native.([]int64)[i] = int64(x)
			}
			return Ref(arr), nil
		}),
		"toByteArray()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := self(a)
			n := (b.length() + 7) / 8
			arr := t.vm.newPrimArray('B', n)
			for i := range n {
				arr.native.([]int8)[i] = int8(b.w[i/8] >> (8 * (i % 8)))
			}
			return Ref(arr), nil
		}),
		"valueOf([J)"+bs, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			ls := a[0].R.native.([]int64)
			w := make([]uint64, len(ls))
			for i, x := range ls {
				w[i] = uint64(x)
			}
			return Ref(newBS(t, w)), nil
		}),
		"valueOf([B)"+bs, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			bs := a[0].R.native.([]int8)
			w := make([]uint64, (len(bs)+7)/8)
			for i, x := range bs {
				w[i/8] |= uint64(uint8(x)) << (8 * (i % 8))
			}
			return Ref(newBS(t, w)), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil || !o.class.SubclassOf(t.vm.mustLoad("java/util/BitSet")) {
				return Bool(false), nil
			}
			return Bool(slices.Equal(self(a).w, of(o).w)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h := uint64(1234)
			w := self(a).w
			for i := len(w) - 1; i >= 0; i-- {
				h ^= w[i] * uint64(i+1)
			}
			return Int(int32(h>>32) ^ int32(h)), nil
		}),
		"clone()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(newBS(t, slices.Clone(self(a).w))), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := self(a)
			var sb strings.Builder
			sb.WriteByte('{')
			for i := b.nextSet(0); i >= 0; i = b.nextSet(i + 1) {
				if sb.Len() > 1 {
					sb.WriteString(", ")
				}
				sb.WriteString(itoa(i))
			}
			sb.WriteByte('}')
			return Ref(t.vm.NewString(sb.String())), nil
		}),
	)
}

func nat(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
