package vm

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// This file has java.util's TimeZone and Date, and java.sql's Date,
// Time and Timestamp, on Go's time package. Zones come from the
// system's tzdata; an ID that names none is GMT, as on the JDK. The
// calendar is proleptic Gregorian: dates before 1582-10-15 differ from
// the JDK's Julian ones.

const zoneImpl = "sun/util/calendar/ZoneInfo"

// zone is the payload of a TimeZone.
type zone struct {
	id    string
	loc   *time.Location
	fixed bool // a GMT±hh:mm zone, or one whose raw offset was set
}

// zoneAliases are the old three-letter IDs the JDK maps to regions.
var zoneAliases = map[string]string{
	"ACT": "Australia/Darwin", "AET": "Australia/Sydney", "AGT": "America/Argentina/Buenos_Aires",
	"ART": "Africa/Cairo", "AST": "America/Anchorage", "BET": "America/Sao_Paulo", "BST": "Asia/Dhaka",
	"CAT": "Africa/Harare", "CNT": "America/St_Johns", "CST": "America/Chicago", "CTT": "Asia/Shanghai",
	"EAT": "Africa/Addis_Ababa", "ECT": "Europe/Paris", "IET": "America/Indiana/Indianapolis",
	"IST": "Asia/Kolkata", "JST": "Asia/Tokyo", "MIT": "Pacific/Apia", "NET": "Asia/Yerevan",
	"NST": "Pacific/Auckland", "PLT": "Asia/Karachi", "PNT": "America/Phoenix", "PRT": "America/Puerto_Rico",
	"PST": "America/Los_Angeles", "SST": "Pacific/Guadalcanal", "VST": "Asia/Ho_Chi_Minh",
}

// customZone parses a GMT±hh[[:]mm] ID into its normalized ID and
// offset in seconds.
func customZone(id string) (string, int, bool) {
	rest, ok := strings.CutPrefix(id, "GMT")
	if !ok || rest == "" || rest[0] != '+' && rest[0] != '-' {
		return "", 0, false
	}
	neg := rest[0] == '-'
	rest = rest[1:]
	var h, m int
	if hh, mm, colon := strings.Cut(rest, ":"); colon {
		if len(hh) < 1 || len(hh) > 2 || len(mm) != 2 || !isDigits(hh) || !isDigits(mm) {
			return "", 0, false
		}
		h, _ = strconv.Atoi(hh)
		m, _ = strconv.Atoi(mm)
	} else {
		if !isDigits(rest) || len(rest) > 4 {
			return "", 0, false
		}
		switch len(rest) {
		case 1, 2:
			h, _ = strconv.Atoi(rest)
		default:
			h, _ = strconv.Atoi(rest[:len(rest)-2])
			m, _ = strconv.Atoi(rest[len(rest)-2:])
		}
	}
	if h > 23 || m > 59 {
		return "", 0, false
	}
	off := (h*60 + m) * 60
	sign := "+"
	if neg {
		off, sign = -off, "-"
	}
	return "GMT" + sign + twoDigits(h) + ":" + twoDigits(m), off, true
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// lookupZone is TimeZone.getTimeZone's lookup; ok is false for an ID
// that names no zone.
func lookupZone(id string) (zone, bool) {
	switch id {
	case "GMT", "UTC":
		return zone{id: id, loc: time.FixedZone(id, 0), fixed: true}, true
	}
	if n, off, ok := customZone(id); ok {
		return zone{id: n, loc: time.FixedZone(n, off), fixed: true}, true
	}
	name := id
	if a, ok := zoneAliases[id]; ok {
		name = a
	}
	if name == "" || name == "Local" || strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
		return zone{}, false
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return zone{}, false
	}
	return zone{id: id, loc: loc}, true
}

// systemZoneID is the ID of the environment's zone, as the JDK finds it
// on Linux.
func systemZoneID() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if i := strings.Index(tz, "zoneinfo/"); i >= 0 {
			tz = tz[i+len("zoneinfo/"):]
		}
		return tz
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	if l, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(l, "zoneinfo/"); i >= 0 {
			return l[i+len("zoneinfo/"):]
		}
	}
	return "UTC"
}

// offsets returns a zone's raw (standard) offset and whether it observes
// daylight saving time this year, in seconds.
func (z *zone) offsets() (raw int, dst bool, savings int) {
	y := time.Now().Year()
	jan := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC).In(z.loc)
	jul := time.Date(y, 7, 1, 0, 0, 0, 0, time.UTC).In(z.loc)
	_, oj := jan.Zone()
	_, ou := jul.Zone()
	switch {
	case jan.IsDST() && !jul.IsDST():
		return ou, true, oj - ou
	case jul.IsDST() && !jan.IsDST():
		return oj, true, ou - oj
	}
	_, now := time.Now().In(z.loc).Zone()
	return now, false, 0
}

// offsetAt returns the zone's offset at a UTC instant, in milliseconds.
func (z *zone) offsetAt(ms int64) int64 {
	_, off := time.UnixMilli(ms).In(z.loc).Zone()
	return int64(off) * 1000
}

// shortName is the zone's abbreviation at an instant, as the JDK writes
// it: GMT±hh:mm where tzdata has only a number.
func (z *zone) shortName(at time.Time) string {
	if z.fixed {
		if z.id == "UTC" || z.id == "GMT" {
			return z.id
		}
		_, off := at.In(z.loc).Zone()
		return gmtOffsetName(off)
	}
	name, off := at.In(z.loc).Zone()
	if name == "" || name[0] == '+' || name[0] == '-' {
		return gmtOffsetName(off)
	}
	return name
}

func gmtOffsetName(off int) string {
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	return "GMT" + sign + twoDigits(off/3600) + ":" + twoDigits(off/60%60)
}

// zoneLongNames are the English names of common abbreviations.
var zoneLongNames = map[string]string{
	"UTC": "Coordinated Universal Time", "GMT": "Greenwich Mean Time", "BST": "British Summer Time",
	"CET": "Central European Standard Time", "CEST": "Central European Summer Time",
	"EET": "Eastern European Standard Time", "EEST": "Eastern European Summer Time",
	"WET": "Western European Standard Time", "WEST": "Western European Summer Time",
	"EST": "Eastern Standard Time", "EDT": "Eastern Daylight Time",
	"CST": "Central Standard Time", "CDT": "Central Daylight Time",
	"MST": "Mountain Standard Time", "MDT": "Mountain Daylight Time",
	"PST": "Pacific Standard Time", "PDT": "Pacific Daylight Time",
	"AKST": "Alaska Standard Time", "AKDT": "Alaska Daylight Time", "HST": "Hawaii-Aleutian Standard Time",
	"JST": "Japan Standard Time", "KST": "Korean Standard Time", "IST": "India Standard Time",
	"MSK": "Moscow Standard Time",
}

// displayName is TimeZone.getDisplayName(daylight, style, locale).
func (z *zone) displayName(daylight, long bool) string {
	at := time.Now()
	if daylight {
		y := at.Year()
		for _, m := range []time.Month{time.January, time.July} {
			if c := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC); c.In(z.loc).IsDST() {
				at = c
			}
		}
	} else {
		y := at.Year()
		for _, m := range []time.Month{time.July, time.January} {
			if c := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC); !c.In(z.loc).IsDST() {
				at = c
			}
		}
	}
	s := z.shortName(at)
	if long {
		if n, ok := zoneLongNames[s]; ok {
			return n
		}
	}
	return s
}

// availableZoneIDs lists the system's tzdata zones and the JDK's
// aliases, sorted.
func availableZoneIDs() []string {
	ids := map[string]bool{"GMT": true, "UTC": true}
	for a := range zoneAliases {
		ids[a] = true
	}
	root := "/usr/share/zoneinfo"
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if rel == "posix" || rel == "right" {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == "posixrules" || rel == "localtime" || rel == "Factory" || strings.ContainsAny(rel, ".") ||
			rel[0] < 'A' || rel[0] > 'Z' {
			return nil
		}
		ids[filepath.ToSlash(rel)] = true
		return nil
	})
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// newZone makes a TimeZone object.
func (t *Thread) newZone(z zone) *Object {
	return t.vm.newGo(zoneImpl, &z)
}

// zoneOf returns a TimeZone argument's payload.
func (t *Thread) zoneOf(o *Object) (*zone, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	if z, ok := o.native.(*zone); ok {
		return z, nil
	}
	v, exc := t.vcall(o, "getID", "()Ljava/lang/String;")
	if exc != nil {
		return nil, exc
	}
	z, _ := lookupZone(GoString(v.R))
	if z.loc == nil {
		z, _ = lookupZone("GMT")
	}
	return &z, nil
}

// defaultZone returns the default TimeZone object, which callers must
// not change.
func (t *Thread) defaultZone() *Object {
	vm := t.vm
	vm.libMu.Lock()
	defer vm.libMu.Unlock()
	if vm.zone == nil {
		z, ok := lookupZone(systemZoneID())
		if !ok {
			z, _ = lookupZone("GMT")
		}
		vm.zone = t.newZone(z)
	}
	return vm.zone
}

func (t *Thread) defaultZoneInfo() *zone { return t.defaultZone().native.(*zone) }

// jdate is the payload of a Date: its milliseconds, and a Timestamp's
// nanoseconds within its second.
type jdate struct {
	ms    int64
	nanos int32
}

func dateOf(o *Object) jdate {
	d, _ := o.native.(jdate)
	return d
}

// newDate makes a java.util.Date (or subclass) of milliseconds.
func (t *Thread) newDate(class string, ms int64) *Object {
	o := t.vm.alloc(t.vm.mustLoad(class))
	o.native = timestampOf(ms)
	return o
}

// timestampOf is a jdate of milliseconds, its nanos the milliseconds'
// part of a second.
func timestampOf(ms int64) jdate {
	return jdate{ms: ms, nanos: int32(floorMod(ms, 1000)) * 1_000_000}
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && (a < 0) != (b < 0) {
		q--
	}
	return q
}

func floorMod(a, b int64) int64 { return a - floorDiv(a, b)*b }

// daysFromCivil is the epoch day of a proleptic Gregorian date, month
// 1-12 (others normalized), day any.
func daysFromCivil(y, m, d int64) int64 {
	y += floorDiv(m-1, 12)
	m = floorMod(m-1, 12) + 1
	if m <= 2 {
		y--
	}
	era := floorDiv(y, 400)
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + 1 - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468 + d - 1
}

// civilFromDays is daysFromCivil's inverse: year, month 1-12, day.
func civilFromDays(z int64) (int64, int64, int64) {
	z += 719468
	era := floorDiv(z, 146097)
	doe := z - era*146097
	yoe := (doe - doe/1460 + doe/36524 - doe/146096) / 365
	y := yoe + era*400
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp + 3
	if m > 12 {
		m -= 12
	}
	if m <= 2 {
		y++
	}
	return y, m, d
}

// localFields splits an instant into local date and time fields in a
// zone.
type localTime struct {
	y, mon, d, h, min, s, ms, dow int64 // mon 1-12, dow 1 (Sunday)-7
	off                           int64 // the zone's offset, ms
}

func localOf(z *zone, ms int64) localTime {
	off := z.offsetAt(ms)
	local := ms + off
	days := floorDiv(local, 86_400_000)
	tod := floorMod(local, 86_400_000)
	y, m, d := civilFromDays(days)
	return localTime{y: y, mon: m, d: d, h: tod / 3_600_000, min: tod / 60_000 % 60, s: tod / 1000 % 60, ms: tod % 1000,
		dow: floorMod(days+4, 7) + 1, off: off}
}

// utcOf converts local milliseconds to UTC in a zone, taking the
// standard offset across a gap as the JDK does.
func utcOf(z *zone, local int64) int64 {
	off := z.offsetAt(local - z.offsetAt(local))
	if o2 := z.offsetAt(local - off); o2 != off {
		off = o2
	}
	return local - off
}

var weekdayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
var monthNames = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// dateString is Date.toString in a zone.
func dateString(z *zone, ms int64) string {
	l := localOf(z, ms)
	return weekdayNames[l.dow-1][:3] + " " + monthNames[l.mon-1][:3] + " " + twoDigits(int(l.d)) + " " +
		twoDigits(int(l.h)) + ":" + twoDigits(int(l.min)) + ":" + twoDigits(int(l.s)) + " " +
		z.shortName(time.UnixMilli(ms)) + " " + strconv.FormatInt(l.y, 10)
}

func pad(n int64, w int) string {
	s := strconv.FormatInt(n, 10)
	neg := n < 0
	if neg {
		s = s[1:]
	}
	for len(s) < w {
		s = "0" + s
	}
	if neg {
		s = "-" + s
	}
	return s
}

func init() {
	const tz = "java/util/TimeZone"
	const tzD = "Ljava/util/TimeZone;"
	const s = "Ljava/lang/String;"
	zo := func(a []Value) *zone { return a[0].R.native.(*zone) }
	defGoClass(zoneImpl, tz, nil,
		"getOffset(IIIIII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := zo(a)
			y := int64(a[2].I())
			if a[1].I() == 0 {
				y = 1 - y
			}
			local := daysFromCivil(y, int64(a[3].I())+1, int64(a[4].I()))*86_400_000 + int64(a[6].I())
			raw, _, _ := z.offsets()
			return Int(int32(z.offsetAt(local - int64(raw)*1000))), nil
		}),
		"setRawOffset(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			z := zo(a)
			z.loc = time.FixedZone(z.id, int(a[1].I()/1000))
			z.fixed = true
			return void, nil
		}),
		"getRawOffset()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			raw, _, _ := zo(a).offsets()
			return Int(int32(raw * 1000)), nil
		}),
		"useDaylightTime()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, dst, _ := zo(a).offsets()
			return Bool(dst), nil
		}),
		"inDaylightTime(Ljava/util/Date;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Bool(time.UnixMilli(dateOf(a[1].R).ms).In(zo(a).loc).IsDST()), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == a[0].R {
				return Bool(true), nil
			}
			if a[1].R == nil {
				return Bool(false), nil
			}
			o, ok := a[1].R.native.(*zone)
			return Bool(ok && o.id == zo(a).id && o.loc.String() == zo(a).loc.String()), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			raw, _, _ := zo(a).offsets()
			return Int(int32(raw*1000) ^ javaStringHash(zo(a).id)), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := zo(a)
			raw, dst, sav := z.offsets()
			return t.str("sun.util.calendar.ZoneInfo[id=\"" + z.id + "\",offset=" + strconv.Itoa(raw*1000) +
				",dstSavings=" + strconv.Itoa(sav*1000) + ",useDaylight=" + strconv.FormatBool(dst) +
				",transitions=0,lastRule=null]"), nil
		}),
	)
	reg(tz,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"getOffset(J)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return Int(int32(z.offsetAt(a[1].J()))), nil
		}),
		"getID()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			if z, ok := a[0].R.native.(*zone); ok {
				return t.str(z.id), nil
			}
			return Value{}, nil
		}),
		"setID("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if z, ok := a[0].R.native.(*zone); ok {
				z.id = jstr(a[1])
			} else {
				a[0].R.native = &zone{id: jstr(a[1]), loc: time.UTC, fixed: true}
			}
			return void, nil
		}),
		"getDisplayName()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return t.str(z.displayName(false, true)), nil
		}),
		"getDisplayName(Ljava/util/Locale;)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return t.str(z.displayName(false, true)), nil
		}),
		"getDisplayName(ZI)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			if a[2].I() != 0 && a[2].I() != 1 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Illegal style: "+itoa(a[2].I()))
			}
			return t.str(z.displayName(a[1].Z(), a[2].I() == 1)), nil
		}),
		"getDisplayName(ZILjava/util/Locale;)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			if a[2].I() != 0 && a[2].I() != 1 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Illegal style: "+itoa(a[2].I()))
			}
			return t.str(z.displayName(a[1].Z(), a[2].I() == 1)), nil
		}),
		"getDSTSavings()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			_, _, sav := z.offsets()
			return Int(int32(sav * 1000)), nil
		}),
		"observesDaylightTime()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			_, dst, _ := z.offsets()
			return Bool(dst), nil
		}),
		"getTimeZone("+s+")"+tzD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			z, ok := lookupZone(jstr(a[0]))
			if !ok {
				z, _ = lookupZone("GMT")
			}
			return Ref(t.newZone(z)), nil
		}),
		"getAvailableIDs()[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ids := availableZoneIDs()
			cs := make([][]uint16, len(ids))
			for i, id := range ids {
				cs[i] = toUTF16(id)
			}
			return t.stringArray(cs), nil
		}),
		"getAvailableIDs(I)[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var cs [][]uint16
			for _, id := range availableZoneIDs() {
				if z, ok := lookupZone(id); ok {
					if raw, _, _ := z.offsets(); int32(raw*1000) == a[0].I() {
						cs = append(cs, toUTF16(id))
					}
				}
			}
			return t.stringArray(cs), nil
		}),
		"getDefault()"+tzD, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := *t.defaultZoneInfo()
			return Ref(t.newZone(z)), nil
		}),
		"setDefault("+tzD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			var o *Object
			if a[0].R != nil {
				z, exc := t.zoneOf(a[0].R)
				if exc != nil {
					return void, exc
				}
				o = t.newZone(*z)
			}
			t.vm.libMu.Lock()
			t.vm.zone = o
			t.vm.libMu.Unlock()
			return void, nil
		}),
		"hasSameRules("+tzD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			x, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			y, exc := t.zoneOf(a[1].R)
			if exc != nil {
				return Value{}, exc
			}
			rx, _, _ := x.offsets()
			ry, _, _ := y.offsets()
			if x.fixed || y.fixed {
				return Bool(x.fixed && y.fixed && rx == ry), nil
			}
			return Bool(x.loc.String() == y.loc.String() || rx == ry && zoneAliases[x.id] == y.loc.String()), nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			z, exc := t.zoneOf(a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(t.newZone(*z)), nil
		}),
	)

	// java.util.Date.
	const date = "java/util/Date"
	const dateD = "Ljava/util/Date;"
	ms := func(a []Value) int64 { return dateOf(a[0].R).ms }
	setMs := func(o *Object, v int64) { o.native = timestampOf(v) }
	local := func(t *Thread, a []Value) localTime { return localOf(t.defaultZoneInfo(), ms(a)) }
	fromLocal := func(t *Thread, y, mon, d, h, min, sec int64) int64 {
		return utcOf(t.defaultZoneInfo(), daysFromCivil(y, mon, d)*86_400_000+((h*60+min)*60+sec)*1000)
	}
	setLocal := func(f func(l *localTime, v int64)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			l := local(t, a)
			f(&l, int64(a[1].I()))
			setMs(a[0].R, fromLocal(t, l.y, l.mon, l.d, l.h, l.min, l.s)+l.ms)
			return void, nil
		})
	}
	getLocal := func(f func(l localTime) int64) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(f(local(t, a)))), nil })
	}
	ymd := func(n int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			var v [6]int64
			for i := 0; i < n; i++ {
				v[i] = int64(a[i+1].I())
			}
			setMs(a[0].R, fromLocal(t, v[0]+1900, v[1]+1, v[2], v[3], v[4], v[5]))
			return void, nil
		})
	}
	reg(date,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, time.Now().UnixMilli()); return void, nil }),
		"<init>(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"<init>(III)V", ymd(3),
		"<init>(IIIII)V", ymd(5),
		"<init>(IIIIII)V", ymd(6),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
		"UTC(IIIIII)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := func(i int) int64 { return int64(a[i].I()) }
			return Long(daysFromCivil(v(0)+1900, v(1)+1, v(2))*86_400_000 + ((v(3)*60+v(4))*60+v(5))*1000), nil
		}),
		"getYear()I", getLocal(func(l localTime) int64 { return l.y - 1900 }),
		"setYear(I)V", setLocal(func(l *localTime, v int64) { l.y = v + 1900 }),
		"getMonth()I", getLocal(func(l localTime) int64 { return l.mon - 1 }),
		"setMonth(I)V", setLocal(func(l *localTime, v int64) { l.mon = v + 1 }),
		"getDate()I", getLocal(func(l localTime) int64 { return l.d }),
		"setDate(I)V", setLocal(func(l *localTime, v int64) { l.d = v }),
		"getDay()I", getLocal(func(l localTime) int64 { return l.dow - 1 }),
		"getHours()I", getLocal(func(l localTime) int64 { return l.h }),
		"setHours(I)V", setLocal(func(l *localTime, v int64) { l.h = v }),
		"getMinutes()I", getLocal(func(l localTime) int64 { return l.min }),
		"setMinutes(I)V", setLocal(func(l *localTime, v int64) { l.min = v }),
		"getSeconds()I", getLocal(func(l localTime) int64 { return l.s }),
		"setSeconds(I)V", setLocal(func(l *localTime, v int64) { l.s = v }),
		"getTime()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(ms(a)), nil }),
		"setTime(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"before("+dateD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.vcall(a[1].R, "getTime", "()J")
			return Bool(ms(a) < o.J()), exc
		}),
		"after("+dateD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.vcall(a[1].R, "getTime", "()J")
			return Bool(ms(a) > o.J()), exc
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(date) {
				return Bool(false), nil
			}
			x, exc := t.vcall(a[0].R, "getTime", "()J")
			if exc != nil {
				return Value{}, exc
			}
			y, exc := t.vcall(a[1].R, "getTime", "()J")
			return Bool(x.J() == y.J()), exc
		}),
		"compareTo("+dateD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			x, y := ms(a), dateOf(a[1].R).ms
			return Int(cmp3(x < y, x > y)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "getTime", "()J")
			return Int(int32(v.J()) ^ int32(v.J()>>32)), exc
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(dateString(t.defaultZoneInfo(), ms(a))), nil
		}),
		"toLocaleString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			z := t.defaultZoneInfo()
			f := &dateFormat{pattern: datePatterns[2] + ", " + timePatterns[2], loc: t.defaultLocale()}
			return t.str(f.format(z, ms(a))), nil
		}),
		"toGMTString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := localOf(&zone{id: "GMT", loc: time.UTC, fixed: true}, ms(a))
			return t.str(strconv.FormatInt(l.d, 10) + " " + monthNames[l.mon-1][:3] + " " + strconv.FormatInt(l.y, 10) + " " +
				twoDigits(int(l.h)) + ":" + twoDigits(int(l.min)) + ":" + twoDigits(int(l.s)) + " GMT"), nil
		}),
		"getTimezoneOffset()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(-local(t, a).off / 60_000)), nil
		}),
	)

	// java.sql's Date, Time and Timestamp.
	reg("java/sql/Date",
		"<init>(III)V", ymd(3),
		"<init>(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"setTime(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"valueOf("+s+")Ljava/sql/Date;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			p := strings.Split(jstr(a[0]), "-")
			bad := len(p) != 3 || len(p[0]) != 4 || len(p[1]) < 1 || len(p[1]) > 2 || len(p[2]) < 1 || len(p[2]) > 2 ||
				!isDigits(p[0]) || !isDigits(p[1]) || !isDigits(p[2])
			var v [3]int64
			if !bad {
				for i := range p {
					v[i], _ = strconv.ParseInt(p[i], 10, 64)
				}
				bad = v[1] < 1 || v[1] > 12 || v[2] < 1 || v[2] > 31
			}
			if bad {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			return Ref(t.newDate("java/sql/Date", fromLocal(t, v[0], v[1], v[2], 0, 0, 0))), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := local(t, a)
			return t.str(pad(l.y, 4) + "-" + twoDigits(int(l.mon)) + "-" + twoDigits(int(l.d))), nil
		}),
	)
	unsupported := nat(func(t *Thread, a []Value) (Value, *Object) {
		return Value{}, t.throwNew("java/lang/IllegalArgumentException", "")
	})
	for _, k := range []string{"getHours()I", "getMinutes()I", "getSeconds()I", "setHours(I)V", "setMinutes(I)V", "setSeconds(I)V"} {
		reg("java/sql/Date", k, unsupported)
	}
	for _, k := range []string{"getYear()I", "getMonth()I", "getDay()I", "getDate()I", "setYear(I)V", "setMonth(I)V", "setDate(I)V"} {
		reg("java/sql/Time", k, unsupported)
	}
	reg("java/sql/Time",
		"<init>(III)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			setMs(a[0].R, fromLocal(t, 1970, 1, 1, int64(a[1].I()), int64(a[2].I()), int64(a[3].I())))
			return void, nil
		}),
		"<init>(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"setTime(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"valueOf("+s+")Ljava/sql/Time;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			p := strings.Split(jstr(a[0]), ":")
			if len(p) != 3 || !isDigits(p[0]) || !isDigits(p[1]) || !isDigits(p[2]) {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			var v [3]int64
			for i := range p {
				v[i], _ = strconv.ParseInt(p[i], 10, 64)
			}
			return Ref(t.newDate("java/sql/Time", fromLocal(t, 1970, 1, 1, v[0], v[1], v[2]))), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := local(t, a)
			return t.str(twoDigits(int(l.h)) + ":" + twoDigits(int(l.min)) + ":" + twoDigits(int(l.s))), nil
		}),
	)
	const ts = "java/sql/Timestamp"
	const tsD = "Ljava/sql/Timestamp;"
	tsCmp := func(x, y jdate) int32 {
		xs, ys := floorDiv(x.ms, 1000), floorDiv(y.ms, 1000)
		if xs != ys {
			return cmp3(xs < ys, xs > ys)
		}
		return cmp3(x.nanos < y.nanos, x.nanos > y.nanos)
	}
	reg(ts,
		"<init>(IIIIIII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := func(i int) int64 { return int64(a[i].I()) }
			if v(7) < 0 || v(7) > 999_999_999 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "nanos > 999999999 or < 0")
			}
			sec := fromLocal(t, v(1)+1900, v(2)+1, v(3), v(4), v(5), v(6))
			a[0].R.native = jdate{ms: sec + v(7)/1_000_000, nanos: int32(v(7))}
			return void, nil
		}),
		"<init>(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"setTime(J)V", nat(func(t *Thread, a []Value) (Value, *Object) { setMs(a[0].R, a[1].J()); return void, nil }),
		"getTime()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(ms(a)), nil }),
		"getNanos()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(dateOf(a[0].R).nanos), nil }),
		"setNanos(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].I()
			if n < 0 || n > 999_999_999 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "nanos > 999999999 or < 0")
			}
			d := dateOf(a[0].R)
			a[0].R.native = jdate{ms: floorDiv(d.ms, 1000)*1000 + int64(n/1_000_000), nanos: n}
			return void, nil
		}),
		"valueOf("+s+")"+tsD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "null string")
			}
			const msg = "Timestamp format must be yyyy-mm-dd hh:mm:ss[.fffffffff]"
			str := strings.TrimSpace(jstr(a[0]))
			d, tm, ok := strings.Cut(str, " ")
			dp := strings.Split(d, "-")
			if !ok || len(dp) != 3 || len(dp[0]) != 4 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", msg)
			}
			frac := ""
			if i := strings.IndexByte(tm, '.'); i >= 0 {
				tm, frac = tm[:i], tm[i+1:]
			}
			tp := strings.Split(tm, ":")
			if len(tp) != 3 || len(frac) > 9 || frac != "" && !isDigits(frac) {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", msg)
			}
			var v [6]int64
			for i, p := range append(dp, tp...) {
				if !isDigits(p) {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException", msg)
				}
				v[i], _ = strconv.ParseInt(p, 10, 64)
			}
			if v[1] < 1 || v[1] > 12 || v[2] < 1 || v[2] > 31 {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", msg)
			}
			var nanos int64
			if frac != "" {
				nanos, _ = strconv.ParseInt((frac + "000000000")[:9], 10, 64)
			}
			sec := fromLocal(t, v[0], v[1], v[2], v[3], v[4], v[5])
			o := t.vm.alloc(t.vm.mustLoad(ts))
			o.native = jdate{ms: sec + nanos/1_000_000, nanos: int32(nanos)}
			return Ref(o), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			l := local(t, a)
			n := strings.TrimRight(pad(int64(dateOf(a[0].R).nanos), 9), "0")
			if n == "" {
				n = "0"
			}
			return t.str(pad(l.y, 4) + "-" + twoDigits(int(l.mon)) + "-" + twoDigits(int(l.d)) + " " +
				twoDigits(int(l.h)) + ":" + twoDigits(int(l.min)) + ":" + twoDigits(int(l.s)) + "." + n), nil
		}),
		"equals("+tsD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			return Bool(tsCmp(dateOf(a[0].R), dateOf(a[1].R)) == 0), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || !a[1].R.class.isSubclassOfName(ts) {
				return Bool(false), nil
			}
			return Bool(tsCmp(dateOf(a[0].R), dateOf(a[1].R)) == 0), nil
		}),
		"before("+tsD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Bool(tsCmp(dateOf(a[0].R), dateOf(a[1].R)) < 0), nil
		}),
		"after("+tsD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Bool(tsCmp(dateOf(a[0].R), dateOf(a[1].R)) > 0), nil
		}),
		"compareTo("+tsD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Int(tsCmp(dateOf(a[0].R), dateOf(a[1].R))), nil
		}),
		"compareTo("+dateD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			o := dateOf(a[1].R)
			if !a[1].R.class.isSubclassOfName(ts) {
				o = timestampOf(o.ms)
			}
			return Int(tsCmp(dateOf(a[0].R), o)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := ms(a)
			return Int(int32(v) ^ int32(v>>32)), nil
		}),
	)
}

func (z *zone) clone() any { c := *z; return &c }
