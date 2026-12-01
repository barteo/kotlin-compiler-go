package vm

import (
	"bufio"
	"bytes"
	"math"
	"strings"
)

// This file has java.io's byte streams: the InputStream and OutputStream
// bases, ByteArrayInputStream, ByteArrayOutputStream, FilterOutputStream,
// and PrintStreams over a Java OutputStream.

// byteSink is the payload of a ByteArrayOutputStream.
type byteSink struct{ b []byte }

// byteSource is the payload of a ByteArrayInputStream: it reads the
// array it was made with, which the program may still change.
type byteSource struct {
	buf              []int8
	pos, count, mark int
}

// javaSink is where a PrintStream over a Java OutputStream gathers what
// a call prints, which flushSink then writes to the stream.
type javaSink struct {
	buf    bytes.Buffer
	target *Object
}

func bytesOf8(b []int8) []byte {
	out := make([]byte, len(b))
	for i, x := range b {
		out[i] = byte(x)
	}
	return out
}

func int8sOf(b []byte) []int8 {
	out := make([]int8, len(b))
	for i, x := range b {
		out[i] = int8(x)
	}
	return out
}

// byteRange checks the arguments of read(byte[], int, int) and
// write(byte[], int, int).
func (t *Thread) byteRange(arr *Object, off, n int32) ([]int8, *Object) {
	if arr == nil {
		return nil, t.npe("")
	}
	b := arr.native.([]int8)
	if off < 0 || n < 0 || int(off) > len(b)-int(n) {
		return nil, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(int(off))+", "+itoa(int(off))+" + "+itoa(int(n))+") out of bounds for length "+itoa(len(b)))
	}
	return b[off : off+n], nil
}

// writeTo writes bytes to a Java OutputStream.
func (t *Thread) writeTo(out *Object, b []byte) *Object {
	if len(b) == 0 {
		return nil
	}
	if s, ok := out.native.(*byteSink); ok && out.class.Name == "java/io/ByteArrayOutputStream" {
		s.b = append(s.b, b...)
		return nil
	}
	_, exc := t.vcall(out, "write", "([BII)V", t.newByteArray(int8sOf(b)), Int(0), Int(int32(len(b))))
	return exc
}

// flushSink writes what a PrintStream over a Java OutputStream printed.
func (t *Thread) flushSink(p *printStream) *Object {
	if p == nil || p.sink == nil {
		return nil
	}
	p.vm.outMu.Lock()
	p.w.Flush()
	b := bytes.Clone(p.sink.buf.Bytes())
	p.sink.buf.Reset()
	p.vm.outMu.Unlock()
	if exc := t.writeTo(p.sink.target, b); exc != nil {
		return exc
	}
	if p.autoFlush && bytes.IndexByte(b, '\n') >= 0 {
		_, exc := t.vcall(p.sink.target, "flush", "()V")
		return exc
	}
	return nil
}

// readByte calls a stream's read().
func (t *Thread) readByte(in *Object) (int32, *Object) {
	v, exc := t.vcall(in, "read", "()I")
	return v.I(), exc
}

// readInto is InputStream.read(byte[], int, int) by read().
func (t *Thread) readInto(in *Object, b []int8) (int, *Object) {
	if len(b) == 0 {
		return 0, nil
	}
	c, exc := t.readByte(in)
	if exc != nil || c < 0 {
		return -1, exc
	}
	b[0] = int8(c)
	n := 1
	for ; n < len(b); n++ {
		c, exc := t.readByte(in)
		if exc != nil {
			if exc.class.isSubclassOfName("java/io/IOException") {
				break
			}
			return 0, exc
		}
		if c < 0 {
			break
		}
		b[n] = int8(c)
	}
	return n, nil
}

// readAll reads a stream to its end by read(byte[], int, int), or at
// most max bytes.
func (t *Thread) readAll(in *Object, max int) ([]byte, *Object) {
	var out []byte
	buf := t.vm.newPrimArray('B', 8192)
	for len(out) < max {
		n := min(8192, max-len(out))
		v, exc := t.vcall(in, "read", "([BII)I", Ref(buf), Int(0), Int(int32(n)))
		if exc != nil {
			return nil, exc
		}
		if v.I() < 0 {
			break
		}
		out = append(out, bytesOf8(buf.native.([]int8)[:v.I()])...)
	}
	return out, nil
}

// wrapPrintStream makes every PrintStream native write what it printed
// to the Java OutputStream under it, if it has one.
func wrapPrintStream() {
	const prefix = "java/io/PrintStream."
	for k, n := range natives {
		if !strings.HasPrefix(k, prefix) || strings.HasPrefix(k, prefix+"<init>") {
			continue
		}
		n := n
		natives[k] = func(t *Thread, a []Value) (Value, *Object) {
			v, exc := n(t, a)
			if p, ok := a[0].R.native.(*printStream); ok && p.sink != nil {
				if e := t.flushSink(p); e != nil && exc == nil {
					exc = e
				}
			}
			return v, exc
		}
	}
}

// regIO registers java.io's byte streams. natives_string.go's init calls
// it last, so that these replace its natives of System.in's stream.
func regIO() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		str  = "Ljava/lang/String;"
		os   = "Ljava/io/OutputStream;"
		is   = "Ljava/io/InputStream;"
		none = "()V"
	)
	noop := nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil })

	// InputStream: its own natives work on System.in; a subclass's work by
	// its read().
	stdin := func(a []Value) *inputStream { s, _ := a[0].R.native.(*inputStream); return s }
	readBytesN := natives["java/io/InputStream.read([BII)I"]
	readAllN := natives["java/io/InputStream.readAllBytes()[B"]
	reg("java/io/InputStream",
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if stdin(a) != nil {
				return readBytesN(t, a)
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			n, exc := t.readInto(a[0].R, b)
			return Int(int32(n)), exc
		}),
		"readAllBytes()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			if stdin(a) != nil {
				return readAllN(t, a)
			}
			b, exc := t.readAll(a[0].R, 1<<31-1)
			return t.newByteArray(int8sOf(b)), exc
		}),
		"readNBytes(I)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "len < 0")
			}
			b, exc := t.readAll(a[0].R, int(a[1].I()))
			return t.newByteArray(int8sOf(b)), exc
		}),
		"readNBytes([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			n := 0
			for n < len(b) {
				v, exc := t.vcall(a[0].R, "read", "([BII)I", a[1], Int(a[2].I()+int32(n)), Int(int32(len(b)-n)))
				if exc != nil {
					return void, exc
				}
				if v.I() < 0 {
					break
				}
				n += int(v.I())
			}
			return Int(int32(n)), nil
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			var n int64
			for n < a[1].J() {
				c, exc := t.readByte(a[0].R)
				if exc != nil {
					return void, exc
				}
				if c < 0 {
					break
				}
				n++
			}
			return Long(n), nil
		}),
		"skipNBytes(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			for i := int64(0); i < a[1].J(); i++ {
				c, exc := t.readByte(a[0].R)
				if exc != nil {
					return void, exc
				}
				if c < 0 {
					return void, t.throwNew("java/io/EOFException", "")
				}
			}
			return void, nil
		}),
		"transferTo("+os+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b, exc := t.readAll(a[0].R, 1<<62)
			if exc != nil {
				return void, exc
			}
			return Long(int64(len(b))), t.writeTo(a[1].R, b)
		}),
		"mark(I)V", noop,
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/io/IOException", "mark/reset not supported")
		}),
		"nullInputStream()"+is, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/io/InputStream$Null", nil)), nil
		}),
	)
	defGoClass("java/io/InputStream$Null", "java/io/InputStream", nil,
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(-1), nil }),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil || len(b) == 0 {
				return Int(0), exc
			}
			return Int(-1), nil
		}),
	)

	// OutputStream.
	reg("java/io/OutputStream",
		"<init>()V", noop,
		"close()V", noop,
		"flush()V", noop,
		"write([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "write", "([BII)V", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			for _, x := range b {
				if _, exc := t.vcall(a[0].R, "write", "(I)V", Int(int32(x))); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"nullOutputStream()"+os, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/io/OutputStream$Null", nil)), nil
		}),
	)
	defGoClass("java/io/OutputStream$Null", "java/io/OutputStream", nil,
		"write(I)V", noop,
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			return void, exc
		}),
	)

	// FilterOutputStream.
	filterOut := func(t *Thread, o *Object) *Object {
		f := o.class.field("out", "")
		if f == nil {
			return nil
		}
		return o.fields[f.slot].R
	}
	reg("java/io/FilterOutputStream",
		"<init>("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f := a[0].R.class.field("out", ""); f != nil {
				a[0].R.fields[f.slot] = a[1]
			}
			return void, nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(filterOut(t, a[0].R), "write", "(I)V", a[1])
		}),
		"write([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "write", "([BII)V", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			for _, x := range b {
				if _, exc := t.vcall(a[0].R, "write", "(I)V", Int(int32(x))); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(filterOut(t, a[0].R), "flush", none)
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "flush", none)
			_, exc2 := t.vcall(filterOut(t, a[0].R), "close", none)
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
	)

	// FilterInputStream.
	filterIn := func(o *Object) *Object {
		if f := o.class.field("in", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	delegateIn := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			in := filterIn(a[0].R)
			if in == nil {
				return void, t.npe("")
			}
			return t.vcall(in, name, desc, a[1:]...)
		})
	}
	reg("java/io/FilterInputStream",
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f := a[0].R.class.field("in", ""); f != nil {
				a[0].R.fields[f.slot] = a[1]
			}
			return void, nil
		}),
		"read()I", delegateIn("read", "()I"),
		"read([B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "read", "([BII)I", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"read([BII)I", delegateIn("read", "([BII)I"),
		"skip(J)J", delegateIn("skip", "(J)J"),
		"available()I", delegateIn("available", "()I"),
		"close()V", delegateIn("close", "()V"),
		"mark(I)V", delegateIn("mark", "(I)V"),
		"reset()V", delegateIn("reset", "()V"),
		"markSupported()Z", delegateIn("markSupported", "()Z"),
	)

	// DataInputStream.
	inOf := func(t *Thread, o *Object) (*Object, *Object) {
		in := filterIn(o)
		if in == nil {
			return nil, t.npe("")
		}
		return in, nil
	}
	readFully := func(t *Thread, o *Object, arr *Object, off, n int32) *Object {
		in, exc := inOf(t, o)
		if exc != nil {
			return exc
		}
		if _, exc := t.byteRange(arr, off, n); exc != nil {
			return exc
		}
		for n > 0 {
			v, exc := t.vcall(in, "read", "([BII)I", Ref(arr), Int(off), Int(n))
			if exc != nil {
				return exc
			}
			if v.I() < 0 {
				return t.throwNew("java/io/EOFException", "")
			}
			off += v.I()
			n -= v.I()
		}
		return nil
	}
	// readN reads n bytes, big-endian.
	readN := func(t *Thread, o *Object, n int) (uint64, *Object) {
		in, exc := inOf(t, o)
		if exc != nil {
			return 0, exc
		}
		var x uint64
		for i := 0; i < n; i++ {
			c, exc := t.readByte(in)
			if exc != nil {
				return 0, exc
			}
			if c < 0 {
				return 0, t.throwNew("java/io/EOFException", "")
			}
			x = x<<8 | uint64(c)
		}
		return x, nil
	}
	readNum := func(n int, conv func(x uint64) Value) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := readN(t, a[0].R, n)
			if exc != nil {
				return void, exc
			}
			return conv(x), nil
		})
	}
	readUTF := func(t *Thread, o *Object) (Value, *Object) {
		n, exc := t.vcall(o, "readUnsignedShort", "()I")
		if exc != nil {
			return void, exc
		}
		arr := t.vm.newPrimArray('B', int(n.I()))
		if _, exc := t.vcall(o, "readFully", "([B)V", Ref(arr)); exc != nil {
			return void, exc
		}
		cs, ok := decodeModifiedUTF8(bytesOf8(arr.native.([]int8)))
		if !ok {
			return void, t.throwNew("java/io/IOException", "malformed input")
		}
		return Ref(t.vm.NewStringUTF16(cs)), nil
	}
	reg("java/io/DataInputStream",
		"<init>("+is+")V", natives["java/io/FilterInputStream.<init>("+is+")V"],
		"read([B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := inOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(in, "read", "([BII)I", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"read([BII)I", delegateIn("read", "([BII)I"),
		"readFully([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, readFully(t, a[0].R, a[1].R, 0, int32(a[1].R.ArrayLength()))
		}),
		"readFully([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, readFully(t, a[0].R, a[1].R, a[2].I(), a[3].I())
		}),
		"skipBytes(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := inOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			n := int32(0)
			for n < a[1].I() {
				v, exc := t.vcall(in, "skip", "(J)J", Long(int64(a[1].I()-n)))
				if exc != nil {
					return void, exc
				}
				if v.J() <= 0 {
					break
				}
				n += int32(v.J())
			}
			return Int(n), nil
		}),
		"readBoolean()Z", readNum(1, func(x uint64) Value { return Bool(x != 0) }),
		"readByte()B", readNum(1, func(x uint64) Value { return Int(int32(int8(x))) }),
		"readUnsignedByte()I", readNum(1, func(x uint64) Value { return Int(int32(x)) }),
		"readShort()S", readNum(2, func(x uint64) Value { return Int(int32(int16(x))) }),
		"readUnsignedShort()I", readNum(2, func(x uint64) Value { return Int(int32(x)) }),
		"readChar()C", readNum(2, func(x uint64) Value { return Int(int32(uint16(x))) }),
		"readInt()I", readNum(4, func(x uint64) Value { return Int(int32(x)) }),
		"readLong()J", readNum(8, func(x uint64) Value { return Long(int64(x)) }),
		"readFloat()F", readNum(4, func(x uint64) Value { return Float(math.Float32frombits(uint32(x))) }),
		"readDouble()D", readNum(8, func(x uint64) Value { return Double(math.Float64frombits(x)) }),
		"readUTF()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return readUTF(t, a[0].R) }),
		"readUTF(Ljava/io/DataInput;)"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return readUTF(t, a[0].R)
		}),
		"readLine()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := inOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			var cs []uint16
			for {
				c, exc := t.readByte(in)
				if exc != nil {
					return void, exc
				}
				if c < 0 {
					if cs == nil {
						return void, nil
					}
					break
				}
				if c == '\n' {
					break
				}
				if c == '\r' {
					// A following \n is part of the line end; the stream can't
					// push it back, so it is left for the next line here.
					break
				}
				cs = append(cs, uint16(c))
			}
			if cs == nil {
				cs = []uint16{}
			}
			return Ref(t.vm.NewStringUTF16(cs)), nil
		}),
	)

	// DataOutputStream.
	written := func(o *Object, n int) {
		if f := o.class.field("written", ""); f != nil {
			v := o.fields[f.slot].I() + int32(n)
			if v < 0 {
				v = math.MaxInt32
			}
			o.fields[f.slot] = Int(v)
		}
	}
	outOf := func(t *Thread, o *Object) (*Object, *Object) {
		out := filterOut(t, o)
		if out == nil {
			return nil, t.npe("")
		}
		return out, nil
	}
	writeN := func(t *Thread, o *Object, b []byte) *Object {
		out, exc := outOf(t, o)
		if exc != nil {
			return exc
		}
		if exc := t.writeTo(out, b); exc != nil {
			return exc
		}
		written(o, len(b))
		return nil
	}
	be := func(x uint64, n int) []byte {
		b := make([]byte, n)
		for i := n - 1; i >= 0; i-- {
			b[i] = byte(x)
			x >>= 8
		}
		return b
	}
	writeNum := func(n int, conv func(v Value) uint64) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, writeN(t, a[0].R, be(conv(a[1]), n))
		})
	}
	reg("java/io/DataOutputStream",
		"<init>("+os+")V", natives["java/io/FilterOutputStream.<init>("+os+")V"],
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			out, exc := outOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(out, "write", "(I)V", a[1]); exc != nil {
				return void, exc
			}
			written(a[0].R, 1)
			return void, nil
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, writeN(t, a[0].R, bytesOf8(b))
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			out, exc := outOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.vcall(out, "flush", none)
		}),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f := a[0].R.class.field("written", ""); f != nil {
				return a[0].R.fields[f.slot], nil
			}
			return Int(0), nil
		}),
		"writeBoolean(Z)V", writeNum(1, func(v Value) uint64 { return uint64(v.I() & 1) }),
		"writeByte(I)V", writeNum(1, func(v Value) uint64 { return uint64(v.I()) }),
		"writeShort(I)V", writeNum(2, func(v Value) uint64 { return uint64(v.I()) }),
		"writeChar(I)V", writeNum(2, func(v Value) uint64 { return uint64(v.I()) }),
		"writeInt(I)V", writeNum(4, func(v Value) uint64 { return uint64(uint32(v.I())) }),
		"writeLong(J)V", writeNum(8, func(v Value) uint64 { return uint64(v.J()) }),
		"writeFloat(F)V", writeNum(4, func(v Value) uint64 { return uint64(math.Float32bits(v.F())) }),
		"writeDouble(D)V", writeNum(8, func(v Value) uint64 { return math.Float64bits(v.D()) }),
		"writeBytes("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cs := chars(a[1].R)
			b := make([]byte, len(cs))
			for i, c := range cs {
				b[i] = byte(c)
			}
			return void, writeN(t, a[0].R, b)
		}),
		"writeChars("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			var b []byte
			for _, c := range chars(a[1].R) {
				b = append(b, byte(c>>8), byte(c))
			}
			return void, writeN(t, a[0].R, b)
		}),
		"writeUTF("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			enc := encodeModifiedUTF8(chars(a[1].R))
			if len(enc) > 65535 {
				return void, t.throwNew("java/io/IOException", "encoded string too long: "+itoa(len(enc))+" bytes")
			}
			return void, writeN(t, a[0].R, append(be(uint64(len(enc)), 2), enc...))
		}),
	)

	// PrintStream over an OutputStream.
	newPrint := func(t *Thread, o, out *Object, autoFlush bool) *Object {
		if out == nil {
			return t.npe("Null output stream")
		}
		if f := o.class.field("out", ""); f != nil {
			o.fields[f.slot] = Ref(out)
		}
		if p, ok := out.native.(*printStream); ok && p.sink == nil {
			// A PrintStream over System.out or System.err writes to it.
			o.native = &printStream{w: p.w, vm: t.vm, autoFlush: autoFlush || p.autoFlush, out: out}
			return nil
		}
		s := &javaSink{target: out}
		o.native = &printStream{w: bufio.NewWriter(&s.buf), vm: t.vm, autoFlush: autoFlush, out: out, sink: s}
		return nil
	}
	reg("java/io/PrintStream",
		"<init>("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newPrint(t, a[0].R, a[1].R, false)
		}),
		"<init>("+os+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newPrint(t, a[0].R, a[1].R, a[2].Z())
		}),
		"<init>("+os+"Z"+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newPrint(t, a[0].R, a[1].R, a[2].Z())
		}),
		"setError()V", noop,
		"clearError()V", noop,
	)
	flush := natives["java/io/PrintStream.flush()V"]
	reg("java/io/PrintStream",
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*printStream)
			if p == nil {
				return void, nil
			}
			if p.sink == nil {
				return flush(t, a)
			}
			if exc := t.flushSink(p); exc != nil {
				return void, exc
			}
			return t.vcall(p.sink.target, "flush", none)
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*printStream)
			if p == nil {
				return void, nil
			}
			if p.sink == nil {
				return flush(t, a)
			}
			if exc := t.flushSink(p); exc != nil {
				return void, exc
			}
			return t.vcall(p.sink.target, "close", none)
		}),
	)
	wrapPrintStream()

	// ByteArrayOutputStream.
	sink := func(a []Value) *byteSink {
		s, _ := a[0].R.native.(*byteSink)
		if s == nil {
			s = &byteSink{}
			a[0].R.native = s
		}
		return s
	}
	bos := "java/io/ByteArrayOutputStream"
	reg(bos,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &byteSink{b: make([]byte, 0, 32)}
			return void, nil
		}),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Negative initial size: "+itoa(int(a[1].I())))
			}
			a[0].R.native = &byteSink{b: make([]byte, 0, a[1].I())}
			return void, nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sink(a)
			s.b = append(s.b, byte(a[1].I()))
			return void, nil
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			s := sink(a)
			s.b = append(s.b, bytesOf8(b)...)
			return void, nil
		}),
		"writeBytes([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s := sink(a)
			s.b = append(s.b, bytesOf8(a[1].R.native.([]int8))...)
			return void, nil
		}),
		"writeTo("+os+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, t.writeTo(a[1].R, bytes.Clone(sink(a).b))
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sink(a)
			s.b = s.b[:0]
			return void, nil
		}),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(sink(a).b))), nil }),
		"toByteArray()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newByteArray(int8sOf(sink(a).b)), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewStringUTF16(decodeBytes(int8sOf(sink(a).b), "UTF-8"))), nil
		}),
		"toString("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("charsetName")
			}
			return Ref(t.vm.NewStringUTF16(decodeBytes(int8sOf(sink(a).b), GoString(a[1].R)))), nil
		}),
		"toString(I)"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			b := sink(a).b
			cs := make([]uint16, len(b))
			for i, x := range b {
				cs[i] = uint16(a[1].I())<<8 | uint16(x)
			}
			return Ref(t.vm.NewStringUTF16(cs)), nil
		}),
		"close()V", noop,
	)

	// ByteArrayInputStream.
	src := func(a []Value) *byteSource { s, _ := a[0].R.native.(*byteSource); return s }
	bis := "java/io/ByteArrayInputStream"
	reg(bis,
		"<init>([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			a[0].R.native = &byteSource{buf: b, count: len(b)}
			return void, nil
		}),
		"<init>([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[2].I()), int(a[3].I())
			a[0].R.native = &byteSource{buf: b, pos: off, mark: off, count: min(off+n, len(b))}
			return void, nil
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := src(a)
			if s.pos >= s.count {
				return Int(-1), nil
			}
			s.pos++
			return Int(int32(uint8(s.buf[s.pos-1]))), nil
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			s := src(a)
			if s.pos >= s.count {
				return Int(-1), nil
			}
			n := copy(b, s.buf[s.pos:s.count])
			s.pos += n
			return Int(int32(n)), nil
		}),
		"readNBytes([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			s := src(a)
			n := copy(b, s.buf[min(s.pos, s.count):s.count])
			s.pos += n
			return Int(int32(n)), nil
		}),
		"readAllBytes()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := src(a)
			v := t.newByteArray(s.buf[min(s.pos, s.count):s.count])
			s.pos = s.count
			return v, nil
		}),
		"transferTo("+os+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s := src(a)
			b := bytesOf8(s.buf[min(s.pos, s.count):s.count])
			s.pos = s.count
			return Long(int64(len(b))), t.writeTo(a[1].R, b)
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := src(a)
			n := min(a[1].J(), int64(s.count-s.pos))
			if n < 0 {
				n = 0
			}
			s.pos += int(n)
			return Long(n), nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := src(a)
			return Int(int32(max(0, s.count-s.pos))), nil
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { src(a).mark = src(a).pos; return void, nil }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) { src(a).pos = src(a).mark; return void, nil }),
		"close()V", noop,
	)

	if n := natives["java/lang/Throwable.getCause()Ljava/lang/Throwable;"]; n != nil {
		reg("java/io/UncheckedIOException", "getCause()Ljava/io/IOException;", n)
	}
}

// decodeModifiedUTF8 decodes the modified UTF-8 of DataInput.readUTF.
func decodeModifiedUTF8(b []byte) ([]uint16, bool) {
	cs := make([]uint16, 0, len(b))
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c < 0x80:
			cs = append(cs, uint16(c))
			i++
		case c&0xE0 == 0xC0:
			if i+1 >= len(b) || b[i+1]&0xC0 != 0x80 {
				return nil, false
			}
			cs = append(cs, uint16(c&0x1F)<<6|uint16(b[i+1]&0x3F))
			i += 2
		case c&0xF0 == 0xE0:
			if i+2 >= len(b) || b[i+1]&0xC0 != 0x80 || b[i+2]&0xC0 != 0x80 {
				return nil, false
			}
			cs = append(cs, uint16(c&0x0F)<<12|uint16(b[i+1]&0x3F)<<6|uint16(b[i+2]&0x3F))
			i += 3
		default:
			return nil, false
		}
	}
	return cs, true
}

// encodeModifiedUTF8 encodes chars as DataOutput.writeUTF does.
func encodeModifiedUTF8(cs []uint16) []byte {
	var b []byte
	for _, c := range cs {
		switch {
		case c >= 1 && c < 0x80:
			b = append(b, byte(c))
		case c < 0x800:
			b = append(b, byte(0xC0|c>>6), byte(0x80|c&0x3F))
		default:
			b = append(b, byte(0xE0|c>>12), byte(0x80|(c>>6)&0x3F), byte(0x80|c&0x3F))
		}
	}
	return b
}
