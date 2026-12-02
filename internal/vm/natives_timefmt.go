package vm

import (
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// DateTimeFormatter: a formatter is a list of printer-parsers, as
// DateTimeFormatterBuilder makes them, which print a temporal and parse
// text into a parsed object that resolves its fields into a date, a
// time, an offset and a zone.

// fitem is a printer-parser.
type fitem struct {
	kind     byte // see the cases of format
	lit      string
	field    int
	min, max int
	sign     byte // 'N'ormal, 'A'lways, 'X' never, 'P' not negative, 'E'xceeds pad
	style    int  // TextStyle ordinal
	dp       bool // a fraction's decimal point
	otype    int  // an offset pattern's index
	base     int64
	sub      []fitem
	sens     bool // ParseCaseSensitive's argument
	region   bool // a ZoneRegionId: zone offsets aren't printed
	reserve  int  // digits the adjacent fixed-width values after it take
}

// dtf is a DateTimeFormatter's payload.
type dtf struct {
	items  []fitem
	zone   *jzone
	locale *Object
	strict bool // ResolverStyle.STRICT, or SMART
}

var offsetPatterns = []string{"+HH", "+HHmm", "+HH:mm", "+HHMM", "+HH:MM", "+HHMMss", "+HH:MM:ss", "+HHMMSS", "+HH:MM:SS",
	"+HHmmss", "+HH:mm:ss", "+H", "+Hmm", "+H:mm", "+HMM", "+H:MM", "+HMMss", "+H:MM:ss", "+HMMSS", "+H:MM:SS", "+Hmmss", "+H:mm:ss"}

var textStyles = []string{"FULL", "FULL_STANDALONE", "SHORT", "SHORT_STANDALONE", "NARROW", "NARROW_STANDALONE"}
var signStyles = map[byte]string{'N': "NORMAL", 'A': "ALWAYS", 'X': "NEVER", 'P': "NOT_NEGATIVE", 'E': "EXCEEDS_PAD"}

func lit(s string) fitem { return fitem{kind: 'l', lit: s} }
func val(f, min, max int, sign byte) fitem {
	return fitem{kind: 'v', field: f, min: min, max: max, sign: sign}
}
func fxd(f, w int) fitem          { return val(f, w, w, 'P') }
func opt(items ...fitem) fitem    { return fitem{kind: '[', sub: items} }
func fgroup(items ...fitem) fitem { return fitem{kind: 'g', sub: items} }
func offsetItem(pat, noOff string) fitem {
	for i, p := range offsetPatterns {
		if p == pat {
			return fitem{kind: 'o', otype: i, lit: noOff}
		}
	}
	panic(pat)
}
func caseSens(b bool) fitem { return fitem{kind: 'c', sens: b} }

func (it *fitem) String() string {
	subs := func() string {
		var b strings.Builder
		for i := range it.sub {
			b.WriteString(it.sub[i].String())
		}
		return b.String()
	}
	f := func() string { return fieldNames[it.field] }
	switch it.kind {
	case 'l':
		if len([]rune(it.lit)) == 1 {
			if it.lit == "'" {
				return "''"
			}
			return "'" + it.lit + "'"
		}
		return "'" + strings.ReplaceAll(it.lit, "'", "''") + "'"
	case 'v':
		switch {
		case it.min == 1 && it.max == 19 && it.sign == 'N':
			return "Value(" + f() + ")"
		case it.min == it.max && it.sign == 'P':
			return "Value(" + f() + "," + strconv.Itoa(it.min) + ")"
		}
		return "Value(" + f() + "," + strconv.Itoa(it.min) + "," + strconv.Itoa(it.max) + "," + signStyles[it.sign] + ")"
	case 'r':
		return "ReducedValue(" + f() + "," + strconv.Itoa(it.min) + "," + strconv.Itoa(it.max) + ",2000-01-01)"
	case 'f':
		s := "Fraction(" + f() + "," + strconv.Itoa(it.min) + "," + strconv.Itoa(it.max)
		if it.dp {
			s += ",DecimalPoint"
		}
		return s + ")"
	case 't':
		if it.style == 0 {
			return "Text(" + f() + ")"
		}
		return "Text(" + f() + "," + textStyles[it.style] + ")"
	case 'o':
		return "Offset(" + offsetPatterns[it.otype] + ",'" + strings.ReplaceAll(it.lit, "'", "''") + "')"
	case 'O':
		return "LocalizedOffset(" + textStyles[it.style] + ")"
	case 'z':
		if it.region {
			return "ZoneRegionId()"
		}
		return "ZoneId()"
	case 'Z':
		return "ZoneText(" + textStyles[it.style] + ")"
	case 'i':
		return "Instant()"
	case 'c':
		return "ParseCaseSensitive(" + strconv.FormatBool(it.sens) + ")"
	case '[':
		return "[" + subs() + "]"
	case 'g':
		return "(" + subs() + ")"
	}
	return ""
}

// The ISO formatters.
var (
	isoLocalDate = fgroup(val(fYear, 4, 10, 'E'), lit("-"), fxd(fMonthOfYear, 2), lit("-"), fxd(fDayOfMonth, 2))
	isoOffset    = offsetItem("+HH:MM:ss", "Z")
	isoLocalTime = fgroup(fxd(fHourOfDay, 2), lit(":"), fxd(fMinuteOfHour, 2),
		opt(lit(":"), fxd(fSecondOfMinute, 2), opt(fitem{kind: 'f', field: fNanoOfSecond, min: 0, max: 9, dp: true})))
	isoLocalDateTime = fgroup(caseSens(false), isoLocalDate, lit("T"), isoLocalTime)
	isoOffsetDT      = fgroup(caseSens(false), isoLocalDateTime, isoOffset)
	isoZonedDT       = fgroup(isoOffsetDT, opt(lit("["), caseSens(true), fitem{kind: 'z', region: true}, lit("]")))
)

var isoFormats = map[string][]fitem{
	"ISO_LOCAL_DATE":       {isoLocalDate},
	"ISO_OFFSET_DATE":      {caseSens(false), isoLocalDate, isoOffset},
	"ISO_DATE":             {caseSens(false), isoLocalDate, opt(isoOffset)},
	"ISO_LOCAL_TIME":       {isoLocalTime},
	"ISO_OFFSET_TIME":      {caseSens(false), isoLocalTime, isoOffset},
	"ISO_TIME":             {caseSens(false), isoLocalTime, opt(isoOffset)},
	"ISO_LOCAL_DATE_TIME":  {isoLocalDateTime},
	"ISO_OFFSET_DATE_TIME": {isoOffsetDT},
	"ISO_ZONED_DATE_TIME":  {isoZonedDT},
	"ISO_DATE_TIME":        {isoLocalDateTime, opt(isoOffset, opt(lit("["), caseSens(true), fitem{kind: 'z'}, lit("]")))},
	"ISO_ORDINAL_DATE":     {caseSens(false), val(fYear, 4, 10, 'E'), lit("-"), fxd(fDayOfYear, 3), opt(isoOffset)},
	"ISO_INSTANT":          {caseSens(false), {kind: 'i'}},
	"BASIC_ISO_DATE":       {caseSens(false), fxd(fYear, 4), fxd(fMonthOfYear, 2), fxd(fDayOfMonth, 2), opt(offsetItem("+HHMMss", "Z"))},
	"RFC_1123_DATE_TIME": {caseSens(false), opt(fitem{kind: 't', field: fDayOfWeek, style: 2}, lit(", ")),
		val(fDayOfMonth, 1, 2, 'P'), lit(" "), fitem{kind: 't', field: fMonthOfYear, style: 2}, lit(" "), fxd(fYear, 4),
		lit(" "), fxd(fHourOfDay, 2), lit(":"), fxd(fMinuteOfHour, 2), opt(lit(":"), fxd(fSecondOfMinute, 2)),
		lit(" "), offsetItem("+HHMM", "GMT")},
	"ISO_WEEK_DATE": {caseSens(false), isoLocalDate},
}

// isoKindFormat names the formatter X.parse(text) uses for each kind.
var isoKindFormat = map[byte]string{kDate: "ISO_LOCAL_DATE", kTime: "ISO_LOCAL_TIME", kDT: "ISO_LOCAL_DATE_TIME",
	kODT: "ISO_OFFSET_DATE_TIME", kOTime: "ISO_OFFSET_TIME", kZDT: "ISO_ZONED_DATE_TIME", kInst: "ISO_INSTANT"}

var kindFormats = map[byte][]fitem{
	kYear: {val(fYear, 1, 10, 'N')},
	kYM:   {val(fYear, 4, 10, 'E'), lit("-"), fxd(fMonthOfYear, 2)},
	kMD:   {lit("--"), fxd(fMonthOfYear, 2), lit("-"), fxd(fDayOfMonth, 2)},
}

// isoFormatter returns the formatter X.parse(text) uses.
func (t *Thread) isoFormatter(k byte) (*Object, *Object) {
	if name, ok := isoKindFormat[k]; ok {
		c := t.vm.mustLoad("java/time/format/DateTimeFormatter")
		if exc := t.initClass(c); exc != nil {
			return nil, exc
		}
		r, exc := t.getStatic(c, name)
		return r.R, exc
	}
	return t.newDtf(&dtf{items: kindFormats[k], strict: true}), nil
}

func (t *Thread) getStatic(c *Class, name string) (Value, *Object) {
	for _, f := range c.fields {
		if f.Static() && f.Name == name {
			return c.statics[f.slot], nil
		}
	}
	return void, t.throwNew("java/lang/NoSuchFieldError", name)
}

func (t *Thread) newDtf(f *dtf) *Object {
	return t.vm.newGoOf("java/time/format/DateTimeFormatter", f)
}

// compilePattern is DateTimeFormatterBuilder.appendPattern.
func compileDTPattern(p string) ([]fitem, error) {
	rs := []rune(p)
	var stack [][]fitem
	var cur []fitem
	bad := func(msg string) error { return &jerr{"java/lang/IllegalArgumentException", msg} }
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z':
			n := 1
			for i+1 < len(rs) && rs[i+1] == c {
				i++
				n++
			}
			it, err := patternLetter(c, n)
			if err != nil {
				return nil, err
			}
			cur = append(cur, it...)
		case c == '\'':
			start := i
			i++
			var b strings.Builder
			for ; i < len(rs); i++ {
				if rs[i] == '\'' {
					if i+1 < len(rs) && rs[i+1] == '\'' {
						i++
					} else {
						break
					}
				}
				b.WriteRune(rs[i])
			}
			if i >= len(rs) {
				return nil, bad("Pattern ends with an incomplete string literal: " + p)
			}
			if i == start+1 {
				cur = append(cur, lit("'"))
			} else {
				cur = append(cur, lit(b.String()))
			}
		case c == '[':
			stack = append(stack, cur)
			cur = nil
		case c == ']':
			if len(stack) == 0 {
				return nil, bad("Pattern invalid as it contains ] without previous [")
			}
			o := opt(cur...)
			cur = append(stack[len(stack)-1], o)
			stack = stack[:len(stack)-1]
		case c == '{' || c == '}' || c == '#':
			return nil, bad("Pattern includes reserved character: '" + string(c) + "'")
		default:
			cur = append(cur, lit(string(c)))
		}
	}
	for len(stack) > 0 {
		o := opt(cur...)
		cur = append(stack[len(stack)-1], o)
		stack = stack[:len(stack)-1]
	}
	return mergeLits(cur), nil
}

// mergeLits joins adjacent literals, as appendLiteral of a string does
// not, but the JDK prints a pattern's literal characters one by one;
// it keeps them apart.
func mergeLits(items []fitem) []fitem { return items }

func patternLetter(c rune, n int) ([]fitem, error) {
	tooMany := &jerr{"java/lang/IllegalArgumentException", "Too many pattern letters: " + string(c)}
	num := func(f int) ([]fitem, error) {
		switch n {
		case 1:
			return []fitem{val(f, 1, 19, 'N')}, nil
		case 2:
			return []fitem{fxd(f, 2)}, nil
		}
		return nil, tooMany
	}
	text := func(f int) ([]fitem, error) {
		switch n {
		case 1, 2, 3:
			return []fitem{{kind: 't', field: f, style: 2}}, nil
		case 4:
			return []fitem{{kind: 't', field: f, style: 0}}, nil
		case 5:
			return []fitem{{kind: 't', field: f, style: 4}}, nil
		}
		return nil, tooMany
	}
	switch c {
	case 'G':
		return text(fEra)
	case 'y', 'u':
		f := fYearOfEra
		if c == 'u' {
			f = fYear
		}
		switch {
		case n == 2:
			return []fitem{{kind: 'r', field: f, min: 2, max: 2, base: 2000}}, nil
		case n < 4:
			return []fitem{val(f, n, 19, 'N')}, nil
		}
		return []fitem{val(f, n, 19, 'E')}, nil
	case 'M', 'L':
		switch n {
		case 1:
			return []fitem{val(fMonthOfYear, 1, 19, 'N')}, nil
		case 2:
			return []fitem{fxd(fMonthOfYear, 2)}, nil
		case 3:
			return []fitem{{kind: 't', field: fMonthOfYear, style: 2}}, nil
		case 4:
			return []fitem{{kind: 't', field: fMonthOfYear, style: 0}}, nil
		case 5:
			return []fitem{{kind: 't', field: fMonthOfYear, style: 4}}, nil
		}
		return nil, tooMany
	case 'd':
		return num(fDayOfMonth)
	case 'D':
		switch n {
		case 1:
			return []fitem{val(fDayOfYear, 1, 19, 'N')}, nil
		case 2:
			return []fitem{val(fDayOfYear, 2, 3, 'P')}, nil
		case 3:
			return []fitem{fxd(fDayOfYear, 3)}, nil
		}
		return nil, tooMany
	case 'E':
		return text(fDayOfWeek)
	case 'a':
		if n > 1 {
			return nil, tooMany
		}
		return []fitem{{kind: 't', field: fAmPmOfDay, style: 2}}, nil
	case 'h':
		return num(fClockHourOfAmPm)
	case 'K':
		return num(fHourOfAmPm)
	case 'k':
		return num(fClockHourOfDay)
	case 'H':
		return num(fHourOfDay)
	case 'm':
		return num(fMinuteOfHour)
	case 's':
		return num(fSecondOfMinute)
	case 'S':
		return []fitem{{kind: 'f', field: fNanoOfSecond, min: n, max: n}}, nil
	case 'n', 'N', 'A':
		f := map[rune]int{'n': fNanoOfSecond, 'N': fNanoOfDay, 'A': fMilliOfDay}[c]
		if n == 1 {
			return []fitem{val(f, 1, 19, 'N')}, nil
		}
		return []fitem{val(f, n, 19, 'P')}, nil
	case 'V':
		if n != 2 {
			return nil, &jerr{"java/lang/IllegalArgumentException", "Pattern letter count must be 2: V"}
		}
		return []fitem{{kind: 'z'}}, nil
	case 'z':
		if n > 4 {
			return nil, tooMany
		}
		if n == 4 {
			return []fitem{{kind: 'Z', style: 0}}, nil
		}
		return []fitem{{kind: 'Z', style: 2}}, nil
	case 'Z':
		switch {
		case n < 4:
			return []fitem{offsetItem("+HHMM", "+0000")}, nil
		case n == 4:
			return []fitem{{kind: 'O', style: 0}}, nil
		case n == 5:
			return []fitem{offsetItem("+HH:MM:ss", "Z")}, nil
		}
		return nil, tooMany
	case 'O':
		switch n {
		case 1:
			return []fitem{{kind: 'O', style: 2}}, nil
		case 4:
			return []fitem{{kind: 'O', style: 0}}, nil
		}
		return nil, &jerr{"java/lang/IllegalArgumentException", "Pattern letter count must be 1 or 4: O"}
	case 'X', 'x':
		pats := []string{"+HHmm", "+HHMM", "+HH:MM", "+HHMMss", "+HH:MM:ss"}
		zeros := []string{"+00", "+0000", "+00:00", "+0000", "+00:00"}
		if n > 5 {
			return nil, tooMany
		}
		no := "Z"
		if c == 'x' {
			no = zeros[n-1]
		}
		return []fitem{offsetItem(pats[n-1], no)}, nil
	}
	return nil, &jerr{"java/lang/IllegalArgumentException", "Unknown pattern letter: " + string(c)}
}

// setReserves marks how many digits the fixed-width values that follow
// a value take, so that it leaves them their digits when parsing, as
// adjacent value parsing does.
func setReserves(items []fitem) {
	for i := range items {
		if items[i].kind == '[' || items[i].kind == 'g' {
			setReserves(items[i].sub)
		}
		if items[i].kind != 'v' && items[i].kind != 'r' {
			continue
		}
		r := 0
		for j := i + 1; j < len(items); j++ {
			n := &items[j]
			if (n.kind == 'v' || n.kind == 'r') && n.min == n.max || n.kind == 'f' && !n.dp && n.min == n.max {
				r += n.min
				continue
			}
			break
		}
		items[i].reserve = r
	}
}

func init() {
	for _, items := range isoFormats {
		setReserves(items)
	}
	for _, items := range kindFormats {
		setReserves(items)
	}
}

// printCtx is what printing reads a temporal through.
type printCtx struct {
	t    *Thread
	o    *Object
	tv   *tval
	zone *jzone // the formatter's override zone, or the temporal's
	opt  int    // the depth of optional sections
}

// get returns a field's value, or false in an optional section if the
// temporal lacks it.
func (c *printCtx) get(f int) (int64, bool, *Object) {
	if c.tv != nil {
		if !c.tv.supportsField(f) {
			if c.opt > 0 {
				return 0, false, nil
			}
			return 0, false, c.t.jthrow(utErr("Unsupported field: " + fieldNames[f]))
		}
		n, err := c.tv.getField(f)
		if err != nil {
			return 0, false, c.t.jthrow(err)
		}
		return n, true, nil
	}
	if c.opt > 0 {
		ok, exc := c.t.accSupports(c.o, f)
		if exc != nil || !ok {
			return 0, false, exc
		}
	}
	n, exc := c.t.accGetLong(c.o, f)
	return n, exc == nil, exc
}

// temporalZone is the zone a temporal reports: a ZonedDateTime's, an
// offset date-time's offset if !regionOnly... or nil.
func (c *printCtx) temporalZone(regionOnly bool) *jzone {
	if c.zone != nil {
		return c.zone
	}
	if c.tv != nil {
		switch c.tv.k {
		case kZDT:
			if regionOnly && c.tv.zone.isOffset {
				return nil
			}
			return c.tv.zone
		}
		return nil
	}
	if p, ok := c.o.native.(*parsed); ok {
		return p.zone
	}
	return nil
}

func exceeds(n int) int64 {
	r := int64(1)
	for i := 0; i < n; i++ {
		r *= 10
	}
	return r
}

var jtEraNames = [][]string{{"Before Christ", "Anno Domini"}, {"BC", "AD"}, {"B", "A"}}

// textOf is a text field's name in a style, English.
func textOf(f int, n int64, style int) (string, bool) {
	s := style / 2
	cut := func(full string) string {
		switch s {
		case 1:
			return full[:3]
		case 2:
			return full[:1]
		}
		return full
	}
	switch f {
	case fMonthOfYear:
		if n >= 1 && n <= 12 {
			return cut(monthNames[n-1]), true
		}
	case fDayOfWeek:
		if n >= 1 && n <= 7 {
			return cut(dowNames[n-1]), true
		}
	case fAmPmOfDay:
		if n == 0 || n == 1 {
			if s == 2 {
				return []string{"a", "p"}[n], true
			}
			return []string{"AM", "PM"}[n], true
		}
	case fEra:
		if n == 0 || n == 1 {
			return jtEraNames[s][n], true
		}
	}
	return "", false
}

// format prints items; ok false means an optional section lacked a
// field.
func (c *printCtx) format(items []fitem, b *strings.Builder) (bool, *Object) {
	for i := range items {
		it := &items[i]
		switch it.kind {
		case 'l':
			b.WriteString(it.lit)
		case 'c':
		case 'g':
			ok, exc := c.format(it.sub, b)
			if exc != nil || !ok {
				return ok, exc
			}
		case '[':
			mark := b.Len()
			c.opt++
			var sub strings.Builder
			ok, exc := c.format(it.sub, &sub)
			c.opt--
			if exc != nil {
				return false, exc
			}
			if ok {
				b.WriteString(sub.String())
			}
			_ = mark
		case 'v', 'r':
			n, ok, exc := c.get(it.field)
			if exc != nil || !ok {
				return ok, exc
			}
			sign := it.sign
			if it.kind == 'r' {
				a := n
				if a < 0 {
					a = -a
				}
				if n >= it.base && n < it.base+exceeds(it.min) {
					n = a % exceeds(it.min)
				} else {
					n = a % exceeds(it.max)
				}
				sign = 'P'
			}
			s := strconv.FormatInt(n, 10)
			if n < 0 {
				s = s[1:]
			}
			if len(s) > it.max {
				return false, c.t.throwNew("java/time/DateTimeException", "Field "+fieldNames[it.field]+" cannot be printed as the value "+strconv.FormatInt(n, 10)+" exceeds the maximum print width of "+strconv.Itoa(it.max))
			}
			if n >= 0 {
				if sign == 'A' || sign == 'E' && it.min < 19 && n >= exceeds(it.min) {
					b.WriteByte('+')
				}
			} else {
				switch sign {
				case 'N', 'E', 'A':
					b.WriteByte('-')
				case 'P':
					return false, c.t.throwNew("java/time/DateTimeException", "Field "+fieldNames[it.field]+" cannot be printed as the value "+strconv.FormatInt(n, 10)+" cannot be negative according to the SignStyle")
				}
			}
			for k := len(s); k < it.min; k++ {
				b.WriteByte('0')
			}
			b.WriteString(s)
		case 'f':
			n, ok, exc := c.get(it.field)
			if exc != nil || !ok {
				return ok, exc
			}
			digits := pad(n, 9)
			scale := len(strings.TrimRight(digits, "0"))
			if scale == 0 {
				if it.min > 0 {
					if it.dp {
						b.WriteByte('.')
					}
					b.WriteString(strings.Repeat("0", it.min))
				}
				continue
			}
			out := min(max(scale, it.min), it.max)
			if it.dp {
				b.WriteByte('.')
			}
			b.WriteString(digits[:out])
		case 't':
			n, ok, exc := c.get(it.field)
			if exc != nil || !ok {
				return ok, exc
			}
			s, ok := textOf(it.field, n, it.style)
			if !ok {
				s = strconv.FormatInt(n, 10)
			}
			b.WriteString(s)
		case 'o', 'O':
			n, ok, exc := c.get(fOffsetSeconds)
			if exc != nil || !ok {
				return ok, exc
			}
			if it.kind == 'o' {
				b.WriteString(formatOffset(int32(n), it.otype, it.lit))
			} else {
				b.WriteString(localizedOffset(int32(n), it.style == 0))
			}
		case 'z', 'Z':
			z := c.temporalZone(it.region)
			if z == nil {
				if c.opt > 0 {
					return false, nil
				}
				s, exc := c.t.toStringObj(c.o)
				if exc != nil {
					return false, exc
				}
				return false, c.t.throwNew("java/time/DateTimeException", "Unable to extract ZoneId from temporal "+GoString(s))
			}
			if it.kind == 'z' || z.loc == nil {
				b.WriteString(z.id)
				continue
			}
			sec, _, exc := c.get(fInstantSeconds)
			if exc != nil {
				return false, exc
			}
			old := zone{id: z.id, loc: z.loc}
			at := time.Unix(sec, 0)
			if it.style == 0 {
				_, off := at.In(z.loc).Zone()
				raw, _, _ := old.offsets()
				b.WriteString(old.displayName(off*1000 != raw, true))
			} else {
				b.WriteString(old.shortName(at))
			}
		case 'i':
			s, ok, exc := c.get(fInstantSeconds)
			if exc != nil || !ok {
				return ok, exc
			}
			var nano int64
			if c.tv == nil || c.tv.supportsField(fNanoOfSecond) {
				if nano, _, exc = c.get(fNanoOfSecond); exc != nil {
					return false, exc
				}
			}
			v := tval{k: kInst, sec: s, nano: int32(nano)}
			b.WriteString(v.String())
		}
	}
	return true, nil
}

func formatOffset(secs int32, otype int, noOff string) string {
	if secs == 0 {
		return noOff
	}
	style := otype % 11
	colon := style > 0 && style%2 == 0
	padded := otype < 11
	a := secs
	if a < 0 {
		a = -a
	}
	h, m, s := a/3600%100, a/60%60, a%60
	var b strings.Builder
	if secs < 0 {
		b.WriteByte('-')
	} else {
		b.WriteByte('+')
	}
	if padded || h >= 10 {
		b.WriteString(twoDigits(int(h)))
	} else {
		b.WriteByte(byte('0' + h))
	}
	out := h
	if style >= 3 && style <= 8 || style >= 9 && s > 0 || style >= 1 && m > 0 {
		if colon {
			b.WriteByte(':')
		}
		b.WriteString(twoDigits(int(m)))
		out += m
		if style == 7 || style == 8 || style >= 5 && s > 0 {
			if colon {
				b.WriteByte(':')
			}
			b.WriteString(twoDigits(int(s)))
			out += s
		}
	}
	if out == 0 {
		return noOff
	}
	return b.String()
}

func localizedOffset(secs int32, full bool) string {
	if secs == 0 {
		return "GMT"
	}
	a := secs
	sign := "+"
	if a < 0 {
		sign, a = "-", -a
	}
	h, m, s := a/3600, a/60%60, a%60
	if full {
		r := "GMT" + sign + twoDigits(int(h)) + ":" + twoDigits(int(m))
		if s != 0 {
			r += ":" + twoDigits(int(s))
		}
		return r
	}
	r := "GMT" + sign + strconv.Itoa(int(h))
	if m != 0 || s != 0 {
		r += ":" + twoDigits(int(m))
		if s != 0 {
			r += ":" + twoDigits(int(s))
		}
	}
	return r
}

// formatTemporal is DateTimeFormatter.format.
func (t *Thread) formatTemporal(f *dtf, o *Object) (string, *Object) {
	if o == nil {
		return "", t.npe("temporal")
	}
	c := &printCtx{t: t, o: o, tv: tvOf(o)}
	if f.zone != nil {
		if c.tv != nil && (c.tv.k == kInst || c.tv.k == kODT || c.tv.k == kZDT) {
			v, err := zdtOfInstant(c.tv.epochSecond(), c.tv.nanoOfSecond(), f.zone)
			if err != nil {
				return "", t.jthrow(err)
			}
			c.tv = &v
		} else {
			c.zone = f.zone
		}
	}
	var b strings.Builder
	if _, exc := c.format(f.items, &b); exc != nil {
		return "", exc
	}
	return b.String(), nil
}

// parsed is the payload of what DateTimeFormatter.parse returns.
type parsed struct {
	fields map[int]int64
	date   *tval
	nod    int64
	time   bool
	zone   *jzone
	excess int64 // days a time of 24:00 carried
}

func (p *parsed) supports(f int) bool {
	if _, ok := p.fields[f]; ok {
		return true
	}
	if p.date != nil && p.date.supportsField(f) {
		return true
	}
	if p.time && f <= fAmPmOfDay {
		return true
	}
	if f == fInstantSeconds {
		_, ok := p.instant()
		return ok
	}
	return false
}

func (p *parsed) getLong(f int) (int64, error) {
	if n, ok := p.fields[f]; ok {
		return n, nil
	}
	if p.date != nil && p.date.supportsField(f) {
		return p.date.getField(f)
	}
	if p.time && f <= fAmPmOfDay {
		v := tval{k: kTime, nod: p.nod}
		return v.getField(f)
	}
	if f == fInstantSeconds {
		if s, ok := p.instant(); ok {
			return s, nil
		}
	}
	return 0, utErr("Unsupported field: " + fieldNames[f])
}

// offset is the offset parsed, or the zone's at the parsed time.
func (p *parsed) offset() (int32, bool) {
	if off, ok := p.fields[fOffsetSeconds]; ok {
		return int32(off), true
	}
	if p.zone != nil && p.zone.isOffset {
		return p.zone.off, true
	}
	return 0, false
}

func (p *parsed) instant() (int64, bool) {
	if s, ok := p.fields[fInstantSeconds]; ok {
		return s, true
	}
	if p.date == nil || !p.time {
		return 0, false
	}
	if off, ok := p.offset(); ok {
		return p.date.epochDay()*spd + p.nod/nps - int64(off), true
	}
	if p.zone != nil {
		v := tval{k: kDT, y: p.date.y, mo: p.date.mo, d: p.date.d, nod: p.nod}
		z := zdtOfLocal(v, p.zone, nil)
		return z.epochSecond(), true
	}
	return 0, false
}

func (p *parsed) toKind(k byte) (tval, error) {
	fail := dtErr("")
	switch k {
	case kInst:
		s, ok := p.instant()
		if !ok {
			return tval{}, fail
		}
		var nano int64
		if p.time {
			nano = p.nod % nps
		} else if n, ok := p.fields[fNanoOfSecond]; ok {
			nano = n
		}
		return tval{k: kInst, sec: s, nano: int32(nano)}, nil
	case kYear, kYM, kMD:
		if p.date != nil {
			r, _ := p.date.convert(k)
			return r, nil
		}
		var fs []int
		switch k {
		case kYear:
			fs = []int{fYear}
		case kYM:
			fs = []int{fYear, fMonthOfYear}
		default:
			fs = []int{fMonthOfYear, fDayOfMonth}
		}
		var ns []int64
		for _, f := range fs {
			n, ok := p.fields[f]
			if !ok {
				return tval{}, fail
			}
			ns = append(ns, n)
		}
		switch k {
		case kYear:
			return tval{k: kYear, y: ns[0]}, nil
		case kYM:
			return tval{k: kYM, y: ns[0], mo: int(ns[1])}, nil
		}
		return tval{k: kMD, mo: int(ns[0]), d: int(ns[1])}, nil
	}
	r := tval{k: k}
	if hasDate(k) {
		if p.date == nil {
			return tval{}, fail
		}
		r.setDate(*p.date)
	}
	if hasTime(k) {
		if !p.time {
			return tval{}, fail
		}
		r.nod = p.nod
	}
	if hasOff(k) {
		off, ok := p.offset()
		if !ok {
			return tval{}, fail
		}
		r.off = off
	}
	return r, nil
}

func (p *parsed) String() string {
	var keys []int
	for f := range p.fields {
		keys = append(keys, f)
	}
	sort.Ints(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range keys {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(fieldNames[f] + "=" + strconv.FormatInt(p.fields[f], 10))
	}
	b.WriteString("},ISO")
	if p.zone != nil {
		b.WriteString("," + p.zone.id)
	}
	if p.date != nil || p.time {
		b.WriteString(" resolved to ")
		if p.date != nil {
			b.WriteString(p.date.String())
			if p.time {
				b.WriteString("T" + timeString(p.nod))
			}
		} else {
			b.WriteString(timeString(p.nod))
		}
	}
	return b.String()
}

// pstate is a parse's state.
type pstate struct {
	s      []rune
	fields map[int]int64
	zone   *jzone
	ci     bool // case insensitive
}

func (st *pstate) set(f int, n int64, pos, start int) int {
	if old, ok := st.fields[f]; ok && old != n {
		return ^start
	}
	st.fields[f] = n
	return pos
}

func (st *pstate) match(pos int, s string) bool {
	rs := []rune(s)
	if pos+len(rs) > len(st.s) {
		return false
	}
	for i, r := range rs {
		c := st.s[pos+i]
		if c != r && !(st.ci && unicode.ToLower(c) == unicode.ToLower(r)) {
			return false
		}
	}
	return true
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

// parseItems parses items at pos; it returns the position after them,
// or ^(the error position).
func parseItems(items []fitem, st *pstate, pos int) int {
	for i := range items {
		it := &items[i]
		start := pos
		switch it.kind {
		case 'l':
			if !st.match(pos, it.lit) {
				return ^pos
			}
			pos += len([]rune(it.lit))
		case 'c':
			st.ci = !it.sens
		case 'g':
			ci := st.ci
			if pos = parseItems(it.sub, st, pos); pos < 0 {
				return pos
			}
			st.ci = ci
		case '[':
			saved := make(map[int]int64, len(st.fields))
			for k, v := range st.fields {
				saved[k] = v
			}
			zone, ci := st.zone, st.ci
			r := parseItems(it.sub, st, pos)
			st.ci = ci
			if r < 0 {
				st.fields, st.zone = saved, zone
			} else {
				pos = r
			}
		case 'v', 'r':
			neg, plus := false, false
			if it.kind == 'v' && pos < len(st.s) && (st.s[pos] == '+' || st.s[pos] == '-') {
				if st.s[pos] == '+' {
					if it.sign != 'A' && it.sign != 'E' {
						return ^pos
					}
					plus = true
				} else {
					if it.sign == 'P' || it.sign == 'X' {
						return ^pos
					}
					neg = true
				}
				pos++
			} else if it.sign == 'A' {
				return ^pos
			}
			avail := 0
			for pos+avail < len(st.s) && isDigit(st.s[pos+avail]) {
				avail++
			}
			n := min(it.max, avail-it.reserve)
			if it.kind == 'r' {
				n = min(it.max, avail)
			}
			if n < it.min {
				return ^start
			}
			if it.sign == 'E' && (plus && n <= it.min || !plus && !neg && n > it.min) {
				return ^start
			}
			v, err := strconv.ParseInt(string(st.s[pos:pos+n]), 10, 64)
			if err != nil {
				return ^start
			}
			pos += n
			if neg {
				if v == 0 {
					return ^start
				}
				v = -v
			}
			if it.kind == 'r' {
				r := exceeds(it.max)
				lo := it.base - it.base%r
				if v = lo + v; v < it.base {
					v += r
				}
			}
			if pos = st.set(it.field, v, pos, start); pos < 0 {
				return pos
			}
		case 'f':
			if it.dp {
				if pos >= len(st.s) || st.s[pos] != '.' {
					if it.min > 0 {
						return ^pos
					}
					continue
				}
				pos++
			}
			n := 0
			for pos+n < len(st.s) && n < it.max && isDigit(st.s[pos+n]) {
				n++
			}
			if n < it.min {
				return ^pos
			}
			digits := string(st.s[pos:pos+n]) + "000000000"
			v, _ := strconv.ParseInt(digits[:9], 10, 64)
			pos += n
			if pos = st.set(it.field, v, pos, start); pos < 0 {
				return pos
			}
		case 't':
			best, bestN := 0, int64(-1)
			lo, hi := int64(0), int64(1)
			switch it.field {
			case fMonthOfYear:
				lo, hi = 1, 12
			case fDayOfWeek:
				lo, hi = 1, 7
			}
			for v := lo; v <= hi; v++ {
				s, _ := textOf(it.field, v, it.style)
				if l := len([]rune(s)); l > best && st.match(pos, s) {
					best, bestN = l, v
				}
			}
			if bestN < 0 {
				return ^pos
			}
			pos += best
			if pos = st.set(it.field, bestN, pos, start); pos < 0 {
				return pos
			}
		case 'o', 'O':
			off, np := parseOffsetItem(st, pos, it)
			if np < 0 {
				return np
			}
			if pos = st.set(fOffsetSeconds, int64(off), np, start); pos < 0 {
				return pos
			}
		case 'z', 'Z':
			z, np := parseZone(st, pos)
			if np < 0 {
				return np
			}
			st.zone, pos = z, np
		case 'i':
			sub := &pstate{s: st.s, fields: map[int]int64{}, ci: st.ci}
			items := []fitem{isoLocalDate, lit("T"), fxd(fHourOfDay, 2), lit(":"), fxd(fMinuteOfHour, 2), lit(":"),
				fxd(fSecondOfMinute, 2), fitem{kind: 'f', field: fNanoOfSecond, min: 0, max: 9, dp: true}, offsetItem("+HH:MM:ss", "Z")}
			np := parseItems(items, sub, pos)
			if np < 0 {
				return np
			}
			f := sub.fields
			d, err := newDate(f[fYear], f[fMonthOfYear], f[fDayOfMonth])
			if err != nil || f[fHourOfDay] > 23 || f[fMinuteOfHour] > 59 || f[fSecondOfMinute] > 59 {
				return ^pos
			}
			sec := d.epochDay()*spd + f[fHourOfDay]*3600 + f[fMinuteOfHour]*60 + f[fSecondOfMinute] - f[fOffsetSeconds]
			nano := f[fNanoOfSecond]
			if pos = st.set(fInstantSeconds, sec, np, start); pos < 0 {
				return pos
			}
			if pos = st.set(fNanoOfSecond, nano, np, start); pos < 0 {
				return pos
			}
		}
	}
	return pos
}

func twoAt(st *pstate, pos int) (int, bool) {
	if pos+2 > len(st.s) || !isDigit(st.s[pos]) || !isDigit(st.s[pos+1]) {
		return 0, false
	}
	return int(st.s[pos]-'0')*10 + int(st.s[pos+1]-'0'), true
}

func parseOffsetItem(st *pstate, pos int, it *fitem) (int32, int) {
	if it.kind == 'O' {
		if !st.match(pos, "GMT") {
			return 0, ^pos
		}
		p := pos + 3
		if p >= len(st.s) || st.s[p] != '+' && st.s[p] != '-' {
			return 0, p
		}
		sign := int32(1)
		if st.s[p] == '-' {
			sign = -1
		}
		p++
		h := 0
		n := 0
		for n < 2 && p < len(st.s) && isDigit(st.s[p]) {
			h = h*10 + int(st.s[p]-'0')
			p++
			n++
		}
		if n == 0 {
			return 0, ^pos
		}
		m := 0
		if p < len(st.s) && st.s[p] == ':' {
			mm, ok := twoAt(st, p+1)
			if !ok {
				return 0, ^pos
			}
			m, p = mm, p+3
		}
		return sign * int32(h*3600+m*60), p
	}
	if it.lit != "" && st.match(pos, it.lit) {
		// The no-offset text, unless an offset follows it.
		if pos+len([]rune(it.lit)) >= len(st.s) || st.s[pos+len([]rune(it.lit))] != ':' {
			return 0, pos + len([]rune(it.lit))
		}
	}
	if pos >= len(st.s) || st.s[pos] != '+' && st.s[pos] != '-' {
		return 0, ^pos
	}
	sign := int32(1)
	if st.s[pos] == '-' {
		sign = -1
	}
	p := pos + 1
	style := it.otype % 11
	colon := style > 0 && style%2 == 0
	h, ok := twoAt(st, p)
	if !ok {
		if it.otype >= 11 && p < len(st.s) && isDigit(st.s[p]) {
			h, ok = int(st.s[p]-'0'), true
			p--
		} else {
			return 0, ^pos
		}
	}
	p += 2
	part := func(required bool) (int, bool) {
		q := p
		if colon {
			if q >= len(st.s) || st.s[q] != ':' {
				return 0, !required
			}
			q++
		}
		v, ok := twoAt(st, q)
		if !ok {
			return 0, !required
		}
		p = q + 2
		return v, true
	}
	m, s := 0, 0
	if style > 0 {
		var ok bool
		if m, ok = part(style >= 3 && style <= 8); !ok {
			return 0, ^pos
		}
		if style >= 5 {
			if s, ok = part(style == 7 || style == 8); !ok {
				return 0, ^pos
			}
		}
	}
	if h > 18 || m > 59 || s > 59 {
		return 0, ^pos
	}
	return sign * int32(h*3600+m*60+s), p
}

func parseZone(st *pstate, pos int) (*jzone, int) {
	if pos < len(st.s) && (st.s[pos] == '+' || st.s[pos] == '-') {
		it := offsetItem("+HH:MM:ss", "Z")
		off, np := parseOffsetItem(st, pos, &it)
		if np < 0 {
			return nil, np
		}
		return offsetZone(off), np
	}
	if st.match(pos, "Z") && (pos+1 >= len(st.s) || !unicode.IsLetter(st.s[pos+1])) {
		return offsetZone(0), pos + 1
	}
	end := pos
	for end < len(st.s) {
		c := st.s[end]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || end > pos && (isDigit(c) || strings.ContainsRune("~/._+-:", c)) {
			end++
			continue
		}
		break
	}
	for e := end; e > pos; e-- {
		if z, err := zoneOfID(string(st.s[pos:e])); err == nil {
			return z, e
		}
	}
	return nil, ^pos
}

// resolve turns parsed fields into a date and a time, as Parsed.resolve
// does; strict reports invalid dates where smart clamps their day.
func resolveParsed(st *pstate, strict bool, override *jzone) (*parsed, error) {
	f := st.fields
	p := &parsed{fields: f, zone: st.zone}
	for k, v := range f {
		if k == fYearOfEra && !strict {
			continue
		}
		if err := checkField(k, v); err != nil {
			return nil, err
		}
	}
	take := func(k int) (int64, bool) {
		v, ok := f[k]
		if ok {
			delete(f, k)
		}
		return v, ok
	}
	// The year.
	if yoe, ok := take(fYearOfEra); ok {
		era, hasEra := take(fEra)
		y := yoe
		if hasEra && era == 0 {
			y = 1 - yoe
		}
		if !hasEra && strict {
			f[fYearOfEra] = yoe
		} else if err := setResolved(f, fYear, y); err != nil {
			return nil, err
		}
	}
	if pm, ok := take(fProlepticMonth); ok {
		if err := setResolved(f, fYear, floorDiv(pm, 12)); err != nil {
			return nil, err
		}
		if err := setResolved(f, fMonthOfYear, floorMod(pm, 12)+1); err != nil {
			return nil, err
		}
	}
	// The date.
	if ed, ok := take(fEpochDay); ok {
		d, err := dateOfEpochDay(ed)
		if err != nil {
			return nil, err
		}
		p.date = &d
	} else if y, ok := f[fYear]; ok {
		if m, ok := f[fMonthOfYear]; ok {
			if d, ok := f[fDayOfMonth]; ok {
				if !strict {
					if l := int64(monthLen(int(m), isLeap(y))); d > l {
						d = l
					}
				}
				v, err := newDate(y, m, d)
				if err != nil {
					return nil, err
				}
				p.date = &v
				delete(f, fYear)
				delete(f, fMonthOfYear)
				delete(f, fDayOfMonth)
			}
		} else if doy, ok := f[fDayOfYear]; ok {
			v, err := dateOfYearDay(y, doy)
			if err != nil {
				return nil, err
			}
			p.date = &v
			delete(f, fYear)
			delete(f, fDayOfYear)
		}
	}
	if p.date != nil {
		if dow, ok := take(fDayOfWeek); ok && dow != p.date.dow() {
			return nil, dtErr("Conflict found: Field DayOfWeek " + strconv.FormatInt(p.date.dow(), 10) + " differs from DayOfWeek " + strconv.FormatInt(dow, 10) + " derived from " + p.date.String())
		}
	}
	// The time.
	if ap, ok := take(fAmPmOfDay); ok {
		if ch, ok := take(fClockHourOfAmPm); ok {
			if ch == 12 {
				ch = 0
			}
			if err := setResolved(f, fHourOfDay, ap*12+ch); err != nil {
				return nil, err
			}
		} else if h, ok := take(fHourOfAmPm); ok {
			if err := setResolved(f, fHourOfDay, ap*12+h); err != nil {
				return nil, err
			}
		} else {
			f[fAmPmOfDay] = ap
		}
	}
	if ch, ok := take(fClockHourOfDay); ok {
		if ch == 24 {
			ch = 0
		}
		if err := setResolved(f, fHourOfDay, ch); err != nil {
			return nil, err
		}
	}
	if ms, ok := take(fMilliOfSecond); ok {
		if err := setResolved(f, fNanoOfSecond, ms*1_000_000); err != nil {
			return nil, err
		}
	}
	if us, ok := take(fMicroOfSecond); ok {
		if err := setResolved(f, fNanoOfSecond, us*1000); err != nil {
			return nil, err
		}
	}
	if nd, ok := take(fNanoOfDay); ok {
		p.time, p.nod = true, nd
	} else if ms, ok := take(fMilliOfDay); ok {
		p.time, p.nod = true, ms*1_000_000
		if n, ok := take(fNanoOfSecond); ok {
			p.nod += n % 1_000_000
		}
	} else if sd, ok := take(fSecondOfDay); ok {
		p.time, p.nod = true, sd*nps
		if n, ok := take(fNanoOfSecond); ok {
			p.nod += n
		}
	} else if h, ok := take(fHourOfDay); ok {
		m, _ := take(fMinuteOfHour)
		s, _ := take(fSecondOfMinute)
		n, _ := take(fNanoOfSecond)
		p.time, p.nod = true, ((h*60+m)*60+s)*nps+n
	}
	if p.zone == nil && override != nil {
		if _, ok := f[fOffsetSeconds]; !ok {
			p.zone = override
		}
	}
	// An instant and a zone resolve to a date and a time.
	if s, ok := f[fInstantSeconds]; ok && p.zone != nil && p.date == nil {
		n := f[fNanoOfSecond]
		v, err := zdtOfInstant(s, int32(n), p.zone)
		if err != nil {
			return nil, err
		}
		d := tval{k: kDate, y: v.y, mo: v.mo, d: v.d}
		p.date, p.time, p.nod = &d, true, v.nod
		delete(f, fNanoOfSecond)
	}
	if s, ok := p.instant(); ok && p.date != nil && p.time {
		f[fInstantSeconds] = s
	}
	return p, nil
}

func setResolved(f map[int]int64, k int, v int64) error {
	if old, ok := f[k]; ok && old != v {
		return dtErr("Conflict found: " + fieldNames[k] + " " + strconv.FormatInt(old, 10) + " differs from " + fieldNames[k] + " " + strconv.FormatInt(v, 10))
	}
	if err := checkField(k, v); err != nil {
		return err
	}
	f[k] = v
	return nil
}

func abbrev(s string) string {
	if len([]rune(s)) > 64 {
		return string([]rune(s)[:64]) + "..."
	}
	return s
}

// parseText is DateTimeFormatter.parse(text): the parsed object, or a
// DateTimeParseException.
func (t *Thread) parseText(f *dtf, text *Object) (*Object, *Object) {
	if text == nil {
		return nil, t.npe("text")
	}
	so, exc := t.toStringObj(text)
	if exc != nil {
		return nil, exc
	}
	s := GoString(so)
	st := &pstate{s: []rune(s), fields: map[int]int64{}}
	pos := parseItems(f.items, st, 0)
	if pos < 0 {
		return nil, t.dtParseException("Text '"+abbrev(s)+"' could not be parsed at index "+strconv.Itoa(^pos), so, ^pos, nil)
	}
	if pos < len(st.s) {
		return nil, t.dtParseException("Text '"+abbrev(s)+"' could not be parsed, unparsed text found at index "+strconv.Itoa(pos), so, pos, nil)
	}
	p, err := resolveParsed(st, f.strict, f.zone)
	if err != nil {
		cause := t.jthrow(err)
		return nil, t.dtParseException("Text '"+abbrev(s)+"' could not be parsed: "+err.Error(), so, 0, cause)
	}
	return t.vm.newGo("java/time/format/Parsed", p), nil
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		obj  = "Ljava/lang/Object;"
		str  = "Ljava/lang/String;"
		cs   = "Ljava/lang/CharSequence;"
		dtfD = "Ljava/time/format/DateTimeFormatter;"
	)
	self := func(a []Value) *dtf { return a[0].R.native.(*dtf) }
	derive := func(t *Thread, a []Value, change func(f *dtf)) (Value, *Object) {
		f := *self(a)
		change(&f)
		return Ref(t.newDtf(&f)), nil
	}
	ofPattern := func(t *Thread, p, loc *Object) (Value, *Object) {
		if p == nil {
			return void, t.npe("pattern")
		}
		items, err := compileDTPattern(GoString(p))
		if err != nil {
			return void, t.jthrow(err)
		}
		setReserves(items)
		if loc == nil {
			loc = t.defaultLocaleObj()
		}
		return Ref(t.newDtf(&dtf{items: items, locale: loc})), nil
	}
	localized := map[string][]string{
		"date": {"EEEE, MMMM d, y", "MMMM d, y", "MMM d, y", "M/d/yy"},
		"time": {"h:mm:ss a zzzz", "h:mm:ss a z", "h:mm:ss a", "h:mm a"},
	}
	ofLocalized := func(t *Thread, date, tm *Object) (Value, *Object) {
		var parts []string
		if date != nil {
			parts = append(parts, localized["date"][enumOf(date).ordinal])
		}
		if tm != nil {
			parts = append(parts, localized["time"][enumOf(tm).ordinal])
		}
		p := strings.Join(parts, ", ")
		if date != nil && tm != nil && enumOf(date).ordinal <= 1 {
			p = strings.Join(parts, " 'at' ")
		}
		items, err := compileDTPattern(p)
		if err != nil {
			return void, t.jthrow(err)
		}
		setReserves(items)
		return Ref(t.newDtf(&dtf{items: items, locale: t.defaultLocaleObj()})), nil
	}
	parsedRet := func(t *Thread, f *dtf, text *Object, query *Object) (Value, *Object) {
		p, exc := t.parseText(f, text)
		if exc != nil {
			return void, exc
		}
		if query == nil {
			return Ref(p), nil
		}
		r, exc := t.vcall(query, "queryFrom", "("+jtAcc+")"+obj, Ref(p))
		if exc != nil {
			if c := exc.class; c.isSubclassOfName("java/lang/RuntimeException") && c.Name != "java/time/format/DateTimeParseException" {
				s, e := t.toStringObj(text)
				if e != nil {
					return void, e
				}
				msg := ""
				if m := throwableOf(exc).message; m != nil {
					msg = GoString(m)
				}
				return void, t.dtParseException("Text '"+abbrev(GoString(s))+"' could not be parsed: "+msg, s, 0, exc)
			}
			return void, exc
		}
		return r, nil
	}
	reg("java/time/format/DateTimeFormatter",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"ofPattern("+str+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) { return ofPattern(t, a[0].R, nil) }),
		"ofPattern("+str+jtLocale+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("locale")
			}
			return ofPattern(t, a[0].R, a[1].R)
		}),
		"ofLocalizedDate(Ljava/time/format/FormatStyle;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("dateStyle")
			}
			return ofLocalized(t, a[0].R, nil)
		}),
		"ofLocalizedTime(Ljava/time/format/FormatStyle;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("timeStyle")
			}
			return ofLocalized(t, nil, a[0].R)
		}),
		"ofLocalizedDateTime(Ljava/time/format/FormatStyle;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("dateTimeStyle")
			}
			return ofLocalized(t, a[0].R, a[0].R)
		}),
		"ofLocalizedDateTime(Ljava/time/format/FormatStyle;Ljava/time/format/FormatStyle;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			return ofLocalized(t, a[0].R, a[1].R)
		}),
		"ofLocalizedPattern("+str+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "ofLocalizedPattern")
		}),
		"parsedExcessDays()"+jtQuery, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/time/format/Parsed$Query", byte('e'))), nil
		}),
		"parsedLeapSecond()"+jtQuery, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/time/format/Parsed$Query", byte('l'))), nil
		}),
		"getLocale()"+jtLocale, nat(func(t *Thread, a []Value) (Value, *Object) {
			if self(a).locale == nil {
				return Ref(t.defaultLocaleObj()), nil
			}
			return Ref(self(a).locale), nil
		}),
		"withLocale("+jtLocale+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return derive(t, a, func(f *dtf) { f.locale = a[1].R })
		}),
		"localizedBy("+jtLocale+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return derive(t, a, func(f *dtf) { f.locale = a[1].R })
		}),
		"getZone()"+jtZone, nat(func(t *Thread, a []Value) (Value, *Object) {
			if z := self(a).zone; z != nil {
				return Ref(t.zoneObj(z)), nil
			}
			return void, nil
		}),
		"withZone("+jtZone+")"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return derive(t, a, func(f *dtf) { f.zone = jzoneOf(a[1].R) })
		}),
		"getResolverFields()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"withResolverFields([Ljava/time/temporal/TemporalField;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"withResolverFields(Ljava/util/Set;)"+dtfD, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"format("+jtAcc+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.formatTemporal(self(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.str(s), nil
		}),
		"formatTo("+jtAcc+"Ljava/lang/Appendable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("appendable")
			}
			s, exc := t.formatTemporal(self(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			_, exc = t.vcall(a[2].R, "append", "("+cs+")Ljava/lang/Appendable;", t.str(s))
			return void, exc
		}),
		"parse("+cs+")"+jtAcc, nat(func(t *Thread, a []Value) (Value, *Object) { return parsedRet(t, self(a), a[1].R, nil) }),
		"parse("+cs+jtQuery+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("query")
			}
			return parsedRet(t, self(a), a[1].R, a[2].R)
		}),
		"parseBest("+cs+"["+jtQuery+")"+jtAcc, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("queries")
			}
			qs := a[2].R.native.([]*Object)
			if len(qs) < 2 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "At least two queries must be specified")
			}
			p, exc := t.parseText(self(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			for _, q := range qs {
				r, exc := t.vcall(q, "queryFrom", "("+jtAcc+")"+obj, Ref(p))
				if exc == nil {
					return r, nil
				}
				if !exc.class.isSubclassOfName("java/lang/RuntimeException") {
					return void, exc
				}
			}
			return void, t.throwNew("java/time/DateTimeException", "Unable to convert parsed text using any of the specified queries")
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			for i := range self(a).items {
				b.WriteString(self(a).items[i].String())
			}
			s := b.String()
			if len(self(a).items) == 1 && self(a).items[0].kind == 'g' {
				s = s[1 : len(s)-1]
			}
			return t.str(s), nil
		}),
	)
	clinits["java/time/format/DateTimeFormatter"] = func(t *Thread, c *Class) *Object {
		for name, items := range isoFormats {
			setStatic(c, name, Ref(t.newDtf(&dtf{items: items, strict: true})))
		}
		return nil
	}
	defGoClass("java/time/format/Parsed$Query", "", []string{"java/time/temporal/TemporalQuery"},
		"queryFrom("+jtAcc+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[1].R.native.(*parsed)
			if a[0].R.native.(byte) == 'e' {
				var ex int64
				if p != nil {
					ex = p.excess
				}
				return Ref(t.perObj(jper{d: int32(ex)})), nil
			}
			return Ref(t.vm.box(Bool(false), 'Z')), nil
		}),
	)
	pof := func(a []Value) *parsed { return a[0].R.native.(*parsed) }
	defGoClass("java/time/format/Parsed", "", []string{jtAccName},
		"isSupported("+jtField+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				if a[1].R == nil {
					return Bool(false), nil
				}
				return t.vcall(a[1].R, "isSupportedBy", "("+jtAcc+")Z", a[0])
			}
			return Bool(pof(a).supports(f)), nil
		}),
		"getLong("+jtField+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				if a[1].R == nil {
					return void, t.npe("field")
				}
				return t.vcall(a[1].R, "getFrom", "("+jtAcc+")J", a[0])
			}
			n, err := pof(a).getLong(f)
			if err != nil {
				return void, t.jthrow(err)
			}
			return Long(n), nil
		}),
		"get("+jtField+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				r, exc := t.vcall(a[1].R, "getFrom", "("+jtAcc+")J", a[0])
				return Int(int32(r.J())), exc
			}
			n, err := pof(a).getLong(f)
			if err != nil {
				return void, t.jthrow(err)
			}
			return Int(int32(n)), nil
		}),
		"range("+jtField+")"+jtRange, nat(func(t *Thread, a []Value) (Value, *Object) {
			f := enumOrd(a[1].R, cfClass)
			if f < 0 {
				return t.vcall(a[1].R, "rangeRefinedBy", "("+jtAcc+")"+jtRange, a[0])
			}
			if !pof(a).supports(f) {
				return void, t.throwNew("java/time/temporal/UnsupportedTemporalTypeException", "Unsupported field: "+fieldNames[f])
			}
			return Ref(t.rangeObj(fieldRanges[f])), nil
		}),
		"query("+jtQuery+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("query")
			}
			return t.vcall(a[1].R, "queryFrom", "("+jtAcc+")"+obj, a[0])
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pof(a).String()), nil }),
	)
}

const jtAccName = "java/time/temporal/TemporalAccessor"

// TemporalQueries: Go queries with a byte payload naming them.
func init() {
	const obj = "Ljava/lang/Object;"
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	query := func(c byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/time/temporal/TemporalQueries$Query", c)), nil
		})
	}
	reg("java/time/temporal/TemporalQueries",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"zoneId()"+jtQuery, query('z'),
		"chronology()"+jtQuery, query('c'),
		"precision()"+jtQuery, query('p'),
		"zone()"+jtQuery, query('Z'),
		"offset()"+jtQuery, query('o'),
		"localDate()"+jtQuery, query('d'),
		"localTime()"+jtQuery, query('t'),
	)
	names := map[byte]string{'z': "ZoneId", 'c': "Chronology", 'p': "Precision", 'Z': "Zone", 'o': "Offset", 'd': "LocalDate", 't': "LocalTime"}
	defGoClass("java/time/temporal/TemporalQueries$Query", "", []string{"java/time/temporal/TemporalQuery"},
		"queryFrom("+jtAcc+")"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			if o == nil {
				return void, t.npe("temporal")
			}
			c := a[0].R.native.(byte)
			v := tvOf(o)
			p, _ := o.native.(*parsed)
			switch c {
			case 'z', 'Z':
				if v != nil {
					if v.k == kZDT {
						return Ref(t.zoneObj(v.zone)), nil
					}
					if c == 'Z' && hasOff(v.k) {
						return Ref(t.zoneObj(offsetZone(v.off))), nil
					}
					return void, nil
				}
				if p != nil {
					if p.zone != nil {
						return Ref(t.zoneObj(p.zone)), nil
					}
					if off, ok := p.fields[fOffsetSeconds]; ok && c == 'Z' {
						return Ref(t.zoneObj(offsetZone(int32(off)))), nil
					}
					return void, nil
				}
				if jzoneOf(o) != nil {
					return Ref(o), nil
				}
				if c == 'z' {
					return void, nil
				}
				fallthrough
			case 'o':
				ok, exc := t.accSupports(o, fOffsetSeconds)
				if exc != nil || !ok {
					return void, exc
				}
				n, exc := t.accGetLong(o, fOffsetSeconds)
				if exc != nil {
					return void, exc
				}
				return Ref(t.zoneObj(offsetZone(int32(n)))), nil
			case 'd', 't':
				f, k := fEpochDay, byte(kDate)
				if c == 't' {
					f, k = fNanoOfDay, kTime
				}
				ok, exc := t.accSupports(o, f)
				if exc != nil || !ok {
					return void, exc
				}
				r, exc := t.accessorTval(o, k)
				if exc != nil {
					return void, exc
				}
				return Ref(t.newTV(r)), nil
			case 'p':
				if v == nil {
					return void, nil
				}
				switch v.k {
				case kDate:
					return t.unitRet(uDays)
				case kYear:
					return t.unitRet(uYears)
				case kYM:
					return t.unitRet(uMonths)
				case kMD:
					return void, nil
				}
				return t.unitRet(uNanos)
			}
			return void, nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(names[a[0].R.native.(byte)]), nil
		}),
	)
}

func (t *Thread) unitRet(u int) (Value, *Object) {
	o, exc := t.unitObj(u)
	return Ref(o), exc
}

// DateTimeFormatter's ParsePosition forms, and toFormat.
func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const cs = "Ljava/lang/CharSequence;"
	const pp = "Ljava/text/ParsePosition;"
	// parseAt parses from the position's index; it returns the state
	// and the end, or ^(the error index) after setting it.
	parseAt := func(t *Thread, a []Value) (*pstate, int, string, *Object) {
		if a[1].R == nil || a[2].R == nil {
			return nil, 0, "", t.npe("")
		}
		so, exc := t.toStringObj(a[1].R)
		if exc != nil {
			return nil, 0, "", exc
		}
		s := GoString(so)
		p := posOf(a[2].R)
		st := &pstate{s: []rune(s), fields: map[int]int64{}}
		if p.index < 0 || int(p.index) > len(st.s) {
			return nil, 0, "", t.throwNew("java/lang/IndexOutOfBoundsException", "")
		}
		end := parseItems(a[0].R.native.(*dtf).items, st, int(p.index))
		if end < 0 {
			p.errorIndex = int32(^end)
		} else {
			p.index = int32(end)
		}
		return st, end, s, nil
	}
	reg("java/time/format/DateTimeFormatter",
		"parse("+cs+pp+")"+jtAcc, nat(func(t *Thread, a []Value) (Value, *Object) {
			st, end, s, exc := parseAt(t, a)
			if exc != nil {
				return void, exc
			}
			if end < 0 {
				return void, t.dtParseException("Text '"+abbrev(s)+"' could not be parsed at index "+itoa(^end), t.vm.NewString(s), ^end, nil)
			}
			p, err := resolveParsed(st, a[0].R.native.(*dtf).strict, a[0].R.native.(*dtf).zone)
			if err != nil {
				return void, t.dtParseException("Text '"+abbrev(s)+"' could not be parsed: "+err.Error(), t.vm.NewString(s), 0, t.jthrow(err))
			}
			return Ref(t.vm.newGo("java/time/format/Parsed", p)), nil
		}),
		"parseUnresolved("+cs+pp+")"+jtAcc, nat(func(t *Thread, a []Value) (Value, *Object) {
			st, end, _, exc := parseAt(t, a)
			if exc != nil || end < 0 {
				return void, exc
			}
			return Ref(t.vm.newGo("java/time/format/Parsed", &parsed{fields: st.fields, zone: st.zone})), nil
		}),
		"toFormat()Ljava/text/Format;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "DateTimeFormatter.toFormat")
		}),
		"toFormat("+jtQuery+")Ljava/text/Format;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "DateTimeFormatter.toFormat")
		}),
	)
}
