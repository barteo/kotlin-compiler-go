package vm

import (
	crand "crypto/rand"
	"encoding/binary"
	"math"
	"sync"
	"time"
)

// threadLocal is the payload of a ThreadLocal: its value per thread.
type threadLocal struct {
	mu       sync.Mutex
	vals     map[*Thread]*Object
	supplier *Object // withInitial's
}

// optional is the payload of an Optional; empty if v is nil.
type optional struct{ v *Object }

// joiner is the payload of a StringJoiner.
type joiner struct {
	prefix, delim, suffix []uint16
	parts                 [][]uint16
	empty                 []uint16 // setEmptyValue's, or nil
}

func (j *joiner) String() []uint16 {
	if len(j.parts) == 0 && j.empty != nil {
		return j.empty
	}
	b := append([]uint16(nil), j.prefix...)
	for i, p := range j.parts {
		if i > 0 {
			b = append(b, j.delim...)
		}
		b = append(b, p...)
	}
	return append(b, j.suffix...)
}

// jrandom is the payload of a Random: Java's linear congruential
// generator, so that seeded sequences are Java's.
type jrandom struct {
	// secure is set for a SecureRandom, whose bits come from crypto/rand
	// and whose seed changes nothing.
	secure       bool
	mu           sync.Mutex
	seed         int64
	nextGaussian float64
	haveGaussian bool
}

const (
	randMult = 0x5DEECE66D
	randMask = 1<<48 - 1
)

var seedUniquifier int64 = 8682522807148012

func newSeed() int64 {
	seedUniquifier *= 1181783497276652981
	return seedUniquifier ^ time.Now().UnixNano()
}

func (r *jrandom) setSeed(s int64) {
	if r.secure {
		return
	}
	r.mu.Lock()
	r.seed = (s ^ randMult) & randMask
	r.haveGaussian = false
	r.mu.Unlock()
}

func (r *jrandom) next(bits uint) int32 {
	if r.secure {
		var b [4]byte
		crand.Read(b[:])
		return int32(binary.BigEndian.Uint32(b[:]) >> (32 - bits))
	}
	r.mu.Lock()
	r.seed = (r.seed*randMult + 0xB) & randMask
	s := r.seed
	r.mu.Unlock()
	return int32(s >> (48 - bits))
}

func (r *jrandom) nextInt(bound int32) int32 {
	rv := r.next(31)
	m := bound - 1
	if bound&m == 0 {
		return int32(int64(bound) * int64(rv) >> 31)
	}
	for u := rv; ; u = r.next(31) {
		rv = u % bound
		if u-rv+m >= 0 {
			return rv
		}
	}
}

func (r *jrandom) nextLong() int64 { return int64(r.next(32))<<32 + int64(r.next(32)) }

func (r *jrandom) nextDouble() float64 {
	return float64(int64(r.next(26))<<27+int64(r.next(27))) * (1.0 / (1 << 53))
}

func (r *jrandom) nextFloat() float32 { return float32(r.next(24)) / (1 << 24) }

func (r *jrandom) gaussian() float64 {
	r.mu.Lock()
	if r.haveGaussian {
		r.haveGaussian = false
		g := r.nextGaussian
		r.mu.Unlock()
		return g
	}
	r.mu.Unlock()
	for {
		v1 := 2*r.nextDouble() - 1
		v2 := 2*r.nextDouble() - 1
		s := v1*v1 + v2*v2
		if s < 1 && s != 0 {
			m := math.Sqrt(-2 * math.Log(s) / s) // StrictMath in Java
			r.mu.Lock()
			r.nextGaussian, r.haveGaussian = v2*m, true
			r.mu.Unlock()
			return v1 * m
		}
	}
}

// boundedLong is RandomSupport.boundedNextLong for [origin, bound).
func (r *jrandom) boundedLong(origin, bound int64) int64 {
	x := r.nextLong()
	if origin < bound {
		n := bound - origin
		m := n - 1
		if n&m == 0 {
			x = x&m + origin
		} else if n > 0 {
			for u := int64(uint64(x) >> 1); ; u = int64(uint64(r.nextLong()) >> 1) {
				x = u % n
				if u+m-x >= 0 {
					break
				}
			}
			x += origin
		} else {
			for x < origin || x >= bound {
				x = r.nextLong()
			}
		}
	}
	return x
}

func (r *jrandom) boundedInt(origin, bound int32) int32 {
	x := int32(r.next(32))
	if origin < bound {
		n := bound - origin
		m := n - 1
		if n&m == 0 {
			x = x&m + origin
		} else if n > 0 {
			for u := int32(uint32(x) >> 1); ; u = int32(uint32(r.next(32)) >> 1) {
				x = u % n
				if u+m-x >= 0 {
					break
				}
			}
			x += origin
		} else {
			for x < origin || x >= bound {
				x = r.next(32)
			}
		}
	}
	return x
}

func (r *jrandom) boundedDouble(origin, bound float64) float64 {
	x := r.nextDouble()
	if origin < bound {
		x = x*(bound-origin) + origin
		if x >= bound {
			x = math.Nextafter(bound, math.Inf(-1))
		}
	}
	return x
}

// timeUnitNanos are the TimeUnit constants' lengths, by ordinal.
var timeUnitNanos = [...]int64{1, 1e3, 1e6, 1e9, 60e9, 3600e9, 86400e9}

// convertTime is TimeUnit's conversion of d from unit from to unit to,
// saturating.
func convertTime(d int64, from, to int32) int64 {
	switch {
	case from == to:
		return d
	case from > to:
		r := timeUnitNanos[from] / timeUnitNanos[to]
		if d > math.MaxInt64/r {
			return math.MaxInt64
		}
		if d < math.MinInt64/r {
			return math.MinInt64
		}
		return d * r
	}
	return d / (timeUnitNanos[to] / timeUnitNanos[from])
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const obj = "Ljava/lang/Object;"

	// TimeUnit.
	unit := func(o *Object) int32 { return enumOf(o).ordinal }
	tu := "java/util/concurrent/TimeUnit"
	reg(tu, "convert(JLjava/util/concurrent/TimeUnit;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[2].R == nil {
			return void, t.npe("")
		}
		return Long(convertTime(a[1].J(), unit(a[2].R), unit(a[0].R))), nil
	}))
	for i, n := range []string{"toNanos", "toMicros", "toMillis", "toSeconds", "toMinutes", "toHours", "toDays"} {
		i := int32(i)
		reg(tu, n+"(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Long(convertTime(a[1].J(), unit(a[0].R), i)), nil
		}))
	}
	reg(tu, "sleep(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].J() <= 0 {
			return void, nil
		}
		return void, t.sleep(convertTime(a[1].J(), unit(a[0].R), 2))
	}))

	// ThreadLocal.
	tl := func(o *Object) *threadLocal {
		p, ok := o.native.(*threadLocal)
		if !ok {
			p = &threadLocal{vals: map[*Thread]*Object{}}
			o.native = p
		}
		return p
	}
	reg("java/lang/ThreadLocal",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			tl(a[0].R)
			return void, nil
		}),
		"withInitial(Ljava/util/function/Supplier;)Ljava/lang/ThreadLocal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			o := t.vm.alloc(t.vm.mustLoad("java/lang/ThreadLocal"))
			tl(o).supplier = a[0].R
			return Ref(o), nil
		}),
		"initialValue()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if s := tl(a[0].R).supplier; s != nil {
				return t.vcall(s, "get", "()"+obj)
			}
			return void, nil
		}),
		"get()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := tl(a[0].R)
			p.mu.Lock()
			v, ok := p.vals[t]
			p.mu.Unlock()
			if ok {
				return Ref(v), nil
			}
			iv, exc := t.vcall(a[0].R, "initialValue", "()"+obj)
			if exc != nil {
				return void, exc
			}
			p.mu.Lock()
			p.vals[t] = iv.R
			p.mu.Unlock()
			return iv, nil
		}),
		"set("+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := tl(a[0].R)
			p.mu.Lock()
			p.vals[t] = a[1].R
			p.mu.Unlock()
			return void, nil
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := tl(a[0].R)
			p.mu.Lock()
			delete(p.vals, t)
			p.mu.Unlock()
			return void, nil
		}),
	)

	// Optional.
	optClass := "java/util/Optional"
	newOpt := func(t *Thread, v *Object) Value {
		o := t.vm.alloc(t.vm.mustLoad(optClass))
		o.native = &optional{v}
		return Ref(o)
	}
	ov := func(a []Value) *Object { return a[0].R.native.(*optional).v }
	reg(optClass,
		"empty()L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) { return newOpt(t, nil), nil }),
		"of("+obj+")L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return newOpt(t, a[0].R), nil
		}),
		"ofNullable("+obj+")L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) { return newOpt(t, a[0].R), nil }),
		"get()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return void, t.nsee("No value present")
			}
			return Ref(ov(a)), nil
		}),
		"orElseThrow()"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return void, t.nsee("No value present")
			}
			return Ref(ov(a)), nil
		}),
		"orElseThrow(Ljava/util/function/Supplier;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) != nil {
				return Ref(ov(a)), nil
			}
			e, exc := t.vcall(a[1].R, "get", "()"+obj)
			if exc != nil {
				return void, exc
			}
			return void, e.R
		}),
		"isPresent()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ov(a) != nil), nil }),
		"isEmpty()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ov(a) == nil), nil }),
		"ifPresent(Ljava/util/function/Consumer;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return void, nil
			}
			return void, t.accept(a[1].R, ov(a))
		}),
		"ifPresentOrElse(Ljava/util/function/Consumer;Ljava/lang/Runnable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return t.vcall(a[2].R, "run", "()V")
			}
			return void, t.accept(a[1].R, ov(a))
		}),
		"filter(Ljava/util/function/Predicate;)L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return a[0], nil
			}
			ok, exc := t.test(a[1].R, ov(a))
			if exc != nil || ok {
				return a[0], exc
			}
			return newOpt(t, nil), nil
		}),
		"map(Ljava/util/function/Function;)L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return a[0], nil
			}
			v, exc := t.apply(a[1].R, ov(a))
			if exc != nil {
				return void, exc
			}
			return newOpt(t, v), nil
		}),
		"flatMap(Ljava/util/function/Function;)L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return a[0], nil
			}
			v, exc := t.apply(a[1].R, ov(a))
			if exc == nil && v == nil {
				exc = t.npe("")
			}
			return Ref(v), exc
		}),
		"or(Ljava/util/function/Supplier;)L"+optClass+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) != nil {
				return a[0], nil
			}
			return t.vcall(a[1].R, "get", "()"+obj)
		}),
		"orElse("+obj+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return a[1], nil
			}
			return Ref(ov(a)), nil
		}),
		"orElseGet(Ljava/util/function/Supplier;)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return t.vcall(a[1].R, "get", "()"+obj)
			}
			return Ref(ov(a)), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			o, ok := a[1].R.nativeOpt()
			if !ok {
				return Bool(false), nil
			}
			eq, exc := t.keyEq(ov(a), o.v)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.hashCode(ov(a))
			return Int(h), exc
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if ov(a) == nil {
				return t.str("Optional.empty"), nil
			}
			s, exc := t.toString(ov(a))
			return t.str("Optional[" + s + "]"), exc
		}),
	)

	// StringJoiner.
	sj := func(a []Value) *joiner { return a[0].R.native.(*joiner) }
	seq := func(t *Thread, o *Object) ([]uint16, *Object) {
		if o == nil {
			return nil, t.npe("")
		}
		s, exc := t.toStringObj(o)
		if exc != nil {
			return nil, exc
		}
		return chars(s), nil
	}
	reg("java/util/StringJoiner",
		"<init>(Ljava/lang/CharSequence;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			d, exc := seq(t, a[1].R)
			a[0].R.native = &joiner{delim: d}
			return void, exc
		}),
		"<init>(Ljava/lang/CharSequence;Ljava/lang/CharSequence;Ljava/lang/CharSequence;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			j := &joiner{}
			var exc *Object
			if j.delim, exc = seq(t, a[1].R); exc != nil {
				return void, exc
			}
			if j.prefix, exc = seq(t, a[2].R); exc != nil {
				return void, exc
			}
			if j.suffix, exc = seq(t, a[3].R); exc != nil {
				return void, exc
			}
			a[0].R.native = j
			return void, nil
		}),
		"setEmptyValue(Ljava/lang/CharSequence;)Ljava/util/StringJoiner;", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := seq(t, a[1].R)
			if e == nil {
				e = []uint16{}
			}
			sj(a).empty = e
			return a[0], exc
		}),
		"add(Ljava/lang/CharSequence;)Ljava/util/StringJoiner;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			sj(a).parts = append(sj(a).parts, append([]uint16(nil), chars(s)...))
			return a[0], nil
		}),
		"merge(Ljava/util/StringJoiner;)Ljava/util/StringJoiner;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			o := a[1].R.native.(*joiner)
			if len(o.parts) > 0 {
				var b []uint16
				for i, p := range o.parts {
					if i > 0 {
						b = append(b, o.delim...)
					}
					b = append(b, p...)
				}
				sj(a).parts = append(sj(a).parts, b)
			}
			return a[0], nil
		}),
		"length()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(len(sj(a).String()))), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.newString(sj(a).String()), nil }),
	)

	// Random and ThreadLocalRandom.
	rnd := func(o *Object) *jrandom {
		r, ok := o.native.(*jrandom)
		if !ok {
			r = &jrandom{}
			r.setSeed(newSeed())
			o.native = r
		}
		return r
	}
	randomNatives := []any{
		"setSeed(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			rnd(a[0].R).setSeed(a[1].J())
			return void, nil
		}),
		"next(I)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(rnd(a[0].R).next(uint(a[1].I()))), nil }),
		"nextInt()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(rnd(a[0].R).next(32)), nil }),
		"nextInt(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be positive")
			}
			return Int(rnd(a[0].R).nextInt(a[1].I())), nil
		}),
		"nextInt(II)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() >= a[2].I() {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be greater than origin")
			}
			return Int(rnd(a[0].R).boundedInt(a[1].I(), a[2].I())), nil
		}),
		"nextLong()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(rnd(a[0].R).nextLong()), nil }),
		"nextLong(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() <= 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be positive")
			}
			return Long(rnd(a[0].R).boundedLong(0, a[1].J())), nil
		}),
		"nextLong(JJ)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() >= a[2].J() {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be greater than origin")
			}
			return Long(rnd(a[0].R).boundedLong(a[1].J(), a[2].J())), nil
		}),
		"nextBoolean()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(rnd(a[0].R).next(1) != 0), nil }),
		"nextFloat()F", nat(func(t *Thread, a []Value) (Value, *Object) { return Float(rnd(a[0].R).nextFloat()), nil }),
		"nextDouble()D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(rnd(a[0].R).nextDouble()), nil }),
		"nextDouble(D)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Double(rnd(a[0].R).boundedDouble(0, a[1].D())), nil
		}),
		"nextDouble(DD)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			if !(a[1].D() < a[2].D()) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "bound must be greater than origin")
			}
			return Double(rnd(a[0].R).boundedDouble(a[1].D(), a[2].D())), nil
		}),
		"nextGaussian()D", nat(func(t *Thread, a []Value) (Value, *Object) { return Double(rnd(a[0].R).gaussian()), nil }),
		"nextBytes([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			bs := a[1].R.native.([]int8)
			r := rnd(a[0].R)
			for i := 0; i < len(bs); {
				for v, n := r.next(32), min(len(bs)-i, 4); n > 0; n-- {
					bs[i] = int8(v)
					v >>= 8
					i++
				}
			}
			return void, nil
		}),
	}
	reg("java/util/Random", randomNatives...)
	reg("java/util/Random",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			rnd(a[0].R)
			return void, nil
		}),
		"<init>(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := &jrandom{}
			r.setSeed(a[1].J())
			a[0].R.native = r
			return void, nil
		}),
	)
	reg("java/util/concurrent/ThreadLocalRandom", randomNatives...)
	var tlrOnce sync.Map // *VM → the instance
	reg("java/util/concurrent/ThreadLocalRandom",
		"current()Ljava/util/concurrent/ThreadLocalRandom;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if o, ok := tlrOnce.Load(t.vm); ok {
				return Ref(o.(*Object)), nil
			}
			o := t.vm.alloc(t.vm.mustLoad("java/util/concurrent/ThreadLocalRandom"))
			rnd(o)
			actual, _ := tlrOnce.LoadOrStore(t.vm, o)
			return Ref(actual.(*Object)), nil
		}),
		"setSeed(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"nextFloat(F)F", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Float(float32(rnd(a[0].R).boundedDouble(0, float64(a[1].F())))), nil
		}),
		"nextFloat(FF)F", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Float(float32(rnd(a[0].R).boundedDouble(float64(a[1].F()), float64(a[2].F())))), nil
		}),
	)
}

func (o *Object) nativeOpt() (*optional, bool) {
	if o == nil {
		return nil, false
	}
	p, ok := o.native.(*optional)
	return p, ok
}
