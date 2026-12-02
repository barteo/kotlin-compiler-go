package vm

import "strings"

// java.io's character streams: the Reader and Writer bases, which work
// on a subclass by its read(char[], int, int) and write(char[], int,
// int), and the JDK's readers and writers, as Go payloads.

// charSrc is the payload of a StringReader or CharArrayReader.
type charSrc struct {
	cs        []uint16
	pos, mark int
	closed    bool
}

// isReader is the payload of an InputStreamReader.
type isReader struct {
	in          *Object
	dec         charDecoder
	buf         []uint16
	eof, closed bool
}

// bufReader is the payload of a BufferedReader: buf[pos:] is what it
// read ahead; with a mark, buf keeps what it read since the mark.
type bufReader struct {
	in                   *Object
	buf                  []uint16
	pos, size            int
	mark, limit          int // mark -1: none; -2: invalidated
	skipLF, markedSkipLF bool
}

// osWriter is the payload of an OutputStreamWriter.
type osWriter struct {
	out    *Object
	enc    charEncoder
	buf    []byte
	closed bool
}

// bufWriter is the payload of a BufferedWriter.
type bufWriter struct {
	out  *Object
	buf  []uint16
	size int
}

// printWriter is the payload of a PrintWriter, whose Writer is its out
// field.
type printWriter struct {
	autoFlush, err bool
}

const (
	readerC = "java/io/Reader"
	writerC = "java/io/Writer"
)

func (t *Thread) ioErr(msg string) *Object { return t.throwNew("java/io/IOException", msg) }

func (t *Thread) streamClosed() *Object { return t.ioErr("Stream closed") }

func (t *Thread) newCharArray(cs []uint16) Value {
	a := t.vm.newPrimArray('C', len(cs))
	copy(a.native.([]uint16), cs)
	return Ref(a)
}

// charRange checks the arguments of read(char[], int, int) and
// write(char[], int, int).
func (t *Thread) charRange(arr *Object, off, n int32) ([]uint16, *Object) {
	if arr == nil {
		return nil, t.npe("")
	}
	b := arr.native.([]uint16)
	if off < 0 || n < 0 || int(off) > len(b)-int(n) {
		return nil, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(int(off))+", "+itoa(int(off))+" + "+itoa(int(n))+") out of bounds for length "+itoa(len(b)))
	}
	return b[off : off+n], nil
}

// strRange is a String's chars off..off+n, for write(String, int, int).
func (t *Thread) strRange(s *Object, off, n int32) ([]uint16, *Object) {
	if s == nil {
		return nil, t.npe("")
	}
	cs := chars(s)
	if off < 0 || n < 0 || int(off) > len(cs)-int(n) {
		return nil, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(int(off))+", "+itoa(int(off))+" + "+itoa(int(n))+") out of bounds for length "+itoa(len(cs)))
	}
	return cs[off : off+n], nil
}

// seqRange is append(CharSequence, int, int)'s chars: of "null" for a
// null sequence.
func (t *Thread) seqRange(o *Object, start, end int32) ([]uint16, *Object) {
	var cs []uint16
	if o == nil {
		cs = toUTF16("null")
	} else {
		var exc *Object
		if cs, exc = t.charSeq(o); exc != nil {
			return nil, exc
		}
	}
	if start < 0 || start > end || int(end) > len(cs) {
		return nil, t.throwNew("java/lang/IndexOutOfBoundsException", "start "+itoa(int(start))+", end "+itoa(int(end))+", length "+itoa(len(cs)))
	}
	return cs[start:end], nil
}

func setLock(o, lock *Object) {
	if f := o.class.field("lock", "Ljava/lang/Object;"); f != nil {
		o.fields[f.slot] = Ref(lock)
	}
}

// writeChars writes chars to a Writer.
func (t *Thread) writeChars(w *Object, cs []uint16) *Object {
	switch p := w.nativeOrNil().(type) {
	case *strBuf:
		if w.class.Name == "java/io/StringWriter" {
			p.b = append(p.b, cs...)
			return nil
		}
	case *bufWriter:
		if w.class.Name == "java/io/BufferedWriter" {
			return t.bufWrite(p, cs)
		}
	}
	_, exc := t.vcall(w, "write", "([CII)V", t.newCharArray(cs), Int(0), Int(int32(len(cs))))
	return exc
}

// readChars reads into cs from a Reader, returning -1 at its end.
func (t *Thread) readChars(r *Object, cs []uint16) (int, *Object) {
	arr := t.vm.newPrimArray('C', len(cs))
	v, exc := t.vcall(r, "read", "([CII)I", Ref(arr), Int(0), Int(int32(len(cs))))
	if exc != nil {
		return 0, exc
	}
	n := int(v.I())
	if n > 0 {
		copy(cs, arr.native.([]uint16)[:n])
	}
	return n, nil
}

// newOSWriter returns an OutputStreamWriter over out.
func (t *Thread) newOSWriter(out *Object, cs string) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/io/OutputStreamWriter"))
	o.native = &osWriter{out: out, enc: charEncoder{cs: cs}}
	setLock(o, out)
	return o
}

// newBufWriter returns a BufferedWriter over w.
func (t *Thread) newBufWriter(w *Object) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/io/BufferedWriter"))
	o.native = &bufWriter{out: w, size: 8192}
	setLock(o, w)
	return o
}

func (t *Thread) bufWrite(p *bufWriter, cs []uint16) *Object {
	if p.out == nil {
		return t.streamClosed()
	}
	if len(cs) >= p.size {
		if exc := t.bufFlush(p); exc != nil {
			return exc
		}
		return t.writeChars(p.out, cs)
	}
	p.buf = append(p.buf, cs...)
	if len(p.buf) >= p.size {
		return t.bufFlush(p)
	}
	return nil
}

func (t *Thread) bufFlush(p *bufWriter) *Object {
	if len(p.buf) == 0 {
		return nil
	}
	cs := p.buf
	p.buf = nil
	return t.writeChars(p.out, cs)
}

func (t *Thread) osWrite(p *osWriter, cs []uint16) *Object {
	if p.closed {
		return t.streamClosed()
	}
	p.buf = append(p.buf, p.enc.encode(cs)...)
	if len(p.buf) >= 8192 {
		return t.osFlushBuf(p)
	}
	return nil
}

func (t *Thread) osFlushBuf(p *osWriter) *Object {
	if len(p.buf) == 0 {
		return nil
	}
	b := p.buf
	p.buf = nil
	return t.writeTo(p.out, b)
}

// fillIS decodes more of an InputStreamReader's stream.
func (t *Thread) fillIS(p *isReader) *Object {
	buf := t.vm.newPrimArray('B', 8192)
	for len(p.buf) == 0 && !p.eof {
		v, exc := t.vcall(p.in, "read", "([BII)I", Ref(buf), Int(0), Int(8192))
		if exc != nil {
			return exc
		}
		if v.I() < 0 {
			p.eof = true
			p.buf = append(p.buf, p.dec.decode(nil, true)...)
			break
		}
		p.buf = append(p.buf, p.dec.decode(bytesOf8(buf.native.([]int8)[:v.I()]), false)...)
	}
	return nil
}

// fillBuf reads more into a BufferedReader's buffer; it returns false at
// the end of its reader.
func (t *Thread) fillBuf(p *bufReader) (bool, *Object) {
	switch {
	case p.mark < 0:
		p.buf, p.pos = p.buf[:0], 0
	case p.pos-p.mark > p.limit:
		p.mark = -2
		p.buf, p.pos = p.buf[:0], 0
	default:
		p.buf = append([]uint16(nil), p.buf[p.mark:]...)
		p.pos -= p.mark
		p.mark = 0
	}
	cs := make([]uint16, p.size)
	for {
		n, exc := t.readChars(p.in, cs)
		if exc != nil {
			return false, exc
		}
		if n < 0 {
			return false, nil
		}
		if n > 0 {
			p.buf = append(p.buf, cs[:n]...)
			return true, nil
		}
	}
}

// encodingOf is InputStreamReader.getEncoding's historical name.
func encodingOf(cs string) string {
	switch cs {
	case "UTF-8":
		return "UTF8"
	case "US-ASCII":
		return "ASCII"
	case "ISO-8859-1":
		return "ISO8859_1"
	case "UTF-16BE":
		return "UnicodeBigUnmarked"
	case "UTF-16LE":
		return "UnicodeLittleUnmarked"
	case "UTF-32":
		return "UTF_32"
	case "UTF-32BE":
		return "UTF_32BE"
	case "UTF-32LE":
		return "UTF_32LE"
	case "windows-1251":
		return "Cp1251"
	case "windows-1252":
		return "Cp1252"
	}
	return cs
}

// isIOException says whether a thrown exception is an IOException,
// which PrintWriter swallows.
func isIOException(exc *Object) bool {
	return exc != nil && exc.class.isSubclassOfName("java/io/IOException")
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		str  = "Ljava/lang/String;"
		seq  = "Ljava/lang/CharSequence;"
		none = "()V"
	)

	// Reader.
	reg(readerC,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { setLock(a[0].R, a[0].R); return void, nil }),
		"<init>(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setLock(a[0].R, a[1].R)
			return void, nil
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			var c [1]uint16
			n, exc := t.readChars(a[0].R, c[:])
			if exc != nil || n < 1 {
				return Int(-1), exc
			}
			return Int(int32(c[0])), nil
		}),
		"read([C)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "read", "([CII)I", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "skip value is negative")
			}
			var n int64
			cs := make([]uint16, 8192)
			for n < a[1].J() {
				k, exc := t.readChars(a[0].R, cs[:min(int64(len(cs)), a[1].J()-n)])
				if exc != nil {
					return void, exc
				}
				if k < 0 {
					break
				}
				n += int64(k)
			}
			return Long(n), nil
		}),
		"ready()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.ioErr("mark() not supported") }),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.ioErr("reset() not supported") }),
		"transferTo(Ljava/io/Writer;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("out")
			}
			var n int64
			cs := make([]uint16, 8192)
			for {
				k, exc := t.readChars(a[0].R, cs)
				if exc != nil {
					return void, exc
				}
				if k < 0 {
					return Long(n), nil
				}
				if exc := t.writeChars(a[1].R, cs[:k]); exc != nil {
					return void, exc
				}
				n += int64(k)
			}
		}),
	)

	// Writer.
	reg(writerC,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { setLock(a[0].R, a[0].R); return void, nil }),
		"<init>(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setLock(a[0].R, a[1].R)
			return void, nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.writeChars(a[0].R, []uint16{uint16(a[1].I())})
		}),
		"write([C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "write", "([CII)V", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"write("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[0].R, "write", "("+str+"II)V", a[1], Int(0), Int(int32(len(chars(a[1].R)))))
		}),
		"write("+str+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.strRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, t.writeChars(a[0].R, cs)
		}),
		"append("+seq+")Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "write", "("+str+")V", Ref(s))
			return a[0], exc
		}),
		"append("+seq+"II)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.seqRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "write", "("+str+")V", Ref(t.vm.NewStringUTF16(cs)))
			return a[0], exc
		}),
		"append(C)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := t.vcall(a[0].R, "write", "(I)V", Int(int32(uint16(a[1].I()))))
			return a[0], exc
		}),
	)

	// StringReader and CharArrayReader.
	src := func(a []Value) *charSrc { s, _ := a[0].R.native.(*charSrc); return s }
	open := func(t *Thread, a []Value) (*charSrc, *Object) {
		s := src(a)
		if s == nil || s.closed {
			return nil, t.streamClosed()
		}
		return s, nil
	}
	srcNatives := []any{
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			if s.pos >= len(s.cs) {
				return Int(-1), nil
			}
			s.pos++
			return Int(int32(s.cs[s.pos-1])), nil
		}),
		"read([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			dst, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(dst) == 0 {
				return Int(0), nil
			}
			if s.pos >= len(s.cs) {
				return Int(-1), nil
			}
			n := copy(dst, s.cs[s.pos:])
			s.pos += n
			return Int(int32(n)), nil
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			if s.pos >= len(s.cs) {
				return Long(0), nil
			}
			n := max(-int64(s.pos), min(int64(len(s.cs)-s.pos), a[1].J()))
			s.pos += int(n)
			return Long(n), nil
		}),
		"ready()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := open(t, a)
			return Bool(exc == nil), exc
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Read-ahead limit < 0")
			}
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			s.mark = s.pos
			return void, nil
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			s.pos = s.mark
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if s := src(a); s != nil {
				s.closed = true
			}
			return void, nil
		}),
	}
	reg("java/io/StringReader", append([]any{
		"<init>(" + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setLock(a[0].R, a[0].R)
			a[0].R.native = &charSrc{cs: chars(a[1].R)}
			return void, nil
		}),
	}, srcNatives...)...)
	reg("java/io/CharArrayReader", append([]any{
		"<init>([C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setLock(a[0].R, a[0].R)
			a[0].R.native = &charSrc{cs: a[1].R.native.([]uint16)}
			return void, nil
		}),
		"<init>([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cs := a[1].R.native.([]uint16)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || off > len(cs) || n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			setLock(a[0].R, a[0].R)
			a[0].R.native = &charSrc{cs: cs[:min(len(cs), off+n)], pos: off, mark: off}
			return void, nil
		}),
	}, srcNatives...)...)
	reg("java/io/CharArrayReader", "ready()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
		s, exc := open(t, a)
		return Bool(exc == nil && s.pos < len(s.cs)), exc
	}))

	// StringWriter and CharArrayWriter.
	sb := func(a []Value) *strBuf { s, _ := a[0].R.native.(*strBuf); return s }
	sinkNatives := func(self string) []any {
		ret := "L" + self + ";"
		return []any{
			"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
				setLock(a[0].R, a[0].R)
				a[0].R.native = &strBuf{}
				return void, nil
			}),
			"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].I() < 0 {
					msg := "Negative buffer size"
					if self == "java/io/CharArrayWriter" {
						msg = "Negative initial size: " + itoa(int(a[1].I()))
					}
					return void, t.throwNew("java/lang/IllegalArgumentException", msg)
				}
				setLock(a[0].R, a[0].R)
				a[0].R.native = &strBuf{}
				return void, nil
			}),
			"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				sb(a).b = append(sb(a).b, uint16(a[1].I()))
				return void, nil
			}),
			"write([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
				if exc == nil {
					sb(a).b = append(sb(a).b, cs...)
				}
				return void, exc
			}),
			"write(" + str + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				sb(a).b = append(sb(a).b, chars(a[1].R)...)
				return void, nil
			}),
			"write(" + str + "II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := t.strRange(a[1].R, a[2].I(), a[3].I())
				if exc == nil {
					sb(a).b = append(sb(a).b, cs...)
				}
				return void, exc
			}),
			"append(" + seq + ")" + ret, nat(func(t *Thread, a []Value) (Value, *Object) {
				s, exc := t.toStringObj(a[1].R)
				if exc == nil {
					sb(a).b = append(sb(a).b, chars(s)...)
				}
				return a[0], exc
			}),
			"append(" + seq + "II)" + ret, nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := t.seqRange(a[1].R, a[2].I(), a[3].I())
				if exc == nil {
					sb(a).b = append(sb(a).b, cs...)
				}
				return a[0], exc
			}),
			"append(C)" + ret, nat(func(t *Thread, a []Value) (Value, *Object) {
				sb(a).b = append(sb(a).b, uint16(a[1].I()))
				return a[0], nil
			}),
			"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
				return Ref(t.vm.NewStringUTF16(append([]uint16(nil), sb(a).b...))), nil
			}),
			"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
			"close()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		}
	}
	reg("java/io/StringWriter", sinkNatives("java/io/StringWriter")...)
	reg("java/io/StringWriter", "getBuffer()Ljava/lang/StringBuffer;", nat(func(t *Thread, a []Value) (Value, *Object) {
		o := t.vm.alloc(t.vm.mustLoad("java/lang/StringBuffer"))
		o.native = sb(a)
		return Ref(o), nil
	}))
	reg("java/io/CharArrayWriter", sinkNatives("java/io/CharArrayWriter")...)
	reg("java/io/CharArrayWriter",
		"writeTo(Ljava/io/Writer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, t.writeChars(a[1].R, append([]uint16(nil), sb(a).b...))
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) { sb(a).b = sb(a).b[:0]; return void, nil }),
		"toCharArray()[C", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newCharArray(sb(a).b), nil }),
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(sb(a).b))), nil }),
	)

	// InputStreamReader.
	isr := func(t *Thread, a []Value) (*isReader, *Object) {
		p, _ := a[0].R.native.(*isReader)
		if p == nil || p.closed {
			return nil, t.streamClosed()
		}
		return p, nil
	}
	newISR := func(t *Thread, a []Value, cs string) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		setLock(a[0].R, a[1].R)
		a[0].R.native = &isReader{in: a[1].R, dec: charDecoder{cs: cs}}
		return void, nil
	}
	reg("java/io/InputStreamReader",
		"<init>(Ljava/io/InputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newISR(t, a, "UTF-8") }),
		"<init>(Ljava/io/InputStream;"+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.encodingName(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newISR(t, a, cs)
		}),
		"<init>(Ljava/io/InputStream;Ljava/nio/charset/Charset;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newISR(t, a, cs)
		}),
		"getEncoding()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*isReader)
			if p == nil || p.closed {
				return Ref(nil), nil
			}
			cs := p.dec.cs
			if p.dec.started && (cs == "UTF-16BE" || cs == "UTF-16LE") {
				cs = "UTF-16"
			}
			return t.str(encodingOf(cs)), nil
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := isr(t, a)
			if exc != nil {
				return void, exc
			}
			if exc := t.fillIS(p); exc != nil {
				return void, exc
			}
			if len(p.buf) == 0 {
				return Int(-1), nil
			}
			c := p.buf[0]
			p.buf = p.buf[1:]
			return Int(int32(c)), nil
		}),
		"read([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := isr(t, a)
			if exc != nil {
				return void, exc
			}
			dst, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(dst) == 0 {
				return Int(0), nil
			}
			if exc := t.fillIS(p); exc != nil {
				return void, exc
			}
			if len(p.buf) == 0 {
				return Int(-1), nil
			}
			n := copy(dst, p.buf)
			p.buf = p.buf[n:]
			return Int(int32(n)), nil
		}),
		"ready()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := isr(t, a)
			if exc != nil {
				return void, exc
			}
			if len(p.buf) > 0 {
				return Bool(true), nil
			}
			v, exc := t.vcall(p.in, "available", "()I")
			return Bool(exc == nil && v.I() > 0), exc
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*isReader)
			if p == nil || p.closed {
				return void, nil
			}
			p.closed = true
			return t.vcall(p.in, "close", none)
		}),
	)

	// OutputStreamWriter.
	osw := func(a []Value) *osWriter { p, _ := a[0].R.native.(*osWriter); return p }
	newOSW := func(t *Thread, a []Value, cs string) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		setLock(a[0].R, a[1].R)
		a[0].R.native = &osWriter{out: a[1].R, enc: charEncoder{cs: cs}}
		return void, nil
	}
	oswWrite := func(t *Thread, a []Value, cs []uint16) *Object {
		p := osw(a)
		if p == nil {
			return t.streamClosed()
		}
		return t.osWrite(p, cs)
	}
	reg("java/io/OutputStreamWriter",
		"<init>(Ljava/io/OutputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newOSW(t, a, "UTF-8") }),
		"<init>(Ljava/io/OutputStream;"+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("charsetName")
			}
			cs, exc := t.encodingName(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newOSW(t, a, cs)
		}),
		"<init>(Ljava/io/OutputStream;Ljava/nio/charset/Charset;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newOSW(t, a, cs)
		}),
		"getEncoding()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := osw(a)
			if p == nil || p.closed {
				return Ref(nil), nil
			}
			return t.str(encodingOf(p.enc.cs)), nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, oswWrite(t, a, []uint16{uint16(a[1].I())})
		}),
		"write([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, oswWrite(t, a, cs)
		}),
		"write("+str+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.strRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, oswWrite(t, a, cs)
		}),
		"append("+seq+"II)Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.seqRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return a[0], oswWrite(t, a, cs)
		}),
		"append("+seq+")Ljava/io/Writer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			return a[0], oswWrite(t, a, chars(s))
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := osw(a)
			if p == nil || p.closed {
				return void, t.streamClosed()
			}
			if exc := t.osFlushBuf(p); exc != nil {
				return void, exc
			}
			return t.vcall(p.out, "flush", none)
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := osw(a)
			if p == nil || p.closed {
				return void, nil
			}
			p.buf = append(p.buf, p.enc.flush()...)
			exc := t.osFlushBuf(p)
			p.closed = true
			_, exc2 := t.vcall(p.out, "close", none)
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
	)

	// BufferedReader.
	br := func(t *Thread, a []Value) (*bufReader, *Object) {
		p, _ := a[0].R.native.(*bufReader)
		if p == nil || p.in == nil {
			return nil, t.streamClosed()
		}
		return p, nil
	}
	newBR := func(t *Thread, a []Value, size int32) (Value, *Object) {
		if size <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Buffer size <= 0")
		}
		if a[1].R == nil {
			return void, t.npe("")
		}
		setLock(a[0].R, a[1].R)
		a[0].R.native = &bufReader{in: a[1].R, size: int(size), mark: -1}
		return void, nil
	}
	// next returns the next char, or -1 at the end.
	next := func(t *Thread, p *bufReader) (int32, *Object) {
		for {
			if p.pos >= len(p.buf) {
				ok, exc := t.fillBuf(p)
				if exc != nil || !ok {
					return -1, exc
				}
			}
			c := p.buf[p.pos]
			if p.skipLF {
				p.skipLF = false
				if c == '\n' {
					p.pos++
					continue
				}
			}
			return int32(c), nil
		}
	}
	reg("java/io/BufferedReader",
		"<init>(Ljava/io/Reader;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBR(t, a, 8192) }),
		"<init>(Ljava/io/Reader;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBR(t, a, a[2].I()) }),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			c, exc := next(t, p)
			if c >= 0 {
				p.pos++
			}
			return Int(c), exc
		}),
		"read([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			dst, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(dst) == 0 {
				return Int(0), nil
			}
			c, exc := next(t, p)
			if exc != nil || c < 0 {
				return Int(-1), exc
			}
			n := copy(dst, p.buf[p.pos:])
			p.pos += n
			return Int(int32(n)), nil
		}),
		"readLine()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			var line []uint16
			read := false
			for {
				if p.pos >= len(p.buf) {
					ok, exc := t.fillBuf(p)
					if exc != nil {
						return void, exc
					}
					if !ok {
						if !read {
							return Ref(nil), nil
						}
						return Ref(t.vm.NewStringUTF16(line)), nil
					}
				}
				if p.skipLF {
					p.skipLF = false
					if p.buf[p.pos] == '\n' {
						p.pos++
						continue
					}
				}
				read = true
				i := p.pos
				for i < len(p.buf) && p.buf[i] != '\n' && p.buf[i] != '\r' {
					i++
				}
				line = append(line, p.buf[p.pos:i]...)
				if i < len(p.buf) {
					p.skipLF = p.buf[i] == '\r'
					p.pos = i + 1
					return Ref(t.vm.NewStringUTF16(line)), nil
				}
				p.pos = i
			}
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "skip value is negative")
			}
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			var n int64
			for n < a[1].J() {
				c, exc := next(t, p)
				if exc != nil {
					return void, exc
				}
				if c < 0 {
					break
				}
				k := min(int64(len(p.buf)-p.pos), a[1].J()-n)
				p.pos += int(k)
				n += k
			}
			return Long(n), nil
		}),
		"ready()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			if p.pos < len(p.buf) {
				return Bool(true), nil
			}
			return t.vcall(p.in, "ready", "()Z")
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Read-ahead limit < 0")
			}
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			p.mark, p.limit, p.markedSkipLF = p.pos, int(a[1].I()), p.skipLF
			return void, nil
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := br(t, a)
			if exc != nil {
				return void, exc
			}
			switch p.mark {
			case -1:
				return void, t.ioErr("Stream not marked")
			case -2:
				return void, t.ioErr("Mark invalid")
			}
			p.pos, p.skipLF = p.mark, p.markedSkipLF
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*bufReader)
			if p == nil || p.in == nil {
				return void, nil
			}
			in := p.in
			p.in, p.buf = nil, nil
			return t.vcall(in, "close", none)
		}),
	)

	// BufferedWriter.
	bw := func(a []Value) *bufWriter { p, _ := a[0].R.native.(*bufWriter); return p }
	newBW := func(t *Thread, a []Value, size int32) (Value, *Object) {
		if size <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Buffer size <= 0")
		}
		if a[1].R == nil {
			return void, t.npe("")
		}
		setLock(a[0].R, a[1].R)
		a[0].R.native = &bufWriter{out: a[1].R, size: int(size)}
		return void, nil
	}
	bwWrite := func(t *Thread, a []Value, cs []uint16) *Object {
		p := bw(a)
		if p == nil {
			return t.streamClosed()
		}
		return t.bufWrite(p, cs)
	}
	reg("java/io/BufferedWriter",
		"<init>(Ljava/io/Writer;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBW(t, a, 8192) }),
		"<init>(Ljava/io/Writer;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBW(t, a, a[2].I()) }),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, bwWrite(t, a, []uint16{uint16(a[1].I())})
		}),
		"write([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, bwWrite(t, a, append([]uint16(nil), cs...))
		}),
		"write("+str+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.strRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, bwWrite(t, a, cs)
		}),
		"newLine()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, bwWrite(t, a, []uint16{'\n'})
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := bw(a)
			if p == nil || p.out == nil {
				return void, t.streamClosed()
			}
			if exc := t.bufFlush(p); exc != nil {
				return void, exc
			}
			return t.vcall(p.out, "flush", none)
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := bw(a)
			if p == nil || p.out == nil {
				return void, nil
			}
			exc := t.bufFlush(p)
			out := p.out
			p.out = nil
			_, exc2 := t.vcall(out, "close", none)
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
	)

	regPrintWriter()
}

func regPrintWriter() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		pw   = "java/io/PrintWriter"
		pwD  = "Ljava/io/PrintWriter;"
		str  = "Ljava/lang/String;"
		seq  = "Ljava/lang/CharSequence;"
		none = "()V"
	)
	outOf := func(o *Object) *Object {
		if f := o.class.field("out", "Ljava/io/Writer;"); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	setOut := func(o, w *Object) {
		if f := o.class.field("out", "Ljava/io/Writer;"); f != nil {
			o.fields[f.slot] = Ref(w)
		}
	}
	state := func(o *Object) *printWriter {
		p, _ := o.native.(*printWriter)
		if p == nil {
			p = &printWriter{}
			o.native = p
		}
		return p
	}
	// swallow sets the error flag for an IOException, which PrintWriter
	// doesn't throw.
	swallow := func(o *Object, exc *Object) *Object {
		if isIOException(exc) {
			state(o).err = true
			return nil
		}
		return exc
	}
	write := func(t *Thread, o *Object, cs []uint16) *Object {
		out := outOf(o)
		if out == nil {
			state(o).err = true
			return nil
		}
		return swallow(o, t.writeChars(out, cs))
	}
	flush := func(t *Thread, o *Object) *Object {
		out := outOf(o)
		if out == nil {
			state(o).err = true
			return nil
		}
		_, exc := t.vcall(out, "flush", none)
		return swallow(o, exc)
	}
	newline := func(t *Thread, o *Object) *Object {
		if exc := write(t, o, []uint16{'\n'}); exc != nil {
			return exc
		}
		if state(o).autoFlush {
			return flush(t, o)
		}
		return nil
	}
	init := func(o, w *Object, autoFlush bool) {
		setOut(o, w)
		setLock(o, w)
		o.native = &printWriter{autoFlush: autoFlush}
	}
	fromStream := func(t *Thread, a []Value, auto bool, cs string) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		init(a[0].R, t.newBufWriter(t.newOSWriter(a[1].R, cs)), auto)
		return void, nil
	}
	fromFile := func(t *Thread, a []Value, path *Object, cs string) (Value, *Object) {
		if path == nil {
			return void, t.npe("")
		}
		out, exc := t.openFileOut(GoString(path), false)
		if exc != nil {
			return void, exc
		}
		init(a[0].R, t.newBufWriter(t.newOSWriter(out, cs)), false)
		return void, nil
	}
	pathOf := func(o *Object) *Object {
		if o == nil {
			return nil
		}
		return o.class.vm.NewString(filePathOf(o))
	}
	reg(pw,
		"<init>(Ljava/io/Writer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			init(a[0].R, a[1].R, false)
			return void, nil
		}),
		"<init>(Ljava/io/Writer;Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			init(a[0].R, a[1].R, a[2].Z())
			return void, nil
		}),
		"<init>(Ljava/io/OutputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return fromStream(t, a, false, "UTF-8") }),
		"<init>(Ljava/io/OutputStream;Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return fromStream(t, a, a[2].Z(), "UTF-8") }),
		"<init>(Ljava/io/OutputStream;ZLjava/nio/charset/Charset;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[3].R)
			if exc != nil {
				return void, exc
			}
			return fromStream(t, a, a[2].Z(), cs)
		}),
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return fromFile(t, a, a[1].R, "UTF-8") }),
		"<init>("+str+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.encodingName(a[2].R)
			if exc != nil {
				return void, exc
			}
			return fromFile(t, a, a[1].R, cs)
		}),
		"<init>("+str+"Ljava/nio/charset/Charset;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			return fromFile(t, a, a[1].R, cs)
		}),
		"<init>(Ljava/io/File;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return fromFile(t, a, pathOf(a[1].R), "UTF-8") }),
		"<init>(Ljava/io/File;"+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.encodingName(a[2].R)
			if exc != nil {
				return void, exc
			}
			return fromFile(t, a, pathOf(a[1].R), cs)
		}),
		"<init>(Ljava/io/File;Ljava/nio/charset/Charset;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			return fromFile(t, a, pathOf(a[1].R), cs)
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, flush(t, a[0].R) }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			out := outOf(a[0].R)
			if out == nil {
				return void, nil
			}
			_, exc := t.vcall(out, "close", none)
			setOut(a[0].R, nil)
			return void, swallow(a[0].R, exc)
		}),
		"checkError()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			out := outOf(a[0].R)
			if out != nil {
				if exc := flush(t, a[0].R); exc != nil {
					return void, exc
				}
				if out.class.isSubclassOfName(pw) {
					return t.vcall(out, "checkError", "()Z")
				}
			}
			return Bool(state(a[0].R).err), nil
		}),
		"setError()V", nat(func(t *Thread, a []Value) (Value, *Object) { state(a[0].R).err = true; return void, nil }),
		"clearError()V", nat(func(t *Thread, a []Value) (Value, *Object) { state(a[0].R).err = false; return void, nil }),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, write(t, a[0].R, []uint16{uint16(a[1].I())})
		}),
		"write([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, write(t, a[0].R, append([]uint16(nil), cs...))
		}),
		"write([C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, write(t, a[0].R, append([]uint16(nil), a[1].R.native.([]uint16)...))
		}),
		"write("+str+"II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.strRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, write(t, a[0].R, cs)
		}),
		"write("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, write(t, a[0].R, chars(a[1].R))
		}),
		"println()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, newline(t, a[0].R) }),
	)
	// print and println of each type.
	text := func(t *Thread, v Value, desc string) ([]uint16, *Object) {
		switch desc {
		case "[C":
			if v.R == nil {
				return nil, t.npe("")
			}
			return append([]uint16(nil), v.R.native.([]uint16)...), nil
		case str:
			if v.R == nil {
				return toUTF16("null"), nil
			}
			return chars(v.R), nil
		}
		return t.formatValue(v, desc)
	}
	for _, desc := range []string{"Z", "C", "I", "J", "F", "D", "[C", str, "Ljava/lang/Object;"} {
		desc := desc
		reg(pw,
			"print("+desc+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := text(t, a[1], desc)
				if exc != nil {
					return void, exc
				}
				return void, write(t, a[0].R, cs)
			}),
			"println("+desc+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := text(t, a[1], desc)
				if exc != nil {
					return void, exc
				}
				if exc := write(t, a[0].R, cs); exc != nil {
					return void, exc
				}
				return void, newline(t, a[0].R)
			}),
		)
	}
	format := func(i int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[i].R, a[i+1].R)
			if exc != nil {
				return void, exc
			}
			if exc := write(t, a[0].R, chars(s)); exc != nil {
				return void, exc
			}
			if state(a[0].R).autoFlush {
				return a[0], flush(t, a[0].R)
			}
			return a[0], nil
		})
	}
	reg(pw,
		"printf("+str+"[Ljava/lang/Object;)"+pwD, format(1),
		"format("+str+"[Ljava/lang/Object;)"+pwD, format(1),
		"printf(Ljava/util/Locale;"+str+"[Ljava/lang/Object;)"+pwD, format(2),
		"format(Ljava/util/Locale;"+str+"[Ljava/lang/Object;)"+pwD, format(2),
		"append("+seq+")"+pwD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			return a[0], write(t, a[0].R, chars(s))
		}),
		"append("+seq+"II)"+pwD, nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.seqRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return a[0], write(t, a[0].R, cs)
		}),
		"append(C)"+pwD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return a[0], write(t, a[0].R, []uint16{uint16(a[1].I())})
		}),
	)

	// Throwable.printStackTrace(PrintWriter).
	reg("java/lang/Throwable", "printStackTrace("+pwD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		var b strings.Builder
		t.printStackTrace(a[0].R, &b)
		for _, line := range strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n") {
			if _, exc := t.vcall(a[1].R, "println", "(Ljava/lang/Object;)V", t.str(line)); exc != nil {
				return void, exc
			}
		}
		return void, nil
	}))
}
