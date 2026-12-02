package vm

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"sync"
)

// The natives of the java.text number formats, Currency and the
// java.util format exceptions.

func (f *dfmt) clone() any {
	c := *f
	if f.choice != nil {
		ch := *f.choice
		ch.limits = append([]float64(nil), ch.limits...)
		ch.formats = append([]string(nil), ch.formats...)
		c.choice = &ch
	}
	return &c
}

func (s *dsyms) clone() any { c := *s; return &c }

// choiceFmt is a ChoiceFormat's limits and formats.
type choiceFmt struct {
	limits  []float64
	formats []string
}

// applyChoice is ChoiceFormat.applyPattern: it returns the
// IllegalArgumentException's message for a bad pattern.
func applyChoice(p string) (*choiceFmt, string) {
	var seg [2]strings.Builder
	part := 0
	c := &choiceFmt{}
	start, old := 0.0, math.NaN()
	inQuote := false
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		ch := rs[i]
		switch {
		case ch == '\'':
			if i+1 < len(rs) && rs[i+1] == '\'' {
				seg[part].WriteRune(ch)
				i++
			} else {
				inQuote = !inQuote
			}
		case inQuote:
			seg[part].WriteRune(ch)
		case ch == '<' || ch == '#' || ch == '≤':
			s := strings.TrimSpace(seg[0].String())
			if s == "" {
				return nil, "Each interval must contain a number before a format"
			}
			switch s {
			case "∞":
				start = math.Inf(1)
			case "-∞":
				start = math.Inf(-1)
			default:
				v, err := strconv.ParseFloat(s, 64)
				if err != nil && !strings.Contains(err.Error(), "range") {
					return nil, "Each interval must contain a number before a format"
				}
				start = v
			}
			if ch == '<' && !math.IsInf(start, 0) {
				start = math.Nextafter(start, math.Inf(1))
			}
			if start <= old {
				return nil, "Incorrect order of intervals, must be in ascending order"
			}
			seg[0].Reset()
			part = 1
		case ch == '|':
			c.limits = append(c.limits, start)
			c.formats = append(c.formats, seg[1].String())
			old = start
			seg[1].Reset()
			part = 0
		default:
			seg[part].WriteRune(ch)
		}
	}
	if part == 1 {
		c.limits = append(c.limits, start)
		c.formats = append(c.formats, seg[1].String())
	}
	return c, ""
}

func (c *choiceFmt) toPattern() string {
	var b strings.Builder
	for i, lim := range c.limits {
		if i != 0 {
			b.WriteByte('|')
		}
		less := math.Nextafter(lim, math.Inf(-1))
		if math.Abs(math.Remainder(lim, 1)) < math.Abs(math.Remainder(less, 1)) {
			b.WriteString(primString(Double(lim), 'D'))
			b.WriteByte('#')
		} else {
			switch {
			case math.IsInf(lim, 1):
				b.WriteString("∞")
			case math.IsInf(lim, -1):
				b.WriteString("-∞")
			default:
				b.WriteString(primString(Double(less), 'D'))
			}
			b.WriteByte('<')
		}
		text := c.formats[i]
		quote := strings.ContainsAny(text, "<#≤|")
		if quote {
			b.WriteByte('\'')
		}
		b.WriteString(strings.ReplaceAll(text, "'", "''"))
		if quote {
			b.WriteByte('\'')
		}
	}
	return b.String()
}

func (c *choiceFmt) format(x float64) string {
	i := 0
	for ; i < len(c.limits); i++ {
		if !(x >= c.limits[i]) {
			break
		}
	}
	i--
	if i < 0 {
		i = 0
	}
	if i >= len(c.formats) {
		return ""
	}
	return c.formats[i]
}

// currency is a java.util.Currency.
type currency struct {
	code   string
	digits int32
	num    int32
	name   string
}

var currencies = map[string]currency{
	"USD": {"USD", 2, 840, "US Dollar"}, "EUR": {"EUR", 2, 978, "Euro"}, "GBP": {"GBP", 2, 826, "British Pound"},
	"JPY": {"JPY", 0, 392, "Japanese Yen"}, "CNY": {"CNY", 2, 156, "Chinese Yuan"}, "INR": {"INR", 2, 356, "Indian Rupee"},
	"CAD": {"CAD", 2, 124, "Canadian Dollar"}, "AUD": {"AUD", 2, 36, "Australian Dollar"}, "CHF": {"CHF", 2, 756, "Swiss Franc"},
	"KRW": {"KRW", 0, 410, "South Korean Won"}, "BRL": {"BRL", 2, 986, "Brazilian Real"}, "RUB": {"RUB", 2, 643, "Russian Ruble"},
	"PLN": {"PLN", 2, 985, "Polish Zloty"}, "SEK": {"SEK", 2, 752, "Swedish Krona"}, "NOK": {"NOK", 2, 578, "Norwegian Krone"},
	"DKK": {"DKK", 2, 208, "Danish Krone"}, "CZK": {"CZK", 2, 203, "Czech Koruna"}, "MXN": {"MXN", 2, 484, "Mexican Peso"},
	"HKD": {"HKD", 2, 344, "Hong Kong Dollar"}, "SGD": {"SGD", 2, 702, "Singapore Dollar"}, "NZD": {"NZD", 2, 554, "New Zealand Dollar"},
	"ZAR": {"ZAR", 2, 710, "South African Rand"}, "TRY": {"TRY", 2, 949, "Turkish Lira"}, "XXX": {"XXX", -1, 999, "Unknown Currency"},
}

// currencySymbol is a currency's symbol in a locale: en_US's, which
// spells out most currencies' codes.
func currencySymbol(code string, l locale) string {
	if s, c := currencyOf(l.country); c == code {
		return s
	}
	switch code {
	case "USD":
		return "$"
	case "EUR":
		return "€"
	case "GBP":
		return "£"
	case "JPY":
		return "¥"
	case "XXX":
		return "¤"
	}
	if l.lang == "en" && l.country == "US" {
		switch code {
		case "CAD":
			return "CA$"
		case "AUD":
			return "A$"
		case "CNY":
			return "CN¥"
		case "INR":
			return "₹"
		case "KRW":
			return "₩"
		case "BRL":
			return "R$"
		case "MXN":
			return "MX$"
		case "HKD":
			return "HK$"
		case "NZD":
			return "NZ$"
		}
	}
	return code
}

var currencyObjs sync.Map // code -> *Object

func (t *Thread) currencyObj(code string) (*Object, *Object) {
	if o, ok := currencyObjs.Load(code); ok {
		return o.(*Object), nil
	}
	c, ok := currencies[code]
	if !ok {
		if len(code) != 3 {
			return nil, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		return nil, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	o := t.vm.alloc(t.vm.mustLoad("java/util/Currency"))
	o.native = &c
	act, _ := currencyObjs.LoadOrStore(code, o)
	return act.(*Object), nil
}

func init() {
	const s = "Ljava/lang/String;"
	const nfc = "java/text/NumberFormat"
	const dfc = "java/text/DecimalFormat"
	const dsc = "java/text/DecimalFormatSymbols"
	const cfc = "java/text/ChoiceFormat"
	const sbD = "Ljava/lang/StringBuffer;"
	const fpD = "Ljava/text/FieldPosition;"
	const ppD = "Ljava/text/ParsePosition;"
	const nfD = "Ljava/text/NumberFormat;"
	const locD = "Ljava/util/Locale;"
	const curD = "Ljava/util/Currency;"
	const rmD = "Ljava/math/RoundingMode;"
	const numD = "Ljava/lang/Number;"
	const iae = "java/lang/IllegalArgumentException"

	// ---- the format exceptions ----
	msgOnly := func(class string, msg func(string) string) {
		reg(class,
			"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				th := throwableOf(a[0].R)
				th.extra = jstr(a[1])
				th.message = t.vm.NewString(msg(jstr(a[1])))
				t.fillInStackTrace(a[0].R)
				return void, nil
			}),
			"getMessage()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
		)
	}
	raw := func(o *Object) string {
		if v, ok := throwableOf(o).extra.(string); ok {
			return v
		}
		return GoString(throwableOf(o).message)
	}
	rawGetter := func(class, name string) {
		reg(class, name+"()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(raw(a[0].R)), nil }))
	}
	msgOnly("java/util/DuplicateFormatFlagsException", func(f string) string { return "Flags = '" + f + "'" })
	rawGetter("java/util/DuplicateFormatFlagsException", "getFlags")
	msgOnly("java/util/IllegalFormatFlagsException", func(f string) string { return "Flags = '" + f + "'" })
	rawGetter("java/util/IllegalFormatFlagsException", "getFlags")
	msgOnly("java/util/UnknownFormatFlagsException", func(f string) string { return "Flags = " + f })
	rawGetter("java/util/UnknownFormatFlagsException", "getFlags")
	msgOnly("java/util/UnknownFormatConversionException", func(c string) string { return "Conversion = '" + c + "'" })
	rawGetter("java/util/UnknownFormatConversionException", "getConversion")
	msgOnly("java/util/MissingFormatArgumentException", func(c string) string { return "Format specifier '" + c + "'" })
	rawGetter("java/util/MissingFormatArgumentException", "getFormatSpecifier")
	msgOnly("java/util/MissingFormatWidthException", func(c string) string { return c })
	rawGetter("java/util/MissingFormatWidthException", "getFormatSpecifier")
	intExc := func(class, getter string, msg func(int32) string) {
		reg(class,
			"<init>(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				th := throwableOf(a[0].R)
				th.extra = a[1].I()
				th.message = t.vm.NewString(msg(a[1].I()))
				t.fillInStackTrace(a[0].R)
				return void, nil
			}),
			getter+"()I", nat(func(t *Thread, a []Value) (Value, *Object) {
				th := throwableOf(a[0].R)
				if v, ok := th.extra.(int32); ok {
					return Int(v), nil
				}
				n, _ := strconv.ParseInt(strings.TrimPrefix(GoString(th.message), "Code point = 0x"), 16, 32)
				if !strings.HasPrefix(GoString(th.message), "Code point") {
					n, _ = strconv.ParseInt(GoString(th.message), 10, 32)
				}
				return Int(int32(n)), nil
			}),
			"getMessage()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
		)
	}
	intExc("java/util/IllegalFormatPrecisionException", "getPrecision", func(i int32) string { return itoa(i) })
	intExc("java/util/IllegalFormatWidthException", "getWidth", func(i int32) string { return itoa(i) })
	intExc("java/util/IllegalFormatCodePointException", "getCodePoint", func(i int32) string {
		return "Code point = 0x" + strconv.FormatUint(uint64(uint32(i)), 16)
	})
	reg("java/util/IllegalFormatConversionException",
		"<init>(CLjava/lang/Class;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			th := throwableOf(a[0].R)
			name, exc := t.vcall(a[2].R, "getName", "()"+s)
			if exc != nil {
				return void, exc
			}
			th.extra = [2]any{uint16(a[1].I()), a[2].R}
			th.message = t.vm.NewString(string(rune(a[1].I())) + " != " + jstr(name))
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getConversion()C", nat(func(t *Thread, a []Value) (Value, *Object) {
			if x, ok := throwableOf(a[0].R).extra.([2]any); ok {
				return Int(int32(x[0].(uint16))), nil
			}
			m := GoString(throwableOf(a[0].R).message)
			if m == "" {
				return Int(0), nil
			}
			return Int(int32(m[0])), nil
		}),
		"getArgumentClass()Ljava/lang/Class;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if x, ok := throwableOf(a[0].R).extra.([2]any); ok {
				return Ref(x[1].(*Object)), nil
			}
			return Ref(nil), nil
		}),
		"getMessage()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
	)
	reg("java/util/FormatFlagsConversionMismatchException",
		"<init>("+s+"C)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			th := throwableOf(a[0].R)
			th.message = t.vm.NewString("Conversion = " + string(rune(a[2].I())) + ", Flags = " + jstr(a[1]))
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getFlags()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := GoString(throwableOf(a[0].R).message)
			return t.str(m[strings.LastIndex(m, "= ")+2:]), nil
		}),
		"getConversion()C", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := GoString(throwableOf(a[0].R).message)
			return Int(int32([]rune(m)[len("Conversion = ")])), nil
		}),
		"getMessage()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
	)

	// ---- Currency ----
	curOf := func(o *Object) *currency { return o.native.(*currency) }
	reg("java/util/Currency",
		"getInstance("+s+")"+curD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			o, exc := t.currencyObj(jstr(a[0]))
			return Ref(o), exc
		}),
		"getInstance("+locD+")"+curD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			l := t.localeOf(a[0].R)
			if l.country == "" {
				return Value{}, t.throwNew(iae, "")
			}
			_, code := currencyOf(l.country)
			if code == "XXX" {
				return Ref(nil), nil
			}
			o, exc := t.currencyObj(code)
			return Ref(o), exc
		}),
		"getAvailableCurrencies()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var xs []*Object
			for code := range currencies {
				o, exc := t.currencyObj(code)
				if exc != nil {
					return Value{}, exc
				}
				xs = append(xs, o)
			}
			o, exc := t.newColl("java/util/HashSet", xs)
			return Ref(o), exc
		}),
		"getCurrencyCode()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(curOf(a[0].R).code), nil }),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(curOf(a[0].R).code), nil }),
		"getSymbol()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str(currencySymbol(curOf(a[0].R).code, t.defaultLocale())), nil
		}),
		"getSymbol("+locD+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return t.str(currencySymbol(curOf(a[0].R).code, t.localeOf(a[1].R))), nil
		}),
		"getDefaultFractionDigits()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(curOf(a[0].R).digits), nil }),
		"getNumericCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(curOf(a[0].R).num), nil }),
		"getNumericCodeAsString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			n := itoa(curOf(a[0].R).num)
			for len(n) < 3 {
				n = "0" + n
			}
			return t.str(n), nil
		}),
		"getDisplayName()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(curOf(a[0].R).name), nil }),
		"getDisplayName("+locD+")"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(curOf(a[0].R).name), nil }),
	)

	// ---- DecimalFormatSymbols ----
	symOf := func(t *Thread, o *Object) *dsyms {
		if y, ok := o.native.(*dsyms); ok {
			return y
		}
		y := symbolsFor(t.defaultLocale())
		o.native = &y
		return &y
	}
	newSyms := func(t *Thread, l locale) *Object {
		o := t.vm.alloc(t.vm.mustLoad(dsc))
		y := symbolsFor(l)
		o.native = &y
		return o
	}
	charProp := func(get func(*dsyms) *rune) []any {
		return []any{
			nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(*get(symOf(t, a[0].R)))), nil }),
			nat(func(t *Thread, a []Value) (Value, *Object) { *get(symOf(t, a[0].R)) = rune(a[1].I()); return void, nil }),
		}
	}
	strProp := func(get func(*dsyms) *string) []any {
		return []any{
			nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(*get(symOf(t, a[0].R))), nil }),
			nat(func(t *Thread, a []Value) (Value, *Object) {
				if a[1].R == nil {
					return void, t.npe("")
				}
				*get(symOf(t, a[0].R)) = jstr(a[1])
				return void, nil
			}),
		}
	}
	symArgs := []any{
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			y := symbolsFor(t.defaultLocale())
			a[0].R.native = &y
			return void, nil
		}),
		"<init>(" + locD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			y := symbolsFor(t.localeOf(a[1].R))
			a[0].R.native = &y
			return void, nil
		}),
		"getAvailableLocales()[" + locD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/util/Locale", []*Object{t.newLocale(locale{lang: "en", country: "US"})})), nil
		}),
		"getInstance()L" + dsc + ";", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(newSyms(t, t.defaultLocale())), nil }),
		"getInstance(" + locD + ")L" + dsc + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			return Ref(newSyms(t, t.localeOf(a[0].R))), nil
		}),
		"getLocale()" + locD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newLocale(symOf(t, a[0].R).loc)), nil }),
		"getCurrency()" + curD, nat(func(t *Thread, a []Value) (Value, *Object) {
			y := symOf(t, a[0].R)
			if y.curObj != nil {
				return Ref(y.curObj), nil
			}
			o, exc := t.currencyObj(y.intl)
			if exc != nil {
				return Ref(nil), nil
			}
			return Ref(o), nil
		}),
		"setCurrency(" + curD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			y := symOf(t, a[0].R)
			c := curOf(a[1].R)
			y.curObj, y.intl, y.cur = a[1].R, c.code, currencySymbol(c.code, y.loc)
			return void, nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			symOf(t, a[0].R)
			return Ref(cloneObject(a[0].R)), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			x, y := *symOf(t, a[0].R), *symOf(t, a[1].R)
			x.curObj, y.curObj = nil, nil
			return Bool(x == y), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			y := symOf(t, a[0].R)
			return Int(int32(y.zero)*37*37 + int32(y.group)*37 + int32(y.decimal)), nil
		}),
	}
	for _, p := range []struct {
		name string
		get  func(*dsyms) *rune
	}{
		{"ZeroDigit", func(y *dsyms) *rune { return &y.zero }},
		{"GroupingSeparator", func(y *dsyms) *rune { return &y.group }},
		{"DecimalSeparator", func(y *dsyms) *rune { return &y.decimal }},
		{"PerMill", func(y *dsyms) *rune { return &y.perMill }},
		{"Percent", func(y *dsyms) *rune { return &y.percent }},
		{"Digit", func(y *dsyms) *rune { return &y.digit }},
		{"PatternSeparator", func(y *dsyms) *rune { return &y.patSep }},
		{"MinusSign", func(y *dsyms) *rune { return &y.minus }},
		{"MonetaryDecimalSeparator", func(y *dsyms) *rune { return &y.monDecimal }},
		{"MonetaryGroupingSeparator", func(y *dsyms) *rune { return &y.monGroup }},
	} {
		fs := charProp(p.get)
		symArgs = append(symArgs, "get"+p.name+"()C", fs[0], "set"+p.name+"(C)V", fs[1])
	}
	for _, p := range []struct {
		name string
		get  func(*dsyms) *string
	}{
		{"Infinity", func(y *dsyms) *string { return &y.inf }},
		{"NaN", func(y *dsyms) *string { return &y.nan }},
		{"CurrencySymbol", func(y *dsyms) *string { return &y.cur }},
		{"InternationalCurrencySymbol", func(y *dsyms) *string { return &y.intl }},
		{"ExponentSeparator", func(y *dsyms) *string { return &y.exp }},
	} {
		fs := strProp(p.get)
		symArgs = append(symArgs, "get"+p.name+"()"+s, fs[0], "set"+p.name+"("+s+")V", fs[1])
	}
	reg(dsc, symArgs...)

	// ---- NumberFormat and DecimalFormat ----
	newDF := func(t *Thread, pattern string, l locale) *Object {
		o := t.vm.alloc(t.vm.mustLoad(dfc))
		f := newNF()
		f.sym = symbolsFor(l)
		f.applyPattern(pattern, false)
		o.native = f
		return o
	}
	nonEn := func(l locale) bool {
		switch l.lang {
		case "en", "ja", "zh", "ko", "":
			return false
		}
		return true
	}
	factory := func(kind int, withLoc bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			l := t.defaultLocale()
			if withLoc {
				if a[0].R == nil {
					return Value{}, t.npe("")
				}
				l = t.localeOf(a[0].R)
			}
			var o *Object
			switch kind {
			case 0:
				o = newDF(t, "#,##0.###", l)
			case 1:
				o = newDF(t, "#,##0", l)
				f := nfOf(o)
				f.setMaxFrac(0)
				f.decAlways = false
				f.parseInt = true
			case 2:
				p := "¤#,##0.00"
				if nonEn(l) {
					p = "#,##0.00 ¤"
				}
				o = newDF(t, p, l)
				f := nfOf(o)
				if c, ok := currencies[f.sym.intl]; ok && c.digits >= 0 {
					f.setMinFrac(int(c.digits))
					f.setMaxFrac(int(c.digits))
				}
			case 3:
				p := "#,##0%"
				if nonEn(l) {
					p = "#,##0 %"
				}
				o = newDF(t, p, l)
			}
			return Ref(o), nil
		})
	}
	sbAppend := func(t *Thread, sb *Object, str string, fpo *Object, fields [4]int) (Value, *Object) {
		base := 0
		if b, ok := sb.native.(*strBuf); ok {
			base = len(b.b)
		}
		if fpo != nil {
			if p, ok := fpo.native.(*fieldPos); ok {
				switch p.field {
				case nfIntField:
					p.begin, p.end = int32(base+fields[0]), int32(base+fields[1])
				case nfFracField:
					p.begin, p.end = int32(base+fields[2]), int32(base+fields[3])
				}
			}
		}
		return t.vcall(sb, "append", "("+s+")"+sbD, t.str(str))
	}
	// longLike reports whether a Number formats through format(long).
	longLike := func(o *Object) bool {
		switch o.class.Name {
		case "java/lang/Long", "java/lang/Integer", "java/lang/Short", "java/lang/Byte",
			"java/util/concurrent/atomic/AtomicInteger", "java/util/concurrent/atomic/AtomicLong":
			return true
		}
		return false
	}
	numberFormatObj := func(t *Thread, a []Value) (Value, *Object) {
		o := a[1].R
		if o == nil || !o.class.isSubclassOfName("java/lang/Number") {
			return Value{}, t.throwNew(iae, "Cannot format given Object as a Number")
		}
		if longLike(o) || o.class.Name == "java/math/BigInteger" && func() bool {
			v, _ := t.vcall(o, "bitLength", "()I")
			return v.I() < 64
		}() {
			v, exc := t.vcall(o, "longValue", "()J")
			if exc != nil {
				return Value{}, exc
			}
			return t.vcall(a[0].R, "format", "(J"+sbD+fpD+")"+sbD, v, a[2], a[3])
		}
		v, exc := t.vcall(o, "doubleValue", "()D")
		if exc != nil {
			return Value{}, exc
		}
		return t.vcall(a[0].R, "format", "(D"+sbD+fpD+")"+sbD, v, a[2], a[3])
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
	formatPrim := func(desc string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "format", "("+desc+sbD+fpD+")"+sbD, a[1], Ref(newSB(t)), Ref(newFP(t)))
			if exc != nil {
				return Value{}, exc
			}
			str, exc := t.toString(v.R)
			return t.str(str), exc
		})
	}
	getI := func(get func(*dfmt) int) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(get(nfOf(a[0].R)))), nil })
	}
	setI := func(set func(*dfmt, int)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { set(nfOf(a[0].R), int(a[1].I())); return void, nil })
	}
	hash := func(f *dfmt) int32 { return int32(min(f.maxInt, 309)*37 + min(f.maxFrac, 340)) }
	roundingGet := nat(func(t *Thread, a []Value) (Value, *Object) {
		cs, exc := t.enumConstants(t.vm.mustLoad("java/math/RoundingMode"))
		if exc != nil {
			return Value{}, exc
		}
		return Ref(cs[nfOf(a[0].R).round]), nil
	})
	roundingSet := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		nfOf(a[0].R).round = int(enumOf(a[1].R).ordinal)
		return void, nil
	})
	common := []any{
		"isGroupingUsed()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nfOf(a[0].R).groupingUsed), nil }),
		"setGroupingUsed(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R).groupingUsed = a[1].Z()
			return void, nil
		}),
		"getMaximumIntegerDigits()I", getI(func(f *dfmt) int { return f.maxInt }),
		"getMinimumIntegerDigits()I", getI(func(f *dfmt) int { return f.minInt }),
		"getMaximumFractionDigits()I", getI(func(f *dfmt) int { return f.maxFrac }),
		"getMinimumFractionDigits()I", getI(func(f *dfmt) int { return f.minFrac }),
		"setMaximumIntegerDigits(I)V", setI((*dfmt).setMaxInt),
		"setMinimumIntegerDigits(I)V", setI((*dfmt).setMinInt),
		"setMaximumFractionDigits(I)V", setI((*dfmt).setMaxFrac),
		"setMinimumFractionDigits(I)V", setI((*dfmt).setMinFrac),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R)
			return Ref(cloneObject(a[0].R)), nil
		}),
	}
	reg(nfc, append([]any{
		"format(Ljava/lang/Object;" + sbD + fpD + ")" + sbD, nat(numberFormatObj),
		"parseObject(" + s + ppD + ")Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "parse", "("+s+ppD+")"+numD, a[1], a[2])
		}),
		"format(D)" + s, formatPrim("D"),
		"format(J)" + s, formatPrim("J"),
		"parse(" + s + ")" + numD, nat(func(t *Thread, a []Value) (Value, *Object) {
			pp := t.newParsePos(0)
			v, exc := t.vcall(a[0].R, "parse", "("+s+ppD+")"+numD, a[1], Ref(pp))
			if exc != nil {
				return Value{}, exc
			}
			if p := posOf(pp); p.index == 0 {
				return Value{}, t.parseException("Unparseable number: \""+jstr(a[1])+"\"", p.errorIndex)
			}
			return v, nil
		}),
		"isParseIntegerOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nfOf(a[0].R).parseInt), nil }),
		"setParseIntegerOnly(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R).parseInt = a[1].Z()
			return void, nil
		}),
		"getInstance()" + nfD, factory(0, false),
		"getInstance(" + locD + ")" + nfD, factory(0, true),
		"getNumberInstance()" + nfD, factory(0, false),
		"getNumberInstance(" + locD + ")" + nfD, factory(0, true),
		"getIntegerInstance()" + nfD, factory(1, false),
		"getIntegerInstance(" + locD + ")" + nfD, factory(1, true),
		"getCurrencyInstance()" + nfD, factory(2, false),
		"getCurrencyInstance(" + locD + ")" + nfD, factory(2, true),
		"getPercentInstance()" + nfD, factory(3, false),
		"getPercentInstance(" + locD + ")" + nfD, factory(3, true),
		"getCompactNumberInstance()" + nfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.missing("NumberFormat.getCompactNumberInstance")
			return Value{}, t.throwMessage("java/lang/UnsupportedOperationException", "kc run: compact number formats are not supported")
		}),
		"getAvailableLocales()[" + locD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/util/Locale", []*Object{t.newLocale(locale{lang: "en", country: "US"})})), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(hash(nfOf(a[0].R))), nil }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[0].R.class != a[1].R.class {
				return Bool(a[0].R == a[1].R), nil
			}
			x, y := nfOf(a[0].R), nfOf(a[1].R)
			return Bool(x.maxInt == y.maxInt && x.minInt == y.minInt && x.maxFrac == y.maxFrac && x.minFrac == y.minFrac &&
				x.groupingUsed == y.groupingUsed && x.parseInt == y.parseInt), nil
		}),
		"getCurrency()" + curD, nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, t.uoe() }),
		"setCurrency(" + curD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"getRoundingMode()" + rmD, nat(func(t *Thread, a []Value) (Value, *Object) { return Value{}, t.uoe() }),
		"setRoundingMode(" + rmD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
	}, common...)...)

	initDF := func(t *Thread, o *Object, pattern string, y *dsyms) *Object {
		f := newNF()
		if y != nil {
			f.sym = *y
		} else {
			f.sym = symbolsFor(t.defaultLocale())
		}
		if msg := f.applyPattern(pattern, false); msg != "" {
			return t.throwNew(iae, msg)
		}
		o.native = f
		return nil
	}
	affixGet := func(get func(*dfmt) *string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(*get(nfOf(a[0].R))), nil })
	}
	affixSet := func(get func(*dfmt) (*string, **string)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			lit, pat := get(nfOf(a[0].R))
			*lit, *pat = jstr(a[1]), nil
			return void, nil
		})
	}
	dfFormat := func(t *Thread, a []Value, d decNum, nan, inf bool) (Value, *Object) {
		if a[2].R == nil || a[3].R == nil {
			return Value{}, t.npe("")
		}
		f := nfOf(a[0].R)
		str, fields, msg := f.formatDec(d, nan, inf)
		if msg != "" {
			return Value{}, t.throwNew("java/lang/ArithmeticException", msg)
		}
		return sbAppend(t, a[2].R, str, a[3].R, fields)
	}
	reg(dfc, append([]any{
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, initDF(t, a[0].R, "#,##0.###", nil)
		}),
		"<init>(" + s + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, initDF(t, a[0].R, jstr(a[1]), nil)
		}),
		"<init>(" + s + "L" + dsc + ";)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return void, initDF(t, a[0].R, jstr(a[1]), symOf(t, a[2].R))
		}),
		"format(Ljava/lang/Object;" + sbD + fpD + ")" + sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[1].R
			switch {
			case o == nil:
			case o.class.Name == "java/math/BigDecimal":
				v, exc := t.vcall(o, "toPlainString", "()"+s)
				if exc != nil {
					return Value{}, exc
				}
				return dfFormat(t, a, parseDec(jstr(v)), false, false)
			case o.class.Name == "java/math/BigInteger":
				v, exc := t.vcall(o, "toString", "()"+s)
				if exc != nil {
					return Value{}, exc
				}
				return dfFormat(t, a, parseDec(jstr(v)), false, false)
			}
			return numberFormatObj(t, a)
		}),
		"format(D" + sbD + fpD + ")" + sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			x := a[1].D()
			if math.IsNaN(x) {
				return dfFormat(t, a, decNum{}, true, false)
			}
			if math.IsInf(x, 0) {
				return dfFormat(t, a, decNum{n: new(big.Int), neg: x < 0}, false, true)
			}
			return dfFormat(t, a, floatDec(x), false, false)
		}),
		"format(J" + sbD + fpD + ")" + sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			x := a[1].J()
			n := new(big.Int).SetInt64(x)
			return dfFormat(t, a, decNum{n: n.Abs(n), neg: x < 0}, false, false)
		}),
		"parse(" + s + ppD + ")" + numD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return Value{}, t.npe("")
			}
			f := nfOf(a[0].R)
			p := posOf(a[2].R)
			text := []rune(jstr(a[1]))
			if int(p.index) > len(text) || p.index < 0 {
				p.errorIndex = p.index
				return Ref(nil), nil
			}
			r := f.parseText(text, int(p.index))
			if r.err >= 0 {
				p.errorIndex = int32(r.err)
				return Ref(nil), nil
			}
			p.index = int32(r.end)
			o, exc := t.parsedNumber(f, r)
			return Ref(o), exc
		}),
		"getDecimalFormatSymbols()L" + dsc + ";", nat(func(t *Thread, a []Value) (Value, *Object) {
			o := t.vm.alloc(t.vm.mustLoad(dsc))
			y := nfOf(a[0].R).sym
			o.native = &y
			return Ref(o), nil
		}),
		"setDecimalFormatSymbols(L" + dsc + ";)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := nfOf(a[0].R)
			f.sym = *symOf(t, a[1].R)
			f.expand()
			return void, nil
		}),
		"getPositivePrefix()" + s, affixGet(func(f *dfmt) *string { return &f.posPre }),
		"getPositiveSuffix()" + s, affixGet(func(f *dfmt) *string { return &f.posSuf }),
		"getNegativePrefix()" + s, affixGet(func(f *dfmt) *string { return &f.negPre }),
		"getNegativeSuffix()" + s, affixGet(func(f *dfmt) *string { return &f.negSuf }),
		"setPositivePrefix(" + s + ")V", affixSet(func(f *dfmt) (*string, **string) { return &f.posPre, &f.posPreP }),
		"setPositiveSuffix(" + s + ")V", affixSet(func(f *dfmt) (*string, **string) { return &f.posSuf, &f.posSufP }),
		"setNegativePrefix(" + s + ")V", affixSet(func(f *dfmt) (*string, **string) { return &f.negPre, &f.negPreP }),
		"setNegativeSuffix(" + s + ")V", affixSet(func(f *dfmt) (*string, **string) { return &f.negSuf, &f.negSufP }),
		"getMultiplier()I", getI(func(f *dfmt) int { return f.mult }),
		"setMultiplier(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R).mult = int(a[1].I())
			return void, nil
		}),
		"getGroupingSize()I", getI(func(f *dfmt) int { return f.grouping }),
		"setGroupingSize(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			n := a[1].I()
			if n < 0 || n > 127 {
				return void, t.throwNew(iae, "newValue is out of valid range. value: "+itoa(n))
			}
			nfOf(a[0].R).grouping = int(n)
			return void, nil
		}),
		"isDecimalSeparatorAlwaysShown()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nfOf(a[0].R).decAlways), nil }),
		"setDecimalSeparatorAlwaysShown(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R).decAlways = a[1].Z()
			return void, nil
		}),
		"isParseBigDecimal()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(nfOf(a[0].R).parseBig), nil }),
		"setParseBigDecimal(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			nfOf(a[0].R).parseBig = a[1].Z()
			return void, nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[0].R.class != a[1].R.class {
				return Bool(false), nil
			}
			x, y := *nfOf(a[0].R), *nfOf(a[1].R)
			x.sym.curObj, y.sym.curObj = nil, nil
			return Bool(x.sym == y.sym && x.posPre == y.posPre && x.posSuf == y.posSuf && x.negPre == y.negPre &&
				x.negSuf == y.negSuf && x.minInt == y.minInt && x.maxInt == y.maxInt && x.minFrac == y.minFrac &&
				x.maxFrac == y.maxFrac && x.grouping == y.grouping && x.groupingUsed == y.groupingUsed &&
				x.mult == y.mult && x.decAlways == y.decAlways && x.exp == y.exp && x.minExp == y.minExp &&
				x.round == y.round && x.parseBig == y.parseBig && x.parseInt == y.parseInt), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := nfOf(a[0].R)
			return Int(hash(f)*37 + javaStringHash(f.posPre)), nil
		}),
		"toPattern()" + s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(nfOf(a[0].R).toPattern(false)), nil }),
		"toLocalizedPattern()" + s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(nfOf(a[0].R).toPattern(true)), nil }),
		"applyPattern(" + s + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if msg := nfOf(a[0].R).applyPattern(jstr(a[1]), false); msg != "" {
				return void, t.throwNew(iae, msg)
			}
			return void, nil
		}),
		"applyLocalizedPattern(" + s + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if msg := nfOf(a[0].R).applyPattern(jstr(a[1]), true); msg != "" {
				return void, t.throwNew(iae, msg)
			}
			return void, nil
		}),
		"getCurrency()" + curD, nat(func(t *Thread, a []Value) (Value, *Object) {
			y := &nfOf(a[0].R).sym
			if y.curObj != nil {
				return Ref(y.curObj), nil
			}
			o, exc := t.currencyObj(y.intl)
			if exc != nil {
				return Ref(nil), nil
			}
			return Ref(o), nil
		}),
		"setCurrency(" + curD + ")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f := nfOf(a[0].R)
			c := curOf(a[1].R)
			f.sym.curObj, f.sym.intl, f.sym.cur = a[1].R, c.code, currencySymbol(c.code, f.sym.loc)
			if f.currency && c.digits >= 0 {
				f.setMinFrac(int(c.digits))
				f.setMaxFrac(int(c.digits))
			}
			f.expand()
			return void, nil
		}),
		"getRoundingMode()" + rmD, roundingGet,
		"setRoundingMode(" + rmD + ")V", roundingSet,
	}, common...)...)

	// ---- ChoiceFormat ----
	choiceOf := func(o *Object) *choiceFmt {
		f := nfOf(o)
		if f.choice == nil {
			f.choice = &choiceFmt{}
		}
		return f.choice
	}
	setChoices := func(t *Thread, o *Object, lims, fmts *Object) *Object {
		if lims == nil || fmts == nil {
			return t.npe("")
		}
		ls, fs := lims.native.([]float64), fmts.native.([]*Object)
		if len(ls) != len(fs) {
			return t.throwNew(iae, "Array and limit arrays must be of the same length.")
		}
		c := choiceOf(o)
		c.limits = append([]float64(nil), ls...)
		c.formats = make([]string, len(fs))
		for i, x := range fs {
			if x == nil {
				return t.npe("")
			}
			c.formats[i] = GoString(x)
		}
		return nil
	}
	applyP := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		c, msg := applyChoice(jstr(a[1]))
		if msg != "" {
			return void, t.throwNew(iae, msg)
		}
		nfOf(a[0].R).choice = c
		return void, nil
	})
	choiceFormatD := func(t *Thread, a []Value, x float64) (Value, *Object) {
		if a[2].R == nil {
			return Value{}, t.npe("")
		}
		return t.vcall(a[2].R, "append", "("+s+")"+sbD, t.str(choiceOf(a[0].R).format(x)))
	}
	reg(cfc,
		"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = newNF()
			return applyP(t, a)
		}),
		"<init>([D[Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = newNF()
			return void, setChoices(t, a[0].R, a[1].R, a[2].R)
		}),
		"applyPattern("+s+")V", applyP,
		"toPattern()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(choiceOf(a[0].R).toPattern()), nil }),
		"setChoices([D[Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, setChoices(t, a[0].R, a[1].R, a[2].R)
		}),
		"getLimits()[D", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := choiceOf(a[0].R)
			o := t.vm.newPrimArray('D', len(c.limits))
			copy(o.native.([]float64), c.limits)
			return Ref(o), nil
		}),
		"getFormats()[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := choiceOf(a[0].R)
			xs := make([]*Object, len(c.formats))
			for i, f := range c.formats {
				xs[i] = t.vm.NewString(f)
			}
			return Ref(t.vm.NewObjectArray("java/lang/Object", xs)), nil
		}),
		"format(J"+sbD+fpD+")"+sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return choiceFormatD(t, a, float64(a[1].J()))
		}),
		"format(D"+sbD+fpD+")"+sbD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return choiceFormatD(t, a, a[1].D())
		}),
		"parse("+s+ppD+")"+numD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return Value{}, t.npe("")
			}
			c := choiceOf(a[0].R)
			text := jstr(a[1])
			p := posOf(a[2].R)
			start := int(p.index)
			furthest, best := start, math.NaN()
			rs := []rune(text)
			for i, f := range c.formats {
				fr := []rune(f)
				if start+len(fr) <= len(rs) && string(rs[start:start+len(fr)]) == f {
					end := start + len(fr)
					if end > furthest {
						furthest, best = end, c.limits[i]
						if furthest == len(rs) {
							break
						}
					}
				}
			}
			p.index = int32(furthest)
			if furthest == start {
				p.errorIndex = int32(furthest)
			}
			return Ref(t.vm.box(Double(best), 'D')), nil
		}),
		"nextDouble(D)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Double(math.Nextafter(a[0].D(), math.Inf(1))), nil
		}),
		"previousDouble(D)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Double(math.Nextafter(a[0].D(), math.Inf(-1))), nil
		}),
		"nextDouble(DZ)D", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].Z() {
				return Double(math.Nextafter(a[0].D(), math.Inf(1))), nil
			}
			return Double(math.Nextafter(a[0].D(), math.Inf(-1))), nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			choiceOf(a[0].R)
			return Ref(cloneObject(a[0].R)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := choiceOf(a[0].R)
			h := int32(len(c.limits))
			if len(c.formats) > 0 {
				h ^= javaStringHash(c.formats[len(c.formats)-1])
			}
			return Int(h), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[0].R.class != a[1].R.class {
				return Bool(false), nil
			}
			x, y := choiceOf(a[0].R), choiceOf(a[1].R)
			if len(x.limits) != len(y.limits) {
				return Bool(false), nil
			}
			for i := range x.limits {
				if x.limits[i] != y.limits[i] || x.formats[i] != y.formats[i] {
					return Bool(false), nil
				}
			}
			return Bool(true), nil
		}),
	)

	// DateFormat's numberFormat field.
	nfSlot := func(t *Thread) int { return t.vm.mustLoad("java/text/DateFormat").field("numberFormat", "").slot }
	reg("java/text/DateFormat",
		"getNumberFormat()"+nfD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o := a[0].R.fields[nfSlot(t)].R
			if o == nil {
				o = newDF(t, "#0", t.defaultLocale())
				f := nfOf(o)
				f.groupingUsed, f.parseInt = false, true
				a[0].R.fields[nfSlot(t)] = Ref(o)
			}
			return Ref(o), nil
		}),
		"setNumberFormat("+nfD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.fields[nfSlot(t)] = a[1]
			return void, nil
		}),
	)
}

func init() {
	reg("java/text/NumberFormat", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R.native == nil {
			a[0].R.native = newNF()
		}
		return void, nil
	}))
	reg("java/util/Currency", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
	reg("java/util/FormattableFlags", "<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }))
}
