package vm

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

// java.time's classes: the natives over natives_time.go's values. The
// date-time value classes share their natives, found by name by
// timeValueNative, as their payloads share one type.

const (
	jtField  = "Ljava/time/temporal/TemporalField;"
	jtUnit   = "Ljava/time/temporal/TemporalUnit;"
	jtTemp   = "Ljava/time/temporal/Temporal;"
	jtAcc    = "Ljava/time/temporal/TemporalAccessor;"
	jtAmount = "Ljava/time/temporal/TemporalAmount;"
	jtQuery  = "Ljava/time/temporal/TemporalQuery;"
	jtRange  = "Ljava/time/temporal/ValueRange;"
	jtDur    = "Ljava/time/Duration;"
	jtPer    = "Ljava/time/Period;"
	jtZone   = "Ljava/time/ZoneId;"
	jtOff    = "Ljava/time/ZoneOffset;"
	jtInst   = "Ljava/time/Instant;"
	jtClock  = "Ljava/time/Clock;"
	jtStyle  = "Ljava/time/format/TextStyle;"
	jtLocale = "Ljava/util/Locale;"
	cfClass  = "java/time/temporal/ChronoField"
	cuClass  = "java/time/temporal/ChronoUnit"
	dowClass = "java/time/DayOfWeek"
	moyClass = "java/time/Month"
)

func tvOf(o *Object) *tval {
	if o == nil {
		return nil
	}
	v, _ := o.native.(*tval)
	return v
}

func (t *Thread) newTV(v tval) *Object { return t.vm.newGoOf(kindClass[v.k], &v) }

func (t *Thread) tvRet(v tval, err error) (Value, *Object) {
	if err != nil {
		return void, t.jthrow(err)
	}
	return Ref(t.newTV(v)), nil
}

func (t *Thread) zoneObj(z *jzone) *Object {
	if z.isOffset {
		return t.vm.newGoOf("java/time/ZoneOffset", z)
	}
	return t.vm.newGo("java/time/ZoneRegion", z)
}

func jzoneOf(o *Object) *jzone {
	if o == nil {
		return nil
	}
	z, _ := o.native.(*jzone)
	return z
}

func (t *Thread) durObj(d jdur) *Object { return t.vm.newGoOf("java/time/Duration", &d) }
func (t *Thread) perObj(p jper) *Object { return t.vm.newGoOf("java/time/Period", &p) }

func (t *Thread) durRet(d jdur, err error) (Value, *Object) {
	if err != nil {
		return void, t.jthrow(err)
	}
	return Ref(t.durObj(d)), nil
}

func (t *Thread) perRet(p jper, err error) (Value, *Object) {
	if err != nil {
		return void, t.jthrow(err)
	}
	return Ref(t.perObj(p)), nil
}

var enumCache sync.Map // *Class -> []*Object

// enumConst returns a runtime library enum's constant by ordinal.
func (t *Thread) enumConst(class string, ord int) (*Object, *Object) {
	c := t.vm.mustLoad(class)
	if c.state.Load() != stateInitialized {
		if exc := t.initClass(c); exc != nil {
			return nil, exc
		}
	}
	cs, ok := enumCache.Load(c)
	if !ok {
		cs, _ = enumCache.LoadOrStore(c, baseEnumConstants(c))
	}
	return cs.([]*Object)[ord], nil
}

func (t *Thread) enumRet(class string, ord int) (Value, *Object) {
	o, exc := t.enumConst(class, ord)
	return Ref(o), exc
}

// enumOrd returns the ordinal of a constant of an enum class, or -1.
func enumOrd(o *Object, class string) int {
	if o == nil || o.class.Name != class {
		return -1
	}
	return int(enumOf(o).ordinal)
}

func (t *Thread) rangeObj(r vrange) *Object {
	return t.vm.newGoOf("java/time/temporal/ValueRange", &r)
}

func (t *Thread) unitObj(u int) (*Object, *Object)   { return t.enumConst(cuClass, u) }
func (t *Thread) tfieldObj(f int) (*Object, *Object) { return t.enumConst(cfClass, f) }

// classSimple is a class's simple name.
func classSimple(class string) string { return class[strings.LastIndexByte(class, '/')+1:] }

// temporal operations on any TemporalAccessor: through Go for the
// runtime's values, through its methods for any other.

func (t *Thread) accGetLong(o *Object, f int) (int64, *Object) {
	if v := tvOf(o); v != nil {
		n, err := v.getField(f)
		if err != nil {
			return 0, t.jthrow(err)
		}
		return n, nil
	}
	fo, exc := t.tfieldObj(f)
	if exc != nil {
		return 0, exc
	}
	r, exc := t.vcall(o, "getLong", "("+jtField+")J", Ref(fo))
	return r.J(), exc
}

func (t *Thread) accSupports(o *Object, f int) (bool, *Object) {
	if v := tvOf(o); v != nil {
		return v.supportsField(f), nil
	}
	if p, ok := o.native.(*parsed); ok {
		return p.supports(f), nil
	}
	fo, exc := t.tfieldObj(f)
	if exc != nil {
		return false, exc
	}
	r, exc := t.vcall(o, "isSupported", "("+jtField+")Z", Ref(fo))
	return r.Z(), exc
}

// unableErr is the exception from() throws for an accessor it can't
// convert.
func (t *Thread) unableErr(what string, o *Object) *Object {
	s, exc := t.toStringObj(o)
	if exc != nil {
		return exc
	}
	return t.throwNew("java/time/DateTimeException", "Unable to obtain "+what+" from TemporalAccessor: "+GoString(s)+" of type "+o.class.JavaName())
}

// accessorTval is X.from(accessor) for a value kind.
func (t *Thread) accessorTval(o *Object, k byte) (tval, *Object) {
	if o == nil {
		return tval{}, t.npe("temporal")
	}
	what := classSimple(kindClass[k])
	if v := tvOf(o); v != nil {
		if r, ok := v.convert(k); ok {
			return r, nil
		}
		return tval{}, t.unableErr(what, o)
	}
	if p, ok := o.native.(*parsed); ok {
		r, err := p.toKind(k)
		if err != nil {
			s, exc := t.toStringObj(o)
			if exc != nil {
				return tval{}, exc
			}
			msg := "Unable to obtain " + what + " from TemporalAccessor: " + GoString(s) + " of type " + o.class.JavaName()
			th := t.newThrowable("java/time/DateTimeException", t.vm.NewString(msg), nil)
			if e, ok := err.(*jerr); ok && e.msg != "" {
				throwableOf(th).cause, throwableOf(th).causeSet = t.jthrow(err), true
			}
			return tval{}, th
		}
		return r, nil
	}
	// Any other accessor, by its fields.
	get := func(f int) (int64, bool, *Object) {
		ok, exc := t.accSupports(o, f)
		if exc != nil || !ok {
			return 0, false, exc
		}
		n, exc := t.accGetLong(o, f)
		return n, exc == nil, exc
	}
	r := tval{k: k}
	need := func(fs ...int) ([]int64, bool, *Object) {
		var out []int64
		for _, f := range fs {
			n, ok, exc := get(f)
			if exc != nil || !ok {
				return nil, false, exc
			}
			out = append(out, n)
		}
		return out, true, nil
	}
	var fs []int
	switch k {
	case kInst:
		fs = []int{fInstantSeconds, fNanoOfSecond}
	case kYear:
		fs = []int{fYear}
	case kYM:
		fs = []int{fYear, fMonthOfYear}
	case kMD:
		fs = []int{fMonthOfYear, fDayOfMonth}
	default:
		if hasDate(k) {
			fs = append(fs, fEpochDay)
		}
		if hasTime(k) {
			fs = append(fs, fNanoOfDay)
		}
		if hasOff(k) {
			fs = append(fs, fOffsetSeconds)
		}
	}
	ns, ok, exc := need(fs...)
	if exc != nil {
		return tval{}, exc
	}
	if !ok || k == kZDT {
		return tval{}, t.unableErr(what, o)
	}
	switch k {
	case kInst:
		r.sec, r.nano = ns[0], int32(ns[1])
	case kYear:
		r.y = ns[0]
	case kYM:
		r.y, r.mo = ns[0], int(ns[1])
	case kMD:
		r.mo, r.d = int(ns[0]), int(ns[1])
	default:
		i := 0
		if hasDate(k) {
			d, err := dateOfEpochDay(ns[0])
			if err != nil {
				return tval{}, t.jthrow(err)
			}
			r.setDate(d)
			i++
		}
		if hasTime(k) {
			r.nod = ns[i]
			i++
		}
		if hasOff(k) {
			r.off = int32(ns[i])
		}
	}
	return r, nil
}

// accessorZone is ZoneId.from or, if offsetOnly, ZoneOffset.from.
func (t *Thread) accessorZone(o *Object, offsetOnly bool) (*jzone, *Object) {
	if o == nil {
		return nil, t.npe("temporal")
	}
	what := "ZoneId"
	if offsetOnly {
		what = "ZoneOffset"
	}
	if z := jzoneOf(o); z != nil {
		if !offsetOnly || z.isOffset {
			return z, nil
		}
	}
	if v := tvOf(o); v != nil && hasOff(v.k) {
		if v.k == kZDT && !offsetOnly {
			return v.zone, nil
		}
		return offsetZone(v.off), nil
	}
	if p, ok := o.native.(*parsed); ok {
		if p.zone != nil && (!offsetOnly || p.zone.isOffset) {
			return p.zone, nil
		}
		if off, ok := p.fields[fOffsetSeconds]; ok {
			return offsetZone(int32(off)), nil
		}
	}
	return nil, t.unableErr(what, o)
}

// untilObj is start.until(end, unit).
func (t *Thread) untilObj(a, b *Object, u int) (int64, *Object) {
	if v := tvOf(a); v != nil {
		e, exc := t.accessorTval(b, v.k)
		if exc != nil {
			return 0, exc
		}
		n, err := v.until(&e, u)
		if err != nil {
			return 0, t.jthrow(err)
		}
		return n, nil
	}
	uo, exc := t.unitObj(u)
	if exc != nil {
		return 0, exc
	}
	r, exc := t.vcall(a, "until", "("+jtTemp+jtUnit+")J", Ref(b), Ref(uo))
	return r.J(), exc
}

// plusObj is temporal.plus(amount, unit) on any Temporal.
func (t *Thread) plusObj(o *Object, n int64, u int) (*Object, *Object) {
	if v := tvOf(o); v != nil {
		r, err := v.plusUnit(n, u)
		if err != nil {
			return nil, t.jthrow(err)
		}
		return t.newTV(r), nil
	}
	uo, exc := t.unitObj(u)
	if exc != nil {
		return nil, exc
	}
	r, exc := t.vcall(o, "plus", "(J"+jtUnit+")"+jtTemp, Long(n), Ref(uo))
	return r.R, exc
}

// withObj is temporal.with(field, value) on any Temporal.
func (t *Thread) withObj(o *Object, f int, n int64) (*Object, *Object) {
	if v := tvOf(o); v != nil {
		r, err := v.withField(f, n)
		if err != nil {
			return nil, t.jthrow(err)
		}
		return t.newTV(r), nil
	}
	fo, exc := t.tfieldObj(f)
	if exc != nil {
		return nil, exc
	}
	r, exc := t.vcall(o, "with", "("+jtField+"J)"+jtTemp, Ref(fo), Long(n))
	return r.R, exc
}

// adjustPairs are the fields a value sets when it adjusts a Temporal.
func adjustPairs(v *tval) [][2]int64 {
	switch v.k {
	case kDate:
		return [][2]int64{{fEpochDay, v.epochDay()}}
	case kTime:
		return [][2]int64{{fNanoOfDay, v.nod}}
	case kDT:
		return [][2]int64{{fEpochDay, v.epochDay()}, {fNanoOfDay, v.nod}}
	case kODT:
		return [][2]int64{{fEpochDay, v.epochDay()}, {fNanoOfDay, v.nod}, {fOffsetSeconds, int64(v.off)}}
	case kOTime:
		return [][2]int64{{fNanoOfDay, v.nod}, {fOffsetSeconds, int64(v.off)}}
	case kInst:
		return [][2]int64{{fInstantSeconds, v.sec}, {fNanoOfSecond, int64(v.nano)}}
	case kYear:
		return [][2]int64{{fYear, v.y}}
	case kYM:
		return [][2]int64{{fProlepticMonth, v.y*12 + int64(v.mo) - 1}}
	case kMD:
		return [][2]int64{{fMonthOfYear, int64(v.mo)}, {fDayOfMonth, int64(v.d)}}
	}
	return nil
}

// adjust sets fields of a Temporal in turn; a MonthDay's day is
// clamped to the month.
func (t *Thread) adjust(target *Object, pairs [][2]int64, clampDay bool) (Value, *Object) {
	if target == nil {
		return void, t.npe("temporal")
	}
	cur := target
	for i, p := range pairs {
		n := p[1]
		if clampDay && i == 1 {
			var max int64
			if v := tvOf(cur); v != nil {
				r, err := v.fieldRange(fDayOfMonth)
				if err != nil {
					return void, t.jthrow(err)
				}
				max = r.maxL
			} else {
				fo, exc := t.tfieldObj(fDayOfMonth)
				if exc != nil {
					return void, exc
				}
				ro, exc := t.vcall(cur, "range", "("+jtField+")"+jtRange, Ref(fo))
				if exc != nil {
					return void, exc
				}
				max = ro.R.native.(*vrange).maxL
			}
			n = min(n, max)
		}
		var exc *Object
		if cur, exc = t.withObj(cur, int(p[0]), n); exc != nil {
			return void, exc
		}
	}
	return Ref(cur), nil
}

// withAdjuster is temporal.with(adjuster).
func (t *Thread) withAdjuster(self, adj *Object) (Value, *Object) {
	if adj == nil {
		return void, t.npe("adjuster")
	}
	if v := tvOf(adj); v != nil && v.k != kZDT {
		return t.adjust(self, adjustPairs(v), v.k == kMD)
	}
	if z := jzoneOf(adj); z != nil && z.isOffset {
		return t.adjust(self, [][2]int64{{fOffsetSeconds, int64(z.off)}}, false)
	}
	if o := enumOrd(adj, dowClass); o >= 0 {
		return t.adjust(self, [][2]int64{{fDayOfWeek, int64(o + 1)}}, false)
	}
	if o := enumOrd(adj, moyClass); o >= 0 {
		return t.adjust(self, [][2]int64{{fMonthOfYear, int64(o + 1)}}, false)
	}
	return t.vcall(adj, "adjustInto", "("+jtTemp+")"+jtTemp, Ref(self))
}

// plusAmount is temporal.plus(amount), or minus if neg.
func (t *Thread) plusAmount(self, amt *Object, neg bool) (Value, *Object) {
	if amt == nil {
		return void, t.npe("amountToAdd")
	}
	sign := int64(1)
	if neg {
		sign = -1
	}
	switch p := amt.native.(type) {
	case *jdur:
		cur := self
		var exc *Object
		if p.sec != 0 {
			s := p.sec
			if neg {
				var err error
				if s, err = subX(0, s); err != nil {
					return void, t.jthrow(err)
				}
			}
			if cur, exc = t.plusObj(cur, s, uSeconds); exc != nil {
				return void, exc
			}
		}
		if p.nano != 0 {
			if cur, exc = t.plusObj(cur, sign*int64(p.nano), uNanos); exc != nil {
				return void, exc
			}
		}
		return Ref(cur), nil
	case *jper:
		cur := self
		var exc *Object
		if v := tvOf(self); v != nil && v.k == kDate {
			if cur, exc = t.plusObj(cur, sign*p.totalMonths(), uMonths); exc != nil {
				return void, exc
			}
		} else if p.m == 0 {
			if p.y != 0 {
				if cur, exc = t.plusObj(cur, sign*int64(p.y), uYears); exc != nil {
					return void, exc
				}
			}
		} else if p.totalMonths() != 0 {
			if cur, exc = t.plusObj(cur, sign*p.totalMonths(), uMonths); exc != nil {
				return void, exc
			}
		}
		if p.d != 0 {
			if cur, exc = t.plusObj(cur, sign*int64(p.d), uDays); exc != nil {
				return void, exc
			}
		}
		return Ref(cur), nil
	}
	name := "addTo"
	if neg {
		name = "subtractFrom"
	}
	return t.vcall(amt, name, "("+jtTemp+")"+jtTemp, Ref(self))
}

// systemNow is the system clock's instant.
func systemNow() (int64, int32) {
	n := time.Now()
	return n.Unix(), int32(n.Nanosecond())
}

// defaultJZone is ZoneId.systemDefault: the default TimeZone's.
func (t *Thread) defaultJZone() *jzone {
	return tzToZone(t.defaultZoneInfo())
}

// tzToZone is TimeZone.toZoneId.
func tzToZone(z *zone) *jzone {
	id := z.id
	if a, ok := shortIDs[id]; ok {
		id = a
	}
	if jz, err := zoneOfID(id); err == nil {
		return jz
	}
	if z.loc != nil {
		return &jzone{id: z.id, loc: z.loc}
	}
	return &jzone{id: "UTC"}
}

// shortIDs is ZoneId.SHORT_IDS.
var shortIDs = func() map[string]string {
	m := map[string]string{"EST": "-05:00", "MST": "-07:00", "HST": "-10:00"}
	for k, v := range zoneAliases {
		m[k] = v
	}
	return m
}()

// nowOf is X.now(clock or zone): from an instant and a zone.
func (t *Thread) nowOf(k byte, sec int64, nano int32, z *jzone) (Value, *Object) {
	if k == kInst {
		return Ref(t.newTV(tval{k: kInst, sec: sec, nano: nano})), nil
	}
	v, err := zdtOfInstant(sec, nano, z)
	if err != nil {
		return void, t.jthrow(err)
	}
	r, _ := v.convert(k)
	return Ref(t.newTV(r)), nil
}

// clockNow returns a Clock's instant and zone.
func (t *Thread) clockNow(c *Object) (int64, int32, *jzone, *Object) {
	if c == nil {
		return 0, 0, nil, t.npe("clock")
	}
	i, exc := t.vcall(c, "instant", "()"+jtInst)
	if exc != nil {
		return 0, 0, nil, exc
	}
	z, exc := t.vcall(c, "getZone", "()"+jtZone)
	if exc != nil {
		return 0, 0, nil, exc
	}
	v := tvOf(i.R)
	if v == nil || jzoneOf(z.R) == nil {
		return 0, 0, nil, t.npe("")
	}
	return v.sec, v.nano, jzoneOf(z.R), nil
}

func tRetKind(desc string) byte {
	r := desc[strings.LastIndexByte(desc, ')')+1:]
	if len(r) > 2 && r[0] == 'L' {
		return classKind[r[1:len(r)-1]]
	}
	return 0
}

var getterFields = map[string]int{"getYear": fYear, "getMonthValue": fMonthOfYear, "getDayOfMonth": fDayOfMonth,
	"getDayOfYear": fDayOfYear, "getHour": fHourOfDay, "getMinute": fMinuteOfHour, "getSecond": fSecondOfMinute,
	"getNano": fNanoOfSecond, "getEpochSecond": fInstantSeconds, "toEpochDay": fEpochDay, "toNanoOfDay": fNanoOfDay,
	"toSecondOfDay": fSecondOfDay, "getValue": fYear}

var withFields = map[string]int{"withYear": fYear, "withMonth": fMonthOfYear, "withDayOfMonth": fDayOfMonth,
	"withDayOfYear": fDayOfYear, "withHour": fHourOfDay, "withMinute": fMinuteOfHour, "withSecond": fSecondOfMinute,
	"withNano": fNanoOfSecond}

var plusUnits = map[string]int{"Years": uYears, "Months": uMonths, "Weeks": uWeeks, "Days": uDays, "Hours": uHours,
	"Minutes": uMinutes, "Seconds": uSeconds, "Nanos": uNanos, "Millis": uMillis}

// plusOrMinus adds n units, or subtracts them as minus does.
func (v *tval) plusOrMinus(n int64, u int, minus bool) (tval, error) {
	if !minus {
		return v.plusUnit(n, u)
	}
	if n == -1<<63 {
		r, err := v.plusUnit(1<<63-1, u)
		if err != nil {
			return tval{}, err
		}
		return r.plusUnit(1, u)
	}
	return v.plusUnit(-n, u)
}

func init() {
	patterns = append(patterns, timeValueNative)
}

// timeValueNative finds the natives of the date-time value classes and
// of the chrono interfaces' defaults over them.
func timeValueNative(m *Method) Native {
	cls := m.Class.Name
	k, isValue := classKind[cls]
	switch cls {
	case "java/time/chrono/ChronoLocalDate", "java/time/chrono/ChronoLocalDateTime", "java/time/chrono/ChronoZonedDateTime":
	default:
		if !isValue {
			return nil
		}
	}
	if m.Name == "<init>" {
		return func(t *Thread, a []Value) (Value, *Object) { return void, nil }
	}
	ps := paramTypes(m.Desc)
	if m.Static() {
		return timeStatic(k, cls, m.Name, m.Desc, ps)
	}
	return timeInstance(m.Name, m.Desc, ps)
}

func timeInstance(name, desc string, ps []string) Native {
	type nat = Native
	ret := desc[strings.LastIndexByte(desc, ')')+1:]
	self := func(a []Value) *tval { return a[0].R.native.(*tval) }
	if f, ok := getterFields[name]; ok && len(ps) == 0 && (ret == "I" || ret == "J") {
		return func(t *Thread, a []Value) (Value, *Object) {
			n, err := self(a).getField(f)
			if err != nil {
				return void, t.jthrow(err)
			}
			if ret == "I" {
				return Int(int32(n)), nil
			}
			return Long(n), nil
		}
	}
	if f, ok := withFields[name]; ok && len(ps) == 1 {
		return func(t *Thread, a []Value) (Value, *Object) {
			n := int64(a[1].I())
			return t.tvRet(self(a).withField(f, n))
		}
	}
	for _, pre := range []string{"plus", "minus"} {
		if rest, ok := strings.CutPrefix(name, pre); ok && len(ps) == 1 && ps[0] == "J" {
			if u, ok := plusUnits[rest]; ok {
				minus := pre == "minus"
				return func(t *Thread, a []Value) (Value, *Object) {
					return t.tvRet(self(a).plusOrMinus(a[1].J(), u, minus))
				}
			}
		}
	}
	// conv converts the receiver to the kind the method returns.
	conv := func(t *Thread, a []Value) (Value, *Object) {
		r, ok := self(a).convert(tRetKind(desc))
		if !ok {
			return void, t.throwNew("java/lang/UnsupportedOperationException", name)
		}
		return Ref(t.newTV(r)), nil
	}
	switch name {
	case "getMonth":
		return func(t *Thread, a []Value) (Value, *Object) { return t.enumRet(moyClass, self(a).mo-1) }
	case "getDayOfWeek":
		return func(t *Thread, a []Value) (Value, *Object) { return t.enumRet(dowClass, int(self(a).dow()-1)) }
	case "getOffset":
		return func(t *Thread, a []Value) (Value, *Object) { return Ref(t.zoneObj(offsetZone(self(a).off))), nil }
	case "getZone":
		return func(t *Thread, a []Value) (Value, *Object) { return Ref(t.zoneObj(self(a).zone)), nil }
	case "get", "getLong":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			if a[1].R == nil {
				return void, t.npe("field")
			}
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				r, exc := t.vcall(a[1].R, "getFrom", "("+jtAcc+")J", a[0])
				if exc != nil || name == "getLong" {
					return r, exc
				}
				return Int(int32(r.J())), nil
			}
			if name == "get" {
				n, err := v.getInt(f)
				if err != nil {
					return void, t.jthrow(err)
				}
				return Int(n), nil
			}
			n, err := v.getField(f)
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(n), nil
		}
	case "isSupported":
		unit := ps[0] == jtUnit
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			if unit {
				if u := enumOrd(a[1].R, cuClass); u >= 0 {
					return Bool(self(a).supportsUnit(u)), nil
				}
				return t.vcall(a[1].R, "isSupportedBy", "("+jtTemp+")Z", a[0])
			}
			if f := enumOrd(a[1].R, cfClass); f >= 0 {
				return Bool(self(a).supportsField(f)), nil
			}
			return t.vcall(a[1].R, "isSupportedBy", "("+jtAcc+")Z", a[0])
		}
	case "range":
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("field")
			}
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				return t.vcall(a[1].R, "rangeRefinedBy", "("+jtAcc+")"+jtRange, a[0])
			}
			r, err := self(a).fieldRange(f)
			if err != nil {
				return void, t.jthrow(err)
			}
			return Ref(t.rangeObj(r)), nil
		}
	case "query":
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("query")
			}
			return t.vcall(a[1].R, "queryFrom", "("+jtAcc+")Ljava/lang/Object;", a[0])
		}
	case "adjustInto":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			return t.adjust(a[1].R, adjustPairs(v), v.k == kMD)
		}
	case "with":
		if len(ps) == 2 {
			return func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("field")
				}
				f := enumOrd(a[1].R, cfClass)
				if f < 0 {
					return t.vcall(a[1].R, "adjustInto", "("+jtTemp+"J)"+jtTemp, a[0], a[2])
				}
				return t.tvRet(self(a).withField(f, a[2].J()))
			}
		}
		return func(t *Thread, a []Value) (Value, *Object) { return t.withAdjuster(a[0].R, a[1].R) }
	case "plus", "minus":
		minus := name == "minus"
		if len(ps) == 2 {
			return func(t *Thread, a []Value) (Value, *Object) {
				if a[2].R == nil {
					return void, t.npe("unit")
				}
				u := enumOrd(a[2].R, cuClass)
				if u < 0 {
					n := a[1].J()
					if minus {
						n = -n
					}
					return t.vcall(a[2].R, "addTo", "("+jtTemp+"J)"+jtTemp, a[0], Long(n))
				}
				return t.tvRet(self(a).plusOrMinus(a[1].J(), u, minus))
			}
		}
		return func(t *Thread, a []Value) (Value, *Object) { return t.plusAmount(a[0].R, a[1].R, minus) }
	case "until":
		if len(ps) == 2 {
			return func(t *Thread, a []Value) (Value, *Object) {
				if a[2].R == nil {
					return void, t.npe("unit")
				}
				u := enumOrd(a[2].R, cuClass)
				if u < 0 {
					v := self(a)
					e, exc := t.accessorTval(a[1].R, v.k)
					if exc != nil {
						return void, exc
					}
					return t.vcall(a[2].R, "between", "("+jtTemp+jtTemp+")J", a[0], Ref(t.newTV(e)))
				}
				n, exc := t.untilObj(a[0].R, a[1].R, u)
				return Long(n), exc
			}
		}
		return func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.accessorTval(a[1].R, kDate)
			if exc != nil {
				return void, exc
			}
			return t.perRet(self(a).periodUntil(&e))
		}
	case "truncatedTo":
		return func(t *Thread, a []Value) (Value, *Object) {
			u := enumOrd(a[1].R, cuClass)
			if u < 0 {
				if a[1].R == nil {
					return void, t.npe("unit")
				}
				return void, t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unit is too large to be used for truncation")
			}
			return t.tvRet(self(a).truncatedTo(u))
		}
	case "format":
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("formatter")
			}
			return t.vcall(a[1].R, "format", "("+jtAcc+")Ljava/lang/String;", a[0])
		}
	case "compareTo":
		return func(t *Thread, a []Value) (Value, *Object) {
			o := tvOf(a[1].R)
			if o == nil {
				if a[1].R == nil {
					return void, t.npe("")
				}
				return void, t.throwNew("java/lang/ClassCastException", "")
			}
			v := self(a)
			if o.k != v.k {
				// ChronoLocalDate's and the others' compareTo, across kinds.
				return Int(int32(v.timeline(o))), nil
			}
			return Int(int32(v.compare(o))), nil
		}
	case "isAfter", "isBefore", "isEqual":
		return func(t *Thread, a []Value) (Value, *Object) {
			o := tvOf(a[1].R)
			if o == nil {
				return void, t.npe("other")
			}
			c := self(a).timeline(o)
			return Bool(name == "isAfter" && c > 0 || name == "isBefore" && c < 0 || name == "isEqual" && c == 0), nil
		}
	case "equals":
		return func(t *Thread, a []Value) (Value, *Object) {
			o := tvOf(a[1].R)
			return Bool(o != nil && self(a).equal(o)), nil
		}
	case "hashCode":
		return func(t *Thread, a []Value) (Value, *Object) { return Int(self(a).hash()), nil }
	case "toString":
		return func(t *Thread, a []Value) (Value, *Object) { return t.str(self(a).String()), nil }
	case "isLeapYear", "isLeap":
		return func(t *Thread, a []Value) (Value, *Object) { return Bool(isLeap(self(a).y)), nil }
	case "lengthOfMonth":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			return Int(int32(monthLen(v.mo, isLeap(v.y)))), nil
		}
	case "lengthOfYear", "length":
		return func(t *Thread, a []Value) (Value, *Object) {
			if isLeap(self(a).y) {
				return Int(366), nil
			}
			return Int(365), nil
		}
	case "toEpochSecond":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			for i, p := range ps {
				o := a[i+1].R
				if o == nil {
					return void, t.npe("")
				}
				switch p {
				case jtOff:
					v.off = jzoneOf(o).off
				case "Ljava/time/LocalDate;":
					v.setDate(*tvOf(o))
				case "Ljava/time/LocalTime;":
					v.nod = tvOf(o).nod
				}
			}
			if v.mo == 0 {
				v.y, v.mo, v.d = 1970, 1, 1
			}
			v.k = kODT
			return Long(v.epochSecond()), nil
		}
	case "toInstant":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			if len(ps) == 1 {
				if a[1].R == nil {
					return void, t.npe("offset")
				}
				v.off, v.k = jzoneOf(a[1].R).off, kODT
			}
			return Ref(t.newTV(tval{k: kInst, sec: v.epochSecond(), nano: v.nanoOfSecond()})), nil
		}
	case "toEpochMilli":
		return func(t *Thread, a []Value) (Value, *Object) {
			n, err := instMillis(self(a))
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(n), nil
		}
	case "toLocalDate", "toLocalTime", "toLocalDateTime", "toOffsetDateTime", "toOffsetTime", "toZonedDateTime":
		return conv
	case "atStartOfDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			v.k, v.nod = kDT, 0
			if len(ps) == 1 {
				z := jzoneOf(a[1].R)
				if z == nil {
					return void, t.npe("zone")
				}
				return Ref(t.newTV(zdtOfLocal(v, z, nil))), nil
			}
			return Ref(t.newTV(v)), nil
		}
	case "atTime":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			switch ps[0] {
			case "Ljava/time/LocalTime;":
				o := tvOf(a[1].R)
				if o == nil {
					return void, t.npe("time")
				}
				v.k, v.nod = kDT, o.nod
			case "Ljava/time/OffsetTime;":
				o := tvOf(a[1].R)
				if o == nil {
					return void, t.npe("time")
				}
				v.k, v.nod, v.off = kODT, o.nod, o.off
			default:
				var hms [4]int64
				for i := range ps {
					hms[i] = int64(a[i+1].I())
				}
				nod, err := newTime(hms[0], hms[1], hms[2], hms[3])
				if err != nil {
					return void, t.jthrow(err)
				}
				v.k, v.nod = kDT, nod
			}
			return Ref(t.newTV(v)), nil
		}
	case "atDate":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			o := tvOf(a[1].R)
			if o == nil {
				return void, t.npe("date")
			}
			v.setDate(*o)
			if v.k == kTime {
				v.k = kDT
			} else {
				v.k = kODT
			}
			return Ref(t.newTV(v)), nil
		}
	case "atOffset":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			z := jzoneOf(a[1].R)
			if z == nil {
				return void, t.npe("offset")
			}
			switch v.k {
			case kInst:
				return t.tvRet(odtOfInstant(v.sec, v.nano, z.off))
			case kTime:
				v.k = kOTime
			default:
				v.k = kODT
			}
			v.off = z.off
			return Ref(t.newTV(v)), nil
		}
	case "atZone", "atZoneSameInstant", "atZoneSimilarLocal", "withZoneSameInstant", "withZoneSameLocal":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			z := jzoneOf(a[1].R)
			if z == nil {
				return void, t.npe("zone")
			}
			if v.k == kInst || name == "atZoneSameInstant" || name == "withZoneSameInstant" {
				return t.tvRet(zdtOfInstant(v.epochSecond(), v.nanoOfSecond(), z))
			}
			var pref *int32
			if v.k != kDT {
				pref = &v.off
			}
			return Ref(t.newTV(zdtOfLocal(v, z, pref))), nil
		}
	case "withEarlierOffsetAtOverlap", "withLaterOffsetAtOverlap":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			valid, _, _ := v.zone.localOffsets(v.epochDay()*spd + v.nod/nps)
			if len(valid) == 2 {
				if name == "withEarlierOffsetAtOverlap" {
					v.off = valid[0]
				} else {
					v.off = valid[1]
				}
			}
			return Ref(t.newTV(v)), nil
		}
	case "withFixedOffsetZone":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			v.zone = offsetZone(v.off)
			return Ref(t.newTV(v)), nil
		}
	case "withOffsetSameInstant", "withOffsetSameLocal":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := *self(a)
			z := jzoneOf(a[1].R)
			if z == nil {
				return void, t.npe("offset")
			}
			if name == "withOffsetSameInstant" {
				if v.k == kODT {
					return t.tvRet(odtOfInstant(v.epochSecond(), v.nanoOfSecond(), z.off))
				}
				v.nod = floorMod(v.nod+int64(z.off-v.off)*nps, npd)
			}
			v.off = z.off
			return Ref(t.newTV(v)), nil
		}
	case "atYear":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			y := int64(a[1].I())
			d := int64(v.d)
			if v.mo == 2 && d == 29 && !isLeap(y) {
				d = 28
			}
			return t.tvRet(newDate(y, int64(v.mo), d))
		}
	case "atMonth":
		return func(t *Thread, a []Value) (Value, *Object) {
			m := int64(a[1].I())
			if ps[0] != "I" {
				if a[1].R == nil {
					return void, t.npe("month")
				}
				m = int64(enumOf(a[1].R).ordinal) + 1
			}
			if err := checkField(fMonthOfYear, m); err != nil {
				return void, t.jthrow(err)
			}
			return Ref(t.newTV(tval{k: kYM, y: self(a).y, mo: int(m)})), nil
		}
	case "atDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			if v.k == kYear {
				return t.tvRet(dateOfYearDay(v.y, int64(a[1].I())))
			}
			return t.tvRet(newDate(v.y, int64(v.mo), int64(a[1].I())))
		}
	case "atEndOfMonth":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			return Ref(t.newTV(tval{k: kDate, y: v.y, mo: v.mo, d: monthLen(v.mo, isLeap(v.y))})), nil
		}
	case "atMonthDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			md := tvOf(a[1].R)
			if md == nil {
				return void, t.npe("monthDay")
			}
			y := self(a).y
			d := md.d
			if md.mo == 2 && d == 29 && !isLeap(y) {
				d = 28
			}
			return Ref(t.newTV(tval{k: kDate, y: y, mo: md.mo, d: d})), nil
		}
	case "isValidDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			v, d := self(a), a[1].I()
			return Bool(d >= 1 && int(d) <= monthLen(v.mo, isLeap(v.y))), nil
		}
	case "isValidYear":
		return func(t *Thread, a []Value) (Value, *Object) {
			v := self(a)
			return Bool(!(v.mo == 2 && v.d == 29 && !isLeap(int64(a[1].I())))), nil
		}
	case "isValidMonthDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			md := tvOf(a[1].R)
			return Bool(md != nil && !(md.mo == 2 && md.d == 29 && !isLeap(self(a).y))), nil
		}
	case "datesUntil":
		return func(t *Thread, a []Value) (Value, *Object) {
			start := *self(a)
			end := tvOf(a[1].R)
			if end == nil {
				return void, t.npe("endExclusive")
			}
			var step jper
			if len(ps) == 2 {
				p, _ := a[2].R.native.(*jper)
				if p == nil {
					return void, t.npe("step")
				}
				step = *p
				if step == (jper{}) {
					return void, t.throwNew("java/lang/IllegalArgumentException", "step is zero")
				}
			} else {
				step = jper{d: 1}
			}
			se, ee := start.epochDay(), end.epochDay()
			months, days := step.totalMonths(), int64(step.d)
			sign := int64(1)
			if months < 0 || (months == 0 && days < 0) {
				sign = -1
			}
			if (ee-se)*sign < 0 {
				op := " < "
				if sign < 0 {
					op = " > "
				}
				return void, t.throwNew("java/lang/IllegalArgumentException", end.String()+op+start.String())
			}
			var xs []Value
			for i := int64(0); ; i++ {
				d, err := start.plusDate(months*i, uMonths)
				if err == nil {
					d, err = d.plusDate(days*i, uDays)
				}
				if err != nil || (d.epochDay()-ee)*sign >= 0 {
					break
				}
				xs = append(xs, Ref(t.newTV(d)))
			}
			return t.sliceSource('L', xs), nil
		}
	}
	return nil
}

func timeStatic(k byte, cls, name, desc string, ps []string) Native {
	switch name {
	case "now":
		return func(t *Thread, a []Value) (Value, *Object) {
			if len(ps) == 0 {
				s, n := systemNow()
				return t.nowOf(k, s, n, t.defaultJZone())
			}
			if ps[0] == jtZone {
				z := jzoneOf(a[0].R)
				if z == nil {
					return void, t.npe("zone")
				}
				s, n := systemNow()
				return t.nowOf(k, s, n, z)
			}
			s, n, z, exc := t.clockNow(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.nowOf(k, s, n, z)
		}
	case "of":
		return func(t *Thread, a []Value) (Value, *Object) { return t.timeOf(k, ps, a) }
	case "ofEpochDay":
		return func(t *Thread, a []Value) (Value, *Object) { return t.tvRet(dateOfEpochDay(a[0].J())) }
	case "ofYearDay":
		return func(t *Thread, a []Value) (Value, *Object) {
			return t.tvRet(dateOfYearDay(int64(a[0].I()), int64(a[1].I())))
		}
	case "ofInstant":
		return func(t *Thread, a []Value) (Value, *Object) {
			i, z := tvOf(a[0].R), jzoneOf(a[1].R)
			if i == nil || z == nil {
				return void, t.npe("")
			}
			v, err := zdtOfInstant(i.sec, i.nano, z)
			if err != nil {
				return void, t.jthrow(err)
			}
			r, _ := v.convert(k)
			return Ref(t.newTV(r)), nil
		}
	case "ofEpochSecond":
		if k == kInst {
			return func(t *Thread, a []Value) (Value, *Object) {
				adj := int64(0)
				if len(ps) == 2 {
					adj = a[1].J()
				}
				return t.tvRet(instOf(a[0].J(), adj))
			}
		}
		return func(t *Thread, a []Value) (Value, *Object) {
			z := jzoneOf(a[2].R)
			if z == nil {
				return void, t.npe("offset")
			}
			if err := checkField(fNanoOfSecond, int64(a[1].I())); err != nil {
				return void, t.jthrow(err)
			}
			v, err := odtOfInstant(a[0].J(), a[1].I(), z.off)
			v.k, v.off = kDT, 0
			return t.tvRet(v, err)
		}
	case "ofEpochMilli":
		return func(t *Thread, a []Value) (Value, *Object) {
			ms := a[0].J()
			return t.tvRet(instOf(floorDiv(ms, 1000), floorMod(ms, 1000)*1_000_000))
		}
	case "ofNanoOfDay", "ofSecondOfDay":
		f, mul := fNanoOfDay, int64(1)
		if name == "ofSecondOfDay" {
			f, mul = fSecondOfDay, nps
		}
		return func(t *Thread, a []Value) (Value, *Object) {
			n := a[0].J()
			if err := checkField(f, n); err != nil {
				return void, t.jthrow(err)
			}
			return Ref(t.newTV(tval{k: kTime, nod: n * mul})), nil
		}
	case "ofLocal", "ofStrict":
		return func(t *Thread, a []Value) (Value, *Object) {
			l := tvOf(a[0].R)
			var z, off *jzone
			if name == "ofLocal" {
				z, off = jzoneOf(a[1].R), jzoneOf(a[2].R)
			} else {
				off, z = jzoneOf(a[1].R), jzoneOf(a[2].R)
				if off == nil {
					return void, t.npe("offset")
				}
			}
			if l == nil || z == nil {
				return void, t.npe("")
			}
			if name == "ofStrict" {
				valid, _, _ := z.localOffsets(l.epochDay()*spd + l.nod/nps)
				ok := false
				for _, o := range valid {
					ok = ok || o == off.off
				}
				if !ok {
					if len(valid) == 0 {
						return void, t.throwNew("java/time/DateTimeException", "LocalDateTime '"+l.String()+"' does not exist in zone '"+z.id+"' due to a gap in the local time-line, typically caused by daylight savings")
					}
					return void, t.throwNew("java/time/DateTimeException", "ZoneOffset '"+off.id+"' is not valid for LocalDateTime '"+l.String()+"' in zone '"+z.id+"'")
				}
				v := *l
				v.k, v.off, v.zone = kZDT, off.off, z
				return Ref(t.newTV(v)), nil
			}
			var pref *int32
			if off != nil {
				pref = &off.off
			}
			return Ref(t.newTV(zdtOfLocal(*l, z, pref))), nil
		}
	case "from":
		target := k
		switch cls {
		case "java/time/chrono/ChronoLocalDate":
			target = kDate
		case "java/time/chrono/ChronoLocalDateTime":
			target = kDT
		case "java/time/chrono/ChronoZonedDateTime":
			target = kZDT
		}
		return func(t *Thread, a []Value) (Value, *Object) {
			if target == kZDT || target == kODT {
				return t.zonedFrom(a[0].R, target)
			}
			v, exc := t.accessorTval(a[0].R, target)
			if exc != nil {
				return void, exc
			}
			return Ref(t.newTV(v)), nil
		}
	case "parse":
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("text")
			}
			var f *Object
			if len(ps) == 2 {
				if f = a[1].R; f == nil {
					return void, t.npe("formatter")
				}
			} else {
				var exc *Object
				if f, exc = t.isoFormatter(k); exc != nil {
					return void, exc
				}
			}
			p, exc := t.vcall(f, "parse", "(Ljava/lang/CharSequence;)"+jtAcc, a[0])
			if exc != nil {
				return void, exc
			}
			if k == kZDT || k == kODT {
				return t.zonedFromParse(p.R, k, a[0].R)
			}
			v, exc := t.accessorTval(p.R, k)
			if exc != nil {
				return void, t.parseFail(a[0].R, k, exc)
			}
			return Ref(t.newTV(v)), nil
		}
	case "isLeap":
		return func(t *Thread, a []Value) (Value, *Object) { return Bool(isLeap(a[0].J())), nil }
	case "timeLineOrder":
		return func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/util/Comparators$GoComparator", cmpFunc(func(t *Thread, x, y *Object) (int32, *Object) {
				vx, vy := tvOf(x), tvOf(y)
				if vx == nil || vy == nil {
					return 0, t.npe("")
				}
				return int32(vx.timeline(vy)), nil
			}))), nil
		}
	}
	return nil
}

// zonedFrom is ZonedDateTime.from and OffsetDateTime.from.
func (t *Thread) zonedFrom(o *Object, k byte) (Value, *Object) {
	if o == nil {
		return void, t.npe("temporal")
	}
	if v := tvOf(o); v != nil {
		if r, ok := v.convert(k); ok {
			return Ref(t.newTV(r)), nil
		}
		return void, t.unableErr(classSimple(kindClass[k]), o)
	}
	z, exc := t.accessorZone(o, k == kODT)
	if exc != nil {
		return void, t.unableErr(classSimple(kindClass[k]), o)
	}
	if ok, exc := t.accSupports(o, fInstantSeconds); exc != nil {
		return void, exc
	} else if ok {
		s, exc := t.accGetLong(o, fInstantSeconds)
		if exc != nil {
			return void, exc
		}
		n, exc := t.accGetLong(o, fNanoOfSecond)
		if exc != nil {
			return void, exc
		}
		if k == kODT {
			return t.tvRet(odtOfInstant(s, int32(n), z.off))
		}
		return t.tvRet(zdtOfInstant(s, int32(n), z))
	}
	l, exc := t.accessorTval(o, kDT)
	if exc != nil {
		return void, t.unableErr(classSimple(kindClass[k]), o)
	}
	if k == kODT {
		l.k, l.off = kODT, z.off
		return Ref(t.newTV(l)), nil
	}
	return Ref(t.newTV(zdtOfLocal(l, z, nil))), nil
}

func (t *Thread) zonedFromParse(p *Object, k byte, text *Object) (Value, *Object) {
	v, exc := t.zonedFrom(p, k)
	if exc != nil {
		return void, t.parseFail(text, k, exc)
	}
	return v, nil
}

// parseFail wraps the exception from() threw for a parsed text as
// parse does.
func (t *Thread) parseFail(text *Object, k byte, exc *Object) *Object {
	if exc.class.Name == "java/time/format/DateTimeParseException" {
		return exc
	}
	s, e := t.toStringObj(text)
	if e != nil {
		return e
	}
	msg := throwableOf(exc).message
	m := ""
	if msg != nil {
		m = GoString(msg)
	}
	return t.dtParseException("Text '"+GoString(s)+"' could not be parsed: "+m, text, 0, exc)
}

// parseException makes a DateTimeParseException.
func (t *Thread) dtParseException(msg string, text *Object, idx int, cause *Object) *Object {
	e := t.newThrowable("java/time/format/DateTimeParseException", t.vm.NewString(msg), nil)
	th := throwableOf(e)
	if cause != nil {
		th.cause, th.causeSet = cause, true
	}
	th.extra = &parseErr{text: text, index: int32(idx)}
	return e
}

type parseErr struct {
	text  *Object
	index int32
}

// timeOf is the value classes' of methods: their ints fill year,
// month, day, then hour, minute, second and nano, after the parts
// given as objects.
func (t *Thread) timeOf(k byte, ps []string, a []Value) (Value, *Object) {
	var ints []int64
	var date, tm *tval
	var zone *jzone
	for i, p := range ps {
		switch p {
		case "I":
			ints = append(ints, int64(a[i].I()))
		case "J":
			ints = append(ints, a[i].J())
		default:
			o := a[i].R
			if o == nil {
				return void, t.npe("")
			}
			switch p {
			case "Ljava/time/Month;":
				ints = append(ints, int64(enumOf(o).ordinal)+1)
			case "Ljava/time/LocalDate;":
				date = tvOf(o)
			case "Ljava/time/LocalTime;":
				tm = tvOf(o)
			case "Ljava/time/LocalDateTime;":
				date, tm = tvOf(o), tvOf(o)
			case jtOff, jtZone:
				zone = jzoneOf(o)
			}
		}
	}
	next := func() int64 {
		if len(ints) == 0 {
			return 0
		}
		n := ints[0]
		ints = ints[1:]
		return n
	}
	switch k {
	case kYear:
		y := next()
		if err := checkField(fYear, y); err != nil {
			return void, t.jthrow(err)
		}
		return Ref(t.newTV(tval{k: kYear, y: y})), nil
	case kYM:
		y, m := next(), next()
		if err := checkField(fYear, y); err != nil {
			return void, t.jthrow(err)
		}
		if err := checkField(fMonthOfYear, m); err != nil {
			return void, t.jthrow(err)
		}
		return Ref(t.newTV(tval{k: kYM, y: y, mo: int(m)})), nil
	case kMD:
		m, d := next(), next()
		if err := checkField(fMonthOfYear, m); err != nil {
			return void, t.jthrow(err)
		}
		if err := checkField(fDayOfMonth, d); err != nil {
			return void, t.jthrow(err)
		}
		if int(d) > monthLen(int(m), true) {
			return void, t.throwNew("java/time/DateTimeException", "Illegal value for DayOfMonth field, value "+strconv.FormatInt(d, 10)+" is not valid for month "+monthUpper[m-1])
		}
		return Ref(t.newTV(tval{k: kMD, mo: int(m), d: int(d)})), nil
	}
	v := tval{k: k}
	if hasDate(k) {
		if date == nil {
			d, err := newDate(next(), next(), next())
			if err != nil {
				return void, t.jthrow(err)
			}
			date = &d
		}
		v.setDate(*date)
	}
	if hasTime(k) {
		if tm == nil {
			nod, err := newTime(next(), next(), next(), next())
			if err != nil {
				return void, t.jthrow(err)
			}
			v.nod = nod
		} else {
			v.nod = tm.nod
		}
	}
	switch k {
	case kZDT:
		return Ref(t.newTV(zdtOfLocal(v, zone, nil))), nil
	case kODT, kOTime:
		v.off = zone.off
	}
	return Ref(t.newTV(v)), nil
}
