package vm

import (
	"hash"
	"hash/crc32"
	"strconv"
)

// This file has java.util.zip's Deflater and Inflater (on zipcore.go's
// engines), CRC32C, and the streams over them: Deflater/Inflater
// Input/OutputStream, GZIP Input/OutputStream and Checked
// Input/OutputStream. ZipInputStream, ZipOutputStream and ZipFile are in
// natives_zipfile.go.

// zinStream is the payload of an InflaterInputStream and its
// subclasses.
type zinStream struct {
	inf    *inflater
	ownInf bool // the stream made its Inflater, so it ends it
	src    jsrc
	closed bool
	eof    bool

	// GZIPInputStream.
	crc hash.Hash32
	n   int64 // the member's output so far, for its trailer

	zip *zipIn // ZipInputStream
}

// zoutStream is the payload of a DeflaterOutputStream and its
// subclasses, and of an InflaterOutputStream.
type zoutStream struct {
	def       *deflater
	inf       *inflater
	own       bool
	syncFlush bool
	size      int
	closed    bool

	crc hash.Hash32 // GZIPOutputStream
	n   int64

	zip *zipOut // ZipOutputStream
}

// jsrc reads a Java InputStream through a buffer, so the bytes after a
// compressed stream's end stay for what follows it.
type jsrc struct {
	in   *Object
	buf  []byte
	size int
}

// fill reads up to size more bytes; it returns -1 at the end.
func (s *jsrc) fill(t *Thread) (int, *Object) {
	arr := t.vm.newPrimArray('B', s.size)
	v, exc := t.vcall(s.in, "read", "([BII)I", Ref(arr), Int(0), Int(int32(s.size)))
	if exc != nil {
		return 0, exc
	}
	n := int(v.I())
	if n > 0 {
		s.buf = append(s.buf, bytesOf8(arr.native.([]int8)[:n])...)
	}
	return n, nil
}

// need makes the buffer hold n bytes, or throws an EOFException.
func (s *jsrc) need(t *Thread, n int) *Object {
	for len(s.buf) < n {
		k, exc := s.fill(t)
		if exc != nil {
			return exc
		}
		if k < 0 {
			return t.throwNew("java/io/EOFException", "")
		}
	}
	return nil
}

// take returns the buffer's next n bytes, which it holds.
func (s *jsrc) take(n int) []byte {
	b := s.buf[:n:n]
	s.buf = s.buf[n:]
	return b
}

func (s *jsrc) byte(t *Thread) (byte, *Object) {
	if exc := s.need(t, 1); exc != nil {
		return 0, exc
	}
	return s.take(1)[0], nil
}

func (s *jsrc) unread(b []byte) {
	if len(b) > 0 {
		s.buf = append(append([]byte(nil), b...), s.buf...)
	}
}

func le16(b []byte) uint32 { return uint32(b[0]) | uint32(b[1])<<8 }
func le32(b []byte) uint32 { return le16(b) | le16(b[2:])<<16 }
func le64(b []byte) uint64 { return uint64(le32(b)) | uint64(le32(b[4:]))<<32 }

func hex32(x int64) string { return strconv.FormatInt(x, 16) }

func (t *Thread) zipErr(msg string) *Object { return t.throwNew("java/util/zip/ZipException", msg) }

func setField(o *Object, name string, v Value) {
	if f := o.class.field(name, ""); f != nil {
		o.fields[f.slot] = v
	}
}

func inflaterOf(t *Thread, o *Object) (*inflater, *Object) {
	z, _ := o.native.(*inflater)
	if z == nil {
		z = newInflater(false)
		o.native = z
	}
	if z.ended {
		return nil, t.npe("Inflater has been closed")
	}
	return z, nil
}

func deflaterOf(t *Thread, o *Object) (*deflater, *Object) {
	d, _ := o.native.(*deflater)
	if d == nil {
		d = newDeflater(-1, false)
		o.native = d
	}
	if d.ended {
		return nil, t.npe("Deflater has been closed")
	}
	return d, nil
}

// readInflated is InflaterInputStream.read(byte[], int, int) after its
// checks.
func (t *Thread) readInflated(s *zinStream, b []int8) (int, *Object) {
	if len(b) == 0 {
		return 0, nil
	}
	out := make([]byte, len(b))
	for {
		n, err := s.inf.inflate(out)
		if err != nil {
			msg := err.Error()
			if _, ok := err.(dataFormatError); !ok {
				msg = "Invalid ZLIB data format"
			}
			return 0, t.zipErr(msg)
		}
		if n > 0 {
			for i, x := range out[:n] {
				b[i] = int8(x)
			}
			return n, nil
		}
		if s.inf.finished() || s.inf.needDict {
			s.eof = true
			return -1, nil
		}
		if s.inf.needsInput() {
			if len(s.src.buf) == 0 {
				k, exc := s.src.fill(t)
				if exc != nil {
					return 0, exc
				}
				if k < 0 {
					return 0, t.throwNew("java/io/EOFException", "Unexpected end of ZLIB input stream")
				}
			}
			s.inf.setInput(s.src.take(len(s.src.buf)))
		}
	}
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		zp   = "java/util/zip/"
		is   = "Ljava/io/InputStream;"
		os   = "Ljava/io/OutputStream;"
		bbD  = "Ljava/nio/ByteBuffer;"
		infD = "Ljava/util/zip/Inflater;"
		defD = "Ljava/util/zip/Deflater;"
	)
	checksumWith := func(class string, mk func() hash.Hash32) {
		reg(class,
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = mk(); return void, nil }),
			"update(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native.(hash.Hash32).Write([]byte{byte(a[1].I())})
				return void, nil
			}),
			"update([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
				if exc != nil {
					return void, exc
				}
				a[0].R.native.(hash.Hash32).Write(bytesOf8(b))
				return void, nil
			}),
			"update("+bbD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, exc := t.bufArg(a[1])
				if exc != nil {
					return void, exc
				}
				a[0].R.native.(hash.Hash32).Write(bytesOf8(b.remainingBytes(true)))
				return void, nil
			}),
			"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native.(hash.Hash32).Reset(); return void, nil }),
			"getValue()J", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Long(int64(a[0].R.native.(hash.Hash32).Sum32())), nil
			}),
		)
	}
	castagnoli := crc32.MakeTable(crc32.Castagnoli)
	checksumWith(zp+"CRC32C", func() hash.Hash32 { return crc32.New(castagnoli) })

	// byteArgs returns the bytes of a (byte[], int, int) or (byte[])
	// argument list starting at a[i].
	byteArgs := func(t *Thread, a []Value, full bool) ([]int8, *Object) {
		if full {
			if a[1].R == nil {
				return nil, t.npe("")
			}
			return a[1].R.native.([]int8), nil
		}
		return t.byteRange(a[1].R, a[2].I(), a[3].I())
	}
	// toBuf puts out into a ByteBuffer.
	toBuf := func(t *Thread, v Value, n int, f func([]byte) int) (int, *Object) {
		b, exc := t.bufArg(v)
		if exc != nil {
			return 0, exc
		}
		if b.ro {
			return 0, t.readOnly()
		}
		out := make([]byte, min(n, b.rem()))
		k := f(out)
		for i, x := range out[:k] {
			b.set(b.pos+i, Int(int32(int8(x))))
		}
		b.pos += k
		return k, nil
	}

	// Inflater.
	infl := func(f func(t *Thread, z *inflater, a []Value) (Value, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := inflaterOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return f(t, z, a)
		})
	}
	inflateErr := func(t *Thread, err error) *Object {
		return t.throwNew(zp+"DataFormatException", err.Error())
	}
	inflateInto := func(full bool) Native {
		return infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, full)
			if exc != nil {
				return void, exc
			}
			out := make([]byte, len(b))
			n, err := z.inflate(out)
			if err != nil {
				return void, inflateErr(t, err)
			}
			for i, x := range out[:n] {
				b[i] = int8(x)
			}
			return Int(int32(n)), nil
		})
	}
	setInflInput := func(full bool) Native {
		return infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, full)
			if exc != nil {
				return void, exc
			}
			z.setInput(bytesOf8(b))
			return void, nil
		})
	}
	setInflDict := func(t *Thread, z *inflater, d []byte) (Value, *Object) {
		if !z.setDictionary(d) {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		return void, nil
	}
	reg(zp+"Inflater",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = newInflater(false); return void, nil }),
		"<init>(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = newInflater(a[1].Z()); return void, nil }),
		"setInput([BII)V", setInflInput(false),
		"setInput([B)V", setInflInput(true),
		"setInput("+bbD+")V", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			z.setInput(bytesOf8(b.remainingBytes(true)))
			return void, nil
		}),
		"setDictionary([BII)V", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, false)
			if exc != nil {
				return void, exc
			}
			return setInflDict(t, z, bytesOf8(b))
		}),
		"setDictionary([B)V", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, true)
			if exc != nil {
				return void, exc
			}
			return setInflDict(t, z, bytesOf8(b))
		}),
		"setDictionary("+bbD+")V", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			return setInflDict(t, z, bytesOf8(b.remainingBytes(true)))
		}),
		"getRemaining()I", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Int(int32(len(z.in))), nil }),
		"needsInput()Z", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Bool(z.needsInput()), nil }),
		"needsDictionary()Z", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Bool(z.needDict), nil }),
		"finished()Z", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Bool(z.finished()), nil }),
		"inflate([BII)I", inflateInto(false),
		"inflate([B)I", inflateInto(true),
		"inflate("+bbD+")I", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) {
			var err error
			n, exc := toBuf(t, a[1], 1<<30, func(out []byte) int {
				var k int
				k, err = z.inflate(out)
				return k
			})
			if exc != nil {
				return void, exc
			}
			if err != nil {
				return void, inflateErr(t, err)
			}
			return Int(int32(n)), nil
		}),
		"getAdler()I", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Int(int32(z.adler)), nil }),
		"getTotalIn()I", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Int(int32(z.read)), nil }),
		"getBytesRead()J", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Long(z.read), nil }),
		"getTotalOut()I", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Int(int32(z.written)), nil }),
		"getBytesWritten()J", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { return Long(z.written), nil }),
		"reset()V", infl(func(t *Thread, z *inflater, a []Value) (Value, *Object) { z.reset(); return void, nil }),
		"end()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if z, ok := a[0].R.native.(*inflater); ok {
				z.end()
			}
			return void, nil
		}),
	)

	// Deflater.
	defl := func(f func(t *Thread, d *deflater, a []Value) (Value, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			d, exc := deflaterOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return f(t, d, a)
		})
	}
	newDef := func(t *Thread, o *Object, level int32, nowrap bool) (Value, *Object) {
		if level != -1 && (level < 0 || level > 9) {
			return void, t.throwNew("java/lang/IllegalArgumentException", "invalid compression level")
		}
		o.native = newDeflater(int(level), nowrap)
		return void, nil
	}
	deflateInto := func(full bool, flush func(a []Value) int32) Native {
		return defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, full)
			if exc != nil {
				return void, exc
			}
			f := flush(a)
			if f != 0 && f != 2 && f != 3 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			out := make([]byte, len(b))
			n := d.deflate(out, int(f))
			for i, x := range out[:n] {
				b[i] = int8(x)
			}
			return Int(int32(n)), nil
		})
	}
	setDefInput := func(full bool) Native {
		return defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, full)
			if exc != nil {
				return void, exc
			}
			d.setInput(bytesOf8(b))
			return void, nil
		})
	}
	setDefDict := func(t *Thread, d *deflater, b []byte) (Value, *Object) {
		if d.w != nil {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		d.dict = b
		return void, nil
	}
	reg(zp+"Deflater",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return newDef(t, a[0].R, -1, false) }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newDef(t, a[0].R, a[1].I(), false) }),
		"<init>(IZ)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newDef(t, a[0].R, a[1].I(), a[2].Z()) }),
		"setInput([BII)V", setDefInput(false),
		"setInput([B)V", setDefInput(true),
		"setInput("+bbD+")V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			d.setInput(bytesOf8(b.remainingBytes(true)))
			return void, nil
		}),
		"setDictionary([BII)V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, false)
			if exc != nil {
				return void, exc
			}
			return setDefDict(t, d, bytesOf8(b))
		}),
		"setDictionary([B)V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := byteArgs(t, a, true)
			if exc != nil {
				return void, exc
			}
			return setDefDict(t, d, bytesOf8(b))
		}),
		"setDictionary("+bbD+")V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			b, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			return setDefDict(t, d, bytesOf8(b.remainingBytes(true)))
		}),
		"setStrategy(I)V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			if s := a[1].I(); s < 0 || s > 2 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			if d.w == nil {
				d.strategy = int(a[1].I())
			}
			return void, nil
		}),
		"setLevel(I)V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			if l := a[1].I(); l != -1 && (l < 0 || l > 9) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "invalid compression level")
			}
			if d.w == nil {
				d.level = int(a[1].I())
			}
			return void, nil
		}),
		"needsInput()Z", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Bool(d.needsInput()), nil }),
		"finish()V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { d.finishReq = true; return void, nil }),
		"finished()Z", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Bool(d.finished()), nil }),
		"deflate([BII)I", deflateInto(false, func([]Value) int32 { return 0 }),
		"deflate([B)I", deflateInto(true, func([]Value) int32 { return 0 }),
		"deflate([BIII)I", deflateInto(false, func(a []Value) int32 { return a[4].I() }),
		"deflate("+bbD+")I", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			n, exc := toBuf(t, a[1], 1<<30, func(out []byte) int { return d.deflate(out, 0) })
			return Int(int32(n)), exc
		}),
		"deflate("+bbD+"I)I", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) {
			f := a[2].I()
			if f != 0 && f != 2 && f != 3 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			n, exc := toBuf(t, a[1], 1<<30, func(out []byte) int { return d.deflate(out, int(f)) })
			return Int(int32(n)), exc
		}),
		"getAdler()I", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Int(int32(d.adler())), nil }),
		"getTotalIn()I", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Int(int32(d.read)), nil }),
		"getBytesRead()J", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Long(d.read), nil }),
		"getTotalOut()I", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Int(int32(d.written)), nil }),
		"getBytesWritten()J", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { return Long(d.written), nil }),
		"reset()V", defl(func(t *Thread, d *deflater, a []Value) (Value, *Object) { d.reset(); return void, nil }),
		"end()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if d, ok := a[0].R.native.(*deflater); ok {
				d.ended = true
			}
			return void, nil
		}),
	)

	// InflaterInputStream.
	zin := func(o *Object) *zinStream { s, _ := o.native.(*zinStream); return s }
	open := func(t *Thread, o *Object) (*zinStream, *Object) {
		s := zin(o)
		if s == nil || s.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return s, nil
	}
	// initIn initializes an InflaterInputStream over in, with infObj or
	// a new Inflater if infObj is nil.
	initIn := func(t *Thread, o, in, infObj *Object, size int32, nowrap bool) (*zinStream, *Object) {
		if in == nil {
			return nil, t.npe("")
		}
		if size <= 0 {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "buffer size <= 0")
		}
		own := false
		if infObj == nil {
			var exc *Object
			if infObj, exc = t.construct(zp+"Inflater", "(Z)V", Bool(nowrap)); exc != nil {
				return nil, exc
			}
			own = true
		}
		z, exc := inflaterOf(t, infObj)
		if exc != nil {
			return nil, exc
		}
		s := &zinStream{inf: z, ownInf: own, src: jsrc{in: in, size: int(size)}}
		o.native = s
		setField(o, "in", Ref(in))
		setField(o, "inf", Ref(infObj))
		setField(o, "buf", Ref(t.vm.newPrimArray('B', int(size))))
		return s, nil
	}
	initInN := func(t *Thread, a []Value, inf *Object, size int32) (Value, *Object) {
		if inf == nil && len(a) > 2 {
			return void, t.npe("")
		}
		_, exc := initIn(t, a[0].R, a[1].R, inf, size, false)
		return void, exc
	}
	readOne := nat(func(t *Thread, a []Value) (Value, *Object) {
		arr := t.vm.newPrimArray('B', 1)
		v, exc := t.vcall(a[0].R, "read", "([BII)I", Ref(arr), Int(0), Int(1))
		if exc != nil || v.I() <= 0 {
			return Int(-1), exc
		}
		return Int(int32(uint8(arr.native.([]int8)[0]))), nil
	})
	skipByReading := func(max int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := open(t, a[0].R); exc != nil {
				return void, exc
			}
			n := a[1].J()
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "negative skip length")
			}
			arr := t.vm.newPrimArray('B', max)
			total := int64(0)
			for total < n {
				v, exc := t.vcall(a[0].R, "read", "([BII)I", Ref(arr), Int(0), Int(int32(min(n-total, int64(max)))))
				if exc != nil {
					return void, exc
				}
				if v.I() < 0 {
					break
				}
				total += int64(v.I())
			}
			return Long(total), nil
		})
	}
	closeIn := nat(func(t *Thread, a []Value) (Value, *Object) {
		s := zin(a[0].R)
		if s == nil || s.closed {
			return void, nil
		}
		if s.ownInf {
			s.inf.end()
		}
		s.closed = true
		_, exc := t.vcall(s.src.in, "close", "()V")
		return void, exc
	})
	reg(zp+"InflaterInputStream",
		"<init>("+is+infD+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInN(t, a, a[2].R, a[3].I()) }),
		"<init>("+is+infD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInN(t, a, a[2].R, 512) }),
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInN(t, a, nil, 512) }),
		"read()I", readOne,
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			n, exc := t.readInflated(s, b)
			return Int(int32(n)), exc
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if s.eof {
				return Int(0), nil
			}
			return Int(1), nil
		}),
		"skip(J)J", skipByReading(512),
		"close()V", closeIn,
		"fill()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			k, exc := s.src.fill(t)
			if exc != nil {
				return void, exc
			}
			if k < 0 {
				return void, t.throwNew("java/io/EOFException", "Unexpected end of ZLIB input stream")
			}
			s.inf.setInput(s.src.take(len(s.src.buf)))
			return void, nil
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/io/IOException", "mark/reset not supported")
		}),
	)

	// GZIPInputStream.
	// gzHeader reads a member's header; it returns the bytes it read.
	gzHeader := func(t *Thread, s *zinStream) *Object {
		if exc := s.src.need(t, 10); exc != nil {
			return exc
		}
		h := s.src.take(10)
		if h[0] != 0x1f || h[1] != 0x8b {
			return t.zipErr("Not in GZIP format")
		}
		if h[2] != 8 {
			return t.zipErr("Unsupported compression method")
		}
		hcrc := crc32.NewIEEE()
		hcrc.Write(h)
		flg := h[3]
		if flg&4 != 0 { // FEXTRA
			if exc := s.src.need(t, 2); exc != nil {
				return exc
			}
			x := s.src.take(2)
			hcrc.Write(x)
			n := int(le16(x))
			if exc := s.src.need(t, n); exc != nil {
				return exc
			}
			hcrc.Write(s.src.take(n))
		}
		for _, f := range []byte{8, 16} { // FNAME, FCOMMENT
			if flg&f == 0 {
				continue
			}
			for {
				c, exc := s.src.byte(t)
				if exc != nil {
					return exc
				}
				hcrc.Write([]byte{c})
				if c == 0 {
					break
				}
			}
		}
		if flg&2 != 0 { // FHCRC
			if exc := s.src.need(t, 2); exc != nil {
				return exc
			}
			if le16(s.src.take(2)) != hcrc.Sum32()&0xFFFF {
				return t.zipErr("Corrupt GZIP header")
			}
		}
		s.crc.Reset()
		s.n = 0
		return nil
	}
	initGZIn := func(t *Thread, a []Value, size int32) (Value, *Object) {
		s, exc := initIn(t, a[0].R, a[1].R, nil, size, true)
		if exc != nil {
			return void, exc
		}
		s.crc = crc32.NewIEEE()
		setField(a[0].R, "crc", Value{})
		if crcObj, exc := t.construct(zp+"CRC32", "()V"); exc == nil {
			setField(a[0].R, "crc", Ref(crcObj))
		}
		return void, gzHeader(t, s)
	}
	reg(zp+"GZIPInputStream",
		"<init>("+is+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZIn(t, a, a[2].I()) }),
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZIn(t, a, 512) }),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			for {
				if s.eof {
					return Int(-1), nil
				}
				n, exc := t.readInflated(s, b)
				if exc != nil {
					return void, exc
				}
				if n >= 0 {
					s.crc.Write(bytesOf8(b[:n]))
					s.n += int64(n)
					return Int(int32(n)), nil
				}
				// The member's end: its trailer, then maybe another.
				s.src.unread(s.inf.in)
				if exc := s.src.need(t, 8); exc != nil {
					return void, t.throwNew("java/io/EOFException", "Unexpected end of ZLIB input stream")
				}
				tr := s.src.take(8)
				if le32(tr) != s.crc.Sum32() || le32(tr[4:]) != uint32(s.n) {
					return void, t.zipErr("Corrupt GZIP trailer")
				}
				more := len(s.src.buf) > 0
				if !more {
					v, exc := t.vcall(s.src.in, "available", "()I")
					if exc != nil {
						return void, exc
					}
					more = v.I() > 0
				}
				s.eof = true
				if !more {
					return Int(-1), nil
				}
				if exc := gzHeader(t, s); exc != nil {
					if exc.class.isSubclassOfName("java/io/IOException") {
						return Int(-1), nil
					}
					return void, exc
				}
				s.inf.reset()
				s.eof = false
			}
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := closeIn(t, a)
			if s := zin(a[0].R); s != nil {
				s.eof = true
			}
			return v, exc
		}),
	)

	// DeflaterOutputStream.
	zout := func(o *Object) *zoutStream { s, _ := o.native.(*zoutStream); return s }
	outOf := func(o *Object) *Object {
		if f := o.class.field("out", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	initOut := func(t *Thread, o, out, defObj *Object, size int32, sync bool, level int32, nowrap bool) (*zoutStream, *Object) {
		if out == nil {
			return nil, t.npe("")
		}
		if size <= 0 {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "buffer size <= 0")
		}
		own := false
		if defObj == nil {
			var exc *Object
			if defObj, exc = t.construct(zp+"Deflater", "(IZ)V", Int(level), Bool(nowrap)); exc != nil {
				return nil, exc
			}
			own = true
		}
		d, exc := deflaterOf(t, defObj)
		if exc != nil {
			return nil, exc
		}
		s := &zoutStream{def: d, own: own, syncFlush: sync, size: int(size)}
		o.native = s
		setField(o, "out", Ref(out))
		setField(o, "def", Ref(defObj))
		setField(o, "buf", Ref(t.vm.newPrimArray('B', int(size))))
		return s, nil
	}
	initDefOut := func(t *Thread, a []Value, def *Object, explicit bool, size int32, sync bool) (Value, *Object) {
		if explicit && def == nil {
			return void, t.npe("")
		}
		_, exc := initOut(t, a[0].R, a[1].R, def, size, sync, -1, false)
		return void, exc
	}
	// drain writes the deflater's output, with a flush mode, until it
	// makes none.
	drain := func(t *Thread, o *Object, s *zoutStream, flush int) *Object {
		buf := make([]byte, s.size)
		for {
			n := s.def.deflate(buf, flush)
			if n == 0 {
				return nil
			}
			if exc := t.writeTo(outOf(o), buf[:n]); exc != nil {
				return exc
			}
		}
	}
	finishDef := func(t *Thread, o *Object, s *zoutStream) *Object {
		if s.def.finished() {
			return nil
		}
		s.def.finishReq = true
		return drain(t, o, s, 0)
	}
	writeDef := func(t *Thread, a []Value) (*zoutStream, []int8, *Object) {
		s := zout(a[0].R)
		if s.def.finished() || s.def.finishReq {
			return nil, nil, t.throwNew("java/io/IOException", "write beyond end of stream")
		}
		b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
		if exc != nil || len(b) == 0 {
			return s, nil, exc
		}
		s.def.setInput(bytesOf8(b))
		return s, b, drain(t, a[0].R, s, 0)
	}
	writeByte := nat(func(t *Thread, a []Value) (Value, *Object) {
		return t.vcall(a[0].R, "write", "([BII)V", t.newByteArray([]int8{int8(a[1].I())}), Int(0), Int(1))
	})
	reg(zp+"DeflaterOutputStream",
		"<init>("+os+defD+"IZ)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, a[2].R, true, a[3].I(), a[4].Z()) }),
		"<init>("+os+defD+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, a[2].R, true, a[3].I(), false) }),
		"<init>("+os+defD+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, a[2].R, true, 512, a[3].Z()) }),
		"<init>("+os+defD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, a[2].R, true, 512, false) }),
		"<init>("+os+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, nil, false, 512, a[2].Z()) }),
		"<init>("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefOut(t, a, nil, false, 512, false) }),
		"write(I)V", writeByte,
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, _, exc := writeDef(t, a)
			return void, exc
		}),
		"finish()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, finishDef(t, a[0].R, zout(a[0].R)) }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s.closed {
				return void, nil
			}
			s.closed = true
			_, exc := t.vcall(a[0].R, "finish", "()V")
			if s.own && s.def != nil {
				s.def.ended = true
			}
			_, exc2 := t.vcall(outOf(a[0].R), "close", "()V")
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
		"deflate()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			buf := make([]byte, s.size)
			if n := s.def.deflate(buf, 0); n > 0 {
				return void, t.writeTo(outOf(a[0].R), buf[:n])
			}
			return void, nil
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s.zip != nil {
				if exc := s.zip.flush(t); exc != nil {
					return void, exc
				}
			} else if s.syncFlush && !s.def.finished() {
				if exc := drain(t, a[0].R, s, 2); exc != nil {
					return void, exc
				}
			}
			return t.vcall(outOf(a[0].R), "flush", "()V")
		}),
	)

	// GZIPOutputStream.
	initGZOut := func(t *Thread, a []Value, size int32, sync bool) (Value, *Object) {
		s, exc := initOut(t, a[0].R, a[1].R, nil, size, sync, -1, true)
		if exc != nil {
			return void, exc
		}
		s.crc = crc32.NewIEEE()
		if crcObj, exc := t.construct(zp+"CRC32", "()V"); exc == nil {
			setField(a[0].R, "crc", Ref(crcObj))
		}
		return void, t.writeTo(a[1].R, []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff})
	}
	reg(zp+"GZIPOutputStream",
		"<init>("+os+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZOut(t, a, a[2].I(), false) }),
		"<init>("+os+"IZ)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZOut(t, a, a[2].I(), a[3].Z()) }),
		"<init>("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZOut(t, a, 512, false) }),
		"<init>("+os+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initGZOut(t, a, 512, a[2].Z()) }),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b, exc := writeDef(t, a)
			if s != nil {
				s.crc.Write(bytesOf8(b))
				s.n += int64(len(b))
			}
			return void, exc
		}),
		"finish()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s.def.finished() {
				return void, nil
			}
			if exc := finishDef(t, a[0].R, s); exc != nil {
				return void, exc
			}
			c, n := s.crc.Sum32(), uint32(s.n)
			return void, t.writeTo(outOf(a[0].R), []byte{byte(c), byte(c >> 8), byte(c >> 16), byte(c >> 24), byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)})
		}),
	)

	// DeflaterInputStream: compresses what it reads.
	initDefIn := func(t *Thread, a []Value, def *Object, explicit bool, size int32) (Value, *Object) {
		if a[1].R == nil || (explicit && def == nil) {
			return void, t.npe("")
		}
		if size < 1 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal buffer size")
		}
		own := def == nil
		if own {
			var exc *Object
			if def, exc = t.construct(zp+"Deflater", "()V"); exc != nil {
				return void, exc
			}
		}
		d, exc := deflaterOf(t, def)
		if exc != nil {
			return void, exc
		}
		a[0].R.native = &zoutStream{def: d, own: own, size: int(size)}
		setField(a[0].R, "in", a[1])
		setField(a[0].R, "def", Ref(def))
		setField(a[0].R, "buf", Ref(t.vm.newPrimArray('B', int(size))))
		return void, nil
	}
	inOf := func(o *Object) *Object {
		if f := o.class.field("in", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	openDefIn := func(t *Thread, o *Object) (*zoutStream, *Object) {
		s := zout(o)
		if s == nil || s.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return s, nil
	}
	reg(zp+"DeflaterInputStream",
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefIn(t, a, nil, false, 512) }),
		"<init>("+is+defD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefIn(t, a, a[2].R, true, 512) }),
		"<init>("+is+defD+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initDefIn(t, a, a[2].R, true, a[3].I()) }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s == nil || s.closed {
				return void, nil
			}
			s.closed = true
			if s.own {
				s.def.ended = true
			}
			_, exc := t.vcall(inOf(a[0].R), "close", "()V")
			return void, exc
		}),
		"read()I", readOne,
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := openDefIn(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			cnt := 0
			arr := t.vm.newPrimArray('B', s.size)
			out := make([]byte, len(b))
			for cnt < len(b) && !s.def.finished() {
				if s.def.needsInput() && !s.def.finishReq {
					v, exc := t.vcall(inOf(a[0].R), "read", "([BII)I", Ref(arr), Int(0), Int(int32(s.size)))
					if exc != nil {
						return void, exc
					}
					if v.I() < 0 {
						s.def.finishReq = true
					} else if v.I() > 0 {
						s.def.setInput(bytesOf8(arr.native.([]int8)[:v.I()]))
					}
				}
				n := s.def.deflate(out[:len(b)-cnt], 0)
				for i, x := range out[:n] {
					b[cnt+i] = int8(x)
				}
				cnt += n
			}
			if cnt == 0 && s.def.finished() {
				return Int(-1), nil
			}
			return Int(int32(cnt)), nil
		}),
		"skip(J)J", skipByReading(512),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := openDefIn(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if s.def.finished() {
				return Int(0), nil
			}
			return Int(1), nil
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/io/IOException", "mark/reset not supported")
		}),
	)

	// InflaterOutputStream: decompresses what it writes.
	initInfOut := func(t *Thread, a []Value, inf *Object, explicit bool, size int32) (Value, *Object) {
		if a[1].R == nil || (explicit && inf == nil) {
			return void, t.npe("")
		}
		if size < 1 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal buffer size")
		}
		own := inf == nil
		if own {
			var exc *Object
			if inf, exc = t.construct(zp+"Inflater", "()V"); exc != nil {
				return void, exc
			}
		}
		z, exc := inflaterOf(t, inf)
		if exc != nil {
			return void, exc
		}
		a[0].R.native = &zoutStream{inf: z, own: own, size: int(size)}
		setField(a[0].R, "out", a[1])
		setField(a[0].R, "inf", Ref(inf))
		setField(a[0].R, "buf", Ref(t.vm.newPrimArray('B', int(size))))
		return void, nil
	}
	openInfOut := func(t *Thread, o *Object) (*zoutStream, *Object) {
		s := zout(o)
		if s == nil || s.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return s, nil
	}
	// inflateOut writes the inflater's output until it makes none.
	inflateOut := func(t *Thread, o *Object, s *zoutStream) *Object {
		buf := make([]byte, s.size)
		for {
			n, err := s.inf.inflate(buf)
			if err != nil {
				msg := err.Error()
				if _, ok := err.(dataFormatError); !ok {
					msg = "Invalid ZLIB data format"
				}
				return t.zipErr(msg)
			}
			if n == 0 {
				return nil
			}
			if exc := t.writeTo(outOf(o), buf[:n]); exc != nil {
				return exc
			}
		}
	}
	flushInf := func(t *Thread, o *Object) *Object {
		s, exc := openInfOut(t, o)
		if exc != nil {
			return exc
		}
		if !s.inf.finished() {
			if exc := inflateOut(t, o, s); exc != nil {
				return exc
			}
		}
		_, exc = t.vcall(outOf(o), "flush", "()V")
		return exc
	}
	reg(zp+"InflaterOutputStream",
		"<init>("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInfOut(t, a, nil, false, 512) }),
		"<init>("+os+infD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInfOut(t, a, a[2].R, true, 512) }),
		"<init>("+os+infD+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initInfOut(t, a, a[2].R, true, a[3].I()) }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s == nil || s.closed {
				return void, nil
			}
			exc := flushInf(t, a[0].R)
			_, exc2 := t.vcall(outOf(a[0].R), "close", "()V")
			s.closed = true
			if s.own {
				s.inf.end()
			}
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, flushInf(t, a[0].R) }),
		"finish()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, flushInf(t, a[0].R) }),
		"write(I)V", writeByte,
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := openInfOut(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			bs := bytesOf8(b)
			for {
				if s.inf.needsInput() {
					if len(bs) == 0 {
						break
					}
					part := min(len(bs), 512)
					s.inf.setInput(bs[:part])
					bs = bs[part:]
				}
				if exc := inflateOut(t, a[0].R, s); exc != nil {
					return void, exc
				}
				if s.inf.needDict {
					return void, t.zipErr("ZLIB dictionary missing")
				}
				if s.inf.finished() || len(bs) == 0 {
					break
				}
			}
			return void, nil
		}),
	)

	// CheckedInputStream and CheckedOutputStream.
	cksum := func(o *Object) *Object { c, _ := o.native.(*Object); return c }
	update := func(t *Thread, o *Object, b []int8) *Object {
		_, exc := t.vcall(cksum(o), "update", "([BII)V", t.newByteArray(b), Int(0), Int(int32(len(b))))
		return exc
	}
	reg(zp+"CheckedInputStream",
		"<init>("+is+"Ljava/util/zip/Checksum;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			setField(a[0].R, "in", a[1])
			a[0].R.native = a[2].R
			return void, nil
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(inOf(a[0].R), "read", "()I")
			if exc != nil || v.I() < 0 {
				return v, exc
			}
			_, exc = t.vcall(cksum(a[0].R), "update", "(I)V", v)
			return v, exc
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(inOf(a[0].R), "read", "([BII)I", a[1], a[2], a[3])
			if exc != nil || v.I() <= 0 {
				return v, exc
			}
			_, exc = t.vcall(cksum(a[0].R), "update", "([BII)V", a[1], a[2], v)
			return v, exc
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			arr := t.vm.newPrimArray('B', 512)
			total := int64(0)
			for n := a[1].J(); total < n; {
				v, exc := t.vcall(a[0].R, "read", "([BII)I", Ref(arr), Int(0), Int(int32(min(n-total, 512))))
				if exc != nil {
					return void, exc
				}
				if v.I() < 0 {
					break
				}
				total += int64(v.I())
			}
			return Long(total), nil
		}),
		"getChecksum()Ljava/util/zip/Checksum;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cksum(a[0].R)), nil }),
	)
	reg(zp+"CheckedOutputStream",
		"<init>("+os+"Ljava/util/zip/Checksum;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			setField(a[0].R, "out", a[1])
			a[0].R.native = a[2].R
			return void, nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := t.vcall(outOf(a[0].R), "write", "(I)V", a[1]); exc != nil {
				return void, exc
			}
			_, exc := t.vcall(cksum(a[0].R), "update", "(I)V", a[1])
			return void, exc
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(outOf(a[0].R), "write", "([BII)V", a[1], a[2], a[3]); exc != nil {
				return void, exc
			}
			return void, update(t, a[0].R, b)
		}),
		"getChecksum()Ljava/util/zip/Checksum;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cksum(a[0].R)), nil }),
	)
}
