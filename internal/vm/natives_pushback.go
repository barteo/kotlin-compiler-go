package vm

// This file has java.io.PushbackInputStream, over its real buf and pos
// fields: buf[pos:] holds the pushed-back bytes, buf is null once the
// stream is closed.

func init() {
	const pb = "java/io/PushbackInputStream"
	type state struct {
		o            *Object
		buf, pos, in int
	}
	st := func(o *Object) state {
		c := o.class
		return state{o, c.field("buf", "").slot, c.field("pos", "").slot, c.field("in", "").slot}
	}
	open := func(t *Thread, s state) ([]int8, *Object) {
		b := s.o.fields[s.buf].R
		if b == nil {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return b.native.([]int8), nil
	}
	pos := func(s state) int32 { return s.o.fields[s.pos].I() }
	setPos := func(s state, p int32) { s.o.fields[s.pos] = Int(p) }
	in := func(s state) *Object { return s.o.fields[s.in].R }
	initPB := func(t *Thread, a []Value, size int32) (Value, *Object) {
		s := st(a[0].R)
		if size <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "size <= 0")
		}
		a[0].R.fields[s.in] = a[1]
		a[0].R.fields[s.buf] = Ref(t.vm.newPrimArray('B', int(size)))
		setPos(s, size)
		return void, nil
	}
	unread := func(t *Thread, a []Value, arr *Object, off, n int32) (Value, *Object) {
		s := st(a[0].R)
		buf, exc := open(t, s)
		if exc != nil {
			return void, exc
		}
		src, exc := t.byteRange(arr, off, n)
		if exc != nil {
			return void, exc
		}
		p := pos(s)
		if n > p {
			return void, t.throwNew("java/io/IOException", "Push back buffer is full")
		}
		p -= n
		copy(buf[p:], src)
		setPos(s, p)
		return void, nil
	}
	reg(pb,
		"<init>(Ljava/io/InputStream;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initPB(t, a, a[2].I()) }),
		"<init>(Ljava/io/InputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initPB(t, a, 1) }),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			if p := pos(s); int(p) < len(buf) {
				setPos(s, p+1)
				return Int(int32(uint8(buf[p]))), nil
			}
			return t.vcall(in(s), "read", "()I")
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			dst, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(dst) == 0 {
				return Int(0), nil
			}
			p := pos(s)
			n := int32(copy(dst, buf[p:]))
			setPos(s, p+n)
			if int(n) < len(dst) {
				v, exc := t.vcall(in(s), "read", "([BII)I", a[1], Int(a[2].I()+n), Int(a[3].I()-n))
				if exc != nil {
					return void, exc
				}
				if v.I() == -1 {
					if n == 0 {
						return Int(-1), nil
					}
				} else {
					n += v.I()
				}
			}
			return Int(n), nil
		}),
		"unread(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			p := pos(s)
			if p == 0 {
				return void, t.throwNew("java/io/IOException", "Push back buffer is full")
			}
			buf[p-1] = int8(a[1].I())
			setPos(s, p-1)
			return void, nil
		}),
		"unread([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) { return unread(t, a, a[1].R, a[2].I(), a[3].I()) }),
		"unread([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return unread(t, a, a[1].R, 0, int32(a[1].R.ArrayLength()))
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			n := int64(len(buf)) - int64(pos(s))
			v, exc := t.vcall(in(s), "available", "()I")
			if exc != nil {
				return void, exc
			}
			n += int64(v.I())
			if n > 0x7fffffff {
				n = 0x7fffffff
			}
			return Int(int32(n)), nil
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			n := a[1].J()
			if n <= 0 {
				return Long(0), nil
			}
			p := pos(s)
			k := min(int64(len(buf))-int64(p), n)
			setPos(s, p+int32(k))
			if k < n {
				v, exc := t.vcall(in(s), "skip", "(J)J", Long(n-k))
				if exc != nil {
					return void, exc
				}
				k += v.J()
			}
			return Long(k), nil
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/io/IOException", "mark/reset not supported")
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := st(a[0].R)
			if s.o.fields[s.buf].R == nil {
				return void, nil
			}
			if i := in(s); i != nil {
				if _, exc := t.vcall(i, "close", "()V"); exc != nil {
					return void, exc
				}
			}
			s.o.fields[s.in] = Value{}
			s.o.fields[s.buf] = Value{}
			return void, nil
		}),
		"transferTo(Ljava/io/OutputStream;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s := st(a[0].R)
			buf, exc := open(t, s)
			if exc != nil {
				return void, exc
			}
			var total int64
			if p := pos(s); int(p) < len(buf) {
				rest := bytesOf8(buf[p:])
				setPos(s, int32(len(buf)))
				if exc := t.writeTo(a[1].R, rest); exc != nil {
					return void, exc
				}
				total += int64(len(rest))
			}
			v, exc := t.vcall(in(s), "transferTo", "(Ljava/io/OutputStream;)J", a[1])
			if exc != nil {
				return void, exc
			}
			return Long(total + v.J()), nil
		}),
	)
}
