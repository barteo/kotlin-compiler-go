package vm

import (
	"math"
	"math/big"
	"strings"
)

// The bridges between java.time and the older date and time classes:
// Date, java.sql's types, Calendar, TimeZone, FileTime, TimeUnit,
// Thread's Duration methods and ZipEntry's local times.

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	instArg := func(t *Thread, o *Object) (*tval, *Object) {
		if o == nil {
			return nil, t.npe("instant")
		}
		v := tvOf(o)
		if v == nil || v.k != kInst {
			return nil, t.throwNew("java/lang/ClassCastException", o.class.JavaName())
		}
		return v, nil
	}
	instMs := func(t *Thread, ms int64) (Value, *Object) {
		return t.tvRet(instOf(floorDiv(ms, 1000), floorMod(ms, 1000)*1_000_000))
	}
	// local is the date-time a millisecond instant has in the default zone.
	local := func(t *Thread, sec int64, nano int32) (tval, *Object) {
		v, err := zdtOfInstant(sec, nano, t.defaultJZone())
		if err != nil {
			return tval{}, t.jthrow(err)
		}
		return v, nil
	}
	// epochOf is a local date-time's epoch second in the default zone.
	epochOf := func(t *Thread, v tval) int64 {
		d := tval{k: kDT, y: v.y, mo: v.mo, d: v.d, nod: v.nod}
		z := zdtOfLocal(d, t.defaultJZone(), nil)
		return z.epochSecond()
	}
	unsupported := nat(func(t *Thread, a []Value) (Value, *Object) {
		return void, t.throwNew("java/lang/UnsupportedOperationException", "")
	})
	ms := func(a []Value) int64 { return dateOf(a[0].R).ms }

	reg("java/util/Date",
		"from(Ljava/time/Instant;)Ljava/util/Date;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := instArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			m, err := instMillis(v)
			if err != nil {
				cause := t.jthrow(err)
				return void, t.newThrowable("java/lang/IllegalArgumentException", t.vm.NewString(jerrString(err)), cause)
			}
			return Ref(t.newDate("java/util/Date", m)), nil
		}),
		"toInstant()Ljava/time/Instant;", nat(func(t *Thread, a []Value) (Value, *Object) { return instMs(t, ms(a)) }),
	)
	reg("java/sql/Date",
		"toInstant()Ljava/time/Instant;", unsupported,
		"toLocalDate()Ljava/time/LocalDate;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := local(t, floorDiv(ms(a), 1000), 0)
			if exc != nil {
				return void, exc
			}
			r, _ := v.convert(kDate)
			return Ref(t.newTV(r)), nil
		}),
		"valueOf(Ljava/time/LocalDate;)Ljava/sql/Date;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			v := tvOf(a[0].R)
			return Ref(t.newDate("java/sql/Date", epochOf(t, tval{k: kDT, y: v.y, mo: v.mo, d: v.d})*1000)), nil
		}),
	)
	reg("java/sql/Time",
		"toInstant()Ljava/time/Instant;", unsupported,
		"toLocalTime()Ljava/time/LocalTime;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := local(t, floorDiv(ms(a), 1000), 0)
			if exc != nil {
				return void, exc
			}
			r, _ := v.convert(kTime)
			return Ref(t.newTV(r)), nil
		}),
		"valueOf(Ljava/time/LocalTime;)Ljava/sql/Time;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			v := tvOf(a[0].R)
			sec := epochOf(t, tval{k: kDT, y: 1970, mo: 1, d: 1, nod: v.nod / nps * nps})
			return Ref(t.newDate("java/sql/Time", sec*1000)), nil
		}),
	)
	const ts = "java/sql/Timestamp"
	newTs := func(t *Thread, sec int64, nano int32) *Object {
		o := t.vm.alloc(t.vm.mustLoad(ts))
		o.native = jdate{ms: sec*1000 + int64(nano)/1_000_000, nanos: nano}
		return o
	}
	reg(ts,
		"from(Ljava/time/Instant;)Ljava/sql/Timestamp;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := instArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if v.sec > math.MaxInt64/1000 || v.sec < math.MinInt64/1000 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "java.lang.ArithmeticException: long overflow")
			}
			return Ref(newTs(t, v.sec, v.nano)), nil
		}),
		"toInstant()Ljava/time/Instant;", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dateOf(a[0].R)
			return t.tvRet(instOf(floorDiv(d.ms, 1000), int64(d.nanos)))
		}),
		"toLocalDateTime()Ljava/time/LocalDateTime;", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := dateOf(a[0].R)
			v, exc := local(t, floorDiv(d.ms, 1000), d.nanos)
			if exc != nil {
				return void, exc
			}
			r, _ := v.convert(kDT)
			return Ref(t.newTV(r)), nil
		}),
		"valueOf(Ljava/time/LocalDateTime;)Ljava/sql/Timestamp;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			v := tvOf(a[0].R)
			return Ref(newTs(t, epochOf(t, *v), int32(v.nod%nps))), nil
		}),
	)

	// Calendar and TimeZone.
	reg("java/util/Calendar",
		"toInstant()Ljava/time/Instant;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := t.vcall(a[0].R, "getTimeInMillis", "()J")
			if exc != nil {
				return void, exc
			}
			return instMs(t, r.J())
		}),
	)
	reg("java/util/GregorianCalendar",
		"toZonedDateTime()Ljava/time/ZonedDateTime;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := t.vcall(a[0].R, "getTimeInMillis", "()J")
			if exc != nil {
				return void, exc
			}
			m := r.J()
			z := tzToZone(&t.calOf(a[0].R).zone)
			return t.tvRet(zdtOfInstant(floorDiv(m, 1000), int32(floorMod(m, 1000)*1_000_000), z))
		}),
		"from(Ljava/time/ZonedDateTime;)Ljava/util/GregorianCalendar;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			v := tvOf(a[0].R)
			m, err := instMillis(&tval{k: kInst, sec: v.epochSecond(), nano: v.nanoOfSecond()})
			if err != nil {
				cause := t.jthrow(err)
				return void, t.newThrowable("java/lang/IllegalArgumentException", t.vm.NewString(jerrString(err)), cause)
			}
			o := t.newCalendar(jzoneToTZ(v.zone), t.defaultLocale(), m)
			c := t.calOf(o)
			c.firstDay, c.minDays = 2, 4
			return Ref(o), nil
		}),
	)
	reg("java/util/TimeZone",
		"toZoneId()Ljava/time/ZoneId;", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.zoneObj(tzToZone(z))), nil
		}),
		"getTimeZone(Ljava/time/ZoneId;)Ljava/util/TimeZone;", nat(func(t *Thread, a []Value) (Value, *Object) {
			jz := jzoneOf(a[0].R)
			if jz == nil {
				return void, t.npe("")
			}
			return Ref(t.newZone(jzoneToTZ(jz))), nil
		}),
	)

	// FileTime.
	reg(fileTimeC,
		"from(Ljava/time/Instant;)"+"Ljava/nio/file/attribute/FileTime;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := instArg(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			n := new(big.Int).Mul(big.NewInt(v.sec), big.NewInt(nps))
			n.Add(n, big.NewInt(int64(v.nano)))
			for _, u := range []string{"NANOSECONDS", "MICROSECONDS", "MILLISECONDS", "SECONDS"} {
				q, r := new(big.Int).QuoRem(n, big.NewInt(fileTimeUnits[u]), new(big.Int))
				if r.Sign() == 0 && q.IsInt64() {
					return Ref(t.newFileTime(q.Int64(), u)), nil
				}
			}
			return Ref(t.newFileTime(v.sec, "SECONDS")), nil
		}),
		"toInstant()Ljava/time/Instant;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := t.fileTimeOf(a[0])
			if exc != nil {
				return void, exc
			}
			n := f.nanos()
			s, r := new(big.Int).DivMod(n, big.NewInt(nps), new(big.Int))
			switch {
			case !s.IsInt64() && s.Sign() > 0 || s.IsInt64() && s.Int64() > maxInstant:
				return Ref(t.newTV(tval{k: kInst, sec: maxInstant, nano: 999_999_999})), nil
			case !s.IsInt64() || s.Int64() < minInstant:
				return Ref(t.newTV(tval{k: kInst, sec: minInstant})), nil
			}
			return Ref(t.newTV(tval{k: kInst, sec: s.Int64(), nano: int32(r.Int64())})), nil
		}),
	)

	// Thread and TimeUnit.
	durNanos := func(d *jdur) int64 {
		n, err := d.toNanos()
		if err != nil {
			if d.sec < 0 {
				return math.MinInt64
			}
			return math.MaxInt64
		}
		return n
	}
	durMs := func(d *jdur) int64 {
		n := durNanos(d)
		m := n / 1_000_000
		if n%1_000_000 > 0 {
			m++
		}
		return m
	}
	reg("java/lang/Thread",
		"sleep(Ljava/time/Duration;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := durOfObj(a[0].R)
			if d == nil {
				return void, t.npe("")
			}
			m := durMs(d)
			if m < 0 {
				m = 0
			}
			return void, t.sleep(m)
		}),
		"join(Ljava/time/Duration;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := durOfObj(a[1].R)
			if d == nil {
				return void, t.npe("")
			}
			s, _ := a[0].R.native.(*threadState)
			if s == nil || !s.started {
				return void, t.throwNew("java/lang/IllegalThreadStateException", "Thread not started")
			}
			if m := durMs(d); m > 0 {
				if exc := t.join(s, m); exc != nil {
					return void, exc
				}
			}
			select {
			case <-s.done:
				return Bool(true), nil
			default:
				return Bool(false), nil
			}
		}),
	)
	const tu = "java/util/concurrent/TimeUnit"
	reg(tu,
		"convert(Ljava/time/Duration;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := durOfObj(a[1].R)
			if d == nil {
				return void, t.npe("")
			}
			u := int64(timeUnitNanos[enumOf(a[0].R).ordinal])
			s, n := new(big.Int).Mul(big.NewInt(d.sec), big.NewInt(nps)), big.NewInt(int64(d.nano))
			s.Add(s, n)
			q := new(big.Int).Quo(s, big.NewInt(u)) // toward zero, as the JDK
			switch {
			case q.IsInt64():
				return Long(q.Int64()), nil
			case q.Sign() > 0:
				return Long(math.MaxInt64), nil
			}
			return Long(math.MinInt64), nil
		}),
		"toChronoUnit()Ljava/time/temporal/ChronoUnit;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.enumRet(cuClass, int(enumOf(a[0].R).ordinal))
		}),
		"of(Ljava/time/temporal/ChronoUnit;)"+"Ljava/util/concurrent/TimeUnit;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("chronoUnit")
			}
			u := enumOrd(a[0].R, cuClass)
			if u < 0 || u > uDays {
				s, exc := t.toStringObj(a[0].R)
				if exc != nil {
					return void, exc
				}
				return void, t.throwNew("java/lang/IllegalArgumentException", "No TimeUnit equivalent for "+GoString(s))
			}
			return t.enumRet(tu, u)
		}),
	)

	// ZipEntry's local times, through getTime and the default zone.
	reg("java/util/zip/ZipEntry",
		"getTimeLocal()Ljava/time/LocalDateTime;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := t.vcall(a[0].R, "getTime", "()J")
			if exc != nil || r.J() == -1 {
				return void, exc
			}
			m := r.J()
			v, exc := local(t, floorDiv(m, 1000), int32(floorMod(m, 1000)*1_000_000))
			if exc != nil {
				return void, exc
			}
			dt, _ := v.convert(kDT)
			return Ref(t.newTV(dt)), nil
		}),
		"setTimeLocal(Ljava/time/LocalDateTime;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			v := tvOf(a[1].R)
			m := epochOf(t, *v)*1000 + v.nod%nps/1_000_000
			_, exc := t.vcall(a[0].R, "setTime", "(J)V", Long(m))
			return void, exc
		}),
	)
}

// jzoneToTZ is TimeZone.getTimeZone(ZoneId).
func jzoneToTZ(z *jzone) zone {
	id := z.id
	switch {
	case z.isOffset && z.off == 0:
		id = "UTC"
	case z.isOffset:
		id = "GMT" + id
	case strings.HasPrefix(id, "UTC+") || strings.HasPrefix(id, "UTC-") || strings.HasPrefix(id, "GMT+") || strings.HasPrefix(id, "GMT-"):
		id = "GMT" + id[3:]
	case strings.HasPrefix(id, "UT+") || strings.HasPrefix(id, "UT-"):
		id = "GMT" + id[2:]
	}
	if tz, ok := lookupZone(id); ok {
		return tz
	}
	tz, _ := lookupZone("GMT")
	return tz
}

// jerrString is an error as the exception's toString prints it.
func jerrString(err error) string {
	if e, ok := err.(*jerr); ok {
		return strings.ReplaceAll(e.class, "/", ".") + ": " + e.msg
	}
	return err.Error()
}
