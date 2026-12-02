package vm

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// java.nio.charset.Charset: the standard charsets, as objects of one Go
// class whose payload is the canonical name. Each VM has one object per
// charset, so they compare equal by identity as the JDK's do.

const charsetImpl = "sun/nio/cs/StandardCharset"

// charsetNames maps the names Charset.forName knows, upper-cased with
// '_' as '-', to canonical names.
var charsetNames = map[string]string{
	"UTF-8": "UTF-8", "UTF8": "UTF-8", "UNICODE-1-1-UTF-8": "UTF-8",
	"US-ASCII": "US-ASCII", "ASCII": "US-ASCII", "ISO646-US": "US-ASCII", "US": "US-ASCII", "ASCII7": "US-ASCII", "646": "US-ASCII",
	"ISO-8859-1": "ISO-8859-1", "ISO8859-1": "ISO-8859-1", "LATIN1": "ISO-8859-1", "ISO-LATIN-1": "ISO-8859-1", "L1": "ISO-8859-1", "8859-1": "ISO-8859-1", "CP819": "ISO-8859-1", "IBM819": "ISO-8859-1", "ISO8859-1:1987": "ISO-8859-1",
	"UTF-16": "UTF-16", "UTF16": "UTF-16", "UNICODE": "UTF-16",
	"UTF-16BE": "UTF-16BE", "UTF16BE": "UTF-16BE", "X-UTF-16BE": "UTF-16BE", "ISO-10646-UCS-2": "UTF-16BE", "UNICODEBIGUNMARKED": "UTF-16BE",
	"UTF-16LE": "UTF-16LE", "UTF16LE": "UTF-16LE", "X-UTF-16LE": "UTF-16LE", "UNICODELITTLEUNMARKED": "UTF-16LE",
	"UTF-32": "UTF-32", "UTF32": "UTF-32",
	"UTF-32BE": "UTF-32BE", "UTF32BE": "UTF-32BE", "X-UTF-32BE": "UTF-32BE",
	"UTF-32LE": "UTF-32LE", "UTF32LE": "UTF-32LE", "X-UTF-32LE": "UTF-32LE",
}

// canonicalCharset returns a charset name's canonical name, or "".
func canonicalCharset(name string) string {
	return charsetNames[strings.ToUpper(strings.ReplaceAll(name, "_", "-"))]
}

// legalCharsetName is Charset's rule for names.
func legalCharsetName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case (c == '-' || c == '+' || c == ':' || c == '_' || c == '.') && i > 0:
		default:
			return false
		}
	}
	return true
}

// charset returns the Charset object of a canonical name.
func (vm *VM) charset(name string) *Object {
	vm.ioMu.Lock()
	defer vm.ioMu.Unlock()
	if o := vm.charsets[name]; o != nil {
		return o
	}
	if vm.charsets == nil {
		vm.charsets = map[string]*Object{}
	}
	o := vm.newGo(charsetImpl, name)
	vm.charsets[name] = o
	return o
}

// charsetOf returns a Charset argument's canonical name.
func (t *Thread) charsetOf(o *Object) (string, *Object) {
	if o == nil {
		return "", t.npe("charset")
	}
	if s, ok := o.native.(string); ok {
		return s, nil
	}
	v, exc := t.vcall(o, "name", "()Ljava/lang/String;")
	if exc != nil {
		return "", exc
	}
	if n := canonicalCharset(jstr(v)); n != "" {
		return n, nil
	}
	return "", t.throwNew("java/nio/charset/UnsupportedCharsetException", jstr(v))
}

// lookupCharset is Charset.forName.
func (t *Thread) lookupCharset(name *Object) (string, *Object) {
	if name == nil {
		return "", t.throwNew("java/lang/IllegalArgumentException", "Null charset name")
	}
	s := GoString(name)
	if n := canonicalCharset(s); n != "" {
		return n, nil
	}
	if !legalCharsetName(s) {
		return "", t.throwNew("java/nio/charset/IllegalCharsetNameException", s)
	}
	return "", t.throwNew("java/nio/charset/UnsupportedCharsetException", s)
}

// encodingName is a charset name as the String-taking APIs accept one,
// which throw UnsupportedEncodingException for unknown ones.
func (t *Thread) encodingName(name *Object) (string, *Object) {
	if name == nil {
		return "", t.npe("charsetName")
	}
	if n := canonicalCharset(GoString(name)); n != "" {
		return n, nil
	}
	return "", t.throwNew("java/io/UnsupportedEncodingException", GoString(name))
}

// charEncoder encodes chars to bytes in a charset, a write at a time:
// a surrogate pair may span writes, and UTF-16 writes its byte order
// mark once.
type charEncoder struct {
	cs      string
	high    uint16
	started bool
}

func (e *charEncoder) encode(cs []uint16) []byte {
	if e.high != 0 {
		cs = append([]uint16{e.high}, cs...)
		e.high = 0
	}
	if n := len(cs); n > 0 && cs[n-1] >= 0xD800 && cs[n-1] <= 0xDBFF {
		e.high = cs[n-1]
		cs = cs[:n-1]
	}
	b := encodeChars(cs, e.cs, !e.started)
	if len(cs) > 0 {
		e.started = true
	}
	return b
}

// flush returns the bytes of a high surrogate left at the end.
func (e *charEncoder) flush() []byte {
	if e.high == 0 {
		return nil
	}
	e.high = 0
	return encodeChars([]uint16{0xD800}, e.cs, !e.started)
}

// encodeChars encodes chars, replacing unmappable ones with '?' as
// Java's encoders do; bom says whether UTF-16 and UTF-32 start with a
// byte order mark.
func encodeChars(cs []uint16, charset string, bom bool) []byte {
	var bs []byte
	if _, ok := sbcsTables[charset]; ok {
		for _, r := range decodeUTF16(cs) {
			b, ok := sbcsEncode(charset, r)
			if !ok {
				b = '?'
			}
			bs = append(bs, b)
		}
		return bs
	}
	switch charset {
	case "ISO-8859-1", "US-ASCII":
		top := uint16(0xFF)
		if charset == "US-ASCII" {
			top = 0x7F
		}
		for i := 0; i < len(cs); i++ {
			c := cs[i]
			if c >= 0xD800 && c <= 0xDBFF && i+1 < len(cs) && cs[i+1] >= 0xDC00 && cs[i+1] <= 0xDFFF {
				i++
				c = '?'
			} else if c > top {
				c = '?'
			}
			bs = append(bs, byte(c))
		}
	case "UTF-16", "UTF-16BE", "UTF-16LE":
		if charset == "UTF-16" && bom {
			bs = append(bs, 0xFE, 0xFF)
		}
		for _, c := range cs {
			if charset == "UTF-16LE" {
				bs = append(bs, byte(c), byte(c>>8))
			} else {
				bs = append(bs, byte(c>>8), byte(c))
			}
		}
	case "UTF-32", "UTF-32BE", "UTF-32LE":
		for _, r := range decodeUTF16(cs) {
			if charset == "UTF-32LE" {
				bs = append(bs, byte(r), byte(r>>8), byte(r>>16), byte(r>>24))
			} else {
				bs = append(bs, byte(r>>24), byte(r>>16), byte(r>>8), byte(r))
			}
		}
	default:
		bs = make([]byte, 0, len(cs))
		for _, r := range decodeUTF16(cs) {
			bs = utf8.AppendRune(bs, r)
		}
	}
	return bs
}

// decodeUTF16 decodes chars to code points, a lone surrogate as '?'.
func decodeUTF16(cs []uint16) []rune {
	rs := make([]rune, 0, len(cs))
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		switch {
		case c >= 0xD800 && c <= 0xDBFF && i+1 < len(cs) && cs[i+1] >= 0xDC00 && cs[i+1] <= 0xDFFF:
			rs = append(rs, utf16.DecodeRune(rune(c), rune(cs[i+1])))
			i++
		case c >= 0xD800 && c <= 0xDFFF:
			rs = append(rs, '?')
		default:
			rs = append(rs, rune(c))
		}
	}
	return rs
}

// charDecoder decodes bytes to chars in a charset, a read at a time: it
// keeps an incomplete sequence at the end for the next read.
type charDecoder struct {
	cs      string
	pending []byte
	started bool
}

func (d *charDecoder) decode(b []byte, eof bool) []uint16 {
	data := append(d.pending, b...)
	d.pending = nil
	if !d.started && len(data) > 0 {
		switch d.cs {
		case "UTF-16":
			if len(data) < 2 && !eof {
				d.pending = data
				return nil
			}
			d.cs = "UTF-16BE"
			if len(data) >= 2 {
				switch {
				case data[0] == 0xFE && data[1] == 0xFF:
					data = data[2:]
				case data[0] == 0xFF && data[1] == 0xFE:
					d.cs = "UTF-16LE"
					data = data[2:]
				}
			}
		case "UTF-32":
			d.cs = "UTF-32BE"
		}
		d.started = true
	}
	cut := len(data)
	if !eof {
		switch d.cs {
		case "UTF-16BE", "UTF-16LE":
			cut &^= 1
		case "UTF-32BE", "UTF-32LE":
			cut &^= 3
		case "UTF-8":
			for i := len(data) - 1; i >= 0 && i >= len(data)-3; i-- {
				if utf8.RuneStart(data[i]) {
					if !utf8.FullRune(data[i:]) {
						cut = i
					}
					break
				}
			}
		}
	}
	d.pending = append([]byte(nil), data[cut:]...)
	return decodeIn(data[:cut], d.cs)
}

// decodeIn decodes bytes in a charset, malformed input as U+FFFD.
func decodeIn(bs []byte, charset string) []uint16 {
	if tab := sbcsTables[charset]; tab != nil {
		cs := make([]uint16, len(bs))
		for i, x := range bs {
			cs[i] = sbcsDecode(tab, x)
		}
		return cs
	}
	switch charset {
	case "ISO-8859-1", "US-ASCII":
		cs := make([]uint16, len(bs))
		for i, x := range bs {
			if charset == "US-ASCII" && x > 0x7F {
				cs[i] = 0xFFFD
			} else {
				cs[i] = uint16(x)
			}
		}
		return cs
	case "UTF-16", "UTF-16BE", "UTF-16LE":
		le := charset == "UTF-16LE"
		if charset == "UTF-16" && len(bs) >= 2 {
			switch {
			case bs[0] == 0xFE && bs[1] == 0xFF:
				bs = bs[2:]
			case bs[0] == 0xFF && bs[1] == 0xFE:
				bs, le = bs[2:], true
			}
		}
		cs := make([]uint16, 0, len(bs)/2+1)
		for i := 0; i+1 < len(bs); i += 2 {
			if le {
				cs = append(cs, uint16(bs[i])|uint16(bs[i+1])<<8)
			} else {
				cs = append(cs, uint16(bs[i])<<8|uint16(bs[i+1]))
			}
		}
		if len(bs)%2 == 1 {
			cs = append(cs, 0xFFFD)
		}
		return cs
	case "UTF-32", "UTF-32BE", "UTF-32LE":
		var cs []uint16
		for i := 0; i+3 < len(bs); i += 4 {
			var r rune
			if charset == "UTF-32LE" {
				r = rune(bs[i]) | rune(bs[i+1])<<8 | rune(bs[i+2])<<16 | rune(bs[i+3])<<24
			} else {
				r = rune(bs[i])<<24 | rune(bs[i+1])<<16 | rune(bs[i+2])<<8 | rune(bs[i+3])
			}
			if r > utf8.MaxRune || r >= 0xD800 && r <= 0xDFFF {
				r = 0xFFFD
			}
			cs = appendUTF16(cs, r)
		}
		if len(bs)%4 != 0 {
			cs = append(cs, 0xFFFD)
		}
		return cs
	}
	cs := make([]uint16, 0, len(bs))
	for len(bs) > 0 {
		r, n := utf8.DecodeRune(bs)
		bs = bs[n:]
		cs = appendUTF16(cs, r)
	}
	return cs
}

func appendUTF16(cs []uint16, r rune) []uint16 {
	if r >= 0x10000 {
		a, b := utf16.EncodeRune(r)
		return append(cs, uint16(a), uint16(b))
	}
	return append(cs, uint16(r))
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const cs = "java/nio/charset/Charset"
	const csD = "Ljava/nio/charset/Charset;"
	name := func(a []Value) string { s, _ := a[0].R.native.(string); return s }
	defGoClass(charsetImpl, cs, nil,
		"newDecoder()Ljava/nio/charset/CharsetDecoder;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newCoder(a[0].R, true) }),
		"newEncoder()Ljava/nio/charset/CharsetEncoder;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newCoder(a[0].R, false) }),
		"contains("+csD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			switch name(a) {
			case "US-ASCII":
				return Bool(o == "US-ASCII"), nil
			case "ISO-8859-1":
				return Bool(o == "US-ASCII" || o == "ISO-8859-1"), nil
			}
			if sbcsTables[name(a)] != nil {
				return Bool(o == "US-ASCII" || o == name(a)), nil
			}
			return Bool(true), nil
		}),
	)
	reg(cs,
		"forName(Ljava/lang/String;)"+csD, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.lookupCharset(a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.charset(n)), nil
		}),
		"forName(Ljava/lang/String;"+csD+")"+csD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Null charset name")
			}
			if n := canonicalCharset(jstr(a[0])); n != "" {
				return Ref(t.vm.charset(n)), nil
			}
			if !legalCharsetName(jstr(a[0])) {
				return void, t.throwNew("java/nio/charset/IllegalCharsetNameException", jstr(a[0]))
			}
			return a[1], nil
		}),
		"isSupported(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Null charset name")
			}
			if canonicalCharset(jstr(a[0])) != "" {
				return Bool(true), nil
			}
			if !legalCharsetName(jstr(a[0])) {
				return void, t.throwNew("java/nio/charset/IllegalCharsetNameException", jstr(a[0]))
			}
			return Bool(false), nil
		}),
		"defaultCharset()"+csD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.charset("UTF-8")), nil }),
		"<init>(Ljava/lang/String;[Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if !legalCharsetName(jstr(a[1])) {
				return void, t.throwNew("java/nio/charset/IllegalCharsetNameException", jstr(a[1]))
			}
			a[0].R.native = jstr(a[1])
			return void, nil
		}),
		"name()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(name(a)), nil }),
		"displayName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(name(a)), nil }),
		"displayName(Ljava/util/Locale;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(name(a)), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(name(a)), nil }),
		"isRegistered()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"canEncode()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(stringHash(toUTF16(name(a)))), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeOrNil().(string)
			return Bool(ok && a[1].R.class.isSubclassOfName(cs) && o == name(a)), nil
		}),
		"compareTo("+csD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			return Int(int32(strings.Compare(strings.ToLower(name(a)), strings.ToLower(o)))), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			return Int(int32(strings.Compare(strings.ToLower(name(a)), strings.ToLower(o)))), nil
		}),
	)
	clinits["java/nio/charset/StandardCharsets"] = func(t *Thread, c *Class) *Object {
		for f, n := range map[string]string{"UTF_8": "UTF-8", "US_ASCII": "US-ASCII", "ISO_8859_1": "ISO-8859-1", "UTF_16": "UTF-16", "UTF_16BE": "UTF-16BE", "UTF_16LE": "UTF-16LE"} {
			setStatic(c, f, Ref(t.vm.charset(n)))
		}
		return nil
	}

	// The String and byte stream members that take a Charset.
	reg("java/lang/String",
		"getBytes("+csD+")[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newByteArray(int8sOf(encodeChars(chars(a[0].R), n, true))), nil
		}),
		"getBytes(Ljava/lang/String;)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.encodingName(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.newByteArray(int8sOf(encodeChars(chars(a[0].R), n, true))), nil
		}),
		"<init>([B"+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.charsetOf(a[2].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, 0, int32(a[1].R.ArrayLength()))
			if exc != nil {
				return void, exc
			}
			a[0].R.native = decodeIn(bytesOf8(b), n)
			return void, nil
		}),
		"<init>([BII"+csD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.charsetOf(a[4].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			a[0].R.native = decodeIn(bytesOf8(b), n)
			return void, nil
		}),
		"<init>([BLjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.encodingName(a[2].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, 0, int32(a[1].R.ArrayLength()))
			if exc != nil {
				return void, exc
			}
			a[0].R.native = decodeIn(bytesOf8(b), n)
			return void, nil
		}),
		"<init>([BIILjava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.encodingName(a[4].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			a[0].R.native = decodeIn(bytesOf8(b), n)
			return void, nil
		}),
	)
	reg("java/io/ByteArrayOutputStream",
		"toString("+csD+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return void, exc
			}
			s, _ := a[0].R.native.(*byteSink)
			if s == nil {
				return t.str(""), nil
			}
			return Ref(t.vm.NewStringUTF16(decodeIn(s.b, n))), nil
		}),
	)
}
