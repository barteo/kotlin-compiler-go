package vm

import (
	"math/bits"
	"strconv"
	"strings"
)

// This file has java.util's Base64, StringTokenizer and EnumSet.

const (
	b64Std = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	b64URL = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
)

// b64enc is a Base64.Encoder's payload.
type b64enc struct {
	url     bool
	lineMax int // 0: no lines
	sep     []byte
	pad     bool
}

func (e *b64enc) encode(src []byte) []byte {
	alpha := b64Std
	if e.url {
		alpha = b64URL
	}
	var out []byte
	line := 0
	emit := func(c byte) {
		if e.lineMax > 0 && line == e.lineMax {
			out = append(out, e.sep...)
			line = 0
		}
		out = append(out, c)
		line++
	}
	i := 0
	for ; i+3 <= len(src); i += 3 {
		v := uint(src[i])<<16 | uint(src[i+1])<<8 | uint(src[i+2])
		emit(alpha[v>>18&63])
		emit(alpha[v>>12&63])
		emit(alpha[v>>6&63])
		emit(alpha[v&63])
	}
	switch len(src) - i {
	case 1:
		v := uint(src[i]) << 16
		emit(alpha[v>>18&63])
		emit(alpha[v>>12&63])
		if e.pad {
			emit('=')
			emit('=')
		}
	case 2:
		v := uint(src[i])<<16 | uint(src[i+1])<<8
		emit(alpha[v>>18&63])
		emit(alpha[v>>12&63])
		emit(alpha[v>>6&63])
		if e.pad {
			emit('=')
		}
	}
	return out
}

// b64dec is a Base64.Decoder's payload.
type b64dec struct{ url, mime bool }

// decode is the JDK's Decoder.decode0: the bytes, or an IAE message.
func (d *b64dec) decode(src []byte) ([]byte, string) {
	var tab [256]int
	for i := range tab {
		tab[i] = -1
	}
	alpha := b64Std
	if d.url {
		alpha = b64URL
	}
	for i := 0; i < 64; i++ {
		tab[alpha[i]] = i
	}
	tab['='] = -2
	var dst []byte
	sp, sl := 0, len(src)
	bitsV, shift := 0, 18
	for sp < sl {
		b := tab[src[sp]]
		sp++
		if b < 0 {
			if b == -2 {
				if shift == 6 && (sp == sl || func() bool { c := src[sp]; sp++; return c != '=' }()) || shift == 18 {
					return nil, "Input byte array has wrong 4-byte ending unit"
				}
				break
			}
			if d.mime {
				continue
			}
			return nil, "Illegal base64 character " + strconv.FormatInt(int64(int8(src[sp-1])), 16)
		}
		bitsV |= b << shift
		shift -= 6
		if shift < 0 {
			dst = append(dst, byte(bitsV>>16), byte(bitsV>>8), byte(bitsV))
			shift, bitsV = 18, 0
		}
	}
	switch shift {
	case 6:
		dst = append(dst, byte(bitsV>>16))
	case 0:
		dst = append(dst, byte(bitsV>>16), byte(bitsV>>8))
	case 12:
		return nil, "Last unit does not have enough valid bits"
	}
	for sp < sl {
		if d.mime && tab[src[sp]] < 0 {
			sp++
			continue
		}
		return nil, "Input byte array has incorrect ending byte at " + strconv.Itoa(sp+1)
	}
	return dst, ""
}

// tokenizer is a StringTokenizer's payload.
type tokenizer struct {
	s      []uint16
	delims []uint16
	ret    bool
	pos    int
}

func (z *tokenizer) isDelim(c uint16) bool {
	for _, d := range z.delims {
		if d == c {
			return true
		}
	}
	return false
}

func (z *tokenizer) skip(p int) int {
	for !z.ret && p < len(z.s) && z.isDelim(z.s[p]) {
		p++
	}
	return p
}

func (z *tokenizer) scan(p int) int {
	start := p
	for p < len(z.s) && !z.isDelim(z.s[p]) {
		p++
	}
	if z.ret && p == start && p < len(z.s) {
		p++
	}
	return p
}

// enumSet is an EnumSet's payload: the enum's constants and a bit per
// ordinal.
type enumSet struct {
	elem     *Class
	universe []*Object
	bits     []uint64
}

func (s *enumSet) clone() any {
	c := *s
	c.bits = append([]uint64(nil), s.bits...)
	return &c
}

func (s *enumSet) has(i int) bool { return s.bits[i/64]&(1<<(i%64)) != 0 }
func (s *enumSet) set(i int, on bool) bool {
	was := s.has(i)
	if on {
		s.bits[i/64] |= 1 << (i % 64)
	} else {
		s.bits[i/64] &^= 1 << (i % 64)
	}
	return was != on
}

func (s *enumSet) size() int {
	n := 0
	for _, w := range s.bits {
		n += bits.OnesCount64(w)
	}
	return n
}

// enumSetIter is an EnumSet iterator's payload.
type enumSetIter struct {
	set  *enumSet
	next int
	last int
}

func (it *enumSetIter) advance() {
	for it.next < len(it.set.universe) && !it.set.has(it.next) {
		it.next++
	}
}

func init() {
	const s = "Ljava/lang/String;"
	const obj = "Ljava/lang/Object;"

	// Base64.
	const enc = "java/util/Base64$Encoder"
	const dec = "java/util/Base64$Decoder"
	newEnc := func(t *Thread, e b64enc) Value { return Ref(t.vm.newGoOf(enc, &e)) }
	newDec := func(t *Thread, d b64dec) Value { return Ref(t.vm.newGoOf(dec, &d)) }
	mime := []byte("\r\n")
	reg("java/util/Base64",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getEncoder()Ljava/util/Base64$Encoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newEnc(t, b64enc{pad: true}), nil
		}),
		"getUrlEncoder()Ljava/util/Base64$Encoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newEnc(t, b64enc{url: true, pad: true}), nil
		}),
		"getMimeEncoder()Ljava/util/Base64$Encoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newEnc(t, b64enc{lineMax: 76, sep: mime, pad: true}), nil
		}),
		"getMimeEncoder(I[B)Ljava/util/Base64$Encoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			sep := bytesOf8(a[1].R.native.([]int8))
			for _, b := range sep {
				if strings.IndexByte(b64Std, b) >= 0 || b == '=' {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException",
						"Illegal base64 line separator character 0x"+strconv.FormatInt(int64(int8(b)), 16))
				}
			}
			n := int(a[0].I()) &^ 3
			if n <= 0 {
				return newEnc(t, b64enc{pad: true}), nil
			}
			return newEnc(t, b64enc{lineMax: n, sep: append([]byte(nil), sep...), pad: true}), nil
		}),
		"getDecoder()Ljava/util/Base64$Decoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newDec(t, b64dec{}), nil
		}),
		"getUrlDecoder()Ljava/util/Base64$Decoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newDec(t, b64dec{url: true}), nil
		}),
		"getMimeDecoder()Ljava/util/Base64$Decoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newDec(t, b64dec{mime: true}), nil
		}),
	)
	encOf := func(o *Object) *b64enc {
		if e, ok := o.native.(*b64enc); ok {
			return e
		}
		return &b64enc{pad: true}
	}
	decOf := func(o *Object) *b64dec {
		if d, ok := o.native.(*b64dec); ok {
			return d
		}
		return &b64dec{}
	}
	srcBytes := func(t *Thread, o *Object) ([]byte, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		return bytesOf8(o.native.([]int8)), nil
	}
	reg(enc,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"encode([B)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := srcBytes(t, a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			return t.newByteArray(int8sOf(encOf(a[0].R).encode(b))), nil
		}),
		"encode([B[B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := srcBytes(t, a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			if a[2].R == nil {
				return Value{}, t.npe("")
			}
			out := encOf(a[0].R).encode(b)
			dst := a[2].R.native.([]int8)
			if len(dst) < len(out) {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Output byte array is too small for encoding all input bytes")
			}
			copy(dst, int8sOf(out))
			return Int(int32(len(out))), nil
		}),
		"encodeToString([B)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := srcBytes(t, a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			return t.str(string(encOf(a[0].R).encode(b))), nil
		}),
		"withoutPadding()Ljava/util/Base64$Encoder;", nat(func(t *Thread, a []Value) (Value, *Object) {
			e := *encOf(a[0].R)
			if !e.pad {
				return a[0], nil
			}
			e.pad = false
			return newEnc(t, e), nil
		}),
	)
	decode := func(t *Thread, d *b64dec, src []byte) ([]byte, *Object) {
		out, msg := d.decode(src)
		if msg != "" {
			return nil, t.throwNew("java/lang/IllegalArgumentException", msg)
		}
		return out, nil
	}
	reg(dec,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"decode([B)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := srcBytes(t, a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			out, exc := decode(t, decOf(a[0].R), b)
			if exc != nil {
				return Value{}, exc
			}
			return t.newByteArray(int8sOf(out)), nil
		}),
		"decode("+s+")[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			cs := chars(a[1].R)
			b := make([]byte, len(cs))
			for i, c := range cs {
				if c > 0xff {
					c = '?'
				}
				b[i] = byte(c)
			}
			out, exc := decode(t, decOf(a[0].R), b)
			if exc != nil {
				return Value{}, exc
			}
			return t.newByteArray(int8sOf(out)), nil
		}),
		"decode([B[B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := srcBytes(t, a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			if a[2].R == nil {
				return Value{}, t.npe("")
			}
			out, exc := decode(t, decOf(a[0].R), b)
			if exc != nil {
				return Value{}, exc
			}
			dst := a[2].R.native.([]int8)
			if len(dst) < len(out) {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Output byte array is too small for decoding all input bytes")
			}
			copy(dst, int8sOf(out))
			return Int(int32(len(out))), nil
		}),
	)

	// StringTokenizer.
	const st = "java/util/StringTokenizer"
	tk := func(a []Value) *tokenizer { return a[0].R.native.(*tokenizer) }
	newTk := func(t *Thread, a []Value, delims []uint16, ret bool) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		a[0].R.native = &tokenizer{s: chars(a[1].R), delims: delims, ret: ret}
		return void, nil
	}
	defaultDelims := toUTF16(" \t\n\r\f")
	next := func(t *Thread, z *tokenizer) (Value, *Object) {
		z.pos = z.skip(z.pos)
		if z.pos >= len(z.s) {
			return Value{}, t.throwNew("java/util/NoSuchElementException", "")
		}
		start := z.pos
		z.pos = z.scan(z.pos)
		return t.newString(append([]uint16(nil), z.s[start:z.pos]...)), nil
	}
	reg(st,
		"<init>("+s+s+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			var d []uint16
			if a[2].R != nil {
				d = chars(a[2].R)
			}
			return newTk(t, a, d, a[3].Z())
		}),
		"<init>("+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			var d []uint16
			if a[2].R != nil {
				d = chars(a[2].R)
			}
			return newTk(t, a, d, false)
		}),
		"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) { return newTk(t, a, defaultDelims, false) }),
		"hasMoreTokens()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := tk(a)
			return Bool(z.skip(z.pos) < len(z.s)), nil
		}),
		"hasMoreElements()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := tk(a)
			return Bool(z.skip(z.pos) < len(z.s)), nil
		}),
		"nextToken()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return next(t, tk(a)) }),
		"nextElement()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return next(t, tk(a)) }),
		"nextToken("+s+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			z := tk(a)
			z.delims = chars(a[1].R)
			return next(t, z)
		}),
		"countTokens()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := tk(a)
			n := 0
			for p := z.pos; ; n++ {
				p = z.skip(p)
				if p >= len(z.s) {
					break
				}
				p = z.scan(p)
			}
			return Int(int32(n)), nil
		}),
	)

	// EnumSet, a Go class over a bit set.
	const es = "java/util/EnumSet"
	const esImpl = "java/util/RegularEnumSet"
	const esIter = "java/util/RegularEnumSet$Itr"
	esOf := func(a []Value) *enumSet { return a[0].R.native.(*enumSet) }
	newES := func(t *Thread, c *Class, all bool) (*Object, *enumSet, *Object) {
		if c == nil {
			return nil, nil, t.npe("")
		}
		u, exc := t.enumConstants(c)
		if exc != nil {
			return nil, nil, t.throwNew("java/lang/ClassCastException", c.JavaName()+" not an enum")
		}
		set := &enumSet{elem: c, universe: u, bits: make([]uint64, (len(u)+63)/64)}
		if all {
			for i := range u {
				set.set(i, true)
			}
		}
		return t.vm.newGoOf(esImpl, set), set, nil
	}
	// member returns e's ordinal if it is a constant of the set's enum.
	member := func(set *enumSet, e *Object) (int, bool) {
		if e == nil || enumClass(e.class) != set.elem {
			return 0, false
		}
		return int(enumOf(e).ordinal), true
	}
	add := func(t *Thread, set *enumSet, e *Object) (bool, *Object) {
		if e == nil {
			return false, t.npe("")
		}
		i, ok := member(set, e)
		if !ok {
			return false, t.throwNew("java/lang/ClassCastException", e.class.JavaName()+" != "+set.elem.JavaName())
		}
		return set.set(i, true), nil
	}
	ofN := nat(func(t *Thread, a []Value) (Value, *Object) {
		var es []*Object
		for _, v := range a {
			if v.R != nil && v.R.class.IsArray() {
				es = append(es, v.R.native.([]*Object)...)
			} else {
				es = append(es, v.R)
			}
		}
		if es[0] == nil {
			return Value{}, t.npe("")
		}
		o, set, exc := newES(t, enumClass(es[0].class), false)
		if exc != nil {
			return Value{}, exc
		}
		for _, e := range es {
			if _, exc := add(t, set, e); exc != nil {
				return Value{}, exc
			}
		}
		return Ref(o), nil
	})
	esD := "Ljava/util/EnumSet;"
	reg(es,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"noneOf(Ljava/lang/Class;)"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			o, _, exc := newES(t, classOf(a[0].R), false)
			return Ref(o), exc
		}),
		"allOf(Ljava/lang/Class;)"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			o, _, exc := newES(t, classOf(a[0].R), true)
			return Ref(o), exc
		}),
		"copyOf("+esD+")"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			return t.vcall(a[0].R, "clone", "()"+esD)
		}),
		"copyOf(Ljava/util/Collection;)"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			if src, ok := a[0].R.native.(*enumSet); ok {
				return Ref(t.vm.newGoOf(esImpl, src.clone())), nil
			}
			xs, exc := t.elems(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			if len(xs) == 0 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Collection is empty")
			}
			if xs[0] == nil {
				return Value{}, t.npe("")
			}
			o, set, exc := newES(t, enumClass(xs[0].class), false)
			if exc != nil {
				return Value{}, exc
			}
			for _, e := range xs {
				if _, exc := add(t, set, e); exc != nil {
					return Value{}, exc
				}
			}
			return Ref(o), nil
		}),
		"complementOf("+esD+")"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			src := a[0].R.native.(*enumSet)
			c := src.clone().(*enumSet)
			for i := range c.universe {
				c.set(i, !src.has(i))
			}
			return Ref(t.vm.newGoOf(esImpl, c)), nil
		}),
		"of(Ljava/lang/Enum;[Ljava/lang/Enum;)"+esD, ofN,
		"of(Ljava/lang/Enum;)"+esD, ofN,
		"of(Ljava/lang/Enum;Ljava/lang/Enum;)"+esD, ofN,
		"of(Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;)"+esD, ofN,
		"of(Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;)"+esD, ofN,
		"of(Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;Ljava/lang/Enum;)"+esD, ofN,
		"range(Ljava/lang/Enum;Ljava/lang/Enum;)"+esD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return Value{}, t.npe("")
			}
			from, to := enumOf(a[0].R).ordinal, enumOf(a[1].R).ordinal
			if from > to {
				ns, _ := t.toString(a[0].R)
				ts, _ := t.toString(a[1].R)
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", ns+" > "+ts)
			}
			o, set, exc := newES(t, enumClass(a[0].R.class), false)
			if exc != nil {
				return Value{}, exc
			}
			for i := from; i <= to; i++ {
				set.set(int(i), true)
			}
			return Ref(o), nil
		}),
		"clone()"+esD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
	)
	defGoClass(esImpl, es, nil,
		"size()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(esOf(a).size())), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(esOf(a).size() == 0), nil }),
		"contains("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			set := esOf(a)
			i, ok := member(set, a[1].R)
			return Bool(ok && set.has(i)), nil
		}),
		"add("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := add(t, esOf(a), a[1].R)
			return Bool(r), exc
		}),
		"remove("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			set := esOf(a)
			i, ok := member(set, a[1].R)
			return Bool(ok && set.set(i, false)), nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			set := esOf(a)
			clear(set.bits)
			return void, nil
		}),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := &enumSetIter{set: esOf(a), last: -1}
			it.advance()
			return Ref(t.vm.newGoOf(esIter, it)), nil
		}),
		"clone()"+esD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
		"clone()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
	)
	iter := func(a []Value) *enumSetIter { return a[0].R.native.(*enumSetIter) }
	defGoClass(esIter, "", []string{"java/util/Iterator"},
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := iter(a)
			it.advance()
			return Bool(it.next < len(it.set.universe)), nil
		}),
		"next()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			it := iter(a)
			it.advance()
			if it.next >= len(it.set.universe) {
				return Value{}, t.throwNew("java/util/NoSuchElementException", "")
			}
			it.last = it.next
			it.next++
			return Ref(it.set.universe[it.last]), nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			it := iter(a)
			if it.last < 0 {
				return void, t.throwNew("java/lang/IllegalStateException", "")
			}
			it.set.set(it.last, false)
			it.last = -1
			return void, nil
		}),
	)
}
