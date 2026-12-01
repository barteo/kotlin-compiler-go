package vm

import (
	crand "crypto/rand"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
)

// java.math: BigInteger is a *big.Int payload, BigDecimal a *bigDec,
// MathContext a mathCtx. Values are immutable: natives never change a
// payload they didn't make.

type bigDec struct {
	u     *big.Int // the unscaled value
	scale int32
}

type mathCtx struct {
	prec int32
	mode int32 // a RoundingMode ordinal
}

// RoundingMode ordinals, which are also BigDecimal's ROUND_ constants.
const (
	roundUp = iota
	roundDown
	roundCeiling
	roundFloor
	roundHalfUp
	roundHalfDown
	roundHalfEven
	roundUnnecessary
)

var roundingNames = []string{"UP", "DOWN", "CEILING", "FLOOR", "HALF_UP", "HALF_DOWN", "HALF_EVEN", "UNNECESSARY"}

var (
	bigOne  = big.NewInt(1)
	bigTen  = big.NewInt(10)
	pow10s  [64]*big.Int
	errMsgs = struct{ rounding, overflow string }{"Rounding necessary", "Overflow"}
)

func init() {
	p := big.NewInt(1)
	for i := range pow10s {
		pow10s[i] = new(big.Int).Set(p)
		p.Mul(p, bigTen)
	}
}

// pow10 returns 10^n, n >= 0; callers don't change it.
func pow10(n int) *big.Int {
	if n < len(pow10s) {
		return pow10s[n]
	}
	return new(big.Int).Exp(bigTen, big.NewInt(int64(n)), nil)
}

// decDigits is the number of decimal digits of |x|, 1 for zero.
func decDigits(x *big.Int) int {
	if x.Sign() == 0 {
		return 1
	}
	n := int(float64(x.BitLen()) * 0.30102999566398120)
	if n < 1 {
		n = 1
	}
	a := new(big.Int).Abs(x)
	for a.Cmp(pow10(n)) >= 0 {
		n++
	}
	for n > 1 && a.Cmp(pow10(n-1)) < 0 {
		n--
	}
	return n
}

// roundDiv returns n/d rounded by mode; ok is false if mode is
// UNNECESSARY and the quotient isn't exact.
func roundDiv(n, d *big.Int, mode int32) (*big.Int, bool) {
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Sign() == 0 {
		return q, true
	}
	sign := n.Sign() * d.Sign()
	inc := false
	switch mode {
	case roundUp:
		inc = true
	case roundCeiling:
		inc = sign > 0
	case roundFloor:
		inc = sign < 0
	case roundHalfUp, roundHalfDown, roundHalfEven:
		r2 := new(big.Int).Abs(r)
		r2.Lsh(r2, 1)
		switch c := r2.Cmp(new(big.Int).Abs(d)); {
		case c > 0:
			inc = true
		case c == 0:
			inc = mode == roundHalfUp || mode == roundHalfEven && q.Bit(0) == 1
		}
	case roundUnnecessary:
		return nil, false
	}
	if inc {
		q.Add(q, big.NewInt(int64(sign)))
	}
	return q, true
}

// ---- BigInteger ----

func (t *Thread) bigInt(x *big.Int) Value {
	o := t.vm.alloc(t.vm.mustLoad("java/math/BigInteger"))
	o.native = x
	return Ref(o)
}

func bigOf(o *Object) *big.Int {
	if x, ok := o.native.(*big.Int); ok {
		return x
	}
	return new(big.Int)
}

// bigHash is BigInteger.hashCode: over the magnitude's 32-bit words.
func bigHash(x *big.Int) int32 {
	var h int32
	b := new(big.Int).Abs(x).Bytes()
	for len(b)%4 != 0 {
		b = append([]byte{0}, b...)
	}
	for i := 0; i < len(b); i += 4 {
		w := int32(uint32(b[i])<<24 | uint32(b[i+1])<<16 | uint32(b[i+2])<<8 | uint32(b[i+3]))
		h = 31*h + w
	}
	return h * int32(x.Sign())
}

// lowBits is x's two's complement low 64 bits.
func lowBits(x *big.Int) int64 {
	if x.IsInt64() {
		return x.Int64()
	}
	m := new(big.Int).And(x, new(big.Int).SetUint64(math.MaxUint64))
	return int64(m.Uint64())
}

// twosBytes is BigInteger.toByteArray.
func twosBytes(x *big.Int) []int8 {
	n := bitLength(x)/8 + 1
	m := new(big.Int).Lsh(bigOne, uint(8*n))
	v := new(big.Int).Mod(x, m)
	b := v.Bytes()
	out := make([]int8, n)
	for i, c := range b {
		out[n-len(b)+i] = int8(c)
	}
	return out
}

func fromTwos(b []int8) *big.Int {
	u := make([]byte, len(b))
	for i, c := range b {
		u[i] = byte(c)
	}
	x := new(big.Int).SetBytes(u)
	if len(b) > 0 && b[0] < 0 {
		x.Sub(x, new(big.Int).Lsh(bigOne, uint(8*len(b))))
	}
	return x
}

func bitLength(x *big.Int) int {
	if x.Sign() < 0 {
		return new(big.Int).Not(x).BitLen()
	}
	return x.BitLen()
}

func i8sOf(o *Object) []int8 {
	if b, ok := o.native.([]int8); ok {
		return b
	}
	return nil
}

func (t *Thread) parseBigInt(s string, radix int32) (*big.Int, *Object) {
	if radix < 2 || radix > 36 {
		return nil, t.throwNew("java/lang/NumberFormatException", "Radix out of range")
	}
	if s == "" {
		return nil, t.throwNew("java/lang/NumberFormatException", "Zero length BigInteger")
	}
	body := strings.TrimLeft(s, "+-")
	if len(s)-len(body) > 1 || body == "" || strings.ContainsAny(body, "_") {
		return nil, t.throwNew("java/lang/NumberFormatException", forInput(s, radix))
	}
	x, ok := new(big.Int).SetString(s, int(radix))
	if !ok {
		return nil, t.throwNew("java/lang/NumberFormatException", forInput(s, radix))
	}
	return x, nil
}

func forInput(s string, radix int32) string {
	msg := `For input string: "` + s + `"`
	if radix != 10 {
		msg += " under radix " + strconv.Itoa(int(radix))
	}
	return msg
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const bi = "java/math/BigInteger"
	const biD = "Ljava/math/BigInteger;"
	// un and bin are natives of BigInteger methods with zero and one
	// BigInteger arguments.
	un := func(f func(t *Thread, x *big.Int) (Value, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) { return f(t, bigOf(a[0].R)) }
	}
	bin := func(f func(t *Thread, x, y *big.Int) (Value, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return f(t, bigOf(a[0].R), bigOf(a[1].R))
		}
	}
	arith := func(f func(z, x, y *big.Int) *big.Int) Native {
		return bin(func(t *Thread, x, y *big.Int) (Value, *Object) { return t.bigInt(f(new(big.Int), x, y)), nil })
	}
	divZero := func(t *Thread) *Object {
		return t.throwNew("java/lang/ArithmeticException", "BigInteger divide by zero")
	}
	set := func(a []Value, x *big.Int) (Value, *Object) {
		a[0].R.native = x
		return void, nil
	}
	exact := func(what string, lo, hi int64) Native {
		return un(func(t *Thread, x *big.Int) (Value, *Object) {
			if !x.IsInt64() || x.Int64() < lo || x.Int64() > hi {
				return void, t.throwNew("java/lang/ArithmeticException", "BigInteger out of "+what+" range")
			}
			if what == "long" {
				return Long(x.Int64()), nil
			}
			return Int(int32(x.Int64())), nil
		})
	}
	randomBits := func(t *Thread, n int32, rnd *Object) (*big.Int, *Object) {
		if n < 0 {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "numBits must be non-negative")
		}
		if n == 0 {
			return new(big.Int), nil
		}
		nb := (int(n) + 7) / 8
		arr := &Object{class: t.vm.mustLoad("[B"), native: make([]int8, nb)}
		if _, exc := t.vcall(rnd, "nextBytes", "([B)V", Ref(arr)); exc != nil {
			return nil, exc
		}
		b := arr.native.([]int8)
		excess := 8*nb - int(n)
		b[0] &= int8((1 << (8 - excess)) - 1)
		u := make([]byte, nb)
		for i, c := range b {
			u[i] = byte(c)
		}
		return new(big.Int).SetBytes(u), nil
	}
	reg(bi,
		"<init>(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			x, exc := t.parseBigInt(jstr(a[1]), 10)
			if exc != nil {
				return void, exc
			}
			return set(a, x)
		}),
		"<init>(Ljava/lang/String;I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			x, exc := t.parseBigInt(jstr(a[1]), a[2].I())
			if exc != nil {
				return void, exc
			}
			return set(a, x)
		}),
		"<init>([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := i8sOf(a[1].R)
			if len(b) == 0 {
				return void, t.throwNew("java/lang/NumberFormatException", "Zero length BigInteger")
			}
			return set(a, fromTwos(b))
		}),
		"<init>([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := i8sOf(a[1].R)
			off, n := int(a[2].I()), int(a[3].I())
			if off < 0 || n < 0 || off+n > len(b) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "")
			}
			if n == 0 {
				return void, t.throwNew("java/lang/NumberFormatException", "Zero length BigInteger")
			}
			return set(a, fromTwos(b[off:off+n]))
		}),
		"<init>(I[B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.signMag(a, a[1].I(), i8sOf(a[2].R))
		}),
		"<init>(I[BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b := i8sOf(a[2].R)
			off, n := int(a[3].I()), int(a[4].I())
			if off < 0 || n < 0 || off+n > len(b) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "")
			}
			return t.signMag(a, a[1].I(), b[off:off+n])
		}),
		"<init>(ILjava/util/Random;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			x, exc := randomBits(t, a[1].I(), a[2].R)
			if exc != nil {
				return void, exc
			}
			return set(a, x)
		}),
		"<init>(IILjava/util/Random;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 2 {
				return void, t.throwNew("java/lang/ArithmeticException", "bitLength < 2")
			}
			p, err := crand.Prime(crand.Reader, int(a[1].I()))
			if err != nil {
				return void, t.throwNew("java/lang/ArithmeticException", err.Error())
			}
			return set(a, p)
		}),
		"probablePrime(ILjava/util/Random;)"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].I() < 2 {
				return void, t.throwNew("java/lang/ArithmeticException", "bitLength < 2")
			}
			p, err := crand.Prime(crand.Reader, int(a[0].I()))
			if err != nil {
				return void, t.throwNew("java/lang/ArithmeticException", err.Error())
			}
			return t.bigInt(p), nil
		}),
		"nextProbablePrime()"+biD, un(func(t *Thread, x *big.Int) (Value, *Object) {
			if x.Sign() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "start < 0: "+x.String())
			}
			p := new(big.Int).Add(x, bigOne)
			for p.Cmp(big.NewInt(2)) < 0 || !p.ProbablyPrime(20) {
				p.Add(p, bigOne)
			}
			return t.bigInt(p), nil
		}),
		"valueOf(J)"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.bigInt(big.NewInt(a[0].J())), nil
		}),
		"add("+biD+")"+biD, arith((*big.Int).Add),
		"subtract("+biD+")"+biD, arith((*big.Int).Sub),
		"multiply("+biD+")"+biD, arith((*big.Int).Mul),
		"parallelMultiply("+biD+")"+biD, arith((*big.Int).Mul),
		"and("+biD+")"+biD, arith((*big.Int).And),
		"or("+biD+")"+biD, arith((*big.Int).Or),
		"xor("+biD+")"+biD, arith((*big.Int).Xor),
		"andNot("+biD+")"+biD, arith((*big.Int).AndNot),
		"gcd("+biD+")"+biD, arith(func(z, x, y *big.Int) *big.Int {
			return z.GCD(nil, nil, new(big.Int).Abs(x), new(big.Int).Abs(y))
		}),
		"divide("+biD+")"+biD, bin(func(t *Thread, x, y *big.Int) (Value, *Object) {
			if y.Sign() == 0 {
				return void, divZero(t)
			}
			return t.bigInt(new(big.Int).Quo(x, y)), nil
		}),
		"remainder("+biD+")"+biD, bin(func(t *Thread, x, y *big.Int) (Value, *Object) {
			if y.Sign() == 0 {
				return void, divZero(t)
			}
			return t.bigInt(new(big.Int).Rem(x, y)), nil
		}),
		"divideAndRemainder("+biD+")[Ljava/math/BigInteger;", bin(func(t *Thread, x, y *big.Int) (Value, *Object) {
			if y.Sign() == 0 {
				return void, divZero(t)
			}
			q, r := new(big.Int).QuoRem(x, y, new(big.Int))
			return Ref(t.vm.NewObjectArray(bi, []*Object{t.bigInt(q).R, t.bigInt(r).R})), nil
		}),
		"mod("+biD+")"+biD, bin(func(t *Thread, x, y *big.Int) (Value, *Object) {
			if y.Sign() <= 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "BigInteger: modulus not positive")
			}
			return t.bigInt(new(big.Int).Mod(x, y)), nil
		}),
		"modInverse("+biD+")"+biD, bin(func(t *Thread, x, m *big.Int) (Value, *Object) {
			if m.Sign() <= 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "BigInteger: modulus not positive")
			}
			if m.Cmp(bigOne) == 0 {
				return t.bigInt(new(big.Int)), nil
			}
			z := new(big.Int).ModInverse(new(big.Int).Mod(x, m), m)
			if z == nil {
				return void, t.throwNew("java/lang/ArithmeticException", "BigInteger not invertible.")
			}
			return t.bigInt(z), nil
		}),
		"modPow("+biD+biD+")"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			x, e, m := bigOf(a[0].R), bigOf(a[1].R), bigOf(a[2].R)
			if m.Sign() <= 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "BigInteger: modulus not positive")
			}
			base := new(big.Int).Mod(x, m)
			if e.Sign() < 0 {
				base = base.ModInverse(base, m)
				if base == nil {
					return void, t.throwNew("java/lang/ArithmeticException", "BigInteger not invertible.")
				}
				e = new(big.Int).Neg(e)
			}
			return t.bigInt(new(big.Int).Exp(base, e, m)), nil
		}),
		"pow(I)"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Negative exponent")
			}
			return t.bigInt(new(big.Int).Exp(bigOf(a[0].R), big.NewInt(int64(a[1].I())), nil)), nil
		}),
		"sqrt()"+biD, un(func(t *Thread, x *big.Int) (Value, *Object) {
			if x.Sign() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Negative BigInteger")
			}
			return t.bigInt(new(big.Int).Sqrt(x)), nil
		}),
		"sqrtAndRemainder()[Ljava/math/BigInteger;", un(func(t *Thread, x *big.Int) (Value, *Object) {
			if x.Sign() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Negative BigInteger")
			}
			s := new(big.Int).Sqrt(x)
			r := new(big.Int).Sub(x, new(big.Int).Mul(s, s))
			return Ref(t.vm.NewObjectArray(bi, []*Object{t.bigInt(s).R, t.bigInt(r).R})), nil
		}),
		"abs()"+biD, un(func(t *Thread, x *big.Int) (Value, *Object) { return t.bigInt(new(big.Int).Abs(x)), nil }),
		"negate()"+biD, un(func(t *Thread, x *big.Int) (Value, *Object) { return t.bigInt(new(big.Int).Neg(x)), nil }),
		"not()"+biD, un(func(t *Thread, x *big.Int) (Value, *Object) { return t.bigInt(new(big.Int).Not(x)), nil }),
		"signum()I", un(func(t *Thread, x *big.Int) (Value, *Object) { return Int(int32(x.Sign())), nil }),
		"shiftLeft(I)"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, n := bigOf(a[0].R), a[1].I()
			if n >= 0 {
				return t.bigInt(new(big.Int).Lsh(x, uint(n))), nil
			}
			return t.bigInt(new(big.Int).Rsh(x, uint(-int64(n)))), nil
		}),
		"shiftRight(I)"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, n := bigOf(a[0].R), a[1].I()
			if n >= 0 {
				return t.bigInt(new(big.Int).Rsh(x, uint(n))), nil
			}
			return t.bigInt(new(big.Int).Lsh(x, uint(-int64(n)))), nil
		}),
		"testBit(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Negative bit address")
			}
			return Bool(bigOf(a[0].R).Bit(int(a[1].I())) == 1), nil
		}),
		"getLowestSetBit()I", un(func(t *Thread, x *big.Int) (Value, *Object) {
			if x.Sign() == 0 {
				return Int(-1), nil
			}
			return Int(int32(new(big.Int).Abs(x).TrailingZeroBits())), nil
		}),
		"bitLength()I", un(func(t *Thread, x *big.Int) (Value, *Object) { return Int(int32(bitLength(x))), nil }),
		"bitCount()I", un(func(t *Thread, x *big.Int) (Value, *Object) {
			y := x
			if x.Sign() < 0 {
				y = new(big.Int).Not(x)
			}
			n := 0
			for _, w := range y.Bits() {
				for ; w != 0; w &= w - 1 {
					n++
				}
			}
			return Int(int32(n)), nil
		}),
		"isProbablePrime(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() <= 0 {
				return Bool(true), nil
			}
			x := new(big.Int).Abs(bigOf(a[0].R))
			return Bool(x.Cmp(bigOne) > 0 && x.ProbablyPrime(20)), nil
		}),
		"compareTo("+biD+")I", bin(func(t *Thread, x, y *big.Int) (Value, *Object) { return Int(int32(x.Cmp(y))), nil }),
		"compareTo(Ljava/lang/Object;)I", bin(func(t *Thread, x, y *big.Int) (Value, *Object) { return Int(int32(x.Cmp(y))), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			y, ok := a[1].R.nativeOrNil().(*big.Int)
			return Bool(ok && bigOf(a[0].R).Cmp(y) == 0), nil
		}),
		"min("+biD+")"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if bigOf(a[0].R).Cmp(bigOf(a[1].R)) <= 0 {
				return a[0], nil
			}
			return a[1], nil
		}),
		"max("+biD+")"+biD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if bigOf(a[0].R).Cmp(bigOf(a[1].R)) >= 0 {
				return a[0], nil
			}
			return a[1], nil
		}),
		"hashCode()I", un(func(t *Thread, x *big.Int) (Value, *Object) { return Int(bigHash(x)), nil }),
		"toString()Ljava/lang/String;", un(func(t *Thread, x *big.Int) (Value, *Object) { return t.str(x.String()), nil }),
		"toString(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := int(a[1].I())
			if r < 2 || r > 36 {
				r = 10
			}
			return t.str(bigOf(a[0].R).Text(r)), nil
		}),
		"toByteArray()[B", un(func(t *Thread, x *big.Int) (Value, *Object) {
			return Ref(&Object{class: t.vm.mustLoad("[B"), native: twosBytes(x)}), nil
		}),
		"intValue()I", un(func(t *Thread, x *big.Int) (Value, *Object) { return Int(int32(lowBits(x))), nil }),
		"longValue()J", un(func(t *Thread, x *big.Int) (Value, *Object) { return Long(lowBits(x)), nil }),
		"floatValue()F", un(func(t *Thread, x *big.Int) (Value, *Object) {
			f, _ := new(big.Float).SetInt(x).Float32()
			return Float(f), nil
		}),
		"doubleValue()D", un(func(t *Thread, x *big.Int) (Value, *Object) {
			f, _ := new(big.Float).SetInt(x).Float64()
			return Double(f), nil
		}),
		"longValueExact()J", exact("long", math.MinInt64, math.MaxInt64),
		"intValueExact()I", exact("int", math.MinInt32, math.MaxInt32),
		"shortValueExact()S", exact("short", math.MinInt16, math.MaxInt16),
		"byteValueExact()B", exact("byte", math.MinInt8, math.MaxInt8),
	)
	bitOp := func(f func(x *big.Int, i int) *big.Int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Negative bit address")
			}
			return t.bigInt(f(bigOf(a[0].R), int(a[1].I()))), nil
		})
	}
	reg(bi,
		"setBit(I)"+biD, bitOp(func(x *big.Int, i int) *big.Int { return new(big.Int).SetBit(x, i, 1) }),
		"clearBit(I)"+biD, bitOp(func(x *big.Int, i int) *big.Int { return new(big.Int).SetBit(x, i, 0) }),
		"flipBit(I)"+biD, bitOp(func(x *big.Int, i int) *big.Int { return new(big.Int).SetBit(x, i, x.Bit(i)^1) }),
	)
	clinits[bi] = func(t *Thread, c *Class) *Object {
		for _, k := range []struct {
			n string
			v int64
		}{{"ZERO", 0}, {"ONE", 1}, {"TWO", 2}, {"TEN", 10}} {
			setStatic(c, k.n, t.bigInt(big.NewInt(k.v)))
		}
		return nil
	}
	regBigDecimal()
}

func (t *Thread) signMag(a []Value, sign int32, b []int8) (Value, *Object) {
	if sign < -1 || sign > 1 {
		return void, t.throwNew("java/lang/NumberFormatException", "Invalid signum value")
	}
	u := make([]byte, len(b))
	for i, c := range b {
		u[i] = byte(c)
	}
	x := new(big.Int).SetBytes(u)
	if sign == 0 && x.Sign() != 0 {
		return void, t.throwNew("java/lang/NumberFormatException", "signum-magnitude mismatch")
	}
	if sign < 0 {
		x.Neg(x)
	}
	a[0].R.native = x
	return void, nil
}

// ---- BigDecimal ----

func (t *Thread) bigDecimal(d bigDec) Value {
	o := t.vm.alloc(t.vm.mustLoad("java/math/BigDecimal"))
	o.native = &d
	return Ref(o)
}

func decOf(o *Object) bigDec {
	if d, ok := o.native.(*bigDec); ok {
		return *d
	}
	return bigDec{u: new(big.Int)}
}

// rescale returns d's unscaled value at scale s >= d.scale.
func (d bigDec) rescale(s int32) *big.Int {
	if s == d.scale {
		return d.u
	}
	return new(big.Int).Mul(d.u, pow10(int(s-d.scale)))
}

func (d bigDec) cmp(e bigDec) int {
	s := max(d.scale, e.scale)
	return d.rescale(s).Cmp(e.rescale(s))
}

// strip removes trailing zeros while the scale is above pref.
func (d bigDec) strip(pref int64) bigDec {
	u, s := d.u, d.scale
	if u.Sign() == 0 {
		return d
	}
	q, r := new(big.Int), new(big.Int)
	for int64(s) > pref {
		q.QuoRem(u, bigTen, r)
		if r.Sign() != 0 {
			break
		}
		u = new(big.Int).Set(q)
		s--
	}
	return bigDec{u, s}
}

func (d bigDec) String() string { return d.format(false) }

// format is toString, or toEngineeringString if eng.
func (d bigDec) format(eng bool) string {
	coeff := new(big.Int).Abs(d.u).String()
	sign := ""
	if d.u.Sign() < 0 {
		sign = "-"
	}
	adjusted := -int64(d.scale) + int64(len(coeff)-1)
	if d.scale >= 0 && adjusted >= -6 {
		return sign + plain(coeff, int(d.scale))
	}
	if !eng {
		s := coeff[:1]
		if len(coeff) > 1 {
			s += "." + coeff[1:]
		}
		return sign + s + exponent(adjusted)
	}
	sig := int(adjusted % 3)
	if sig < 0 {
		sig += 3
	}
	adjusted -= int64(sig)
	sig++
	var b strings.Builder
	if d.u.Sign() == 0 {
		switch sig {
		case 1:
			b.WriteString("0")
		case 2:
			b.WriteString("0.00")
			adjusted += 3
		case 3:
			b.WriteString("0.0")
			adjusted += 3
		}
	} else if sig >= len(coeff) {
		b.WriteString(coeff)
		b.WriteString(strings.Repeat("0", sig-len(coeff)))
	} else {
		b.WriteString(coeff[:sig])
		b.WriteString(".")
		b.WriteString(coeff[sig:])
	}
	if adjusted != 0 {
		b.WriteString(exponent(adjusted))
	}
	return sign + b.String()
}

func exponent(adj int64) string {
	if adj >= 0 {
		return "E+" + strconv.FormatInt(adj, 10)
	}
	return "E" + strconv.FormatInt(adj, 10)
}

// plain places a decimal point scale digits from coeff's end.
func plain(coeff string, scale int) string {
	switch {
	case scale == 0:
		return coeff
	case len(coeff) > scale:
		return coeff[:len(coeff)-scale] + "." + coeff[len(coeff)-scale:]
	}
	return "0." + strings.Repeat("0", scale-len(coeff)) + coeff
}

func (d bigDec) plainString() string {
	if d.scale == 0 {
		return d.u.String()
	}
	if d.scale < 0 {
		if d.u.Sign() == 0 {
			return "0"
		}
		return d.u.String() + strings.Repeat("0", int(-d.scale))
	}
	coeff := new(big.Int).Abs(d.u).String()
	sign := ""
	if d.u.Sign() < 0 {
		sign = "-"
	}
	return sign + plain(coeff, int(d.scale))
}

// parseDecimal parses BigDecimal's string form.
func parseDecimal(s string) (bigDec, bool) {
	i := 0
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var digits strings.Builder
	scale := int64(0)
	seenDot, seenDigit := false, false
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits.WriteByte(c)
			seenDigit = true
			if seenDot {
				scale++
			}
			continue
		case c == '.' && !seenDot:
			seenDot = true
			continue
		}
		break
	}
	if !seenDigit {
		return bigDec{}, false
	}
	if i < len(s) {
		if s[i] != 'e' && s[i] != 'E' {
			return bigDec{}, false
		}
		e, err := strconv.ParseInt(s[i+1:], 10, 32)
		if err != nil || s[i+1:] == "" {
			return bigDec{}, false
		}
		scale -= e
	}
	if scale > math.MaxInt32 || scale < math.MinInt32 {
		return bigDec{}, false
	}
	u, _ := new(big.Int).SetString(digits.String(), 10)
	if neg {
		u.Neg(u)
	}
	return bigDec{u, int32(scale)}, true
}

// decOfFloat is new BigDecimal(double): the double's exact value.
func decOfFloat(f float64) bigDec {
	if f == 0 {
		return bigDec{u: new(big.Int)}
	}
	bits := math.Float64bits(f)
	exp := int((bits >> 52) & 0x7ff)
	mant := int64(bits & (1<<52 - 1))
	if exp == 0 {
		exp = 1
	} else {
		mant |= 1 << 52
	}
	exp -= 1075
	for mant&1 == 0 {
		mant >>= 1
		exp++
	}
	u := big.NewInt(mant)
	if f < 0 {
		u.Neg(u)
	}
	if exp >= 0 {
		return bigDec{u.Lsh(u, uint(exp)), 0}
	}
	five := new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(-exp)), nil)
	return bigDec{u.Mul(u, five), int32(-exp)}
}

func (d bigDec) rat() *big.Rat {
	r := new(big.Rat).SetInt(d.u)
	if d.scale > 0 {
		return r.Quo(r, new(big.Rat).SetInt(pow10(int(d.scale))))
	}
	if d.scale < 0 {
		return r.Mul(r, new(big.Rat).SetInt(pow10(int(-d.scale))))
	}
	return r
}

func (t *Thread) roundingNecessary() *Object {
	return t.throwNew("java/lang/ArithmeticException", errMsgs.rounding)
}

// setScale is BigDecimal.setScale.
func (t *Thread) setScale(d bigDec, s int32, mode int32) (bigDec, *Object) {
	if s >= d.scale {
		return bigDec{d.rescale(s), s}, nil
	}
	q, ok := roundDiv(d.u, pow10(int(d.scale-s)), mode)
	if !ok {
		return bigDec{}, t.roundingNecessary()
	}
	return bigDec{q, s}, nil
}

// round rounds d to mc's precision.
func (t *Thread) roundMC(d bigDec, mc mathCtx) (bigDec, *Object) {
	if mc.prec == 0 {
		return d, nil
	}
	p := decDigits(d.u)
	if p <= int(mc.prec) {
		return d, nil
	}
	drop := p - int(mc.prec)
	q, ok := roundDiv(d.u, pow10(drop), mc.mode)
	if !ok {
		return bigDec{}, t.roundingNecessary()
	}
	s := d.scale - int32(drop)
	if decDigits(q) > int(mc.prec) {
		q.Quo(q, bigTen)
		s--
	}
	return bigDec{q, s}, nil
}

// divScaled is d/e rounded to scale s.
func (t *Thread) divScaled(d, e bigDec, s int32, mode int32) (bigDec, *Object) {
	if e.u.Sign() == 0 {
		return bigDec{}, t.divByZero(d)
	}
	n, m := d.u, e.u
	// d/e = (d.u/e.u) * 10^(e.scale-d.scale); the result's unscaled
	// value is that times 10^s.
	k := int(s) - int(d.scale) + int(e.scale)
	if k >= 0 {
		n = new(big.Int).Mul(n, pow10(k))
	} else {
		m = new(big.Int).Mul(m, pow10(-k))
	}
	q, ok := roundDiv(n, m, mode)
	if !ok {
		return bigDec{}, t.roundingNecessary()
	}
	return bigDec{q, s}, nil
}

func (t *Thread) divByZero(d bigDec) *Object {
	if d.u.Sign() == 0 {
		return t.throwNew("java/lang/ArithmeticException", "Division undefined")
	}
	return t.throwNew("java/lang/ArithmeticException", "Division by zero")
}

func clampScale(s int64) int32 {
	return int32(max(math.MinInt32, min(math.MaxInt32, s)))
}

// divExact is BigDecimal.divide(BigDecimal).
func (t *Thread) divExact(d, e bigDec) (bigDec, *Object) {
	if e.u.Sign() == 0 {
		return bigDec{}, t.divByZero(d)
	}
	pref := int64(d.scale) - int64(e.scale)
	if d.u.Sign() == 0 {
		return bigDec{new(big.Int), clampScale(pref)}, nil
	}
	r := new(big.Rat).SetFrac(d.u, e.u) // the value is r * 10^-pref
	den := new(big.Int).Set(r.Denom())
	twos, fives := 0, 0
	five := big.NewInt(5)
	for den.Bit(0) == 0 {
		den.Rsh(den, 1)
		twos++
	}
	m := new(big.Int)
	for {
		q, rem := new(big.Int).QuoRem(den, five, m)
		if rem.Sign() != 0 {
			break
		}
		den = q
		fives++
	}
	if den.Cmp(bigOne) != 0 {
		return bigDec{}, t.throwNew("java/lang/ArithmeticException", "Non-terminating decimal expansion; no exact representable decimal result.")
	}
	k := max(twos, fives)
	u := new(big.Int).Mul(r.Num(), pow10(k))
	u.Quo(u, r.Denom())
	res := bigDec{u, clampScale(pref + int64(k))}
	return res.strip(pref), nil
}

// divMC is BigDecimal.divide(BigDecimal, MathContext).
func (t *Thread) divMC(d, e bigDec, mc mathCtx) (bigDec, *Object) {
	if mc.prec == 0 {
		return t.divExact(d, e)
	}
	if e.u.Sign() == 0 {
		return bigDec{}, t.divByZero(d)
	}
	pref := int64(d.scale) - int64(e.scale)
	if d.u.Sign() == 0 {
		return bigDec{new(big.Int), clampScale(pref)}, nil
	}
	an, ad := new(big.Int).Abs(d.u), new(big.Int).Abs(e.u)
	k := int(mc.prec) - (decDigits(an) - decDigits(ad))
	quo := func(k int) (*big.Int, *big.Int) {
		if k >= 0 {
			return new(big.Int).Mul(d.u, pow10(k)), e.u
		}
		return d.u, new(big.Int).Mul(e.u, pow10(-k))
	}
	n, m := quo(k)
	if decDigits(new(big.Int).Quo(n, m)) < int(mc.prec) {
		k++
		n, m = quo(k)
	}
	q, ok := roundDiv(n, m, mc.mode)
	if !ok {
		return bigDec{}, t.roundingNecessary()
	}
	s := pref + int64(k)
	if decDigits(q) > int(mc.prec) {
		q.Quo(q, bigTen)
		s--
	}
	return bigDec{q, clampScale(s)}.strip(pref), nil
}

// divInt is BigDecimal.divideToIntegralValue.
func (t *Thread) divInt(d, e bigDec) (bigDec, *Object) {
	if e.u.Sign() == 0 {
		return bigDec{}, t.divByZero(d)
	}
	pref := int64(d.scale) - int64(e.scale)
	s := max(d.scale, e.scale)
	q := new(big.Int).Quo(d.rescale(s), e.rescale(s))
	if q.Sign() == 0 {
		return bigDec{q, clampScale(pref)}, nil
	}
	r := bigDec{q, 0}
	if pref > 0 {
		return bigDec{r.rescale(int32(pref)), int32(pref)}, nil
	}
	return r.strip(pref), nil
}

func (t *Thread) mathCtx(o *Object) (mathCtx, *Object) {
	if o == nil {
		return mathCtx{}, t.npe("")
	}
	if mc, ok := o.native.(mathCtx); ok {
		return mc, nil
	}
	return mathCtx{mode: roundHalfUp}, nil
}

func (t *Thread) roundingMode(o *Object) (int32, *Object) {
	if o == nil {
		return 0, t.npe("")
	}
	return enumOf(o).ordinal, nil
}

func (t *Thread) roundingConst(ord int32) (*Object, *Object) {
	cs, exc := t.enumConstants(t.vm.mustLoad("java/math/RoundingMode"))
	if exc != nil {
		return nil, exc
	}
	return cs[ord], nil
}

func regBigDecimal() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const bd = "java/math/BigDecimal"
	const bdD = "Ljava/math/BigDecimal;"
	const mcD = "Ljava/math/MathContext;"
	const rmD = "Ljava/math/RoundingMode;"
	ret := func(t *Thread, d bigDec, exc *Object) (Value, *Object) {
		if exc != nil {
			return void, exc
		}
		return t.bigDecimal(d), nil
	}
	un := func(f func(t *Thread, d bigDec) (Value, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) { return f(t, decOf(a[0].R)) }
	}
	bin := func(f func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			d, exc := f(t, decOf(a[0].R), decOf(a[1].R), a)
			return ret(t, d, exc)
		}
	}
	// withMC rounds the result of f by the MathContext in the last
	// argument.
	withMC := func(f func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object)) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			mc, exc := t.mathCtx(a[len(a)-1].R)
			if exc != nil {
				return void, exc
			}
			var e bigDec
			if len(a) > 2 {
				if a[1].R == nil {
					return void, t.npe("")
				}
				e = decOf(a[1].R)
			}
			d, exc := f(t, decOf(a[0].R), e, a)
			if exc != nil {
				return void, exc
			}
			d, exc = t.roundMC(d, mc)
			return ret(t, d, exc)
		}
	}
	add := func(t *Thread, d, e bigDec, _ []Value) (bigDec, *Object) {
		s := max(d.scale, e.scale)
		return bigDec{new(big.Int).Add(d.rescale(s), e.rescale(s)), s}, nil
	}
	sub := func(t *Thread, d, e bigDec, _ []Value) (bigDec, *Object) {
		s := max(d.scale, e.scale)
		return bigDec{new(big.Int).Sub(d.rescale(s), e.rescale(s)), s}, nil
	}
	mul := func(t *Thread, d, e bigDec, _ []Value) (bigDec, *Object) {
		return bigDec{new(big.Int).Mul(d.u, e.u), clampScale(int64(d.scale) + int64(e.scale))}, nil
	}
	neg := func(t *Thread, d, _ bigDec, _ []Value) (bigDec, *Object) {
		return bigDec{new(big.Int).Neg(d.u), d.scale}, nil
	}
	abs := func(t *Thread, d, _ bigDec, _ []Value) (bigDec, *Object) {
		return bigDec{new(big.Int).Abs(d.u), d.scale}, nil
	}
	ident := func(t *Thread, d, _ bigDec, _ []Value) (bigDec, *Object) { return d, nil }
	pow := func(t *Thread, d, _ bigDec, a []Value) (bigDec, *Object) {
		n := a[1].I()
		if n < 0 || n > 999999999 {
			return bigDec{}, t.throwNew("java/lang/ArithmeticException", "Invalid operation")
		}
		return bigDec{new(big.Int).Exp(d.u, big.NewInt(int64(n)), nil), clampScale(int64(d.scale) * int64(n))}, nil
	}
	rem := func(t *Thread, d, e bigDec, _ []Value) (bigDec, *Object) {
		q, exc := t.divInt(d, e)
		if exc != nil {
			return bigDec{}, exc
		}
		p, _ := mul(t, q, e, nil)
		return sub(t, d, p, nil)
	}
	set := func(a []Value, d bigDec) (Value, *Object) {
		a[0].R.native = &d
		return void, nil
	}
	setMC := func(t *Thread, a []Value, d bigDec, mco *Object) (Value, *Object) {
		mc, exc := t.mathCtx(mco)
		if exc != nil {
			return void, exc
		}
		d, exc = t.roundMC(d, mc)
		if exc != nil {
			return void, exc
		}
		return set(a, d)
	}
	parse := func(t *Thread, s string) (bigDec, *Object) {
		d, ok := parseDecimal(s)
		if !ok {
			msg := "Character array is missing \"exponent\" mark 'e' or 'E'."
			for _, c := range s {
				if !(c >= '0' && c <= '9' || c == '.' || c == '+' || c == '-' || c == 'e' || c == 'E') {
					msg = "Character " + string(c) + " is neither a decimal digit number, decimal point, nor \"e\" notation exponential mark."
					break
				}
			}
			if s == "" {
				msg = "Index 0 out of bounds for length 0"
			}
			return d, t.throwNew("java/lang/NumberFormatException", msg)
		}
		return d, nil
	}
	chars := func(o *Object, off, n int32) (string, bool) {
		cs, ok := o.native.([]uint16)
		if !ok || off < 0 || n < 0 || int(off)+int(n) > len(cs) {
			return "", false
		}
		return string(utf16.Decode(cs[off : off+n])), true
	}
	ctor := func(src func(t *Thread, a []Value) (bigDec, *Object), mc bool) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			d, exc := src(t, a)
			if exc != nil {
				return void, exc
			}
			if mc {
				return setMC(t, a, d, a[len(a)-1].R)
			}
			return set(a, d)
		}
	}
	fromString := func(t *Thread, a []Value) (bigDec, *Object) {
		if a[1].R == nil {
			return bigDec{}, t.npe("")
		}
		return parse(t, jstr(a[1]))
	}
	fromChars := func(t *Thread, a []Value) (bigDec, *Object) {
		if a[1].R == nil {
			return bigDec{}, t.npe("")
		}
		s, ok := chars(a[1].R, 0, int32(a[1].R.ArrayLength()))
		if !ok {
			return bigDec{}, t.throwNew("java/lang/NumberFormatException", "")
		}
		return parse(t, s)
	}
	fromCharRange := func(t *Thread, a []Value) (bigDec, *Object) {
		if a[1].R == nil {
			return bigDec{}, t.npe("")
		}
		s, ok := chars(a[1].R, a[2].I(), a[3].I())
		if !ok {
			return bigDec{}, t.throwNew("java/lang/NumberFormatException", "Bad offset or len arguments for char[] input.")
		}
		return parse(t, s)
	}
	fromDouble := func(t *Thread, a []Value) (bigDec, *Object) {
		f := a[1].D()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return bigDec{}, t.throwNew("java/lang/NumberFormatException", "Infinite or NaN")
		}
		return decOfFloat(f), nil
	}
	fromBig := func(t *Thread, a []Value) (bigDec, *Object) {
		if a[1].R == nil {
			return bigDec{}, t.npe("")
		}
		return bigDec{bigOf(a[1].R), 0}, nil
	}
	fromBigScaled := func(t *Thread, a []Value) (bigDec, *Object) {
		if a[1].R == nil {
			return bigDec{}, t.npe("")
		}
		return bigDec{bigOf(a[1].R), a[2].I()}, nil
	}
	fromInt := func(t *Thread, a []Value) (bigDec, *Object) { return bigDec{big.NewInt(int64(a[1].I())), 0}, nil }
	fromLong := func(t *Thread, a []Value) (bigDec, *Object) { return bigDec{big.NewInt(a[1].J()), 0}, nil }
	intMode := func(t *Thread, m int32) (int32, *Object) {
		if m < roundUp || m > roundUnnecessary {
			return 0, t.throwNew("java/lang/IllegalArgumentException", "Invalid rounding mode")
		}
		return m, nil
	}
	exactInt := func(t *Thread, d bigDec, lo, hi int64) (int64, *Object) {
		r, exc := t.setScale(d, 0, roundUnnecessary)
		if exc != nil {
			return 0, exc
		}
		if !r.u.IsInt64() || r.u.Int64() < lo || r.u.Int64() > hi {
			return 0, t.throwNew("java/lang/ArithmeticException", errMsgs.overflow)
		}
		return r.u.Int64(), nil
	}
	toBig := func(d bigDec) *big.Int {
		if d.scale <= 0 {
			return d.rescale(0)
		}
		return new(big.Int).Quo(d.u, pow10(int(d.scale)))
	}
	reg(bd,
		"<init>(Ljava/lang/String;)V", ctor(fromString, false),
		"<init>(Ljava/lang/String;"+mcD+")V", ctor(fromString, true),
		"<init>([C)V", ctor(fromChars, false),
		"<init>([C"+mcD+")V", ctor(fromChars, true),
		"<init>([CII)V", ctor(fromCharRange, false),
		"<init>([CII"+mcD+")V", ctor(fromCharRange, true),
		"<init>(D)V", ctor(fromDouble, false),
		"<init>(D"+mcD+")V", ctor(fromDouble, true),
		"<init>(Ljava/math/BigInteger;)V", ctor(fromBig, false),
		"<init>(Ljava/math/BigInteger;"+mcD+")V", ctor(fromBig, true),
		"<init>(Ljava/math/BigInteger;I)V", ctor(fromBigScaled, false),
		"<init>(Ljava/math/BigInteger;I"+mcD+")V", ctor(fromBigScaled, true),
		"<init>(I)V", ctor(fromInt, false),
		"<init>(I"+mcD+")V", ctor(fromInt, true),
		"<init>(J)V", ctor(fromLong, false),
		"<init>(J"+mcD+")V", ctor(fromLong, true),
		"valueOf(JI)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.bigDecimal(bigDec{big.NewInt(a[0].J()), a[1].I()}), nil
		}),
		"valueOf(J)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.bigDecimal(bigDec{big.NewInt(a[0].J()), 0}), nil
		}),
		"valueOf(D)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := a[0].D()
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return void, t.throwNew("java/lang/NumberFormatException", "Infinite or NaN")
			}
			d, _ := parseDecimal(javaFloat(f, 64))
			return t.bigDecimal(d), nil
		}),
		"add("+bdD+")"+bdD, bin(add),
		"add("+bdD+mcD+")"+bdD, withMC(add),
		"subtract("+bdD+")"+bdD, bin(sub),
		"subtract("+bdD+mcD+")"+bdD, withMC(sub),
		"multiply("+bdD+")"+bdD, bin(mul),
		"multiply("+bdD+mcD+")"+bdD, withMC(mul),
		"negate()"+bdD, un(func(t *Thread, d bigDec) (Value, *Object) { r, _ := neg(t, d, d, nil); return t.bigDecimal(r), nil }),
		"negate("+mcD+")"+bdD, withMC(neg),
		"abs()"+bdD, un(func(t *Thread, d bigDec) (Value, *Object) { r, _ := abs(t, d, d, nil); return t.bigDecimal(r), nil }),
		"abs("+mcD+")"+bdD, withMC(abs),
		"plus()"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"plus("+mcD+")"+bdD, withMC(ident),
		"round("+mcD+")"+bdD, withMC(ident),
		"pow(I)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d, exc := pow(t, decOf(a[0].R), bigDec{}, a)
			return ret(t, d, exc)
		}),
		"pow(I"+mcD+")"+bdD, withMC(pow),
		"divide("+bdD+")"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) { return t.divExact(d, e) }),
		"divide("+bdD+mcD+")"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) {
			mc, exc := t.mathCtx(a[2].R)
			if exc != nil {
				return bigDec{}, exc
			}
			return t.divMC(d, e, mc)
		}),
		"divide("+bdD+"II)"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) {
			m, exc := intMode(t, a[3].I())
			if exc != nil {
				return bigDec{}, exc
			}
			return t.divScaled(d, e, a[2].I(), m)
		}),
		"divide("+bdD+"I"+rmD+")"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) {
			m, exc := t.roundingMode(a[3].R)
			if exc != nil {
				return bigDec{}, exc
			}
			return t.divScaled(d, e, a[2].I(), m)
		}),
		"divide("+bdD+"I)"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) {
			m, exc := intMode(t, a[2].I())
			if exc != nil {
				return bigDec{}, exc
			}
			return t.divScaled(d, e, d.scale, m)
		}),
		"divide("+bdD+rmD+")"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) {
			m, exc := t.roundingMode(a[2].R)
			if exc != nil {
				return bigDec{}, exc
			}
			return t.divScaled(d, e, d.scale, m)
		}),
		"divideToIntegralValue("+bdD+")"+bdD, bin(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) { return t.divInt(d, e) }),
		"divideToIntegralValue("+bdD+mcD+")"+bdD, withMC(func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object) { return t.divInt(d, e) }),
		"remainder("+bdD+")"+bdD, bin(rem),
		"remainder("+bdD+mcD+")"+bdD, bin(rem),
		"divideAndRemainder("+bdD+")[Ljava/math/BigDecimal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.decDivRem(a, rem)
		}),
		"divideAndRemainder("+bdD+mcD+")[Ljava/math/BigDecimal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.decDivRem(a, rem)
		}),
		"sqrt("+mcD+")"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			mc, exc := t.mathCtx(a[1].R)
			if exc != nil {
				return void, exc
			}
			d, exc := t.decSqrt(decOf(a[0].R), mc)
			return ret(t, d, exc)
		}),
		"signum()I", un(func(t *Thread, d bigDec) (Value, *Object) { return Int(int32(d.u.Sign())), nil }),
		"scale()I", un(func(t *Thread, d bigDec) (Value, *Object) { return Int(d.scale), nil }),
		"precision()I", un(func(t *Thread, d bigDec) (Value, *Object) { return Int(int32(decDigits(d.u))), nil }),
		"unscaledValue()Ljava/math/BigInteger;", un(func(t *Thread, d bigDec) (Value, *Object) { return t.bigInt(d.u), nil }),
		"setScale(I"+rmD+")"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.roundingMode(a[2].R)
			if exc != nil {
				return void, exc
			}
			d, exc := t.setScale(decOf(a[0].R), a[1].I(), m)
			return ret(t, d, exc)
		}),
		"setScale(II)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := intMode(t, a[2].I())
			if exc != nil {
				return void, exc
			}
			d, exc := t.setScale(decOf(a[0].R), a[1].I(), m)
			return ret(t, d, exc)
		}),
		"setScale(I)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d, exc := t.setScale(decOf(a[0].R), a[1].I(), roundUnnecessary)
			return ret(t, d, exc)
		}),
		"movePointLeft(I)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := decOf(a[0].R)
			d = bigDec{d.u, clampScale(int64(d.scale) + int64(a[1].I()))}
			if d.scale < 0 {
				d, _ = t.setScale(d, 0, roundUnnecessary)
			}
			return t.bigDecimal(d), nil
		}),
		"movePointRight(I)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := decOf(a[0].R)
			d = bigDec{d.u, clampScale(int64(d.scale) - int64(a[1].I()))}
			if d.scale < 0 {
				d, _ = t.setScale(d, 0, roundUnnecessary)
			}
			return t.bigDecimal(d), nil
		}),
		"scaleByPowerOfTen(I)"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := decOf(a[0].R)
			return t.bigDecimal(bigDec{d.u, clampScale(int64(d.scale) - int64(a[1].I()))}), nil
		}),
		"stripTrailingZeros()"+bdD, un(func(t *Thread, d bigDec) (Value, *Object) {
			if d.u.Sign() == 0 {
				return t.bigDecimal(bigDec{new(big.Int), 0}), nil
			}
			return t.bigDecimal(d.strip(math.MinInt64)), nil
		}),
		"compareTo("+bdD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(int32(decOf(a[0].R).cmp(decOf(a[1].R)))), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(int32(decOf(a[0].R).cmp(decOf(a[1].R)))), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, ok := a[1].R.nativeOrNil().(*bigDec)
			d := decOf(a[0].R)
			return Bool(ok && d.scale == e.scale && d.u.Cmp(e.u) == 0), nil
		}),
		"min("+bdD+")"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if decOf(a[0].R).cmp(decOf(a[1].R)) <= 0 {
				return a[0], nil
			}
			return a[1], nil
		}),
		"max("+bdD+")"+bdD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if decOf(a[0].R).cmp(decOf(a[1].R)) >= 0 {
				return a[0], nil
			}
			return a[1], nil
		}),
		"hashCode()I", un(func(t *Thread, d bigDec) (Value, *Object) { return Int(31*bigHash(d.u) + d.scale), nil }),
		"toString()Ljava/lang/String;", un(func(t *Thread, d bigDec) (Value, *Object) { return t.str(d.format(false)), nil }),
		"toEngineeringString()Ljava/lang/String;", un(func(t *Thread, d bigDec) (Value, *Object) { return t.str(d.format(true)), nil }),
		"toPlainString()Ljava/lang/String;", un(func(t *Thread, d bigDec) (Value, *Object) { return t.str(d.plainString()), nil }),
		"toBigInteger()Ljava/math/BigInteger;", un(func(t *Thread, d bigDec) (Value, *Object) { return t.bigInt(toBig(d)), nil }),
		"toBigIntegerExact()Ljava/math/BigInteger;", un(func(t *Thread, d bigDec) (Value, *Object) {
			r, exc := t.setScale(d, 0, roundUnnecessary)
			if exc != nil {
				return void, exc
			}
			return t.bigInt(r.u), nil
		}),
		"longValue()J", un(func(t *Thread, d bigDec) (Value, *Object) { return Long(lowBits(toBig(d))), nil }),
		"intValue()I", un(func(t *Thread, d bigDec) (Value, *Object) { return Int(int32(lowBits(toBig(d)))), nil }),
		"longValueExact()J", un(func(t *Thread, d bigDec) (Value, *Object) {
			v, exc := exactInt(t, d, math.MinInt64, math.MaxInt64)
			return Long(v), exc
		}),
		"intValueExact()I", un(func(t *Thread, d bigDec) (Value, *Object) {
			v, exc := exactInt(t, d, math.MinInt32, math.MaxInt32)
			return Int(int32(v)), exc
		}),
		"shortValueExact()S", un(func(t *Thread, d bigDec) (Value, *Object) {
			v, exc := exactInt(t, d, math.MinInt16, math.MaxInt16)
			return Int(int32(v)), exc
		}),
		"byteValueExact()B", un(func(t *Thread, d bigDec) (Value, *Object) {
			v, exc := exactInt(t, d, math.MinInt8, math.MaxInt8)
			return Int(int32(v)), exc
		}),
		"floatValue()F", un(func(t *Thread, d bigDec) (Value, *Object) {
			f, _ := d.rat().Float32()
			return Float(f), nil
		}),
		"doubleValue()D", un(func(t *Thread, d bigDec) (Value, *Object) {
			f, _ := d.rat().Float64()
			return Double(f), nil
		}),
		"ulp()"+bdD, un(func(t *Thread, d bigDec) (Value, *Object) { return t.bigDecimal(bigDec{big.NewInt(1), d.scale}), nil }),
	)
	clinits[bd] = func(t *Thread, c *Class) *Object {
		for _, k := range []struct {
			n string
			v int64
		}{{"ZERO", 0}, {"ONE", 1}, {"TWO", 2}, {"TEN", 10}} {
			setStatic(c, k.n, t.bigDecimal(bigDec{big.NewInt(k.v), 0}))
		}
		return nil
	}

	// MathContext and RoundingMode.
	const mcls = "java/math/MathContext"
	newMC := func(t *Thread, a []Value, prec int32, mode int32) (Value, *Object) {
		if prec < 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Digits < 0")
		}
		a[0].R.native = mathCtx{prec, mode}
		return void, nil
	}
	reg(mcls,
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newMC(t, a, a[1].I(), roundHalfUp) }),
		"<init>(I"+rmD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.roundingMode(a[2].R)
			if exc != nil {
				return void, exc
			}
			return newMC(t, a, a[1].I(), m)
		}),
		"<init>(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("null String")
			}
			s := jstr(a[1])
			bad := func() (Value, *Object) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bad string format")
			}
			p, ok := strings.CutPrefix(s, "precision=")
			if !ok {
				return bad()
			}
			ps, ms, ok := strings.Cut(p, " roundingMode=")
			if !ok {
				return bad()
			}
			prec, err := strconv.Atoi(ps)
			if err != nil {
				return bad()
			}
			for i, n := range roundingNames {
				if n == ms {
					return newMC(t, a, int32(prec), int32(i))
				}
			}
			return bad()
		}),
		"getPrecision()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			mc, _ := t.mathCtx(a[0].R)
			return Int(mc.prec), nil
		}),
		"getRoundingMode()"+rmD, nat(func(t *Thread, a []Value) (Value, *Object) {
			mc, _ := t.mathCtx(a[0].R)
			o, exc := t.roundingConst(mc.mode)
			return Ref(o), exc
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeOrNil().(mathCtx)
			mc, _ := t.mathCtx(a[0].R)
			return Bool(ok && o == mc), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			mc, _ := t.mathCtx(a[0].R)
			o, exc := t.roundingConst(mc.mode)
			if exc != nil {
				return void, exc
			}
			return Int(o.IdentityHash() + mc.prec<<2), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			mc, _ := t.mathCtx(a[0].R)
			return t.str("precision=" + strconv.Itoa(int(mc.prec)) + " roundingMode=" + roundingNames[mc.mode]), nil
		}),
	)
	clinits[mcls] = func(t *Thread, c *Class) *Object {
		for _, k := range []struct {
			n    string
			prec int32
			mode int32
		}{{"UNLIMITED", 0, roundHalfUp}, {"DECIMAL32", 7, roundHalfEven}, {"DECIMAL64", 16, roundHalfEven}, {"DECIMAL128", 34, roundHalfEven}} {
			o := t.vm.alloc(c)
			o.native = mathCtx{k.prec, k.mode}
			setStatic(c, k.n, Ref(o))
		}
		return nil
	}
	reg("java/math/RoundingMode", "valueOf(I)"+rmD, nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].I() < roundUp || a[0].I() > roundUnnecessary {
			return void, t.throwNew("java/lang/IllegalArgumentException", "argument out of range")
		}
		o, exc := t.roundingConst(a[0].I())
		return Ref(o), exc
	}))
}

func (t *Thread) decDivRem(a []Value, rem func(t *Thread, d, e bigDec, a []Value) (bigDec, *Object)) (Value, *Object) {
	if a[1].R == nil {
		return void, t.npe("")
	}
	d, e := decOf(a[0].R), decOf(a[1].R)
	q, exc := t.divInt(d, e)
	if exc != nil {
		return void, exc
	}
	r, _ := rem(t, d, e, a)
	return Ref(t.vm.NewObjectArray("java/math/BigDecimal", []*Object{t.bigDecimal(q).R, t.bigDecimal(r).R})), nil
}

// decSqrt is BigDecimal.sqrt.
func (t *Thread) decSqrt(d bigDec, mc mathCtx) (bigDec, *Object) {
	switch d.u.Sign() {
	case -1:
		return bigDec{}, t.throwNew("java/lang/ArithmeticException", "Attempted square root of negative BigDecimal")
	case 0:
		return bigDec{new(big.Int), d.scale / 2}, nil
	}
	pref := int64(d.scale / 2)
	prec := int(mc.prec)
	if prec == 0 {
		prec = decDigits(d.u)/2 + 1
	}
	// sqrt(u * 10^-scale) = sqrt(u * 10^(2s-scale)) * 10^-s, for a
	// working scale s giving prec+2 digits.
	s := int64(prec+2) - int64(decDigits(d.u)-int(d.scale))/2
	e := 2*s - int64(d.scale)
	n := new(big.Int).Set(d.u)
	if e >= 0 {
		n.Mul(n, pow10(int(e)))
	} else {
		n.Quo(n, pow10(int(-e)))
	}
	r := new(big.Int).Sqrt(n)
	exactRoot := new(big.Int).Mul(r, r).Cmp(n) == 0 && e >= 0
	if mc.prec == 0 && !exactRoot {
		return bigDec{}, t.throwNew("java/lang/ArithmeticException", "Computed square root not exact.")
	}
	res := bigDec{r, clampScale(s)}
	if !exactRoot {
		// Mark the root inexact below its last digit, so rounding
		// sees it isn't a tie.
		res = bigDec{new(big.Int).Add(new(big.Int).Mul(r, bigTen), bigOne), clampScale(s + 1)}
	}
	res, exc := t.roundMC(res, mathCtx{int32(prec), mc.mode})
	if exc != nil {
		return bigDec{}, exc
	}
	return res.strip(pref), nil
}
