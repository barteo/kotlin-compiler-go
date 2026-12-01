package vm

import (
	"math/bits"
	"strconv"
	"strings"
)

// This file has the code point members of Character over char arrays
// and CharSequences, Number's narrowing defaults, and the decode and
// unsigned parsing members of Long and Short.

// offsetByCodePoints moves index by n code points within cs[start:end].
func offsetByCodePoints(cs []uint16, start, end, index, n int) (int, bool) {
	x := index
	isHigh := func(c uint16) bool { return c >= 0xD800 && c <= 0xDBFF }
	isLow := func(c uint16) bool { return c >= 0xDC00 && c <= 0xDFFF }
	if n >= 0 {
		for i := 0; i < n; i++ {
			if x >= end {
				return 0, false
			}
			if isHigh(cs[x]) && x+1 < end && isLow(cs[x+1]) {
				x++
			}
			x++
		}
	} else {
		for i := n; i < 0; i++ {
			if x <= start {
				return 0, false
			}
			if isLow(cs[x-1]) && x-1 > start && isHigh(cs[x-2]) {
				x--
			}
			x--
		}
	}
	return x, true
}

// decodeJava is Long.decode and Integer.decode's parsing.
func (t *Thread) decodeJava(s *Object, bitSize int) (int64, *Object) {
	if s == nil {
		return 0, t.npe("")
	}
	nm := GoString(s)
	if nm == "" {
		return 0, t.throwNew("java/lang/NumberFormatException", "Zero length string")
	}
	i, neg, radix := 0, false, 10
	if nm[0] == '-' || nm[0] == '+' {
		neg = nm[0] == '-'
		i++
	}
	switch {
	case strings.HasPrefix(nm[i:], "0x"), strings.HasPrefix(nm[i:], "0X"):
		i += 2
		radix = 16
	case strings.HasPrefix(nm[i:], "#"):
		i++
		radix = 16
	case strings.HasPrefix(nm[i:], "0") && len(nm) > i+1:
		i++
		radix = 8
	}
	rest := nm[i:]
	if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "+") {
		return 0, t.throwNew("java/lang/NumberFormatException", "Sign character in wrong position")
	}
	body := rest
	if neg {
		body = "-" + rest
	}
	v, ok := parseJavaInt(body, radix, bitSize)
	if !ok {
		if radix == 10 {
			return 0, t.throwNew("java/lang/NumberFormatException", `For input string: "`+body+`"`)
		}
		return 0, t.throwNew("java/lang/NumberFormatException", `For input string: "`+body+`" under radix `+strconv.Itoa(radix))
	}
	return v, nil
}

func init() {
	chars := func(t *Thread, v Value) ([]uint16, *Object) {
		if v.R == nil {
			return nil, t.npe("")
		}
		if cs, ok := v.R.native.([]uint16); ok {
			return cs, nil
		}
		s, exc := t.toString(v.R)
		return toUTF16(s), exc
	}
	ioob := func(t *Thread) (Value, *Object) {
		return Value{}, t.throwNew("java/lang/IndexOutOfBoundsException", "")
	}
	const seq = "Ljava/lang/CharSequence;"
	reg("java/lang/Character",
		"codePointAt("+seq+"I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i := int(a[1].I())
			if i < 0 || i >= len(cs) {
				return Value{}, t.throwNew("java/lang/StringIndexOutOfBoundsException", "Index "+itoa(i)+" out of bounds for length "+itoa(len(cs)))
			}
			return Int(codePointAt(cs, i)), nil
		}),
		"codePointAt([CI)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i := a[1].I()
			if i < 0 || int(i) >= len(cs) {
				return Value{}, t.aioobe(i, len(cs))
			}
			return Int(codePointAt(cs, int(i))), nil
		}),
		"codePointAt([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i, limit := int(a[1].I()), int(a[2].I())
			if i >= limit || i < 0 || limit > len(cs) {
				return ioob(t)
			}
			return Int(codePointAt(cs[:limit], i)), nil
		}),
		"codePointBefore("+seq+"I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i := int(a[1].I())
			if i < 1 || i > len(cs) {
				return Value{}, t.throwNew("java/lang/StringIndexOutOfBoundsException", "Index "+itoa(i-1)+" out of bounds for length "+itoa(len(cs)))
			}
			return Int(codePointBefore(cs, i)), nil
		}),
		"codePointBefore([CI)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i := a[1].I()
			if i < 1 || int(i) > len(cs) {
				return Value{}, t.aioobe(i-1, len(cs))
			}
			return Int(codePointBefore(cs, int(i))), nil
		}),
		"codePointBefore([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i, start := int(a[1].I()), int(a[2].I())
			if i <= start || start < 0 || i > len(cs) {
				return ioob(t)
			}
			return Int(codePointBefore(cs[start:], i-start)), nil
		}),
		"codePointCount("+seq+"II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			b, e := int(a[1].I()), int(a[2].I())
			if b < 0 || e > len(cs) || b > e {
				return ioob(t)
			}
			return Int(int32(codePointCount(cs[b:e]))), nil
		}),
		"codePointCount([CII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			off, n := int(a[1].I()), int(a[2].I())
			if off < 0 || n < 0 || off > len(cs)-n {
				return Value{}, t.throwNew("java/lang/IndexOutOfBoundsException", "Range ["+itoa(off)+", "+itoa(off)+" + "+itoa(n)+") out of bounds for length "+itoa(len(cs)))
			}
			return Int(int32(codePointCount(cs[off : off+n]))), nil
		}),
		"offsetByCodePoints("+seq+"II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			i := int(a[1].I())
			if i < 0 || i > len(cs) {
				return ioob(t)
			}
			x, ok := offsetByCodePoints(cs, 0, len(cs), i, int(a[2].I()))
			if !ok {
				return ioob(t)
			}
			return Int(int32(x)), nil
		}),
		"offsetByCodePoints([CIIII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			cs, exc := chars(t, a[0])
			if exc != nil {
				return Value{}, exc
			}
			start, count, index, n := int(a[1].I()), int(a[2].I()), int(a[3].I()), int(a[4].I())
			if count > len(cs)-start || start < 0 || count < 0 || index < start || index > start+count {
				return ioob(t)
			}
			x, ok := offsetByCodePoints(cs, start, start+count, index, n)
			if !ok {
				return ioob(t)
			}
			return Int(int32(x)), nil
		}),
		"isSurrogatePair(CC)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, l := a[0].I(), a[1].I()
			return Bool(h >= 0xD800 && h <= 0xDBFF && l >= 0xDC00 && l <= 0xDFFF), nil
		}),
		"toChars(I[CI)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := a[0].I()
			if c < 0 || c > 0x10FFFF {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Not a valid Unicode code point: 0x"+strings.ToUpper(strconv.FormatUint(uint64(uint32(c)), 16)))
			}
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			dst := a[1].R.native.([]uint16)
			i := a[2].I()
			if c < 0x10000 {
				if i < 0 || int(i) >= len(dst) {
					return Value{}, t.aioobe(i, len(dst))
				}
				dst[i] = uint16(c)
				return Int(1), nil
			}
			if i < 0 || int(i)+1 >= len(dst) {
				return Value{}, t.aioobe(i+1, len(dst))
			}
			dst[i] = uint16((c-0x10000)>>10 + 0xD800)
			dst[i+1] = uint16((c-0x10000)&0x3FF + 0xDC00)
			return Int(2), nil
		}),
	)

	// Number's defaults narrow intValue().
	reg("java/lang/Number",
		"byteValue()B", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "intValue", "()I")
			return Int(int32(int8(v.I()))), exc
		}),
		"shortValue()S", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "intValue", "()I")
			return Int(int32(int16(v.I()))), exc
		}),
	)

	parseUnsigned := func(t *Thread, s *Object, radix, bitSize int) (int64, *Object) {
		if s == nil {
			return 0, t.throwNew("java/lang/NumberFormatException", "Cannot parse null string: null")
		}
		str := GoString(s)
		if str == "" {
			return 0, t.throwNew("java/lang/NumberFormatException", `For input string: "" under radix `+strconv.Itoa(radix))
		}
		if str[0] == '-' {
			return 0, t.throwNew("java/lang/NumberFormatException", `Illegal leading minus sign on unsigned string `+str+`.`)
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(str, "+"), radix, bitSize)
		if err != nil || strings.HasPrefix(str, "+") && (len(str) == 1 || str[1] == '+' || str[1] == '-') {
			if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
				typ := "int"
				if bitSize == 64 {
					typ = "long"
				}
				return 0, t.throwNew("java/lang/NumberFormatException", "String value "+str+" exceeds range of unsigned "+typ+".")
			}
			return 0, t.numberFormat(s, radix)
		}
		return int64(n), nil
	}
	reg("java/lang/Long",
		"decode(Ljava/lang/String;)Ljava/lang/Long;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.decodeJava(a[0].R, 64)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.vm.box(Long(v), 'J')), nil
		}),
		"parseUnsignedLong(Ljava/lang/String;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := parseUnsigned(t, a[0].R, 10, 64)
			return Long(v), exc
		}),
		"parseUnsignedLong(Ljava/lang/String;I)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := parseUnsigned(t, a[0].R, int(a[1].I()), 64)
			return Long(v), exc
		}),
	)
	reg("java/lang/Integer",
		"decode(Ljava/lang/String;)Ljava/lang/Integer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.decodeJava(a[0].R, 32)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.vm.box(Int(int32(v)), 'I')), nil
		}),
		"parseUnsignedInt(Ljava/lang/String;I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := parseUnsigned(t, a[0].R, int(a[1].I()), 32)
			return Int(int32(uint32(v))), exc
		}),
	)
	reg("java/lang/Short",
		"decode(Ljava/lang/String;)Ljava/lang/Short;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.decodeJava(a[0].R, 32)
			if exc != nil {
				return Value{}, exc
			}
			if v < -32768 || v > 32767 {
				return Value{}, t.throwNew("java/lang/NumberFormatException", "Value "+strconv.FormatInt(v, 10)+" out of range from input "+GoString(a[0].R))
			}
			return Ref(t.vm.box(Int(int32(v)), 'S')), nil
		}),
		"compareUnsigned(SS)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(uint16(a[0].I())) - int32(uint16(a[1].I()))), nil
		}),
		"reverseBytes(S)S", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(int16(bits.ReverseBytes16(uint16(a[0].I()))))), nil
		}),
		"toUnsignedLong(S)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(uint16(a[0].I()))), nil }),
	)
}
