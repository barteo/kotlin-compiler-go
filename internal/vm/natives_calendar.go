package vm

import (
	"strconv"
	"strings"
	"time"
)

// This file has java.util's Calendar and GregorianCalendar. A calendar's
// state is a Go payload, not Calendar's protected fields; the fields
// resolve to a time as the JDK's GregorianCalendar resolves them.

// The Calendar field numbers.
const (
	calEra = iota
	calYear
	calMonth
	calWeekOfYear
	calWeekOfMonth
	calDate
	calDayOfYear
	calDayOfWeek
	calDayOfWeekInMonth
	calAmPm
	calHour
	calHourOfDay
	calMinute
	calSecond
	calMillisecond
	calZoneOffset
	calDstOffset
	calFields
)

var calFieldNames = [calFields]string{"ERA", "YEAR", "MONTH", "WEEK_OF_YEAR", "WEEK_OF_MONTH", "DAY_OF_MONTH",
	"DAY_OF_YEAR", "DAY_OF_WEEK", "DAY_OF_WEEK_IN_MONTH", "AM_PM", "HOUR", "HOUR_OF_DAY", "MINUTE", "SECOND",
	"MILLISECOND", "ZONE_OFFSET", "DST_OFFSET"}

const hourMs = 3_600_000

var (
	calMin      = [calFields]int32{0, 1, 0, 1, 0, 1, 1, 1, 1, 0, 0, 0, 0, 0, 0, -13 * hourMs, 0}
	calLeastMax = [calFields]int32{1, 292269054, 11, 52, 4, 28, 365, 7, 4, 1, 11, 23, 59, 59, 999, 14 * hourMs, 20 * 60_000}
	calMax      = [calFields]int32{1, 292278994, 11, 53, 6, 31, 366, 7, 6, 1, 11, 23, 59, 59, 999, 14 * hourMs, 2 * hourMs}
)

// Field stamps: unset, computed, or set by the program in this order.
const (
	stampUnset    = 0
	stampComputed = 1
	stampUser     = 2
)

// jcal is a Calendar's payload.
type jcal struct {
	ms          int64
	zone        zone
	lenient     bool
	firstDay    int32
	minDays     int32
	fields      [calFields]int32
	stamp       [calFields]int
	next        int
	timeValid   bool
	fieldsValid bool
}

func (c *jcal) clone() any { d := *c; return &d }

// weekRules are a locale's first day of the week and minimal days in the
// first week.
func weekRules(l locale) (int32, int32) {
	first, min := int32(2), int32(1)
	switch l.country {
	case "US", "CA", "JP", "BR", "IL", "KR", "MX", "PH", "TW", "ZA", "IN", "CN", "HK", "SA", "AR", "CO", "PE", "VE", "TH", "ID":
		first = 1
	case "AD", "AN", "AT", "AX", "BE", "BG", "CH", "CZ", "DE", "DK", "EE", "ES", "FI", "FJ", "FO", "FR", "GB", "GF", "GG",
		"GI", "GP", "GR", "HU", "IE", "IM", "IS", "IT", "JE", "LI", "LT", "LU", "MC", "MQ", "NL", "NO", "PL", "PT", "RE",
		"RU", "SE", "SJ", "SK", "SM", "VA":
		min = 4
	}
	return first, min
}

func newJcal(z zone, l locale, ms int64) *jcal {
	f, m := weekRules(l)
	c := &jcal{zone: z, lenient: true, firstDay: f, minDays: m, next: stampUser}
	c.setMillis(ms)
	return c
}

func (c *jcal) setMillis(ms int64) {
	c.ms = ms
	c.timeValid = true
	c.computeFields()
}

func isLeap(y int64) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

func monthLength(y, m int64) int64 { // m 1-12
	switch m {
	case 2:
		if isLeap(y) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// dowOf is the day of the week of an epoch day, Sunday 1.
func dowOf(day int64) int64 { return floorMod(day+4, 7) + 1 }

// onOrBefore is the last epoch day on or before day that is a dow.
func onOrBefore(day, dow int64) int64 { return day - floorMod(dowOf(day)-dow, 7) }

// weekNumber is the JDK's week number of day in the period starting at
// day1.
func (c *jcal) weekNumber(day1, day int64) int64 {
	first := onOrBefore(day1+6, int64(c.firstDay))
	if first-day1 >= int64(c.minDays) {
		first -= 7
	}
	return floorDiv(day-first, 7) + 1
}

// weekOfYear returns a day's week of the year and week year.
func (c *jcal) weekOfYear(y, day int64) (int64, int64) {
	jan1 := daysFromCivil(y, 1, 1)
	w := c.weekNumber(jan1, day)
	if w == 0 {
		return c.weekNumber(daysFromCivil(y-1, 1, 1), jan1-1), y - 1
	}
	if w >= 52 {
		next := daysFromCivil(y+1, 1, 1)
		first := onOrBefore(next+6, int64(c.firstDay))
		if first-next >= int64(c.minDays) && day >= first-7 {
			return 1, y + 1
		}
	}
	return w, y
}

// computeFields sets every field from the time.
func (c *jcal) computeFields() {
	l := localOf(&c.zone, c.ms)
	day := daysFromCivil(l.y, l.mon, l.d)
	f := &c.fields
	if l.y > 0 {
		f[calEra], f[calYear] = 1, int32(l.y)
	} else {
		f[calEra], f[calYear] = 0, int32(1-l.y)
	}
	f[calMonth] = int32(l.mon - 1)
	f[calDate] = int32(l.d)
	f[calDayOfWeek] = int32(l.dow)
	f[calDayOfYear] = int32(day - daysFromCivil(l.y, 1, 1) + 1)
	w, _ := c.weekOfYear(l.y, day)
	f[calWeekOfYear] = int32(w)
	f[calWeekOfMonth] = int32(c.weekNumber(daysFromCivil(l.y, l.mon, 1), day))
	f[calDayOfWeekInMonth] = int32((l.d-1)/7 + 1)
	f[calHourOfDay] = int32(l.h)
	f[calAmPm] = int32(l.h / 12)
	f[calHour] = int32(l.h % 12)
	f[calMinute] = int32(l.min)
	f[calSecond] = int32(l.s)
	f[calMillisecond] = int32(l.ms)
	raw, _, _ := c.zone.offsets()
	f[calZoneOffset] = int32(raw * 1000)
	f[calDstOffset] = int32(l.off) - int32(raw*1000)
	for i := range c.stamp {
		c.stamp[i] = stampComputed
	}
	c.fieldsValid = true
}

func (c *jcal) isSet(f int) bool { return c.stamp[f] != stampUnset }

// get returns a field, or its default when unset.
func (c *jcal) get(f int) int64 {
	if c.isSet(f) {
		return int64(c.fields[f])
	}
	switch f {
	case calEra, calWeekOfYear, calWeekOfMonth, calDate, calDayOfYear, calDayOfWeekInMonth:
		return 1
	case calYear:
		return 1970
	case calDayOfWeek:
		return int64(c.firstDay)
	}
	return 0
}

func maxStamp(c *jcal, fs ...int) int {
	m := 0
	for _, f := range fs {
		if c.stamp[f] == stampUnset {
			return stampUnset
		}
		m = max(m, c.stamp[f])
	}
	return m
}

// computeTime sets the time from the fields.
func (c *jcal) computeTime(t *Thread) *Object {
	if !c.lenient {
		for f := 0; f < calFields; f++ {
			if c.stamp[f] >= stampUser && (c.fields[f] < calMin[f] || c.fields[f] > calMax[f]) {
				return t.throwNew("java/lang/IllegalArgumentException", calFieldNames[f])
			}
		}
	}
	y := c.get(calYear)
	if c.isSet(calEra) && c.fields[calEra] == 0 {
		y = 1 - y
	}
	// The best date fields are the latest set.
	dom := maxStamp(c, calDate)
	wom := maxStamp(c, calWeekOfMonth, calDayOfWeek)
	dowim := maxStamp(c, calDayOfWeekInMonth, calDayOfWeek)
	woy := maxStamp(c, calWeekOfYear, calDayOfWeek)
	doy := maxStamp(c, calDayOfYear)
	if c.stamp[calDayOfWeek] != stampUnset && wom == 0 && dowim == 0 && woy == 0 {
		wom = c.stamp[calDayOfWeek]
	}
	if c.stamp[calWeekOfMonth] != stampUnset && wom == 0 {
		wom = c.stamp[calWeekOfMonth]
	}
	if c.stamp[calWeekOfYear] != stampUnset && woy == 0 {
		woy = c.stamp[calWeekOfYear]
	}
	if c.stamp[calDayOfWeekInMonth] != stampUnset && dowim == 0 {
		dowim = c.stamp[calDayOfWeekInMonth]
	}
	best := max(dom, wom, dowim, woy, doy)
	month := c.get(calMonth) + 1
	var day int64
	switch {
	case best == stampUnset || best == dom:
		day = daysFromCivil(y, month, c.get(calDate))
	case best == doy:
		day = daysFromCivil(y, 1, 1) + c.get(calDayOfYear) - 1
	case best == woy:
		jan1 := daysFromCivil(y, 1, 1)
		first := onOrBefore(jan1+6, int64(c.firstDay))
		if first-jan1 >= int64(c.minDays) {
			first -= 7
		}
		day = first + 7*(c.get(calWeekOfYear)-1) + floorMod(c.get(calDayOfWeek)-int64(c.firstDay), 7)
	case best == dowim && dowim > wom:
		n := c.get(calDayOfWeekInMonth)
		dow := c.get(calDayOfWeek)
		if n > 0 {
			d1 := daysFromCivil(y, month, 1)
			day = onOrBefore(d1+6, dow) + 7*(n-1)
		} else {
			last := daysFromCivil(y, month+1, 1) - 1
			day = onOrBefore(last, dow) + 7*(n+1)
		}
	default:
		d1 := daysFromCivil(y, month, 1)
		first := onOrBefore(d1+6, int64(c.firstDay))
		if first-d1 >= int64(c.minDays) {
			first -= 7
		}
		day = first + 7*(c.get(calWeekOfMonth)-1) + floorMod(c.get(calDayOfWeek)-int64(c.firstDay), 7)
	}
	var hour int64
	if hs := max(c.stamp[calHour], c.stamp[calAmPm]); hs > c.stamp[calHourOfDay] {
		hour = c.get(calHour) + 12*c.get(calAmPm)
	} else {
		hour = c.get(calHourOfDay)
	}
	local := day*86_400_000 + ((hour*60+c.get(calMinute))*60+c.get(calSecond))*1000 + c.get(calMillisecond)
	if c.isSet(calZoneOffset) || c.isSet(calDstOffset) {
		zo := int64(c.fields[calZoneOffset])
		do := int64(c.fields[calDstOffset])
		if !c.isSet(calZoneOffset) || !c.isSet(calDstOffset) {
			utc := utcOf(&c.zone, local)
			raw, _, _ := c.zone.offsets()
			if !c.isSet(calZoneOffset) {
				zo = int64(raw) * 1000
			}
			if !c.isSet(calDstOffset) {
				do = c.zone.offsetAt(utc) - int64(raw)*1000
			}
		}
		c.ms = local - zo - do
	} else {
		c.ms = utcOf(&c.zone, local)
	}
	if !c.lenient {
		orig := c.fields
		stamps := c.stamp
		c.computeFields()
		for f := 0; f < calFields; f++ {
			if stamps[f] >= stampUser && orig[f] != c.fields[f] {
				msg := calFieldNames[f] + ": " + itoa(orig[f]) + " -> " + itoa(c.fields[f])
				c.fields, c.stamp = orig, stamps
				c.fieldsValid = false
				return t.throwNew("java/lang/IllegalArgumentException", msg)
			}
		}
	}
	c.timeValid = true
	return nil
}

// complete brings the time and every field up to date.
func (c *jcal) complete(t *Thread) *Object {
	if !c.timeValid {
		if exc := c.computeTime(t); exc != nil {
			return exc
		}
	}
	if !c.fieldsValid {
		c.computeFields()
	}
	return nil
}

func (c *jcal) set(f int, v int32) {
	c.fields[f] = v
	c.stamp[f] = c.next
	c.next++
	c.timeValid, c.fieldsValid = false, false
}

func (c *jcal) clear() {
	c.fields = [calFields]int32{}
	c.stamp = [calFields]int{}
	c.timeValid, c.fieldsValid = false, false
}

// actualMax is getActualMaximum, with the fields complete.
func (c *jcal) actualMax(f int) int32 {
	y := int64(c.fields[calYear])
	if c.fields[calEra] == 0 {
		y = 1 - y
	}
	m := int64(c.fields[calMonth]) + 1
	switch f {
	case calDate:
		return int32(monthLength(y, m))
	case calDayOfYear:
		if isLeap(y) {
			return 366
		}
		return 365
	case calWeekOfYear:
		dec31 := daysFromCivil(y, 12, 31)
		for d := dec31; ; d-- {
			if w, wy := c.weekOfYear(y, d); wy == y {
				return int32(w)
			}
		}
	case calWeekOfMonth:
		return int32(c.weekNumber(daysFromCivil(y, m, 1), daysFromCivil(y, m, monthLength(y, m))))
	case calDayOfWeekInMonth:
		return int32((monthLength(y, m)-1)/7 + 1)
	}
	return calMax[f]
}

// add is GregorianCalendar.add, with the fields complete.
func (c *jcal) add(t *Thread, f int, n int64) *Object {
	if n == 0 {
		return nil
	}
	if f < 0 || f >= calZoneOffset {
		return t.throwNew("java/lang/IllegalArgumentException", "")
	}
	local := func() (int64, int64) { // epoch day, ms of day
		l := localOf(&c.zone, c.ms)
		return daysFromCivil(l.y, l.mon, l.d), ((l.h*60+l.min)*60+l.s)*1000 + l.ms
	}
	switch f {
	case calEra, calYear, calMonth:
		l := localOf(&c.zone, c.ms)
		y, m := l.y, l.mon
		switch f {
		case calEra:
			if c.fields[calEra] == 1 && n > 0 || c.fields[calEra] == 0 && n < 0 {
				return nil
			}
			y = 1 - y
		case calYear:
			if c.fields[calEra] == 0 {
				n = -n
			}
			y += n
		default:
			total := y*12 + (m - 1) + n
			y, m = floorDiv(total, 12), floorMod(total, 12)+1
		}
		d := min(l.d, monthLength(y, m))
		tod := ((l.h*60+l.min)*60+l.s)*1000 + l.ms
		c.setMillis(utcOf(&c.zone, daysFromCivil(y, m, d)*86_400_000+tod))
		return nil
	case calWeekOfYear, calWeekOfMonth, calDayOfWeekInMonth, calDate, calDayOfYear, calDayOfWeek:
		days := n
		if f == calWeekOfYear || f == calWeekOfMonth || f == calDayOfWeekInMonth {
			days *= 7
		}
		d, tod := local()
		c.setMillis(utcOf(&c.zone, (d+days)*86_400_000+tod))
		return nil
	}
	var unit int64
	switch f {
	case calAmPm:
		unit = 12 * hourMs
	case calHour, calHourOfDay:
		unit = hourMs
	case calMinute:
		unit = 60_000
	case calSecond:
		unit = 1000
	default:
		unit = 1
	}
	c.setMillis(c.ms + n*unit)
	return nil
}

// roll is GregorianCalendar.roll(field, amount), with the fields
// complete.
func (c *jcal) roll(t *Thread, f int, n int64) *Object {
	if f < 0 || f >= calZoneOffset {
		return t.throwNew("java/lang/IllegalArgumentException", "")
	}
	if n == 0 {
		return nil
	}
	wrap := func(v, lo, hi int64) int64 { return lo + floorMod(v-lo+n, hi-lo+1) }
	l := localOf(&c.zone, c.ms)
	day := daysFromCivil(l.y, l.mon, l.d)
	tod := ((l.h*60+l.min)*60+l.s)*1000 + l.ms
	switch f {
	case calEra, calYear:
		return c.add(t, f, n)
	case calMonth:
		m := wrap(l.mon-1, 0, 11) + 1
		d := min(l.d, monthLength(l.y, m))
		c.setMillis(utcOf(&c.zone, daysFromCivil(l.y, m, d)*86_400_000+tod))
		return nil
	case calDate, calDayOfYear, calWeekOfYear, calWeekOfMonth, calDayOfWeekInMonth, calDayOfWeek:
		var nd int64
		switch f {
		case calDate:
			nd = day - l.d + wrap(l.d, 1, monthLength(l.y, l.mon))
		case calDayOfYear:
			doy := int64(c.fields[calDayOfYear])
			nd = day - doy + wrap(doy, 1, int64(c.actualMax(calDayOfYear)))
		case calDayOfWeek:
			rel := floorMod(l.dow-int64(c.firstDay), 7)
			nd = day - rel + floorMod(rel+n, 7)
		default:
			v := int64(c.fields[f])
			lo := int64(1)
			if f == calWeekOfMonth {
				lo = int64(calMin[f])
				if v < 1 {
					lo = v
				}
			}
			nd = day + 7*(wrap(v, lo, int64(c.actualMax(f)))-v)
		}
		c.setMillis(utcOf(&c.zone, nd*86_400_000+tod))
		return nil
	case calAmPm:
		if n%2 != 0 {
			c.setMillis(c.ms + map[bool]int64{true: -12, false: 12}[l.h >= 12]*hourMs)
		}
		return nil
	}
	var v, lo, hi, unit int64
	switch f {
	case calHour:
		v, lo, hi, unit = l.h%12, 0, 11, hourMs
	case calHourOfDay:
		v, lo, hi, unit = l.h, 0, 23, hourMs
	case calMinute:
		v, lo, hi, unit = l.min, 0, 59, 60_000
	case calSecond:
		v, lo, hi, unit = l.s, 0, 59, 1000
	default:
		v, lo, hi, unit = l.ms, 0, 999, 1
	}
	c.setMillis(c.ms + (wrap(v, lo, hi)-v)*unit)
	return nil
}

// newCalendar makes a GregorianCalendar object.
func (t *Thread) newCalendar(z zone, l locale, ms int64) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/util/GregorianCalendar"))
	o.native = newJcal(z, l, ms)
	return o
}

// calOf returns a Calendar's payload, giving a calendar without one (a
// subclass that didn't run our constructors) a default.
func (t *Thread) calOf(o *Object) *jcal {
	if c, ok := o.native.(*jcal); ok {
		return c
	}
	c := newJcal(*t.defaultZoneInfo(), t.defaultLocale(), time.Now().UnixMilli())
	o.native = c
	return c
}

// English display names of fields' values, by style.
var (
	eraNames  = []string{"BC", "AD"}
	ampmNames = []string{"AM", "PM"}
)

// calDisplayNames returns a field's value names in a style (1 short, 2
// long, 4 narrow; standalone styles have bit 0x8000), or nil.
func calDisplayNames(f int, style int32) []string {
	base := style &^ 0x8000
	var ns []string
	switch f {
	case calEra:
		ns = eraNames
		if base == 2 {
			ns = []string{"Before Christ", "Anno Domini"}
		} else if base == 4 {
			ns = []string{"B", "A"}
		}
	case calMonth:
		ns = make([]string, 12)
		for i, m := range monthNames {
			switch base {
			case 1:
				ns[i] = m[:3]
			case 4:
				ns[i] = m[:1]
			default:
				ns[i] = m
			}
		}
	case calDayOfWeek:
		ns = make([]string, 8)
		for i, d := range weekdayNames {
			switch base {
			case 1:
				ns[i+1] = d[:3]
			case 4:
				ns[i+1] = d[:1]
			default:
				ns[i+1] = d
			}
		}
	case calAmPm:
		ns = ampmNames
		if base == 4 {
			ns = []string{"a", "p"}
		}
	}
	return ns
}

func init() {
	const cal = "java/util/Calendar"
	const gc = "java/util/GregorianCalendar"
	const calD = "Ljava/util/Calendar;"
	const tzD = "Ljava/util/TimeZone;"
	const locD = "Ljava/util/Locale;"
	const s = "Ljava/lang/String;"
	jc := func(t *Thread, a []Value) *jcal { return t.calOf(a[0].R) }
	field := func(t *Thread, v Value) (int, *Object) {
		f := v.I()
		if f < 0 || f >= calFields {
			return 0, t.aioobe(f, calFields)
		}
		return int(f), nil
	}
	init := func(withZone, withLoc bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			z := *t.defaultZoneInfo()
			l := t.defaultLocale()
			i := 1
			if withZone {
				zz, exc := t.zoneOf(a[i].R)
				if exc != nil {
					return void, exc
				}
				z = *zz
				i++
			}
			if withLoc {
				l = t.localeOf(a[i].R)
			}
			a[0].R.native = newJcal(z, l, time.Now().UnixMilli())
			return void, nil
		})
	}
	getInstance := func(withZone, withLoc bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			z := *t.defaultZoneInfo()
			l := t.defaultLocale()
			i := 0
			if withZone {
				zz, exc := t.zoneOf(a[i].R)
				if exc != nil {
					return Value{}, exc
				}
				z = *zz
				i++
			}
			if withLoc {
				l = t.localeOf(a[i].R)
			}
			return Ref(t.newCalendar(z, l, time.Now().UnixMilli())), nil
		})
	}
	ymd := func(n int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			c := newJcal(*t.defaultZoneInfo(), t.defaultLocale(), time.Now().UnixMilli())
			c.clear()
			fs := []int{calYear, calMonth, calDate, calHourOfDay, calMinute, calSecond}
			for i := 0; i < n; i++ {
				c.set(fs[i], a[i+1].I())
			}
			a[0].R.native = c
			return void, nil
		})
	}
	millis := func(t *Thread, o *Object) (int64, *Object) {
		c := t.calOf(o)
		if !c.timeValid {
			if exc := c.computeTime(t); exc != nil {
				return 0, exc
			}
		}
		return c.ms, nil
	}
	hash := func(t *Thread, a []Value) (int32, *Object) {
		c := jc(t, a)
		ms, exc := millis(t, a[0].R)
		if exc != nil {
			return 0, exc
		}
		raw, _, _ := c.zone.offsets()
		other := int32(0)
		if c.lenient {
			other = 1
		}
		other |= c.firstDay<<1 | c.minDays<<4 | (int32(raw*1000)^javaStringHash(c.zone.id))<<7
		return int32(ms) ^ int32(ms>>32) ^ other, nil
	}
	equals := func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == a[1].R {
			return Bool(true), nil
		}
		if a[1].R == nil || !a[1].R.class.isSubclassOfName(cal) {
			return Bool(false), nil
		}
		x, y := jc(t, a), t.calOf(a[1].R)
		mx, exc := millis(t, a[0].R)
		if exc != nil {
			return Value{}, exc
		}
		my, exc := millis(t, a[1].R)
		if exc != nil {
			return Value{}, exc
		}
		return Bool(mx == my && x.lenient == y.lenient && x.firstDay == y.firstDay && x.minDays == y.minDays &&
			x.zone.id == y.zone.id && x.zone.loc.String() == y.zone.loc.String()), nil
	}
	compare := func(t *Thread, a, b *Object) (int32, *Object) {
		if b == nil {
			return 0, t.npe("")
		}
		x, exc := millis(t, a)
		if exc != nil {
			return 0, exc
		}
		y, exc := millis(t, b)
		return cmp3(x < y, x > y), exc
	}
	displayName := nat(func(t *Thread, a []Value) (Value, *Object) {
		f, exc := field(t, a[1])
		if exc != nil {
			return Value{}, exc
		}
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return Value{}, exc
		}
		if a[3].R == nil {
			return Value{}, t.npe("")
		}
		ns := calDisplayNames(f, a[2].I())
		if v := c.fields[f]; ns != nil && int(v) < len(ns) && ns[v] != "" {
			return t.str(ns[v]), nil
		}
		return Value{}, nil
	})
	displayNames := nat(func(t *Thread, a []Value) (Value, *Object) {
		f, exc := field(t, a[1])
		if exc != nil {
			return Value{}, exc
		}
		if a[3].R == nil {
			return Value{}, t.npe("")
		}
		styles := []int32{a[2].I()}
		if a[2].I() == 0 {
			styles = []int32{1, 2}
		}
		var keys []string
		var vals []int32
		for _, st := range styles {
			for v, n := range calDisplayNames(f, st) {
				if n != "" {
					keys = append(keys, n)
					vals = append(vals, int32(v))
				}
			}
		}
		if keys == nil {
			return Value{}, nil
		}
		o := t.vm.alloc(t.vm.mustLoad("java/util/HashMap"))
		m := newHashMap(-1, 0.75, false)
		m.owner = o
		o.native = m
		for i, k := range keys {
			if _, _, exc := t.mapPut(m, t.vm.NewString(k), t.vm.box(Int(vals[i]), 'I'), false); exc != nil {
				return Value{}, exc
			}
		}
		return Ref(o), nil
	})
	getActualMax := nat(func(t *Thread, a []Value) (Value, *Object) {
		f, exc := field(t, a[1])
		if exc != nil {
			return Value{}, exc
		}
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return Value{}, exc
		}
		return Int(c.actualMax(f)), nil
	})
	getActualMin := nat(func(t *Thread, a []Value) (Value, *Object) {
		f, exc := field(t, a[1])
		if exc != nil {
			return Value{}, exc
		}
		return Int(calMin[f]), nil
	})
	table := func(tab *[calFields]int32) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return Value{}, exc
			}
			return Int(tab[f]), nil
		})
	}
	getZone := nat(func(t *Thread, a []Value) (Value, *Object) {
		return Ref(t.newZone(jc(t, a).zone)), nil
	})
	setZone := nat(func(t *Thread, a []Value) (Value, *Object) {
		z, exc := t.zoneOf(a[1].R)
		if exc != nil {
			return void, exc
		}
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return void, exc
		}
		c.zone = *z
		c.computeFields()
		return void, nil
	})
	add := nat(func(t *Thread, a []Value) (Value, *Object) {
		f := int(a[1].I())
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return void, exc
		}
		return void, c.add(t, f, int64(a[2].I()))
	})
	rollN := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return void, exc
		}
		return void, c.roll(t, int(a[1].I()), int64(a[2].I()))
	})
	rollZ := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return void, exc
		}
		n := int64(-1)
		if a[2].Z() {
			n = 1
		}
		return void, c.roll(t, int(a[1].I()), n)
	})
	weekYear := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return Value{}, exc
		}
		l := localOf(&c.zone, c.ms)
		_, wy := c.weekOfYear(l.y, daysFromCivil(l.y, l.mon, l.d))
		return Int(int32(wy)), nil
	})
	setWeekDate := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := jc(t, a)
		dow := a[3].I()
		if dow < 1 || dow > 7 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "invalid dayOfWeek: "+itoa(dow))
		}
		y := int64(a[1].I())
		jan1 := daysFromCivil(y, 1, 1)
		first := onOrBefore(jan1+6, int64(c.firstDay))
		if first-jan1 >= int64(c.minDays) {
			first -= 7
		}
		day := first + 7*(int64(a[2].I())-1) + floorMod(int64(dow)-int64(c.firstDay), 7)
		if exc := c.complete(t); exc != nil {
			return void, exc
		}
		l := localOf(&c.zone, c.ms)
		tod := ((l.h*60+l.min)*60+l.s)*1000 + l.ms
		c.setMillis(utcOf(&c.zone, day*86_400_000+tod))
		return void, nil
	})
	weeksInWeekYear := nat(func(t *Thread, a []Value) (Value, *Object) {
		c := jc(t, a)
		if exc := c.complete(t); exc != nil {
			return Value{}, exc
		}
		l := localOf(&c.zone, c.ms)
		_, wy := c.weekOfYear(l.y, daysFromCivil(l.y, l.mon, l.d))
		for d := daysFromCivil(wy+1, 1, 7); ; d-- {
			y, _, _ := civilFromDays(d)
			if w, yy := c.weekOfYear(y, d); yy == wy {
				return Int(int32(w)), nil
			}
		}
	})
	clone := nat(func(t *Thread, a []Value) (Value, *Object) {
		jc(t, a)
		return Ref(cloneObject(a[0].R)), nil
	})
	calType := nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("gregory"), nil })
	reg(cal,
		"<init>()V", init(false, false),
		"<init>("+tzD+locD+")V", init(true, true),
		"getInstance()"+calD, getInstance(false, false),
		"getInstance("+tzD+")"+calD, getInstance(true, false),
		"getInstance("+locD+")"+calD, getInstance(false, true),
		"getInstance("+tzD+locD+")"+calD, getInstance(true, true),
		"getAvailableLocales()[Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/util/Locale", []*Object{t.newLocale(locale{lang: "en", country: "US"})})), nil
		}),
		"getTime()Ljava/util/Date;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ms, exc := millis(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.newDate("java/util/Date", ms)), nil
		}),
		"setTime(Ljava/util/Date;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			v, exc := t.vcall(a[1].R, "getTime", "()J")
			if exc != nil {
				return void, exc
			}
			jc(t, a).setMillis(v.J())
			return void, nil
		}),
		"getTimeInMillis()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			ms, exc := millis(t, a[0].R)
			return Long(ms), exc
		}),
		"setTimeInMillis(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			jc(t, a).setMillis(a[1].J())
			return void, nil
		}),
		"get(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return Value{}, exc
			}
			c := jc(t, a)
			if exc := c.complete(t); exc != nil {
				return Value{}, exc
			}
			return Int(c.fields[f]), nil
		}),
		"internalGet(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return Value{}, exc
			}
			return Int(jc(t, a).fields[f]), nil
		}),
		"set(II)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return void, exc
			}
			c := jc(t, a)
			if !c.fieldsValid && c.timeValid {
				c.computeFields()
			}
			c.set(f, a[2].I())
			return void, nil
		}),
		"set(III)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			if !c.fieldsValid && c.timeValid {
				c.computeFields()
			}
			c.set(calYear, a[1].I())
			c.set(calMonth, a[2].I())
			c.set(calDate, a[3].I())
			return void, nil
		}),
		"set(IIIII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			if !c.fieldsValid && c.timeValid {
				c.computeFields()
			}
			for i, f := range []int{calYear, calMonth, calDate, calHourOfDay, calMinute} {
				c.set(f, a[i+1].I())
			}
			return void, nil
		}),
		"set(IIIIII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			if !c.fieldsValid && c.timeValid {
				c.computeFields()
			}
			for i, f := range []int{calYear, calMonth, calDate, calHourOfDay, calMinute, calSecond} {
				c.set(f, a[i+1].I())
			}
			return void, nil
		}),
		"clear()V", nat(func(t *Thread, a []Value) (Value, *Object) { jc(t, a).clear(); return void, nil }),
		"clear(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return void, exc
			}
			c := jc(t, a)
			if !c.fieldsValid && c.timeValid {
				c.computeFields()
			}
			c.fields[f] = 0
			c.stamp[f] = stampUnset
			c.timeValid, c.fieldsValid = false, false
			return void, nil
		}),
		"isSet(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := field(t, a[1])
			if exc != nil {
				return Value{}, exc
			}
			return Bool(jc(t, a).isSet(f)), nil
		}),
		"getDisplayName(II"+locD+")"+s, displayName,
		"getDisplayNames(II"+locD+")Ljava/util/Map;", displayNames,
		"complete()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, jc(t, a).complete(t) }),
		"getAvailableCalendarTypes()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.alloc(t.vm.mustLoad("java/util/HashSet"))
			if _, exc := t.Invoke(o.class.DeclaredMethod("<init>", "()V"), Ref(o)); exc != nil {
				return Value{}, exc
			}
			for _, n := range []string{"gregory", "buddhist", "japanese"} {
				if _, exc := t.vcall(o, "add", "(Ljava/lang/Object;)Z", t.str(n)); exc != nil {
					return Value{}, exc
				}
			}
			return Ref(o), nil
		}),
		"getCalendarType()"+s, calType,
		"equals(Ljava/lang/Object;)Z", nat(equals),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := hash(t, a)
			return Int(h), exc
		}),
		"before(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(cal) {
				return Bool(false), nil
			}
			r, exc := compare(t, a[0].R, a[1].R)
			return Bool(r < 0), exc
		}),
		"after(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(cal) {
				return Bool(false), nil
			}
			r, exc := compare(t, a[0].R, a[1].R)
			return Bool(r > 0), exc
		}),
		"compareTo("+calD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := compare(t, a[0].R, a[1].R)
			return Int(r), exc
		}),
		"roll(II)V", rollN,
		"setTimeZone("+tzD+")V", setZone,
		"getTimeZone()"+tzD, getZone,
		"setLenient(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { jc(t, a).lenient = a[1].Z(); return void, nil }),
		"isLenient()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(jc(t, a).lenient), nil }),
		"setFirstDayOfWeek(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			if c.firstDay != a[1].I() {
				if exc := c.complete(t); exc != nil {
					return void, exc
				}
				c.firstDay = a[1].I()
				c.computeFields()
			}
			return void, nil
		}),
		"getFirstDayOfWeek()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(jc(t, a).firstDay), nil }),
		"setMinimalDaysInFirstWeek(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			if c.minDays != a[1].I() {
				if exc := c.complete(t); exc != nil {
					return void, exc
				}
				c.minDays = a[1].I()
				c.computeFields()
			}
			return void, nil
		}),
		"getMinimalDaysInFirstWeek()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(jc(t, a).minDays), nil }),
		"isWeekDateSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getWeekYear()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Value{}, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"setWeekDate(III)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"getWeeksInWeekYear()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Value{}, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"getActualMinimum(I)I", getActualMin,
		"getActualMaximum(I)I", getActualMax,
		"clone()Ljava/lang/Object;", clone,
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := jc(t, a)
			var sb strings.Builder
			sb.WriteString(dotted(a[0].R.class.Name) + "[time=")
			if c.timeValid {
				sb.WriteString(strconv.FormatInt(c.ms, 10))
			} else {
				sb.WriteByte('?')
			}
			raw, dst, sav := c.zone.offsets()
			sb.WriteString(",areFieldsSet=" + strconv.FormatBool(c.fieldsValid) + ",areAllFieldsSet=" +
				strconv.FormatBool(c.fieldsValid) + ",lenient=" + strconv.FormatBool(c.lenient) +
				",zone=sun.util.calendar.ZoneInfo[id=\"" + c.zone.id + "\",offset=" + strconv.Itoa(raw*1000) +
				",dstSavings=" + strconv.Itoa(sav*1000) + ",useDaylight=" + strconv.FormatBool(dst) +
				",transitions=0,lastRule=null],firstDayOfWeek=" + itoa(c.firstDay) +
				",minimalDaysInFirstWeek=" + itoa(c.minDays))
			for f := 0; f < calFields; f++ {
				sb.WriteString("," + calFieldNames[f] + "=")
				if c.isSet(f) {
					sb.WriteString(itoa(c.fields[f]))
				} else {
					sb.WriteByte('?')
				}
			}
			sb.WriteByte(']')
			return t.str(sb.String()), nil
		}),
	)
	reg(gc,
		"<init>()V", init(false, false),
		"<init>("+tzD+")V", init(true, false),
		"<init>("+locD+")V", init(false, true),
		"<init>("+tzD+locD+")V", init(true, true),
		"<init>(III)V", ymd(3),
		"<init>(IIIII)V", ymd(5),
		"<init>(IIIIII)V", ymd(6),
		"setGregorianChange(Ljava/util/Date;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getGregorianChange()Ljava/util/Date;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newDate("java/util/Date", -12219292800000)), nil
		}),
		"isLeapYear(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(isLeap(int64(a[1].I()))), nil }),
		"getCalendarType()"+s, calType,
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(gc) {
				return Bool(false), nil
			}
			return equals(t, a)
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := hash(t, a)
			return Int(h ^ 577736), exc
		}),
		"add(II)V", add,
		"roll(IZ)V", rollZ,
		"roll(II)V", rollN,
		"getMinimum(I)I", table(&calMin),
		"getMaximum(I)I", table(&calMax),
		"getGreatestMinimum(I)I", table(&calMin),
		"getLeastMaximum(I)I", table(&calLeastMax),
		"getActualMinimum(I)I", getActualMin,
		"getActualMaximum(I)I", getActualMax,
		"clone()Ljava/lang/Object;", clone,
		"getTimeZone()"+tzD, getZone,
		"setTimeZone("+tzD+")V", setZone,
		"isWeekDateSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"getWeekYear()I", weekYear,
		"setWeekDate(III)V", setWeekDate,
		"getWeeksInWeekYear()I", weeksInWeekYear,
		"computeFields()V", nat(func(t *Thread, a []Value) (Value, *Object) { jc(t, a).computeFields(); return void, nil }),
		"computeTime()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, jc(t, a).computeTime(t) }),
	)
}
