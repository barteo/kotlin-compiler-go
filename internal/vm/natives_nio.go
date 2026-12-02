package vm

import (
	"fmt"
	"runtime"
)

// java.nio's heap buffers. Every buffer, of any element type, is an
// object of a Go class named as the JDK's implementation class is
// (HeapByteBuffer, HeapIntBufferR, ByteBufferAsIntBufferB, ...) whose
// payload is an *nbuf. A buffer reads and writes the Java array it
// wraps, so wrapping, slicing and views share elements as the JDK's do.

type nbuf struct {
	kind   byte     // the element type: B, C, S, I, J, F or D
	arr    *Object  // the backing array: of kind, or a byte[] for a view
	str    []uint16 // CharBuffer.wrap(CharSequence)'s chars, if not nil
	view   bool     // a view over a ByteBuffer's bytes
	vbig   bool     // a view's byte order
	off    int      // where element 0 is in arr: bytes for a view
	pos    int
	lim    int
	cap    int
	mark   int
	ro     bool
	big    bool // a ByteBuffer's byte order
	direct bool
}

const nioKinds = "BCSIJFD"

func nioName(k byte) string {
	switch k {
	case 'B':
		return "Byte"
	case 'C':
		return "Char"
	case 'S':
		return "Short"
	case 'I':
		return "Int"
	case 'J':
		return "Long"
	case 'F':
		return "Float"
	}
	return "Double"
}

func nioSize(k byte) int {
	switch k {
	case 'B':
		return 1
	case 'C', 'S':
		return 2
	case 'I', 'F':
		return 4
	}
	return 8
}

func (b *nbuf) className() string {
	k := nioName(b.kind)
	r := ""
	if b.ro {
		r = "R"
	}
	switch {
	case b.str != nil:
		return "java/nio/StringCharBuffer"
	case b.view:
		bo := "L"
		if b.vbig {
			bo = "B"
		}
		return "java/nio/ByteBufferAs" + k + "Buffer" + r + bo
	case b.direct:
		return "java/nio/DirectByteBuffer" + r
	}
	return "java/nio/Heap" + k + "Buffer" + r
}

// unit is how far apart elements are in the backing array.
func (b *nbuf) unit() int {
	if b.view {
		return nioSize(b.kind)
	}
	return 1
}

func (b *nbuf) rem() int { return b.lim - b.pos }

func arrGet(arr *Object, i int) Value {
	switch a := arr.native.(type) {
	case []int8:
		return Int(int32(a[i]))
	case []uint16:
		return Int(int32(a[i]))
	case []int16:
		return Int(int32(a[i]))
	case []int32:
		return Int(a[i])
	case []int64:
		return Long(a[i])
	case []float32:
		return Float(a[i])
	case []float64:
		return Double(a[i])
	}
	return Value{}
}

func arrSet(arr *Object, i int, v Value) {
	switch a := arr.native.(type) {
	case []int8:
		a[i] = int8(v.I())
	case []uint16:
		a[i] = uint16(v.I())
	case []int16:
		a[i] = int16(v.I())
	case []int32:
		a[i] = v.I()
	case []int64:
		a[i] = v.J()
	case []float32:
		a[i] = v.F()
	case []float64:
		a[i] = v.D()
	}
}

func arrLen(arr *Object) int {
	switch a := arr.native.(type) {
	case []int8:
		return len(a)
	case []uint16:
		return len(a)
	case []int16:
		return len(a)
	case []int32:
		return len(a)
	case []int64:
		return len(a)
	case []float32:
		return len(a)
	case []float64:
		return len(a)
	}
	return 0
}

// rawGet reads n bytes at p as an unsigned number in a byte order.
func rawGet(bs []int8, p, n int, big bool) uint64 {
	var u uint64
	for i := 0; i < n; i++ {
		x := bs[p+n-1-i]
		if big {
			x = bs[p+i]
		}
		u = u<<8 | uint64(uint8(x))
	}
	return u
}

func rawPut(bs []int8, p, n int, big bool, u uint64) {
	for i := n - 1; i >= 0; i-- {
		if big {
			bs[p+i] = int8(uint8(u))
		} else {
			bs[p+n-1-i] = int8(uint8(u))
		}
		u >>= 8
	}
}

func rawValue(k byte, u uint64) Value {
	switch k {
	case 'C':
		return Int(int32(uint16(u)))
	case 'S':
		return Int(int32(int16(u)))
	case 'I':
		return Int(int32(u))
	case 'J':
		return Long(int64(u))
	case 'F':
		return Value{N: u & 0xFFFFFFFF}
	}
	return Value{N: u}
}

func valueRaw(k byte, v Value) uint64 {
	switch k {
	case 'C', 'S':
		return uint64(uint16(v.N))
	case 'I', 'F':
		return uint64(uint32(v.N))
	}
	return v.N
}

// at returns element i, counted from the buffer's element 0.
func (b *nbuf) at(i int) Value {
	switch {
	case b.str != nil:
		return Int(int32(b.str[b.off+i]))
	case b.view:
		sz := nioSize(b.kind)
		return rawValue(b.kind, rawGet(b.arr.native.([]int8), b.off+i*sz, sz, b.vbig))
	}
	return arrGet(b.arr, b.off+i)
}

func (b *nbuf) set(i int, v Value) {
	if b.view {
		sz := nioSize(b.kind)
		rawPut(b.arr.native.([]int8), b.off+i*sz, sz, b.vbig, valueRaw(b.kind, v))
		return
	}
	arrSet(b.arr, b.off+i, v)
}

func (t *Thread) newBuf(b *nbuf) Value { return Ref(t.vm.newGo(b.className(), b)) }

// allocBuf makes a heap buffer of n new elements.
func (t *Thread) allocBuf(k byte, n int) *nbuf {
	return &nbuf{kind: k, arr: t.vm.newPrimArray(k, n), lim: n, cap: n, mark: -1, big: true}
}

func (t *Thread) bufArg(v Value) (*nbuf, *Object) {
	if v.R == nil {
		return nil, t.npe("")
	}
	b, ok := v.R.native.(*nbuf)
	if !ok {
		return nil, t.throwNew("java/lang/UnsupportedOperationException", "kc run: a buffer class of the program's own")
	}
	return b, nil
}

func (t *Thread) underflow() *Object { return t.throwNew("java/nio/BufferUnderflowException", "") }
func (t *Thread) overflow() *Object  { return t.throwNew("java/nio/BufferOverflowException", "") }
func (t *Thread) readOnly() *Object  { return t.throwNew("java/nio/ReadOnlyBufferException", "") }
func (t *Thread) bufIndex() *Object  { return t.throwNew("java/lang/IndexOutOfBoundsException", "") }

// checkFromIndexSize is Objects.checkFromIndexSize.
func (t *Thread) checkFromIndexSize(off, n, length int) *Object {
	if off < 0 || n < 0 || length < 0 || off > length-n {
		return t.throwNew("java/lang/IndexOutOfBoundsException", fmt.Sprintf("Range [%d, %d + %d) out of bounds for length %d", off, off, n, length))
	}
	return nil
}

// checkFromToIndex is Objects.checkFromToIndex.
func (t *Thread) checkFromToIndex(from, to, length int) *Object {
	if from < 0 || from > to || to > length {
		return t.throwNew("java/lang/IndexOutOfBoundsException", fmt.Sprintf("Range [%d, %d) out of bounds for length %d", from, to, length))
	}
	return nil
}

// next takes n units at the position for a relative get.
func (b *nbuf) next(t *Thread, n int) (int, *Object) {
	if b.lim-b.pos < n {
		return 0, t.underflow()
	}
	p := b.pos
	b.pos += n
	return p, nil
}

// nextPut takes n units at the position for a relative put.
func (b *nbuf) nextPut(t *Thread, n int) (int, *Object) {
	if b.ro {
		return 0, t.readOnly()
	}
	if b.lim-b.pos < n {
		return 0, t.overflow()
	}
	p := b.pos
	b.pos += n
	return p, nil
}

// index checks an absolute index of n units.
func (b *nbuf) index(t *Thread, i, n int) *Object {
	if i < 0 || n > b.lim-i {
		return t.bufIndex()
	}
	return nil
}

func (b *nbuf) setPosition(t *Thread, n int) *Object {
	if n > b.lim || n < 0 {
		if n < 0 {
			return t.throwNew("java/lang/IllegalArgumentException", fmt.Sprintf("newPosition < 0: (%d < 0)", n))
		}
		return t.throwNew("java/lang/IllegalArgumentException", fmt.Sprintf("newPosition > limit: (%d > %d)", n, b.lim))
	}
	if b.mark > n {
		b.mark = -1
	}
	b.pos = n
	return nil
}

func (b *nbuf) setLimit(t *Thread, n int) *Object {
	if n > b.cap || n < 0 {
		if n < 0 {
			return t.throwNew("java/lang/IllegalArgumentException", fmt.Sprintf("newLimit < 0: (%d < 0)", n))
		}
		return t.throwNew("java/lang/IllegalArgumentException", fmt.Sprintf("newLimit > capacity: (%d > %d)", n, b.cap))
	}
	b.lim = n
	if b.pos > n {
		b.pos = n
	}
	if b.mark > n {
		b.mark = -1
	}
	return nil
}

// derive returns a buffer over the same elements from index i on, n
// long: a slice, or with i = 0 and n = cap, a duplicate.
func (b *nbuf) derive(i, n int) *nbuf {
	d := *b
	d.off = b.off + i*b.unit()
	d.pos, d.lim, d.cap, d.mark = 0, n, n, -1
	if b.kind == 'B' {
		d.big = true
	}
	return &d
}

func (b *nbuf) dup() *nbuf {
	d := *b
	if b.kind == 'B' {
		d.big = true
	}
	return &d
}

func (b *nbuf) hasArray() bool { return b.arr != nil && !b.view && !b.ro && b.str == nil }

// nativeBig reports whether the machine is big-endian.
func nativeBig() bool {
	switch runtime.GOARCH {
	case "ppc64", "s390x", "mips", "mips64":
		return true
	}
	return false
}

func (b *nbuf) bigEndian() bool {
	switch {
	case b.kind == 'B':
		return b.big
	case b.view:
		return b.vbig
	}
	return nativeBig()
}

func elemEqual(k byte, x, y Value) bool {
	switch k {
	case 'F':
		return x.F() == y.F() || x.F() != x.F() && y.F() != y.F()
	case 'D':
		return x.D() == y.D() || x.D() != x.D() && y.D() != y.D()
	}
	return x.N == y.N
}

func elemCompare(k byte, x, y Value) int32 {
	switch k {
	case 'B', 'C', 'S':
		return x.I() - y.I()
	case 'I':
		return cmp3(x.I() < y.I(), x.I() > y.I())
	case 'J':
		return cmp3(x.J() < y.J(), x.J() > y.J())
	case 'F':
		a, b := x.F(), y.F()
		switch {
		case a < b:
			return -1
		case a > b:
			return 1
		case a == b:
			return 0
		case a != a:
			if b != b {
				return 0
			}
			return 1
		}
		return -1
	}
	a, b := x.D(), y.D()
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	case a == b:
		return 0
	case a != a:
		if b != b {
			return 0
		}
		return 1
	}
	return -1
}

func elemHash(k byte, v Value) int32 {
	switch k {
	case 'J':
		return int32(v.J())
	case 'F':
		return f2i(float64(v.F()))
	case 'D':
		return f2i(v.D())
	}
	return v.I()
}

func bufMismatch(a, b *nbuf) int {
	n := min(a.rem(), b.rem())
	for i := 0; i < n; i++ {
		if !elemEqual(a.kind, a.at(a.pos+i), b.at(b.pos+i)) {
			return i
		}
	}
	if a.rem() != b.rem() {
		return n
	}
	return -1
}

// chars returns a CharBuffer's remaining chars.
func (b *nbuf) chars() []uint16 {
	cs := make([]uint16, b.rem())
	for i := range cs {
		cs[i] = uint16(b.at(b.pos + i).I())
	}
	return cs
}

// remainingBytes returns a ByteBuffer's remaining bytes, moving its
// position to its limit if consume.
func (b *nbuf) remainingBytes(consume bool) []int8 {
	bs := make([]int8, b.rem())
	for i := range bs {
		bs[i] = int8(b.at(b.pos + i).I())
	}
	if consume {
		b.pos = b.lim
	}
	return bs
}

func (t *Thread) byteOrder(big bool) (Value, *Object) {
	n := "LITTLE_ENDIAN"
	if big {
		n = "BIG_ENDIAN"
	}
	o, exc := t.staticRef("java/nio/ByteOrder", n)
	return Ref(o), exc
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	nb := func(a []Value) *nbuf { return a[0].R.native.(*nbuf) }

	clinits["java/nio/ByteOrder"] = func(t *Thread, c *Class) *Object {
		for _, n := range []string{"BIG_ENDIAN", "LITTLE_ENDIAN"} {
			o := t.vm.alloc(c)
			o.native = n
			setStatic(c, n, Ref(o))
		}
		return nil
	}
	reg("java/nio/ByteOrder",
		"nativeOrder()Ljava/nio/ByteOrder;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.byteOrder(nativeBig()) }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(a[0].R.native.(string)), nil }),
	)

	// Buffer's own methods, of every element type.
	const bufD = "Ljava/nio/Buffer;"
	pos := func(self string) []any {
		return []any{
			"position(I)" + self, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nb(a).setPosition(t, int(a[1].I())) }),
			"limit(I)" + self, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nb(a).setLimit(t, int(a[1].I())) }),
			"mark()" + self, nat(func(t *Thread, a []Value) (Value, *Object) { b := nb(a); b.mark = b.pos; return a[0], nil }),
			"reset()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				if b.mark < 0 {
					return void, t.throwNew("java/nio/InvalidMarkException", "")
				}
				b.pos = b.mark
				return a[0], nil
			}),
			"clear()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				b.pos, b.lim, b.mark = 0, b.cap, -1
				return a[0], nil
			}),
			"flip()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				b.lim, b.pos, b.mark = b.pos, 0, -1
				return a[0], nil
			}),
			"rewind()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				b.pos, b.mark = 0, -1
				return a[0], nil
			}),
		}
	}
	reg("java/nio/Buffer", pos(bufD)...)
	reg("java/nio/Buffer",
		"capacity()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(nb(a).cap)), nil }),
		"position()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(nb(a).pos)), nil }),
		"limit()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(nb(a).lim)), nil }),
		"remaining()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(nb(a).rem())), nil }),
		"hasRemaining()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nb(a).rem() > 0), nil }),
	)

	for i := 0; i < len(nioKinds); i++ {
		k := nioKinds[i]
		abs := "java/nio/" + nioName(k) + "Buffer"
		ms := bufMethods(k, nat, nb)
		ms = append(ms, pos("L"+abs+";")...)
		reg(abs, ms...)
		reg(abs, bufStatics(k, nat)...)
		names := []string{"java/nio/Heap" + nioName(k) + "Buffer", "java/nio/Heap" + nioName(k) + "BufferR"}
		if k == 'B' {
			names = append(names, "java/nio/DirectByteBuffer", "java/nio/DirectByteBufferR")
		} else {
			for _, s := range []string{"B", "L", "RB", "RL"} {
				names = append(names, "java/nio/ByteBufferAs"+nioName(k)+"Buffer"+s)
			}
		}
		if k == 'C' {
			names = append(names, "java/nio/StringCharBuffer")
		}
		for _, n := range names {
			defGoClass(n, abs, nil, ms...)
		}
	}
	regCoding(nat)
	regBufferUsers(nat)
}

// bufStatics returns a buffer class's factories.
func bufStatics(k byte, nat func(func(*Thread, []Value) (Value, *Object)) Native) []any {
	self := "Ljava/nio/" + nioName(k) + "Buffer;"
	arrD := "[" + string(k)
	alloc := func(direct bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			n := int(a[0].I())
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", fmt.Sprintf("capacity < 0: (%d < 0)", n))
			}
			b := t.allocBuf(k, n)
			b.direct = direct
			return t.newBuf(b), nil
		})
	}
	wrap := func(arr *Object, off, n int) *nbuf {
		return &nbuf{kind: k, arr: arr, pos: off, lim: off + n, cap: arrLen(arr), mark: -1, big: true}
	}
	ms := []any{
		"allocate(I)" + self, alloc(false),
		"wrap(" + arrD + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			off, n := int(a[1].I()), int(a[2].I())
			if off < 0 || n < 0 || off > arrLen(a[0].R)-n {
				return void, t.bufIndex()
			}
			return t.newBuf(wrap(a[0].R, off, n)), nil
		}),
		"wrap(" + arrD + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return t.newBuf(wrap(a[0].R, 0, arrLen(a[0].R))), nil
		}),
	}
	switch k {
	case 'B':
		ms = append(ms, "allocateDirect(I)"+self, alloc(true))
	case 'C':
		wrapCS := func(t *Thread, v Value, start, end int, whole bool) (Value, *Object) {
			cs, exc := t.charSeq(v.R)
			if exc != nil {
				return void, exc
			}
			if whole {
				end = len(cs)
			} else if exc := t.checkFromToIndex(start, end, len(cs)); exc != nil {
				return void, exc
			}
			return t.newBuf(&nbuf{kind: 'C', str: append([]uint16{}, cs...), pos: start, lim: end, cap: len(cs), mark: -1, ro: true}), nil
		}
		ms = append(ms,
			"wrap(Ljava/lang/CharSequence;II)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				return wrapCS(t, a[0], int(a[1].I()), int(a[2].I()), false)
			}),
			"wrap(Ljava/lang/CharSequence;)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				return wrapCS(t, a[0], 0, 0, true)
			}),
		)
	}
	return ms
}

// bufMethods returns the instance methods of a buffer class.
func bufMethods(k byte, nat func(func(*Thread, []Value) (Value, *Object)) Native, nb func([]Value) *nbuf) []any {
	name := nioName(k)
	self := "Ljava/nio/" + name + "Buffer;"
	e := string(k)
	arrD := "[" + e
	const bufD = "Ljava/nio/Buffer;"

	slice := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		return t.newBuf(b.derive(b.pos, b.rem())), nil
	})
	sliceAt := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		i, n := int(a[1].I()), int(a[2].I())
		if exc := t.checkFromIndexSize(i, n, b.lim); exc != nil {
			return void, exc
		}
		return t.newBuf(b.derive(i, n)), nil
	})
	dup := nat(func(t *Thread, a []Value) (Value, *Object) { return t.newBuf(nb(a).dup()), nil })
	arrayOf := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		if b.ro && b.arr != nil && !b.view {
			return void, t.readOnly()
		}
		if !b.hasArray() {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "")
		}
		return Ref(b.arr), nil
	})

	// getArr copies n elements from index i into an array at off.
	getArr := func(t *Thread, b *nbuf, i int, arr *Object, off, n int) {
		for j := 0; j < n; j++ {
			arrSet(arr, off+j, b.at(i+j))
		}
	}
	putArr := func(t *Thread, b *nbuf, i int, arr *Object, off, n int) {
		for j := 0; j < n; j++ {
			b.set(i+j, arrGet(arr, off+j))
		}
	}
	// copyFrom copies n elements of src from index si to b at index bi,
	// through a copy, as the two may share an array.
	copyFrom := func(b *nbuf, bi int, src *nbuf, si, n int) {
		vs := make([]Value, n)
		for j := range vs {
			vs[j] = src.at(si + j)
		}
		for j, v := range vs {
			b.set(bi+j, v)
		}
	}
	bulkGet := func(t *Thread, a []Value, off, n int) (Value, *Object) {
		b := nb(a)
		if a[1].R == nil {
			return void, t.npe("")
		}
		if exc := t.checkFromIndexSize(off, n, arrLen(a[1].R)); exc != nil {
			return void, exc
		}
		p, exc := b.next(t, n)
		if exc != nil {
			return void, exc
		}
		getArr(t, b, p, a[1].R, off, n)
		return a[0], nil
	}
	absGet := func(t *Thread, a []Value, i int, arr *Object, off, n int) (Value, *Object) {
		b := nb(a)
		if arr == nil {
			return void, t.npe("")
		}
		if exc := t.checkFromIndexSize(i, n, b.lim); exc != nil {
			return void, exc
		}
		if exc := t.checkFromIndexSize(off, n, arrLen(arr)); exc != nil {
			return void, exc
		}
		getArr(t, b, i, arr, off, n)
		return a[0], nil
	}
	bulkPut := func(t *Thread, a []Value, off, n int) (Value, *Object) {
		b := nb(a)
		if a[1].R == nil {
			return void, t.npe("")
		}
		if exc := t.checkFromIndexSize(off, n, arrLen(a[1].R)); exc != nil {
			return void, exc
		}
		p, exc := b.nextPut(t, n)
		if exc != nil {
			return void, exc
		}
		putArr(t, b, p, a[1].R, off, n)
		return a[0], nil
	}
	absPut := func(t *Thread, a []Value, i int, arr *Object, off, n int) (Value, *Object) {
		b := nb(a)
		if arr == nil {
			return void, t.npe("")
		}
		if b.ro {
			return void, t.readOnly()
		}
		if exc := t.checkFromIndexSize(i, n, b.lim); exc != nil {
			return void, exc
		}
		if exc := t.checkFromIndexSize(off, n, arrLen(arr)); exc != nil {
			return void, exc
		}
		putArr(t, b, i, arr, off, n)
		return a[0], nil
	}
	ofSameKind := func(o *Object) (*nbuf, bool) {
		x, ok := o.nativeOrNil().(*nbuf)
		return x, ok && x.kind == k
	}
	toString := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		if k == 'C' {
			return t.newString(b.chars()), nil
		}
		return t.str(fmt.Sprintf("%s[pos=%d lim=%d cap=%d]", javaName(b.className()), b.pos, b.lim, b.cap)), nil
	})
	compare := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		o, exc := t.bufArg(a[1])
		if exc != nil {
			return void, exc
		}
		if i := bufMismatch(b, o); i >= 0 && i < min(b.rem(), o.rem()) {
			return Int(elemCompare(k, b.at(b.pos+i), o.at(o.pos+i))), nil
		}
		return Int(int32(b.rem() - o.rem())), nil
	})

	ms := []any{
		"slice()" + self, slice, "slice()" + bufD, slice,
		"slice(II)" + self, sliceAt, "slice(II)" + bufD, sliceAt,
		"duplicate()" + self, dup, "duplicate()" + bufD, dup,
		"asReadOnlyBuffer()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := nb(a).dup()
			d.ro = true
			return t.newBuf(d), nil
		}),
		"get()" + e, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			p, exc := b.next(t, 1)
			if exc != nil {
				return void, exc
			}
			return b.at(p), nil
		}),
		"put(" + e + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			p, exc := b.nextPut(t, 1)
			if exc != nil {
				return void, exc
			}
			b.set(p, a[1])
			return a[0], nil
		}),
		"get(I)" + e, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			i := int(a[1].I())
			if exc := b.index(t, i, 1); exc != nil {
				return void, exc
			}
			return b.at(i), nil
		}),
		"put(I" + e + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			if b.ro {
				return void, t.readOnly()
			}
			i := int(a[1].I())
			if exc := b.index(t, i, 1); exc != nil {
				return void, exc
			}
			b.set(i, a[2])
			return a[0], nil
		}),
		"get(" + arrD + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) { return bulkGet(t, a, int(a[2].I()), int(a[3].I())) }),
		"get(" + arrD + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return bulkGet(t, a, 0, arrLen(a[1].R))
		}),
		"get(I" + arrD + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			return absGet(t, a, int(a[1].I()), a[2].R, int(a[3].I()), int(a[4].I()))
		}),
		"get(I" + arrD + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return absGet(t, a, int(a[1].I()), a[2].R, 0, arrLen(a[2].R))
		}),
		"put(" + self + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			if a[1].R == a[0].R {
				return void, t.throwNew("java/lang/IllegalArgumentException", "The source buffer is this buffer")
			}
			src, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			if b.ro {
				return void, t.readOnly()
			}
			n := src.rem()
			if n > b.rem() {
				return void, t.overflow()
			}
			copyFrom(b, b.pos, src, src.pos, n)
			b.pos += n
			src.pos += n
			return a[0], nil
		}),
		"put(I" + self + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			src, exc := t.bufArg(a[2])
			if exc != nil {
				return void, exc
			}
			i, off, n := int(a[1].I()), int(a[3].I()), int(a[4].I())
			if exc := t.checkFromIndexSize(i, n, b.lim); exc != nil {
				return void, exc
			}
			if exc := t.checkFromIndexSize(off, n, src.lim); exc != nil {
				return void, exc
			}
			if b.ro {
				return void, t.readOnly()
			}
			copyFrom(b, i, src, off, n)
			return a[0], nil
		}),
		"put(" + arrD + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) { return bulkPut(t, a, int(a[2].I()), int(a[3].I())) }),
		"put(" + arrD + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return bulkPut(t, a, 0, arrLen(a[1].R))
		}),
		"put(I" + arrD + "II)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			return absPut(t, a, int(a[1].I()), a[2].R, int(a[3].I()), int(a[4].I()))
		}),
		"put(I" + arrD + ")" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return absPut(t, a, int(a[1].I()), a[2].R, 0, arrLen(a[2].R))
		}),
		"hasArray()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nb(a).hasArray()), nil }),
		"array()" + arrD, arrayOf,
		"array()Ljava/lang/Object;", arrayOf,
		"arrayOffset()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := arrayOf(t, a); exc != nil {
				return void, exc
			}
			return Int(int32(nb(a).off)), nil
		}),
		"compact()" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			if b.ro {
				return void, t.readOnly()
			}
			n := b.rem()
			copyFrom(b, 0, b, b.pos, n)
			b.pos, b.lim, b.mark = n, b.cap, -1
			return a[0], nil
		}),
		"isDirect()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nb(a).direct), nil }),
		"isReadOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nb(a).ro), nil }),
		"toString()Ljava/lang/String;", toString,
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			h := int32(1)
			for i := b.lim - 1; i >= b.pos; i-- {
				h = 31*h + elemHash(k, b.at(i))
			}
			return Int(h), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			o, ok := ofSameKind(a[1].R)
			return Bool(ok && bufMismatch(nb(a), o) < 0), nil
		}),
		"compareTo(" + self + ")I", compare,
		"compareTo(Ljava/lang/Object;)I", compare,
		"mismatch(" + self + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			return Int(int32(bufMismatch(nb(a), o))), nil
		}),
		"order()Ljava/nio/ByteOrder;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.byteOrder(nb(a).bigEndian()) }),
	}
	switch k {
	case 'B':
		ms = append(ms, byteBufMethods(nat, nb)...)
	case 'C':
		ms = append(ms, charBufMethods(nat, nb)...)
	}
	return ms
}

// javaName turns an internal class name into a binary name.
func javaName(n string) string {
	b := []byte(n)
	for i, c := range b {
		if c == '/' {
			b[i] = '.'
		}
	}
	return string(b)
}

// byteBufMethods returns ByteBuffer's own methods: byte order, the
// multi-byte values and the views.
func byteBufMethods(nat func(func(*Thread, []Value) (Value, *Object)) Native, nb func([]Value) *nbuf) []any {
	const self = "Ljava/nio/ByteBuffer;"
	ms := []any{
		"order(Ljava/nio/ByteOrder;)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _ := a[1].R.nativeOrNil().(string)
			nb(a).big = s == "BIG_ENDIAN"
			return a[0], nil
		}),
		"alignmentOffset(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			i, u := int(a[1].I()), int(a[2].I())
			if i < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Index less than zero: "+itoa(i))
			}
			if u < 1 || u&(u-1) != 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Unit size not a power of two: "+itoa(u))
			}
			if u > 8 && !b.direct {
				return void, t.throwNew("java/lang/UnsupportedOperationException", "Unit size unsupported for non-direct buffers: "+itoa(u))
			}
			return Int(int32((16 + b.off + i) & (u - 1))), nil
		}),
		"alignedSlice(I)" + self, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			u := int(a[1].I())
			if u < 1 || u&(u-1) != 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Unit size not a power of two: "+itoa(u))
			}
			if u > 8 && !b.direct {
				return void, t.throwNew("java/lang/UnsupportedOperationException", "Unit size unsupported for non-direct buffers: "+itoa(u))
			}
			addr := func(i int) int { return 16 + b.off + i }
			p := b.pos + (u-addr(b.pos)&(u-1))&(u-1)
			l := b.lim - addr(b.lim)&(u-1)
			if p > b.lim {
				p = b.lim
			}
			if l < p {
				l = p
			}
			d := b.derive(p, l-p)
			return t.newBuf(d), nil
		}),
	}
	for _, k := range []byte("CSIJFD") {
		k := k
		name := nioName(k)
		e := string(k)
		sz := nioSize(k)
		get := func(b *nbuf, i int) Value {
			return rawValue(k, rawGet(b.arr.native.([]int8), b.off+i, sz, b.big))
		}
		put := func(b *nbuf, i int, v Value) {
			rawPut(b.arr.native.([]int8), b.off+i, sz, b.big, valueRaw(k, v))
		}
		ms = append(ms,
			"get"+name+"()"+e, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				p, exc := b.next(t, sz)
				if exc != nil {
					return void, exc
				}
				return get(b, p), nil
			}),
			"put"+name+"("+e+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				p, exc := b.nextPut(t, sz)
				if exc != nil {
					return void, exc
				}
				put(b, p, a[1])
				return a[0], nil
			}),
			"get"+name+"(I)"+e, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				i := int(a[1].I())
				if exc := b.index(t, i, sz); exc != nil {
					return void, exc
				}
				return get(b, i), nil
			}),
			"put"+name+"(I"+e+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				if b.ro {
					return void, t.readOnly()
				}
				i := int(a[1].I())
				if exc := b.index(t, i, sz); exc != nil {
					return void, exc
				}
				put(b, i, a[2])
				return a[0], nil
			}),
			"as"+name+"Buffer()Ljava/nio/"+name+"Buffer;", nat(func(t *Thread, a []Value) (Value, *Object) {
				b := nb(a)
				n := b.rem() / sz
				return t.newBuf(&nbuf{kind: k, arr: b.arr, view: true, vbig: b.big, off: b.off + b.pos, lim: n, cap: n, mark: -1, ro: b.ro}), nil
			}),
		)
	}
	return ms
}

// charBufMethods returns CharBuffer's own methods: those of a
// CharSequence, an Appendable and a Readable.
func charBufMethods(nat func(func(*Thread, []Value) (Value, *Object)) Native, nb func([]Value) *nbuf) []any {
	const self = "Ljava/nio/CharBuffer;"
	putChars := func(t *Thread, b *nbuf, cs []uint16) *Object {
		p, exc := b.nextPut(t, len(cs))
		if exc != nil {
			return exc
		}
		for i, c := range cs {
			b.set(p+i, Int(int32(c)))
		}
		return nil
	}
	putStr := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		return a[0], putChars(t, nb(a), chars(a[1].R))
	})
	putStrRange := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		cs := chars(a[1].R)
		s, e := int(a[2].I()), int(a[3].I())
		if exc := t.checkFromToIndex(s, e, len(cs)); exc != nil {
			return void, exc
		}
		if nb(a).ro {
			return void, t.readOnly()
		}
		return a[0], putChars(t, nb(a), cs[s:e])
	})
	sub := nat(func(t *Thread, a []Value) (Value, *Object) {
		b := nb(a)
		s, e := int(a[1].I()), int(a[2].I())
		if exc := t.checkFromToIndex(s, e, b.rem()); exc != nil {
			return void, exc
		}
		d := *b
		d.pos, d.lim, d.mark = b.pos+s, b.pos+e, -1
		return t.newBuf(&d), nil
	})
	seq := func(t *Thread, v Value) ([]uint16, *Object) {
		if v.R == nil {
			return toUTF16("null"), nil
		}
		return t.charSeq(v.R)
	}
	appendCS := nat(func(t *Thread, a []Value) (Value, *Object) {
		cs, exc := seq(t, a[1])
		if exc != nil {
			return void, exc
		}
		return a[0], putChars(t, nb(a), cs)
	})
	appendRange := nat(func(t *Thread, a []Value) (Value, *Object) {
		cs, exc := seq(t, a[1])
		if exc != nil {
			return void, exc
		}
		s, e := int(a[2].I()), int(a[3].I())
		if exc := t.checkFromToIndex(s, e, len(cs)); exc != nil {
			return void, exc
		}
		return a[0], putChars(t, nb(a), cs[s:e])
	})
	appendChar := nat(func(t *Thread, a []Value) (Value, *Object) {
		return a[0], putChars(t, nb(a), []uint16{uint16(a[1].I())})
	})
	const app = "Ljava/lang/Appendable;"
	return []any{
		"put(Ljava/lang/String;)" + self, putStr,
		"put(Ljava/lang/String;II)" + self, putStrRange,
		"length()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(nb(a).rem())), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nb(a).rem() == 0), nil }),
		"charAt(I)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			i := int(a[1].I())
			if i < 0 || i >= b.rem() {
				return void, t.bufIndex()
			}
			return b.at(b.pos + i), nil
		}),
		"subSequence(II)" + self, sub,
		"subSequence(II)Ljava/lang/CharSequence;", sub,
		"append(Ljava/lang/CharSequence;)" + self, appendCS,
		"append(Ljava/lang/CharSequence;)" + app, appendCS,
		"append(Ljava/lang/CharSequence;II)" + self, appendRange,
		"append(Ljava/lang/CharSequence;II)" + app, appendRange,
		"append(C)" + self, appendChar,
		"append(C)" + app, appendChar,
		"chars()Ljava/util/stream/IntStream;", charsNat(false),
		"read(" + self + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := nb(a)
			dst, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			if dst == b {
				return void, t.throwNew("java/lang/IllegalArgumentException", "The source buffer is this buffer")
			}
			if b.rem() <= 0 {
				return Int(-1), nil
			}
			n := min(b.rem(), dst.rem())
			if n == 0 {
				return Int(0), nil
			}
			cs := b.chars()[:n]
			if exc := putChars(t, dst, cs); exc != nil {
				return void, exc
			}
			b.pos += n
			return Int(int32(n)), nil
		}),
	}
}

// regBufferUsers registers the methods elsewhere in krt that take
// buffers.
func regBufferUsers(nat func(func(*Thread, []Value) (Value, *Object)) Native) {
	// Reader.read(CharBuffer) reads through read(char[], int, int).
	readCB := nat(func(t *Thread, a []Value) (Value, *Object) {
		dst, exc := t.bufArg(a[1])
		if exc != nil {
			return void, exc
		}
		if dst.ro {
			return void, t.readOnly()
		}
		n := dst.rem()
		arr := t.vm.newPrimArray('C', n)
		v, exc := t.vcall(a[0].R, "read", "([CII)I", Ref(arr), Int(0), Int(int32(n)))
		if exc != nil {
			return void, exc
		}
		if r := int(v.I()); r > 0 {
			for i, c := range arr.native.([]uint16)[:r] {
				dst.set(dst.pos+i, Int(int32(c)))
			}
			dst.pos += r
		}
		return v, nil
	})
	for _, c := range []string{"java/io/Reader", "java/io/CharArrayReader", "java/io/InputStreamReader"} {
		reg(c, "read(Ljava/nio/CharBuffer;)I", readCB)
	}

	// The byte consumers take a ByteBuffer's remaining bytes through
	// their byte[] methods.
	viaBytes := func(desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			bs := b.remainingBytes(true)
			return t.vcall(a[0].R, "update", desc, t.newByteArray(bs), Int(0), Int(int32(len(bs))))
		})
	}
	reg("java/util/zip/CRC32", "update(Ljava/nio/ByteBuffer;)V", viaBytes("([BII)V"))
	reg("java/util/zip/Adler32", "update(Ljava/nio/ByteBuffer;)V", viaBytes("([BII)V"))
	reg("java/util/zip/Checksum", "update(Ljava/nio/ByteBuffer;)V", viaBytes("([BII)V"))
	reg("java/security/MessageDigest", "update(Ljava/nio/ByteBuffer;)V", viaBytes("([BII)V"))
	reg("javax/crypto/Mac", "update(Ljava/nio/ByteBuffer;)V", viaBytes("([BII)V"))

	for _, c := range []struct{ class, name string }{{"java/util/Base64$Encoder", "encode"}, {"java/util/Base64$Decoder", "decode"}} {
		c := c
		reg(c.class, c.name+"(Ljava/nio/ByteBuffer;)Ljava/nio/ByteBuffer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			p := b.pos
			v, exc := t.vcall(a[0].R, c.name, "([B)[B", t.newByteArray(b.remainingBytes(false)))
			if exc != nil {
				b.pos = p
				return void, exc
			}
			b.pos = b.lim
			n := arrLen(v.R)
			return t.newBuf(&nbuf{kind: 'B', arr: v.R, lim: n, cap: n, mark: -1, big: true}), nil
		}))
	}

	reg("java/util/BitSet",
		"valueOf(Ljava/nio/ByteBuffer;)Ljava/util/BitSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[0])
			if exc != nil {
				return void, exc
			}
			return t.InvokeStatic("java/util/BitSet", "valueOf", "([B)Ljava/util/BitSet;", t.newByteArray(b.remainingBytes(false)))
		}),
		"valueOf(Ljava/nio/LongBuffer;)Ljava/util/BitSet;", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[0])
			if exc != nil {
				return void, exc
			}
			arr := t.vm.newPrimArray('J', b.rem())
			for i := range arr.native.([]int64) {
				arrSet(arr, i, b.at(b.pos+i))
			}
			return t.InvokeStatic("java/util/BitSet", "valueOf", "([J)Ljava/util/BitSet;", Ref(arr))
		}),
	)
}
