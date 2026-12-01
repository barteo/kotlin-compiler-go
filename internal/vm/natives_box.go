package vm

import (
	"math"
	"math/bits"
	"math/rand"
	"strconv"
	"strings"
	"unicode"
)

// Boxed primitives hold their value as their Go payload: int32 for an
// Integer, int64 for a Long, float32, float64, int8 for a Byte, int16 for
// a Short, uint16 for a Character and bool for a Boolean.

var boxClasses = map[byte]string{'I': "java/lang/Integer", 'J': "java/lang/Long", 'F': "java/lang/Float", 'D': "java/lang/Double",
	'B': "java/lang/Byte", 'S': "java/lang/Short", 'C': "java/lang/Character", 'Z': "java/lang/Boolean"}

// box returns the boxed object of a primitive of descriptor kind, from
// the valueOf caches where Java has them.
func (vm *VM) box(v Value, kind byte) *Object {
	vm.boxOnce.Do(vm.initBoxes)
	switch kind {
	case 'I':
		i := v.I()
		if i >= -128 && i <= 127 {
			return vm.boxCache['I'][i+128]
		}
		return &Object{class: vm.boxClass['I'], native: i}
	case 'J':
		l := v.J()
		if l >= -128 && l <= 127 {
			return vm.boxCache['J'][l+128]
		}
		return &Object{class: vm.boxClass['J'], native: l}
	case 'S':
		s := int16(v.I())
		if s >= -128 && s <= 127 {
			return vm.boxCache['S'][s+128]
		}
		return &Object{class: vm.boxClass['S'], native: s}
	case 'B':
		return vm.boxCache['B'][int(int8(v.I()))+128]
	case 'C':
		c := uint16(v.I())
		if c <= 127 {
			return vm.boxCache['C'][c]
		}
		return &Object{class: vm.boxClass['C'], native: c}
	case 'Z':
		if v.Z() {
			return vm.boxCache['Z'][1]
		}
		return vm.boxCache['Z'][0]
	case 'F':
		return &Object{class: vm.boxClass['F'], native: v.F()}
	case 'D':
		return &Object{class: vm.boxClass['D'], native: v.D()}
	}
	return nil
}

func (vm *VM) initBoxes() {
	vm.boxClass = map[byte]*Class{}
	vm.boxCache = map[byte][]*Object{}
	for k, n := range boxClasses {
		vm.boxClass[k] = vm.mustLoad(n)
	}
	mk := func(k byte, n int, f func(i int) any) {
		cs := make([]*Object, n)
		for i := range cs {
			cs[i] = &Object{class: vm.boxClass[k], native: f(i)}
		}
		vm.boxCache[k] = cs
	}
	mk('I', 256, func(i int) any { return int32(i - 128) })
	mk('J', 256, func(i int) any { return int64(i - 128) })
	mk('S', 256, func(i int) any { return int16(i - 128) })
	mk('B', 256, func(i int) any { return int8(i - 128) })
	mk('C', 128, func(i int) any { return uint16(i) })
	mk('Z', 2, func(i int) any { return i == 1 })
}

// unbox returns the descriptor and value of a boxed primitive, or 0.
func unbox(o *Object) (byte, Value) {
	switch x := o.native.(type) {
	case int32:
		return 'I', Int(x)
	case int64:
		return 'J', Long(x)
	case float32:
		return 'F', Float(x)
	case float64:
		return 'D', Double(x)
	case int8:
		return 'B', Int(int32(x))
	case int16:
		return 'S', Int(int32(x))
	case uint16:
		return 'C', Int(int32(x))
	case bool:
		return 'Z', Bool(x)
	}
	return 0, Value{}
}

// numberValue returns a Number's value converted to kind.
func numberValue(o *Object, kind byte) Value {
	k, v := unbox(o)
	if k == 0 {
		return Value{}
	}
	return widen(v, k, kind)
}

// primString is String.valueOf of a primitive of descriptor kind.
func primString(v Value, kind byte) string {
	switch kind {
	case 'I', 'B', 'S':
		return strconv.Itoa(int(v.I()))
	case 'J':
		return strconv.FormatInt(v.J(), 10)
	case 'Z':
		return strconv.FormatBool(v.Z())
	case 'C':
		return string(rune(uint16(v.I())))
	case 'F':
		return javaFloat(float64(v.F()), 32)
	case 'D':
		return javaFloat(v.D(), 64)
	}
	return "?"
}

// javaFloat formats a float or double as Java's Float.toString and
// Double.toString: the shortest digits that read back as the value, in
// plain notation from 10^-3 to 10^7 and in computerized scientific
// notation outside it.
func javaFloat(f float64, size int) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	s := strconv.FormatFloat(f, 'e', -1, size) // d.ddde±x
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	mant, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	var out string
	abs := math.Abs(f)
	if abs >= 1e-3 && abs < 1e7 {
		// Plain: the point after exp+1 digits.
		point := exp + 1
		switch {
		case point <= 0:
			out = "0." + strings.Repeat("0", -point) + digits
		case point >= len(digits):
			out = digits + strings.Repeat("0", point-len(digits)) + ".0"
		default:
			out = digits[:point] + "." + digits[point:]
		}
	} else {
		frac := digits[1:]
		if frac == "" {
			frac = "0"
		}
		out = digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
	}
	if neg {
		out = "-" + out
	}
	return out
}

// parseJavaFloat parses a string as Double.parseDouble does.
func parseJavaFloat(s string, size int) (float64, bool) {
	s = strings.TrimSpace(s)
	t := strings.TrimRight(s, "dDfF")
	if len(t) != len(s) && len(s)-len(t) > 1 {
		return 0, false
	}
	switch strings.TrimLeft(t, "+-") {
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		if strings.HasPrefix(t, "-") {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case "", "inf", "Inf", "infinity", "nan":
		return 0, false
	}
	if strings.ContainsAny(t, "_xXpP") && !strings.HasPrefix(strings.TrimLeft(t, "+-"), "0x") && !strings.HasPrefix(strings.TrimLeft(t, "+-"), "0X") {
		return 0, false
	}
	if strings.Contains(t, "_") {
		return 0, false
	}
	f, err := strconv.ParseFloat(t, size)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f, true
		}
		return 0, false
	}
	return f, true
}

func (t *Thread) numberFormat(s *Object, radix int) *Object {
	if s == nil {
		return t.throwNew("java/lang/NumberFormatException", "Cannot parse null string: null")
	}
	if radix != 10 {
		return t.throwNew("java/lang/NumberFormatException", "For input string: \""+GoString(s)+"\" under radix "+strconv.Itoa(radix))
	}
	return t.throwNew("java/lang/NumberFormatException", "For input string: \""+GoString(s)+"\"")
}

// parseJavaInt parses as Integer.parseInt and Long.parseLong.
func parseJavaInt(s string, radix, bitSize int) (int64, bool) {
	if s == "" || radix < 2 || radix > 36 {
		return 0, false
	}
	body := s
	if body[0] == '+' || body[0] == '-' {
		body = body[1:]
	}
	if body == "" {
		return 0, false
	}
	for _, r := range body {
		if digitOf(r, radix) < 0 {
			return 0, false
		}
	}
	if s[0] == '+' {
		s = s[1:]
	}
	// Java accepts non-ASCII digits; convert them.
	var b strings.Builder
	for _, r := range s {
		if r == '-' {
			b.WriteRune(r)
			continue
		}
		d := digitOf(r, radix)
		b.WriteByte("0123456789abcdefghijklmnopqrstuvwxyz"[d])
	}
	n, err := strconv.ParseInt(b.String(), radix, bitSize)
	return n, err == nil
}

func digitOf(r rune, radix int) int {
	d := -1
	switch {
	case r >= '0' && r <= '9':
		d = int(r - '0')
	case r >= 'a' && r <= 'z':
		d = int(r-'a') + 10
	case r >= 'A' && r <= 'Z':
		d = int(r-'A') + 10
	case unicode.IsDigit(r):
		d = int(unicodeDigit(r))
	case r >= 0xFF21 && r <= 0xFF3A: // fullwidth A-Z
		d = int(r-0xFF21) + 10
	case r >= 0xFF41 && r <= 0xFF5A:
		d = int(r-0xFF41) + 10
	}
	if d >= radix {
		return -1
	}
	return d
}

func unicodeDigit(r rune) int32 {
	// The decimal digits come in runs of ten from a zero.
	for z := r; z >= r-9; z-- {
		if !unicode.IsDigit(z) {
			return r - z - 1
		}
	}
	return r - (r - 9)
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	// Integer, Long, Short, Byte.
	type intKind struct {
		class string
		k     byte
		bits  int
	}
	for _, ik := range []intKind{{"java/lang/Integer", 'I', 32}, {"java/lang/Long", 'J', 64}, {"java/lang/Short", 'S', 16}, {"java/lang/Byte", 'B', 8}} {
		ik := ik
		d := string(ik.k)
		cd := "L" + ik.class + ";"
		val := func(v Value) int64 {
			if ik.k == 'J' {
				return v.J()
			}
			return int64(v.I())
		}
		mk := func(n int64) Value {
			if ik.k == 'J' {
				return Long(n)
			}
			return Int(int32(n))
		}
		parse := func(t *Thread, s *Object, radix int) (int64, *Object) {
			if s == nil {
				return 0, t.throwNew("java/lang/NumberFormatException", "Cannot parse null string: null")
			}
			n, ok := parseJavaInt(GoString(s), radix, ik.bits)
			if !ok {
				if ik.bits < 32 {
					if n32, ok32 := parseJavaInt(GoString(s), radix, 32); ok32 {
						return 0, t.throwNew("java/lang/NumberFormatException", "Value out of range. Value:\""+GoString(s)+"\" Radix:"+strconv.Itoa(radix))
					} else {
						_ = n32
					}
				}
				return 0, t.numberFormat(s, radix)
			}
			return n, nil
		}
		reg(ik.class,
			"<init>("+d+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				a[0].R.native = unboxedOf(ik.k, a[1])
				return void, nil
			}),
			"valueOf("+d+")"+cd, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.box(a[0], ik.k)), nil }),
			"valueOf(Ljava/lang/String;)"+cd, nat(func(t *Thread, a []Value) (Value, *Object) {
				n, exc := parse(t, a[0].R, 10)
				if exc != nil {
					return void, exc
				}
				return Ref(t.vm.box(mk(n), ik.k)), nil
			}),
			"valueOf(Ljava/lang/String;I)"+cd, nat(func(t *Thread, a []Value) (Value, *Object) {
				n, exc := parse(t, a[0].R, int(a[1].I()))
				if exc != nil {
					return void, exc
				}
				return Ref(t.vm.box(mk(n), ik.k)), nil
			}),
			"intValue()I", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'I'), nil }),
			"longValue()J", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'J'), nil }),
			"shortValue()S", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(int16(numberValue(a[0].R, 'I').I()))), nil
			}),
			"byteValue()B", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(int8(numberValue(a[0].R, 'I').I()))), nil
			}),
			"floatValue()F", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'F'), nil }),
			"doubleValue()D", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'D'), nil }),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				return t.str(strconv.FormatInt(val(v), 10)), nil
			}),
			"toString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.str(strconv.FormatInt(val(a[0]), 10)), nil
			}),
			"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				n := val(v)
				return Int(int32(n ^ int64(uint64(n)>>32))), nil
			}),
			"hashCode("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				n := val(a[0])
				return Int(int32(n ^ int64(uint64(n)>>32))), nil
			}),
			"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				o := a[1].R
				if o == nil || o.class != a[0].R.class {
					return Bool(false), nil
				}
				_, x := unbox(a[0].R)
				_, y := unbox(o)
				return Bool(x.N == y.N), nil
			}),
			"compareTo("+cd+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				_, x := unbox(a[0].R)
				_, y := unbox(a[1].R)
				return Int(cmp3(val(x) < val(y), val(x) > val(y))), nil
			}),
			"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				_, x := unbox(a[0].R)
				_, y := unbox(a[1].R)
				return Int(cmp3(val(x) < val(y), val(x) > val(y))), nil
			}),
			"compare("+d+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := val(a[0]), val(a[1])
				return Int(cmp3(x < y, x > y)), nil
			}),
			"sum("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(val(a[0]) + val(a[1])), nil }),
			"max("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(max(val(a[0]), val(a[1]))), nil }),
			"min("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(min(val(a[0]), val(a[1]))), nil }),
		)
		parseName := map[byte]string{'I': "parseInt", 'J': "parseLong", 'S': "parseShort", 'B': "parseByte"}[ik.k]
		reg(ik.class,
			parseName+"(Ljava/lang/String;)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
				n, exc := parse(t, a[0].R, 10)
				return mk(n), exc
			}),
			parseName+"(Ljava/lang/String;I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
				n, exc := parse(t, a[0].R, int(a[1].I()))
				return mk(n), exc
			}),
			"toString("+d+"I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				radix := int(a[1].I())
				if radix < 2 || radix > 36 {
					radix = 10
				}
				return t.str(strconv.FormatInt(val(a[0]), radix)), nil
			}),
		)
		if ik.k == 'I' || ik.k == 'J' {
			u := func(n int64) uint64 {
				if ik.k == 'I' {
					return uint64(uint32(n))
				}
				return uint64(n)
			}
			w := ik.bits
			reg(ik.class,
				"toHexString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(strconv.FormatUint(u(val(a[0])), 16)), nil }),
				"toBinaryString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(strconv.FormatUint(u(val(a[0])), 2)), nil }),
				"toOctalString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(strconv.FormatUint(u(val(a[0])), 8)), nil }),
				"toUnsignedString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(strconv.FormatUint(u(val(a[0])), 10)), nil }),
				"toUnsignedString("+d+"I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
					return t.str(strconv.FormatUint(u(val(a[0])), int(a[1].I()))), nil
				}),
				"bitCount("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(bits.OnesCount64(u(val(a[0]))))), nil }),
				"numberOfLeadingZeros("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
					return Int(int32(bits.LeadingZeros64(u(val(a[0]))) - (64 - w))), nil
				}),
				"numberOfTrailingZeros("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
					x := u(val(a[0]))
					if x == 0 {
						return Int(int32(w)), nil
					}
					return Int(int32(bits.TrailingZeros64(x))), nil
				}),
				"highestOneBit("+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					x := u(val(a[0]))
					if x == 0 {
						return mk(0), nil
					}
					return mk(int64(uint64(1) << (63 - bits.LeadingZeros64(x)))), nil
				}),
				"lowestOneBit("+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { n := val(a[0]); return mk(n & -n), nil }),
				"signum("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) { n := val(a[0]); return Int(cmp3(n < 0, n > 0)), nil }),
				"reverse("+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					if ik.k == 'I' {
						return Int(int32(bits.Reverse32(uint32(val(a[0]))))), nil
					}
					return Long(int64(bits.Reverse64(uint64(val(a[0]))))), nil
				}),
				"reverseBytes("+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					if ik.k == 'I' {
						return Int(int32(bits.ReverseBytes32(uint32(val(a[0]))))), nil
					}
					return Long(int64(bits.ReverseBytes64(uint64(val(a[0]))))), nil
				}),
				"rotateLeft("+d+"I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					if ik.k == 'I' {
						return Int(int32(bits.RotateLeft32(uint32(val(a[0])), int(a[1].I())))), nil
					}
					return Long(int64(bits.RotateLeft64(uint64(val(a[0])), int(a[1].I())))), nil
				}),
				"rotateRight("+d+"I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					if ik.k == 'I' {
						return Int(int32(bits.RotateLeft32(uint32(val(a[0])), -int(a[1].I())))), nil
					}
					return Long(int64(bits.RotateLeft64(uint64(val(a[0])), -int(a[1].I())))), nil
				}),
				"compareUnsigned("+d+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
					x, y := u(val(a[0])), u(val(a[1]))
					return Int(cmp3(x < y, x > y)), nil
				}),
				"divideUnsigned("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					y := u(val(a[1]))
					if y == 0 {
						return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
					}
					return mk(int64(u(val(a[0])) / y)), nil
				}),
				"remainderUnsigned("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
					y := u(val(a[1]))
					if y == 0 {
						return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
					}
					return mk(int64(u(val(a[0])) % y)), nil
				}),
			)
		}
	}
	reg("java/lang/Integer", "toUnsignedLong(I)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(uint32(a[0].I()))), nil }),
		"parseUnsignedInt(Ljava/lang/String;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := strconv.ParseUint(jstr(a[0]), 10, 32)
			if err != nil {
				return void, t.numberFormat(a[0].R, 10)
			}
			return Int(int32(uint32(n))), nil
		}),
		"decode(Ljava/lang/String;)Ljava/lang/Integer;", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := strconv.ParseInt(jstr(a[0]), 0, 32)
			if err != nil {
				return void, t.numberFormat(a[0].R, 10)
			}
			return Ref(t.vm.box(Int(int32(n)), 'I')), nil
		}),
	)
	reg("java/lang/Short", "toUnsignedInt(S)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint16(a[0].I()))), nil }))
	reg("java/lang/Byte", "toUnsignedInt(B)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint8(a[0].I()))), nil }))

	// Float and Double.
	for _, fk := range []struct {
		class string
		k     byte
		size  int
	}{{"java/lang/Float", 'F', 32}, {"java/lang/Double", 'D', 64}} {
		fk := fk
		d := string(fk.k)
		cd := "L" + fk.class + ";"
		val := func(v Value) float64 {
			if fk.k == 'F' {
				return float64(v.F())
			}
			return v.D()
		}
		mk := func(f float64) Value {
			if fk.k == 'F' {
				return Float(float32(f))
			}
			return Double(f)
		}
		parse := func(t *Thread, s *Object) (float64, *Object) {
			if s == nil {
				return 0, t.npe("")
			}
			f, ok := parseJavaFloat(GoString(s), fk.size)
			if !ok {
				str := GoString(s)
				if strings.TrimSpace(str) == "" {
					return 0, t.throwNew("java/lang/NumberFormatException", "empty String")
				}
				return 0, t.throwNew("java/lang/NumberFormatException", "For input string: \""+str+"\"")
			}
			return f, nil
		}
		compare := func(x, y float64) int32 {
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			// Java orders -0.0 before 0.0 and NaN after everything,
			// equal to itself: by the raw bits.
			bx, by := javaBits(x, fk.size), javaBits(y, fk.size)
			return cmp3(bx < by, bx > by)
		}
		reg(fk.class,
			"<init>("+d+")V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = unboxedOf(fk.k, a[1]); return void, nil }),
			"valueOf("+d+")"+cd, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.box(a[0], fk.k)), nil }),
			"valueOf(Ljava/lang/String;)"+cd, nat(func(t *Thread, a []Value) (Value, *Object) {
				f, exc := parse(t, a[0].R)
				if exc != nil {
					return void, exc
				}
				return Ref(t.vm.box(mk(f), fk.k)), nil
			}),
			map[byte]string{'F': "parseFloat", 'D': "parseDouble"}[fk.k]+"(Ljava/lang/String;)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
				f, exc := parse(t, a[0].R)
				return mk(f), exc
			}),
			"intValue()I", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'I'), nil }),
			"longValue()J", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'J'), nil }),
			"shortValue()S", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(int16(numberValue(a[0].R, 'I').I()))), nil
			}),
			"byteValue()B", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32(int8(numberValue(a[0].R, 'I').I()))), nil
			}),
			"floatValue()F", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'F'), nil }),
			"doubleValue()D", nat(func(t *Thread, a []Value) (Value, *Object) { return numberValue(a[0].R, 'D'), nil }),
			"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				return t.str(javaFloat(val(v), fk.size)), nil
			}),
			"toString("+d+")Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(javaFloat(val(a[0]), fk.size)), nil }),
			"isNaN()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				return Bool(math.IsNaN(val(v))), nil
			}),
			"isNaN("+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(math.IsNaN(val(a[0]))), nil }),
			"isInfinite()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				return Bool(math.IsInf(val(v), 0)), nil
			}),
			"isInfinite("+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(math.IsInf(val(a[0]), 0)), nil }),
			"isFinite("+d+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				f := val(a[0])
				return Bool(!math.IsInf(f, 0) && !math.IsNaN(f)), nil
			}),
			"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, v := unbox(a[0].R)
				b := javaBits(val(v), fk.size)
				return Int(int32(b ^ b>>32)), nil
			}),
			"hashCode("+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				b := javaBits(val(a[0]), fk.size)
				return Int(int32(b ^ b>>32)), nil
			}),
			"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				o := a[1].R
				if o == nil || o.class != a[0].R.class {
					return Bool(false), nil
				}
				_, x := unbox(a[0].R)
				_, y := unbox(o)
				return Bool(javaBits(val(x), fk.size) == javaBits(val(y), fk.size)), nil
			}),
			"compare("+d+d+")I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(compare(val(a[0]), val(a[1]))), nil }),
			"compareTo("+cd+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, x := unbox(a[0].R)
				_, y := unbox(a[1].R)
				return Int(compare(val(x), val(y))), nil
			}),
			"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				_, x := unbox(a[0].R)
				_, y := unbox(a[1].R)
				return Int(compare(val(x), val(y))), nil
			}),
			"sum("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(val(a[0]) + val(a[1])), nil }),
			"max("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(javaMax(val(a[0]), val(a[1]))), nil }),
			"min("+d+d+")"+d, nat(func(t *Thread, a []Value) (Value, *Object) { return mk(javaMin(val(a[0]), val(a[1]))), nil }),
		)
	}
	reg("java/lang/Float",
		"floatToIntBits(F)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(javaBits(float64(a[0].F()), 32))), nil }),
		"floatToRawIntBits(F)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(math.Float32bits(a[0].F()))), nil }),
		"intBitsToFloat(I)F", nat(func(t *Thread, a []Value) (Value, *Object) { return Float(math.Float32frombits(uint32(a[0].I()))), nil }),
	)
	reg("java/lang/Double",
		"doubleToLongBits(D)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(javaBits(a[0].D(), 64))), nil }),
		"doubleToRawLongBits(D)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(int64(math.Float64bits(a[0].D()))), nil }),
		"longBitsToDouble(J)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Double(math.Float64frombits(uint64(a[0].J()))), nil
		}),
	)

	// Boolean.
	reg("java/lang/Boolean",
		"<init>(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = a[1].Z(); return void, nil }),
		"valueOf(Z)Ljava/lang/Boolean;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.box(a[0], 'Z')), nil }),
		"valueOf(Ljava/lang/String;)Ljava/lang/Boolean;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.box(Bool(strings.EqualFold(jstr(a[0]), "true") && a[0].R != nil), 'Z')), nil
		}),
		"parseBoolean(Ljava/lang/String;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(a[0].R != nil && strings.EqualFold(jstr(a[0]), "true")), nil
		}),
		"booleanValue()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R.native.(bool)), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(strconv.FormatBool(a[0].R.native.(bool))), nil
		}),
		"toString(Z)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(strconv.FormatBool(a[0].Z())), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(boolHash(a[0].R.native.(bool))), nil }),
		"hashCode(Z)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(boolHash(a[0].Z())), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, ok := a[1].R.nativeOrNil().(bool)
			return Bool(ok && b == a[0].R.native.(bool)), nil
		}),
		"compareTo(Ljava/lang/Boolean;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := a[0].R.native.(bool), a[1].R.native.(bool)
			return Int(cmp3(!x && y, x && !y)), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := a[0].R.native.(bool), a[1].R.native.(bool)
			return Int(cmp3(!x && y, x && !y)), nil
		}),
		"compare(ZZ)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := a[0].Z(), a[1].Z()
			return Int(cmp3(!x && y, x && !y)), nil
		}),
		"logicalAnd(ZZ)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].Z() && a[1].Z()), nil }),
		"logicalOr(ZZ)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].Z() || a[1].Z()), nil }),
		"logicalXor(ZZ)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].Z() != a[1].Z()), nil }),
	)
	clinits["java/lang/Boolean"] = func(t *Thread, c *Class) *Object {
		setStatic(c, "TRUE", Ref(t.vm.box(Bool(true), 'Z')))
		setStatic(c, "FALSE", Ref(t.vm.box(Bool(false), 'Z')))
		setStatic(c, "TYPE", Ref(t.vm.primitive('Z').Mirror()))
		return nil
	}
	for k, n := range boxClasses {
		k, n := k, n
		if k == 'Z' {
			continue
		}
		clinits[n] = func(t *Thread, c *Class) *Object {
			setStatic(c, "TYPE", Ref(t.vm.primitive(k).Mirror()))
			return nil
		}
	}
	clinits["java/lang/Void"] = func(t *Thread, c *Class) *Object {
		setStatic(c, "TYPE", Ref(t.vm.primitive('V').Mirror()))
		return nil
	}
	reg("java/lang/Number", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))

	// Character.
	ch := func(v Value) rune { return rune(uint16(v.I())) }
	cp := func(v Value) rune { return rune(v.I()) }
	charPred := func(name string, f func(r rune) bool) {
		reg("java/lang/Character",
			name+"(C)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(f(ch(a[0]))), nil }),
			name+"(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(f(cp(a[0]))), nil }),
		)
	}
	charPred("isDigit", unicode.IsDigit)
	charPred("isLetter", unicode.IsLetter)
	charPred("isLetterOrDigit", func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
	charPred("isAlphabetic", func(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) })
	charPred("isUpperCase", func(r rune) bool { return unicode.IsUpper(r) || unicode.Is(unicode.Other_Uppercase, r) })
	charPred("isLowerCase", func(r rune) bool { return unicode.IsLower(r) || unicode.Is(unicode.Other_Lowercase, r) })
	charPred("isTitleCase", unicode.IsTitle)
	charPred("isWhitespace", javaWhitespace)
	charPred("isSpaceChar", func(r rune) bool { return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp) })
	charPred("isISOControl", func(r rune) bool { return r <= 0x1F || r >= 0x7F && r <= 0x9F })
	charPred("isDefined", func(r rune) bool {
		return !unicode.Is(unicode.Cn, r) && (unicode.IsGraphic(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r) || unicode.Is(unicode.Cs, r))
	})
	charPred("isJavaIdentifierStart", func(r rune) bool { return unicode.IsLetter(r) || r == '_' || r == '$' })
	charPred("isJavaIdentifierPart", func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' })
	charPred("isIdentifierIgnorable", func(r rune) bool {
		return r <= 8 || r >= 0xE && r <= 0x1B || r >= 0x7F && r <= 0x9F || unicode.Is(unicode.Cf, r)
	})
	charPred("isSurrogate", func(r rune) bool { return r >= 0xD800 && r <= 0xDFFF })
	charPred("isHighSurrogate", func(r rune) bool { return r >= 0xD800 && r <= 0xDBFF })
	charPred("isLowSurrogate", func(r rune) bool { return r >= 0xDC00 && r <= 0xDFFF })
	reg("java/lang/Character",
		"<init>(C)V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = uint16(a[1].I()); return void, nil }),
		"valueOf(C)Ljava/lang/Character;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.vm.box(a[0], 'C')), nil }),
		"charValue()C", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(a[0].R.native.(uint16))), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewStringUTF16([]uint16{a[0].R.native.(uint16)})), nil
		}),
		"toString(C)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewStringUTF16([]uint16{uint16(a[0].I())})), nil
		}),
		"toString(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(string(cp(a[0]))), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(a[0].R.native.(uint16))), nil }),
		"hashCode(C)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint16(a[0].I()))), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c, ok := a[1].R.nativeOrNil().(uint16)
			return Bool(ok && c == a[0].R.native.(uint16)), nil
		}),
		"compareTo(Ljava/lang/Character;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(a[0].R.native.(uint16)) - int32(a[1].R.native.(uint16))), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(a[0].R.native.(uint16)) - int32(a[1].R.native.(uint16))), nil
		}),
		"compare(CC)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(a[0].I() - a[1].I()), nil }),
		"toUpperCase(C)C", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint16(javaUpper(ch(a[0]))))), nil }),
		"toUpperCase(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(javaUpper(cp(a[0]))), nil }),
		"toLowerCase(C)C", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint16(unicode.ToLower(ch(a[0]))))), nil }),
		"toLowerCase(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(unicode.ToLower(cp(a[0]))), nil }),
		"toTitleCase(C)C", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(uint16(unicode.ToTitle(ch(a[0]))))), nil }),
		"toTitleCase(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(unicode.ToTitle(cp(a[0]))), nil }),
		"digit(CI)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(digitOf(ch(a[0]), int(a[1].I())))), nil }),
		"digit(II)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(digitOf(cp(a[0]), int(a[1].I())))), nil }),
		"getNumericValue(C)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(digitOf(ch(a[0]), 36))), nil }),
		"getNumericValue(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(digitOf(cp(a[0]), 36))), nil }),
		"forDigit(II)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			d, r := a[0].I(), a[1].I()
			if r < 2 || r > 36 || d < 0 || d >= r {
				return Int(0), nil
			}
			return Int(int32("0123456789abcdefghijklmnopqrstuvwxyz"[d])), nil
		}),
		"charCount(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].I() >= 0x10000 {
				return Int(2), nil
			}
			return Int(1), nil
		}),
		"isValidCodePoint(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].I() >= 0 && a[0].I() <= 0x10FFFF), nil }),
		"isBmpCodePoint(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(uint32(a[0].I()) < 0x10000), nil }),
		"isSupplementaryCodePoint(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(a[0].I() >= 0x10000 && a[0].I() <= 0x10FFFF), nil
		}),
		"toCodePoint(CC)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(((a[0].I()-0xD800)<<10 | (a[1].I() - 0xDC00)) + 0x10000), nil
		}),
		"highSurrogate(I)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(uint16((a[0].I()-0x10000)>>10 + 0xD800))), nil
		}),
		"lowSurrogate(I)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(uint16((a[0].I()-0x10000)&0x3FF + 0xDC00))), nil
		}),
		"toChars(I)[C", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := cp(a[0])
			cs := toUTF16(string(r))
			arr := t.vm.newPrimArray('C', len(cs))
			copy(arr.native.([]uint16), cs)
			return Ref(arr), nil
		}),
		"isMirrored(C)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(strings.ContainsRune("()<>[]{}«»", ch(a[0]))), nil
		}),
		"getType(C)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(charType(ch(a[0]))), nil }),
		"getType(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(charType(cp(a[0]))), nil }),
		"reverseBytes(C)C", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(bits.ReverseBytes16(uint16(a[0].I())))), nil
		}),
		"getName(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// Math and StrictMath.
	for _, class := range []string{"java/lang/Math", "java/lang/StrictMath"} {
		f1 := func(name string, f func(float64) float64) {
			reg(class, name+"(D)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(f(a[0].D())), nil }))
		}
		f1("sqrt", math.Sqrt)
		f1("cbrt", math.Cbrt)
		f1("sin", math.Sin)
		f1("cos", math.Cos)
		f1("tan", math.Tan)
		f1("asin", math.Asin)
		f1("acos", math.Acos)
		f1("atan", math.Atan)
		f1("sinh", math.Sinh)
		f1("cosh", math.Cosh)
		f1("tanh", math.Tanh)
		f1("exp", math.Exp)
		f1("expm1", math.Expm1)
		f1("log", math.Log)
		f1("log10", math.Log10)
		f1("log1p", math.Log1p)
		f1("floor", math.Floor)
		f1("ceil", math.Ceil)
		f1("rint", math.RoundToEven)
		f1("toRadians", func(d float64) float64 { return d / 180 * math.Pi })
		f1("toDegrees", func(d float64) float64 { return d * 180 / math.Pi })
		f1("abs", math.Abs)
		f1("signum", func(d float64) float64 {
			if d > 0 {
				return 1
			} else if d < 0 {
				return -1
			}
			return d
		})
		f1("ulp", func(d float64) float64 { return math.Nextafter(math.Abs(d), math.Inf(1)) - math.Abs(d) })
		reg(class,
			"pow(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(javaPow(a[0].D(), a[1].D())), nil }),
			"atan2(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Atan2(a[0].D(), a[1].D())), nil }),
			"hypot(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Hypot(a[0].D(), a[1].D())), nil }),
			"IEEEremainder(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Remainder(a[0].D(), a[1].D())), nil }),
			"copySign(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Copysign(a[0].D(), a[1].D())), nil }),
			"copySign(FF)F", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Float(float32(math.Copysign(float64(a[0].F()), float64(a[1].F())))), nil
			}),
			"signum(F)F", nat(func(t *Thread, a []Value) (Value, *Object) {
				f := a[0].F()
				if f > 0 {
					return Float(1), nil
				} else if f < 0 {
					return Float(-1), nil
				}
				return Float(f), nil
			}),
			"abs(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				i := a[0].I()
				if i < 0 {
					i = -i
				}
				return Int(i), nil
			}),
			"abs(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				i := a[0].J()
				if i < 0 {
					i = -i
				}
				return Long(i), nil
			}),
			"abs(F)F", nat(func(t *Thread, a []Value) (Value, *Object) { return Float(float32(math.Abs(float64(a[0].F())))), nil }),
			"max(II)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(max(a[0].I(), a[1].I())), nil }),
			"min(II)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(min(a[0].I(), a[1].I())), nil }),
			"max(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(max(a[0].J(), a[1].J())), nil }),
			"min(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(min(a[0].J(), a[1].J())), nil }),
			"max(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(javaMax(a[0].D(), a[1].D())), nil }),
			"min(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(javaMin(a[0].D(), a[1].D())), nil }),
			"max(FF)F", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Float(float32(javaMax(float64(a[0].F()), float64(a[1].F())))), nil
			}),
			"min(FF)F", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Float(float32(javaMin(float64(a[0].F()), float64(a[1].F())))), nil
			}),
			"round(D)J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(javaRound(a[0].D())), nil }),
			"round(F)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(f2i(math.Floor(float64(a[0].F()) + 0.5))), nil }),
			"random()D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(rand.Float64()), nil }),
			"floorDiv(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].I(), a[1].I()
				if y == 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
				}
				q := x / y
				if (x%y != 0) && ((x < 0) != (y < 0)) {
					q--
				}
				return Int(q), nil
			}),
			"floorMod(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].I(), a[1].I()
				if y == 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
				}
				m := x % y
				if m != 0 && (m < 0) != (y < 0) {
					m += y
				}
				return Int(m), nil
			}),
			"floorDiv(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), a[1].J()
				if y == 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
				}
				q := x / y
				if (x%y != 0) && ((x < 0) != (y < 0)) {
					q--
				}
				return Long(q), nil
			}),
			"floorMod(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), a[1].J()
				if y == 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
				}
				m := x % y
				if m != 0 && (m < 0) != (y < 0) {
					m += y
				}
				return Long(m), nil
			}),
			"floorMod(JI)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), int64(a[1].I())
				if y == 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "/ by zero")
				}
				m := x % y
				if m != 0 && (m < 0) != (y < 0) {
					m += y
				}
				return Int(int32(m)), nil
			}),
			"addExact(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				r := int64(a[0].I()) + int64(a[1].I())
				if r != int64(int32(r)) {
					return void, t.throwNew("java/lang/ArithmeticException", "integer overflow")
				}
				return Int(int32(r)), nil
			}),
			"subtractExact(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				r := int64(a[0].I()) - int64(a[1].I())
				if r != int64(int32(r)) {
					return void, t.throwNew("java/lang/ArithmeticException", "integer overflow")
				}
				return Int(int32(r)), nil
			}),
			"multiplyExact(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				r := int64(a[0].I()) * int64(a[1].I())
				if r != int64(int32(r)) {
					return void, t.throwNew("java/lang/ArithmeticException", "integer overflow")
				}
				return Int(int32(r)), nil
			}),
			"addExact(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), a[1].J()
				r := x + y
				if (x^r)&(y^r) < 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "long overflow")
				}
				return Long(r), nil
			}),
			"subtractExact(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), a[1].J()
				r := x - y
				if (x^y)&(x^r) < 0 {
					return void, t.throwNew("java/lang/ArithmeticException", "long overflow")
				}
				return Long(r), nil
			}),
			"multiplyExact(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
				x, y := a[0].J(), a[1].J()
				hi, lo := bits.Mul64(uint64(abs64(x)), uint64(abs64(y)))
				r := x * y
				if hi != 0 || lo > math.MaxInt64 && !(lo == 1<<63 && (x < 0) != (y < 0)) || (x != 0 && r/x != y) {
					return void, t.throwNew("java/lang/ArithmeticException", "long overflow")
				}
				return Long(r), nil
			}),
			"negateExact(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].I() == math.MinInt32 {
					return void, t.throwNew("java/lang/ArithmeticException", "integer overflow")
				}
				return Int(-a[0].I()), nil
			}),
			"toIntExact(J)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].J() != int64(int32(a[0].J())) {
					return void, t.throwNew("java/lang/ArithmeticException", "integer overflow")
				}
				return Int(int32(a[0].J())), nil
			}),
			"floor(F)F", nat(func(t *Thread, a []Value) (Value, *Object) { return Float(float32(math.Floor(float64(a[0].F())))), nil }),
			"fma(DDD)D", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Double(math.FMA(a[0].D(), a[1].D(), a[2].D())), nil
			}),
			"nextUp(D)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Nextafter(a[0].D(), math.Inf(1))), nil }),
			"nextDown(D)D", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Double(math.Nextafter(a[0].D(), math.Inf(-1))), nil
			}),
			"nextAfter(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Nextafter(a[0].D(), a[1].D())), nil }),
			"getExponent(D)I", nat(func(t *Thread, a []Value) (Value, *Object) {
				return Int(int32((math.Float64bits(a[0].D())>>52)&0x7ff) - 1023), nil
			}),
			"scalb(DI)D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(math.Ldexp(a[0].D(), int(a[1].I()))), nil }),
		)
	}
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func boolHash(b bool) int32 {
	if b {
		return 1231
	}
	return 1237
}

// nativeOrNil returns an object's payload, or nil for a null reference.
func (o *Object) nativeOrNil() any {
	if o == nil {
		return nil
	}
	return o.native
}

// unboxedOf returns the payload of a boxed primitive.
func unboxedOf(k byte, v Value) any {
	switch k {
	case 'I':
		return v.I()
	case 'J':
		return v.J()
	case 'F':
		return v.F()
	case 'D':
		return v.D()
	case 'B':
		return int8(v.I())
	case 'S':
		return int16(v.I())
	case 'C':
		return uint16(v.I())
	case 'Z':
		return v.Z()
	}
	return nil
}

// javaBits returns doubleToLongBits or floatToIntBits, with one NaN.
func javaBits(f float64, size int) int64 {
	if size == 32 {
		if math.IsNaN(f) {
			return 0x7fc00000
		}
		return int64(int32(math.Float32bits(float32(f))))
	}
	if math.IsNaN(f) {
		return 0x7ff8000000000000
	}
	return int64(math.Float64bits(f))
}

func javaMax(a, b float64) float64 {
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		return math.NaN()
	case a == 0 && b == 0:
		if math.Signbit(a) {
			return b
		}
		return a
	}
	return math.Max(a, b)
}

func javaMin(a, b float64) float64 {
	switch {
	case math.IsNaN(a) || math.IsNaN(b):
		return math.NaN()
	case a == 0 && b == 0:
		if math.Signbit(a) {
			return a
		}
		return b
	}
	return math.Min(a, b)
}

func javaRound(d float64) int64 {
	if math.IsNaN(d) {
		return 0
	}
	return f2l(math.Floor(d + 0.5))
}

func javaPow(x, y float64) float64 {
	if math.IsNaN(y) || (math.IsNaN(x) && y != 0) {
		return math.NaN()
	}
	if (x == 1 || x == -1) && math.IsInf(y, 0) {
		return math.NaN()
	}
	return math.Pow(x, y)
}

func javaWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1C, 0x1D, 0x1E, 0x1F:
		return true
	case 0xA0, 0x2007, 0x202F:
		return false
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

func javaUpper(r rune) rune {
	if r == 'ß' {
		return r
	}
	return unicode.ToUpper(r)
}

// charType is Character.getType.
func charType(r rune) int32 {
	cats := []struct {
		t *unicode.RangeTable
		n int32
	}{{unicode.Lu, 1}, {unicode.Ll, 2}, {unicode.Lt, 3}, {unicode.Lm, 4}, {unicode.Lo, 5}, {unicode.Mn, 6}, {unicode.Me, 7}, {unicode.Mc, 8},
		{unicode.Nd, 9}, {unicode.Nl, 10}, {unicode.No, 11}, {unicode.Zs, 12}, {unicode.Zl, 13}, {unicode.Zp, 14}, {unicode.Cc, 15},
		{unicode.Cf, 16}, {unicode.Co, 18}, {unicode.Cs, 19}, {unicode.Pd, 20}, {unicode.Ps, 21}, {unicode.Pe, 22}, {unicode.Pc, 23},
		{unicode.Po, 24}, {unicode.Sm, 25}, {unicode.Sc, 26}, {unicode.Sk, 27}, {unicode.So, 28}, {unicode.Pi, 29}, {unicode.Pf, 30}}
	for _, c := range cats {
		if unicode.Is(c.t, r) {
			return c.n
		}
	}
	return 0
}
