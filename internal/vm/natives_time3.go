package vm

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// java.time's other classes: Duration, Period, the zones, Clock, the
// enums, ValueRange, TemporalAdjusters and the temporal interfaces'
// defaults.

func durOfObj(o *Object) *jdur {
	if o == nil {
		return nil
	}
	d, _ := o.native.(*jdur)
	return d
}

func perOfObj(o *Object) *jper {
	if o == nil {
		return nil
	}
	p, _ := o.native.(*jper)
	return p
}

var (
	durRE = regexp.MustCompile(`(?i)^([-+]?)P(?:([-+]?[0-9]+)D)?(T(?:([-+]?[0-9]+)H)?(?:([-+]?[0-9]+)M)?(?:([-+]?[0-9]+)(?:[.,]([0-9]{0,9}))?S)?)?$`)
	perRE = regexp.MustCompile(`(?i)^([-+]?)P(?:([-+]?[0-9]+)Y)?(?:([-+]?[0-9]+)M)?(?:([-+]?[0-9]+)W)?(?:([-+]?[0-9]+)D)?$`)
)

// parseDuration is Duration.parse.
func parseDuration(s string) (jdur, bool, error) {
	m := durRE.FindStringSubmatchIndex(s)
	if m == nil || m[6] >= 0 && m[7]-m[6] == 1 || m[4] < 0 && m[6] < 0 {
		return jdur{}, false, nil
	}
	group := func(i int) string {
		if m[2*i] < 0 {
			return ""
		}
		return s[m[2*i]:m[2*i+1]]
	}
	num := func(g string, mul int64) (int64, error) {
		if g == "" {
			return 0, nil
		}
		n, err := strconv.ParseInt(g, 10, 64)
		if err != nil {
			return 0, errOverflow
		}
		return mulX(n, mul)
	}
	var total int64
	for _, p := range []struct {
		g   int
		mul int64
	}{{2, spd}, {4, 3600}, {5, 60}, {6, 1}} {
		n, err := num(group(p.g), p.mul)
		if err != nil {
			return jdur{}, true, err
		}
		if total, err = addX(total, n); err != nil {
			return jdur{}, true, err
		}
	}
	var nanos int64
	if f := group(7); f != "" {
		f = (f + "000000000")[:9]
		nanos, _ = strconv.ParseInt(f, 10, 64)
		if strings.HasPrefix(group(6), "-") {
			nanos = -nanos
		}
	}
	d, err := durOf(total, nanos)
	if err != nil {
		return jdur{}, true, err
	}
	if group(1) == "-" {
		d, err = d.negated()
	}
	return d, true, err
}

// parsePeriod is Period.parse.
func parsePeriod(s string) (jper, bool, error) {
	m := perRE.FindStringSubmatch(s)
	if m == nil || m[2]+m[3]+m[4]+m[5] == "" {
		return jper{}, false, nil
	}
	var n [4]int32
	for i := range n {
		if m[i+2] == "" {
			continue
		}
		v, err := strconv.ParseInt(m[i+2], 10, 32)
		if err != nil {
			return jper{}, true, errIntOverflow
		}
		n[i] = int32(v)
	}
	days := int64(n[3]) + int64(n[2])*7
	d, err := toIntX(days)
	if err != nil {
		return jper{}, true, err
	}
	p := jper{n[0], n[1], d}
	if m[1] == "-" {
		p = jper{-p.y, -p.m, -p.d}
	}
	return p, true, nil
}

// durBetween is Duration.between.
func (t *Thread) durBetween(a, b *Object) (Value, *Object) {
	if a == nil || b == nil {
		return void, t.npe("")
	}
	if n, exc := t.untilObj(a, b, uNanos); exc == nil {
		return Ref(t.durObj(jdur{floorDiv(n, nps), int32(floorMod(n, nps))})), nil
	} else if c := exc.class; !c.isSubclassOfName("java/time/DateTimeException") && !c.isSubclassOfName("java/lang/ArithmeticException") {
		return void, exc
	}
	secs, exc := t.untilObj(a, b, uSeconds)
	if exc != nil {
		return void, exc
	}
	var nanos int64
	n1, e1 := t.accGetLong(b, fNanoOfSecond)
	n2, e2 := t.accGetLong(a, fNanoOfSecond)
	if e1 == nil && e2 == nil {
		nanos = n1 - n2
		if secs > 0 && nanos < 0 {
			secs++
		} else if secs < 0 && nanos > 0 {
			secs--
		}
	}
	return t.durRet(durOf(secs, nanos))
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	noop := nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil })
	const (
		obj = "Ljava/lang/Object;"
		str = "Ljava/lang/String;"
		cs  = "Ljava/lang/CharSequence;"
	)

	// Duration.
	dur := func(a []Value) jdur { return *a[0].R.native.(*jdur) }
	durUnit := func(name string, u int, neg bool) []any {
		return []any{name + "(J)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			if neg {
				if n == math.MinInt64 {
					d, err := dur(a).plusUnit(math.MaxInt64, u)
					if err == nil {
						d, err = d.plusUnit(1, u)
					}
					return t.durRet(d, err)
				}
				n = -n
			}
			return t.durRet(dur(a).plusUnit(n, u))
		})}
	}
	ofUnit := func(name string, u int) []any {
		return []any{name + "(J)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.durRet(jdur{}.plusUnit(a[0].J(), u))
		})}
	}
	durMethods := []any{
		"<init>()V", noop,
		"ofSeconds(JJ)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) { return t.durRet(durOf(a[0].J(), a[1].J())) }),
		"of(J" + jtUnit + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			u := enumOrd(a[1].R, cuClass)
			if u < 0 {
				return void, t.npe("unit")
			}
			return t.durRet(jdur{}.plusUnit(a[0].J(), u))
		}),
		"from(" + jtAmount + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			switch p := a[0].R.native.(type) {
			case *jdur:
				return a[0], nil
			case *jper:
				if p.y != 0 || p.m != 0 {
					return void, t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unit must not have an estimated duration")
				}
				return t.durRet(jdur{}.plusUnit(int64(p.d), uDays))
			}
			if a[0].R == nil {
				return void, t.npe("amount")
			}
			units, exc := t.vcall(a[0].R, "getUnits", "()Ljava/util/List;")
			if exc != nil {
				return void, exc
			}
			us, exc := t.elems(units.R)
			if exc != nil {
				return void, exc
			}
			d := jdur{}
			for _, uo := range us {
				n, exc := t.vcall(a[0].R, "get", "("+jtUnit+")J", Ref(uo))
				if exc != nil {
					return void, exc
				}
				u := enumOrd(uo, cuClass)
				if u < 0 {
					return void, t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unit must not have an estimated duration")
				}
				var err error
				if d, err = d.plusUnit(n.J(), u); err != nil {
					return void, t.jthrow(err)
				}
			}
			return Ref(t.durObj(d)), nil
		}),
		"parse(" + cs + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("text")
			}
			s, exc := t.toStringObj(a[0].R)
			if exc != nil {
				return void, exc
			}
			d, ok, err := parseDuration(GoString(s))
			if !ok || err != nil {
				var cause *Object
				if err != nil {
					cause = t.jthrow(err)
				}
				return void, t.dtParseException("Text cannot be parsed to a Duration", a[0].R, 0, cause)
			}
			return Ref(t.durObj(d)), nil
		}),
		"between(" + jtTemp + jtTemp + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) { return t.durBetween(a[0].R, a[1].R) }),
		"get(" + jtUnit + ")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			switch enumOrd(a[1].R, cuClass) {
			case uSeconds:
				return Long(dur(a).sec), nil
			case uNanos:
				return Long(int64(dur(a).nano)), nil
			}
			return void, t.unsupportedUnit(a[1].R)
		}),
		"getUnits()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.unitList(uSeconds, uNanos) }),
		"isZero()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(dur(a) == jdur{}), nil }),
		"isNegative()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(dur(a).sec < 0), nil }),
		"isPositive()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dur(a)
			return Bool(d.sec > 0 || d.sec == 0 && d.nano > 0), nil
		}),
		"getSeconds()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec), nil }),
		"getNano()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(dur(a).nano), nil }),
		"withSeconds(J)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.durObj(jdur{a[1].J(), dur(a).nano})), nil
		}),
		"withNanos(I)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			if err := checkField(fNanoOfSecond, int64(a[1].I())); err != nil {
				return void, t.jthrow(err)
			}
			return Ref(t.durObj(jdur{dur(a).sec, a[1].I()})), nil
		}),
		"plus(" + jtDur + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			if o == nil {
				return void, t.npe("duration")
			}
			return t.durRet(dur(a).plus(o.sec, int64(o.nano)))
		}),
		"minus(" + jtDur + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			if o == nil {
				return void, t.npe("duration")
			}
			if o.sec == math.MinInt64 {
				d, err := dur(a).plus(math.MaxInt64, -int64(o.nano))
				if err == nil {
					d, err = d.plus(1, 0)
				}
				return t.durRet(d, err)
			}
			return t.durRet(dur(a).plus(-o.sec, -int64(o.nano)))
		}),
		"plus(J" + jtUnit + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			u := enumOrd(a[2].R, cuClass)
			if u < 0 {
				return void, t.npe("unit")
			}
			return t.durRet(dur(a).plusUnit(a[1].J(), u))
		}),
		"minus(J" + jtUnit + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			u := enumOrd(a[2].R, cuClass)
			if u < 0 {
				return void, t.npe("unit")
			}
			n := a[1].J()
			if n == math.MinInt64 {
				d, err := dur(a).plusUnit(math.MaxInt64, u)
				if err == nil {
					d, err = d.plusUnit(1, u)
				}
				return t.durRet(d, err)
			}
			return t.durRet(dur(a).plusUnit(-n, u))
		}),
		"multipliedBy(J)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			d, n := dur(a), a[1].J()
			// seconds*n + nanos*n, carried exactly.
			s, err := mulX(d.sec, n)
			if err != nil {
				return void, t.jthrow(err)
			}
			hi, lo := int64(d.nano)*(n/nps), int64(d.nano)*(n%nps)
			if s, err = addX(s, hi); err != nil {
				return void, t.jthrow(err)
			}
			return t.durRet(durOf(s, lo))
		}),
		"dividedBy(J)" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			if n == 0 {
				return void, t.throwNew("java/lang/ArithmeticException", "Cannot divide by zero")
			}
			d := dur(a)
			if n == 1 {
				return a[0], nil
			}
			total, err := durTotalNanos(d)
			if err != nil {
				return void, t.jthrow(err)
			}
			return t.durRet(durFromBig(bigDiv(total, n)))
		}),
		"dividedBy(" + jtDur + ")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			if o == nil {
				return void, t.npe("divisor")
			}
			if *o == (jdur{}) {
				return void, t.throwNew("java/lang/ArithmeticException", "Cannot divide by zero")
			}
			x, _ := durTotalNanos(dur(a))
			y, _ := durTotalNanos(*o)
			q := bigQuo(x, y)
			if !q.IsInt64() {
				return void, t.throwNew("java/lang/ArithmeticException", "Exceeds capacity of Duration: "+q.String())
			}
			return Long(q.Int64()), nil
		}),
		"negated()" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) { return t.durRet(dur(a).negated()) }),
		"abs()" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			if dur(a).sec < 0 {
				return t.durRet(dur(a).negated())
			}
			return a[0], nil
		}),
		"addTo(" + jtTemp + ")" + jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[1].R, a[0].R, false) }),
		"subtractFrom(" + jtTemp + ")" + jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[1].R, a[0].R, true) }),
		"toDays()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec / spd), nil }),
		"toHours()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec / 3600), nil }),
		"toMinutes()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec / 60), nil }),
		"toSeconds()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec), nil }),
		"toMillis()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dur(a)
			s, n := d.sec, int64(d.nano)
			if s < 0 {
				s++
				n -= nps
			}
			ms, err := mulX(s, 1000)
			if err == nil {
				ms, err = addX(ms, n/1_000_000)
			}
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(ms), nil
		}),
		"toNanos()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := dur(a).toNanos()
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(n), nil
		}),
		"toDaysPart()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(dur(a).sec / spd), nil }),
		"toHoursPart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(dur(a).sec / 3600 % 24)), nil }),
		"toMinutesPart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(dur(a).sec / 60 % 60)), nil }),
		"toSecondsPart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(dur(a).sec % 60)), nil }),
		"toMillisPart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(dur(a).nano / 1_000_000), nil }),
		"toNanosPart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(dur(a).nano), nil }),
		"truncatedTo(" + jtUnit + ")" + jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dur(a)
			u := enumOrd(a[1].R, cuClass)
			if u < 0 {
				return void, t.npe("unit")
			}
			if u == uSeconds && (d.sec >= 0 || d.nano == 0) {
				return Ref(t.durObj(jdur{d.sec, 0})), nil
			}
			if u == uNanos {
				return a[0], nil
			}
			dn, err := truncNanos(u)
			if err != nil {
				return void, t.jthrow(err)
			}
			nod := d.sec%spd*nps + int64(d.nano)
			return t.durRet(d.plus(0, nod/dn*dn-nod))
		}),
		"compareTo(" + jtDur + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			if o == nil {
				return void, t.npe("")
			}
			return Int(int32(dur(a).cmp(*o))), nil
		}),
		"compareTo(" + obj + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			if o == nil {
				return void, t.npe("")
			}
			return Int(int32(dur(a).cmp(*o))), nil
		}),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := durOfObj(a[1].R)
			return Bool(o != nil && *o == dur(a)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dur(a)
			return Int(longHash(d.sec) + 51*d.nano), nil
		}),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(dur(a).String()), nil }),
	}
	for _, p := range []struct {
		name string
		u    int
	}{{"Days", uDays}, {"Hours", uHours}, {"Minutes", uMinutes}, {"Seconds", uSeconds}, {"Millis", uMillis}, {"Nanos", uNanos}} {
		durMethods = append(durMethods, durUnit("plus"+p.name, p.u, false)...)
		durMethods = append(durMethods, durUnit("minus"+p.name, p.u, true)...)
		durMethods = append(durMethods, ofUnit("of"+p.name, p.u)...)
	}
	reg("java/time/Duration", durMethods...)

	// Period.
	per := func(a []Value) jper { return *a[0].R.native.(*jper) }
	addI := func(x int32, y int64) (int32, error) {
		r, err := toIntX(int64(x) + y)
		return r, err
	}
	perOf := func(t *Thread, o *Object) (jper, *Object) {
		if o == nil {
			return jper{}, t.npe("amount")
		}
		switch p := o.native.(type) {
		case *jper:
			return *p, nil
		case *jdur:
			return jper{}, t.throwNew("java/time/DateTimeException", "Unit must be Years, Months or Days, but was Seconds")
		}
		units, exc := t.vcall(o, "getUnits", "()Ljava/util/List;")
		if exc != nil {
			return jper{}, exc
		}
		us, exc := t.elems(units.R)
		if exc != nil {
			return jper{}, exc
		}
		var r jper
		for _, uo := range us {
			n, exc := t.vcall(o, "get", "("+jtUnit+")J", Ref(uo))
			if exc != nil {
				return jper{}, exc
			}
			v, err := toIntX(n.J())
			if err != nil {
				return jper{}, t.jthrow(err)
			}
			switch enumOrd(uo, cuClass) {
			case uYears:
				r.y = v
			case uMonths:
				r.m = v
			case uDays:
				r.d = v
			default:
				s, exc := t.toStringObj(uo)
				if exc != nil {
					return jper{}, exc
				}
				return jper{}, t.throwNew("java/time/DateTimeException", "Unit must be Years, Months or Days, but was "+GoString(s))
			}
		}
		return r, nil
	}
	perField := func(name string, which int, plus bool) []any {
		desc := "(I)" + jtPer
		if plus {
			desc = "(J)" + jtPer
		}
		return []any{name + desc, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			fs := []*int32{&p.y, &p.m, &p.d}
			if plus {
				n := a[1].J()
				if strings.HasPrefix(name, "minus") {
					if n == math.MinInt64 {
						return void, t.jthrow(errIntOverflow)
					}
					n = -n
				}
				v, err := addI(*fs[which], n)
				if err != nil {
					return void, t.jthrow(err)
				}
				*fs[which] = v
			} else {
				*fs[which] = a[1].I()
			}
			return Ref(t.perObj(p)), nil
		})}
	}
	perMethods := []any{
		"<init>()V", noop,
		"of(III)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.perObj(jper{a[0].I(), a[1].I(), a[2].I()})), nil
		}),
		"ofYears(I)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.perObj(jper{y: a[0].I()})), nil }),
		"ofMonths(I)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.perObj(jper{m: a[0].I()})), nil }),
		"ofDays(I)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.perObj(jper{d: a[0].I()})), nil }),
		"ofWeeks(I)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			d, err := toIntX(int64(a[0].I()) * 7)
			return t.perRet(jper{d: d}, err)
		}),
		"from(" + jtAmount + ")" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := perOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.perObj(p)), nil
		}),
		"parse(" + cs + ")" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("text")
			}
			s, exc := t.toStringObj(a[0].R)
			if exc != nil {
				return void, exc
			}
			p, ok, err := parsePeriod(GoString(s))
			if !ok || err != nil {
				var cause *Object
				if err != nil {
					cause = t.jthrow(err)
				}
				return void, t.dtParseException("Text cannot be parsed to a Period", a[0].R, 0, cause)
			}
			return Ref(t.perObj(p)), nil
		}),
		"between(Ljava/time/LocalDate;Ljava/time/LocalDate;)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			x, y := tvOf(a[0].R), tvOf(a[1].R)
			if x == nil || y == nil {
				return void, t.npe("")
			}
			return t.perRet(x.periodUntil(y))
		}),
		"get(" + jtUnit + ")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			switch enumOrd(a[1].R, cuClass) {
			case uYears:
				return Long(int64(p.y)), nil
			case uMonths:
				return Long(int64(p.m)), nil
			case uDays:
				return Long(int64(p.d)), nil
			}
			return void, t.unsupportedUnit(a[1].R)
		}),
		"getUnits()Ljava/util/List;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.unitList(uYears, uMonths, uDays) }),
		"isZero()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(per(a) == jper{}), nil }),
		"isNegative()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			return Bool(p.y < 0 || p.m < 0 || p.d < 0), nil
		}),
		"getYears()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(per(a).y), nil }),
		"getMonths()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(per(a).m), nil }),
		"getDays()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(per(a).d), nil }),
		"plus(" + jtAmount + ")" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := perOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			p := per(a)
			y, e1 := addI(p.y, int64(o.y))
			m, e2 := addI(p.m, int64(o.m))
			d, e3 := addI(p.d, int64(o.d))
			for _, e := range []error{e1, e2, e3} {
				if e != nil {
					return void, t.jthrow(e)
				}
			}
			return Ref(t.perObj(jper{y, m, d})), nil
		}),
		"minus(" + jtAmount + ")" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := perOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			p := per(a)
			y, e1 := addI(p.y, -int64(o.y))
			m, e2 := addI(p.m, -int64(o.m))
			d, e3 := addI(p.d, -int64(o.d))
			for _, e := range []error{e1, e2, e3} {
				if e != nil {
					return void, t.jthrow(e)
				}
			}
			return Ref(t.perObj(jper{y, m, d})), nil
		}),
		"multipliedBy(I)" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, n := per(a), int64(a[1].I())
			y, e1 := toIntX(int64(p.y) * n)
			m, e2 := toIntX(int64(p.m) * n)
			d, e3 := toIntX(int64(p.d) * n)
			for _, e := range []error{e1, e2, e3} {
				if e != nil {
					return void, t.jthrow(e)
				}
			}
			return Ref(t.perObj(jper{y, m, d})), nil
		}),
		"negated()" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			for _, v := range []int32{p.y, p.m, p.d} {
				if v == math.MinInt32 {
					return void, t.jthrow(errIntOverflow)
				}
			}
			return Ref(t.perObj(jper{-p.y, -p.m, -p.d})), nil
		}),
		"normalized()" + jtPer, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			total := p.totalMonths()
			y, err := toIntX(total / 12)
			return t.perRet(jper{y, int32(total % 12), p.d}, err)
		}),
		"toTotalMonths()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(per(a).totalMonths()), nil }),
		"addTo(" + jtTemp + ")" + jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[1].R, a[0].R, false) }),
		"subtractFrom(" + jtTemp + ")" + jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[1].R, a[0].R, true) }),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := perOfObj(a[1].R)
			return Bool(o != nil && *o == per(a)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := per(a)
			return Int(p.y + rotl(p.m, 8) + rotl(p.d, 16)), nil
		}),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(per(a).String()), nil }),
	}
	perMethods = append(perMethods, perField("withYears", 0, false)...)
	perMethods = append(perMethods, perField("withMonths", 1, false)...)
	perMethods = append(perMethods, perField("withDays", 2, false)...)
	perMethods = append(perMethods, perField("plusYears", 0, true)...)
	perMethods = append(perMethods, perField("plusMonths", 1, true)...)
	perMethods = append(perMethods, perField("plusDays", 2, true)...)
	perMethods = append(perMethods, perField("minusYears", 0, true)...)
	perMethods = append(perMethods, perField("minusMonths", 1, true)...)
	perMethods = append(perMethods, perField("minusDays", 2, true)...)
	reg("java/time/Period", perMethods...)

	// The zones.
	zoneRet := func(t *Thread, z *jzone, err error) (Value, *Object) {
		if err != nil {
			return void, t.jthrow(err)
		}
		return Ref(t.zoneObj(z)), nil
	}
	zid := func(a []Value) *jzone { return a[0].R.native.(*jzone) }
	zoneMethods := []any{
		"<init>()V", noop,
		"of(" + str + ")" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("zoneId")
			}
			z, err := zoneOfID(GoString(a[0].R))
			return zoneRet(t, z, err)
		}),
		"of(" + str + "Ljava/util/Map;)" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			id := a[0].R
			r, exc := t.vcall(a[1].R, "get", "("+obj+")"+obj, Ref(id))
			if exc != nil {
				return void, exc
			}
			if r.R != nil {
				id = r.R
			}
			z, err := zoneOfID(GoString(id))
			return zoneRet(t, z, err)
		}),
		"ofOffset(" + str + jtOff + ")" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			prefix, off := GoString(a[0].R), jzoneOf(a[1].R)
			switch prefix {
			case "":
				return a[1], nil
			case "UTC", "GMT", "UT":
			default:
				return void, t.throwNew("java/lang/IllegalArgumentException", "prefix should be GMT, UTC or UT, is: "+prefix)
			}
			if off.off != 0 {
				prefix += off.id
			}
			return Ref(t.zoneObj(&jzone{id: prefix, off: off.off})), nil
		}),
		"from(" + jtAcc + ")" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.accessorZone(a[0].R, false)
			if exc != nil {
				return void, exc
			}
			return Ref(t.zoneObj(z)), nil
		}),
		"systemDefault()" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.zoneObj(t.defaultJZone())), nil }),
		"getAvailableZoneIds()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			set, exc := t.newInstance("java/util/HashSet")
			if exc != nil {
				return void, exc
			}
			for _, id := range availableZoneIDs() {
				if _, err := regionZone(id); err != nil {
					continue
				}
				if _, exc := t.vcall(set, "add", "("+obj+")Z", t.str(id)); exc != nil {
					return void, exc
				}
			}
			return Ref(set), nil
		}),
		"getId()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zid(a).id), nil }),
		"normalized()" + jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := zid(a)
			if !z.isOffset && z.loc == nil {
				return Ref(t.zoneObj(offsetZone(z.off))), nil
			}
			return a[0], nil
		}),
		"getDisplayName(" + jtStyle + jtLocale + ")" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := zid(a)
			if z.loc == nil {
				return t.str(z.id), nil
			}
			long := a[1].R == nil || enumOf(a[1].R).ordinal < 2
			old := zone{id: z.id, loc: z.loc}
			return t.str(old.displayName(false, long)), nil
		}),
		"equals(" + obj + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := jzoneOf(a[1].R)
			return Bool(o != nil && o.equal(zid(a))), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(zid(a).hash()), nil }),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zid(a).id), nil }),
	}
	reg("java/time/ZoneId", zoneMethods...)
	defGoClass("java/time/ZoneRegion", "java/time/ZoneId", []string{"java/io/Serializable"},
		"getId()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zid(a).id), nil }),
	)
	offRet := func(t *Thread, n int32, err error) (Value, *Object) {
		if err != nil {
			return void, t.jthrow(err)
		}
		return Ref(t.zoneObj(offsetZone(n))), nil
	}
	reg("java/time/ZoneOffset",
		"<init>()V", noop,
		"of("+str+")"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("offsetId")
			}
			n, err := parseOffsetID(GoString(a[0].R))
			return offRet(t, n, err)
		}),
		"ofHours(I)"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := offsetOf(int(a[0].I()), 0, 0)
			return offRet(t, n, err)
		}),
		"ofHoursMinutes(II)"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := offsetOf(int(a[0].I()), int(a[1].I()), 0)
			return offRet(t, n, err)
		}),
		"ofHoursMinutesSeconds(III)"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := offsetOf(int(a[0].I()), int(a[1].I()), int(a[2].I()))
			return offRet(t, n, err)
		}),
		"ofTotalSeconds(I)"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			n, err := offsetOfSeconds(int64(a[0].I()))
			return offRet(t, n, err)
		}),
		"from("+jtAcc+")"+jtOff, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.accessorZone(a[0].R, true)
			if exc != nil {
				return void, exc
			}
			return Ref(t.zoneObj(z)), nil
		}),
		"getTotalSeconds()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(zid(a).off), nil }),
		"getId()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zid(a).id), nil }),
		"normalized()"+jtZone, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"compareTo("+jtOff+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := jzoneOf(a[1].R)
			if o == nil {
				return void, t.npe("")
			}
			return Int(o.off - zid(a).off), nil
		}),
		"compareTo("+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := jzoneOf(a[1].R)
			if o == nil {
				return void, t.npe("")
			}
			return Int(o.off - zid(a).off), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := jzoneOf(a[1].R)
			return Bool(o != nil && o.equal(zid(a))), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(zid(a).off), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(zid(a).id), nil }),
	)
	// ZoneOffset's, DayOfWeek's and Month's accessor methods: one field
	// each.
	accessor := func(class string, f int, value func(a []Value) int64) []any {
		self := func(t *Thread, a []Value, fo *Object) (bool, *Object) {
			if fo == nil {
				return false, nil
			}
			if g := enumOrd(fo, cfClass); g >= 0 {
				return g == f, nil
			}
			return false, nil
		}
		unsupported := func(t *Thread, fo *Object) *Object {
			s, exc := t.toStringObj(fo)
			if exc != nil {
				return exc
			}
			return t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unsupported field: "+GoString(s))
		}
		get := func(long bool) Native {
			return nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("field")
				}
				if ok, _ := self(t, a, a[1].R); ok {
					if long {
						return Long(value(a)), nil
					}
					return Int(int32(value(a))), nil
				}
				if enumOrd(a[1].R, cfClass) >= 0 {
					return void, unsupported(t, a[1].R)
				}
				r, exc := t.vcall(a[1].R, "getFrom", "("+jtAcc+")J", a[0])
				if exc != nil || long {
					return r, exc
				}
				return Int(int32(r.J())), nil
			})
		}
		return []any{
			"get(" + jtField + ")I", get(false),
			"getLong(" + jtField + ")J", get(true),
			"isSupported(" + jtField + ")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return Bool(false), nil
				}
				if enumOrd(a[1].R, cfClass) >= 0 {
					ok, _ := self(t, a, a[1].R)
					return Bool(ok), nil
				}
				return t.vcall(a[1].R, "isSupportedBy", "("+jtAcc+")Z", a[0])
			}),
			"range(" + jtField + ")" + jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("field")
				}
				if ok, _ := self(t, a, a[1].R); ok {
					return Ref(t.rangeObj(fieldRanges[f])), nil
				}
				if enumOrd(a[1].R, cfClass) >= 0 {
					return void, unsupported(t, a[1].R)
				}
				return t.vcall(a[1].R, "rangeRefinedBy", "("+jtAcc+")"+jtRange, a[0])
			}),
			"query(" + jtQuery + ")" + obj, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("query")
				}
				return t.vcall(a[1].R, "queryFrom", "("+jtAcc+")"+obj, a[0])
			}),
			"adjustInto(" + jtTemp + ")" + jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.adjust(a[1].R, [][2]int64{{int64(f), value(a)}}, false)
			}),
		}
	}
	reg("java/time/ZoneOffset", accessor("java/time/ZoneOffset", fOffsetSeconds, func(a []Value) int64 { return int64(zid(a).off) })...)

	// DayOfWeek and Month.
	ord := func(a []Value) int64 { return int64(enumOf(a[0].R).ordinal) }
	value := func(a []Value) int64 { return ord(a) + 1 }
	display := func(full []string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			n := full[ord(a)]
			switch enumOf(a[1].R).ordinal / 2 {
			case 1:
				n = n[:3]
			case 2:
				n = n[:1]
			}
			return t.str(n), nil
		})
	}
	monthNamesFull := []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
	for _, e := range []struct {
		class string
		f     int
		n     int64
		names []string
		what  string
	}{{dowClass, fDayOfWeek, 7, dowNames, "DayOfWeek"}, {moyClass, fMonthOfYear, 12, monthNamesFull, "MonthOfYear"}} {
		e := e
		self := "L" + e.class + ";"
		reg(e.class, accessor(e.class, e.f, value)...)
		reg(e.class,
			"of(I)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				n := int64(a[0].I())
				if n < 1 || n > e.n {
					return void, t.throwNew("java/time/DateTimeException", "Invalid value for "+e.what+": "+strconv.FormatInt(n, 10))
				}
				return t.enumRet(e.class, int(n-1))
			}),
			"from("+jtAcc+")"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[0].R == nil {
					return void, t.npe("temporal")
				}
				if enumOrd(a[0].R, e.class) >= 0 {
					return a[0], nil
				}
				ok, exc := t.accSupports(a[0].R, e.f)
				if exc != nil {
					return void, exc
				}
				if !ok {
					return void, t.unableErr(classSimple(e.class), a[0].R)
				}
				n, exc := t.accGetLong(a[0].R, e.f)
				if exc != nil {
					return void, exc
				}
				return t.enumRet(e.class, int(n-1))
			}),
			"getValue()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(value(a))), nil }),
			"getDisplayName("+jtStyle+jtLocale+")"+str, display(e.names),
			"plus(J)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.enumRet(e.class, int(floorMod(ord(a)+a[1].J()%e.n+e.n, e.n)))
			}),
			"minus(J)"+self, nat(func(t *Thread, a []Value) (Value, *Object) {
				return t.enumRet(e.class, int(floorMod(ord(a)-a[1].J()%e.n+e.n, e.n)))
			}),
		)
	}
	firstDays := []int32{1, 32, 60, 91, 121, 152, 182, 213, 244, 274, 305, 335}
	reg(moyClass,
		"length(Z)I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(monthLen(int(value(a)), a[1].Z()))), nil }),
		"minLength()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(monthLen(int(value(a)), false))), nil }),
		"maxLength()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(monthLen(int(value(a)), true))), nil }),
		"firstDayOfYear(Z)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := firstDays[ord(a)]
			if a[1].Z() && ord(a) >= 2 {
				d++
			}
			return Int(d), nil
		}),
		"firstMonthOfQuarter()Ljava/time/Month;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enumRet(moyClass, int(ord(a)/3*3))
		}),
	)

	// TextStyle.
	reg("java/time/format/TextStyle",
		"isStandalone()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a)&1 == 1), nil }),
		"asStandalone()"+jtStyle, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enumRet("java/time/format/TextStyle", int(ord(a)|1))
		}),
		"asNormal()"+jtStyle, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enumRet("java/time/format/TextStyle", int(ord(a)&^1))
		}),
	)

	// ChronoField and ChronoUnit.
	reg(cfClass,
		"getDisplayName("+jtLocale+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(fieldNames[ord(a)]), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(fieldNames[ord(a)]), nil }),
		"getBaseUnit()"+jtUnit, nat(func(t *Thread, a []Value) (Value, *Object) { return t.enumRet(cuClass, fieldUnits[ord(a)][0]) }),
		"getRangeUnit()"+jtUnit, nat(func(t *Thread, a []Value) (Value, *Object) { return t.enumRet(cuClass, fieldUnits[ord(a)][1]) }),
		"range()"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.rangeObj(fieldRanges[ord(a)])), nil }),
		"isDateBased()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a) >= fDayOfWeek && ord(a) <= fEra), nil }),
		"isTimeBased()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a) < fDayOfWeek), nil }),
		"checkValidValue(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if err := checkField(int(ord(a)), a[1].J()); err != nil {
				return void, t.jthrow(err)
			}
			return a[1], nil
		}),
		"checkValidIntValue(J)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := int(ord(a))
			if !fieldRanges[f].isInt() || !fieldRanges[f].valid(a[1].J()) {
				if !fieldRanges[f].isInt() {
					return void, t.throwNew("java/time/DateTimeException", "Invalid int value for "+fieldNames[f]+": "+strconv.FormatInt(a[1].J(), 10))
				}
				return void, t.jthrow(checkField(f, a[1].J()))
			}
			return Int(int32(a[1].J())), nil
		}),
		"isSupportedBy("+jtAcc+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "isSupported", "("+jtField+")Z", a[0])
		}),
		"rangeRefinedBy("+jtAcc+")"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "range", "("+jtField+")"+jtRange, a[0])
		}),
		"getFrom("+jtAcc+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "getLong", "("+jtField+")J", a[0])
		}),
		"adjustInto("+jtTemp+"J)"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "with", "("+jtField+"J)"+jtTemp, a[0], a[2])
		}),
	)
	reg(cuClass,
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(unitNames[ord(a)]), nil }),
		"getDuration()"+jtDur, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := unitDur[ord(a)]
			return Ref(t.durObj(jdur{d[0], int32(d[1])})), nil
		}),
		"isDurationEstimated()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a) >= uDays), nil }),
		"isDateBased()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a) >= uDays && ord(a) != uForever), nil }),
		"isTimeBased()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ord(a) < uDays), nil }),
		"isSupportedBy("+jtTemp+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "isSupported", "("+jtUnit+")Z", a[0])
		}),
		"addTo("+jtTemp+"J)"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "plus", "(J"+jtUnit+")"+jtTemp, a[2], a[0])
		}),
		"between("+jtTemp+jtTemp+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return t.vcall(a[1].R, "until", "("+jtTemp+jtUnit+")J", a[2], a[0])
		}),
	)

	// The temporal interfaces' defaults, for classes outside java.time.
	reg("java/time/temporal/TemporalAccessor",
		"range("+jtField+")"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("field")
			}
			if f := enumOrd(a[1].R, cfClass); f >= 0 {
				ok, exc := t.vcall(a[0].R, "isSupported", "("+jtField+")Z", a[1])
				if exc != nil {
					return void, exc
				}
				if !ok.Z() {
					return void, t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unsupported field: "+fieldNames[f])
				}
				return Ref(t.rangeObj(fieldRanges[f])), nil
			}
			return t.vcall(a[1].R, "rangeRefinedBy", "("+jtAcc+")"+jtRange, a[0])
		}),
		"get("+jtField+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := t.vcall(a[0].R, "range", "("+jtField+")"+jtRange, a[1])
			if exc != nil {
				return void, exc
			}
			n, exc := t.vcall(a[0].R, "getLong", "("+jtField+")J", a[1])
			if exc != nil {
				return void, exc
			}
			vr := r.R.native.(*vrange)
			if !vr.isInt() || !vr.valid(n.J()) {
				s, _ := t.toStringObj(a[1].R)
				return void, t.throwNew("java/time/DateTimeException", "Invalid value for "+GoString(s)+" (valid values "+vr.String()+"): "+strconv.FormatInt(n.J(), 10))
			}
			return Int(int32(n.J())), nil
		}),
		"query("+jtQuery+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("query")
			}
			return t.vcall(a[1].R, "queryFrom", "("+jtAcc+")"+obj, a[0])
		}),
	)
	reg("java/time/temporal/Temporal",
		"with(Ljava/time/temporal/TemporalAdjuster;)"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.withAdjuster(a[0].R, a[1].R) }),
		"plus("+jtAmount+")"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[0].R, a[1].R, false) }),
		"minus("+jtAmount+")"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[0].R, a[1].R, true) }),
		"minus(J"+jtUnit+")"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].J()
			if n == math.MinInt64 {
				r, exc := t.vcall(a[0].R, "plus", "(J"+jtUnit+")"+jtTemp, Long(math.MaxInt64), a[2])
				if exc != nil {
					return void, exc
				}
				return t.vcall(r.R, "plus", "(J"+jtUnit+")"+jtTemp, Long(1), a[2])
			}
			return t.vcall(a[0].R, "plus", "(J"+jtUnit+")"+jtTemp, Long(-n), a[2])
		}),
	)
	reg("java/time/temporal/TemporalField",
		"getDisplayName("+jtLocale+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[0].R)
			return Ref(s), exc
		}),
	)
	reg("java/time/temporal/TemporalUnit",
		"isSupportedBy("+jtTemp+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[1].R, "isSupported", "("+jtUnit+")Z", a[0])
		}),
	)

	// ValueRange.
	vr := func(a []Value) vrange { return *a[0].R.native.(*vrange) }
	rangeRet := func(t *Thread, r vrange, msg string) (Value, *Object) {
		if msg != "" {
			return void, t.throwNew("java/lang/IllegalArgumentException", msg)
		}
		return Ref(t.rangeObj(r)), nil
	}
	check := func(t *Thread, a []Value, n int64, intOnly bool) *Object {
		r := vr(a)
		if r.valid(n) && (!intOnly || r.isInt()) {
			return nil
		}
		if a[2].R == nil {
			return t.throwNew("java/time/DateTimeException", "Invalid value (valid values "+r.String()+"): "+strconv.FormatInt(n, 10))
		}
		s, exc := t.toStringObj(a[2].R)
		if exc != nil {
			return exc
		}
		return t.throwNew("java/time/DateTimeException", "Invalid value for "+GoString(s)+" (valid values "+r.String()+"): "+strconv.FormatInt(n, 10))
	}
	reg("java/time/temporal/ValueRange",
		"<init>()V", noop,
		"of(JJ)"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			min, max := a[0].J(), a[1].J()
			if min > max {
				return rangeRet(t, vrange{}, "Minimum value must be less than maximum value")
			}
			return rangeRet(t, fixedRange(min, max), "")
		}),
		"of(JJJ)"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			min, maxS, maxL := a[0].J(), a[1].J(), a[2].J()
			if min > maxS {
				return rangeRet(t, vrange{}, "Minimum value must be less than smallest maximum value")
			}
			if maxS > maxL {
				return rangeRet(t, vrange{}, "Smallest maximum value must be less than largest maximum value")
			}
			return rangeRet(t, vrange{min, min, maxS, maxL}, "")
		}),
		"of(JJJJ)"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			r := vrange{a[0].J(), a[1].J(), a[2].J(), a[3].J()}
			switch {
			case r.minS > r.minL:
				return rangeRet(t, r, "Smallest minimum value must be less than largest minimum value")
			case r.maxS > r.maxL:
				return rangeRet(t, r, "Smallest maximum value must be less than largest maximum value")
			case r.minL > r.maxL:
				return rangeRet(t, r, "Minimum value must be less than maximum value")
			case r.minS > r.maxS:
				return rangeRet(t, r, "Minimum value must be less than maximum value")
			}
			return rangeRet(t, r, "")
		}),
		"isFixed()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := vr(a)
			return Bool(r.minS == r.minL && r.maxS == r.maxL), nil
		}),
		"getMinimum()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(vr(a).minS), nil }),
		"getLargestMinimum()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(vr(a).minL), nil }),
		"getSmallestMaximum()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(vr(a).maxS), nil }),
		"getMaximum()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(vr(a).maxL), nil }),
		"isIntValue()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(vr(a).isInt()), nil }),
		"isValidValue(J)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(vr(a).valid(a[1].J())), nil }),
		"isValidIntValue(J)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(vr(a).isInt() && vr(a).valid(a[1].J())), nil
		}),
		"checkValidValue(J"+jtField+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := check(t, a, a[1].J(), false); exc != nil {
				return void, exc
			}
			return a[1], nil
		}),
		"checkValidIntValue(J"+jtField+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := check(t, a, a[1].J(), true); exc != nil {
				return void, exc
			}
			return Int(int32(a[1].J())), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, _ := a[1].R.native.(*vrange)
			if a[1].R == nil || o == nil {
				return Bool(false), nil
			}
			return Bool(*o == vr(a)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r := vr(a)
			h := r.minS + r.minL<<16 + r.minL>>48 + r.maxS<<32 + r.maxS>>32 + r.maxL<<48 + r.maxL>>16
			return Int(int32(h ^ int64(uint64(h)>>32))), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(vr(a).String()), nil }),
	)

	// TemporalAdjusters.
	const adjClass = "java/time/temporal/TemporalAdjusters$Adjuster"
	defGoClass(adjClass, "", []string{"java/time/temporal/TemporalAdjuster"},
		"adjustInto("+jtTemp+")"+jtTemp, nat(func(t *Thread, a []Value) (Value, *Object) {
			return a[0].R.native.(adjFunc)(t, a[1].R)
		}),
	)
	adjRet := func(t *Thread, f adjFunc) (Value, *Object) { return Ref(t.vm.newGo(adjClass, f)), nil }
	// byDate adjusts a Temporal's date: by EPOCH_DAY.
	byDate := func(f func(d tval) (tval, error)) adjFunc {
		return func(t *Thread, o *Object) (Value, *Object) {
			if o == nil {
				return void, t.npe("temporal")
			}
			ed, exc := t.accGetLong(o, fEpochDay)
			if exc != nil {
				return void, exc
			}
			d, err := dateOfEpochDay(ed)
			if err == nil {
				d, err = f(d)
			}
			if err != nil {
				return void, t.jthrow(err)
			}
			r, exc := t.withObj(o, fEpochDay, d.epochDay())
			return Ref(r), exc
		}
	}
	simple := func(f func(d tval) (tval, error)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return adjRet(t, byDate(f)) })
	}
	dowArg := func(t *Thread, o *Object) (int64, *Object) {
		if o == nil {
			return 0, t.npe("dayOfWeek")
		}
		return int64(enumOf(o).ordinal) + 1, nil
	}
	inMonth := func(ordinal, dow int64) func(d tval) (tval, error) {
		return func(d tval) (tval, error) {
			if ordinal >= 0 {
				first := prevValid(d.y, d.mo, 1)
				diff := (dow - first.dow() + 7) % 7
				diff += (ordinal - 1) * 7
				return first.plusDate(diff, uDays)
			}
			last := prevValid(d.y, d.mo, 31)
			diff := dow - last.dow()
			if diff > 0 {
				diff -= 7
			}
			diff -= (-ordinal - 1) * 7
			return last.plusDate(diff, uDays)
		}
	}
	relative := func(name string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			dow, exc := dowArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return adjRet(t, byDate(func(d tval) (tval, error) {
				cur := d.dow()
				switch name {
				case "next", "nextOrSame":
					if name == "nextOrSame" && cur == dow {
						return d, nil
					}
					diff := cur - dow
					if diff >= 0 {
						return d.plusDate(7-diff, uDays)
					}
					return d.plusDate(-diff, uDays)
				default:
					if name == "previousOrSame" && cur == dow {
						return d, nil
					}
					diff := dow - cur
					if diff >= 0 {
						return d.plusDate(-(7 - diff), uDays)
					}
					return d.plusDate(diff, uDays)
				}
			}))
		})
	}
	const tadj = "Ljava/time/temporal/TemporalAdjuster;"
	const dowD = "Ljava/time/DayOfWeek;"
	reg("java/time/temporal/TemporalAdjusters",
		"<init>()V", noop,
		"firstDayOfMonth()"+tadj, simple(func(d tval) (tval, error) { return prevValid(d.y, d.mo, 1), nil }),
		"lastDayOfMonth()"+tadj, simple(func(d tval) (tval, error) { return prevValid(d.y, d.mo, 31), nil }),
		"firstDayOfNextMonth()"+tadj, simple(func(d tval) (tval, error) {
			n := prevValid(d.y, d.mo, 1)
			return n.plusDate(1, uMonths)
		}),
		"firstDayOfYear()"+tadj, simple(func(d tval) (tval, error) { return prevValid(d.y, 1, 1), nil }),
		"lastDayOfYear()"+tadj, simple(func(d tval) (tval, error) { return prevValid(d.y, 12, 31), nil }),
		"firstDayOfNextYear()"+tadj, simple(func(d tval) (tval, error) {
			n := prevValid(d.y, 1, 1)
			return n.plusDate(1, uYears)
		}),
		"firstInMonth("+dowD+")"+tadj, nat(func(t *Thread, a []Value) (Value, *Object) {
			dow, exc := dowArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return adjRet(t, byDate(inMonth(1, dow)))
		}),
		"lastInMonth("+dowD+")"+tadj, nat(func(t *Thread, a []Value) (Value, *Object) {
			dow, exc := dowArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			return adjRet(t, byDate(inMonth(-1, dow)))
		}),
		"dayOfWeekInMonth(I"+dowD+")"+tadj, nat(func(t *Thread, a []Value) (Value, *Object) {
			dow, exc := dowArg(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			return adjRet(t, byDate(inMonth(int64(a[0].I()), dow)))
		}),
		"next("+dowD+")"+tadj, relative("next"),
		"nextOrSame("+dowD+")"+tadj, relative("nextOrSame"),
		"previous("+dowD+")"+tadj, relative("previous"),
		"previousOrSame("+dowD+")"+tadj, relative("previousOrSame"),
		"ofDateAdjuster(Ljava/util/function/UnaryOperator;)"+tadj, nat(func(t *Thread, a []Value) (Value, *Object) {
			op := a[0].R
			if op == nil {
				return void, t.npe("dateBasedAdjuster")
			}
			return adjRet(t, func(t *Thread, o *Object) (Value, *Object) {
				d, exc := t.accessorTval(o, kDate)
				if exc != nil {
					return void, exc
				}
				r, exc := t.apply(op, t.newTV(d))
				if exc != nil {
					return void, exc
				}
				if r == nil {
					return void, t.npe("")
				}
				return t.vcall(o, "with", "(Ljava/time/temporal/TemporalAdjuster;)"+jtTemp, Ref(r))
			})
		}),
	)

	// Clock.
	clockOf := func(a []Value) *jclock { return a[0].R.native.(*jclock) }
	newClock := func(t *Thread, c jclock) *Object { return t.vm.newGo("java/time/Clock$Go", &c) }
	clockRet := func(t *Thread, c jclock) (Value, *Object) { return Ref(newClock(t, c)), nil }
	reg("java/time/Clock",
		"<init>()V", noop,
		"systemUTC()"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			return clockRet(t, jclock{kind: 'S', zone: offsetZone(0)})
		}),
		"systemDefaultZone()"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			return clockRet(t, jclock{kind: 'S', zone: t.defaultJZone()})
		}),
		"system("+jtZone+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := jzoneOf(a[0].R)
			if z == nil {
				return void, t.npe("zone")
			}
			return clockRet(t, jclock{kind: 'S', zone: z})
		}),
		"fixed("+jtInst+jtZone+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			i, z := tvOf(a[0].R), jzoneOf(a[1].R)
			if i == nil || z == nil {
				return void, t.npe("")
			}
			return clockRet(t, jclock{kind: 'F', zone: z, inst: *i})
		}),
		"offset("+jtClock+jtDur+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := durOfObj(a[1].R)
			if a[0].R == nil || d == nil {
				return void, t.npe("")
			}
			if *d == (jdur{}) {
				return a[0], nil
			}
			return clockRet(t, jclock{kind: 'O', base: a[0].R, dur: *d})
		}),
		"tick("+jtClock+jtDur+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := durOfObj(a[1].R)
			if a[0].R == nil || d == nil {
				return void, t.npe("")
			}
			if d.sec < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Tick duration must not be negative")
			}
			n, err := d.toNanos()
			if err != nil {
				return void, t.jthrow(err)
			}
			if n%1_000_000 != 0 && nps%n != 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Invalid tick duration")
			}
			if n <= 1 {
				return a[0], nil
			}
			return clockRet(t, jclock{kind: 'T', base: a[0].R, tick: n})
		}),
		"millis()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			i, exc := t.vcall(a[0].R, "instant", "()"+jtInst)
			if exc != nil {
				return void, exc
			}
			ms, err := instMillis(tvOf(i.R))
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(ms), nil
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].R == a[1].R), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := t.hashCode(a[0].R)
			return Int(h), exc
		}),
	)
	for _, p := range []struct {
		name string
		tick int64
	}{{"tickMillis", 1_000_000}, {"tickSeconds", nps}, {"tickMinutes", 60 * nps}} {
		p := p
		reg("java/time/Clock", p.name+"("+jtZone+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := jzoneOf(a[0].R)
			if z == nil {
				return void, t.npe("zone")
			}
			return clockRet(t, jclock{kind: 'T', base: newClock(t, jclock{kind: 'S', zone: z}), tick: p.tick})
		}))
	}
	defGoClass("java/time/Clock$Go", "java/time/Clock", []string{"java/io/Serializable"},
		"instant()"+jtInst, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := clockOf(a)
			switch c.kind {
			case 'S':
				s, n := systemNow()
				return Ref(t.newTV(tval{k: kInst, sec: s, nano: n})), nil
			case 'F':
				return Ref(t.newTV(c.inst)), nil
			}
			i, exc := t.vcall(c.base, "instant", "()"+jtInst)
			if exc != nil {
				return void, exc
			}
			v := tvOf(i.R)
			if c.kind == 'O' {
				return t.tvRet(instPlus(v.sec, int64(v.nano), c.dur.sec, int64(c.dur.nano)))
			}
			if c.tick%1_000_000 == 0 {
				ms, err := instMillis(v)
				if err != nil {
					return void, t.jthrow(err)
				}
				tm := c.tick / 1_000_000
				ms -= floorMod(ms, tm)
				return t.tvRet(instOf(floorDiv(ms, 1000), floorMod(ms, 1000)*1_000_000))
			}
			return t.tvRet(instPlus(v.sec, int64(v.nano), 0, -floorMod(int64(v.nano), c.tick)))
		}),
		"getZone()"+jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := clockOf(a)
			if c.base != nil {
				return t.vcall(c.base, "getZone", "()"+jtZone)
			}
			return Ref(t.zoneObj(c.zone)), nil
		}),
		"withZone("+jtZone+")"+jtClock, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := *clockOf(a)
			z := jzoneOf(a[1].R)
			if z == nil {
				return void, t.npe("zone")
			}
			if c.base != nil {
				b, exc := t.vcall(c.base, "withZone", "("+jtZone+")"+jtClock, a[1])
				if exc != nil {
					return void, exc
				}
				c.base = b.R
			} else {
				c.zone = z
			}
			return clockRet(t, c)
		}),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := clockOf(a)
			o, _ := a[1].R.native.(*jclock)
			if a[1].R == nil || o == nil || o.kind != c.kind || o.dur != c.dur || o.tick != c.tick || o.inst != c.inst {
				return Bool(false), nil
			}
			if (c.zone == nil) != (o.zone == nil) || c.zone != nil && !c.zone.equal(o.zone) {
				return Bool(false), nil
			}
			if c.base != nil {
				eq, exc := t.equals(c.base, o.base)
				return Bool(eq), exc
			}
			return Bool(true), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := clockOf(a)
			if c.zone != nil {
				return Int(c.zone.hash() + 1), nil
			}
			return Int(int32(c.tick) ^ longHash(c.dur.sec)), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := clockOf(a)
			switch c.kind {
			case 'S':
				return t.str("SystemClock[" + c.zone.id + "]"), nil
			case 'F':
				return t.str("FixedClock[" + c.inst.String() + "," + c.zone.id + "]"), nil
			}
			b, exc := t.toStringObj(c.base)
			if exc != nil {
				return void, exc
			}
			if c.kind == 'O' {
				return t.str("OffsetClock[" + GoString(b) + "," + c.dur.String() + "]"), nil
			}
			return t.str("TickClock[" + GoString(b) + "," + jdur{c.tick / nps, int32(c.tick % nps)}.String() + "]"), nil
		}),
	)

	// DateTimeParseException.
	parseErrOf := func(a []Value) *parseErr {
		p, _ := throwableOf(a[0].R).extra.(*parseErr)
		if p == nil {
			return &parseErr{}
		}
		return p
	}
	ctor := func(withCause bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			th.message = a[1].R
			var text *Object
			if a[2].R != nil {
				s, exc := t.toStringObj(a[2].R)
				if exc != nil {
					return void, exc
				}
				text = s
			}
			th.extra = &parseErr{text: text, index: a[3].I()}
			if withCause {
				th.cause, th.causeSet = a[4].R, true
			}
			return void, nil
		})
	}
	reg("java/time/format/DateTimeParseException",
		"<init>("+str+cs+"I)V", ctor(false),
		"<init>("+str+cs+"ILjava/lang/Throwable;)V", ctor(true),
		"getParsedString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := parseErrOf(a)
			if p.text != nil && p.text.class.Name != "java/lang/String" {
				s, exc := t.toStringObj(p.text)
				return Ref(s), exc
			}
			return Ref(p.text), nil
		}),
		"getErrorIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(parseErrOf(a).index), nil }),
	)

	// The static fields.
	statics := func(class string, vals map[string]func(t *Thread) *Object) {
		clinits[class] = func(t *Thread, c *Class) *Object {
			for k, f := range vals {
				setStatic(c, k, Ref(f(t)))
			}
			return nil
		}
	}
	tvf := func(v tval) func(t *Thread) *Object { return func(t *Thread) *Object { return t.newTV(v) } }
	minDate := tval{y: minYear, mo: 1, d: 1}
	maxDate := tval{y: maxYear, mo: 12, d: 31}
	maxNod := int64(npd - 1)
	with := func(v tval, k byte, nod int64, off int32) tval {
		v.k, v.nod, v.off = k, nod, off
		return v
	}
	statics("java/time/LocalDate", map[string]func(t *Thread) *Object{
		"MIN": tvf(with(minDate, kDate, 0, 0)), "MAX": tvf(with(maxDate, kDate, 0, 0)),
		"EPOCH": tvf(tval{k: kDate, y: 1970, mo: 1, d: 1})})
	statics("java/time/LocalTime", map[string]func(t *Thread) *Object{
		"MIN": tvf(tval{k: kTime}), "MAX": tvf(tval{k: kTime, nod: maxNod}),
		"MIDNIGHT": tvf(tval{k: kTime}), "NOON": tvf(tval{k: kTime, nod: 12 * 3600 * nps})})
	statics("java/time/LocalDateTime", map[string]func(t *Thread) *Object{
		"MIN": tvf(with(minDate, kDT, 0, 0)), "MAX": tvf(with(maxDate, kDT, maxNod, 0))})
	statics("java/time/OffsetDateTime", map[string]func(t *Thread) *Object{
		"MIN": tvf(with(minDate, kODT, 0, 18*3600)), "MAX": tvf(with(maxDate, kODT, maxNod, -18*3600))})
	statics("java/time/OffsetTime", map[string]func(t *Thread) *Object{
		"MIN": tvf(tval{k: kOTime, off: 18 * 3600}), "MAX": tvf(tval{k: kOTime, nod: maxNod, off: -18 * 3600})})
	statics("java/time/Instant", map[string]func(t *Thread) *Object{
		"EPOCH": tvf(tval{k: kInst}), "MIN": tvf(tval{k: kInst, sec: minInstant}),
		"MAX": tvf(tval{k: kInst, sec: maxInstant, nano: 999_999_999})})
	statics("java/time/Duration", map[string]func(t *Thread) *Object{"ZERO": func(t *Thread) *Object { return t.durObj(jdur{}) }})
	statics("java/time/Period", map[string]func(t *Thread) *Object{"ZERO": func(t *Thread) *Object { return t.perObj(jper{}) }})
	statics("java/time/ZoneOffset", map[string]func(t *Thread) *Object{
		"UTC": func(t *Thread) *Object { return t.zoneObj(offsetZone(0)) },
		"MIN": func(t *Thread) *Object { return t.zoneObj(offsetZone(-18 * 3600)) },
		"MAX": func(t *Thread) *Object { return t.zoneObj(offsetZone(18 * 3600)) }})
	clinits["java/time/ZoneId"] = func(t *Thread, c *Class) *Object {
		m, exc := t.newInstance("java/util/HashMap")
		if exc != nil {
			return exc
		}
		for k, v := range shortIDs {
			if _, exc := t.vcall(m, "put", "("+obj+obj+")"+obj, t.str(k), t.str(v)); exc != nil {
				return exc
			}
		}
		r, exc := t.InvokeStatic("java/util/Collections", "unmodifiableMap", "(Ljava/util/Map;)Ljava/util/Map;", Ref(m))
		if exc != nil {
			return exc
		}
		setStatic(c, "SHORT_IDS", r)
		return nil
	}
}

// adjFunc is a TemporalAdjusters adjuster's payload.
type adjFunc func(t *Thread, temporal *Object) (Value, *Object)

// jclock is the payload of the runtime's Clocks: system ('S'), fixed
// ('F'), offset ('O') and tick ('T').
type jclock struct {
	kind byte
	zone *jzone
	inst tval
	base *Object
	dur  jdur
	tick int64
}

func (t *Thread) unsupportedUnit(u *Object) *Object {
	if u == nil {
		return t.npe("unit")
	}
	s, exc := t.toStringObj(u)
	if exc != nil {
		return exc
	}
	return t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unsupported unit: "+GoString(s))
}

func (t *Thread) unitList(us ...int) (Value, *Object) {
	xs := make([]*Object, len(us))
	for i, u := range us {
		o, exc := t.unitObj(u)
		if exc != nil {
			return void, exc
		}
		xs[i] = o
	}
	return Ref(t.newFixedList(xs, true)), nil
}

// Big-number helpers for Duration's division.

func durTotalNanos(d jdur) (*big.Int, error) {
	x := big.NewInt(d.sec)
	x.Mul(x, big.NewInt(nps))
	return x.Add(x, big.NewInt(int64(d.nano))), nil
}

// bigDiv divides rounding toward zero, as BigDecimal.divide(n, DOWN).
func bigDiv(x *big.Int, n int64) *big.Int { return new(big.Int).Quo(x, big.NewInt(n)) }

func bigQuo(x, y *big.Int) *big.Int { return new(big.Int).Quo(x, y) }

func durFromBig(x *big.Int) (jdur, error) {
	q, r := new(big.Int).DivMod(x, big.NewInt(nps), new(big.Int))
	if !q.IsInt64() {
		return jdur{}, &jerr{"java/lang/ArithmeticException", "Exceeds capacity of Duration: " + x.String()}
	}
	return jdur{sec: q.Int64(), nano: int32(r.Int64())}, nil
}
