package vm

import (
	"strconv"
	"strings"
)

// This file has java.nio.charset's CharsetDecoder, CharsetEncoder and
// CodingErrorAction, and java.net's URLEncoder and URLDecoder. The
// decoding and encoding over buffers is in natives_coding.go.

const (
	decoderImpl = "sun/nio/cs/StandardDecoder"
	encoderImpl = "sun/nio/cs/StandardEncoder"
)

// coder is the payload of a CharsetDecoder or CharsetEncoder.
type coder struct {
	cs                    *Object // the Charset
	malformed, unmappable *Object // CodingErrorActions
	replacement           Value   // a String or a byte[]
	eff                   string  // the charset decoding found: UTF-16BE for UTF-16 ...
	marked                bool    // whether UTF-16's byte order mark is written
}

// coderRates returns a charset's average and maximum units per input
// unit, for a decoder or an encoder.
func coderRates(cs string, decode bool) (float32, float32) {
	switch cs {
	case "UTF-8":
		if decode {
			return 1, 1
		}
		return 1.1, 3
	case "UTF-16":
		if decode {
			return 0.5, 1
		}
		return 2, 4
	case "UTF-16BE", "UTF-16LE":
		if decode {
			return 0.5, 1
		}
		return 2, 2
	case "UTF-32", "UTF-32BE", "UTF-32LE":
		if decode {
			return 0.25, 1
		}
		return 4, 4
	}
	return 1, 1
}

// newCoder makes the decoder or encoder of a Charset.
func (t *Thread) newCoder(cs *Object, decode bool) (Value, *Object) {
	report := t.vm.mustLoad("java/nio/charset/CodingErrorAction").GetStatic("REPORT").R
	c := &coder{cs: cs, malformed: report, unmappable: report}
	impl := encoderImpl
	if decode {
		impl = decoderImpl
		c.replacement = t.str("�")
	} else {
		c.replacement = t.newByteArray([]int8{'?'})
	}
	return Ref(t.vm.newGo(impl, c)), nil
}

// canEncode reports whether a charset can encode chars, which must not
// hold unpaired surrogates.
func canEncode(cs string, chars []uint16) bool {
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		switch {
		case cs == "US-ASCII" && c >= 0x80, cs == "ISO-8859-1" && c >= 0x100:
			return false
		case sbcsTables[cs] != nil && c >= 0x80 && (c < 0xD800 || c > 0xDFFF):
			if _, ok := sbcsEncode(cs, rune(c)); !ok {
				return false
			}
		case c >= 0xD800 && c <= 0xDBFF:
			if i+1 >= len(chars) || chars[i+1] < 0xDC00 || chars[i+1] > 0xDFFF {
				return false
			}
			i++
		case c >= 0xDC00 && c <= 0xDFFF:
			return false
		}
	}
	return true
}

// urlEncode is URLEncoder.encode.
func urlEncode(s []uint16, cs string) string {
	const hex = "0123456789ABCDEF"
	safe := func(c uint16) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '.' || c == '-' || c == '*' || c == '_'
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case safe(c):
			b.WriteByte(byte(c))
			i++
		case c == ' ':
			b.WriteByte('+')
			i++
		default:
			j := i
			for j < len(s) && !safe(s[j]) && s[j] != ' ' {
				j++
			}
			for _, x := range encodeChars(s[i:j], cs, false) {
				b.WriteByte('%')
				b.WriteByte(hex[x>>4])
				b.WriteByte(hex[x&15])
			}
			i = j
		}
	}
	return b.String()
}

// urlDecode is URLDecoder.decode.
func (t *Thread) urlDecode(s []uint16, cs string) (Value, *Object) {
	out := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		switch c := s[i]; c {
		case '+':
			out = append(out, ' ')
			i++
		case '%':
			var bs []byte
			for i+2 < len(s) && s[i] == '%' {
				h := string(utf16Runes(s[i+1 : i+3]))
				v, err := strconv.ParseInt(h, 16, 32)
				if err != nil {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException",
						`URLDecoder: Illegal hex characters in escape (%) pattern - For input string: "`+h+`" under radix 16`)
				}
				if v < 0 {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException",
						"URLDecoder: Illegal hex characters in escape (%) pattern - negative value")
				}
				bs = append(bs, byte(v))
				i += 3
			}
			if i < len(s) && s[i] == '%' {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "URLDecoder: Incomplete trailing escape (%) pattern")
			}
			out = append(out, decodeIn(bs, cs)...)
		default:
			out = append(out, c)
			i++
		}
	}
	return Ref(t.vm.NewStringUTF16(out)), nil
}

// utf16Runes returns chars as runes, one each.
func utf16Runes(cs []uint16) []rune {
	rs := make([]rune, len(cs))
	for i, c := range cs {
		rs[i] = rune(c)
	}
	return rs
}

func init() {
	const cea = "java/nio/charset/CodingErrorAction"
	const ceaD = "L" + cea + ";"
	const csD = "Ljava/nio/charset/Charset;"
	clinits[cea] = func(t *Thread, c *Class) *Object {
		for _, n := range []string{"IGNORE", "REPLACE", "REPORT"} {
			o := t.vm.alloc(c)
			o.native = n
			setStatic(c, n, Ref(o))
		}
		return nil
	}
	reg(cea, "toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
		return t.str(a[0].R.native.(string)), nil
	}))

	co := func(a []Value) *coder { return a[0].R.native.(*coder) }
	csName := func(t *Thread, a []Value) string { n, _ := t.charsetOf(co(a).cs); return n }
	unsupported := nat(func(t *Thread, a []Value) (Value, *Object) {
		return Value{}, t.throwNew("java/lang/UnsupportedOperationException", "")
	})
	noop := nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil })
	for _, k := range []struct {
		class  string
		decode bool
	}{{"java/nio/charset/CharsetDecoder", true}, {"java/nio/charset/CharsetEncoder", false}} {
		self := "L" + k.class + ";"
		decode := k.decode
		repD := "[B"
		units := "BytesPerChar"
		if decode {
			repD = "Ljava/lang/String;"
			units = "CharsPerByte"
		}
		setAction := func(set func(c *coder, v *Object)) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Null action")
				}
				set(co(a), a[1].R)
				return a[0], nil
			})
		}
		reg(k.class,
			"<init>("+csD+"FF)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				v, exc := t.newCoder(a[1].R, decode)
				if exc != nil {
					return void, exc
				}
				a[0].R.native = v.R.native
				return void, nil
			}),
			"charset()"+csD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(co(a).cs), nil }),
			"replacement()"+repD, nat(func(t *Thread, a []Value) (Value, *Object) {
				r := co(a).replacement
				if !decode {
					return Ref(cloneObject(r.R)), nil
				}
				return r, nil
			}),
			"replaceWith("+repD+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Null replacement")
				}
				if decode {
					co(a).replacement = a[1]
				} else {
					co(a).replacement = Ref(cloneObject(a[1].R))
				}
				return a[0], nil
			}),
			"implReplaceWith("+repD+")V", noop,
			"malformedInputAction()"+ceaD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(co(a).malformed), nil }),
			"onMalformedInput("+ceaD+")"+self, setAction(func(c *coder, v *Object) { c.malformed = v }),
			"implOnMalformedInput("+ceaD+")V", noop,
			"unmappableCharacterAction()"+ceaD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(co(a).unmappable), nil }),
			"onUnmappableCharacter("+ceaD+")"+self, setAction(func(c *coder, v *Object) { c.unmappable = v }),
			"implOnUnmappableCharacter("+ceaD+")V", noop,
			"average"+units+"()F", nat(func(t *Thread, a []Value) (Value, *Object) {
				avg, _ := coderRates(csName(t, a), decode)
				return Float(avg), nil
			}),
			"max"+units+"()F", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, max := coderRates(csName(t, a), decode)
				return Float(max), nil
			}),
			"reset()"+self, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
			"implReset()V", noop,
		)
		if decode {
			reg(k.class,
				"isAutoDetecting()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
				"isCharsetDetected()Z", unsupported,
				"detectedCharset()"+csD, unsupported,
			)
		} else {
			reg(k.class,
				"isLegalReplacement([B)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
				"canEncode(C)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
					return Bool(canEncode(csName(t, a), []uint16{uint16(a[1].I())})), nil
				}),
				"canEncode(Ljava/lang/CharSequence;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
					s, exc := t.toString(a[1].R)
					if exc != nil {
						return Value{}, exc
					}
					return Bool(canEncode(csName(t, a), toUTF16(s))), nil
				}),
			)
		}
	}

	// The readers and writers over a coder use its charset.
	viaCharset := func(class, desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			m := t.vm.mustLoad(class).DeclaredMethod("<init>", desc)
			return t.Invoke(m, a[0], a[1], Ref(a[2].R.native.(*coder).cs))
		})
	}
	reg("java/io/InputStreamReader", "<init>(Ljava/io/InputStream;Ljava/nio/charset/CharsetDecoder;)V",
		viaCharset("java/io/InputStreamReader", "(Ljava/io/InputStream;"+csD+")V"))
	reg("java/io/OutputStreamWriter", "<init>(Ljava/io/OutputStream;Ljava/nio/charset/CharsetEncoder;)V",
		viaCharset("java/io/OutputStreamWriter", "(Ljava/io/OutputStream;"+csD+")V"))

	str := func(t *Thread, v Value) ([]uint16, *Object) {
		if v.R == nil {
			return nil, t.npe("")
		}
		return v.R.native.([]uint16), nil
	}
	reg("java/net/URLEncoder",
		"encode(Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.str(urlEncode(s, "UTF-8")), nil
		}),
		"encode(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.encodingName(a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.str(urlEncode(s, cs)), nil
		}),
		"encode(Ljava/lang/String;"+csD+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.str(urlEncode(s, cs)), nil
		}),
	)
	reg("java/net/URLDecoder",
		"decode(Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.urlDecode(s, "UTF-8")
		}),
		"decode(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R != nil && GoString(a[1].R) == "" {
				return Value{}, t.throwNew("java/io/UnsupportedEncodingException", "URLDecoder: empty string enc parameter")
			}
			cs, exc := t.encodingName(a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.urlDecode(s, cs)
		}),
		"decode(Ljava/lang/String;"+csD+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := t.charsetOf(a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			s, exc := str(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			return t.urlDecode(s, cs)
		}),
	)
}
