package vm

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// strBuf is a StringBuilder's or StringBuffer's payload.
type strBuf struct{ b []uint16 }

func (s *strBuf) clone() any { return &strBuf{b: append([]uint16(nil), s.b...)} }

// printStream is a PrintStream's payload.
type printStream struct {
	w         *bufio.Writer
	vm        *VM
	autoFlush bool
	high      uint16 // a high surrogate waiting for its low one
	out       *Object
	sink      *javaSink // a PrintStream over a Java OutputStream's
}

func (p *printStream) write(cs []uint16) {
	p.vm.outMu.Lock()
	defer p.vm.outMu.Unlock()
	if p.autoFlush {
		p.vm.stdout.Flush() // keep the order of System.out and System.err
	}
	for _, c := range cs {
		switch {
		case p.high != 0 && c >= 0xDC00 && c <= 0xDFFF:
			p.w.WriteRune(utf16.DecodeRune(rune(p.high), rune(c)))
			p.high = 0
			continue
		case p.high != 0:
			p.w.WriteRune(unicode.ReplacementChar)
			p.high = 0
		}
		switch {
		case c < 0x80:
			p.w.WriteByte(byte(c))
		case c >= 0xD800 && c <= 0xDBFF:
			p.high = c
		case c >= 0xDC00 && c <= 0xDFFF:
			p.w.WriteByte('?')
		default:
			p.w.WriteRune(rune(c))
		}
	}
	if p.autoFlush {
		p.w.Flush()
	}
}

func (p *printStream) writeBytes(b []byte) {
	p.vm.outMu.Lock()
	p.w.Write(b)
	if p.autoFlush {
		p.w.Flush()
	}
	p.vm.outMu.Unlock()
}

// inputStream is System.in's payload.
type inputStream struct{ r io.Reader }

// charSeq returns the chars of a CharSequence.
func (t *Thread) charSeq(o *Object) ([]uint16, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	switch x := o.native.(type) {
	case []uint16:
		if o.class == t.vm.stringClass {
			return x, nil
		}
	case *strBuf:
		return x.b, nil
	}
	s, exc := t.toStringObj(o)
	if exc != nil {
		return nil, exc
	}
	return chars(s), nil
}

func (t *Thread) sioobe(msg string) *Object {
	return t.throwNew("java/lang/StringIndexOutOfBoundsException", msg)
}

func (t *Thread) checkIndex(i, n int) *Object {
	if i < 0 || i >= n {
		return t.sioobe("Index " + itoa(i) + " out of bounds for length " + itoa(n))
	}
	return nil
}

func (t *Thread) checkRange(begin, end, n int) *Object {
	if begin < 0 || begin > end || end > n {
		return t.sioobe("begin " + itoa(begin) + ", end " + itoa(end) + ", length " + itoa(n))
	}
	return nil
}

func indexOf(s, sub []uint16, from int) int {
	if from < 0 {
		from = 0
	}
	for i := from; i+len(sub) <= len(s); i++ {
		if equalChars(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func lastIndexOf(s, sub []uint16, from int) int {
	if from > len(s)-len(sub) {
		from = len(s) - len(sub)
	}
	for i := from; i >= 0; i-- {
		if equalChars(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func indexOfCP(s []uint16, cp int32, from int) int {
	sub := toUTF16(string(rune(cp)))
	if cp < 0x10000 {
		sub = []uint16{uint16(cp)}
	}
	return indexOf(s, sub, from)
}

func lastIndexOfCP(s []uint16, cp int32, from int) int {
	sub := toUTF16(string(rune(cp)))
	if cp < 0x10000 {
		sub = []uint16{uint16(cp)}
	}
	return lastIndexOf(s, sub, from)
}

func compareChars(a, b []uint16) int32 {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return int32(a[i]) - int32(b[i])
		}
	}
	return int32(len(a) - len(b))
}

func foldChar(c uint16) uint16 {
	return uint16(unicode.ToLower(unicode.ToUpper(rune(c))))
}

func compareFold(a, b []uint16) int32 {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		x, y := a[i], b[i]
		if x != y {
			x, y = foldChar(x), foldChar(y)
			if x != y {
				return int32(x) - int32(y)
			}
		}
	}
	return int32(len(a) - len(b))
}

func regionMatches(ignoreCase bool, s []uint16, off int, o []uint16, ooff, n int) bool {
	if ooff < 0 || off < 0 || off > len(s)-n || ooff > len(o)-n {
		return false
	}
	for i := 0; i < n; i++ {
		x, y := s[off+i], o[ooff+i]
		if x == y || ignoreCase && foldChar(x) == foldChar(y) {
			continue
		}
		return false
	}
	return true
}

func isJavaSpace(c uint16) bool { return c <= ' ' }

func strip(cs []uint16, lead, trail bool) []uint16 {
	i, j := 0, len(cs)
	if lead {
		for i < j && javaWhitespace(rune(cs[i])) {
			i++
		}
	}
	if trail {
		for j > i && javaWhitespace(rune(cs[j-1])) {
			j--
		}
	}
	return cs[i:j]
}

func upper(cs []uint16) []uint16 {
	ascii := true
	for _, c := range cs {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		out := make([]uint16, len(cs))
		for i, c := range cs {
			if c >= 'a' && c <= 'z' {
				c -= 32
			}
			out[i] = c
		}
		return out
	}
	return toUTF16(strings.ToUpper(string(utf16.Decode(cs))))
}

func lower(cs []uint16) []uint16 {
	ascii := true
	for _, c := range cs {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		out := make([]uint16, len(cs))
		for i, c := range cs {
			if c >= 'A' && c <= 'Z' {
				c += 32
			}
			out[i] = c
		}
		return out
	}
	return toUTF16(strings.ToLower(string(utf16.Decode(cs))))
}

func replaceChars(s, target, repl []uint16) []uint16 {
	if len(target) == 0 {
		out := make([]uint16, 0, len(s)+(len(s)+1)*len(repl))
		out = append(out, repl...)
		for _, c := range s {
			out = append(out, c)
			out = append(out, repl...)
		}
		return out
	}
	var out []uint16
	i := 0
	for {
		j := indexOf(s, target, i)
		if j < 0 {
			break
		}
		out = append(out, s[i:j]...)
		out = append(out, repl...)
		i = j + len(target)
	}
	if i == 0 {
		return s
	}
	return append(out, s[i:]...)
}

func (t *Thread) charArray(o *Object) ([]uint16, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	return o.native.([]uint16), nil
}

func (t *Thread) newString(cs []uint16) Value { return Ref(t.vm.NewStringUTF16(cs)) }

func (t *Thread) stringArray(ss [][]uint16) Value {
	objs := make([]*Object, len(ss))
	for i, s := range ss {
		objs[i] = t.vm.NewStringUTF16(s)
	}
	return Ref(t.vm.NewObjectArray("java/lang/String", objs))
}

// codePointAt is Character.codePointAt of chars.
func codePointAt(cs []uint16, i int) int32 {
	c := cs[i]
	if c >= 0xD800 && c <= 0xDBFF && i+1 < len(cs) && cs[i+1] >= 0xDC00 && cs[i+1] <= 0xDFFF {
		return int32(utf16.DecodeRune(rune(c), rune(cs[i+1])))
	}
	return int32(c)
}

func codePointBefore(cs []uint16, i int) int32 {
	c := cs[i-1]
	if c >= 0xDC00 && c <= 0xDFFF && i-2 >= 0 && cs[i-2] >= 0xD800 && cs[i-2] <= 0xDBFF {
		return int32(utf16.DecodeRune(rune(cs[i-2]), rune(c)))
	}
	return int32(c)
}

func codePointCount(cs []uint16) int {
	n := 0
	for i := 0; i < len(cs); i++ {
		n++
		if cs[i] >= 0xD800 && cs[i] <= 0xDBFF && i+1 < len(cs) && cs[i+1] >= 0xDC00 && cs[i+1] <= 0xDFFF {
			i++
		}
	}
	return n
}

func appendCodePoint(b []uint16, cp int32) []uint16 {
	if cp >= 0x10000 {
		a, c := utf16.EncodeRune(rune(cp))
		return append(b, uint16(a), uint16(c))
	}
	return append(b, uint16(cp))
}

// bytesOf encodes chars in a charset: UTF-8 unless it names Latin-1 or
// ASCII.
func bytesOf(cs []uint16, charset string) []int8 {
	var bs []byte
	switch strings.ToUpper(strings.ReplaceAll(charset, "_", "-")) {
	case "ISO-8859-1", "LATIN1", "ISO8859-1":
		for _, c := range cs {
			if c > 0xFF {
				c = '?'
			}
			bs = append(bs, byte(c))
		}
	case "US-ASCII", "ASCII":
		for _, c := range cs {
			if c > 0x7F {
				c = '?'
			}
			bs = append(bs, byte(c))
		}
	case "UTF-16", "UTF-16BE":
		if strings.ToUpper(charset) == "UTF-16" {
			bs = append(bs, 0xFE, 0xFF)
		}
		for _, c := range cs {
			bs = append(bs, byte(c>>8), byte(c))
		}
	default:
		bs = []byte(string(utf16.Decode(cs)))
		// Lone surrogates encode as '?', as Java's encoder replaces them.
		if strings.ContainsRune(string(bs), unicode.ReplacementChar) {
			bs = bs[:0]
			for i := 0; i < len(cs); i++ {
				c := cs[i]
				switch {
				case c >= 0xD800 && c <= 0xDBFF && i+1 < len(cs) && cs[i+1] >= 0xDC00 && cs[i+1] <= 0xDFFF:
					bs = append(bs, string(utf16.DecodeRune(rune(c), rune(cs[i+1])))...)
					i++
				case c >= 0xD800 && c <= 0xDFFF:
					bs = append(bs, '?')
				default:
					bs = append(bs, string(rune(c))...)
				}
			}
		}
	}
	out := make([]int8, len(bs))
	for i, b := range bs {
		out[i] = int8(b)
	}
	return out
}

// decodeBytes decodes bytes in a charset.
func decodeBytes(b []int8, charset string) []uint16 {
	bs := make([]byte, len(b))
	for i, x := range b {
		bs[i] = byte(x)
	}
	switch strings.ToUpper(strings.ReplaceAll(charset, "_", "-")) {
	case "ISO-8859-1", "LATIN1", "ISO8859-1", "US-ASCII", "ASCII":
		cs := make([]uint16, len(bs))
		for i, x := range bs {
			cs[i] = uint16(x)
		}
		return cs
	}
	return utf16.Encode([]rune(strings.ToValidUTF8(string(bs), "�")))
}

func (t *Thread) newByteArray(b []int8) Value {
	a := t.vm.newPrimArray('B', len(b))
	copy(a.native.([]int8), b)
	return Ref(a)
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	this := func(a []Value) []uint16 { return chars(a[0].R) }
	setStr := func(a []Value, cs []uint16) { a[0].R.native = cs }
	reg("java/lang/String",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { setStr(a, []uint16{}); return void, nil }),
		"<init>(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setStr(a, chars(a[1].R))
			return void, nil
		}),
		"<init>([C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[1].R)
			if exc != nil {
				return void, exc
			}
			setStr(a, append([]uint16{}, cs...))
			return void, nil
		}),
		"<init>([CII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[1].R)
			if exc != nil {
				return void, exc
			}
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(cs)))
			}
			setStr(a, append([]uint16{}, cs[off:off+n]...))
			return void, nil
		}),
		"<init>([III)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cps := a[1].R.native.([]int32)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(cps)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(cps)))
			}
			var b []uint16
			for _, cp := range cps[off : off+n] {
				if cp < 0 || cp > 0x10FFFF {
					return void, t.throwNew("java/lang/IllegalArgumentException", "Not a valid Unicode code point: 0x"+strings.ToUpper(itox(cp)))
				}
				b = appendCodePoint(b, cp)
			}
			setStr(a, append([]uint16{}, b...))
			return void, nil
		}),
		"<init>([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setStr(a, decodeBytes(a[1].R.native.([]int8), "UTF-8"))
			return void, nil
		}),
		"<init>([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(b)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(b)))
			}
			setStr(a, decodeBytes(b[off:off+n], "UTF-8"))
			return void, nil
		}),
		"<init>([BLjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			setStr(a, decodeBytes(a[1].R.native.([]int8), jstr(a[2])))
			return void, nil
		}),
		"<init>(Ljava/lang/StringBuilder;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charSeq(a[1].R)
			setStr(a, append([]uint16{}, cs...))
			return void, exc
		}),
		"<init>(Ljava/lang/StringBuffer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charSeq(a[1].R)
			setStr(a, append([]uint16{}, cs...))
			return void, exc
		}),
		"length()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(this(a)))), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(this(a)) == 0), nil }),
		"charAt(I)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, i := this(a), int(a[1].I())
			if i < 0 || i >= len(s) {
				return void, t.sioobe("Index " + itoa(i) + " out of bounds for length " + itoa(len(s)))
			}
			return Int(int32(s[i])), nil
		}),
		"codePointAt(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, i := this(a), int(a[1].I())
			if exc := t.checkIndex(i, len(s)); exc != nil {
				return void, exc
			}
			return Int(codePointAt(s, i)), nil
		}),
		"codePointBefore(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, i := this(a), int(a[1].I())
			if exc := t.checkIndex(i-1, len(s)); exc != nil {
				return void, exc
			}
			return Int(codePointBefore(s, i)), nil
		}),
		"codePointCount(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b, e := this(a), int(a[1].I()), int(a[2].I())
			if exc := t.checkRange(b, e, len(s)); exc != nil {
				return void, exc
			}
			return Int(int32(codePointCount(s[b:e]))), nil
		}),
		"offsetByCodePoints(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, i, n := this(a), int(a[1].I()), int(a[2].I())
			for ; n > 0 && i < len(s); n-- {
				if cp := codePointAt(s, i); cp >= 0x10000 {
					i++
				}
				i++
			}
			for ; n < 0 && i > 0; n++ {
				if cp := codePointBefore(s, i); cp >= 0x10000 {
					i--
				}
				i--
			}
			return Int(int32(i)), nil
		}),
		"getChars(II[CI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b, e := this(a), int(a[1].I()), int(a[2].I())
			if exc := t.checkRange(b, e, len(s)); exc != nil {
				return void, exc
			}
			dst, exc := t.charArray(a[3].R)
			if exc != nil {
				return void, exc
			}
			off := int(a[4].I())
			if off < 0 || off+e-b > len(dst) {
				return void, t.aioobe(int32(off+e-b-1), len(dst))
			}
			copy(dst[off:], s[b:e])
			return void, nil
		}),
		"getBytes()[B", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newByteArray(bytesOf(this(a), "UTF-8")), nil }),
		"getBytes(Ljava/lang/String;)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newByteArray(bytesOf(this(a), jstr(a[1]))), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			return Bool(o != nil && o.class == t.vm.stringClass && equalChars(this(a), chars(o))), nil
		}),
		"contentEquals(Ljava/lang/CharSequence;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charSeq(a[1].R)
			return Bool(exc == nil && equalChars(this(a), cs)), exc
		}),
		"contentEquals(Ljava/lang/StringBuffer;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charSeq(a[1].R)
			return Bool(exc == nil && equalChars(this(a), cs)), exc
		}),
		"equalsIgnoreCase(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil {
				return Bool(false), nil
			}
			x, y := this(a), chars(o)
			return Bool(len(x) == len(y) && regionMatches(true, x, 0, y, 0, len(x))), nil
		}),
		"compareTo(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(compareChars(this(a), chars(a[1].R))), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if a[1].R.class != t.vm.stringClass {
				return void, t.throwNew("java/lang/ClassCastException", castMessage(a[1].R.class, t.vm.stringClass))
			}
			return Int(compareChars(this(a), chars(a[1].R))), nil
		}),
		"compareToIgnoreCase(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(compareFold(this(a), chars(a[1].R))), nil
		}),
		"regionMatches(ILjava/lang/String;II)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return Bool(regionMatches(false, this(a), int(a[1].I()), chars(a[2].R), int(a[3].I()), int(a[4].I()))), nil
		}),
		"regionMatches(ZILjava/lang/String;II)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[3].R == nil {
				return void, t.npe("")
			}
			return Bool(regionMatches(a[1].Z(), this(a), int(a[2].I()), chars(a[3].R), int(a[4].I()), int(a[5].I()))), nil
		}),
		"startsWith(Ljava/lang/String;I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			p := chars(a[1].R)
			return Bool(regionMatches(false, this(a), int(a[2].I()), p, 0, len(p))), nil
		}),
		"startsWith(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			p := chars(a[1].R)
			return Bool(regionMatches(false, this(a), 0, p, 0, len(p))), nil
		}),
		"endsWith(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s, p := this(a), chars(a[1].R)
			return Bool(regionMatches(false, s, len(s)-len(p), p, 0, len(p))), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(stringHash(this(a))), nil }),
		"indexOf(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(indexOfCP(this(a), a[1].I(), 0))), nil }),
		"indexOf(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(indexOfCP(this(a), a[1].I(), int(a[2].I())))), nil
		}),
		"indexOf(III)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := this(a)
			e := min(int(a[3].I()), len(s))
			if e < 0 {
				return Int(-1), nil
			}
			return Int(int32(indexOfCP(s[:e], a[1].I(), int(a[2].I())))), nil
		}),
		"lastIndexOf(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := this(a)
			return Int(int32(lastIndexOfCP(s, a[1].I(), len(s)))), nil
		}),
		"lastIndexOf(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(lastIndexOfCP(this(a), a[1].I(), int(a[2].I())))), nil
		}),
		"indexOf(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(int32(indexOf(this(a), chars(a[1].R), 0))), nil
		}),
		"indexOf(Ljava/lang/String;II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			cs := this(a)
			from, to := int(a[2].I()), int(a[3].I())
			if from < 0 || from > to || to > len(cs) {
				return void, t.sioobe("begin " + itoa(from) + ", end " + itoa(to) + ", length " + itoa(len(cs)))
			}
			i := indexOf(cs[:to], chars(a[1].R), from)
			return Int(int32(i)), nil
		}),
		"<init>([BIILjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[4].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(b)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(b)))
			}
			setStr(a, decodeBytes(b[off:off+n], GoString(a[4].R)))
			return void, nil
		}),
		"<init>([BI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			cs := make([]uint16, len(b))
			for i, x := range b {
				cs[i] = uint16(a[2].I()&0xFF)<<8 | uint16(uint8(x))
			}
			setStr(a, cs)
			return void, nil
		}),
		"<init>([BIII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[3].I()), int(a[4].I())
			if off < 0 || n < 0 || off > len(b)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(b)))
			}
			cs := make([]uint16, n)
			for i := range cs {
				cs[i] = uint16(a[2].I()&0xFF)<<8 | uint16(uint8(b[off+i]))
			}
			setStr(a, cs)
			return void, nil
		}),
		"getBytes(II[BI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs := this(a)
			begin, end := int(a[1].I()), int(a[2].I())
			if exc := t.checkRange(begin, end, len(cs)); exc != nil {
				return void, exc
			}
			if a[3].R == nil {
				return void, t.npe("")
			}
			dst := a[3].R.native.([]int8)
			at := int(a[4].I())
			if at < 0 || at+end-begin > len(dst) {
				return void, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", "")
			}
			for i := begin; i < end; i++ {
				dst[at+i-begin] = int8(cs[i])
			}
			return void, nil
		}),
		"stripIndent()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.newString(toUTF16(stripIndent(string(utf16.Decode(this(a)))))), nil
		}),
		"translateEscapes()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, bad := translateEscapes(this(a))
			if bad != "" {
				return void, t.throwNew("java/lang/IllegalArgumentException", bad)
			}
			return t.newString(cs), nil
		}),
		"indexOf(Ljava/lang/String;I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(int32(indexOf(this(a), chars(a[1].R), int(a[2].I())))), nil
		}),
		"lastIndexOf(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			s := this(a)
			return Int(int32(lastIndexOf(s, chars(a[1].R), len(s)))), nil
		}),
		"lastIndexOf(Ljava/lang/String;I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(int32(lastIndexOf(this(a), chars(a[1].R), int(a[2].I())))), nil
		}),
		"substring(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b := this(a), int(a[1].I())
			if exc := t.checkRange(b, len(s), len(s)); exc != nil {
				return void, exc
			}
			if b == 0 {
				return a[0], nil
			}
			return t.newString(s[b:]), nil
		}),
		"substring(II)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b, e := this(a), int(a[1].I()), int(a[2].I())
			if exc := t.checkRange(b, e, len(s)); exc != nil {
				return void, exc
			}
			if b == 0 && e == len(s) {
				return a[0], nil
			}
			return t.newString(s[b:e]), nil
		}),
		"subSequence(II)Ljava/lang/CharSequence;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, b, e := this(a), int(a[1].I()), int(a[2].I())
			if exc := t.checkRange(b, e, len(s)); exc != nil {
				return void, exc
			}
			return t.newString(s[b:e]), nil
		}),
		"concat(Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			o := chars(a[1].R)
			if len(o) == 0 {
				return a[0], nil
			}
			return t.newString(append(append([]uint16{}, this(a)...), o...)), nil
		}),
		"replace(CC)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := this(a)
			from, to := uint16(a[1].I()), uint16(a[2].I())
			out := make([]uint16, len(s))
			for i, c := range s {
				if c == from {
					c = to
				}
				out[i] = c
			}
			return t.newString(out), nil
		}),
		"replace(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			target, exc := t.charSeq(a[1].R)
			if exc != nil {
				return void, exc
			}
			repl, exc := t.charSeq(a[2].R)
			if exc != nil {
				return void, exc
			}
			return t.newString(replaceChars(this(a), target, repl)), nil
		}),
		"contains(Ljava/lang/CharSequence;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			sub, exc := t.charSeq(a[1].R)
			if exc != nil {
				return void, exc
			}
			return Bool(indexOf(this(a), sub, 0) >= 0), nil
		}),
		"toLowerCase()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(lower(this(a))), nil }),
		"toLowerCase(Ljava/util/Locale;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(lower(this(a))), nil }),
		"toUpperCase()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(upper(this(a))), nil }),
		"toUpperCase(Ljava/util/Locale;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(upper(this(a))), nil }),
		"trim()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := this(a)
			i, j := 0, len(s)
			for i < j && isJavaSpace(s[i]) {
				i++
			}
			for j > i && isJavaSpace(s[j-1]) {
				j--
			}
			if i == 0 && j == len(s) {
				return a[0], nil
			}
			return t.newString(s[i:j]), nil
		}),
		"strip()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(strip(this(a), true, true)), nil }),
		"stripLeading()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(strip(this(a), true, false)), nil }),
		"stripTrailing()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(strip(this(a), false, true)), nil }),
		"isBlank()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(len(strip(this(a), true, true)) == 0), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"toCharArray()[C", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := this(a)
			arr := t.vm.newPrimArray('C', len(s))
			copy(arr.native.([]uint16), s)
			return Ref(arr), nil
		}),
		"intern()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.Intern(GoString(a[0].R))), nil }),
		"repeat(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := int(a[1].I())
			if n < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "count is negative: "+itoa(n))
			}
			s := this(a)
			out := make([]uint16, 0, len(s)*n)
			for range n {
				out = append(out, s...)
			}
			return t.newString(out), nil
		}),
		"indent(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := GoString(a[0].R)
			if s == "" {
				return a[0], nil
			}
			n := int(a[1].I())
			lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n"), "\n"), "\n")
			var b strings.Builder
			for _, l := range lines {
				switch {
				case n > 0:
					b.WriteString(strings.Repeat(" ", n) + l)
				case n < 0:
					i := 0
					for i < len(l) && i < -n && javaWhitespace(rune(l[i])) {
						i++
					}
					b.WriteString(l[i:])
				default:
					b.WriteString(l)
				}
				b.WriteByte('\n')
			}
			return t.str(b.String()), nil
		}),
		"valueOf(Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[0].R)
			return Ref(s), exc
		}),
		"valueOf([C)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[0].R)
			return t.newString(append([]uint16{}, cs...)), exc
		}),
		"copyValueOf([C)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[0].R)
			return t.newString(append([]uint16{}, cs...)), exc
		}),
		"valueOf([CII)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[0].R)
			if exc != nil {
				return void, exc
			}
			off, n := int(a[1].I()), int(a[2].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(cs)))
			}
			return t.newString(append([]uint16{}, cs[off:off+n]...)), nil
		}),
		"copyValueOf([CII)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charArray(a[0].R)
			if exc != nil {
				return void, exc
			}
			off, n := int(a[1].I()), int(a[2].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return void, t.sioobe("offset " + itoa(off) + ", count " + itoa(n) + ", length " + itoa(len(cs)))
			}
			return t.newString(append([]uint16{}, cs[off:off+n]...)), nil
		}),
		"valueOf(Z)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(primString(a[0], 'Z')), nil }),
		"valueOf(C)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString([]uint16{uint16(a[0].I())}), nil }),
		"valueOf(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(primString(a[0], 'I')), nil }),
		"valueOf(J)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(primString(a[0], 'J')), nil }),
		"valueOf(F)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(primString(a[0], 'F')), nil }),
		"valueOf(D)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(primString(a[0], 'D')), nil }),
		"join(Ljava/lang/CharSequence;[Ljava/lang/CharSequence;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			sep, exc := t.charSeq(a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			var out []uint16
			for i, e := range a[1].R.native.([]*Object) {
				if i > 0 {
					out = append(out, sep...)
				}
				if e == nil {
					out = append(out, 'n', 'u', 'l', 'l')
					continue
				}
				cs, exc := t.charSeq(e)
				if exc != nil {
					return void, exc
				}
				out = append(out, cs...)
			}
			return t.newString(out), nil
		}),
		"join(Ljava/lang/CharSequence;Ljava/lang/Iterable;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			sep, exc := t.charSeq(a[0].R)
			if exc != nil {
				return void, exc
			}
			var out []uint16
			first := true
			exc = t.forEach(a[1].R, func(e *Object) *Object {
				if !first {
					out = append(out, sep...)
				}
				first = false
				if e == nil {
					out = append(out, 'n', 'u', 'l', 'l')
					return nil
				}
				cs, exc := t.charSeq(e)
				out = append(out, cs...)
				return exc
			})
			return t.newString(out), exc
		}),
		"transform(Ljava/util/function/Function;)Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.InvokeVirtual(a[1].R, "apply", "(Ljava/lang/Object;)Ljava/lang/Object;", a[0])
		}),
		"format(Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[0].R, a[1].R)
			return Ref(s), exc
		}),
		"format(Ljava/util/Locale;Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[1].R, a[2].R)
			return Ref(s), exc
		}),
		"formatted([Ljava/lang/Object;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[0].R, a[1].R)
			return Ref(s), exc
		}),
		"matches(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			re, exc := t.regex(jstr(a[1]), 0)
			if exc != nil {
				return void, exc
			}
			return Bool(re.fullMatch(GoString(a[0].R))), nil
		}),
		"replaceAll(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			re, exc := t.regex(jstr(a[1]), 0)
			if exc != nil {
				return void, exc
			}
			s, exc := t.regexReplace(re, GoString(a[0].R), jstr(a[2]), -1)
			if exc != nil {
				return void, exc
			}
			return t.str(s), nil
		}),
		"replaceFirst(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			re, exc := t.regex(jstr(a[1]), 0)
			if exc != nil {
				return void, exc
			}
			s, exc := t.regexReplace(re, GoString(a[0].R), jstr(a[2]), 1)
			if exc != nil {
				return void, exc
			}
			return t.str(s), nil
		}),
		"split(Ljava/lang/String;)[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			parts, exc := t.split(a[0].R, jstr(a[1]), 0)
			if exc != nil {
				return void, exc
			}
			return t.stringArray(parts), nil
		}),
		"split(Ljava/lang/String;I)[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			parts, exc := t.split(a[0].R, jstr(a[1]), int(a[2].I()))
			if exc != nil {
				return void, exc
			}
			return t.stringArray(parts), nil
		}),
	)

	// StringBuilder and StringBuffer.
	for _, class := range []string{"java/lang/StringBuilder", "java/lang/StringBuffer"} {
		class := class
		self := "L" + class + ";"
		buf := func(a []Value) *strBuf { return a[0].R.native.(*strBuf) }
		app := func(desc string, f func(t *Thread, b *strBuf, a []Value) *Object) {
			reg(class, "append("+desc+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				return a[0], f(t, buf(a), a)
			}))
		}
		app("Ljava/lang/Object;", func(t *Thread, b *strBuf, a []Value) *Object {
			s, exc := t.toStringObj(a[1].R)
			if exc == nil {
				b.b = append(b.b, chars(s)...)
			}
			return exc
		})
		app("Ljava/lang/String;", func(t *Thread, b *strBuf, a []Value) *Object {
			if a[1].R == nil {
				b.b = append(b.b, 'n', 'u', 'l', 'l')
			} else {
				b.b = append(b.b, chars(a[1].R)...)
			}
			return nil
		})
		seqApp := func(t *Thread, b *strBuf, a []Value) *Object {
			if a[1].R == nil {
				b.b = append(b.b, 'n', 'u', 'l', 'l')
				return nil
			}
			cs, exc := t.charSeq(a[1].R)
			b.b = append(b.b, cs...)
			return exc
		}
		app("Ljava/lang/StringBuffer;", seqApp)
		app("Ljava/lang/CharSequence;", seqApp)
		app("Ljava/lang/CharSequence;II", func(t *Thread, b *strBuf, a []Value) *Object {
			var cs []uint16
			if a[1].R == nil {
				cs = []uint16{'n', 'u', 'l', 'l'}
			} else {
				var exc *Object
				if cs, exc = t.charSeq(a[1].R); exc != nil {
					return exc
				}
			}
			s, e := int(a[2].I()), int(a[3].I())
			if s < 0 || s > e || e > len(cs) {
				return t.throwNew("java/lang/IndexOutOfBoundsException", "start "+itoa(s)+", end "+itoa(e)+", length "+itoa(len(cs)))
			}
			b.b = append(b.b, cs[s:e]...)
			return nil
		})
		app("[C", func(t *Thread, b *strBuf, a []Value) *Object {
			cs, exc := t.charArray(a[1].R)
			b.b = append(b.b, cs...)
			return exc
		})
		app("[CII", func(t *Thread, b *strBuf, a []Value) *Object {
			cs, exc := t.charArray(a[1].R)
			if exc != nil {
				return exc
			}
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return t.throwNew("java/lang/IndexOutOfBoundsException", "offset "+itoa(off)+", count "+itoa(n)+", length "+itoa(len(cs)))
			}
			b.b = append(b.b, cs[off:off+n]...)
			return nil
		})
		for _, k := range "ZIJFD" {
			k := byte(k)
			app(string(k), func(t *Thread, b *strBuf, a []Value) *Object {
				b.b = append(b.b, toUTF16(primString(a[1], k))...)
				return nil
			})
		}
		app("C", func(t *Thread, b *strBuf, a []Value) *Object {
			b.b = append(b.b, uint16(a[1].I()))
			return nil
		})
		ins := func(desc string, f func(t *Thread, a []Value) ([]uint16, *Object)) {
			reg(class, "insert(I"+desc+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				i := int(a[1].I())
				if i < 0 || i > len(b.b) {
					return void, t.sioobe("offset " + itoa(i) + ", length " + itoa(len(b.b)))
				}
				cs, exc := f(t, a)
				if exc != nil {
					return void, exc
				}
				b.b = append(b.b[:i], append(append([]uint16{}, cs...), b.b[i:]...)...)
				return a[0], nil
			}))
		}
		ins("Ljava/lang/Object;", func(t *Thread, a []Value) ([]uint16, *Object) {
			s, exc := t.toStringObj(a[2].R)
			if exc != nil {
				return nil, exc
			}
			return chars(s), nil
		})
		ins("Ljava/lang/String;", func(t *Thread, a []Value) ([]uint16, *Object) {
			if a[2].R == nil {
				return []uint16{'n', 'u', 'l', 'l'}, nil
			}
			return chars(a[2].R), nil
		})
		ins("Ljava/lang/CharSequence;", func(t *Thread, a []Value) ([]uint16, *Object) {
			if a[2].R == nil {
				return []uint16{'n', 'u', 'l', 'l'}, nil
			}
			return t.charSeq(a[2].R)
		})
		ins("Ljava/lang/CharSequence;II", func(t *Thread, a []Value) ([]uint16, *Object) {
			cs := []uint16{'n', 'u', 'l', 'l'}
			if a[2].R != nil {
				var exc *Object
				if cs, exc = t.charSeq(a[2].R); exc != nil {
					return nil, exc
				}
			}
			s, e := int(a[3].I()), int(a[4].I())
			if s < 0 || s > e || e > len(cs) {
				return nil, t.throwNew("java/lang/IndexOutOfBoundsException", "start "+itoa(s)+", end "+itoa(e)+", length "+itoa(len(cs)))
			}
			return cs[s:e], nil
		})
		ins("[C", func(t *Thread, a []Value) ([]uint16, *Object) { return t.charArray(a[2].R) })
		ins("[CII", func(t *Thread, a []Value) ([]uint16, *Object) {
			cs, exc := t.charArray(a[2].R)
			if exc != nil {
				return nil, exc
			}
			off, n := int(a[3].I()), int(a[4].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return nil, t.sioobe("offset " + itoa(off) + ", len " + itoa(n) + ", str.length " + itoa(len(cs)))
			}
			return cs[off : off+n], nil
		})
		for _, k := range "ZIJFD" {
			k := byte(k)
			ins(string(k), func(t *Thread, a []Value) ([]uint16, *Object) { return toUTF16(primString(a[2], k)), nil })
		}
		ins("C", func(t *Thread, a []Value) ([]uint16, *Object) { return []uint16{uint16(a[2].I())}, nil })
		ctor := func(desc string, f func(t *Thread, a []Value) ([]uint16, *Object)) {
			reg(class, "<init>("+desc+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := f(t, a)
				if exc != nil {
					return void, exc
				}
				a[0].R.native = &strBuf{b: append(make([]uint16, 0, max(16, len(cs)+16)), cs...)}
				return void, nil
			}))
		}
		ctor("", func(t *Thread, a []Value) ([]uint16, *Object) { return nil, nil })
		ctor("I", func(t *Thread, a []Value) ([]uint16, *Object) {
			if a[1].I() < 0 {
				return nil, t.throwNew("java/lang/NegativeArraySizeException", itoa(int(a[1].I())))
			}
			return nil, nil
		})
		ctor("Ljava/lang/String;", func(t *Thread, a []Value) ([]uint16, *Object) {
			if a[1].R == nil {
				return nil, t.npe("Cannot invoke \"String.length()\" because \"str\" is null")
			}
			return chars(a[1].R), nil
		})
		ctor("Ljava/lang/CharSequence;", func(t *Thread, a []Value) ([]uint16, *Object) { return t.charSeq(a[1].R) })
		reg(class,
			"appendCodePoint(I)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				cp := a[1].I()
				if cp < 0 || cp > 0x10FFFF {
					return void, t.throwNew("java/lang/IllegalArgumentException", "Not a valid Unicode code point: 0x"+strings.ToUpper(itox(cp)))
				}
				b.b = appendCodePoint(b.b, cp)
				return a[0], nil
			}),
			"delete(II)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				s, e := int(a[1].I()), int(a[2].I())
				if e > len(b.b) {
					e = len(b.b)
				}
				if s < 0 || s > e {
					return void, t.sioobe("start " + itoa(s) + ", end " + itoa(e) + ", length " + itoa(len(b.b)))
				}
				b.b = append(b.b[:s], b.b[e:]...)
				return a[0], nil
			}),
			"deleteCharAt(I)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				i := int(a[1].I())
				if exc := t.checkIndex(i, len(b.b)); exc != nil {
					return void, t.sioobe("index " + itoa(i) + ",length " + itoa(len(b.b)))
				}
				b.b = append(b.b[:i], b.b[i+1:]...)
				return a[0], nil
			}),
			"replace(IILjava/lang/String;)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				s, e := int(a[1].I()), int(a[2].I())
				if e > len(b.b) {
					e = len(b.b)
				}
				if s < 0 || s > len(b.b) || s > e {
					return void, t.sioobe("start " + itoa(s) + ", end " + itoa(e) + ", length " + itoa(len(b.b)))
				}
				if a[3].R == nil {
					return void, t.npe("")
				}
				r := chars(a[3].R)
				b.b = append(b.b[:s], append(append([]uint16{}, r...), b.b[e:]...)...)
				return a[0], nil
			}),
			"indexOf(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(indexOf(buf(a).b, chars(a[1].R), 0))), nil
			}),
			"indexOf(Ljava/lang/String;I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(indexOf(buf(a).b, chars(a[1].R), int(a[2].I())))), nil
			}),
			"lastIndexOf(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a).b
				return Int(int32(lastIndexOf(b, chars(a[1].R), len(b)))), nil
			}),
			"lastIndexOf(Ljava/lang/String;I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(lastIndexOf(buf(a).b, chars(a[1].R), int(a[2].I())))), nil
			}),
			"reverse()"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a).b
				for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
					b[i], b[j] = b[j], b[i]
				}
				// Surrogate pairs keep their order.
				for i := 0; i+1 < len(b); i++ {
					if b[i] >= 0xDC00 && b[i] <= 0xDFFF && b[i+1] >= 0xD800 && b[i+1] <= 0xDBFF {
						b[i], b[i+1] = b[i+1], b[i]
						i++
					}
				}
				return a[0], nil
			}),
			"repeat(II)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				n := int(a[2].I())
				if n < 0 {
					return void, t.throwNew("java/lang/IllegalArgumentException", "count is negative: "+itoa(n))
				}
				for range n {
					b.b = appendCodePoint(b.b, a[1].I())
				}
				return a[0], nil
			}),
			"repeat(Ljava/lang/CharSequence;I)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				n := int(a[2].I())
				if n < 0 {
					return void, t.throwNew("java/lang/IllegalArgumentException", "count is negative: "+itoa(n))
				}
				cs := []uint16{'n', 'u', 'l', 'l'}
				if a[1].R != nil {
					var exc *Object
					if cs, exc = t.charSeq(a[1].R); exc != nil {
						return void, exc
					}
				}
				for range n {
					b.b = append(b.b, cs...)
				}
				return a[0], nil
			}),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.newString(append([]uint16{}, buf(a).b...)), nil
			}),
			"length()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(buf(a).b))), nil }),
			"capacity()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(cap(buf(a).b))), nil }),
			"ensureCapacity(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
			"trimToSize()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
			"setLength(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b := buf(a)
				n := int(a[1].I())
				if n < 0 {
					return void, t.sioobe("String index out of range: " + itoa(n))
				}
				for len(b.b) < n {
					b.b = append(b.b, 0)
				}
				b.b = b.b[:n]
				return void, nil
			}),
			"charAt(I)C", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, i := buf(a).b, int(a[1].I())
				if i < 0 || i >= len(b) {
					return void, t.sioobe("index " + itoa(i) + ",length " + itoa(len(b)))
				}
				return Int(int32(b[i])), nil
			}),
			"codePointAt(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, i := buf(a).b, int(a[1].I())
				if exc := t.checkIndex(i, len(b)); exc != nil {
					return void, exc
				}
				return Int(codePointAt(b, i)), nil
			}),
			"codePointBefore(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, i := buf(a).b, int(a[1].I())
				if exc := t.checkIndex(i-1, len(b)); exc != nil {
					return void, exc
				}
				return Int(codePointBefore(b, i)), nil
			}),
			"codePointCount(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, s, e := buf(a).b, int(a[1].I()), int(a[2].I())
				if exc := t.checkRange(s, e, len(b)); exc != nil {
					return void, exc
				}
				return Int(int32(codePointCount(b[s:e]))), nil
			}),
			"getChars(II[CI)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, s, e := buf(a).b, int(a[1].I()), int(a[2].I())
				if exc := t.checkRange(s, e, len(b)); exc != nil {
					return void, exc
				}
				dst, exc := t.charArray(a[3].R)
				if exc != nil {
					return void, exc
				}
				off := int(a[4].I())
				if off < 0 || off+e-s > len(dst) {
					return void, t.aioobe(int32(off+e-s-1), len(dst))
				}
				copy(dst[off:], b[s:e])
				return void, nil
			}),
			"setCharAt(IC)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, i := buf(a).b, int(a[1].I())
				if i < 0 || i >= len(b) {
					return void, t.sioobe("index " + itoa(i) + ",length " + itoa(len(b)))
				}
				b[i] = uint16(a[2].I())
				return void, nil
			}),
			"substring(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, s := buf(a).b, int(a[1].I())
				if exc := t.checkRange(s, len(b), len(b)); exc != nil {
					return void, exc
				}
				return t.newString(append([]uint16{}, b[s:]...)), nil
			}),
			"substring(II)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, s, e := buf(a).b, int(a[1].I()), int(a[2].I())
				if exc := t.checkRange(s, e, len(b)); exc != nil {
					return void, exc
				}
				return t.newString(append([]uint16{}, b[s:e]...)), nil
			}),
			"subSequence(II)Ljava/lang/CharSequence;", nat(func(t *Thread, a []Value) (Value, *Object) {
				b, s, e := buf(a).b, int(a[1].I()), int(a[2].I())
				if exc := t.checkRange(s, e, len(b)); exc != nil {
					return void, exc
				}
				return t.newString(append([]uint16{}, b[s:e]...)), nil
			}),
			"compareTo("+self+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(compareChars(buf(a).b, a[1].R.native.(*strBuf).b)), nil
			}),
			"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(compareChars(buf(a).b, a[1].R.native.(*strBuf).b)), nil
			}),
		)
	}

	// CharSequence's default methods.
	reg("java/lang/CharSequence",
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.InvokeVirtual(a[0].R, "length", "()I")
			return Bool(v.I() == 0), exc
		}),
		"compare(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := t.charSeq(a[0].R)
			if exc != nil {
				return void, exc
			}
			y, exc := t.charSeq(a[1].R)
			if exc != nil {
				return void, exc
			}
			return Int(compareChars(x, y)), nil
		}),
	)

	// PrintStream.
	ps := func(a []Value) *printStream { return a[0].R.native.(*printStream) }
	printer := func(name string, nl bool) {
		end := []uint16{}
		if nl {
			end = []uint16{'\n'}
		}
		out := func(a []Value, cs []uint16) {
			if nl {
				cs = append(append(make([]uint16, 0, len(cs)+1), cs...), end...)
			}
			ps(a).write(cs)
		}
		for _, k := range "ZIJFD" {
			k := byte(k)
			reg("java/io/PrintStream", name+"("+string(k)+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				out(a, toUTF16(primString(a[1], k)))
				return void, nil
			}))
		}
		reg("java/io/PrintStream",
			name+"(C)V", nat(func(t *Thread, a []Value) (Value, *Object) { out(a, []uint16{uint16(a[1].I())}); return void, nil }),
			name+"([C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				cs, exc := t.charArray(a[1].R)
				if exc != nil {
					return void, exc
				}
				out(a, cs)
				return void, nil
			}),
			name+"(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					out(a, []uint16{'n', 'u', 'l', 'l'})
				} else {
					out(a, chars(a[1].R))
				}
				return void, nil
			}),
			name+"(Ljava/lang/Object;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				s, exc := t.toStringObj(a[1].R)
				if exc != nil {
					return void, exc
				}
				out(a, chars(s))
				return void, nil
			}),
		)
	}
	printer("print", false)
	printer("println", true)
	reg("java/io/PrintStream",
		"println()V", nat(func(t *Thread, a []Value) (Value, *Object) { ps(a).write([]uint16{'\n'}); return void, nil }),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := ps(a)
			p.vm.outMu.Lock()
			p.w.Flush()
			p.vm.outMu.Unlock()
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := ps(a)
			p.vm.outMu.Lock()
			p.w.Flush()
			p.vm.outMu.Unlock()
			return void, nil
		}),
		"checkError()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			ps(a).writeBytes([]byte{byte(a[1].I())})
			return void, nil
		}),
		"write([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			ps(a).writeBytes(int8sToBytes(a[1].R.native.([]int8)))
			return void, nil
		}),
		"writeBytes([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			ps(a).writeBytes(int8sToBytes(a[1].R.native.([]int8)))
			return void, nil
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(b)-n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "")
			}
			ps(a).writeBytes(int8sToBytes(b[off : off+n]))
			return void, nil
		}),
		"printf(Ljava/lang/String;[Ljava/lang/Object;)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[1].R, a[2].R)
			if exc != nil {
				return void, exc
			}
			ps(a).write(chars(s))
			return a[0], nil
		}),
		"format(Ljava/lang/String;[Ljava/lang/Object;)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[1].R, a[2].R)
			if exc != nil {
				return void, exc
			}
			ps(a).write(chars(s))
			return a[0], nil
		}),
		"printf(Ljava/util/Locale;Ljava/lang/String;[Ljava/lang/Object;)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[2].R, a[3].R)
			if exc != nil {
				return void, exc
			}
			ps(a).write(chars(s))
			return a[0], nil
		}),
		"format(Ljava/util/Locale;Ljava/lang/String;[Ljava/lang/Object;)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.format(a[2].R, a[3].R)
			if exc != nil {
				return void, exc
			}
			ps(a).write(chars(s))
			return a[0], nil
		}),
		"append(Ljava/lang/CharSequence;)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs := []uint16{'n', 'u', 'l', 'l'}
			if a[1].R != nil {
				var exc *Object
				if cs, exc = t.charSeq(a[1].R); exc != nil {
					return void, exc
				}
			}
			ps(a).write(cs)
			return a[0], nil
		}),
		"append(Ljava/lang/CharSequence;II)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs := []uint16{'n', 'u', 'l', 'l'}
			if a[1].R != nil {
				var exc *Object
				if cs, exc = t.charSeq(a[1].R); exc != nil {
					return void, exc
				}
			}
			s, e := int(a[2].I()), int(a[3].I())
			if exc := t.checkRange(s, e, len(cs)); exc != nil {
				return void, exc
			}
			ps(a).write(cs[s:e])
			return a[0], nil
		}),
		"append(C)Ljava/io/PrintStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ps(a).write([]uint16{uint16(a[1].I())})
			return a[0], nil
		}),
	)

	// InputStream: System.in.
	in := func(a []Value) *inputStream { s, _ := a[0].R.native.(*inputStream); return s }
	reg("java/io/InputStream",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := in(a)
			if s == nil {
				return Int(-1), nil
			}
			t.vm.flushOut()
			var b [1]byte
			if n, _ := io.ReadFull(s.r, b[:]); n == 0 {
				return Int(-1), nil
			}
			return Int(int32(b[0])), nil
		}),
		"read([B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.InvokeVirtual(a[0].R, "read", "([BII)I", a[1], Int(0), Int(int32(a[1].R.ArrayLength())))
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := in(a)
			if s == nil {
				return Int(-1), nil
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := a[1].R.native.([]int8)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off > len(b)-n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "")
			}
			if n == 0 {
				return Int(0), nil
			}
			t.vm.flushOut()
			buf := make([]byte, n)
			k, err := s.r.Read(buf)
			if k == 0 && err != nil {
				return Int(-1), nil
			}
			for i := 0; i < k; i++ {
				b[off+i] = int8(buf[i])
			}
			return Int(int32(k)), nil
		}),
		"readAllBytes()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := in(a)
			if s == nil {
				return t.newByteArray(nil), nil
			}
			data, _ := io.ReadAll(s.r)
			out := make([]int8, len(data))
			for i, x := range data {
				out[i] = int8(x)
			}
			return t.newByteArray(out), nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if s := in(a); s != nil {
				if br, ok := s.r.(*bufio.Reader); ok {
					return Int(int32(br.Buffered())), nil
				}
			}
			return Int(0), nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
	)
	regIO()
}

func int8sToBytes(b []int8) []byte {
	out := make([]byte, len(b))
	for i, x := range b {
		out[i] = byte(x)
	}
	return out
}

func itox(i int32) string {
	const digits = "0123456789abcdef"
	u := uint32(i)
	if u == 0 {
		return "0"
	}
	var b []byte
	for u > 0 {
		b = append([]byte{digits[u&15]}, b...)
		u >>= 4
	}
	return string(b)
}

// initString sets String's statics: the VM marks String initialized
// when it starts.
func (vm *VM) initString() {
	setStatic(vm.stringClass, "CASE_INSENSITIVE_ORDER", Ref(vm.newComparator(func(t *Thread, x, y *Object) (int32, *Object) {
		if x == nil || y == nil {
			return 0, t.npe("")
		}
		return compareFold(chars(x), chars(y)), nil
	})))
}

// stripIndent is String.stripIndent.
func stripIndent(s string) string {
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s), "\n")
	isBlank := func(l string) bool { return strings.TrimLeft(l, " \t\f\v") == "" }
	lead := func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t\f\v")) }
	min := -1
	for i, l := range lines {
		if isBlank(l) && i != len(lines)-1 {
			continue
		}
		n := lead(l)
		if isBlank(l) {
			n = len(l)
		}
		if min < 0 || n < min {
			min = n
		}
	}
	if min < 0 {
		min = 0
	}
	for i, l := range lines {
		if isBlank(l) {
			lines[i] = ""
			continue
		}
		lines[i] = strings.TrimRight(l[min:], " \t\f\v")
	}
	return strings.Join(lines, "\n")
}

// translateEscapes is String.translateEscapes, or the message of its
// IllegalArgumentException.
func translateEscapes(cs []uint16) ([]uint16, string) {
	out := make([]uint16, 0, len(cs))
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(cs) {
			return nil, "Invalid escape sequence: \\"
		}
		switch e := cs[i]; e {
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 's':
			out = append(out, ' ')
		case 't':
			out = append(out, '\t')
		case '\'', '"', '\\':
			out = append(out, e)
		case '\n':
		case '\r':
			if i+1 < len(cs) && cs[i+1] == '\n' {
				i++
			}
		default:
			if e >= '0' && e <= '7' {
				limit := 2
				if e > '3' {
					limit = 1
				}
				v := int(e - '0')
				for ; limit > 0 && i+1 < len(cs) && cs[i+1] >= '0' && cs[i+1] <= '7'; limit-- {
					i++
					v = v*8 + int(cs[i]-'0')
				}
				out = append(out, uint16(v))
				continue
			}
			return nil, "Invalid escape sequence: \\" + string(rune(e)) + " \\\\u" + strings.ToUpper(strconv.FormatInt(int64(0x10000+int(e)), 16)[1:])
		}
	}
	return out, ""
}
