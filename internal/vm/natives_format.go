package vm

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// format is String.format: Java's Formatter, for the conversions
// programs use, in the root locale.
func (t *Thread) format(fmtObj, argsObj *Object) (*Object, *Object) {
	if fmtObj == nil {
		return nil, t.npe("")
	}
	var args []*Object
	if argsObj != nil {
		args = argsObj.native.([]*Object)
	}
	f := GoString(fmtObj)
	var b strings.Builder
	ordinary := 0 // the next ordinary index
	last := -1    // the last argument used, for '<'
	for i := 0; i < len(f); {
		c := f[i]
		if c != '%' {
			j := strings.IndexByte(f[i:], '%')
			if j < 0 {
				j = len(f) - i
			}
			b.WriteString(f[i : i+j])
			i += j
			continue
		}
		start := i
		i++
		// %[argument_index$][flags][width][.precision]conversion
		spec := struct {
			index     int // 0: ordinary, -1: '<'
			flags     string
			width     int
			precision int
			upper     bool
			conv      byte
		}{width: -1, precision: -1}
		// Argument index: digits followed by '$'.
		j := i
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			j++
		}
		if j < len(f) && f[j] == '$' && j > i {
			n, _ := strconv.Atoi(f[i:j])
			spec.index = n
			i = j + 1
		}
		for i < len(f) && strings.IndexByte("-#+ 0,(<", f[i]) >= 0 {
			if f[i] == '<' {
				spec.index = -1
			} else {
				if strings.IndexByte(spec.flags, f[i]) >= 0 {
					return nil, t.throwNew("java/util/DuplicateFormatFlagsException", string(f[i]))
				}
				spec.flags += string(f[i])
			}
			i++
		}
		j = i
		for j < len(f) && f[j] >= '0' && f[j] <= '9' {
			j++
		}
		if j > i {
			spec.width, _ = strconv.Atoi(f[i:j])
			i = j
		}
		if i < len(f) && f[i] == '.' {
			j = i + 1
			for j < len(f) && f[j] >= '0' && f[j] <= '9' {
				j++
			}
			if j == i+1 {
				return nil, t.throwNew("java/util/IllegalFormatPrecisionException", "")
			}
			spec.precision, _ = strconv.Atoi(f[i+1 : j])
			i = j
		}
		if i >= len(f) {
			return nil, t.throwNew("java/util/UnknownFormatConversionException", "%")
		}
		spec.conv = f[i]
		i++
		if spec.conv == 't' || spec.conv == 'T' {
			if i >= len(f) {
				return nil, t.throwNew("java/util/UnknownFormatConversionException", "t")
			}
			i++
			t.vm.missing("format %t")
			return nil, t.throwMessage("java/util/UnknownFormatConversionException", "kc run: date/time conversions are not supported")
		}
		if spec.conv >= 'A' && spec.conv <= 'Z' {
			spec.upper = true
			spec.conv += 'a' - 'A'
		}
		text := f[start:i]
		pad := func(s string) {
			if spec.upper {
				s = strings.ToUpper(s)
			}
			n := len([]rune(s))
			if spec.width > n {
				if strings.Contains(spec.flags, "-") {
					s += strings.Repeat(" ", spec.width-n)
				} else {
					s = strings.Repeat(" ", spec.width-n) + s
				}
			}
			b.WriteString(s)
		}
		switch spec.conv {
		case '%':
			if spec.precision >= 0 {
				return nil, t.throwNew("java/util/IllegalFormatPrecisionException", strconv.Itoa(spec.precision))
			}
			pad("%")
			continue
		case 'n':
			b.WriteString("\n")
			continue
		}
		if strings.IndexByte("bhscdoxefga", spec.conv) < 0 {
			return nil, t.throwNew("java/util/UnknownFormatConversionException", string(f[i-1]))
		}
		if strings.Contains(spec.flags, "-") && spec.width < 0 {
			return nil, t.throwNew("java/util/MissingFormatWidthException", text)
		}
		if spec.conv == 's' || spec.conv == 'b' || spec.conv == 'h' {
			for _, fl := range "+ 0,(" {
				if strings.ContainsRune(spec.flags, fl) {
					return nil, t.throwNew("java/util/FormatFlagsConversionMismatchException", "Conversion = "+string(f[i-1])+", Flags = "+string(fl))
				}
			}
		}
		// The argument.
		var arg *Object
		switch {
		case spec.index == -1:
			if last < 0 || last >= len(args) {
				return nil, t.throwNew("java/util/MissingFormatArgumentException", text)
			}
			arg = args[last]
		case spec.index > 0:
			if spec.index > len(args) {
				return nil, t.throwNew("java/util/MissingFormatArgumentException", text)
			}
			last = spec.index - 1
			arg = args[last]
		default:
			if ordinary >= len(args) {
				return nil, t.throwNew("java/util/MissingFormatArgumentException", text)
			}
			last = ordinary
			arg = args[ordinary]
			ordinary++
		}
		badConv := func() *Object {
			o, exc := t.construct("java/util/IllegalFormatConversionException", "(CLjava/lang/Class;)V", Int(int32(spec.conv)), Ref(arg.class.Mirror()))
			if exc != nil {
				return exc
			}
			return o
		}
		switch spec.conv {
		case 'b':
			s := "true"
			if arg == nil {
				s = "false"
			} else if v, ok := arg.native.(bool); ok && arg.class.Name == "java/lang/Boolean" {
				s = strconv.FormatBool(v)
			}
			if spec.precision >= 0 && spec.precision < len(s) {
				s = s[:spec.precision]
			}
			pad(s)
		case 'h':
			s := "null"
			if arg != nil {
				h, exc := t.hashCode(arg)
				if exc != nil {
					return nil, exc
				}
				s = strconv.FormatUint(uint64(uint32(h)), 16)
			}
			pad(s)
		case 's':
			if arg != nil && arg.class.implements(t.vm.mustLoad("java/util/Formattable")) {
				fl := 0
				if strings.Contains(spec.flags, "-") {
					fl |= 1
				}
				if spec.upper {
					fl |= 2
				}
				if strings.Contains(spec.flags, "#") {
					fl |= 4
				}
				s, exc := t.formatTo(arg, fl, spec.width, spec.precision)
				if exc != nil {
					return nil, exc
				}
				b.WriteString(s)
				continue
			}
			if strings.Contains(spec.flags, "#") {
				return nil, t.throwNew("java/util/FormatFlagsConversionMismatchException", "Conversion = s, Flags = #")
			}
			s, exc := t.toString(arg)
			if exc != nil {
				return nil, exc
			}
			if spec.precision >= 0 {
				if r := []rune(s); spec.precision < len(r) {
					s = string(r[:spec.precision])
				}
			}
			pad(s)
		case 'c':
			if arg == nil {
				pad("null")
				break
			}
			var cp int32
			switch x := arg.native.(type) {
			case uint16:
				cp = int32(x)
			case int32:
				cp = x
			case int8:
				cp = int32(uint8(x))
			case int16:
				cp = int32(uint16(x))
			default:
				return nil, badConv()
			}
			if cp < 0 || cp > 0x10FFFF {
				return nil, t.throwNew("java/util/IllegalFormatCodePointException", "Code point = 0x"+strconv.FormatInt(int64(cp), 16))
			}
			pad(string(rune(cp)))
		case 'd', 'o', 'x':
			if arg == nil {
				pad("null")
				break
			}
			var n *big.Int
			bitsize := 0
			switch x := arg.native.(type) {
			case int32:
				n, bitsize = big.NewInt(int64(x)), 32
			case int64:
				n, bitsize = big.NewInt(x), 64
			case int16:
				n, bitsize = big.NewInt(int64(x)), 16
			case int8:
				n, bitsize = big.NewInt(int64(x)), 8
			case *big.Int:
				n = x
			default:
				return nil, badConv()
			}
			s, exc := t.formatInteger(n, bitsize, spec.conv, spec.flags, spec.width, spec.precision, text)
			if exc != nil {
				return nil, exc
			}
			pad(s)
		case 'e', 'f', 'g', 'a':
			if arg == nil {
				pad("null")
				break
			}
			var d float64
			size := 64
			switch x := arg.native.(type) {
			case float64:
				d = x
			case float32:
				d, size = float64(x), 32
			default:
				return nil, badConv()
			}
			s := formatFloat(d, size, spec.conv, spec.flags, spec.precision)
			if spec.upper {
				s = strings.ToUpper(s)
			}
			s = applyNumberWidth(s, spec.flags, spec.width, !math.IsNaN(d) && !math.IsInf(d, 0))
			pad(s)
		}
	}
	return t.vm.NewString(b.String()), nil
}

func (t *Thread) formatInteger(n *big.Int, bitsize int, conv byte, flags string, width, precision int, text string) (string, *Object) {
	if precision >= 0 {
		return "", t.throwNew("java/util/IllegalFormatPrecisionException", strconv.Itoa(precision))
	}
	var s string
	neg := n.Sign() < 0
	switch conv {
	case 'd':
		s = new(big.Int).Abs(n).String()
		if strings.Contains(flags, ",") {
			s = group(s)
		}
		switch {
		case neg && strings.Contains(flags, "("):
			s = "(" + s + ")"
		case neg:
			s = "-" + s
		case strings.Contains(flags, "+"):
			s = "+" + s
		case strings.Contains(flags, " "):
			s = " " + s
		}
		return applyNumberWidth(s, flags, width, true), nil
	default:
		base := 8
		if conv == 'x' {
			base = 16
		}
		v := n
		if neg && bitsize > 0 {
			v = new(big.Int).Add(n, new(big.Int).Lsh(big.NewInt(1), uint(bitsize)))
		}
		if strings.ContainsAny(flags, "+ ,(") && bitsize > 0 {
			return "", t.throwNew("java/util/FormatFlagsConversionMismatchException", "Conversion = "+string(conv)+", Flags = "+string(flags[strings.IndexAny(flags, "+ ,(")]))
		}
		s = new(big.Int).Abs(v).Text(base)
		if neg && bitsize == 0 {
			s = "-" + s
		}
		if strings.Contains(flags, "#") {
			if base == 16 {
				s = "0x" + s
			} else {
				s = "0" + s
			}
		}
		return applyNumberWidth(s, flags, width, true), nil
	}
}

// applyNumberWidth zero-pads a number to a width for the '0' flag.
func applyNumberWidth(s, flags string, width int, finite bool) string {
	if !strings.Contains(flags, "0") || !finite || len(s) >= width {
		return s
	}
	// Zeros go after a sign or a radix prefix.
	i := 0
	for i < len(s) && strings.IndexByte("+- (", s[i]) >= 0 {
		i++
	}
	if strings.HasPrefix(s[i:], "0x") || strings.HasPrefix(s[i:], "0X") {
		i += 2
	}
	return s[:i] + strings.Repeat("0", width-len(s)) + s[i:]
}

// group inserts thousands separators into digits.
func group(digits string) string {
	intPart, frac, hasFrac := strings.Cut(digits, ".")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if hasFrac {
		b.WriteString("." + frac)
	}
	return b.String()
}

// decimalDigits returns the shortest decimal digits of |d| that read back
// as d, and the exponent of the first: d = 0.d1d2... × 10^(exp+1).
func decimalDigits(d float64, size int) (string, int) {
	s := strconv.FormatFloat(math.Abs(d), 'e', -1, size)
	mant, e, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(e)
	return strings.Replace(mant, ".", "", 1), exp
}

// roundDigits rounds digits, whose first has exponent exp, half up to
// keep n digits, returning the new digits and exponent.
func roundDigits(digits string, exp, n int) (string, int) {
	if n < 0 {
		return "0", exp
	}
	if n >= len(digits) {
		return digits + strings.Repeat("0", n-len(digits)), exp
	}
	up := digits[n] >= '5'
	b := []byte(digits[:n])
	if up {
		i := len(b) - 1
		for ; i >= 0; i-- {
			if b[i] == '9' {
				b[i] = '0'
				continue
			}
			b[i]++
			break
		}
		if i < 0 {
			b = append([]byte{'1'}, b...)
			exp++
			b = b[:max(n, 1)]
			if n == 0 {
				return "1", exp
			}
		}
	}
	if n == 0 {
		if up {
			return "1", exp + 1
		}
		return "0", exp
	}
	return string(b), exp
}

// fixed formats |d| with prec digits after the point, half up on the
// shortest digits, as Java's Formatter does.
func fixed(d float64, size, prec int) string {
	if d == 0 {
		if prec == 0 {
			return "0"
		}
		return "0." + strings.Repeat("0", prec)
	}
	digits, exp := decimalDigits(d, size)
	// Keep the digits before the point and prec after.
	n := exp + 1 + prec
	if n < 0 {
		return fixedOf("", 0, prec)
	}
	r, e := roundDigits(digits, exp, n)
	if n == 0 && r == "0" {
		return fixedOf("", 0, prec)
	}
	return fixedOf(r, e, prec)
}

// fixedOf lays out digits whose first has exponent exp with prec digits
// after the point.
func fixedOf(digits string, exp, prec int) string {
	var intPart, frac string
	if digits == "" {
		intPart = "0"
		frac = strings.Repeat("0", prec)
	} else if exp < 0 {
		intPart = "0"
		frac = strings.Repeat("0", -exp-1) + digits
	} else {
		if len(digits) <= exp+1 {
			intPart = digits + strings.Repeat("0", exp+1-len(digits))
		} else {
			intPart = digits[:exp+1]
			frac = digits[exp+1:]
		}
	}
	if len(frac) < prec {
		frac += strings.Repeat("0", prec-len(frac))
	}
	frac = frac[:prec]
	if prec == 0 {
		return intPart
	}
	return intPart + "." + frac
}

func formatFloat(d float64, size int, conv byte, flags string, prec int) string {
	if math.IsNaN(d) {
		return "NaN"
	}
	neg := math.Signbit(d)
	if math.IsInf(d, 0) {
		switch {
		case neg && strings.Contains(flags, "("):
			return "(Infinity)"
		case neg:
			return "-Infinity"
		case strings.Contains(flags, "+"):
			return "+Infinity"
		}
		return "Infinity"
	}
	var s string
	switch conv {
	case 'f':
		if prec < 0 {
			prec = 6
		}
		s = fixed(d, size, prec)
		if strings.Contains(flags, ",") {
			s = group(s)
		}
	case 'e':
		if prec < 0 {
			prec = 6
		}
		s = sci(d, size, prec)
	case 'g':
		if prec < 0 {
			prec = 6
		} else if prec == 0 {
			prec = 1
		}
		ad := math.Abs(d)
		if ad == 0 {
			s = fixed(0, size, prec-1)
		} else {
			// Round to prec significant digits first, then choose.
			digits, exp := decimalDigits(d, size)
			_, rexp := roundDigits(digits, exp, prec)
			if rexp >= -4 && rexp < prec {
				s = fixed(d, size, prec-1-rexp)
			} else {
				s = sci(d, size, prec-1)
			}
		}
		if strings.Contains(flags, ",") {
			s = group(s)
		}
	case 'a':
		s = strconv.FormatFloat(math.Abs(d), 'x', prec, size)
		s = strings.Replace(s, "p+", "p", 1)
	}
	switch {
	case neg && strings.Contains(flags, "("):
		s = "(" + s + ")"
	case neg:
		s = "-" + s
	case strings.Contains(flags, "+"):
		s = "+" + s
	case strings.Contains(flags, " "):
		s = " " + s
	}
	return s
}

// sci formats |d| in Java's %e: d.ddde+xx.
func sci(d float64, size, prec int) string {
	var digits string
	exp := 0
	if d == 0 {
		digits = strings.Repeat("0", prec+1)
	} else {
		var e int
		digits, e = decimalDigits(d, size)
		digits, exp = roundDigits(digits, e, prec+1)
	}
	m := digits[:1]
	if prec > 0 {
		m += "." + digits[1:]
	}
	sign := "+"
	if exp < 0 {
		sign = "-"
		exp = -exp
	}
	es := strconv.Itoa(exp)
	if len(es) < 2 {
		es = "0" + es
	}
	return m + "e" + sign + es
}
