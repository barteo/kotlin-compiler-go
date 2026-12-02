package vm

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

// java.text's NumberFormat, DecimalFormat, DecimalFormatSymbols and
// ChoiceFormat, following the JDK's algorithms: applyPattern, toPattern,
// rounding of a double's exact value, and parse. Locales: the symbols of
// a few languages; others get the US English ones.

// dsyms is a DecimalFormatSymbols.
type dsyms struct {
	zero, group, decimal, perMill, percent, digit, patSep, minus rune
	monDecimal, monGroup                                         rune
	exp, inf, nan, cur, intl                                     string
	loc                                                          locale
	curObj                                                       *Object // a Currency set explicitly, or nil
}

func symbolsFor(l locale) dsyms {
	s := dsyms{zero: '0', group: ',', decimal: '.', perMill: '‰', percent: '%', digit: '#', patSep: ';', minus: '-',
		exp: "E", inf: "∞", nan: "NaN", loc: l}
	switch l.lang {
	case "de", "es", "it", "nl", "pt", "id", "tr", "da", "el", "ro", "hr", "sl", "sr":
		s.group, s.decimal = '.', ','
	case "fr":
		s.group, s.decimal = ' ', ','
	case "ru", "pl", "cs", "sk", "sv", "nb", "no", "fi", "uk", "hu", "bg", "lt", "lv", "et":
		s.group, s.decimal = ' ', ','
	}
	if l.lang == "de" && (l.country == "CH" || l.country == "LI") {
		s.group, s.decimal = '’', '.'
	}
	s.monDecimal, s.monGroup = s.decimal, s.group
	s.cur, s.intl = currencyOf(l.country)
	return s
}

// currencyOf returns a country's currency symbol and ISO code.
func currencyOf(country string) (string, string) {
	switch country {
	case "":
		return "¤", "XXX"
	case "US":
		return "$", "USD"
	case "GB":
		return "£", "GBP"
	case "JP":
		return "￥", "JPY"
	case "CN":
		return "¥", "CNY"
	case "IN":
		return "₹", "INR"
	case "CA":
		return "$", "CAD"
	case "AU":
		return "$", "AUD"
	case "CH":
		return "CHF", "CHF"
	case "KR":
		return "₩", "KRW"
	case "BR":
		return "R$", "BRL"
	case "RU":
		return "₽", "RUB"
	case "PL":
		return "zł", "PLN"
	case "SE":
		return "kr", "SEK"
	case "DE", "FR", "IT", "ES", "NL", "AT", "BE", "PT", "FI", "IE", "GR", "LU", "SK", "SI", "EE", "LV", "LT":
		return "€", "EUR"
	}
	return "¤", "XXX"
}

// dfmt is a NumberFormat's state: a DecimalFormat's, or the base
// class's settings for another subclass.
type dfmt struct {
	sym                            dsyms
	posPre, posSuf, negPre, negSuf string  // expanded
	posPreP, posSufP               *string // the affixes' patterns, or nil if set literally
	negPreP, negSufP               *string
	minInt, maxInt, minFrac        int
	maxFrac                        int
	grouping                       int
	groupingUsed                   bool
	mult                           int
	decAlways                      bool
	exp                            bool
	minExp                         int
	round                          int // a RoundingMode ordinal
	parseBig, parseInt             bool
	currency                       bool // the pattern has a currency sign
	choice                         *choiceFmt
}

const (
	maxDigits   = math.MaxInt32
	curSign     = '¤'
	nfIntField  = 0
	nfFracField = 1
)

func strp(s string) *string { return &s }

// newNF returns the settings of a NumberFormat that isn't a DecimalFormat.
func newNF() *dfmt {
	return &dfmt{sym: symbolsFor(locale{lang: "en", country: "US"}), minInt: 1, maxInt: 40, maxFrac: 3,
		groupingUsed: true, grouping: 3, mult: 1, round: roundHalfEven,
		posPreP: strp(""), posSufP: strp(""), negPreP: strp("'-"), negSufP: strp(""), negPre: "-"}
}

func nfOf(o *Object) *dfmt {
	if f, ok := o.native.(*dfmt); ok {
		return f
	}
	f := newNF()
	o.native = f
	return f
}

func (f *dfmt) setMaxInt(n int) {
	f.maxInt = min(max(n, 0), maxDigits)
	if f.minInt > f.maxInt {
		f.minInt = f.maxInt
	}
}
func (f *dfmt) setMinInt(n int) {
	f.minInt = min(max(n, 0), maxDigits)
	if f.minInt > f.maxInt {
		f.maxInt = f.minInt
	}
}
func (f *dfmt) setMaxFrac(n int) {
	f.maxFrac = min(max(n, 0), maxDigits)
	if f.minFrac > f.maxFrac {
		f.minFrac = f.maxFrac
	}
}
func (f *dfmt) setMinFrac(n int) {
	f.minFrac = min(max(n, 0), maxDigits)
	if f.minFrac > f.maxFrac {
		f.maxFrac = f.minFrac
	}
}

// applyPattern is DecimalFormat.applyPattern: it returns the
// IllegalArgumentException's message for a malformed pattern.
func (f *dfmt) applyPattern(p string, localized bool) string {
	zero, group, dec, pct, pm, digit, sep, minus := '0', ',', '.', '%', '‰', '#', ';', '-'
	expStr := "E"
	if localized {
		s := f.sym
		zero, group, dec, pct, pm, digit, sep, minus, expStr = s.zero, s.group, s.decimal, s.percent, s.perMill, s.digit, s.patSep, s.minus, s.exp
	}
	rs := []rune(p)
	bad := func(what string) string { return what + " in pattern \"" + p + "\"" }
	gotNeg := false
	f.exp = false
	f.currency = false
	if len(rs) == 0 {
		f.posPreP, f.posSufP, f.negPreP, f.negSufP = strp(""), strp(""), strp("'-"), strp("")
		f.minInt, f.maxInt, f.minFrac, f.maxFrac = 0, maxDigits, 0, maxDigits
		f.expand()
		return ""
	}
	start := 0
	for j := 1; j >= 0 && start < len(rs); j-- {
		inQuote := false
		var prefix, suffix strings.Builder
		affix := &prefix
		decimalPos, mult, digitLeft, zeroCount, digitRight, groupingCount := -1, 1, 0, 0, 0, -1
		phase := 0
		for pos := start; pos < len(rs); pos++ {
			ch := rs[pos]
			switch phase {
			case 0, 2:
				if inQuote {
					if ch == '\'' {
						if pos+1 < len(rs) && rs[pos+1] == '\'' {
							pos++
							affix.WriteString("''")
						} else {
							inQuote = false
						}
						continue
					}
				} else {
					switch {
					case ch == digit || ch == zero || ch == group || ch == dec:
						phase = 1
						pos--
						continue
					case ch == curSign:
						doubled := pos+1 < len(rs) && rs[pos+1] == curSign
						if doubled {
							pos++
							affix.WriteString("'¤¤")
						} else {
							affix.WriteString("'¤")
						}
						f.currency = true
						continue
					case ch == '\'':
						if pos+1 < len(rs) && rs[pos+1] == '\'' {
							pos++
							affix.WriteString("''")
						} else {
							inQuote = true
						}
						continue
					case ch == sep:
						if phase == 0 || j == 0 {
							return "Unquoted special character '" + string(ch) + "' in pattern \"" + p + "\""
						}
						start = pos + 1
						pos = len(rs)
						continue
					case ch == pct:
						if mult != 1 {
							return bad("Too many percent/per mille characters")
						}
						mult = 100
						affix.WriteString("'%")
						continue
					case ch == pm:
						if mult != 1 {
							return bad("Too many percent/per mille characters")
						}
						mult = 1000
						affix.WriteString("'‰")
						continue
					case ch == minus:
						affix.WriteString("'-")
						continue
					}
				}
				affix.WriteRune(ch)
			case 1:
				if j == 0 {
					for pos < len(rs) {
						c := rs[pos]
						if c == digit || c == zero || c == group || c == dec {
							pos++
						} else if strings.HasPrefix(string(rs[pos:]), expStr) {
							pos += utf8.RuneCountInString(expStr)
						} else {
							pos--
							phase = 2
							affix = &suffix
							break
						}
					}
					continue
				}
				switch {
				case ch == digit:
					if zeroCount > 0 {
						digitRight++
					} else {
						digitLeft++
					}
					if groupingCount >= 0 && decimalPos < 0 {
						groupingCount++
					}
				case ch == zero:
					if digitRight > 0 {
						return bad("Unexpected '0'")
					}
					zeroCount++
					if groupingCount >= 0 && decimalPos < 0 {
						groupingCount++
					}
				case ch == group:
					groupingCount = 0
				case ch == dec:
					if decimalPos >= 0 {
						return bad("Multiple decimal separators")
					}
					decimalPos = digitLeft + zeroCount + digitRight
				case strings.HasPrefix(string(rs[pos:]), expStr):
					if f.exp {
						return bad("Multiple exponential symbols")
					}
					f.exp = true
					f.minExp = 0
					pos += utf8.RuneCountInString(expStr)
					for pos < len(rs) && rs[pos] == zero {
						f.minExp++
						pos++
					}
					if digitLeft+zeroCount < 1 || f.minExp < 1 {
						return "Malformed exponential pattern \"" + p + "\""
					}
					phase = 2
					affix = &suffix
					pos--
				default:
					phase = 2
					affix = &suffix
					pos--
				}
			}
		}
		if zeroCount == 0 && digitLeft > 0 && decimalPos >= 0 {
			n := decimalPos
			if n == 0 {
				n++
			}
			digitRight = digitLeft - n
			digitLeft = n - 1
			zeroCount = 1
		}
		if decimalPos < 0 && digitRight > 0 || decimalPos >= 0 && (decimalPos < digitLeft || decimalPos > digitLeft+zeroCount) || groupingCount == 0 || inQuote {
			return "Malformed pattern \"" + p + "\""
		}
		if j == 1 {
			f.posPreP, f.posSufP = strp(prefix.String()), strp(suffix.String())
			f.negPreP, f.negSufP = f.posPreP, f.posSufP
			total := digitLeft + zeroCount + digitRight
			eff := total
			if decimalPos >= 0 {
				eff = decimalPos
			}
			f.setMinInt(eff - digitLeft)
			if f.exp {
				f.setMaxInt(digitLeft + f.minInt)
			} else {
				f.setMaxInt(maxDigits)
			}
			if decimalPos >= 0 {
				f.setMaxFrac(total - decimalPos)
				f.setMinFrac(digitLeft + zeroCount - decimalPos)
			} else {
				f.setMaxFrac(0)
				f.setMinFrac(0)
			}
			f.groupingUsed = groupingCount > 0
			f.grouping = max(groupingCount, 0)
			f.mult = mult
			f.decAlways = decimalPos == 0 || decimalPos == total
		} else {
			f.negPreP, f.negSufP = strp(prefix.String()), strp(suffix.String())
			gotNeg = true
		}
	}
	if !gotNeg || *f.negPreP == *f.posPreP && *f.negSufP == *f.posSufP {
		f.negSufP = f.posSufP
		f.negPreP = strp("'-" + *f.posPreP)
	}
	f.expand()
	return ""
}

// expandAffix replaces an affix pattern's special characters with the
// symbols.
func (f *dfmt) expandAffix(p *string, literal string) string {
	if p == nil {
		return literal
	}
	var b strings.Builder
	rs := []rune(*p)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c == '\'' && i+1 < len(rs) {
			i++
			c = rs[i]
			switch c {
			case curSign:
				if i+1 < len(rs) && rs[i+1] == curSign {
					i++
					b.WriteString(f.sym.intl)
				} else {
					b.WriteString(f.sym.cur)
				}
				continue
			case '%':
				c = f.sym.percent
			case '‰':
				c = f.sym.perMill
			case '-':
				c = f.sym.minus
			}
		}
		b.WriteRune(c)
	}
	return b.String()
}

func (f *dfmt) expand() {
	f.posPre = f.expandAffix(f.posPreP, f.posPre)
	f.posSuf = f.expandAffix(f.posSufP, f.posSuf)
	f.negPre = f.expandAffix(f.negPreP, f.negPre)
	f.negSuf = f.expandAffix(f.negSufP, f.negSuf)
}

// toPattern is DecimalFormat.toPattern and toLocalizedPattern.
func (f *dfmt) toPattern(localized bool) string {
	s := f.sym
	zero, group, dec, digit, sep, exp := '0', ',', '.', '#', ';', "E"
	if localized {
		zero, group, dec, digit, sep, exp = s.zero, s.group, s.decimal, s.digit, s.patSep, s.exp
	}
	var b strings.Builder
	for j := 1; j >= 0; j-- {
		if j == 1 {
			f.appendAffix(&b, f.posPreP, f.posPre, localized)
		} else {
			f.appendAffix(&b, f.negPreP, f.negPre, localized)
		}
		digitCount := max(f.grouping, f.minInt) + 1
		if f.exp {
			digitCount = f.maxInt
		}
		for i := digitCount; i > 0; i-- {
			if i != digitCount && f.groupingUsed && f.grouping != 0 && i%f.grouping == 0 {
				b.WriteRune(group)
			}
			if i <= f.minInt {
				b.WriteRune(zero)
			} else {
				b.WriteRune(digit)
			}
		}
		if f.maxFrac > 0 || f.decAlways {
			b.WriteRune(dec)
		}
		for i := 0; i < f.maxFrac && i < 400; i++ {
			if i < f.minFrac {
				b.WriteRune(zero)
			} else {
				b.WriteRune(digit)
			}
		}
		if f.exp {
			b.WriteString(exp)
			for i := 0; i < f.minExp; i++ {
				b.WriteRune(zero)
			}
		}
		if j == 1 {
			f.appendAffix(&b, f.posSufP, f.posSuf, localized)
			sameSuf := f.negSufP == nil && f.posSufP == nil && f.negSuf == f.posSuf ||
				f.negSufP != nil && f.posSufP != nil && *f.negSufP == *f.posSufP
			if sameSuf {
				if f.negPreP != nil && f.posPreP != nil && *f.negPreP == "'-"+*f.posPreP ||
					f.negPreP == nil && f.posPreP == nil && f.negPre == string(s.minus)+f.posPre {
					break
				}
			}
			b.WriteRune(sep)
		} else {
			f.appendAffix(&b, f.negSufP, f.negSuf, localized)
		}
	}
	return b.String()
}

func (f *dfmt) appendAffix(b *strings.Builder, p *string, literal string, localized bool) {
	if p == nil {
		f.appendLiteral(b, literal, localized)
		return
	}
	rs := []rune(*p)
	for pos := 0; pos < len(rs); {
		i := pos
		for i < len(rs) && rs[i] != '\'' {
			i++
		}
		if i > pos {
			f.appendLiteral(b, string(rs[pos:i]), localized)
		}
		if i >= len(rs) {
			break
		}
		i++
		if i >= len(rs) {
			break
		}
		c := rs[i]
		i++
		switch {
		case c == '\'':
			b.WriteRune(c)
		case c == curSign && i < len(rs) && rs[i] == curSign:
			i++
			b.WriteRune(c)
		case localized:
			switch c {
			case '%':
				c = f.sym.percent
			case '‰':
				c = f.sym.perMill
			case '-':
				c = f.sym.minus
			}
		}
		b.WriteRune(c)
		pos = i
	}
}

func (f *dfmt) appendLiteral(b *strings.Builder, s string, localized bool) {
	special := "0,.%‰#;-¤"
	if localized {
		y := f.sym
		special = string([]rune{y.zero, y.group, y.decimal, y.percent, y.perMill, y.digit, y.patSep, y.minus, curSign})
	}
	quote := strings.ContainsAny(s, special)
	if quote {
		b.WriteByte('\'')
	}
	b.WriteString(strings.ReplaceAll(s, "'", "''"))
	if quote {
		b.WriteByte('\'')
	}
}

// ---- formatting ----

// decNum is a decimal number: n × 10^-scale, n ≥ 0, with a sign.
type decNum struct {
	n     *big.Int
	scale int
	neg   bool
}

// floatDec returns a double's exact decimal value.
func floatDec(x float64) decNum {
	neg := math.Signbit(x)
	x = math.Abs(x)
	if x == 0 {
		return decNum{n: new(big.Int), neg: neg}
	}
	mant, exp := math.Frexp(x) // x = mant × 2^exp, 0.5 ≤ mant < 1
	m := new(big.Int).SetUint64(uint64(mant * (1 << 53)))
	e := exp - 53
	if e >= 0 {
		return decNum{n: m.Lsh(m, uint(e)), neg: neg}
	}
	// m / 2^-e = m × 5^-e / 10^-e
	m.Mul(m, new(big.Int).Exp(big.NewInt(5), big.NewInt(int64(-e)), nil))
	return decNum{n: m, scale: -e, neg: neg}
}

// parseDec parses a plain decimal string such as BigDecimal's
// toPlainString.
func parseDec(s string) decNum {
	d := decNum{}
	if strings.HasPrefix(s, "-") {
		d.neg, s = true, s[1:]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		d.scale = len(s) - i - 1
		s = s[:i] + s[i+1:]
	}
	d.n, _ = new(big.Int).SetString(s, 10)
	if d.n == nil {
		d.n = new(big.Int)
	}
	return d
}

// roundTo drops the last drop digits of d.n by the rounding mode: false
// if mode is UNNECESSARY and that would change the value.
func roundTo(d *decNum, drop, mode int) bool {
	if drop <= 0 {
		return true
	}
	div := pow10(drop)
	q, r := new(big.Int).QuoRem(d.n, div, new(big.Int))
	d.scale -= drop
	d.n = q
	if r.Sign() == 0 {
		return true
	}
	half := new(big.Int).Lsh(r, 1).Cmp(div) // r vs div/2
	up := false
	switch mode {
	case roundUp:
		up = true
	case roundDown:
	case roundCeiling:
		up = !d.neg
	case roundFloor:
		up = d.neg
	case roundHalfUp:
		up = half >= 0
	case roundHalfDown:
		up = half > 0
	case roundHalfEven:
		up = half > 0 || half == 0 && q.Bit(0) == 1
	case roundUnnecessary:
		return false
	}
	if up {
		d.n.Add(d.n, big.NewInt(1))
	}
	return true
}

func digitsOf(n *big.Int) string {
	if n.Sign() == 0 {
		return ""
	}
	return n.String()
}

// formatDec formats a finite number; nan and inf are separate. It
// returns the text and the integer and fraction fields' offsets in it,
// or the ArithmeticException's message.
func (f *dfmt) formatDec(d decNum, nan, inf bool) (string, [4]int, string) {
	var fields [4]int
	if nan {
		return f.sym.nan, fields, ""
	}
	if f.mult != 1 && !inf {
		m := f.mult
		if m < 0 {
			m = -m
		}
		d.n = new(big.Int).Mul(d.n, big.NewInt(int64(m)))
	}
	if f.mult < 0 {
		d.neg = !d.neg
	}
	pre, suf := f.posPre, f.posSuf
	if d.neg {
		pre, suf = f.negPre, f.negSuf
	}
	if inf {
		fields[0], fields[1], fields[2], fields[3] = len16(pre), len16(pre)+len16(f.sym.inf), len16(pre)+len16(f.sym.inf), len16(pre)+len16(f.sym.inf)
		return pre + f.sym.inf + suf, fields, ""
	}
	maxInt, maxFrac := f.maxInt, f.maxFrac
	if maxInt > 400 {
		maxInt = 400
	}
	if maxFrac > 400 {
		maxFrac = 400
	}
	decSep, groupSep := f.sym.decimal, f.sym.group
	if f.currency {
		decSep, groupSep = f.sym.monDecimal, f.sym.monGroup
	}
	var b strings.Builder
	b.WriteString(pre)
	zero := f.sym.zero
	digit := func(c byte) rune { return zero + rune(c-'0') }
	if f.exp {
		keep := maxInt + maxFrac
		if keep <= 0 {
			keep = 1
		}
		nd := len(digitsOf(d.n))
		if !roundTo(&d, nd-keep, f.round) {
			return "", fields, "Rounding needed with the rounding mode being set to RoundingMode.UNNECESSARY"
		}
		ds := digitsOf(d.n)
		decimalAt := len(ds) - d.scale
		ds = strings.TrimRight(ds, "0")
		isZero := ds == ""
		exponent := decimalAt
		repeat := maxInt
		minIntDigits := f.minInt
		if repeat > 1 && repeat > f.minInt {
			if exponent >= 1 {
				exponent = ((exponent - 1) / repeat) * repeat
			} else {
				exponent = ((exponent - repeat) / repeat) * repeat
			}
			minIntDigits = 1
		} else {
			exponent -= minIntDigits
		}
		minimumDigits := f.minInt + f.minFrac
		if minimumDigits < 0 {
			minimumDigits = maxDigits
		}
		integerDigits := decimalAt - exponent
		if isZero {
			integerDigits = minIntDigits
		}
		if minimumDigits < integerDigits {
			minimumDigits = integerDigits
		}
		total := len(ds)
		if minimumDigits > total {
			total = minimumDigits
		}
		fields[0] = len16(b.String())
		for i := 0; i < total; i++ {
			if i == integerDigits {
				fields[1] = len16(b.String())
				b.WriteRune(decSep)
				fields[2] = len16(b.String())
			}
			if i < len(ds) {
				b.WriteRune(digit(ds[i]))
			} else {
				b.WriteRune(zero)
			}
		}
		if f.decAlways && total == integerDigits {
			b.WriteRune(decSep)
		}
		if total <= integerDigits {
			fields[1] = len16(b.String())
			fields[2] = fields[1]
		}
		fields[3] = len16(b.String())
		b.WriteString(f.sym.exp)
		if isZero {
			exponent = 0
		}
		if exponent < 0 {
			exponent = -exponent
			b.WriteRune(f.sym.minus)
		}
		es := strconv.Itoa(exponent)
		for i := len(es); i < f.minExp; i++ {
			b.WriteRune(zero)
		}
		for i := 0; i < len(es); i++ {
			b.WriteRune(digit(es[i]))
		}
		b.WriteString(suf)
		return b.String(), fields, ""
	}
	if !roundTo(&d, d.scale-maxFrac, f.round) {
		return "", fields, "Rounding needed with the rounding mode being set to RoundingMode.UNNECESSARY"
	}
	ds := d.n.String()
	for len(ds) <= d.scale {
		ds = "0" + ds
	}
	intPart, frac := strings.TrimLeft(ds[:len(ds)-d.scale], "0"), ds[len(ds)-d.scale:]
	frac = strings.TrimRight(frac, "0")
	for len(frac) < f.minFrac {
		frac += "0"
	}
	if len(intPart) > maxInt {
		intPart = intPart[len(intPart)-maxInt:]
	}
	for len(intPart) < f.minInt {
		intPart = "0" + intPart
	}
	fields[0] = len16(b.String())
	for i := 0; i < len(intPart); i++ {
		if i > 0 && f.groupingUsed && f.grouping > 0 && (len(intPart)-i)%f.grouping == 0 {
			b.WriteRune(groupSep)
		}
		b.WriteRune(digit(intPart[i]))
	}
	if intPart == "" && frac == "" {
		b.WriteRune(zero)
	}
	fields[1] = len16(b.String())
	if frac != "" || f.decAlways {
		b.WriteRune(decSep)
	}
	fields[2] = len16(b.String())
	for i := 0; i < len(frac); i++ {
		b.WriteRune(digit(frac[i]))
	}
	fields[3] = len16(b.String())
	b.WriteString(suf)
	return b.String(), fields, ""
}

func len16(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// ---- parsing ----

// parseResult is what parse found.
type parseResult struct {
	nan, inf, neg bool
	digits        string // significant digits
	decimalAt     int
	end           int // char index past the text parsed
	err           int // char index of the error, or -1
}

func (f *dfmt) parseText(text []rune, start int) parseResult {
	r := parseResult{err: -1}
	at := func(pos int, s string) bool { return strings.HasPrefix(string(text[pos:]), s) }
	if at(start, f.sym.nan) && f.sym.nan != "" {
		r.nan, r.end = true, start+utf8.RuneCountInString(f.sym.nan)
		return r
	}
	gotPos, gotNeg := at(start, f.posPre), at(start, f.negPre)
	if gotPos && gotNeg {
		if lp, ln := utf8.RuneCountInString(f.posPre), utf8.RuneCountInString(f.negPre); lp > ln {
			gotNeg = false
		} else if lp < ln {
			gotPos = false
		}
	}
	pos := start
	switch {
	case gotPos:
		pos += utf8.RuneCountInString(f.posPre)
	case gotNeg:
		pos += utf8.RuneCountInString(f.negPre)
	default:
		r.err = start
		return r
	}
	decSep, groupSep := f.sym.decimal, f.sym.group
	if f.currency {
		decSep, groupSep = f.sym.monDecimal, f.sym.monGroup
	}
	if at(pos, f.sym.inf) {
		r.inf = true
		pos += utf8.RuneCountInString(f.sym.inf)
	} else {
		oldStart := pos
		var digits strings.Builder
		sawDecimal, sawDigit := false, false
		decimalAt := -1
		backup := -1
		exponent := 0
	loop:
		for pos < len(text) {
			ch := text[pos]
			d := int(ch - f.sym.zero)
			if d < 0 || d > 9 {
				if ch >= '0' && ch <= '9' {
					d = int(ch - '0')
				} else {
					d = -1
				}
			}
			switch {
			case d >= 0:
				sawDigit = true
				backup = -1
				if digits.Len() == 0 && d == 0 && !sawDecimal {
					// Leading zeros aren't significant.
				} else if digits.Len() == 0 && d == 0 {
					decimalAt--
				} else {
					digits.WriteByte(byte('0' + d))
				}
			case !f.parseInt && ch == decSep && !sawDecimal:
				if decimalAt == -1 {
					decimalAt = 0
				}
				decimalAt += digits.Len()
				sawDecimal = true
				// From here, digits.Len() past the decimal count separately.
				r.decimalAt = 0
			case f.groupingUsed && ch == groupSep:
				if sawDecimal {
					break loop
				}
				backup = pos
			case at(pos, f.sym.exp) && sawDigit:
				p := pos + utf8.RuneCountInString(f.sym.exp)
				neg := false
				if p < len(text) && (text[p] == '+' || text[p] == f.sym.minus) {
					neg = text[p] == f.sym.minus
					p++
				}
				q := p
				for q < len(text) && text[q] >= '0' && text[q] <= '9' {
					q++
				}
				if q == p {
					break loop
				}
				e, _ := strconv.Atoi(string(text[p:q]))
				if neg {
					e = -e
				}
				exponent = e
				pos = q
				break loop
			default:
				break loop
			}
			pos++
		}
		if backup != -1 {
			pos = backup
		}
		if !sawDigit {
			r.err = oldStart
			return r
		}
		ds := digits.String()
		// decimalAt counts the digits before the decimal separator; with
		// none, they all are.
		if !sawDecimal {
			decimalAt = len(ds)
		}
		r.digits = ds
		r.decimalAt = decimalAt + exponent
	}
	if gotPos {
		gotPos = at(pos, f.posSuf)
	}
	if gotNeg {
		gotNeg = at(pos, f.negSuf)
	}
	if gotPos && gotNeg {
		if lp, ln := utf8.RuneCountInString(f.posSuf), utf8.RuneCountInString(f.negSuf); lp > ln {
			gotNeg = false
		} else if lp < ln {
			gotPos = false
		}
	}
	if gotPos == gotNeg {
		r.err = pos
		return r
	}
	r.neg = gotNeg
	if gotPos {
		pos += utf8.RuneCountInString(f.posSuf)
	} else {
		pos += utf8.RuneCountInString(f.negSuf)
	}
	r.end = pos
	return r
}

// number returns parse's result as a Long, Double or BigDecimal.
func (t *Thread) parsedNumber(f *dfmt, r parseResult) (*Object, *Object) {
	boxD := func(v float64) *Object { return t.vm.box(Double(v), 'D') }
	boxJ := func(v int64) *Object { return t.vm.box(Long(v), 'J') }
	if r.nan {
		return boxD(math.NaN()), nil
	}
	if r.inf {
		if r.neg != (f.mult < 0) {
			return boxD(math.Inf(-1)), nil
		}
		return boxD(math.Inf(1)), nil
	}
	ds := strings.TrimRight(r.digits, "0")
	if f.parseBig {
		s := "0"
		if ds != "" {
			s = r.digits + "E" + strconv.Itoa(r.decimalAt-len(r.digits))
		}
		if r.neg {
			s = "-" + s
		}
		bd, exc := t.construct("java/math/BigDecimal", "(Ljava/lang/String;)V", t.str(s))
		if exc != nil || f.mult == 1 {
			return bd, exc
		}
		m, exc := t.construct("java/math/BigDecimal", "(I)V", Int(int32(f.mult)))
		if exc != nil {
			return nil, exc
		}
		v, exc := t.vcall(bd, "divide", "(Ljava/math/BigDecimal;)Ljava/math/BigDecimal;", Ref(m))
		return v.R, exc
	}
	// fitsIntoLong
	fits := false
	var long int64
	switch {
	case ds == "":
		fits = !r.neg || f.parseInt
	case r.decimalAt >= len(ds) && r.decimalAt <= 19:
		s := ds + strings.Repeat("0", r.decimalAt-len(ds))
		if r.neg {
			s = "-" + s
		}
		v, err := strconv.ParseInt(s, 10, 64)
		if err == nil {
			fits, long = true, v
		}
	}
	var dbl float64
	gotDouble := !fits
	if !fits {
		s := "0"
		if ds != "" {
			s = "0." + ds + "e" + strconv.Itoa(r.decimalAt)
		}
		dbl, _ = strconv.ParseFloat(s, 64)
		if r.neg {
			dbl = -dbl
		}
	}
	if f.mult != 1 {
		if gotDouble {
			dbl /= float64(f.mult)
		} else if long%int64(f.mult) == 0 {
			long /= int64(f.mult)
		} else {
			dbl = float64(long) / float64(f.mult)
			gotDouble = true
		}
		if gotDouble {
			l := int64(dbl)
			if (dbl == float64(l) && !(dbl == 0 && math.Signbit(dbl))) || f.parseInt {
				long, gotDouble = l, false
			}
		}
	}
	if gotDouble {
		return boxD(dbl), nil
	}
	return boxJ(long), nil
}
