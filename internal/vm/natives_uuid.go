package vm

import (
	"crypto/md5"
	crand "crypto/rand"
	"encoding/binary"
	"strings"
)

// This file has java.util.UUID.

// uuid is the payload of a UUID.
type uuid struct{ msb, lsb int64 }

// String formats a UUID as UUID.toString does.
func (u uuid) String() string {
	const hex = "0123456789abcdef"
	var b [36]byte
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[:8], uint64(u.msb))
	binary.BigEndian.PutUint64(raw[8:], uint64(u.lsb))
	j := 0
	for i, x := range raw {
		if i == 4 || i == 6 || i == 8 || i == 10 {
			b[j] = '-'
			j++
		}
		b[j], b[j+1] = hex[x>>4], hex[x&15]
		j += 2
	}
	return string(b[:])
}

// uuidOf makes a UUID of 16 bytes, setting its version and its IETF
// variant.
func uuidOf(b []byte, version byte) uuid {
	b[6] = b[6]&0x0f | version<<4
	b[8] = b[8]&0x3f | 0x80
	return uuid{int64(binary.BigEndian.Uint64(b[:8])), int64(binary.BigEndian.Uint64(b[8:]))}
}

// parseHexLong parses s[from:to] as Long.parseLong(s, from, to, 16) does.
func (t *Thread) parseHexLong(s string, from, to int) (int64, *Object) {
	if from >= to {
		return 0, t.throwNew("java/lang/NumberFormatException", "")
	}
	sub := s[from:to]
	neg := false
	i := 0
	if sub[0] == '-' || sub[0] == '+' {
		neg = sub[0] == '-'
		i = 1
		if len(sub) == 1 {
			return 0, t.throwNew("java/lang/NumberFormatException", `Error at index 1 in: "`+sub+`"`)
		}
	}
	var v uint64
	for ; i < len(sub); i++ {
		c := sub[i]
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'a' && c <= 'f':
			d = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			d = c - 'A' + 10
		default:
			return 0, t.throwNew("java/lang/NumberFormatException", `Error at index `+itoa(i)+` in: "`+sub+`"`)
		}
		if v > (1<<63)/16 {
			return 0, t.throwNew("java/lang/NumberFormatException", `For input string: "`+sub+`" under radix 16`)
		}
		v = v*16 + uint64(d)
		if v > 1<<63 || v == 1<<63 && !neg {
			return 0, t.throwNew("java/lang/NumberFormatException", `For input string: "`+sub+`" under radix 16`)
		}
	}
	if neg {
		return -int64(v), nil
	}
	return int64(v), nil
}

// parseUUID parses a UUID as UUID.fromString does.
func (t *Thread) parseUUID(s string) (uuid, *Object) {
	if len(s) > 36 {
		return uuid{}, t.throwNew("java/lang/IllegalArgumentException", "UUID string too large")
	}
	var dash [5]int
	from := 0
	for i := range dash {
		d := strings.IndexByte(s[min(from, len(s)):], '-')
		if d >= 0 {
			d += min(from, len(s))
		}
		dash[i] = d
		from = d + 1
	}
	if dash[3] < 0 || dash[4] >= 0 {
		return uuid{}, t.throwNew("java/lang/IllegalArgumentException", "Invalid UUID string: "+s)
	}
	var parts [5]int64
	bounds := [5][2]int{{0, dash[0]}, {dash[0] + 1, dash[1]}, {dash[1] + 1, dash[2]}, {dash[2] + 1, dash[3]}, {dash[3] + 1, len(s)}}
	for i, b := range bounds {
		v, exc := t.parseHexLong(s, b[0], b[1])
		if exc != nil {
			return uuid{}, exc
		}
		parts[i] = v
	}
	msb := (parts[0]&0xffffffff)<<32 | (parts[1]&0xffff)<<16 | parts[2]&0xffff
	lsb := (parts[3]&0xffff)<<48 | parts[4]&0xffffffffffff
	return uuid{msb, lsb}, nil
}

func init() {
	u := func(o *Object) uuid { return *o.native.(*uuid) }
	newUUID := func(t *Thread, x uuid) Value {
		o := t.vm.alloc(t.vm.mustLoad("java/util/UUID"))
		o.native = &x
		return Ref(o)
	}
	timeBased := func(t *Thread, x uuid) *Object {
		if (x.msb>>12)&0xf != 1 {
			return t.throwNew("java/lang/UnsupportedOperationException", "Not a time-based UUID")
		}
		return nil
	}
	reg("java/util/UUID",
		"<init>(JJ)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &uuid{a[1].J(), a[2].J()}
			return void, nil
		}),
		"randomUUID()Ljava/util/UUID;", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := make([]byte, 16)
			crand.Read(b)
			return newUUID(t, uuidOf(b, 4)), nil
		}),
		"nameUUIDFromBytes([B)Ljava/util/UUID;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			sum := md5.Sum(bytesOf8(a[0].R.native.([]int8)))
			return newUUID(t, uuidOf(sum[:], 3)), nil
		}),
		"fromString(Ljava/lang/String;)Ljava/util/UUID;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			x, exc := t.parseUUID(jstr(a[0]))
			if exc != nil {
				return Value{}, exc
			}
			return newUUID(t, x), nil
		}),
		"getLeastSignificantBits()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(u(a[0].R).lsb), nil }),
		"getMostSignificantBits()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(u(a[0].R).msb), nil }),
		"version()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32((u(a[0].R).msb >> 12) & 0xf)), nil }),
		"variant()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			lsb := u(a[0].R).lsb
			return Int(int32(int64(uint64(lsb)>>(64-uint64(lsb)>>62)) & (lsb >> 63))), nil
		}),
		"timestamp()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := u(a[0].R)
			if exc := timeBased(t, x); exc != nil {
				return Value{}, exc
			}
			return Long((x.msb&0x0fff)<<48 | ((x.msb>>16)&0xffff)<<32 | int64(uint64(x.msb)>>32)), nil
		}),
		"clockSequence()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := u(a[0].R)
			if exc := timeBased(t, x); exc != nil {
				return Value{}, exc
			}
			return Int(int32(uint64(x.lsb) & 0x3fff000000000000 >> 48)), nil
		}),
		"node()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := u(a[0].R)
			if exc := timeBased(t, x); exc != nil {
				return Value{}, exc
			}
			return Long(x.lsb & 0xffffffffffff), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(u(a[0].R).String()), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x := u(a[0].R)
			hilo := x.msb ^ x.lsb
			return Int(int32(hilo>>32) ^ int32(hilo)), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			o, ok := a[1].R.native.(*uuid)
			return Bool(ok && *o == u(a[0].R)), nil
		}),
		"compareTo(Ljava/util/UUID;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			x, y := u(a[0].R), u(a[1].R)
			switch {
			case x.msb != y.msb:
				return Int(cmp3(x.msb < y.msb, x.msb > y.msb)), nil
			default:
				return Int(cmp3(x.lsb < y.lsb, x.lsb > y.lsb)), nil
			}
		}),
	)
}
