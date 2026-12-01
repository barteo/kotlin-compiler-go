package vm

import (
	"strconv"
	"strings"
	"time"
	"unicode"
)

// This file has java.text's Format, DateFormat, SimpleDateFormat,
// FieldPosition, ParsePosition and ParseException. Names are English
// whatever the locale, and the styles' patterns are CLDR's for en_US.

// datePatterns and timePatterns are DateFormat's FULL, LONG, MEDIUM and
// SHORT patterns.
var (
	datePatterns = [4]string{"EEEE, MMMM d, y", "MMMM d, y", "MMM d, y", "M/d/yy"}
	timePatterns = [4]string{"h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "h:mm a"}
)

const patternLetters = "GyMdkHmsSEDFwWahKzZYuXL"

// fmtItem is a compiled pattern's field (letter != 0) or literal text.
type fmtItem struct {
	letter byte
	count  int
	lit    string
}

// dateFormat is a SimpleDateFormat's payload.
type dateFormat struct {
	pattern      string
	items        []fmtItem
	loc          locale
	centuryStart int64 // the two-digit year window's start, ms
	centuryYear  int64 // its year
}

func (f *dateFormat) clone() any { c := *f; return &c }

// compilePattern splits a pattern, or returns the IAE message.
func compilePattern(p string) ([]fmtItem, string) {
	var items []fmtItem
	rs := []rune(p)
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			items = append(items, fmtItem{lit: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case r == '\'':
			if i+1 < len(rs) && rs[i+1] == '\'' {
				lit.WriteRune('\'')
				i++
				continue
			}
			j := i + 1
			for {
				if j >= len(rs) {
					return nil, "Unterminated quote"
				}
				if rs[j] == '\'' {
					if j+1 < len(rs) && rs[j+1] == '\'' {
						lit.WriteRune('\'')
						j += 2
						continue
					}
					break
				}
				lit.WriteRune(rs[j])
				j++
			}
			i = j
		case r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'):
			if !strings.ContainsRune(patternLetters, r) {
				return nil, "Illegal pattern character '" + string(r) + "'"
			}
			n := 1
			for i+1 < len(rs) && rs[i+1] == r {
				n++
				i++
			}
			if r == 'X' && n > 3 {
				return nil, "invalid ISO 8601 format: length=" + strconv.Itoa(n)
			}
			flush()
			items = append(items, fmtItem{letter: byte(r), count: n})
		default:
			lit.WriteRune(r)
		}
	}
	flush()
	return items, ""
}

func newDateFormat(pattern string, l locale) (*dateFormat, string) {
	items, msg := compilePattern(pattern)
	if msg != "" {
		return nil, msg
	}
	start := time.Now().AddDate(-80, 0, 0)
	return &dateFormat{pattern: pattern, items: items, loc: l, centuryStart: start.UnixMilli(), centuryYear: int64(start.Year())}, ""
}

// format formats an instant in a zone, with the locale's week rules.
func (f *dateFormat) format(z *zone, ms int64) string {
	if f.items == nil {
		f.items, _ = compilePattern(f.pattern)
	}
	return f.formatCal(newJcal(*z, f.loc, ms), ms)
}

// zoneName is a zone's name at an instant, long or short.
func zoneName(z *zone, ms int64, long bool) string {
	s := z.shortName(time.UnixMilli(ms))
	if long {
		if n, ok := zoneLongNames[s]; ok {
			return n
		}
	}
	return s
}

// formatCal formats an instant with a calendar's zone and week rules.
func (f *dateFormat) formatCal(cal *jcal, ms int64) string {
	c := *cal
	c.setMillis(ms)
	fl := &c.fields
	var sb strings.Builder
	for _, it := range f.items {
		if it.letter == 0 {
			sb.WriteString(it.lit)
			continue
		}
		n := it.count
		num := func(v int32) { sb.WriteString(pad(int64(v), n)) }
		switch it.letter {
		case 'G':
			sb.WriteString(eraNames[fl[calEra]])
		case 'y', 'Y':
			y := int64(fl[calYear])
			if it.letter == 'Y' {
				l := localOf(&c.zone, ms)
				_, y = c.weekOfYear(l.y, daysFromCivil(l.y, l.mon, l.d))
				if y <= 0 {
					y = 1 - y
				}
			}
			if n == 2 {
				sb.WriteString(pad(y%100, 2))
			} else {
				sb.WriteString(pad(y, n))
			}
		case 'M', 'L':
			m := fl[calMonth]
			switch {
			case n >= 4:
				sb.WriteString(monthNames[m])
			case n == 3:
				sb.WriteString(monthNames[m][:3])
			default:
				num(m + 1)
			}
		case 'd':
			num(fl[calDate])
		case 'k':
			h := fl[calHourOfDay]
			if h == 0 {
				h = 24
			}
			num(h)
		case 'H':
			num(fl[calHourOfDay])
		case 'm':
			num(fl[calMinute])
		case 's':
			num(fl[calSecond])
		case 'S':
			num(fl[calMillisecond])
		case 'E':
			d := weekdayNames[fl[calDayOfWeek]-1]
			if n < 4 {
				d = d[:3]
			}
			sb.WriteString(d)
		case 'u':
			d := fl[calDayOfWeek] - 1
			if d == 0 {
				d = 7
			}
			num(d)
		case 'D':
			num(fl[calDayOfYear])
		case 'F':
			num(fl[calDayOfWeekInMonth])
		case 'w':
			num(fl[calWeekOfYear])
		case 'W':
			num(fl[calWeekOfMonth])
		case 'a':
			sb.WriteString(ampmNames[fl[calAmPm]])
		case 'h':
			h := fl[calHour]
			if h == 0 {
				h = 12
			}
			num(h)
		case 'K':
			num(fl[calHour])
		case 'z':
			sb.WriteString(zoneName(&c.zone, ms, n >= 4))
		case 'Z', 'X':
			off := (fl[calZoneOffset] + fl[calDstOffset]) / 60_000
			if it.letter == 'X' && off == 0 {
				sb.WriteByte('Z')
				break
			}
			if off < 0 {
				sb.WriteByte('-')
				off = -off
			} else {
				sb.WriteByte('+')
			}
			sb.WriteString(twoDigits(int(off / 60)))
			if it.letter == 'X' && n == 1 {
				break
			}
			if it.letter == 'X' && n == 3 {
				sb.WriteByte(':')
			}
			sb.WriteString(twoDigits(int(off % 60)))
		}
	}
	return sb.String()
}

func isNumericItem(it fmtItem) bool {
	if it.letter == 0 {
		return false
	}
	switch it.letter {
	case 'G', 'E', 'a', 'z', 'Z', 'X':
		return false
	case 'M', 'L':
		return it.count <= 2
	}
	return true
}

// matchName matches the longest of names at s[i:], case-insensitively,
// returning its index and length.
func matchName(s []rune, i int, names []string) (int, int) {
	best, bestLen := -1, 0
	for k, n := range names {
		nr := []rune(n)
		if n == "" || len(nr) <= bestLen || i+len(nr) > len(s) {
			continue
		}
		if strings.EqualFold(string(s[i:i+len(nr)]), n) {
			best, bestLen = k, len(nr)
		}
	}
	return best, bestLen
}

// zoneAbbrevs are offsets in minutes of zone names a pattern's z parses,
// and whether they're daylight time.
var zoneAbbrevs = map[string]struct {
	off int
	dst bool
}{
	"UTC": {0, false}, "GMT": {0, false}, "Coordinated Universal Time": {0, false}, "Greenwich Mean Time": {0, false},
	"EST": {-300, false}, "EDT": {-300, true}, "CST": {-360, false}, "CDT": {-360, true},
	"MST": {-420, false}, "MDT": {-420, true}, "PST": {-480, false}, "PDT": {-480, true},
	"Eastern Standard Time": {-300, false}, "Eastern Daylight Time": {-300, true},
	"Central Standard Time": {-360, false}, "Central Daylight Time": {-360, true},
	"Mountain Standard Time": {-420, false}, "Mountain Daylight Time": {-420, true},
	"Pacific Standard Time": {-480, false}, "Pacific Daylight Time": {-480, true},
	"CET": {60, false}, "CEST": {60, true}, "Central European Standard Time": {60, false},
	"Central European Summer Time": {60, true}, "EET": {120, false}, "EEST": {120, true},
	"WET": {0, false}, "WEST": {0, true}, "BST": {0, true}, "JST": {540, false}, "IST": {330, false},
}

// parseOffset parses ±hh[[:]mm] at s[i:]: the offset in minutes and the
// end, or end < 0.
func parseOffset(s []rune, i int, colon int) (int, int) {
	if i >= len(s) || s[i] != '+' && s[i] != '-' {
		return 0, -1
	}
	neg := s[i] == '-'
	j := i + 1
	digits := func(n int) (int, bool) {
		if j+n > len(s) {
			return 0, false
		}
		v := 0
		for k := 0; k < n; k++ {
			if s[j+k] < '0' || s[j+k] > '9' {
				return 0, false
			}
			v = v*10 + int(s[j+k]-'0')
		}
		j += n
		return v, true
	}
	var h int
	var ok bool
	if h, ok = digits(2); !ok {
		j = i + 1
		if h, ok = digits(1); !ok {
			return 0, -1
		}
	}
	m := 0
	switch {
	case colon != 0 && j < len(s) && s[j] == ':':
		j++
		if m, ok = digits(2); !ok {
			return 0, -1
		}
	case colon != 1:
		save := j
		if m, ok = digits(2); !ok {
			j, m = save, 0
		}
	}
	if h > 23 || m > 59 {
		return 0, -1
	}
	off := h*60 + m
	if neg {
		off = -off
	}
	return off, j
}

// parse parses s from index i into a calendar: the instant, and the new
// index or, on failure, -1 and the error index.
func (f *dateFormat) parse(t *Thread, cal *jcal, str string, start int) (int64, int, int, *Object) {
	s := []rune(str)
	// The indexes are UTF-16 ones; dates are almost always BMP text.
	i := start
	c := *cal
	c.clear()
	type setting struct {
		f int
		v int32
	}
	var sets []setting
	set := func(fl int, v int64) { sets = append(sets, setting{fl, int32(v)}) }
	ambiguousYear := false
	var yearVal int64
	for k, it := range f.items {
		if it.letter == 0 {
			lr := []rune(it.lit)
			for _, r := range lr {
				if i < len(s) && s[i] == r {
					i++
					continue
				}
				if unicode.IsSpace(r) && i < len(s) && unicode.IsSpace(s[i]) {
					i++
					continue
				}
				return 0, -1, i, nil
			}
			continue
		}
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return 0, -1, i, nil
		}
		fieldStart := i
		readNum := func() (int64, bool) {
			limit := len(s)
			if k+1 < len(f.items) && isNumericItem(f.items[k+1]) {
				limit = min(len(s), i+it.count)
			}
			neg := false
			if (s[i] == '-') && i+1 < limit && unicode.IsDigit(s[i+1]) && (it.letter == 'y' || it.letter == 'Y') {
				neg = true
				i++
			}
			j := i
			var v int64
			for j < limit && s[j] >= '0' && s[j] <= '9' {
				v = v*10 + int64(s[j]-'0')
				j++
			}
			if j == i {
				return 0, false
			}
			i = j
			if neg {
				v = -v
			}
			return v, true
		}
		switch it.letter {
		case 'G':
			idx, n := matchName(s, i, eraNames)
			if idx < 0 {
				return 0, -1, i, nil
			}
			i += n
			set(calEra, int64(idx))
		case 'M', 'L':
			if it.count >= 3 {
				names := append(append([]string{}, monthNames...), calDisplayNames(calMonth, 1)...)
				idx, n := matchName(s, i, names)
				if idx < 0 {
					return 0, -1, fieldStart, nil
				}
				i += n
				set(calMonth, int64(idx%12))
				break
			}
			v, ok := readNum()
			if !ok {
				return 0, -1, fieldStart, nil
			}
			set(calMonth, v-1)
		case 'E':
			names := append(append([]string{}, weekdayNames...), calDisplayNames(calDayOfWeek, 1)[1:]...)
			idx, n := matchName(s, i, names)
			if idx < 0 {
				return 0, -1, fieldStart, nil
			}
			i += n
			set(calDayOfWeek, int64(idx%7+1))
		case 'a':
			idx, n := matchName(s, i, ampmNames)
			if idx < 0 {
				return 0, -1, fieldStart, nil
			}
			i += n
			set(calAmPm, int64(idx))
		case 'z', 'Z', 'X':
			if it.letter == 'X' && s[i] == 'Z' {
				i++
				set(calZoneOffset, 0)
				set(calDstOffset, 0)
				break
			}
			if s[i] == '+' || s[i] == '-' {
				colon := 2
				if it.letter == 'X' {
					colon = map[int]int{1: 1, 2: 1, 3: 2}[it.count]
					if it.count == 3 {
						colon = 2
					}
				}
				off, end := parseOffset(s, i, colon)
				if end < 0 {
					return 0, -1, fieldStart, nil
				}
				i = end
				set(calZoneOffset, int64(off)*60_000)
				set(calDstOffset, 0)
				break
			}
			if it.letter == 'X' {
				return 0, -1, fieldStart, nil
			}
			if j := i + 3; j <= len(s) && (string(s[i:j]) == "GMT" || string(s[i:j]) == "UTC") {
				if off, end := parseOffset(s, j, 2); end >= 0 {
					i = end
					set(calZoneOffset, int64(off)*60_000)
					set(calDstOffset, 0)
					break
				}
			}
			names := make([]string, 0, len(zoneAbbrevs)+4)
			for n := range zoneAbbrevs {
				names = append(names, n)
			}
			own := []string{zoneName(&c.zone, time.Now().UnixMilli(), false), zoneName(&c.zone, time.Now().UnixMilli(), true),
				c.zone.displayName(true, false), c.zone.displayName(true, true), c.zone.id}
			names = append(names, own...)
			idx, n := matchName(s, i, names)
			if idx < 0 {
				return 0, -1, fieldStart, nil
			}
			i += n
			if idx >= len(names)-len(own) {
				// The calendar's own zone: its rules decide the offset.
				break
			}
			za := zoneAbbrevs[names[idx]]
			set(calZoneOffset, int64(za.off)*60_000)
			if za.dst {
				set(calDstOffset, hourMs)
			} else {
				set(calDstOffset, 0)
			}
		default:
			v, ok := readNum()
			if !ok {
				return 0, -1, fieldStart, nil
			}
			switch it.letter {
			case 'y', 'Y':
				if it.count <= 2 && i-fieldStart == 2 && unicode.IsDigit(s[fieldStart]) && unicode.IsDigit(s[fieldStart+1]) {
					amb := f.centuryYear % 100
					ambiguousYear = v == amb
					v += f.centuryYear / 100 * 100
					if v-f.centuryYear/100*100 < amb {
						v += 100
					}
				}
				yearVal = v
				set(calYear, v)
			case 'd':
				set(calDate, v)
			case 'k':
				if v == 24 {
					v = 0
				}
				set(calHourOfDay, v)
			case 'H':
				set(calHourOfDay, v)
			case 'm':
				set(calMinute, v)
			case 's':
				set(calSecond, v)
			case 'S':
				set(calMillisecond, v)
			case 'u':
				set(calDayOfWeek, v%7+1)
			case 'D':
				set(calDayOfYear, v)
			case 'F':
				set(calDayOfWeekInMonth, v)
			case 'w':
				set(calWeekOfYear, v)
			case 'W':
				set(calWeekOfMonth, v)
			case 'h':
				if v == 12 {
					v = 0
				}
				set(calHour, v)
			case 'K':
				set(calHour, v)
			}
		}
	}
	apply := func() *Object {
		c.clear()
		for _, st := range sets {
			c.set(st.f, st.v)
		}
		return c.computeTime(t)
	}
	if exc := apply(); exc != nil {
		if exc.class.isSubclassOfName("java/lang/IllegalArgumentException") {
			return 0, -1, i, nil
		}
		return 0, -1, i, exc
	}
	if ambiguousYear && c.ms < f.centuryStart {
		for k := range sets {
			if sets[k].f == calYear {
				sets[k].v = int32(yearVal + 100)
			}
		}
		if exc := apply(); exc != nil {
			return 0, -1, i, nil
		}
	}
	return c.ms, i, -1, nil
}

// fieldPos and parsePos are FieldPosition's and ParsePosition's payloads.
type fieldPos struct{ field, begin, end int32 }
type parsePos struct{ index, errorIndex int32 }

func posOf(o *Object) *parsePos {
	p, ok := o.native.(*parsePos)
	if !ok {
		p = &parsePos{errorIndex: -1}
		o.native = p
	}
	return p
}

func (t *Thread) newParsePos(i int32) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/text/ParsePosition"))
	o.native = &parsePos{index: i, errorIndex: -1}
	return o
}

func (t *Thread) parseException(msg string, off int32) *Object {
	e := t.throwNew("java/text/ParseException", msg)
	if e.class.Name == "java/text/ParseException" {
		throwableOf(e).extra = off
	}
	return e
}

func init() {
	const df = "java/text/DateFormat"
	const sdf = "java/text/SimpleDateFormat"
	const s = "Ljava/lang/String;"
	const dateD = "Ljava/util/Date;"
	const locD = "Ljava/util/Locale;"
	const sbD = "Ljava/lang/StringBuffer;"
	const fpD = "Ljava/text/FieldPosition;"
	const ppD = "Ljava/text/ParsePosition;"
	const dfD = "Ljava/text/DateFormat;"

	calSlot := func(t *Thread) int { return t.vm.mustLoad(df).field("calendar", "").slot }
	calObj := func(t *Thread, o *Object) *Object { return o.fields[calSlot(t)].R }
	setCal := func(t *Thread, o, c *Object) { o.fields[calSlot(t)] = Ref(c) }
	fmtOf := func(t *Thread, o *Object) *dateFormat {
		if f, ok := o.native.(*dateFormat); ok {
			return f
		}
		f, _ := newDateFormat(datePatterns[3]+", "+timePatterns[3], t.defaultLocale())
		o.native = f
		return f
	}
	newSDF := func(t *Thread, o *Object, pattern string, l locale) *Object {
		f, msg := newDateFormat(pattern, l)
		if msg != "" {
			return t.throwNew("java/lang/IllegalArgumentException", msg)
		}
		o.native = f
		setCal(t, o, t.newCalendar(*t.defaultZoneInfo(), l, time.Now().UnixMilli()))
		return nil
	}
	getInstance := func(kind int, styled, withLoc bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			ds, ts := int32(2), int32(2)
			if kind == 3 {
				ds, ts = 3, 3
			}
			i := 0
			if styled {
				switch kind {
				case 0:
					ds = a[0].I()
					i = 1
				case 1:
					ts = a[0].I()
					i = 1
				case 2:
					ds, ts = a[0].I(), a[1].I()
					i = 2
				}
			}
			l := t.defaultLocale()
			if withLoc {
				if a[i].R == nil {
					return Value{}, t.npe("")
				}
				l = t.localeOf(a[i].R)
			}
			var p string
			if kind != 1 {
				if ds < 0 || ds > 3 {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Illegal date style "+itoa(ds))
				}
				p = datePatterns[ds]
			}
			if kind != 0 {
				if ts < 0 || ts > 3 {
					return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Illegal time style "+itoa(ts))
				}
				if p != "" {
					p += ", "
				}
				p += timePatterns[ts]
			}
			o := t.vm.alloc(t.vm.mustLoad(sdf))
			if exc := newSDF(t, o, p, l); exc != nil {
				return Value{}, exc
			}
			return Ref(o), nil
		})
	}
	newSB := func(t *Thread) *Object {
		o := t.vm.alloc(t.vm.mustLoad("java/lang/StringBuffer"))
		o.native = &strBuf{}
		return o
	}
	newFP := func(t *Thread) *Object {
		o := t.vm.alloc(t.vm.mustLoad("java/text/FieldPosition"))
		o.native = &fieldPos{}
		return o
	}
	reg("java/text/Format",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"format(Ljava/lang/Object;)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "format", "(Ljava/lang/Object;"+sbD+fpD+")"+sbD, a[1], Ref(newSB(t)), Ref(newFP(t)))
			if exc != nil {
				return Value{}, exc
			}
			str, exc := t.toString(v.R)
			return t.str(str), exc
		}),
		"parseObject("+s+")Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			pp := t.newParsePos(0)
			v, exc := t.vcall(a[0].R, "parseObject", "("+s+ppD+")Ljava/lang/Object;", a[1], Ref(pp))
			if exc != nil {
				return Value{}, exc
			}
			if p := posOf(pp); p.index == 0 {
				return Value{}, t.parseException("Format.parseObject(String) failed", p.errorIndex)
			}
			return v, nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(cloneObject(a[0].R)), nil }),
	)
	reg(df,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"format(Ljava/lang/Object;"+sbD+fpD+")"+sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			d := a[1].R
			switch {
			case d != nil && d.class.isSubclassOfName("java/util/Date"):
			case d != nil && d.class.isSubclassOfName("java/lang/Number"):
				v, exc := t.vcall(d, "longValue", "()J")
				if exc != nil {
					return Value{}, exc
				}
				d = t.newDate("java/util/Date", v.J())
			default:
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "Cannot format given Object as a Date")
			}
			return t.vcall(a[0].R, "format", "("+dateD+sbD+fpD+")"+sbD, Ref(d), a[2], a[3])
		}),
		"format("+dateD+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "format", "("+dateD+sbD+fpD+")"+sbD, a[1], Ref(newSB(t)), Ref(newFP(t)))
			if exc != nil {
				return Value{}, exc
			}
			str, exc := t.toString(v.R)
			return t.str(str), exc
		}),
		"parse("+s+")"+dateD, nat(func(t *Thread, a []Value) (Value, *Object) {
			pp := t.newParsePos(0)
			v, exc := t.vcall(a[0].R, "parse", "("+s+ppD+")"+dateD, a[1], Ref(pp))
			if exc != nil {
				return Value{}, exc
			}
			if p := posOf(pp); p.index == 0 {
				return Value{}, t.parseException("Unparseable date: \""+jstr(a[1])+"\"", p.errorIndex)
			}
			return v, nil
		}),
		"parseObject("+s+ppD+")Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "parse", "("+s+ppD+")"+dateD, a[1], a[2])
		}),
		"getTimeInstance()"+dfD, getInstance(1, false, false),
		"getTimeInstance(I)"+dfD, getInstance(1, true, false),
		"getTimeInstance(I"+locD+")"+dfD, getInstance(1, true, true),
		"getDateInstance()"+dfD, getInstance(0, false, false),
		"getDateInstance(I)"+dfD, getInstance(0, true, false),
		"getDateInstance(I"+locD+")"+dfD, getInstance(0, true, true),
		"getDateTimeInstance()"+dfD, getInstance(2, false, false),
		"getDateTimeInstance(II)"+dfD, getInstance(2, true, false),
		"getDateTimeInstance(II"+locD+")"+dfD, getInstance(2, true, true),
		"getInstance()"+dfD, getInstance(3, false, false),
		"getAvailableLocales()[Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/util/Locale", []*Object{t.newLocale(locale{lang: "en", country: "US"})})), nil
		}),
		"setCalendar(Ljava/util/Calendar;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			setCal(t, a[0].R, a[1].R)
			return void, nil
		}),
		"getCalendar()Ljava/util/Calendar;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(calObj(t, a[0].R)), nil
		}),
		"setTimeZone(Ljava/util/TimeZone;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := calObj(t, a[0].R)
			if c == nil {
				return void, t.npe("")
			}
			_, exc := t.vcall(c, "setTimeZone", "(Ljava/util/TimeZone;)V", a[1])
			return void, exc
		}),
		"getTimeZone()Ljava/util/TimeZone;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := calObj(t, a[0].R)
			if c == nil {
				return Value{}, t.npe("")
			}
			return t.vcall(c, "getTimeZone", "()Ljava/util/TimeZone;")
		}),
		"setLenient(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := calObj(t, a[0].R)
			if c == nil {
				return void, t.npe("")
			}
			_, exc := t.vcall(c, "setLenient", "(Z)V", a[1])
			return void, exc
		}),
		"isLenient()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := calObj(t, a[0].R)
			if c == nil {
				return Value{}, t.npe("")
			}
			return t.vcall(c, "isLenient", "()Z")
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(a[0].R == a[1].R), nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := cloneObject(a[0].R)
			if c := calObj(t, o); c != nil {
				v, exc := t.vcall(c, "clone", "()Ljava/lang/Object;")
				if exc != nil {
					return Value{}, exc
				}
				setCal(t, o, v.R)
			}
			return Ref(o), nil
		}),
	)
	reg(sdf,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, newSDF(t, a[0].R, datePatterns[3]+", "+timePatterns[3], t.defaultLocale())
		}),
		"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, newSDF(t, a[0].R, jstr(a[1]), t.defaultLocale())
		}),
		"<init>("+s+locD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return void, newSDF(t, a[0].R, jstr(a[1]), t.localeOf(a[2].R))
		}),
		"set2DigitYearStart("+dateD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := fmtOf(t, a[0].R)
			ms := dateOf(a[1].R).ms
			f.centuryStart = ms
			c := t.calOf(calObj(t, a[0].R))
			f.centuryYear = int64(localOf(&c.zone, ms).y)
			return void, nil
		}),
		"get2DigitYearStart()"+dateD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newDate("java/util/Date", fmtOf(t, a[0].R).centuryStart)), nil
		}),
		"format("+dateD+sbD+fpD+")"+sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil || a[3].R == nil {
				return Value{}, t.npe("")
			}
			v, exc := t.vcall(a[1].R, "getTime", "()J")
			if exc != nil {
				return Value{}, exc
			}
			f := fmtOf(t, a[0].R)
			c := calObj(t, a[0].R)
			var str string
			if c == nil {
				str = f.format(t.defaultZoneInfo(), v.J())
			} else {
				str = f.formatCal(t.calOf(c), v.J())
			}
			return t.vcall(a[2].R, "append", "("+s+")"+sbD, t.str(str))
		}),
		"parse("+s+ppD+")"+dateD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return Value{}, t.npe("")
			}
			f := fmtOf(t, a[0].R)
			c := calObj(t, a[0].R)
			var cal *jcal
			if c == nil {
				cal = newJcal(*t.defaultZoneInfo(), f.loc, 0)
			} else {
				cal = t.calOf(c)
			}
			p := posOf(a[2].R)
			ms, end, errIdx, exc := f.parse(t, cal, jstr(a[1]), int(p.index))
			if exc != nil {
				return Value{}, exc
			}
			if end < 0 {
				p.errorIndex = int32(errIdx)
				return Value{}, nil
			}
			p.index = int32(end)
			if c != nil {
				cal.setMillis(ms)
			}
			return Ref(t.newDate("java/util/Date", ms)), nil
		}),
		"toPattern()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(fmtOf(t, a[0].R).pattern), nil }),
		"toLocalizedPattern()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(fmtOf(t, a[0].R).pattern), nil }),
		"applyPattern("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := fmtOf(t, a[0].R)
			items, msg := compilePattern(jstr(a[1]))
			if msg != "" {
				return void, t.throwNew("java/lang/IllegalArgumentException", msg)
			}
			f.pattern, f.items = jstr(a[1]), items
			return void, nil
		}),
		"applyLocalizedPattern("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := fmtOf(t, a[0].R)
			items, msg := compilePattern(jstr(a[1]))
			if msg != "" {
				return void, t.throwNew("java/lang/IllegalArgumentException", msg)
			}
			f.pattern, f.items = jstr(a[1]), items
			return void, nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			fmtOf(t, a[0].R)
			o := cloneObject(a[0].R)
			if c := calObj(t, o); c != nil {
				v, exc := t.vcall(c, "clone", "()Ljava/lang/Object;")
				if exc != nil {
					return Value{}, exc
				}
				setCal(t, o, v.R)
			}
			return Ref(o), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(javaStringHash(fmtOf(t, a[0].R).pattern)), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			x, y := fmtOf(t, a[0].R), fmtOf(t, a[1].R)
			if x.pattern != y.pattern {
				return Bool(false), nil
			}
			cx, cy := calObj(t, a[0].R), calObj(t, a[1].R)
			if cx == nil || cy == nil {
				return Bool(cx == cy), nil
			}
			jx, jy := t.calOf(cx), t.calOf(cy)
			return Bool(jx.lenient == jy.lenient && jx.firstDay == jy.firstDay && jx.minDays == jy.minDays &&
				jx.zone.id == jy.zone.id), nil
		}),
	)

	// FieldPosition and ParsePosition.
	fp := func(o *Object) *fieldPos {
		p, ok := o.native.(*fieldPos)
		if !ok {
			p = &fieldPos{}
			o.native = p
		}
		return p
	}
	reg("java/text/FieldPosition",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &fieldPos{field: a[1].I()}
			return void, nil
		}),
		"getField()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(fp(a[0].R).field), nil }),
		"getBeginIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(fp(a[0].R).begin), nil }),
		"getEndIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(fp(a[0].R).end), nil }),
		"setBeginIndex(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { fp(a[0].R).begin = a[1].I(); return void, nil }),
		"setEndIndex(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { fp(a[0].R).end = a[1].I(); return void, nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			return Bool(*fp(a[0].R) == *fp(a[1].R)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := fp(a[0].R)
			return Int(p.field<<24 | p.begin<<16 | p.end), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := fp(a[0].R)
			return t.str("java.text.FieldPosition[field=" + itoa(p.field) + ",attribute=null,beginIndex=" +
				itoa(p.begin) + ",endIndex=" + itoa(p.end) + "]"), nil
		}),
	)
	reg("java/text/ParsePosition",
		"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &parsePos{index: a[1].I(), errorIndex: -1}
			return void, nil
		}),
		"getIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(posOf(a[0].R).index), nil }),
		"setIndex(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { posOf(a[0].R).index = a[1].I(); return void, nil }),
		"getErrorIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(posOf(a[0].R).errorIndex), nil }),
		"setErrorIndex(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			posOf(a[0].R).errorIndex = a[1].I()
			return void, nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			return Bool(*posOf(a[0].R) == *posOf(a[1].R)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := posOf(a[0].R)
			return Int(p.errorIndex<<16 | p.index), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := posOf(a[0].R)
			return t.str("java.text.ParsePosition[index=" + itoa(p.index) + ",errorIndex=" + itoa(p.errorIndex) + "]"), nil
		}),
	)
	reg("java/text/ParseException",
		"<init>("+s+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			th := throwableOf(a[0].R)
			th.message = a[1].R
			th.extra = a[2].I()
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getErrorOffset()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, _ := throwableOf(a[0].R).extra.(int32)
			return Int(v), nil
		}),
	)
}
