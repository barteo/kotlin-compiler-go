package vm

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"errors"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"strings"
	"time"
)

// This file has java.util.zip's ZipInputStream, ZipOutputStream and
// ZipFile, and java.util.jar's JarFile, JarEntry, JarInputStream,
// JarOutputStream, Manifest and Attributes. ZipInputStream reads local
// headers itself, as the JDK's does; ZipOutputStream and ZipFile are on
// archive/zip.

// zipIn is a ZipInputStream's state, in its zinStream.
type zipIn struct {
	cur       *Object // the entry being read, or nil
	ze        *zipEntry
	remaining int64 // of a STORED entry
	crc       hash.Hash32
	entryEOF  bool
	charset   string

	// JarInputStream.
	man   *Object
	first *Object
}

// zipOut is a ZipOutputStream's state, in its zoutStream.
type zipOut struct {
	w        *zip.Writer
	jw       *jwriter
	cur      io.Writer
	ze       *zipEntry
	method   int32 // the current entry's
	defMeth  int32 // setMethod's
	level    int
	crc      hash.Hash32
	n        int64
	names    map[string]bool
	finished bool
	first    bool // a JarOutputStream's first entry is next
}

// jwriter writes to a Java OutputStream on the thread last set.
type jwriter struct {
	t   *Thread
	out *Object
	exc *Object
}

var errJavaExc = errors.New("java exception")

func (w *jwriter) Write(p []byte) (int, error) {
	if w.exc != nil {
		return 0, errJavaExc
	}
	if exc := w.t.writeTo(w.out, p); exc != nil {
		w.exc = exc
		return 0, errJavaExc
	}
	return len(p), nil
}

// zerr returns a Java exception for an archive/zip error.
func (z *zipOut) zerr(t *Thread, err error) *Object {
	if z.jw.exc != nil {
		exc := z.jw.exc
		z.jw.exc = nil
		return exc
	}
	if err == nil {
		return nil
	}
	return t.zipErr(err.Error())
}

func (z *zipOut) flush(t *Thread) *Object {
	z.jw.t = t
	return z.zerr(t, z.w.Flush())
}

// dosToMillis converts an MS-DOS date and time, in the local zone, to
// milliseconds since the epoch, as ZipUtils.dosToJavaTime does.
func dosToMillis(d, tm uint32) int64 {
	return time.Date(int(d>>9&0x7F)+1980, time.Month(d>>5&0xF), int(d&0x1F), int(tm>>11&0x1F), int(tm>>5&0x3F), int(tm&0x1F)*2, 0, time.Local).UnixMilli()
}

// zipExtra applies an extra field's extended timestamp and ZIP64 sizes
// to an entry, as ZipEntry.setExtra0 does.
func (t *Thread) zipExtra(ze *zipEntry, x []byte, local bool) {
	for len(x) >= 4 {
		id, sz := le16(x), int(le16(x[2:]))
		if 4+sz > len(x) {
			break
		}
		d := x[4 : 4+sz]
		switch id {
		case 0x5455:
			if len(d) >= 5 && d[0]&1 != 0 {
				ze.mtime = t.newFileTime(int64(int32(le32(d[1:]))), "SECONDS")
			}
		case 0x0001:
			if local && len(d) >= 16 && (ze.size == 0xFFFFFFFF || ze.csize == 0xFFFFFFFF) {
				ze.size, ze.csize = int64(le64(d)), int64(le64(d[8:]))
			}
		}
		x = x[4+sz:]
	}
}

func (t *Thread) newZipEntryObj(class string, ze *zipEntry) (*Object, *Object) {
	o, exc := t.allocInit(class)
	if exc != nil {
		return nil, exc
	}
	o.native = ze
	return o, nil
}

func isZipEOF(exc *Object) bool { return exc.class.Name == "java/io/EOFException" }

// zipNext is ZipInputStream.getNextEntry.
func (t *Thread) zipNext(o *Object, s *zinStream) (*Object, *Object) {
	z := s.zip
	if z.cur != nil {
		if _, exc := t.vcall(o, "closeEntry", "()V"); exc != nil {
			return nil, exc
		}
	}
	z.crc.Reset()
	s.inf.reset()
	s.eof = false
	if exc := s.src.need(t, 30); exc != nil {
		if isZipEOF(exc) {
			return nil, nil
		}
		return nil, exc
	}
	h := s.src.take(30)
	if le32(h) != 0x04034b50 {
		return nil, nil
	}
	flag, method := le16(h[6:]), le16(h[8:])
	nlen, elen := int(le16(h[26:])), int(le16(h[28:]))
	if exc := s.src.need(t, nlen); exc != nil {
		return nil, exc
	}
	nb := s.src.take(nlen)
	cs := z.charset
	if flag&0x800 != 0 {
		cs = "UTF-8"
	}
	name := t.newString(decodeIn(nb, cs))
	e, exc := t.vcall(o, "createZipEntry", "(Ljava/lang/String;)Ljava/util/zip/ZipEntry;", name)
	if exc != nil {
		return nil, exc
	}
	if flag&1 != 0 {
		return nil, t.zipErr("encrypted ZIP entry not supported")
	}
	ze := e.R.native.(*zipEntry)
	ze.method, ze.flag = int32(method), int32(flag)
	ze.time = dosToMillis(le32(h[10:])>>16, le32(h[10:])&0xFFFF)
	ze.mtime = t.newFileTime(ze.time, "MILLISECONDS")
	if flag&8 != 0 {
		if method != 8 {
			return nil, t.zipErr("only DEFLATED entries can have EXT descriptor")
		}
	} else {
		ze.crc, ze.csize, ze.size = int64(le32(h[14:])), int64(le32(h[18:])), int64(le32(h[22:]))
	}
	if elen > 0 {
		if exc := s.src.need(t, elen); exc != nil {
			return nil, exc
		}
		x := s.src.take(elen)
		ze.extra = t.newByteArray(int8sOf(x)).R
		t.zipExtra(ze, x, true)
	}
	z.cur, z.ze, z.entryEOF = e.R, ze, false
	if method == 0 {
		z.remaining = ze.size
	}
	return e.R, nil
}

// zipRead is ZipInputStream.read(byte[], int, int) after its checks.
func (t *Thread) zipRead(s *zinStream, b []int8) (int, *Object) {
	z := s.zip
	if z.cur == nil {
		return -1, nil
	}
	if len(b) == 0 {
		return 0, nil
	}
	ze := z.ze
	crcErr := func(got uint32) *Object {
		return t.zipErr("invalid entry CRC (expected 0x" + hex32(ze.crc) + " but got 0x" + hex32(int64(got)) + ")")
	}
	if ze.method == 8 {
		n, exc := t.readInflated(s, b)
		if exc != nil {
			return 0, exc
		}
		if n >= 0 {
			z.crc.Write(bytesOf8(b[:n]))
			return n, nil
		}
		// The entry's end: its data descriptor, and the checks.
		s.src.unread(s.inf.in)
		s.inf.in = nil
		if ze.flag&8 != 0 {
			zip64 := s.inf.written > 0xFFFFFFFF || s.inf.read > 0xFFFFFFFF
			w := 4
			if zip64 {
				w = 8
			}
			if exc := s.src.need(t, 4); exc != nil {
				return 0, exc
			}
			sig := le32(s.src.buf)
			if sig == 0x08074b50 {
				s.src.take(4)
			}
			if exc := s.src.need(t, 4+2*w); exc != nil {
				return 0, exc
			}
			d := s.src.take(4 + 2*w)
			ze.crc = int64(le32(d))
			if zip64 {
				ze.csize, ze.size = int64(le64(d[4:])), int64(le64(d[12:]))
			} else {
				ze.csize, ze.size = int64(le32(d[4:])), int64(le32(d[8:]))
			}
		}
		switch {
		case ze.size != s.inf.written:
			return 0, t.zipErr("invalid entry size (expected " + itoa(ze.size) + " but got " + itoa(s.inf.written) + " bytes)")
		case ze.csize != s.inf.read:
			return 0, t.zipErr("invalid entry compressed size (expected " + itoa(ze.csize) + " but got " + itoa(s.inf.read) + " bytes)")
		case ze.crc != int64(z.crc.Sum32()):
			return 0, crcErr(z.crc.Sum32())
		}
		z.entryEOF, z.cur = true, nil
		return -1, nil
	}
	if z.remaining <= 0 {
		z.entryEOF, z.cur = true, nil
		return -1, nil
	}
	if len(s.src.buf) == 0 {
		k, exc := s.src.fill(t)
		if exc != nil {
			return 0, exc
		}
		if k < 0 {
			return 0, t.zipErr("unexpected EOF")
		}
	}
	n := int(min(int64(len(b)), z.remaining, int64(len(s.src.buf))))
	for i, x := range s.src.take(n) {
		b[i] = int8(x)
	}
	z.remaining -= int64(n)
	z.crc.Write(bytesOf8(b[:n]))
	if z.remaining == 0 && int64(z.crc.Sum32()) != ze.crc {
		return 0, crcErr(z.crc.Sum32())
	}
	return n, nil
}

// zfile is a ZipFile's payload.
type zfile struct {
	r       *zip.ReadCloser
	name    string
	charset string
	closed  bool
	jar     bool
	man     *Object
	manDone bool
}

// zfin is the payload of a ZipFile's entry stream.
type zfin struct {
	rc     io.ReadCloser
	left   int64
	closed bool
}

// hasJarMagic reports whether an extra field has JarOutputStream's
// 0xCAFE header.
func hasJarMagic(x []byte) bool {
	for len(x) >= 4 {
		if le16(x) == 0xCAFE {
			return true
		}
		x = x[min(len(x), 4+int(le16(x[2:]))):]
	}
	return false
}

// manifest is a Manifest's payload.
type manifest struct{ main, entries *Object }

// manLines reads a manifest's lines as Manifest.FastInputStream.readLine
// does: up to 512 bytes, ending in LF, CRLF or CR; a last line without
// one is dropped.
type manLines struct {
	b    []byte
	line int
}

func (m *manLines) next() ([]byte, bool) {
	if len(m.b) == 0 {
		return nil, false
	}
	n := min(len(m.b), 512)
	i := 0
	for i < n && m.b[i] != '\n' && m.b[i] != '\r' {
		i++
	}
	if i == n {
		if n < 512 {
			m.b = nil
			return nil, false
		}
		l := m.b[:n]
		m.b = m.b[n:]
		return l, true
	}
	if m.b[i] == '\r' && i+1 < len(m.b) && i+1 < 512 && m.b[i+1] == '\n' {
		i++
	}
	l := m.b[:i+1]
	m.b = m.b[i+1:]
	return l, true
}

func (m *manLines) peek() int {
	if len(m.b) == 0 {
		return -1
	}
	return int(m.b[0])
}

func (t *Thread) manErr(msg string, line int) *Object {
	return t.throwNew("java/io/IOException", msg+" (line "+itoa(line)+")")
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		zp    = "java/util/zip/"
		jp    = "java/util/jar/"
		is    = "Ljava/io/InputStream;"
		os_   = "Ljava/io/OutputStream;"
		csD   = "Ljava/nio/charset/Charset;"
		zeD   = "Ljava/util/zip/ZipEntry;"
		strD  = "Ljava/lang/String;"
		objD  = "Ljava/lang/Object;"
		mapD  = "Ljava/util/Map;"
		nameC = jp + "Attributes$Name"
	)
	zin := func(o *Object) *zinStream { s, _ := o.native.(*zinStream); return s }
	open := func(t *Thread, o *Object) (*zinStream, *Object) {
		s := zin(o)
		if s == nil || s.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return s, nil
	}
	inflaterIn := func(desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return natives["java/util/zip/InflaterInputStream."+desc](t, a)
		})
	}
	inputStream := func(desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return natives["java/io/InputStream."+desc](t, a) })
	}

	// ZipInputStream.
	newZipIn := func(t *Thread, o, in *Object, cs string) (*zinStream, *Object) {
		if in == nil {
			return nil, t.npe("in is null")
		}
		infObj, exc := t.construct(zp+"Inflater", "(Z)V", Bool(true))
		if exc != nil {
			return nil, exc
		}
		s := &zinStream{inf: infObj.native.(*inflater), ownInf: true, src: jsrc{in: in, size: 512}, zip: &zipIn{crc: crc32.NewIEEE(), charset: cs}}
		o.native = s
		setField(o, "in", Ref(in))
		setField(o, "inf", Ref(infObj))
		setField(o, "buf", Ref(t.vm.newPrimArray('B', 512)))
		return s, nil
	}
	zipInWith := func(t *Thread, a []Value, withCS bool) (*zinStream, *Object) {
		cs := "UTF-8"
		if withCS {
			if a[2].R == nil {
				return nil, t.npe("charset is null")
			}
			var exc *Object
			if cs, exc = t.charsetOf(a[2].R); exc != nil {
				return nil, exc
			}
		}
		return newZipIn(t, a[0].R, a[1].R, cs)
	}
	zipReadN := nat(func(t *Thread, a []Value) (Value, *Object) {
		s, exc := open(t, a[0].R)
		if exc != nil {
			return void, exc
		}
		b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
		if exc != nil {
			return void, exc
		}
		n, exc := t.zipRead(s, b)
		return Int(int32(n)), exc
	})
	reg(zp+"ZipInputStream",
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := zipInWith(t, a, false)
			return void, exc
		}),
		"<init>("+is+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := zipInWith(t, a, true)
			return void, exc
		}),
		"getNextEntry()"+zeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			e, exc := t.zipNext(a[0].R, s)
			return Ref(e), exc
		}),
		"closeEntry()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			arr := t.vm.newPrimArray('B', 512)
			for {
				v, exc := t.vcall(a[0].R, "read", "([BII)I", Ref(arr), Int(0), Int(512))
				if exc != nil {
					return void, exc
				}
				if v.I() < 0 {
					break
				}
			}
			s.zip.entryEOF = true
			return void, nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if s.zip.entryEOF || (s.zip.cur != nil && s.zip.ze.size == 0) {
				return Int(0), nil
			}
			return Int(1), nil
		}),
		"read()I", inflaterIn("read()I"),
		"readAllBytes()[B", inputStream("readAllBytes()[B"),
		"readNBytes(I)[B", inputStream("readNBytes(I)[B"),
		"readNBytes([BII)I", inputStream("readNBytes([BII)I"),
		"skipNBytes(J)V", inputStream("skipNBytes(J)V"),
		"transferTo("+os_+")J", inputStream("transferTo("+os_+")J"),
		"read([BII)I", zipReadN,
		"skip(J)J", inflaterIn("skip(J)J"),
		"close()V", inflaterIn("close()V"),
		"createZipEntry("+strD+")"+zeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.construct(zp+"ZipEntry", "("+strD+")V", a[1])
			return Ref(o), exc
		}),
	)

	// JarInputStream.
	eqFold := func(o *Object, s string) bool { return o != nil && strings.EqualFold(GoString(o), s) }
	entryName := func(e *Object) *Object { return e.native.(*zipEntry).name }
	initJarIn := func(t *Thread, a []Value) (Value, *Object) {
		s, exc := newZipIn(t, a[0].R, a[1].R, "UTF-8")
		if exc != nil {
			return void, exc
		}
		e, exc := t.zipNext(a[0].R, s)
		if exc != nil {
			return void, exc
		}
		if e != nil && eqFold(entryName(e), "META-INF/") {
			if e, exc = t.zipNext(a[0].R, s); exc != nil {
				return void, exc
			}
		}
		if e != nil && eqFold(entryName(e), "META-INF/MANIFEST.MF") {
			man, exc := t.construct(jp+"Manifest", "()V")
			if exc != nil {
				return void, exc
			}
			b, exc := t.vcall(a[0].R, "readAllBytes", "()[B")
			if exc != nil {
				return void, exc
			}
			bais, exc := t.construct("java/io/ByteArrayInputStream", "([B)V", b)
			if exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(man, "read", "("+is+")V", Ref(bais)); exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(a[0].R, "closeEntry", "()V"); exc != nil {
				return void, exc
			}
			s.zip.man = man
			if e, exc = t.zipNext(a[0].R, s); exc != nil {
				return void, exc
			}
		}
		s.zip.first = e
		return void, nil
	}
	reg(jp+"JarInputStream",
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initJarIn(t, a) }),
		"<init>("+is+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initJarIn(t, a) }),
		"getManifest()Ljava/util/jar/Manifest;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(zin(a[0].R).zip.man), nil
		}),
		"getNextEntry()"+zeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if e := s.zip.first; e != nil {
				s.zip.first = nil
				return Ref(e), nil
			}
			e, exc := t.zipNext(a[0].R, s)
			return Ref(e), exc
		}),
		"getNextJarEntry()Ljava/util/jar/JarEntry;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "getNextEntry", "()"+zeD)
		}),
		"read([BII)I", zipReadN,
		"createZipEntry("+strD+")"+zeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.construct(jp+"JarEntry", "("+strD+")V", a[1])
			if exc != nil {
				return void, exc
			}
			if man := zin(a[0].R).zip.man; man != nil {
				v, exc := t.vcall(man, "getAttributes", "("+strD+")Ljava/util/jar/Attributes;", a[1])
				if exc != nil {
					return void, exc
				}
				o.native.(*zipEntry).attrs = v.R
			}
			return Ref(o), nil
		}),
	)

	// ZipOutputStream.
	zout := func(o *Object) *zoutStream { s, _ := o.native.(*zoutStream); return s }
	outOf := func(o *Object) *Object {
		if f := o.class.field("out", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	openOut := func(t *Thread, o *Object) (*zoutStream, *Object) {
		s := zout(o)
		if s == nil || s.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		s.zip.jw.t = t
		return s, nil
	}
	initZipOut := func(t *Thread, o, out *Object) (*zoutStream, *Object) {
		if out == nil {
			return nil, t.npe("")
		}
		defObj, exc := t.construct(zp+"Deflater", "(IZ)V", Int(-1), Bool(true))
		if exc != nil {
			return nil, exc
		}
		jw := &jwriter{t: t, out: out}
		s := &zoutStream{def: defObj.native.(*deflater), own: true, size: 512, zip: &zipOut{w: zip.NewWriter(jw), jw: jw, defMeth: 8, level: -1, crc: crc32.NewIEEE(), names: map[string]bool{}}}
		o.native = s
		setField(o, "out", Ref(out))
		setField(o, "def", Ref(defObj))
		setField(o, "buf", Ref(t.vm.newPrimArray('B', 512)))
		return s, nil
	}
	putNext := func(t *Thread, o, e *Object) *Object {
		s, exc := openOut(t, o)
		if exc != nil {
			return exc
		}
		z := s.zip
		if e == nil {
			return t.npe("")
		}
		if z.cur != nil {
			if _, exc := t.vcall(o, "closeEntry", "()V"); exc != nil {
				return exc
			}
		}
		ze := e.native.(*zipEntry)
		method := ze.method
		if method == -1 {
			method = z.defMeth
		}
		if ze.mtime == nil && ze.time == -1 {
			ze.time = time.Now().UnixMilli()
			ze.mtime = t.newFileTime(ze.time, "MILLISECONDS")
		}
		ms := ze.time
		if f, ok := ze.mtime.native.(*fileTime); ok {
			ms = convertUnit(f.v, f.unit, "MILLISECONDS")
		}
		name := GoString(ze.name)
		fh := &zip.FileHeader{Name: name, Method: uint16(method), Modified: time.UnixMilli(ms)}
		if ze.comment != nil {
			fh.Comment = GoString(ze.comment)
		}
		if ze.extra != nil {
			fh.Extra = bytesOf8(ze.extra.native.([]int8))
		}
		if method == 0 {
			if ze.size == -1 {
				ze.size = ze.csize
			} else if ze.csize == -1 {
				ze.csize = ze.size
			}
			if ze.size == -1 || ze.crc == -1 {
				return t.zipErr("STORED entry missing size, compressed size, or crc-32")
			}
			if ze.size != ze.csize {
				return t.zipErr("STORED entry where compressed != uncompressed size")
			}
		}
		if z.names[name] {
			return t.zipErr("duplicate entry: " + name)
		}
		var err error
		if method == 0 {
			fh.CRC32, fh.CompressedSize64, fh.UncompressedSize64 = uint32(ze.crc), uint64(ze.size), uint64(ze.size)
			fh.SetModTime(fh.Modified)
			z.cur, err = z.w.CreateRaw(fh)
		} else {
			// archive/zip writes a directory ("x/") STORED where the
			// JDK writes it DEFLATED, and no bytes can follow it.
			level := z.level
			z.w.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) { return flate.NewWriter(out, level) })
			z.cur, err = z.w.CreateHeader(fh)
		}
		if exc := z.zerr(t, err); exc != nil {
			z.cur = nil
			return exc
		}
		z.names[name] = true
		z.ze, z.method, z.n = ze, method, 0
		z.crc.Reset()
		return nil
	}
	closeEntry := func(t *Thread, o *Object) *Object {
		s, exc := openOut(t, o)
		if exc != nil {
			return exc
		}
		z := s.zip
		if z.cur == nil {
			return nil
		}
		ze, crc := z.ze, int64(z.crc.Sum32())
		z.cur = nil
		if z.method == 0 || ze.size != -1 {
			if ze.size != z.n {
				return t.zipErr("invalid entry size (expected " + itoa(ze.size) + " but got " + itoa(z.n) + " bytes)")
			}
			if ze.crc != -1 && ze.crc != crc {
				return t.zipErr("invalid entry crc-32 (expected 0x" + hex32(ze.crc) + " but got 0x" + hex32(crc) + ")")
			}
		}
		ze.size, ze.crc = z.n, crc
		return z.flush(t)
	}
	finishZip := func(t *Thread, o *Object) *Object {
		s, exc := openOut(t, o)
		if exc != nil {
			return exc
		}
		if s.zip.finished {
			return nil
		}
		if s.zip.cur != nil {
			if _, exc := t.vcall(o, "closeEntry", "()V"); exc != nil {
				return exc
			}
		}
		s.zip.finished = true
		return s.zip.zerr(t, s.zip.w.Close())
	}
	reg(zp+"ZipOutputStream",
		"<init>("+os_+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := initZipOut(t, a[0].R, a[1].R)
			return void, exc
		}),
		"<init>("+os_+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("charset is null")
			}
			_, exc := initZipOut(t, a[0].R, a[1].R)
			return void, exc
		}),
		"setComment("+strD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if a[1].R == nil {
				return void, nil
			}
			c := GoString(a[1].R)
			if len(c) > 0xFFFF {
				return void, t.throwNew("java/lang/IllegalArgumentException", "ZIP file comment too long.")
			}
			s.zip.w.SetComment(c)
			return void, nil
		}),
		"setMethod(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if m := a[1].I(); m != 0 && m != 8 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "invalid compression method")
			}
			zout(a[0].R).zip.defMeth = a[1].I()
			return void, nil
		}),
		"setLevel(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := a[1].I(); l != -1 && (l < 0 || l > 9) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "invalid compression level")
			}
			zout(a[0].R).zip.level = int(a[1].I())
			return void, nil
		}),
		"putNextEntry("+zeD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, putNext(t, a[0].R, a[1].R) }),
		"closeEntry()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, closeEntry(t, a[0].R) }),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := openOut(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(b) == 0 {
				return void, nil
			}
			z := s.zip
			if z.cur == nil {
				return void, t.zipErr("no current ZIP entry")
			}
			if z.method == 0 && z.n+int64(len(b)) > z.ze.size {
				return void, t.zipErr("attempt to write past end of STORED entry")
			}
			bs := bytesOf8(b)
			_, err := z.cur.Write(bs)
			if exc := z.zerr(t, err); exc != nil {
				return void, exc
			}
			z.crc.Write(bs)
			z.n += int64(len(bs))
			return void, nil
		}),
		"finish()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, finishZip(t, a[0].R) }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s == nil || s.closed {
				return void, nil
			}
			_, exc := t.vcall(a[0].R, "finish", "()V")
			s.closed = true
			_, exc2 := t.vcall(outOf(a[0].R), "close", "()V")
			if exc == nil {
				exc = exc2
			}
			return void, exc
		}),
	)

	// JarOutputStream.
	reg(jp+"JarOutputStream",
		"<init>("+os_+"Ljava/util/jar/Manifest;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := initZipOut(t, a[0].R, a[1].R)
			if exc != nil {
				return void, exc
			}
			s.zip.first = true
			if a[2].R == nil {
				return void, t.npe("man")
			}
			e, exc := t.construct(zp+"ZipEntry", "("+strD+")V", t.str("META-INF/MANIFEST.MF"))
			if exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(a[0].R, "putNextEntry", "("+zeD+")V", Ref(e)); exc != nil {
				return void, exc
			}
			if _, exc := t.vcall(a[2].R, "write", "("+os_+")V", a[0]); exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[0].R, "closeEntry", "()V")
			return void, exc
		}),
		"<init>("+os_+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := initZipOut(t, a[0].R, a[1].R)
			if s != nil {
				s.zip.first = true
			}
			return void, exc
		}),
		"putNextEntry("+zeD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := zout(a[0].R)
			if s != nil && s.zip.first && a[1].R != nil {
				ze := a[1].R.native.(*zipEntry)
				var x []byte
				if ze.extra != nil {
					x = bytesOf8(ze.extra.native.([]int8))
				}
				if !hasJarMagic(x) {
					ze.extra = t.newByteArray(int8sOf(append([]byte{0xFE, 0xCA, 0, 0}, x...))).R
				}
				s.zip.first = false
			}
			return void, putNext(t, a[0].R, a[1].R)
		}),
	)

	// ZipFile and JarFile.
	zf := func(o *Object) *zfile { f, _ := o.native.(*zfile); return f }
	openZF := func(t *Thread, o *Object) (*zfile, *Object) {
		f := zf(o)
		if f == nil || f.closed {
			return nil, t.throwNew("java/lang/IllegalStateException", "zip file closed")
		}
		return f, nil
	}
	openZip := func(t *Thread, o *Object, path Value, isFile bool, mode int32, cs *Object, jar bool) (Value, *Object) {
		if path.R == nil {
			return void, t.npe("")
		}
		p := GoString(path.R)
		if isFile {
			p = filePathOf(path.R)
		}
		p = normalizePath(p)
		if mode != 1 && mode != 5 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal mode: 0x"+hex32(int64(mode)))
		}
		csName := "UTF-8"
		if cs != nil {
			var exc *Object
			if csName, exc = t.charsetOf(cs); exc != nil {
				return void, exc
			}
		}
		if _, err := os.Stat(p); err != nil {
			return void, t.nioErr(p, "", err)
		}
		r, err := zip.OpenReader(p)
		if err != nil {
			if errors.Is(err, zip.ErrFormat) {
				return void, t.zipErr("zip END header not found")
			}
			return void, t.zipErr(err.Error())
		}
		if mode&4 != 0 {
			os.Remove(p)
		}
		o.native = &zfile{r: r, name: p, charset: csName, jar: jar}
		return void, nil
	}
	nameOf := func(t *Thread, f *zfile, h *zip.File) *Object {
		cs := f.charset
		if h.Flags&0x800 != 0 {
			cs = "UTF-8"
		}
		return t.newString(decodeIn([]byte(h.Name), cs)).R
	}
	entryOf := func(t *Thread, o *Object, f *zfile, h *zip.File) (*Object, *Object) {
		ze := &zipEntry{name: nameOf(t, f, h), size: int64(h.UncompressedSize64), csize: int64(h.CompressedSize64), crc: int64(h.CRC32), method: int32(h.Method), flag: int32(h.Flags)}
		ze.time = dosToMillis(uint32(h.ModifiedDate), uint32(h.ModifiedTime))
		ze.mtime = t.newFileTime(ze.time, "MILLISECONDS")
		if h.Comment != "" {
			ze.comment = t.vm.NewString(h.Comment)
		}
		if len(h.Extra) > 0 {
			ze.extra = t.newByteArray(int8sOf(h.Extra)).R
			t.zipExtra(ze, h.Extra, false)
		}
		class := zp + "ZipEntry"
		if f.jar {
			class = jp + "JarEntry"
			ze.jar = o
		}
		return t.newZipEntryObj(class, ze)
	}
	find := func(t *Thread, f *zfile, name string) *zip.File {
		for _, h := range f.r.File {
			if GoString(nameOf(t, f, h)) == name {
				return h
			}
		}
		return nil
	}
	getEntry := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("name")
		}
		f, exc := openZF(t, a[0].R)
		if exc != nil {
			return void, exc
		}
		name := GoString(a[1].R)
		h := find(t, f, name)
		if h == nil && !strings.HasSuffix(name, "/") {
			h = find(t, f, name+"/")
		}
		if h == nil {
			return Value{}, nil
		}
		e, exc := entryOf(t, a[0].R, f, h)
		return Ref(e), exc
	})
	allEntries := func(t *Thread, o *Object) ([]*Object, *Object) {
		f, exc := openZF(t, o)
		if exc != nil {
			return nil, exc
		}
		es := make([]*Object, 0, len(f.r.File))
		for _, h := range f.r.File {
			e, exc := entryOf(t, o, f, h)
			if exc != nil {
				return nil, exc
			}
			es = append(es, e)
		}
		return es, nil
	}
	entries := nat(func(t *Thread, a []Value) (Value, *Object) {
		es, exc := allEntries(t, a[0].R)
		if exc != nil {
			return void, exc
		}
		return Ref(t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: es})), nil
	})
	stream := nat(func(t *Thread, a []Value) (Value, *Object) {
		es, exc := allEntries(t, a[0].R)
		if exc != nil {
			return void, exc
		}
		return t.streamOfObjects(es)
	})
	getInputStream := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("entry")
		}
		f, exc := openZF(t, a[0].R)
		if exc != nil {
			return void, exc
		}
		h := find(t, f, GoString(a[1].R.native.(*zipEntry).name))
		if h == nil {
			return Value{}, nil
		}
		rc, err := h.Open()
		if err != nil {
			return void, t.zipErr(err.Error())
		}
		class := zp + "ZipFile$ZipFileInputStream"
		if h.Method == zip.Deflate {
			class = zp + "ZipFile$ZipFileInflaterInputStream"
		}
		return Ref(t.vm.newGo(class, &zfin{rc: rc, left: int64(h.UncompressedSize64)})), nil
	})
	zipFileCtors := func(jar bool) []any {
		const fileD = "Ljava/io/File;"
		return []any{
			"<init>(" + strD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return openZip(t, a[0].R, a[1], false, 1, nil, jar) }),
			"<init>(" + fileD + "I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return openZip(t, a[0].R, a[1], true, a[2].I(), nil, jar) }),
			"<init>(" + fileD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return openZip(t, a[0].R, a[1], true, 1, nil, jar) }),
		}
	}
	reg(zp+"ZipFile", zipFileCtors(false)...)
	reg(zp+"ZipFile",
		"<init>(Ljava/io/File;I"+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[3].R == nil {
				return void, t.npe("charset")
			}
			return openZip(t, a[0].R, a[1], true, a[2].I(), a[3].R, false)
		}),
		"<init>("+strD+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("charset")
			}
			return openZip(t, a[0].R, a[1], false, 1, a[2].R, false)
		}),
		"<init>(Ljava/io/File;"+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("charset")
			}
			return openZip(t, a[0].R, a[1], true, 1, a[2].R, false)
		}),
		"getComment()"+strD, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := openZF(t, a[0].R)
			if exc != nil || f.r.Comment == "" {
				return Value{}, exc
			}
			return t.str(f.r.Comment), nil
		}),
		"getEntry("+strD+")"+zeD, getEntry,
		"getInputStream("+zeD+")"+is, getInputStream,
		"getName()"+strD, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zf(a[0].R).name), nil }),
		"entries()Ljava/util/Enumeration;", entries,
		"stream()Ljava/util/stream/Stream;", stream,
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := openZF(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return Int(int32(len(f.r.File))), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if f := zf(a[0].R); f != nil && !f.closed {
				f.closed = true
				f.r.Close()
			}
			return void, nil
		}),
	)
	zfinOf := func(t *Thread, o *Object) (*zfin, *Object) {
		z := o.native.(*zfin)
		if z.closed {
			return nil, t.throwNew("java/io/IOException", "Stream closed")
		}
		return z, nil
	}
	zfinRead := func(t *Thread, z *zfin, b []byte) (int, *Object) {
		n, err := io.ReadFull(z.rc, b)
		z.left -= int64(n)
		if n == 0 && (err == io.EOF || err == io.ErrUnexpectedEOF) {
			return -1, nil
		}
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			if errors.Is(err, zip.ErrChecksum) {
				return 0, t.zipErr("invalid entry CRC")
			}
			return 0, t.throwNew("java/io/IOException", err.Error())
		}
		return n, nil
	}
	zfinMethods := []any{
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := zfinOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			var b [1]byte
			n, exc := zfinRead(t, z, b[:])
			if exc != nil || n <= 0 {
				return Int(-1), exc
			}
			return Int(int32(b[0])), nil
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := zfinOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil || len(b) == 0 {
				return Int(0), exc
			}
			buf := make([]byte, min(len(b), int(max(z.left, 1))))
			n, exc := zfinRead(t, z, buf)
			if exc != nil {
				return void, exc
			}
			for i := 0; i < n; i++ {
				b[i] = int8(buf[i])
			}
			return Int(int32(n)), nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := a[0].R.native.(*zfin)
			if z.closed {
				return Int(0), nil
			}
			return Int(int32(min(z.left, 1<<31-1))), nil
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := zfinOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			n, err := io.CopyN(io.Discard, z.rc, max(a[1].J(), 0))
			z.left -= n
			if err != nil && err != io.EOF {
				return void, t.throwNew("java/io/IOException", err.Error())
			}
			return Long(n), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := a[0].R.native.(*zfin)
			if !z.closed {
				z.closed = true
				z.rc.Close()
			}
			return void, nil
		}),
	}
	defGoClass(zp+"ZipFile$ZipFileInputStream", "java/io/InputStream", nil, zfinMethods...)
	defGoClass(zp+"ZipFile$ZipFileInflaterInputStream", "java/io/InputStream", nil, zfinMethods...)

	// jarManifest returns a JarFile's Manifest, or nil.
	jarManifest := func(t *Thread, o *Object) (*Object, *Object) {
		f, exc := openZF(t, o)
		if exc != nil {
			return nil, exc
		}
		if f.manDone {
			return f.man, nil
		}
		var h *zip.File
		for _, x := range f.r.File {
			if strings.EqualFold(x.Name, "META-INF/MANIFEST.MF") {
				h = x
				break
			}
		}
		if h != nil {
			rc, err := h.Open()
			if err != nil {
				return nil, t.zipErr(err.Error())
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, t.throwNew("java/io/IOException", err.Error())
			}
			man, exc := t.construct(jp+"Manifest", "()V")
			if exc != nil {
				return nil, exc
			}
			bais, exc := t.construct("java/io/ByteArrayInputStream", "([B)V", t.newByteArray(int8sOf(b)))
			if exc != nil {
				return nil, exc
			}
			if _, exc := t.vcall(man, "read", "("+is+")V", Ref(bais)); exc != nil {
				return nil, exc
			}
			f.man = man
		}
		f.manDone = true
		return f.man, nil
	}
	reg(jp+"JarFile", zipFileCtors(true)...)
	reg(jp+"JarFile",
		"<init>("+strD+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return openZip(t, a[0].R, a[1], false, 1, nil, true) }),
		"<init>(Ljava/io/File;Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return openZip(t, a[0].R, a[1], true, 1, nil, true) }),
		"<init>(Ljava/io/File;ZI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return openZip(t, a[0].R, a[1], true, a[3].I(), nil, true)
		}),
		"isMultiRelease()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			man, exc := jarManifest(t, a[0].R)
			if exc != nil || man == nil {
				return Bool(false), exc
			}
			v, exc := t.vcall(man.native.(*manifest).main, "getValue", "("+strD+")"+strD, t.str("Multi-Release"))
			if exc != nil {
				return void, exc
			}
			return Bool(eqFold(v.R, "true")), nil
		}),
		"getManifest()Ljava/util/jar/Manifest;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := jarManifest(t, a[0].R)
			return Ref(m), exc
		}),
		"getJarEntry("+strD+")Ljava/util/jar/JarEntry;", getEntry,
		"getEntry("+strD+")"+zeD, getEntry,
		"entries()Ljava/util/Enumeration;", entries,
		"stream()Ljava/util/stream/Stream;", stream,
		"versionedStream()Ljava/util/stream/Stream;", stream,
		"getInputStream("+zeD+")"+is, getInputStream,
	)

	// JarEntry.
	initJE := func(t *Thread, a []Value, withAttrs bool) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("entry")
		}
		ze := *a[1].R.native.(*zipEntry)
		if !withAttrs {
			ze.attrs, ze.jar = nil, nil
		}
		a[0].R.native = &ze
		return void, nil
	}
	reg(jp+"JarEntry",
		"<init>("+strD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return natives[zp+"ZipEntry.<init>("+strD+")V"](t, a)
		}),
		"<init>("+zeD+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return initJE(t, a, false) }),
		"<init>(Ljava/util/jar/JarEntry;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initJE(t, a, true) }),
		"getAttributes()Ljava/util/jar/Attributes;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ze := a[0].R.native.(*zipEntry)
			if ze.attrs != nil || ze.jar == nil {
				return Ref(ze.attrs), nil
			}
			man, exc := jarManifest(t, ze.jar)
			if exc != nil || man == nil {
				return Value{}, exc
			}
			return t.vcall(man, "getAttributes", "("+strD+")Ljava/util/jar/Attributes;", Ref(ze.name))
		}),
		"getRealName()"+strD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(a[0].R.native.(*zipEntry).name), nil }),
	)

	// Attributes.Name.
	newName := func(t *Thread, s string) (*Object, *Object) {
		ok := len(s) > 0 && len(s) <= 70
		for i := 0; ok && i < len(s); i++ {
			c := s[i]
			ok = c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
		}
		if !ok {
			return nil, t.throwNew("java/lang/IllegalArgumentException", s)
		}
		o, exc := t.allocInit(nameC)
		if exc != nil {
			return nil, exc
		}
		o.native = s
		return o, nil
	}
	nameStr := func(o *Object) (string, bool) { s, ok := o.native.(string); return s, ok }
	reg(nameC,
		"<init>("+strD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("name")
			}
			n, exc := newName(t, GoString(a[1].R))
			if exc != nil {
				return void, exc
			}
			a[0].R.native = n.native
			return void, nil
		}),
		"equals("+objD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(nameC) {
				return Bool(false), nil
			}
			x, _ := nameStr(a[0].R)
			y, _ := nameStr(a[1].R)
			return Bool(strings.EqualFold(x, y)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _ := nameStr(a[0].R)
			h := int32(0)
			for i := 0; i < len(s); i++ {
				c := s[i]
				if c >= 'a' && c <= 'z' {
					c -= 0x20
				}
				h = h*31 + int32(c)
			}
			return Int(h), nil
		}),
		"toString()"+strD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _ := nameStr(a[0].R)
			return t.str(s), nil
		}),
	)
	clinits[nameC] = func(t *Thread, c *Class) *Object {
		for f, n := range map[string]string{
			"MANIFEST_VERSION": "Manifest-Version", "SIGNATURE_VERSION": "Signature-Version", "CONTENT_TYPE": "Content-Type",
			"CLASS_PATH": "Class-Path", "MAIN_CLASS": "Main-Class", "SEALED": "Sealed", "EXTENSION_LIST": "Extension-List",
			"EXTENSION_NAME": "Extension-Name", "EXTENSION_INSTALLATION": "Extension-Installation",
			"IMPLEMENTATION_TITLE": "Implementation-Title", "IMPLEMENTATION_VERSION": "Implementation-Version",
			"IMPLEMENTATION_VENDOR": "Implementation-Vendor", "IMPLEMENTATION_VENDOR_ID": "Implementation-Vendor-Id",
			"IMPLEMENTATION_URL": "Implementation-URL", "SPECIFICATION_TITLE": "Specification-Title",
			"SPECIFICATION_VERSION": "Specification-Version", "SPECIFICATION_VENDOR": "Specification-Vendor",
			"MULTI_RELEASE": "Multi-Release",
		} {
			o := t.vm.alloc(c)
			o.native = n
			setStatic(c, f, Ref(o))
		}
		return nil
	}

	// Attributes, over a LinkedHashMap in its map field.
	amap := func(o *Object) *Object {
		if f := o.class.field("map", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	initAttrs := func(t *Thread, o *Object, desc string, args ...Value) (Value, *Object) {
		m, exc := t.construct("java/util/LinkedHashMap", desc, args...)
		if exc != nil {
			return void, exc
		}
		setField(o, "map", Ref(m))
		return void, nil
	}
	delegate := func(name, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return t.vcall(amap(a[0].R), name, desc, a[1:]...) })
	}
	castTo := func(t *Thread, v *Object, class string) *Object {
		if v == nil || v.class.isSubclassOfName(class) {
			return nil
		}
		return t.throwNew("java/lang/ClassCastException", castMessage(v.class, t.vm.mustLoad(class)))
	}
	attrPut := func(t *Thread, o, k, v *Object) (Value, *Object) {
		if exc := castTo(t, k, nameC); exc != nil {
			return void, exc
		}
		if exc := castTo(t, v, "java/lang/String"); exc != nil {
			return void, exc
		}
		return t.vcall(amap(o), "put", "("+objD+objD+")"+objD, Ref(k), Ref(v))
	}
	getValue := func(t *Thread, o, name *Object) (Value, *Object) {
		v, exc := t.vcall(amap(o), "get", "("+objD+")"+objD, Ref(name))
		if exc != nil {
			return void, exc
		}
		return v, castTo(t, v.R, "java/lang/String")
	}
	reg(jp+"Attributes",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return initAttrs(t, a[0].R, "(I)V", Int(11)) }),
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return initAttrs(t, a[0].R, "(I)V", a[1]) }),
		"<init>(Ljava/util/jar/Attributes;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return initAttrs(t, a[0].R, "("+mapD+")V", a[1])
		}),
		"get("+objD+")"+objD, delegate("get", "("+objD+")"+objD),
		"getValue("+strD+")"+strD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("name")
			}
			n, exc := newName(t, GoString(a[1].R))
			if exc != nil {
				return void, exc
			}
			return getValue(t, a[0].R, n)
		}),
		"getValue(Ljava/util/jar/Attributes$Name;)"+strD, nat(func(t *Thread, a []Value) (Value, *Object) { return getValue(t, a[0].R, a[1].R) }),
		"put("+objD+objD+")"+objD, nat(func(t *Thread, a []Value) (Value, *Object) { return attrPut(t, a[0].R, a[1].R, a[2].R) }),
		"putValue("+strD+strD+")"+strD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("name")
			}
			n, exc := newName(t, GoString(a[1].R))
			if exc != nil {
				return void, exc
			}
			return attrPut(t, a[0].R, n, a[2].R)
		}),
		"remove("+objD+")"+objD, delegate("remove", "("+objD+")"+objD),
		"containsValue("+objD+")Z", delegate("containsValue", "("+objD+")Z"),
		"containsKey("+objD+")Z", delegate("containsKey", "("+objD+")Z"),
		"putAll("+mapD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := castTo(t, a[1].R, jp+"Attributes"); exc != nil || a[1].R == nil {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return void, exc
			}
			es, exc := t.vcall(a[1].R, "entrySet", "()Ljava/util/Set;")
			if exc != nil {
				return void, exc
			}
			xs, exc := t.elems(es.R)
			if exc != nil {
				return void, exc
			}
			for _, e := range xs {
				k, exc := t.vcall(e, "getKey", "()"+objD)
				if exc != nil {
					return void, exc
				}
				v, exc := t.vcall(e, "getValue", "()"+objD)
				if exc != nil {
					return void, exc
				}
				if _, exc := t.vcall(a[0].R, "put", "("+objD+objD+")"+objD, k, v); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
		"clear()V", delegate("clear", "()V"),
		"size()I", delegate("size", "()I"),
		"isEmpty()Z", delegate("isEmpty", "()Z"),
		"keySet()Ljava/util/Set;", delegate("keySet", "()Ljava/util/Set;"),
		"values()Ljava/util/Collection;", delegate("values", "()Ljava/util/Collection;"),
		"entrySet()Ljava/util/Set;", delegate("entrySet", "()Ljava/util/Set;"),
		"equals("+objD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(jp+"Attributes") {
				return Bool(false), nil
			}
			eq, exc := t.equals(amap(a[0].R), amap(a[1].R))
			return Bool(eq), exc
		}),
		"hashCode()I", delegate("hashCode", "()I"),
		"clone()"+objD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.construct(jp+"Attributes", "(Ljava/util/jar/Attributes;)V", a[0])
			return Ref(o), exc
		}),
	)

	// Manifest.
	man := func(o *Object) *manifest { m, _ := o.native.(*manifest); return m }
	newMan := func(t *Thread, o *Object) (*manifest, *Object) {
		main, exc := t.construct(jp+"Attributes", "()V")
		if exc != nil {
			return nil, exc
		}
		es, exc := t.construct("java/util/HashMap", "()V")
		if exc != nil {
			return nil, exc
		}
		m := &manifest{main: main, entries: es}
		o.native = m
		return m, nil
	}
	// pairs returns a map's entries as Go strings: key.toString() and
	// value.toString().
	pairs := func(t *Thread, m *Object) ([][2]*Object, *Object) {
		es, exc := t.vcall(m, "entrySet", "()Ljava/util/Set;")
		if exc != nil {
			return nil, exc
		}
		xs, exc := t.elems(es.R)
		if exc != nil {
			return nil, exc
		}
		out := make([][2]*Object, len(xs))
		for i, e := range xs {
			k, exc := t.vcall(e, "getKey", "()"+objD)
			if exc != nil {
				return nil, exc
			}
			v, exc := t.vcall(e, "getValue", "()"+objD)
			if exc != nil {
				return nil, exc
			}
			out[i] = [2]*Object{k.R, v.R}
		}
		return out, nil
	}
	str := func(t *Thread, o *Object) (string, *Object) { return t.toString(o) }
	println72 := func(b *bytes.Buffer, line string) {
		if line != "" {
			lb := []byte(line)
			b.WriteByte(lb[0])
			pos := 1
			for len(lb)-pos > 71 {
				b.Write(lb[pos : pos+71])
				pos += 71
				b.WriteString("\r\n ")
			}
			b.Write(lb[pos:])
		}
		b.WriteString("\r\n")
	}
	writeAttrs := func(t *Thread, b *bytes.Buffer, attrs *Object, main bool) *Object {
		ps, exc := pairs(t, amap(attrs))
		if exc != nil {
			return exc
		}
		vername, version := "", ""
		if main {
			for _, n := range []string{"Manifest-Version", "Signature-Version"} {
				for _, p := range ps {
					if k, _ := nameStr(p[0]); strings.EqualFold(k, n) && p[1] != nil {
						vername, version = n, GoString(p[1])
						break
					}
				}
				if vername != "" {
					break
				}
			}
			if vername != "" {
				b.WriteString(vername + ": " + version + "\r\n")
			}
		}
		for _, p := range ps {
			k, exc := str(t, p[0])
			if exc != nil {
				return exc
			}
			if main && (vername == "" || strings.EqualFold(k, vername)) {
				continue
			}
			v, exc := str(t, p[1])
			if exc != nil {
				return exc
			}
			println72(b, k+": "+v)
		}
		b.WriteString("\r\n")
		return nil
	}
	// readAttrs is Attributes.read: it reads lines into attrs until a
	// blank one.
	readAttrs := func(t *Thread, ls *manLines, attrs *Object) *Object {
		var name string
		var last []byte
		for {
			l, ok := ls.next()
			if !ok {
				return nil
			}
			ls.line++
			n := len(l) - 1
			if c := l[n]; c != '\n' && c != '\r' {
				return t.manErr("line too long", ls.line)
			}
			if n > 0 && l[n-1] == '\r' {
				n--
			}
			if n == 0 {
				return nil
			}
			var value []byte
			if l[0] == ' ' {
				if name == "" {
					return t.manErr("misplaced continuation line", ls.line)
				}
				buf := append(append([]byte(nil), last...), l[1:n]...)
				if ls.peek() == ' ' {
					last = buf
					continue
				}
				value, last = buf, nil
			} else {
				i := 0
				for {
					if i >= n {
						return t.manErr("invalid header field", ls.line)
					}
					i++
					if l[i-1] == ':' {
						break
					}
				}
				if i >= n+1 || i >= len(l) || l[i] != ' ' {
					return t.manErr("invalid header field", ls.line)
				}
				i++
				name = string(l[:i-2])
				if ls.peek() == ' ' {
					last = append([]byte(nil), l[i:n]...)
					continue
				}
				value = l[i:n]
			}
			nm, exc := newName(t, name)
			if exc != nil {
				return t.manErr("invalid header field name: "+name, ls.line)
			}
			if _, exc := attrPut(t, attrs, nm, t.newString(decodeIn(value, "UTF-8")).R); exc != nil {
				return exc
			}
		}
	}
	readMan := func(t *Thread, m *manifest, data []byte) *Object {
		ls := &manLines{b: data}
		if exc := readAttrs(t, ls, m.main); exc != nil {
			return exc
		}
		var name []byte
		named := false
		skipEmpty := true
		var last []byte
		for {
			l, ok := ls.next()
			if !ok {
				return nil
			}
			ls.line++
			n := len(l) - 1
			if c := l[n]; c != '\n' && c != '\r' {
				return t.manErr("manifest line too long", ls.line)
			}
			if n > 0 && l[n-1] == '\r' {
				n--
			}
			if n == 0 && skipEmpty {
				continue
			}
			skipEmpty = false
			if !named {
				if n < 6 || !strings.EqualFold(string(l[:4]), "name") || l[4] != ':' || l[5] != ' ' {
					return t.manErr("invalid manifest format", ls.line)
				}
				if ls.peek() == ' ' {
					last = append([]byte(nil), l[6:n]...)
					named = true
					continue
				}
				name = l[6:n]
			} else {
				buf := append(append([]byte(nil), last...), l[1:n]...)
				if ls.peek() == ' ' {
					last = buf
					continue
				}
				name, last = buf, nil
			}
			key := t.newString(decodeIn(name, "UTF-8"))
			v, exc := t.vcall(m.entries, "get", "("+objD+")"+objD, key)
			if exc != nil {
				return exc
			}
			attrs := v.R
			if attrs == nil {
				if attrs, exc = t.construct(jp+"Attributes", "()V"); exc != nil {
					return exc
				}
				if _, exc := t.vcall(m.entries, "put", "("+objD+objD+")"+objD, key, Ref(attrs)); exc != nil {
					return exc
				}
			}
			if exc := readAttrs(t, ls, attrs); exc != nil {
				return exc
			}
			named, skipEmpty = false, true
		}
	}
	reg(jp+"Manifest",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, exc := newMan(t, a[0].R)
			return void, exc
		}),
		"<init>("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, exc := newMan(t, a[0].R); exc != nil {
				return void, exc
			}
			return t.vcall(a[0].R, "read", "("+is+")V", a[1])
		}),
		"<init>(Ljava/util/jar/Manifest;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			src := man(a[1].R)
			main, exc := t.construct(jp+"Attributes", "(Ljava/util/jar/Attributes;)V", Ref(src.main))
			if exc != nil {
				return void, exc
			}
			es, exc := t.construct("java/util/HashMap", "("+mapD+")V", Ref(src.entries))
			if exc != nil {
				return void, exc
			}
			a[0].R.native = &manifest{main: main, entries: es}
			return void, nil
		}),
		"getMainAttributes()Ljava/util/jar/Attributes;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(man(a[0].R).main), nil }),
		"getEntries()"+mapD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(man(a[0].R).entries), nil }),
		"getAttributes("+strD+")Ljava/util/jar/Attributes;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(man(a[0].R).entries, "get", "("+objD+")"+objD, a[1])
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := man(a[0].R)
			if _, exc := t.vcall(m.main, "clear", "()V"); exc != nil {
				return void, exc
			}
			return t.vcall(m.entries, "clear", "()V")
		}),
		"write("+os_+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := man(a[0].R)
			var b bytes.Buffer
			if exc := writeAttrs(t, &b, m.main, true); exc != nil {
				return void, exc
			}
			ps, exc := pairs(t, m.entries)
			if exc != nil {
				return void, exc
			}
			for _, p := range ps {
				k, exc := str(t, p[0])
				if exc != nil {
					return void, exc
				}
				println72(&b, "Name: "+k)
				if exc := writeAttrs(t, &b, p[1], false); exc != nil {
					return void, exc
				}
			}
			if exc := t.writeTo(a[1].R, b.Bytes()); exc != nil {
				return void, exc
			}
			return t.vcall(a[1].R, "flush", "()V")
		}),
		"read("+is+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			data, exc := t.readAll(a[1].R, 1<<31-1)
			if exc != nil {
				return void, exc
			}
			return void, readMan(t, man(a[0].R), data)
		}),
		"equals("+objD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil || !o.class.isSubclassOfName(jp+"Manifest") {
				return Bool(false), nil
			}
			m, n := man(a[0].R), man(o)
			eq, exc := t.equals(m.main, n.main)
			if exc != nil || !eq {
				return Bool(false), exc
			}
			eq, exc = t.equals(m.entries, n.entries)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := man(a[0].R)
			h1, exc := t.hashCode(m.main)
			if exc != nil {
				return void, exc
			}
			h2, exc := t.hashCode(m.entries)
			return Int(h1 + h2), exc
		}),
		"clone()"+objD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.construct(jp+"Manifest", "(Ljava/util/jar/Manifest;)V", a[0])
			return Ref(o), exc
		}),
	)
}
