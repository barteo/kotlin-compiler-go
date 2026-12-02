package vm

import (
	"unicode/utf16"
	"unicode/utf8"
)

// Decoding and encoding over java.nio buffers: CharsetDecoder.decode,
// CharsetEncoder.encode, Charset.decode/encode and CoderResult. The
// coders step a char at a time, so they stop where the JDK's do on
// overflow, underflow and malformed or unmappable input.

const coderResult = "java/nio/charset/CoderResult"

// coderRes is a CoderResult's payload: kind is U(nderflow), O(verflow),
// M(alformed) or X (unmappable).
type coderRes struct {
	kind byte
	n    int
}

func (t *Thread) coderResult(kind byte, n int) (*Object, *Object) {
	switch kind {
	case 'U':
		return t.staticRef(coderResult, "UNDERFLOW")
	case 'O':
		return t.staticRef(coderResult, "OVERFLOW")
	}
	return t.vm.newGoOf(coderResult, &coderRes{kind, n}), nil
}

// codingExc returns a MalformedInputException or an
// UnmappableCharacterException of an input length.
func (t *Thread) codingExc(malformed bool, n int) *Object {
	class := "java/nio/charset/UnmappableCharacterException"
	if malformed {
		class = "java/nio/charset/MalformedInputException"
	}
	o := t.newThrowable(class, nil, nil)
	throwableOf(o).extra = n
	return o
}

// decodeStep decodes the first char of bs: the chars it makes and the
// bytes it takes, or bad > 0 for that many malformed bytes, or need if
// bs ends inside a char.
func decodeStep(cs string, bs []byte) (out []uint16, n, bad int, need bool) {
	if tab := sbcsTables[cs]; tab != nil {
		if c := sbcsDecode(tab, bs[0]); c != 0xFFFD {
			return []uint16{c}, 1, 0, false
		}
		return nil, 0, 1, false
	}
	switch cs {
	case "ISO-8859-1":
		return []uint16{uint16(bs[0])}, 1, 0, false
	case "US-ASCII":
		if bs[0] >= 0x80 {
			return nil, 0, 1, false
		}
		return []uint16{uint16(bs[0])}, 1, 0, false
	case "UTF-16BE", "UTF-16LE":
		le := cs == "UTF-16LE"
		unit := func(i int) uint16 {
			if le {
				return uint16(bs[i]) | uint16(bs[i+1])<<8
			}
			return uint16(bs[i])<<8 | uint16(bs[i+1])
		}
		if len(bs) < 2 {
			return nil, 0, 0, true
		}
		c := unit(0)
		switch {
		case c >= 0xD800 && c <= 0xDBFF:
			if len(bs) < 4 {
				return nil, 0, 0, true
			}
			if d := unit(2); d >= 0xDC00 && d <= 0xDFFF {
				return []uint16{c, d}, 4, 0, false
			}
			return nil, 0, 2, false
		case c >= 0xDC00 && c <= 0xDFFF:
			return nil, 0, 2, false
		}
		return []uint16{c}, 2, 0, false
	case "UTF-32BE", "UTF-32LE":
		if len(bs) < 4 {
			return nil, 0, 0, true
		}
		var r rune
		if cs == "UTF-32LE" {
			r = rune(bs[0]) | rune(bs[1])<<8 | rune(bs[2])<<16 | rune(bs[3])<<24
		} else {
			r = rune(bs[0])<<24 | rune(bs[1])<<16 | rune(bs[2])<<8 | rune(bs[3])
		}
		if r < 0 || r > utf8.MaxRune || r >= 0xD800 && r <= 0xDFFF {
			return nil, 0, 4, false
		}
		return appendUTF16(nil, r), 4, 0, false
	}
	if !utf8.FullRune(bs) {
		return nil, 0, 0, true
	}
	r, size := utf8.DecodeRune(bs)
	if r == utf8.RuneError && size <= 1 {
		return nil, 0, 1, false
	}
	return appendUTF16(nil, r), size, 0, false
}

// encodeStep encodes the first char (or surrogate pair) of cs: the
// bytes it makes and the chars it takes, or bad > 0 for that many
// malformed (or, if unmappable, unmappable) chars, or need if cs ends
// in a high surrogate.
func encodeStep(charset string, cs []uint16) (out []byte, n, bad int, unmappable, need bool) {
	c := cs[0]
	r, n := rune(c), 1
	switch {
	case c >= 0xD800 && c <= 0xDBFF:
		if len(cs) < 2 {
			return nil, 0, 0, false, true
		}
		if d := cs[1]; d >= 0xDC00 && d <= 0xDFFF {
			r, n = utf16.DecodeRune(rune(c), rune(d)), 2
		} else {
			return nil, 0, 1, false, false
		}
	case c >= 0xDC00 && c <= 0xDFFF:
		return nil, 0, 1, false, false
	}
	if sbcsTables[charset] != nil {
		if b, ok := sbcsEncode(charset, r); ok {
			return []byte{b}, n, 0, false, false
		}
		return nil, 0, n, true, false
	}
	switch charset {
	case "US-ASCII":
		if r >= 0x80 {
			return nil, 0, n, true, false
		}
		return []byte{byte(r)}, n, 0, false, false
	case "ISO-8859-1":
		if r >= 0x100 {
			return nil, 0, n, true, false
		}
		return []byte{byte(r)}, n, 0, false, false
	case "UTF-16", "UTF-16BE", "UTF-16LE", "UTF-32", "UTF-32BE", "UTF-32LE":
		return encodeChars(cs[:n], charset, false), n, 0, false, false
	}
	return utf8.AppendRune(nil, r), n, 0, false, false
}

// peek returns up to n of a ByteBuffer's remaining bytes.
func (b *nbuf) peek(n int) []byte {
	n = min(n, b.rem())
	bs := make([]byte, n)
	for i := range bs {
		bs[i] = byte(b.at(b.pos + i).I())
	}
	return bs
}

func (b *nbuf) peekChars(n int) []uint16 {
	n = min(n, b.rem())
	cs := make([]uint16, n)
	for i := range cs {
		cs[i] = uint16(b.at(b.pos + i).I())
	}
	return cs
}

// action returns a CodingErrorAction's name.
func action(o *Object) string {
	s, _ := o.nativeOrNil().(string)
	return s
}

// decodeLoop decodes from in to out as CharsetDecoder.decode(in, out,
// endOfInput) does, returning the CoderResult.
func (t *Thread) decodeLoop(c *coder, cs string, in, out *nbuf, eof bool) (*Object, *Object) {
	if c.eff == "" {
		switch cs {
		case "UTF-16", "UTF-32":
			w := 2
			if cs == "UTF-32" {
				w = 4
			}
			if in.rem() < w && !eof {
				return t.coderResult('U', 0)
			}
			bs := in.peek(w)
			c.eff = cs + "BE"
			switch {
			case w == 2 && len(bs) == 2 && bs[0] == 0xFE && bs[1] == 0xFF:
				in.pos += 2
			case w == 2 && len(bs) == 2 && bs[0] == 0xFF && bs[1] == 0xFE:
				c.eff, in.pos = "UTF-16LE", in.pos+2
			case w == 4 && len(bs) == 4 && bs[0] == 0 && bs[1] == 0 && bs[2] == 0xFE && bs[3] == 0xFF:
				in.pos += 4
			case w == 4 && len(bs) == 4 && bs[0] == 0xFF && bs[1] == 0xFE && bs[2] == 0 && bs[3] == 0:
				c.eff, in.pos = "UTF-32LE", in.pos+4
			}
		default:
			c.eff = cs
		}
	}
	rep := chars(c.replacement.R)
	for in.rem() > 0 {
		units, n, bad, need := decodeStep(c.eff, in.peek(4))
		if need {
			if !eof {
				return t.coderResult('U', 0)
			}
			bad = in.rem()
		}
		if bad > 0 {
			switch action(c.malformed) {
			case "REPLACE":
				if out.rem() < len(rep) {
					return t.coderResult('O', 0)
				}
				for i, r := range rep {
					out.set(out.pos+i, Int(int32(r)))
				}
				out.pos += len(rep)
			case "IGNORE":
			default:
				return t.coderResult('M', bad)
			}
			in.pos += bad
			continue
		}
		if out.ro {
			return nil, t.readOnly()
		}
		if out.rem() < len(units) {
			return t.coderResult('O', 0)
		}
		for i, u := range units {
			out.set(out.pos+i, Int(int32(u)))
		}
		out.pos += len(units)
		in.pos += n
	}
	return t.coderResult('U', 0)
}

// encodeLoop encodes from in to out as CharsetEncoder.encode(in, out,
// endOfInput) does.
func (t *Thread) encodeLoop(c *coder, cs string, in, out *nbuf, eof bool) (*Object, *Object) {
	rep := c.replacement.R.native.([]int8)
	for in.rem() > 0 {
		bs, n, bad, unmappable, need := encodeStep(cs, in.peekChars(2))
		if need {
			if !eof {
				return t.coderResult('U', 0)
			}
			bad = in.rem()
		}
		if bad > 0 {
			act := c.malformed
			if unmappable {
				act = c.unmappable
			}
			switch action(act) {
			case "REPLACE":
				if out.rem() < len(rep) {
					return t.coderResult('O', 0)
				}
				for i, r := range rep {
					out.set(out.pos+i, Int(int32(r)))
				}
				out.pos += len(rep)
			case "IGNORE":
			default:
				if unmappable {
					return t.coderResult('X', bad)
				}
				return t.coderResult('M', bad)
			}
			in.pos += bad
			continue
		}
		if cs == "UTF-16" && !c.marked {
			bs = append([]byte{0xFE, 0xFF}, bs...)
		}
		if out.ro {
			return nil, t.readOnly()
		}
		if out.rem() < len(bs) {
			return t.coderResult('O', 0)
		}
		for i, x := range bs {
			out.set(out.pos+i, Int(int32(int8(x))))
		}
		c.marked = true
		out.pos += len(bs)
		in.pos += n
	}
	return t.coderResult('U', 0)
}

// codeAll is CharsetDecoder.decode(ByteBuffer) and
// CharsetEncoder.encode(CharBuffer): the whole input into a new buffer,
// grown as the JDK grows it.
func (t *Thread) codeAll(c *coder, in *nbuf, decode bool) (Value, *Object) {
	cs, exc := t.charsetOf(c.cs)
	if exc != nil {
		return void, exc
	}
	avg, _ := coderRates(cs, decode)
	k := byte('B')
	if decode {
		k = 'C'
	}
	n := int(float32(in.rem()) * avg)
	out := t.allocBuf(k, n)
	if n == 0 && in.rem() == 0 {
		return t.newBuf(out), nil
	}
	c.eff, c.marked = "", false
	for {
		var r *Object
		if in.rem() > 0 {
			if decode {
				r, exc = t.decodeLoop(c, cs, in, out, true)
			} else {
				r, exc = t.encodeLoop(c, cs, in, out, true)
			}
			if exc != nil {
				return void, exc
			}
		} else if r, exc = t.coderResult('U', 0); exc != nil {
			return void, exc
		}
		res := r.native.(*coderRes)
		if res.kind == 'U' {
			break
		}
		if res.kind == 'O' {
			n = 2*n + 1
			o := t.allocBuf(k, n)
			for i := 0; i < out.pos; i++ {
				o.set(i, out.at(i))
			}
			o.pos = out.pos
			out = o
			continue
		}
		return void, t.codingExc(res.kind == 'M', res.n)
	}
	out.lim, out.pos = out.pos, 0
	return t.newBuf(out), nil
}

// replacingCoder returns a coder of a charset that replaces malformed
// and unmappable input, as Charset.decode and encode use.
func (t *Thread) replacingCoder(cs *Object, decode bool) (*coder, *Object) {
	v, exc := t.newCoder(cs, decode)
	if exc != nil {
		return nil, exc
	}
	rep, exc := t.staticRef("java/nio/charset/CodingErrorAction", "REPLACE")
	if exc != nil {
		return nil, exc
	}
	c := v.R.native.(*coder)
	c.malformed, c.unmappable = rep, rep
	return c, nil
}

func regCoding(nat func(func(*Thread, []Value) (Value, *Object)) Native) {
	clinits[coderResult] = func(t *Thread, c *Class) *Object {
		for _, f := range []struct {
			name string
			kind byte
		}{{"UNDERFLOW", 'U'}, {"OVERFLOW", 'O'}} {
			o := t.vm.alloc(c)
			o.native = &coderRes{kind: f.kind}
			setStatic(c, f.name, Ref(o))
		}
		return nil
	}
	cr := func(a []Value) *coderRes { return a[0].R.native.(*coderRes) }
	is := func(k byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cr(a).kind == k), nil })
	}
	forLength := func(k byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].I() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Non-positive length")
			}
			o, exc := t.coderResult(k, int(a[0].I()))
			return Ref(o), exc
		})
	}
	reg(coderResult,
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := cr(a)
			switch r.kind {
			case 'U':
				return t.str("UNDERFLOW"), nil
			case 'O':
				return t.str("OVERFLOW"), nil
			case 'M':
				return t.str("MALFORMED[" + itoa(r.n) + "]"), nil
			}
			return t.str("UNMAPPABLE[" + itoa(r.n) + "]"), nil
		}),
		"isUnderflow()Z", is('U'),
		"isOverflow()Z", is('O'),
		"isMalformed()Z", is('M'),
		"isUnmappable()Z", is('X'),
		"isError()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(cr(a).kind == 'M' || cr(a).kind == 'X'), nil }),
		"length()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := cr(a)
			if r.kind != 'M' && r.kind != 'X' {
				return void, t.throwNew("java/lang/UnsupportedOperationException", "")
			}
			return Int(int32(r.n)), nil
		}),
		"malformedForLength(I)Ljava/nio/charset/CoderResult;", forLength('M'),
		"unmappableForLength(I)Ljava/nio/charset/CoderResult;", forLength('X'),
		"throwException()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			switch r := cr(a); r.kind {
			case 'U':
				return void, t.underflow()
			case 'O':
				return void, t.overflow()
			default:
				return void, t.codingExc(r.kind == 'M', r.n)
			}
		}),
	)
	for _, class := range []string{"java/nio/charset/MalformedInputException", "java/nio/charset/UnmappableCharacterException"} {
		reg(class,
			"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				throwableOf(a[0].R).extra = int(a[1].I())
				t.fillInStackTrace(a[0].R)
				return void, nil
			}),
			"getInputLength()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				n, _ := throwableOf(a[0].R).extra.(int)
				return Int(int32(n)), nil
			}),
			"getMessage()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				n, _ := throwableOf(a[0].R).extra.(int)
				return t.str("Input length = " + itoa(n)), nil
			}),
		)
	}

	co := func(a []Value) *coder { return a[0].R.native.(*coder) }
	const (
		bbD = "Ljava/nio/ByteBuffer;"
		cbD = "Ljava/nio/CharBuffer;"
		crD = "Ljava/nio/charset/CoderResult;"
	)
	loop := func(decode, endArg bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			out, exc := t.bufArg(a[2])
			if exc != nil {
				return void, exc
			}
			c := co(a)
			cs, exc := t.charsetOf(c.cs)
			if exc != nil {
				return void, exc
			}
			eof := endArg && a[3].Z()
			var r *Object
			if decode {
				r, exc = t.decodeLoop(c, cs, in, out, eof)
			} else {
				r, exc = t.encodeLoop(c, cs, in, out, eof)
			}
			return Ref(r), exc
		})
	}
	underflow := nat(func(t *Thread, a []Value) (Value, *Object) {
		o, exc := t.coderResult('U', 0)
		return Ref(o), exc
	})
	reset := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := co(a)
		c.eff, c.marked = "", false
		return a[0], nil
	})
	reg("java/nio/charset/CharsetDecoder",
		"decode("+bbD+cbD+"Z)"+crD, loop(true, true),
		"decode("+bbD+")"+cbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			return t.codeAll(co(a), in, true)
		}),
		"flush("+cbD+")"+crD, underflow,
		"implFlush("+cbD+")"+crD, underflow,
		"reset()Ljava/nio/charset/CharsetDecoder;", reset,
	)
	reg("java/nio/charset/CharsetEncoder",
		"encode("+cbD+bbD+"Z)"+crD, loop(false, true),
		"encode("+cbD+")"+bbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			in, exc := t.bufArg(a[1])
			if exc != nil {
				return void, exc
			}
			return t.codeAll(co(a), in, false)
		}),
		"flush("+bbD+")"+crD, underflow,
		"implFlush("+bbD+")"+crD, underflow,
		"reset()Ljava/nio/charset/CharsetEncoder;", reset,
	)
	decodeLoopN := loop(true, false)
	encodeLoopN := loop(false, false)
	defGoClass(decoderImpl, "java/nio/charset/CharsetDecoder", nil,
		"decodeLoop("+bbD+cbD+")"+crD, decodeLoopN)
	defGoClass(encoderImpl, "java/nio/charset/CharsetEncoder", nil,
		"encodeLoop("+cbD+bbD+")"+crD, encodeLoopN)

	charsetCode := func(decode bool, str bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			c, exc := t.replacingCoder(a[0].R, decode)
			if exc != nil {
				return void, exc
			}
			var in *nbuf
			if str {
				if a[1].R == nil {
					return void, t.npe("")
				}
				cs := chars(a[1].R)
				in = &nbuf{kind: 'C', str: cs, lim: len(cs), cap: len(cs), mark: -1, ro: true}
			} else if in, exc = t.bufArg(a[1]); exc != nil {
				return void, exc
			}
			return t.codeAll(c, in, decode)
		})
	}
	reg("java/nio/charset/Charset",
		"decode("+bbD+")"+cbD, charsetCode(true, false),
		"encode("+cbD+")"+bbD, charsetCode(false, false),
		"encode(Ljava/lang/String;)"+bbD, charsetCode(false, true),
	)
}
