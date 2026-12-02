package vm

import (
	"math"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // zones work with no system tzdata
)

// java.time's values, computed in Go. Every date-time value class shares
// one payload, a tval, whose kind says which class it is; Duration,
// Period, ZoneId and ZoneOffset have their own. The computations here
// are pure Go and report Java exceptions as *jerr errors.

// jerr is the Java exception a java.time computation throws.
type jerr struct{ class, msg string }

func (e *jerr) Error() string { return e.msg }

func dtErr(msg string) error { return &jerr{"java/time/DateTimeException", msg} }
func utErr(msg string) error {
	return &jerr{"java/time/temporal/UnsupportedTemporalTypeException", msg}
}

var errOverflow error = &jerr{"java/lang/ArithmeticException", "long overflow"}
var errIntOverflow error = &jerr{"java/lang/ArithmeticException", "integer overflow"}

// jthrow returns a java.time error as a Java exception.
func (t *Thread) jthrow(err error) *Object {
	if e, ok := err.(*jerr); ok {
		return t.throwNew(e.class, e.msg)
	}
	return t.throwNew("java/time/DateTimeException", err.Error())
}

func addX(a, b int64) (int64, error) {
	s := a + b
	if (a^s)&(b^s) < 0 {
		return 0, errOverflow
	}
	return s, nil
}

func subX(a, b int64) (int64, error) {
	s := a - b
	if (a^b)&(a^s) < 0 {
		return 0, errOverflow
	}
	return s, nil
}

func mulX(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	r := a * b
	if r/b != a || (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return 0, errOverflow
	}
	return r, nil
}

func toIntX(a int64) (int32, error) {
	if a != int64(int32(a)) {
		return 0, errIntOverflow
	}
	return int32(a), nil
}

const (
	nps = 1_000_000_000
	npd = 86_400 * nps
	spd = 86_400
)

// ChronoField's constants, by ordinal.
const (
	fNanoOfSecond = iota
	fNanoOfDay
	fMicroOfSecond
	fMicroOfDay
	fMilliOfSecond
	fMilliOfDay
	fSecondOfMinute
	fSecondOfDay
	fMinuteOfHour
	fMinuteOfDay
	fHourOfAmPm
	fClockHourOfAmPm
	fHourOfDay
	fClockHourOfDay
	fAmPmOfDay
	fDayOfWeek
	fAlignedDowInMonth
	fAlignedDowInYear
	fDayOfMonth
	fDayOfYear
	fEpochDay
	fAlignedWeekOfMonth
	fAlignedWeekOfYear
	fMonthOfYear
	fProlepticMonth
	fYearOfEra
	fYear
	fEra
	fInstantSeconds
	fOffsetSeconds
	nFields
)

// ChronoUnit's constants, by ordinal.
const (
	uNanos = iota
	uMicros
	uMillis
	uSeconds
	uMinutes
	uHours
	uHalfDays
	uDays
	uWeeks
	uMonths
	uYears
	uDecades
	uCenturies
	uMillennia
	uEras
	uForever
)

var fieldNames = []string{"NanoOfSecond", "NanoOfDay", "MicroOfSecond", "MicroOfDay", "MilliOfSecond", "MilliOfDay",
	"SecondOfMinute", "SecondOfDay", "MinuteOfHour", "MinuteOfDay", "HourOfAmPm", "ClockHourOfAmPm", "HourOfDay",
	"ClockHourOfDay", "AmPmOfDay", "DayOfWeek", "AlignedDayOfWeekInMonth", "AlignedDayOfWeekInYear", "DayOfMonth",
	"DayOfYear", "EpochDay", "AlignedWeekOfMonth", "AlignedWeekOfYear", "MonthOfYear", "ProlepticMonth", "YearOfEra",
	"Year", "Era", "InstantSeconds", "OffsetSeconds"}

var unitNames = []string{"Nanos", "Micros", "Millis", "Seconds", "Minutes", "Hours", "HalfDays", "Days", "Weeks",
	"Months", "Years", "Decades", "Centuries", "Millennia", "Eras", "Forever"}

// unitDur is each unit's duration: seconds and nanoseconds.
var unitDur = [][2]int64{{0, 1}, {0, 1000}, {0, 1_000_000}, {1, 0}, {60, 0}, {3600, 0}, {43200, 0}, {86400, 0},
	{7 * 86400, 0}, {31556952 / 12, 0}, {31556952, 0}, {31556952 * 10, 0}, {31556952 * 100, 0}, {31556952 * 1000, 0},
	{31556952 * 1_000_000_000, 0}, {math.MaxInt64, 999_999_999}}

// unitNanos is a time unit's length in nanoseconds.
var unitNanos = []int64{1, 1000, 1_000_000, nps, 60 * nps, 3600 * nps, 43200 * nps, npd}

// fieldUnits are each field's base and range units.
var fieldUnits = [][2]int{{uNanos, uSeconds}, {uNanos, uDays}, {uMicros, uSeconds}, {uMicros, uDays},
	{uMillis, uSeconds}, {uMillis, uDays}, {uSeconds, uMinutes}, {uSeconds, uDays}, {uMinutes, uHours},
	{uMinutes, uDays}, {uHours, uHalfDays}, {uHours, uHalfDays}, {uHours, uDays}, {uHours, uDays},
	{uHalfDays, uDays}, {uDays, uWeeks}, {uDays, uWeeks}, {uDays, uWeeks}, {uDays, uMonths}, {uDays, uYears},
	{uDays, uForever}, {uWeeks, uMonths}, {uWeeks, uYears}, {uMonths, uYears}, {uMonths, uForever},
	{uYears, uForever}, {uYears, uForever}, {uEras, uForever}, {uSeconds, uForever}, {uSeconds, uForever}}

const (
	minYear = -999_999_999
	maxYear = 999_999_999
)

// vrange is a ValueRange's payload.
type vrange struct{ minS, minL, maxS, maxL int64 }

func fixedRange(min, max int64) vrange { return vrange{min, min, max, max} }

func (r vrange) String() string {
	s := strconv.FormatInt(r.minS, 10)
	if r.minS != r.minL {
		s += "/" + strconv.FormatInt(r.minL, 10)
	}
	s += " - " + strconv.FormatInt(r.maxS, 10)
	if r.maxS != r.maxL {
		s += "/" + strconv.FormatInt(r.maxL, 10)
	}
	return s
}

func (r vrange) valid(v int64) bool { return v >= r.minS && v <= r.maxL }
func (r vrange) isInt() bool {
	return r.minS >= math.MinInt32 && r.maxL <= math.MaxInt32
}

var fieldRanges = []vrange{
	fixedRange(0, 999_999_999), fixedRange(0, npd-1), fixedRange(0, 999_999), fixedRange(0, 86400*1_000_000-1),
	fixedRange(0, 999), fixedRange(0, 86400*1000-1), fixedRange(0, 59), fixedRange(0, 86399), fixedRange(0, 59),
	fixedRange(0, 1439), fixedRange(0, 11), fixedRange(1, 12), fixedRange(0, 23), fixedRange(1, 24), fixedRange(0, 1),
	fixedRange(1, 7), fixedRange(1, 7), fixedRange(1, 7), {1, 1, 28, 31}, {1, 1, 365, 366},
	fixedRange(-365243219162, 365241780471), {1, 1, 4, 5}, fixedRange(1, 53), fixedRange(1, 12),
	fixedRange(minYear*12, maxYear*12+11), {1, 1, maxYear, maxYear + 1}, fixedRange(minYear, maxYear),
	fixedRange(0, 1), fixedRange(math.MinInt64, math.MaxInt64), fixedRange(-18*3600, 18*3600)}

// checkField is ChronoField.checkValidValue.
func checkField(f int, v int64) error {
	if !fieldRanges[f].valid(v) {
		return dtErr("Invalid value for " + fieldNames[f] + " (valid values " + fieldRanges[f].String() + "): " + strconv.FormatInt(v, 10))
	}
	return nil
}

// tval is the payload of LocalDate, LocalTime, LocalDateTime,
// OffsetDateTime, OffsetTime, ZonedDateTime, Instant, Year, YearMonth
// and MonthDay; k is one of the kind letters below.
type tval struct {
	k    byte
	y    int64  // year
	mo   int    // month, 1-12
	d    int    // day of month
	nod  int64  // nano of day
	off  int32  // offset, seconds
	zone *jzone // a ZonedDateTime's zone
	sec  int64  // an Instant's epoch second
	nano int32  // an Instant's nano of second
}

const (
	kDate   = 'D'
	kTime   = 'T'
	kDT     = 'L'
	kODT    = 'O'
	kOTime  = 'o'
	kZDT    = 'Z'
	kInst   = 'I'
	kYear   = 'Y'
	kYM     = 'M'
	kMD     = 'm'
	kParsed = 'P' // see parsed
)

var kindClass = map[byte]string{kDate: "java/time/LocalDate", kTime: "java/time/LocalTime", kDT: "java/time/LocalDateTime",
	kODT: "java/time/OffsetDateTime", kOTime: "java/time/OffsetTime", kZDT: "java/time/ZonedDateTime",
	kInst: "java/time/Instant", kYear: "java/time/Year", kYM: "java/time/YearMonth", kMD: "java/time/MonthDay"}

var classKind = map[string]byte{}

func init() {
	for k, c := range kindClass {
		classKind[c] = k
	}
}

func hasDate(k byte) bool { return k == kDate || k == kDT || k == kODT || k == kZDT }
func hasTime(k byte) bool { return k == kTime || k == kDT || k == kODT || k == kOTime || k == kZDT }
func hasOff(k byte) bool  { return k == kODT || k == kOTime || k == kZDT }

func bitsOf(fs ...int) uint64 {
	var b uint64
	for _, f := range fs {
		b |= 1 << f
	}
	return b
}

func bitRange(lo, hi int) uint64 {
	var b uint64
	for i := lo; i <= hi; i++ {
		b |= 1 << i
	}
	return b
}

var (
	timeFieldBits = bitRange(fNanoOfSecond, fAmPmOfDay)
	dateFieldBits = bitRange(fDayOfWeek, fEra)
	kindFields    = map[byte]uint64{
		kDate:  dateFieldBits,
		kTime:  timeFieldBits,
		kDT:    dateFieldBits | timeFieldBits,
		kODT:   dateFieldBits | timeFieldBits | bitsOf(fInstantSeconds, fOffsetSeconds),
		kOTime: timeFieldBits | bitsOf(fOffsetSeconds),
		kZDT:   dateFieldBits | timeFieldBits | bitsOf(fInstantSeconds, fOffsetSeconds),
		kInst:  bitsOf(fNanoOfSecond, fMicroOfSecond, fMilliOfSecond, fInstantSeconds),
		kYear:  bitsOf(fYearOfEra, fYear, fEra),
		kYM:    bitsOf(fMonthOfYear, fProlepticMonth, fYearOfEra, fYear, fEra),
		kMD:    bitsOf(fMonthOfYear, fDayOfMonth),
	}
	kindUnits = map[byte]uint64{
		kDate:  bitRange(uDays, uEras),
		kTime:  bitRange(uNanos, uHalfDays),
		kDT:    bitRange(uNanos, uEras),
		kODT:   bitRange(uNanos, uEras),
		kOTime: bitRange(uNanos, uHalfDays),
		kZDT:   bitRange(uNanos, uEras),
		kInst:  bitRange(uNanos, uDays),
		kYear:  bitRange(uYears, uEras),
		kYM:    bitRange(uMonths, uEras),
	}
)

func (v *tval) supportsField(f int) bool { return f >= 0 && f < nFields && kindFields[v.k]&(1<<f) != 0 }
func (v *tval) supportsUnit(u int) bool  { return u >= 0 && u <= uForever && kindUnits[v.k]&(1<<u) != 0 }

func monthLen(m int, leap bool) int {
	switch m {
	case 2:
		if leap {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

var monthUpper = []string{"JANUARY", "FEBRUARY", "MARCH", "APRIL", "MAY", "JUNE", "JULY", "AUGUST", "SEPTEMBER", "OCTOBER", "NOVEMBER", "DECEMBER"}
var dowNames = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}

// newDate is LocalDate.of, validating.
func newDate(y int64, m, d int64) (tval, error) {
	if err := checkField(fYear, y); err != nil {
		return tval{}, err
	}
	if err := checkField(fMonthOfYear, m); err != nil {
		return tval{}, err
	}
	if err := checkField(fDayOfMonth, d); err != nil {
		return tval{}, err
	}
	if d > 28 && int(d) > monthLen(int(m), isLeap(y)) {
		if d == 29 {
			return tval{}, dtErr("Invalid date 'February 29' as '" + strconv.FormatInt(y, 10) + "' is not a leap year")
		}
		return tval{}, dtErr("Invalid date '" + monthUpper[m-1] + " " + strconv.FormatInt(d, 10) + "'")
	}
	return tval{k: kDate, y: y, mo: int(m), d: int(d)}, nil
}

// prevValid is a date, its day clamped to its month's length.
func prevValid(y int64, m, d int) tval {
	if l := monthLen(m, isLeap(y)); d > l {
		d = l
	}
	return tval{k: kDate, y: y, mo: m, d: d}
}

func dateOfEpochDay(ed int64) (tval, error) {
	if err := checkField(fEpochDay, ed); err != nil {
		return tval{}, err
	}
	y, m, d := civilFromDays(ed)
	return tval{k: kDate, y: y, mo: int(m), d: int(d)}, nil
}

func dateOfYearDay(y, doy int64) (tval, error) {
	if err := checkField(fYear, y); err != nil {
		return tval{}, err
	}
	if err := checkField(fDayOfYear, doy); err != nil {
		return tval{}, err
	}
	if doy == 366 && !isLeap(y) {
		return tval{}, dtErr("Invalid date 'DayOfYear 366' as '" + strconv.FormatInt(y, 10) + "' is not a leap year")
	}
	v, _ := dateOfEpochDay(daysFromCivil(y, 1, 1) + doy - 1)
	return v, nil
}

// newTime is LocalTime.of's nano of day, validating.
func newTime(h, m, s, n int64) (int64, error) {
	for _, c := range []struct {
		f int
		v int64
	}{{fHourOfDay, h}, {fMinuteOfHour, m}, {fSecondOfMinute, s}, {fNanoOfSecond, n}} {
		if err := checkField(c.f, c.v); err != nil {
			return 0, err
		}
	}
	return ((h*60+m)*60+s)*nps + n, nil
}

func (v *tval) epochDay() int64 { return daysFromCivil(v.y, int64(v.mo), int64(v.d)) }
func (v *tval) dayOfYear() int64 {
	return v.epochDay() - daysFromCivil(v.y, 1, 1) + 1
}
func (v *tval) dow() int64 { return floorMod(v.epochDay()+3, 7) + 1 }

// epochSecond is an offset date-time's or an Instant's epoch second.
func (v *tval) epochSecond() int64 {
	if v.k == kInst {
		return v.sec
	}
	return v.epochDay()*spd + v.nod/nps - int64(v.off)
}

func (v *tval) nanoOfSecond() int32 {
	if v.k == kInst {
		return v.nano
	}
	return int32(v.nod % nps)
}

func (v *tval) setDate(d tval) { v.y, v.mo, v.d = d.y, d.mo, d.d }

// getField is getLong(field).
func (v *tval) getField(f int) (int64, error) {
	if !v.supportsField(f) {
		if f >= 0 && f < nFields {
			return 0, utErr("Unsupported field: " + fieldNames[f])
		}
		return 0, utErr("Unsupported field")
	}
	if v.k == kInst {
		switch f {
		case fNanoOfSecond:
			return int64(v.nano), nil
		case fMicroOfSecond:
			return int64(v.nano / 1000), nil
		case fMilliOfSecond:
			return int64(v.nano / 1_000_000), nil
		}
		return v.sec, nil
	}
	hour := v.nod / (3600 * nps)
	switch f {
	case fNanoOfSecond:
		return v.nod % nps, nil
	case fNanoOfDay:
		return v.nod, nil
	case fMicroOfSecond:
		return v.nod % nps / 1000, nil
	case fMicroOfDay:
		return v.nod / 1000, nil
	case fMilliOfSecond:
		return v.nod % nps / 1_000_000, nil
	case fMilliOfDay:
		return v.nod / 1_000_000, nil
	case fSecondOfMinute:
		return v.nod / nps % 60, nil
	case fSecondOfDay:
		return v.nod / nps, nil
	case fMinuteOfHour:
		return v.nod / (60 * nps) % 60, nil
	case fMinuteOfDay:
		return v.nod / (60 * nps), nil
	case fHourOfAmPm:
		return hour % 12, nil
	case fClockHourOfAmPm:
		if hour%12 == 0 {
			return 12, nil
		}
		return hour % 12, nil
	case fHourOfDay:
		return hour, nil
	case fClockHourOfDay:
		if hour == 0 {
			return 24, nil
		}
		return hour, nil
	case fAmPmOfDay:
		return hour / 12, nil
	case fDayOfWeek:
		return v.dow(), nil
	case fAlignedDowInMonth:
		return int64(v.d-1)%7 + 1, nil
	case fAlignedDowInYear:
		return (v.dayOfYear()-1)%7 + 1, nil
	case fDayOfMonth:
		return int64(v.d), nil
	case fDayOfYear:
		return v.dayOfYear(), nil
	case fEpochDay:
		return v.epochDay(), nil
	case fAlignedWeekOfMonth:
		return int64(v.d-1)/7 + 1, nil
	case fAlignedWeekOfYear:
		return (v.dayOfYear()-1)/7 + 1, nil
	case fMonthOfYear:
		return int64(v.mo), nil
	case fProlepticMonth:
		return v.y*12 + int64(v.mo) - 1, nil
	case fYearOfEra:
		if v.y >= 1 {
			return v.y, nil
		}
		return 1 - v.y, nil
	case fYear:
		return v.y, nil
	case fEra:
		if v.y >= 1 {
			return 1, nil
		}
		return 0, nil
	case fInstantSeconds:
		return v.epochSecond(), nil
	case fOffsetSeconds:
		return int64(v.off), nil
	}
	return 0, utErr("Unsupported field: " + fieldNames[f])
}

// getInt is get(field).
func (v *tval) getInt(f int) (int32, error) {
	if v.supportsField(f) && !fieldRanges[f].isInt() {
		if v.k == kInst && f == fInstantSeconds {
			return 0, utErr("Invalid field 'InstantSeconds' for get() method, use getLong() instead")
		}
		return 0, utErr("Invalid field '" + fieldNames[f] + "' for get() method, use getLong() instead")
	}
	n, err := v.getField(f)
	return int32(n), err
}

// fieldRange is range(field).
func (v *tval) fieldRange(f int) (vrange, error) {
	if !v.supportsField(f) {
		return vrange{}, utErr("Unsupported field: " + fieldNames[f])
	}
	switch f {
	case fDayOfMonth:
		if v.k != kMD {
			n := int64(monthLen(v.mo, isLeap(v.y)))
			return fixedRange(1, n), nil
		}
		return vrange{1, 1, int64(monthLen(v.mo, false)), int64(monthLen(v.mo, true))}, nil
	case fDayOfYear:
		if isLeap(v.y) {
			return fixedRange(1, 366), nil
		}
		return fixedRange(1, 365), nil
	case fAlignedWeekOfMonth:
		if v.mo == 2 && !isLeap(v.y) {
			return fixedRange(1, 4), nil
		}
		return fixedRange(1, 5), nil
	case fYearOfEra:
		if v.k == kYear || v.k == kYM || hasDate(v.k) {
			if v.y <= 0 {
				return fixedRange(1, maxYear+1), nil
			}
			return fixedRange(1, maxYear), nil
		}
	}
	return fieldRanges[f], nil
}

// timeWith sets a time field in a nano of day, as LocalTime.with does.
func timeWith(nod int64, f int, n int64) int64 {
	hour := nod / (3600 * nps)
	plus := func(nanos int64) int64 { return floorMod(nod+floorMod(nanos, npd), npd) }
	sub := nod % nps
	switch f {
	case fNanoOfSecond:
		return nod - sub + n
	case fNanoOfDay:
		return n
	case fMicroOfSecond:
		return nod - sub + n*1000
	case fMicroOfDay:
		return n * 1000
	case fMilliOfSecond:
		return nod - sub + n*1_000_000
	case fMilliOfDay:
		return n * 1_000_000
	case fSecondOfMinute:
		return plus((n - nod/nps%60) * nps)
	case fSecondOfDay:
		return plus((n - nod/nps) * nps)
	case fMinuteOfHour:
		return plus((n - nod/(60*nps)%60) * 60 * nps)
	case fMinuteOfDay:
		return plus((n - nod/(60*nps)) * 60 * nps)
	case fHourOfAmPm:
		return plus((n - hour%12) * 3600 * nps)
	case fClockHourOfAmPm:
		if n == 12 {
			n = 0
		}
		return plus((n - hour%12) * 3600 * nps)
	case fHourOfDay:
		return plus((n - hour) * 3600 * nps)
	case fClockHourOfDay:
		if n == 24 {
			n = 0
		}
		return plus((n - hour) * 3600 * nps)
	case fAmPmOfDay:
		return plus((n - hour/12) * 12 * 3600 * nps)
	}
	return nod
}

// dateWith sets a date field, as LocalDate.with does.
func (v *tval) dateWith(f int, n int64) (tval, error) {
	r := *v
	cur, _ := v.getField(f)
	var d tval
	var err error
	switch f {
	case fDayOfWeek, fAlignedDowInMonth, fAlignedDowInYear:
		d, err = v.plusDate(n-cur, uDays)
	case fAlignedWeekOfMonth, fAlignedWeekOfYear:
		d, err = v.plusDate(n-cur, uWeeks)
	case fProlepticMonth:
		d, err = v.plusDate(n-cur, uMonths)
	case fDayOfMonth:
		d, err = newDate(v.y, int64(v.mo), n)
	case fDayOfYear:
		d, err = dateOfYearDay(v.y, n)
	case fEpochDay:
		d, err = dateOfEpochDay(n)
	case fMonthOfYear:
		d = prevValid(v.y, int(n), v.d)
	case fYearOfEra:
		if v.y < 1 {
			n = 1 - n
		}
		d = prevValid(n, v.mo, v.d)
	case fYear:
		d = prevValid(n, v.mo, v.d)
	case fEra:
		if cur == n {
			return r, nil
		}
		d = prevValid(1-v.y, v.mo, v.d)
	}
	if err != nil {
		return tval{}, err
	}
	r.setDate(d)
	return r, nil
}

// withField is with(field, value).
func (v *tval) withField(f int, n int64) (tval, error) {
	if !v.supportsField(f) {
		return tval{}, utErr("Unsupported field: " + fieldNames[f])
	}
	if err := checkField(f, n); err != nil {
		return tval{}, err
	}
	r := *v
	switch v.k {
	case kInst:
		switch f {
		case fMilliOfSecond:
			r.nano = int32(n * 1_000_000)
		case fMicroOfSecond:
			r.nano = int32(n * 1000)
		case fNanoOfSecond:
			r.nano = int32(n)
		case fInstantSeconds:
			r.sec = n
		}
		return r, checkInstant(r.sec)
	case kYear:
		switch f {
		case fYearOfEra:
			if v.y < 1 {
				n = 1 - n
			}
			r.y = n
		case fYear:
			r.y = n
		case fEra:
			if (v.y >= 1) != (n == 1) {
				r.y = 1 - v.y
			}
		}
		return r, nil
	case kYM:
		switch f {
		case fMonthOfYear:
			r.mo = int(n)
		case fProlepticMonth:
			r.y, r.mo = floorDiv(n, 12), int(floorMod(n, 12))+1
		case fYearOfEra:
			if v.y < 1 {
				n = 1 - n
			}
			r.y = n
		case fYear:
			r.y = n
		case fEra:
			if (v.y >= 1) != (n == 1) {
				r.y = 1 - v.y
			}
		}
		return r, nil
	case kMD:
		if f == fMonthOfYear {
			r.mo = int(n)
			if l := monthLen(r.mo, true); r.d > l {
				r.d = l
			}
			return r, nil
		}
		if int(n) > monthLen(v.mo, true) {
			return tval{}, dtErr("Illegal value for DayOfMonth field, value " + strconv.FormatInt(n, 10) + " is not valid for month " + monthUpper[v.mo-1])
		}
		r.d = int(n)
		return r, nil
	}
	switch {
	case f == fOffsetSeconds:
		if v.k == kZDT {
			return v.zdtResolveOffset(int32(n)), nil
		}
		r.off = int32(n)
		return r, nil
	case f == fInstantSeconds:
		if v.k == kZDT {
			return zdtOfInstant(n, int32(v.nod%nps), v.zone)
		}
		return odtOfInstant(n, int32(v.nod%nps), v.off)
	case f <= fAmPmOfDay:
		r.nod = timeWith(v.nod, f, n)
	default:
		d, err := v.dateWith(f, n)
		if err != nil {
			return tval{}, err
		}
		r = d
	}
	if v.k == kZDT {
		return zdtOfLocal(r, v.zone, &v.off), nil
	}
	return r, nil
}

// plusDate adds date units to a date.
func (v *tval) plusDate(n int64, u int) (tval, error) {
	switch u {
	case uDays:
		ed, err := addX(v.epochDay(), n)
		if err != nil {
			return tval{}, err
		}
		return dateOfEpochDay(ed)
	case uWeeks:
		w, err := mulX(n, 7)
		if err != nil {
			return tval{}, err
		}
		return v.plusDate(w, uDays)
	case uMonths:
		calc, err := addX(v.y*12+int64(v.mo-1), n)
		if err != nil {
			return tval{}, err
		}
		y := floorDiv(calc, 12)
		if err := checkField(fYear, y); err != nil {
			return tval{}, err
		}
		return prevValid(y, int(floorMod(calc, 12))+1, v.d), nil
	case uYears, uDecades, uCenturies, uMillennia:
		mul := map[int]int64{uYears: 1, uDecades: 10, uCenturies: 100, uMillennia: 1000}[u]
		n, err := mulX(n, mul)
		if err != nil {
			return tval{}, err
		}
		y, err := addX(v.y, n)
		if err != nil {
			return tval{}, err
		}
		if err := checkField(fYear, y); err != nil {
			return tval{}, err
		}
		return prevValid(y, v.mo, v.d), nil
	case uEras:
		era, _ := v.getField(fEra)
		e, err := addX(era, n)
		if err != nil {
			return tval{}, err
		}
		if err := checkField(fEra, e); err != nil {
			return tval{}, err
		}
		return v.dateWith(fEra, e)
	}
	return tval{}, utErr("Unsupported unit: " + unitNames[u])
}

// plusUnit is plus(amount, unit).
func (v *tval) plusUnit(n int64, u int) (tval, error) {
	if !v.supportsUnit(u) {
		return tval{}, utErr("Unsupported unit: " + unitNames[u])
	}
	r := *v
	switch v.k {
	case kInst:
		switch u {
		case uNanos:
			return instPlus(v.sec, int64(v.nano), 0, n)
		case uMicros:
			return instPlus(v.sec, int64(v.nano), n/1_000_000, n%1_000_000*1000)
		case uMillis:
			return instPlus(v.sec, int64(v.nano), n/1000, n%1000*1_000_000)
		}
		s, err := mulX(n, unitDur[u][0])
		if err != nil {
			return tval{}, err
		}
		return instPlus(v.sec, int64(v.nano), s, 0)
	case kYear, kYM:
		var d tval
		var err error
		if v.k == kYear {
			d, err = (&tval{y: v.y, mo: 1, d: 1}).plusDate(n, u)
		} else {
			d, err = (&tval{y: v.y, mo: v.mo, d: 1}).plusDate(n, u)
		}
		if err != nil {
			return tval{}, err
		}
		r.y, r.mo = d.y, d.mo
		if v.k == kYear {
			r.mo = 0
		}
		return r, nil
	}
	if u >= uDays {
		d, err := v.plusDate(n, u)
		if err != nil {
			return tval{}, err
		}
		r.setDate(d)
		if v.k == kZDT {
			return zdtOfLocal(r, v.zone, &v.off), nil
		}
		return r, nil
	}
	perDay := npd / unitNanos[u]
	days, rem := floorDiv(n, perDay), floorMod(n, perDay)*unitNanos[u]
	nod := v.nod + rem
	if nod >= npd {
		nod -= npd
		days++
	}
	r.nod = nod
	if !hasDate(v.k) {
		return r, nil
	}
	d, err := v.plusDate(days, uDays)
	if err != nil {
		return tval{}, err
	}
	r.setDate(d)
	if v.k == kZDT {
		return zdtOfInstant(r.epochDay()*spd+r.nod/nps-int64(v.off), int32(r.nod%nps), v.zone)
	}
	return r, nil
}

const (
	minInstant = -31557014167219200
	maxInstant = 31556889864403199
)

func checkInstant(sec int64) error {
	if sec < minInstant || sec > maxInstant {
		return dtErr("Instant exceeds minimum or maximum instant")
	}
	return nil
}

// instPlus is Instant.plus(seconds, nanos).
func instPlus(sec, nano, ds, dn int64) (tval, error) {
	if ds|dn == 0 {
		return tval{k: kInst, sec: sec, nano: int32(nano)}, nil
	}
	s, err := addX(sec, ds)
	if err != nil {
		return tval{}, err
	}
	if s, err = addX(s, dn/nps); err != nil {
		return tval{}, err
	}
	return instOf(s, nano+dn%nps)
}

// instOf is Instant.ofEpochSecond(seconds, nanoAdjustment).
func instOf(sec, adj int64) (tval, error) {
	s, err := addX(sec, floorDiv(adj, nps))
	if err != nil {
		return tval{}, err
	}
	if err := checkInstant(s); err != nil {
		return tval{}, err
	}
	return tval{k: kInst, sec: s, nano: int32(floorMod(adj, nps))}, nil
}

// truncate is truncatedTo(unit) on a nano of day.
func truncNanos(u int) (int64, error) {
	if u == uDays {
		return npd, nil
	}
	if u > uDays {
		return 0, utErr("Unit is too large to be used for truncation")
	}
	return unitNanos[u], nil
}

func (v *tval) truncatedTo(u int) (tval, error) {
	if v.k == kInst {
		if u == uNanos {
			return *v, nil
		}
		dur, err := truncNanos(u)
		if err != nil {
			return tval{}, err
		}
		nod := floorMod(v.sec, spd)*nps + int64(v.nano)
		return instPlus(v.sec, int64(v.nano), 0, nod/dur*dur-nod)
	}
	if !hasTime(v.k) {
		return tval{}, utErr("Unsupported unit: " + unitNames[u])
	}
	dur, err := truncNanos(u)
	if err != nil {
		return tval{}, err
	}
	r := *v
	r.nod = v.nod / dur * dur
	if v.k == kZDT {
		return zdtOfLocal(r, v.zone, &v.off), nil
	}
	return r, nil
}

// until is until(end, unit), end of v's kind.
func (v *tval) until(e *tval, u int) (int64, error) {
	if !v.supportsUnit(u) {
		return 0, utErr("Unsupported unit: " + unitNames[u])
	}
	switch v.k {
	case kInst:
		switch u {
		case uNanos, uMicros:
			s, err := subX(e.sec, v.sec)
			if err != nil {
				return 0, err
			}
			ns, err := mulX(s, nps)
			if err != nil {
				return 0, err
			}
			ns, err = addX(ns, int64(e.nano-v.nano))
			if err != nil {
				return 0, err
			}
			return ns / unitNanos[u], nil
		case uMillis:
			a, err := instMillis(v)
			if err != nil {
				return 0, err
			}
			b, err := instMillis(e)
			if err != nil {
				return 0, err
			}
			return subX(b, a)
		}
		s, err := subX(e.sec, v.sec)
		if err != nil {
			return 0, err
		}
		dn := int64(e.nano - v.nano)
		if s > 0 && dn < 0 {
			s--
		} else if s < 0 && dn > 0 {
			s++
		}
		return s / unitDur[u][0], nil
	case kYear:
		return yearsUntil(e.y-v.y, u, v.y, e.y), nil
	case kYM:
		months := e.y*12 + int64(e.mo) - (v.y*12 + int64(v.mo))
		if u == uMonths {
			return months, nil
		}
		return yearsUntil(months/12, u, v.y, e.y), nil
	case kDate:
		return v.dateUntil(e, u), nil
	case kTime:
		return (e.nod - v.nod) / unitNanos[u], nil
	case kOTime:
		return ((e.nod - int64(e.off)*nps) - (v.nod - int64(v.off)*nps)) / unitNanos[u], nil
	case kODT, kZDT:
		if v.k == kODT {
			w, err := odtOfInstant(e.epochSecond(), e.nanoOfSecond(), v.off)
			if err != nil {
				return 0, err
			}
			e = &w
		} else {
			w, err := zdtOfInstant(e.epochSecond(), e.nanoOfSecond(), v.zone)
			if err != nil {
				return 0, err
			}
			e = &w
			if u < uDays {
				a, b := tval{k: kInst, sec: v.epochSecond(), nano: v.nanoOfSecond()}, tval{k: kInst, sec: e.epochSecond(), nano: e.nanoOfSecond()}
				return a.until(&b, u)
			}
		}
	}
	// A LocalDateTime.
	if u >= uDays {
		end := tval{k: kDate, y: e.y, mo: e.mo, d: e.d}
		ed, sd := e.epochDay(), v.epochDay()
		if ed > sd && e.nod < v.nod {
			end, _ = end.plusDate(-1, uDays)
		} else if ed < sd && e.nod > v.nod {
			end, _ = end.plusDate(1, uDays)
		}
		return v.dateUntil(&end, u), nil
	}
	days := e.epochDay() - v.epochDay()
	nanos := e.nod - v.nod
	if days > 0 && nanos < 0 {
		days--
		nanos += npd
	} else if days < 0 && nanos > 0 {
		days++
		nanos -= npd
	}
	r, err := mulX(days, npd/unitNanos[u])
	if err != nil {
		return 0, err
	}
	return addX(r, nanos/unitNanos[u])
}

func instMillis(v *tval) (int64, error) {
	s, n := v.sec, int64(v.nano)
	if s < 0 && n > 0 {
		s++
		n -= nps
	}
	ms, err := mulX(s, 1000)
	if err != nil {
		return 0, err
	}
	return addX(ms, n/1_000_000)
}

func yearsUntil(years int64, u int, y1, y2 int64) int64 {
	switch u {
	case uYears:
		return years
	case uDecades:
		return years / 10
	case uCenturies:
		return years / 100
	case uMillennia:
		return years / 1000
	}
	era := func(y int64) int64 {
		if y >= 1 {
			return 1
		}
		return 0
	}
	return era(y2) - era(y1)
}

func (v *tval) dateUntil(e *tval, u int) int64 {
	switch u {
	case uDays:
		return e.epochDay() - v.epochDay()
	case uWeeks:
		return (e.epochDay() - v.epochDay()) / 7
	}
	p1 := (v.y*12+int64(v.mo-1))*32 + int64(v.d)
	p2 := (e.y*12+int64(e.mo-1))*32 + int64(e.d)
	months := (p2 - p1) / 32
	if u == uMonths {
		return months
	}
	return yearsUntil(months/12, u, v.y, e.y)
}

// periodUntil is LocalDate.until(ChronoLocalDate).
func (v *tval) periodUntil(e *tval) (jper, error) {
	total := e.y*12 + int64(e.mo-1) - (v.y*12 + int64(v.mo-1))
	days := int64(e.d - v.d)
	if total > 0 && days < 0 {
		total--
		c, _ := v.plusDate(total, uMonths)
		days = e.epochDay() - c.epochDay()
	} else if total < 0 && days > 0 {
		total++
		days -= int64(monthLen(e.mo, isLeap(e.y)))
	}
	y, err := toIntX(total / 12)
	if err != nil {
		return jper{}, err
	}
	return jper{y, int32(total % 12), int32(days)}, nil
}

// convert returns v as a value of kind k, if it has the fields.
func (v *tval) convert(k byte) (tval, bool) {
	if v.k == k {
		return *v, true
	}
	switch k {
	case kDate:
		if hasDate(v.k) {
			return tval{k: kDate, y: v.y, mo: v.mo, d: v.d}, true
		}
	case kTime:
		if hasTime(v.k) {
			return tval{k: kTime, nod: v.nod}, true
		}
	case kDT:
		if hasDate(v.k) && hasTime(v.k) {
			return tval{k: kDT, y: v.y, mo: v.mo, d: v.d, nod: v.nod}, true
		}
	case kODT:
		if v.k == kZDT {
			r := *v
			r.k, r.zone = kODT, nil
			return r, true
		}
	case kOTime:
		if hasTime(v.k) && hasOff(v.k) {
			return tval{k: kOTime, nod: v.nod, off: v.off}, true
		}
	case kZDT:
		if v.k == kODT {
			r := *v
			r.k, r.zone = kZDT, offsetZone(v.off)
			return r, true
		}
	case kInst:
		if v.k == kODT || v.k == kZDT {
			return tval{k: kInst, sec: v.epochSecond(), nano: v.nanoOfSecond()}, true
		}
	case kYear:
		if hasDate(v.k) || v.k == kYM {
			return tval{k: kYear, y: v.y}, true
		}
	case kYM:
		if hasDate(v.k) {
			return tval{k: kYM, y: v.y, mo: v.mo}, true
		}
	case kMD:
		if hasDate(v.k) {
			return tval{k: kMD, mo: v.mo, d: v.d}, true
		}
	}
	return tval{}, false
}

// compare is compareTo between values of one kind.
func (v *tval) compare(e *tval) int {
	c := func(a, b int64) int {
		switch {
		case a < b:
			return -1
		case a > b:
			return 1
		}
		return 0
	}
	switch v.k {
	case kInst:
		if r := c(v.sec, e.sec); r != 0 {
			return r
		}
		return c(int64(v.nano), int64(e.nano))
	case kOTime:
		if v.off != e.off {
			if r := c(v.nod-int64(v.off)*nps, e.nod-int64(e.off)*nps); r != 0 {
				return r
			}
		}
		return c(v.nod, e.nod)
	case kODT, kZDT:
		if v.k == kZDT || v.off != e.off {
			if r := c(v.epochSecond(), e.epochSecond()); r != 0 {
				return r
			}
			if r := c(int64(v.nanoOfSecond()), int64(e.nanoOfSecond())); r != 0 {
				return r
			}
		}
	}
	if r := c(v.y, e.y); r != 0 {
		return r
	}
	if r := c(int64(v.mo), int64(e.mo)); r != 0 {
		return r
	}
	if r := c(int64(v.d), int64(e.d)); r != 0 {
		return r
	}
	if r := c(v.nod, e.nod); r != 0 {
		return r
	}
	if v.k == kZDT {
		return strings.Compare(v.zone.id, e.zone.id)
	}
	return 0
}

// timeline compares the points on the time-line two values of one
// kind stand for: isBefore, isAfter and isEqual.
func (v *tval) timeline(e *tval) int {
	switch v.k {
	case kODT, kZDT:
		a := tval{k: kInst, sec: v.epochSecond(), nano: v.nanoOfSecond()}
		b := tval{k: kInst, sec: e.epochSecond(), nano: e.nanoOfSecond()}
		return a.compare(&b)
	case kOTime:
		x, y := v.nod-int64(v.off)*nps, e.nod-int64(e.off)*nps
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	}
	return v.compare(e)
}

func (v *tval) equal(e *tval) bool {
	return v.k == e.k && v.y == e.y && v.mo == e.mo && v.d == e.d && v.nod == e.nod && v.off == e.off &&
		v.sec == e.sec && v.nano == e.nano && (v.zone == nil) == (e.zone == nil) && (v.zone == nil || v.zone.equal(e.zone))
}

func longHash(n int64) int32 { return int32(n ^ int64(uint64(n)>>32)) }

func (v *tval) hash() int32 {
	date := func() int32 {
		y := int32(v.y)
		return y&-2048 ^ (y<<11 + int32(v.mo)<<6 + int32(v.d))
	}
	tm := func() int32 { return longHash(v.nod) }
	switch v.k {
	case kDate:
		return date()
	case kTime:
		return tm()
	case kDT:
		return date() ^ tm()
	case kODT:
		return date() ^ tm() ^ v.off
	case kOTime:
		return tm() ^ v.off
	case kZDT:
		return date() ^ tm() ^ v.off ^ rotl(v.zone.hash(), 3)
	case kInst:
		return longHash(v.sec) + 51*v.nano
	case kYear:
		return int32(v.y)
	case kYM:
		return int32(v.y) ^ int32(v.mo)<<27
	case kMD:
		return int32(v.mo)<<6 + int32(v.d)
	}
	return 0
}

func rotl(x int32, n uint) int32 { return int32(uint32(x)<<n | uint32(x)>>(32-n)) }

// yearString is a year as ISO-8601 writes it: four digits at least,
// with a sign beyond 9999 if plus.
func yearString(y int64, plus bool) string {
	if y > -1000 && y < 1000 {
		if y < 0 {
			return "-" + pad(-y, 4)
		}
		return pad(y, 4)
	}
	if plus && y > 9999 {
		return "+" + strconv.FormatInt(y, 10)
	}
	return strconv.FormatInt(y, 10)
}

func dateString2(y int64, m, d int) string {
	return yearString(y, true) + "-" + twoDigits(m) + "-" + twoDigits(d)
}

// fraction is the fraction of a second as java.time prints it: in
// groups of three digits.
func fraction(n int64) string {
	switch {
	case n == 0:
		return ""
	case n%1_000_000 == 0:
		return "." + pad(n/1_000_000, 3)
	case n%1000 == 0:
		return "." + pad(n/1000, 6)
	}
	return "." + pad(n, 9)
}

func timeString(nod int64) string {
	h, m, s, n := nod/(3600*nps), nod/(60*nps)%60, nod/nps%60, nod%nps
	out := twoDigits(int(h)) + ":" + twoDigits(int(m))
	if s > 0 || n > 0 {
		out += ":" + twoDigits(int(s)) + fraction(n)
	}
	return out
}

// offsetID is a ZoneOffset's ID.
func offsetID(secs int32) string {
	if secs == 0 {
		return "Z"
	}
	sign := "+"
	a := secs
	if secs < 0 {
		sign, a = "-", -secs
	}
	s := sign + twoDigits(int(a/3600)) + ":" + twoDigits(int(a/60%60))
	if a%60 != 0 {
		s += ":" + twoDigits(int(a%60))
	}
	return s
}

func (v *tval) String() string {
	switch v.k {
	case kDate:
		return dateString2(v.y, v.mo, v.d)
	case kTime:
		return timeString(v.nod)
	case kDT:
		return dateString2(v.y, v.mo, v.d) + "T" + timeString(v.nod)
	case kODT:
		return dateString2(v.y, v.mo, v.d) + "T" + timeString(v.nod) + offsetID(v.off)
	case kOTime:
		return timeString(v.nod) + offsetID(v.off)
	case kZDT:
		s := dateString2(v.y, v.mo, v.d) + "T" + timeString(v.nod) + offsetID(v.off)
		if !v.zone.isOffset || v.zone.off != v.off {
			s += "[" + v.zone.id + "]"
		}
		return s
	case kInst:
		ed, sod := floorDiv(v.sec, spd), floorMod(v.sec, spd)
		y, m, d := civilFromDays(ed)
		return dateString2(y, int(m), int(d)) + "T" + twoDigits(int(sod/3600)) + ":" + twoDigits(int(sod/60%60)) + ":" +
			twoDigits(int(sod%60)) + fraction(int64(v.nano)) + "Z"
	case kYear:
		return strconv.FormatInt(v.y, 10)
	case kYM:
		return yearString(v.y, false) + "-" + twoDigits(v.mo)
	case kMD:
		return "--" + twoDigits(v.mo) + "-" + twoDigits(v.d)
	}
	return ""
}

// jzone is a ZoneId's payload: a ZoneOffset's, or a ZoneRegion's.
type jzone struct {
	id       string
	loc      *time.Location // a region's rules, nil if fixed
	off      int32          // the fixed offset
	isOffset bool           // a ZoneOffset
}

func offsetZone(secs int32) *jzone { return &jzone{id: offsetID(secs), off: secs, isOffset: true} }

func (z *jzone) equal(o *jzone) bool { return z.id == o.id && z.isOffset == o.isOffset }
func (z *jzone) hash() int32 {
	if z.isOffset {
		return z.off
	}
	return javaStringHash(z.id)
}

// offsetAt is the zone's offset at an epoch second.
func (z *jzone) offsetAt(sec int64) int32 {
	if z.loc == nil {
		return z.off
	}
	_, off := time.Unix(sec, 0).In(z.loc).Zone()
	return int32(off)
}

// localOffsets returns the offsets valid at a local epoch second: one,
// two in an overlap (the earlier first) or none in a gap, and the
// offsets before and after a transition near it.
func (z *jzone) localOffsets(ls int64) (valid []int32, before, after int32) {
	before, after = z.offsetAt(ls-spd), z.offsetAt(ls+spd)
	for _, o := range []int32{before, after} {
		if z.offsetAt(ls-int64(o)) == o && (len(valid) == 0 || valid[0] != o) {
			valid = append(valid, o)
		}
	}
	return valid, before, after
}

func zdtOfInstant(sec int64, nano int32, z *jzone) (tval, error) {
	if err := checkInstant(sec); err != nil {
		return tval{}, err
	}
	off := z.offsetAt(sec)
	r, err := odtOfInstant(sec, nano, off)
	r.k, r.zone = kZDT, z
	return r, err
}

func odtOfInstant(sec int64, nano int32, off int32) (tval, error) {
	ls := sec + int64(off)
	ed := floorDiv(ls, spd)
	d, err := dateOfEpochDay(ed)
	if err != nil {
		return tval{}, err
	}
	d.k, d.nod, d.off = kODT, floorMod(ls, spd)*nps+int64(nano), off
	return d, nil
}

// zdtOfLocal is ZonedDateTime.ofLocal: v's local date-time in a zone,
// preferring an offset in an overlap and moving forward across a gap.
func zdtOfLocal(v tval, z *jzone, pref *int32) tval {
	ls := v.epochDay()*spd + v.nod/nps
	valid, before, after := z.localOffsets(ls)
	r := v
	r.k, r.zone = kZDT, z
	switch len(valid) {
	case 1:
		r.off = valid[0]
	case 0:
		r.off = after
		w, err := odtOfInstant(ls-int64(before), int32(v.nod%nps), after)
		if err == nil {
			w.k, w.zone = kZDT, z
			return w
		}
	default:
		r.off = valid[0]
		if pref != nil && (*pref == valid[0] || *pref == valid[1]) {
			r.off = *pref
		}
	}
	return r
}

// zdtResolveOffset is ZonedDateTime.resolveOffset.
func (v *tval) zdtResolveOffset(off int32) tval {
	valid, _, _ := v.zone.localOffsets(v.epochDay()*spd + v.nod/nps)
	r := *v
	for _, o := range valid {
		if o == off {
			r.off = off
		}
	}
	return r
}

// regionZone returns a region-based zone, or an error.
func regionZone(id string) (*jzone, error) {
	for _, p := range []string{"UTC", "GMT", "UT"} {
		if id == p {
			return &jzone{id: id}, nil
		}
		if rest, ok := strings.CutPrefix(id, p); ok && (rest[0] == '+' || rest[0] == '-') {
			off, err := parseOffsetID(rest)
			if err != nil {
				return nil, dtErr("Invalid ID for offset-based ZoneId: " + id)
			}
			if off == 0 {
				return &jzone{id: p}, nil
			}
			return &jzone{id: p + offsetID(off), off: off}, nil
		}
	}
	ok := len(id) >= 2
	for i, c := range id {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || strings.ContainsRune("~/._+-", c)):
		default:
			ok = false
		}
	}
	if !ok {
		return nil, dtErr("Invalid ID for region-based ZoneId, invalid format: " + id)
	}
	loc, err := time.LoadLocation(id)
	if err != nil || id == "Local" || strings.Contains(id, "..") {
		return nil, &jerr{"java/time/zone/ZoneRulesException", "Unknown time-zone ID: " + id}
	}
	return &jzone{id: id, loc: loc}, nil
}

// zoneOfID is ZoneId.of.
func zoneOfID(id string) (*jzone, error) {
	if id == "Z" || strings.HasPrefix(id, "+") || strings.HasPrefix(id, "-") {
		off, err := parseOffsetID(id)
		if err != nil {
			return nil, err
		}
		return offsetZone(off), nil
	}
	return regionZone(id)
}

// parseOffsetID is ZoneOffset.of.
func parseOffsetID(id string) (int32, error) {
	bad := dtErr("Invalid ID for ZoneOffset, invalid format: " + id)
	if id == "Z" {
		return 0, nil
	}
	if len(id) < 2 || (id[0] != '+' && id[0] != '-') {
		return 0, bad
	}
	num := func(s string) (int, bool) {
		if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
			return 0, false
		}
		return int(s[0]-'0')*10 + int(s[1]-'0'), true
	}
	body := id[1:]
	var parts []string
	switch len(body) {
	case 1:
		if body[0] < '0' || body[0] > '9' {
			return 0, bad
		}
		parts = []string{"0" + body}
	case 2:
		parts = []string{body}
	case 4:
		parts = []string{body[:2], body[2:]}
	case 5:
		if body[2] != ':' {
			return 0, bad
		}
		parts = []string{body[:2], body[3:]}
	case 6:
		parts = []string{body[:2], body[2:4], body[4:]}
	case 8:
		if body[2] != ':' || body[5] != ':' {
			return 0, bad
		}
		parts = []string{body[:2], body[3:5], body[6:]}
	default:
		return 0, bad
	}
	var hms [3]int
	for i, p := range parts {
		n, ok := num(p)
		if !ok {
			return 0, bad
		}
		hms[i] = n
	}
	sign := 1
	if id[0] == '-' {
		sign = -1
	}
	return offsetOf(sign*hms[0], sign*hms[1], sign*hms[2])
}

// offsetOf is ZoneOffset.ofHoursMinutesSeconds.
func offsetOf(h, m, s int) (int32, error) {
	if h < -18 || h > 18 {
		return 0, dtErr("Zone offset hours not in valid range: value " + strconv.Itoa(h) + " is not in the range -18 to 18")
	}
	if h > 0 && (m < 0 || s < 0) {
		return 0, dtErr("Zone offset minutes and seconds must be positive because hours is positive")
	}
	if h < 0 && (m > 0 || s > 0) {
		return 0, dtErr("Zone offset minutes and seconds must be negative because hours is negative")
	}
	if m > 0 && s < 0 || m < 0 && s > 0 {
		return 0, dtErr("Zone offset minutes and seconds must have the same sign")
	}
	if m < -59 || m > 59 {
		return 0, dtErr("Zone offset minutes not in valid range: value " + strconv.Itoa(m) + " is not in the range -59 to 59")
	}
	if s < -59 || s > 59 {
		return 0, dtErr("Zone offset seconds not in valid range: value " + strconv.Itoa(s) + " is not in the range -59 to 59")
	}
	if (h == 18 || h == -18) && (m != 0 || s != 0) {
		return 0, dtErr("Zone offset not in valid range: -18:00 to +18:00")
	}
	return int32(h*3600 + m*60 + s), nil
}

func offsetOfSeconds(n int64) (int32, error) {
	if n < -18*3600 || n > 18*3600 {
		return 0, dtErr("Zone offset not in valid range: -18:00 to +18:00")
	}
	return int32(n), nil
}

// jdur is a Duration's payload.
type jdur struct {
	sec  int64
	nano int32
}

func durOf(sec, adj int64) (jdur, error) {
	s, err := addX(sec, floorDiv(adj, nps))
	if err != nil {
		return jdur{}, err
	}
	return jdur{s, int32(floorMod(adj, nps))}, nil
}

func (d jdur) plus(ds, dn int64) (jdur, error) {
	if ds|dn == 0 {
		return d, nil
	}
	s, err := addX(d.sec, ds)
	if err != nil {
		return jdur{}, err
	}
	if s, err = addX(s, dn/nps); err != nil {
		return jdur{}, err
	}
	return durOf(s, int64(d.nano)+dn%nps)
}

// plusUnit is Duration.plus(amount, unit).
func (d jdur) plusUnit(n int64, u int) (jdur, error) {
	if u == uDays {
		s, err := mulX(n, spd)
		if err != nil {
			return jdur{}, err
		}
		return d.plus(s, 0)
	}
	if u >= uDays {
		return jdur{}, utErr("Unit must not have an estimated duration")
	}
	switch u {
	case uNanos:
		return d.plus(0, n)
	case uMicros:
		return d.plus(n/1_000_000_000*1000, n%1_000_000_000*1000)
	case uMillis:
		return d.plus(n/1000, n%1000*1_000_000)
	}
	s, err := mulX(n, unitDur[u][0])
	if err != nil {
		return jdur{}, err
	}
	return d.plus(s, 0)
}

func (d jdur) negated() (jdur, error) {
	if d.sec == math.MinInt64 && d.nano == 0 {
		return jdur{}, errOverflow
	}
	return durOf(-d.sec, -int64(d.nano))
}

func (d jdur) toNanos() (int64, error) {
	s, n := d.sec, int64(d.nano)
	if s < 0 {
		s++
		n -= nps
	}
	r, err := mulX(s, nps)
	if err != nil {
		return 0, err
	}
	return addX(r, n)
}

func (d jdur) String() string {
	if d.sec == 0 && d.nano == 0 {
		return "PT0S"
	}
	eff := d.sec
	if d.sec < 0 && d.nano > 0 {
		eff++
	}
	hours, minutes, secs := eff/3600, (eff%3600)/60, eff%60
	var b strings.Builder
	b.WriteString("PT")
	if hours != 0 {
		b.WriteString(strconv.FormatInt(hours, 10) + "H")
	}
	if minutes != 0 {
		b.WriteString(strconv.FormatInt(minutes, 10) + "M")
	}
	if secs == 0 && d.nano == 0 && b.Len() > 2 {
		return b.String()
	}
	if d.sec < 0 && d.nano > 0 && secs == 0 {
		b.WriteString("-0")
	} else {
		b.WriteString(strconv.FormatInt(secs, 10))
	}
	if d.nano > 0 {
		var f string
		if d.sec < 0 {
			f = strconv.FormatInt(2*nps-int64(d.nano), 10)
		} else {
			f = strconv.FormatInt(int64(d.nano)+nps, 10)
		}
		f = strings.TrimRight(f, "0")
		b.WriteString("." + f[1:])
	}
	b.WriteString("S")
	return b.String()
}

func (d jdur) cmp(e jdur) int {
	switch {
	case d.sec != e.sec:
		if d.sec < e.sec {
			return -1
		}
		return 1
	case d.nano < e.nano:
		return -1
	case d.nano > e.nano:
		return 1
	}
	return 0
}

// jper is a Period's payload.
type jper struct{ y, m, d int32 }

func (p jper) String() string {
	if p == (jper{}) {
		return "P0D"
	}
	s := "P"
	if p.y != 0 {
		s += strconv.Itoa(int(p.y)) + "Y"
	}
	if p.m != 0 {
		s += strconv.Itoa(int(p.m)) + "M"
	}
	if p.d != 0 {
		s += strconv.Itoa(int(p.d)) + "D"
	}
	return s
}

func (p jper) totalMonths() int64 { return int64(p.y)*12 + int64(p.m) }
