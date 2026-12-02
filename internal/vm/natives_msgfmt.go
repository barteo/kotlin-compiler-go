package vm

import (
	"strconv"
	"strings"
)

// java.text.MessageFormat and java.util.Formatter, following the JDK's
// algorithms. Formatter's conversions are String.format's (t.format).

// msgFmt is a MessageFormat: its literal text and its arguments'
// offsets into it, numbers and formats.
type msgFmt struct {
	lit     []rune
	offsets []int
	args    []int
	formats []*Object
	loc     *Object // a Locale, or nil
}

func (m *msgFmt) clone() any {
	c := *m
	c.lit = append([]rune(nil), m.lit...)
	c.offsets = append([]int(nil), m.offsets...)
	c.args = append([]int(nil), m.args...)
	c.formats = append([]*Object(nil), m.formats...)
	return &c
}

func isA(t *Thread, o *Object, class string) bool {
	if o == nil {
		return false
	}
	c := t.vm.mustLoad(class)
	return o.class == c || o.class.SubclassOf(c)
}

func findKeyword(s string, list []string) int {
	for i, k := range list {
		if s == k {
			return i
		}
	}
	ls := strings.ToLower(strings.TrimSpace(s))
	if ls != s {
		for i, k := range list {
			if ls == k {
				return i
			}
		}
	}
	return -1
}

var dateTimeModifiers = []int32{2, 3, 2, 1, 0} // DEFAULT, SHORT, MEDIUM, LONG, FULL
var dateTimeKeywords = []string{"", "short", "medium", "long", "full"}

// numberFactory calls a NumberFormat factory with a locale.
func (t *Thread) numberFactory(name string, loc *Object) (*Object, *Object) {
	if loc == nil {
		return nil, t.npe("")
	}
	v, exc := t.InvokeStatic("java/text/NumberFormat", name, "(Ljava/util/Locale;)Ljava/text/NumberFormat;", Ref(loc))
	return v.R, exc
}

func (t *Thread) dateFactory(name string, style int32, loc *Object) (*Object, *Object) {
	if loc == nil {
		return nil, t.npe("")
	}
	v, exc := t.InvokeStatic("java/text/DateFormat", name, "(ILjava/util/Locale;)Ljava/text/DateFormat;", Int(style), Ref(loc))
	return v.R, exc
}

// makeFormat is MessageFormat.makeFormat.
func (t *Thread) makeFormat(m *msgFmt, seg [4]*strings.Builder) *Object {
	n, err := strconv.Atoi(seg[1].String())
	if err != nil {
		return t.throwNew("java/lang/IllegalArgumentException", "can't parse argument number: "+seg[1].String())
	}
	if n < 0 {
		return t.throwNew("java/lang/IllegalArgumentException", "negative argument number: "+strconv.Itoa(n))
	}
	typ, style := seg[2].String(), seg[3].String()
	var f *Object
	var exc *Object
	if typ != "" {
		switch findKeyword(typ, []string{"", "number", "date", "time", "choice"}) {
		case 0:
		case 1:
			switch findKeyword(style, []string{"", "currency", "percent", "integer"}) {
			case 0:
				f, exc = t.numberFactory("getInstance", m.loc)
			case 1:
				f, exc = t.numberFactory("getCurrencyInstance", m.loc)
			case 2:
				f, exc = t.numberFactory("getPercentInstance", m.loc)
			case 3:
				f, exc = t.numberFactory("getIntegerInstance", m.loc)
			default:
				var syms *Object
				syms, exc = t.construct("java/text/DecimalFormatSymbols", "(Ljava/util/Locale;)V", Ref(m.loc))
				if exc == nil {
					f, exc = t.construct("java/text/DecimalFormat", "(Ljava/lang/String;Ljava/text/DecimalFormatSymbols;)V", t.str(style), Ref(syms))
				}
			}
		case 2, 3:
			name := "getDateInstance"
			if findKeyword(typ, []string{"", "number", "date", "time", "choice"}) == 3 {
				name = "getTimeInstance"
			}
			if i := findKeyword(style, dateTimeKeywords); i >= 0 {
				f, exc = t.dateFactory(name, dateTimeModifiers[i], m.loc)
			} else {
				f, exc = t.construct("java/text/SimpleDateFormat", "(Ljava/lang/String;Ljava/util/Locale;)V", t.str(style), Ref(m.loc))
			}
		case 4:
			f, exc = t.construct("java/text/ChoiceFormat", "(Ljava/lang/String;)V", t.str(style))
			if exc != nil {
				return t.throwNew("java/lang/IllegalArgumentException", "Choice Pattern incorrect: "+style)
			}
		default:
			return t.throwNew("java/lang/IllegalArgumentException", "unknown format type: "+typ)
		}
	}
	if exc != nil {
		return exc
	}
	m.offsets = append(m.offsets, len(m.lit))
	m.args = append(m.args, n)
	m.formats = append(m.formats, f)
	return nil
}

// applyMsgPattern is MessageFormat.applyPattern.
func (t *Thread) applyMsgPattern(m *msgFmt, p string) *Object {
	var seg [4]*strings.Builder
	for i := range seg {
		seg[i] = &strings.Builder{}
	}
	var lit []rune
	nm := &msgFmt{loc: m.loc}
	part := 0
	inQuote := false
	braces := 0
	rs := []rune(p)
	for i := 0; i < len(rs); i++ {
		ch := rs[i]
		if part == 0 {
			switch {
			case ch == '\'':
				if i+1 < len(rs) && rs[i+1] == '\'' {
					lit = append(lit, ch)
					i++
				} else {
					inQuote = !inQuote
				}
			case ch == '{' && !inQuote:
				part = 1
			default:
				lit = append(lit, ch)
			}
			continue
		}
		if inQuote {
			seg[part].WriteRune(ch)
			if ch == '\'' {
				inQuote = false
			}
			continue
		}
		switch ch {
		case ',':
			if part < 3 {
				part++
			} else {
				seg[part].WriteRune(ch)
			}
		case '{':
			braces++
			seg[part].WriteRune(ch)
		case '}':
			if braces == 0 {
				part = 0
				nm.lit = lit
				if exc := t.makeFormat(nm, seg); exc != nil {
					return exc
				}
				for k := 1; k < 4; k++ {
					seg[k].Reset()
				}
			} else {
				braces--
				seg[part].WriteRune(ch)
			}
		case ' ':
			if part != 2 || seg[2].Len() > 0 {
				seg[part].WriteRune(ch)
			}
		case '\'':
			inQuote = true
			seg[part].WriteRune(ch)
		default:
			seg[part].WriteRune(ch)
		}
	}
	if braces == 0 && part != 0 {
		return t.throwNew("java/lang/IllegalArgumentException", "Unmatched braces in the pattern.")
	}
	nm.lit = lit
	*m = *nm
	return nil
}

func copyAndFixQuotes(b *strings.Builder, rs []rune) {
	quoted := false
	for _, ch := range rs {
		switch ch {
		case '{':
			if !quoted {
				b.WriteByte('\'')
				quoted = true
			}
			b.WriteRune(ch)
		case '\'':
			b.WriteString("''")
		default:
			if quoted {
				b.WriteByte('\'')
				quoted = false
			}
			b.WriteRune(ch)
		}
	}
	if quoted {
		b.WriteByte('\'')
	}
}

func (t *Thread) equalsObj(x, y *Object) (bool, *Object) {
	if x == nil || y == nil {
		return x == y, nil
	}
	v, exc := t.vcall(x, "equals", "(Ljava/lang/Object;)Z", Ref(y))
	return v.Z(), exc
}

// msgToPattern is MessageFormat.toPattern.
func (t *Thread) msgToPattern(m *msgFmt) (string, *Object) {
	var b strings.Builder
	last := 0
	for i, off := range m.offsets {
		copyAndFixQuotes(&b, m.lit[last:off])
		last = off
		b.WriteByte('{')
		b.WriteString(strconv.Itoa(m.args[i]))
		f := m.formats[i]
		switch {
		case f == nil:
		case isA(t, f, "java/text/NumberFormat"):
			done := false
			for _, k := range []struct{ factory, text string }{
				{"getInstance", ",number"}, {"getCurrencyInstance", ",number,currency"},
				{"getPercentInstance", ",number,percent"}, {"getIntegerInstance", ",number,integer"},
			} {
				if m.loc == nil {
					break
				}
				g, exc := t.numberFactory(k.factory, m.loc)
				if exc != nil {
					return "", exc
				}
				eq, exc := t.equalsObj(f, g)
				if exc != nil {
					return "", exc
				}
				if eq {
					b.WriteString(k.text)
					done = true
					break
				}
			}
			if !done {
				if isA(t, f, "java/text/DecimalFormat") {
					b.WriteString(",number," + nfOf(f).toPattern(false))
				} else if isA(t, f, "java/text/ChoiceFormat") {
					b.WriteString(",choice," + choiceOfObj(f).toPattern())
				}
			}
		case isA(t, f, "java/text/SimpleDateFormat"):
			p := ""
			if df, ok := f.native.(*dateFormat); ok {
				p = df.pattern
			}
			idx := len(dateTimeModifiers)
			for i, mod := range dateTimeModifiers {
				if p == datePatterns[mod] {
					b.WriteString(",date")
					idx = i
					break
				}
				if p == timePatterns[mod] {
					b.WriteString(",time")
					idx = i
					break
				}
			}
			if idx >= len(dateTimeModifiers) {
				b.WriteString(",date," + p)
			} else if idx != 0 {
				b.WriteString("," + dateTimeKeywords[idx])
			}
		}
		b.WriteByte('}')
	}
	copyAndFixQuotes(&b, m.lit[last:])
	return b.String(), nil
}

func choiceOfObj(o *Object) *choiceFmt {
	f := nfOf(o)
	if f.choice == nil {
		f.choice = &choiceFmt{}
	}
	return f.choice
}

// formatWith calls a Format's format(Object).
func (t *Thread) formatWith(f *Object, obj *Object) (string, *Object) {
	v, exc := t.vcall(f, "format", "(Ljava/lang/Object;)Ljava/lang/String;", Ref(obj))
	if exc != nil {
		return "", exc
	}
	return GoString(v.R), nil
}

// msgFormat is MessageFormat.subformat.
func (t *Thread) msgFormat(m *msgFmt, args []*Object, argsNil bool) (string, *Object) {
	var b strings.Builder
	last := 0
	for i, off := range m.offsets {
		b.WriteString(string(m.lit[last:off]))
		last = off
		n := m.args[i]
		if argsNil || n >= len(args) {
			b.WriteString("{" + strconv.Itoa(n) + "}")
			continue
		}
		obj := args[n]
		var arg string
		var sub *Object
		var subArg *Object = obj
		switch {
		case obj == nil:
			arg = "null"
		case m.formats[i] != nil:
			sub = m.formats[i]
			if isA(t, sub, "java/text/ChoiceFormat") {
				s, exc := t.formatWith(sub, obj)
				if exc != nil {
					return "", exc
				}
				arg, sub = s, nil
				if strings.ContainsRune(s, '{') {
					nm := &msgFmt{loc: m.loc}
					if exc := t.applyMsgPattern(nm, s); exc != nil {
						return "", exc
					}
					r, exc := t.msgFormat(nm, args, false)
					if exc != nil {
						return "", exc
					}
					arg = r
				}
			}
		case isA(t, obj, "java/lang/Number"):
			f, exc := t.numberFactory("getInstance", m.loc)
			if exc != nil {
				return "", exc
			}
			sub = f
		case isA(t, obj, "java/util/Date"):
			if m.loc == nil {
				return "", t.npe("")
			}
			v, exc := t.InvokeStatic("java/text/DateFormat", "getDateTimeInstance", "(IILjava/util/Locale;)Ljava/text/DateFormat;", Int(3), Int(3), Ref(m.loc))
			if exc != nil {
				return "", exc
			}
			sub = v.R
		case obj.class.Name == "java/lang/String":
			arg = GoString(obj)
		default:
			s, exc := t.toString(obj)
			if exc != nil {
				return "", exc
			}
			arg = s
		}
		if sub != nil {
			s, exc := t.formatWith(sub, subArg)
			if exc != nil {
				return "", exc
			}
			arg = s
		}
		b.WriteString(arg)
	}
	b.WriteString(string(m.lit[last:]))
	return b.String(), nil
}

// msgParse is MessageFormat.parse(String, ParsePosition).
func (t *Thread) msgParse(m *msgFmt, src string, pos *parsePos) (*Object, *Object) {
	maxArg := -1
	for _, n := range m.args {
		maxArg = max(maxArg, n)
	}
	res := make([]*Object, maxArg+1)
	rs := []rune(src)
	po, so := 0, int(pos.index)
	match := func(n int) bool {
		return n == 0 || so+n <= len(rs) && string(rs[so:so+n]) == string(m.lit[po:po+n])
	}
	for i, off := range m.offsets {
		n := off - po
		if !match(n) {
			pos.errorIndex = int32(so)
			return nil, nil
		}
		so += n
		po += n
		if m.formats[i] == nil {
			end := len(m.lit)
			if i+1 < len(m.offsets) {
				end = m.offsets[i+1]
			}
			next := len(rs)
			if po < end {
				k := strings.Index(string(rs[so:]), string(m.lit[po:end]))
				if k < 0 {
					pos.errorIndex = int32(so)
					return nil, nil
				}
				next = so + len([]rune(string(rs[so:])[:k]))
			}
			v := string(rs[so:next])
			if v != "{"+strconv.Itoa(m.args[i])+"}" {
				res[m.args[i]] = t.vm.NewString(v)
			}
			so = next
		} else {
			pp := t.newParsePos(int32(so))
			v, exc := t.vcall(m.formats[i], "parseObject", "(Ljava/lang/String;Ljava/text/ParsePosition;)Ljava/lang/Object;", t.str(src), Ref(pp))
			if exc != nil {
				return nil, exc
			}
			if int(posOf(pp).index) == so {
				pos.errorIndex = int32(so)
				return nil, nil
			}
			res[m.args[i]] = v.R
			so = int(posOf(pp).index)
		}
	}
	n := len(m.lit) - po
	if !match(n) {
		pos.errorIndex = int32(so)
		return nil, nil
	}
	pos.index = int32(so + n)
	return t.vm.NewObjectArray("java/lang/Object", res), nil
}

// jformatter is a java.util.Formatter.
type jformatter struct {
	out    *Object
	loc    *Object
	closed bool
	ioExc  *Object
}

// formatTo formats a Formattable for %s.
func (t *Thread) formatTo(arg *Object, flags, width, precision int) (string, *Object) {
	sb, exc := t.construct("java/lang/StringBuilder", "()V")
	if exc != nil {
		return "", exc
	}
	f := t.vm.alloc(t.vm.mustLoad("java/util/Formatter"))
	f.native = &jformatter{out: sb, loc: t.defaultLocaleObj()}
	if _, exc := t.vcall(arg, "formatTo", "(Ljava/util/Formatter;III)V", Ref(f), Int(int32(flags)), Int(int32(width)), Int(int32(precision))); exc != nil {
		return "", exc
	}
	return t.toString(sb)
}

func init() {
	const mf = "java/text/MessageFormat"
	const s = "Ljava/lang/String;"
	const locD = "Ljava/util/Locale;"
	const sbD = "Ljava/lang/StringBuffer;"
	const fpD = "Ljava/text/FieldPosition;"
	const ppD = "Ljava/text/ParsePosition;"
	const fmtD = "Ljava/text/Format;"
	const iae = "java/lang/IllegalArgumentException"

	mOf := func(o *Object) *msgFmt {
		m, ok := o.native.(*msgFmt)
		if !ok {
			m = &msgFmt{}
			o.native = m
		}
		return m
	}
	initMF := func(t *Thread, o *Object, p *Object, loc *Object) *Object {
		if p == nil {
			return t.npe("")
		}
		m := &msgFmt{loc: loc}
		o.native = m
		return t.applyMsgPattern(m, GoString(p))
	}
	formatArr := func(t *Thread, a []Value) (Value, *Object) {
		if a[2].R == nil {
			return Value{}, t.npe("")
		}
		var args []*Object
		if a[1].R != nil {
			xs, ok := a[1].R.native.([]*Object)
			if !ok {
				return Value{}, t.throwNew("java/lang/ClassCastException", "class "+a[1].R.class.JavaName()+" cannot be cast to class [Ljava.lang.Object;")
			}
			args = xs
		}
		str, exc := t.msgFormat(mOf(a[0].R), args, a[1].R == nil)
		if exc != nil {
			return Value{}, exc
		}
		return t.vcall(a[2].R, "append", "("+s+")"+sbD, t.str(str))
	}
	reg(mf,
		"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, initMF(t, a[0].R, a[1].R, t.defaultLocaleObj())
		}),
		"<init>("+s+locD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, initMF(t, a[0].R, a[1].R, a[2].R)
		}),
		"setLocale("+locD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			mOf(a[0].R).loc = a[1].R
			return void, nil
		}),
		"getLocale()"+locD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(mOf(a[0].R).loc), nil }),
		"applyPattern("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, t.applyMsgPattern(mOf(a[0].R), jstr(a[1]))
		}),
		"toPattern()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := t.msgToPattern(mOf(a[0].R))
			if exc != nil {
				return Value{}, exc
			}
			return t.str(p), nil
		}),
		"setFormatsByArgumentIndex(["+fmtD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			fs := a[1].R.native.([]*Object)
			m := mOf(a[0].R)
			for j, n := range m.args {
				if n < len(fs) {
					m.formats[j] = fs[n]
				}
			}
			return void, nil
		}),
		"setFormats(["+fmtD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			fs := a[1].R.native.([]*Object)
			m := mOf(a[0].R)
			copy(m.formats, fs)
			return void, nil
		}),
		"setFormatByArgumentIndex(I"+fmtD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mOf(a[0].R)
			for j, n := range m.args {
				if n == int(a[1].I()) {
					m.formats[j] = a[2].R
				}
			}
			return void, nil
		}),
		"setFormat(I"+fmtD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mOf(a[0].R)
			i := a[1].I()
			if i < 0 || int(i) >= len(m.formats) {
				return void, t.throwNew("java/lang/ArrayIndexOutOfBoundsException", itoa(i))
			}
			m.formats[i] = a[2].R
			return void, nil
		}),
		"getFormatsByArgumentIndex()["+fmtD, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mOf(a[0].R)
			maxArg := -1
			for _, n := range m.args {
				maxArg = max(maxArg, n)
			}
			res := make([]*Object, maxArg+1)
			for j, n := range m.args {
				res[n] = m.formats[j]
			}
			return Ref(t.vm.NewObjectArray("java/text/Format", res)), nil
		}),
		"getFormats()["+fmtD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray("java/text/Format", append([]*Object(nil), mOf(a[0].R).formats...))), nil
		}),
		"format([Ljava/lang/Object;"+sbD+fpD+")"+sbD, nat(formatArr),
		"format(Ljava/lang/Object;"+sbD+fpD+")"+sbD, nat(formatArr),
		"format("+s+"[Ljava/lang/Object;)"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := &msgFmt{loc: t.defaultLocaleObj()}
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			if exc := t.applyMsgPattern(m, jstr(a[0])); exc != nil {
				return Value{}, exc
			}
			var args []*Object
			if a[1].R != nil {
				args = a[1].R.native.([]*Object)
			}
			str, exc := t.msgFormat(m, args, a[1].R == nil)
			if exc != nil {
				return Value{}, exc
			}
			return t.str(str), nil
		}),
		"parse("+s+ppD+")[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Ref(t.vm.NewObjectArray("java/lang/Object", nil)), nil
			}
			if a[2].R == nil {
				return Value{}, t.npe("")
			}
			o, exc := t.msgParse(mOf(a[0].R), jstr(a[1]), posOf(a[2].R))
			return Ref(o), exc
		}),
		"parseObject("+s+ppD+")Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Ref(t.vm.NewObjectArray("java/lang/Object", nil)), nil
			}
			if a[2].R == nil {
				return Value{}, t.npe("")
			}
			o, exc := t.msgParse(mOf(a[0].R), jstr(a[1]), posOf(a[2].R))
			return Ref(o), exc
		}),
		"parse("+s+")[Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			pp := t.newParsePos(0)
			var o *Object
			if a[1].R != nil {
				var exc *Object
				o, exc = t.msgParse(mOf(a[0].R), jstr(a[1]), posOf(pp))
				if exc != nil {
					return Value{}, exc
				}
			} else {
				return Ref(t.vm.NewObjectArray("java/lang/Object", nil)), nil
			}
			if p := posOf(pp); p.index == 0 {
				return Value{}, t.parseException("MessageFormat parse error!", p.errorIndex)
			}
			return Ref(o), nil
		}),
		"clone()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			mOf(a[0].R)
			c := cloneObject(a[0].R)
			m := mOf(c)
			for i, f := range m.formats {
				if f != nil {
					v, exc := t.vcall(f, "clone", "()Ljava/lang/Object;")
					if exc != nil {
						return Value{}, exc
					}
					m.formats[i] = v.R
				}
			}
			return Ref(c), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[1].R == nil || a[0].R.class != a[1].R.class {
				return Bool(false), nil
			}
			x, y := mOf(a[0].R), mOf(a[1].R)
			if string(x.lit) != string(y.lit) || len(x.offsets) != len(y.offsets) {
				return Bool(false), nil
			}
			for i := range x.offsets {
				if x.offsets[i] != y.offsets[i] || x.args[i] != y.args[i] {
					return Bool(false), nil
				}
				eq, exc := t.equalsObj(x.formats[i], y.formats[i])
				if exc != nil || !eq {
					return Bool(false), exc
				}
			}
			eq, exc := t.equalsObj(x.loc, y.loc)
			return Bool(eq), exc
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(javaStringHash(string(mOf(a[0].R).lit))), nil
		}),
	)

	// ---- Formatter ----
	const fc = "java/util/Formatter"
	fOf := func(o *Object) *jformatter {
		f, ok := o.native.(*jformatter)
		if !ok {
			f = &jformatter{}
			o.native = f
		}
		return f
	}
	open := func(t *Thread, o *Object) (*jformatter, *Object) {
		f := fOf(o)
		if f.closed {
			return nil, t.throwNew("java/util/FormatterClosedException", "")
		}
		return f, nil
	}
	newSB := func(t *Thread) (*Object, *Object) { return t.construct("java/lang/StringBuilder", "()V") }
	// writer wraps an OutputStream in a BufferedWriter over an
	// OutputStreamWriter with a charset, a charset name or UTF-8.
	writer := func(t *Thread, os *Object, cs Value, csDesc string) (*Object, *Object) {
		var w *Object
		var exc *Object
		if csDesc == "" {
			w, exc = t.construct("java/io/OutputStreamWriter", "(Ljava/io/OutputStream;)V", Ref(os))
		} else {
			if cs.R == nil {
				return nil, t.npe("")
			}
			w, exc = t.construct("java/io/OutputStreamWriter", "(Ljava/io/OutputStream;"+csDesc+")V", Ref(os), cs)
		}
		if exc != nil {
			return nil, exc
		}
		return t.construct("java/io/BufferedWriter", "(Ljava/io/Writer;)V", Ref(w))
	}
	set := func(o, out, loc *Object) { o.native = &jformatter{out: out, loc: loc} }
	type ctorKind struct {
		desc  string
		build func(t *Thread, a []Value) (out, loc *Object, exc *Object)
	}
	fileOut := func(t *Thread, target Value, desc string) (*Object, *Object) {
		if target.R == nil {
			return nil, t.npe("")
		}
		return t.construct("java/io/FileOutputStream", "("+desc+")V", target)
	}
	var ctors []any
	for _, k := range []ctorKind{
		{"()V", func(t *Thread, a []Value) (*Object, *Object, *Object) {
			sb, exc := newSB(t)
			return sb, t.defaultLocaleObj(), exc
		}},
		{"(Ljava/lang/Appendable;)V", func(t *Thread, a []Value) (*Object, *Object, *Object) {
			if a[1].R != nil {
				return a[1].R, t.defaultLocaleObj(), nil
			}
			sb, exc := newSB(t)
			return sb, t.defaultLocaleObj(), exc
		}},
		{"(" + locD + ")V", func(t *Thread, a []Value) (*Object, *Object, *Object) {
			sb, exc := newSB(t)
			return sb, a[1].R, exc
		}},
		{"(Ljava/lang/Appendable;" + locD + ")V", func(t *Thread, a []Value) (*Object, *Object, *Object) {
			if a[1].R != nil {
				return a[1].R, a[2].R, nil
			}
			sb, exc := newSB(t)
			return sb, a[2].R, exc
		}},
		{"(Ljava/io/PrintStream;)V", func(t *Thread, a []Value) (*Object, *Object, *Object) {
			if a[1].R == nil {
				return nil, nil, t.npe("")
			}
			return a[1].R, t.defaultLocaleObj(), nil
		}},
	} {
		k := k
		ctors = append(ctors, "<init>"+k.desc, nat(func(t *Thread, a []Value) (Value, *Object) {
			out, loc, exc := k.build(t, a)
			if exc != nil {
				return void, exc
			}
			set(a[0].R, out, loc)
			return void, nil
		}))
	}
	// The file and stream destinations.
	for _, dest := range []struct {
		desc string
		open func(t *Thread, v Value) (*Object, *Object)
	}{
		{s, func(t *Thread, v Value) (*Object, *Object) { return fileOut(t, v, s) }},
		{"Ljava/io/File;", func(t *Thread, v Value) (*Object, *Object) { return fileOut(t, v, "Ljava/io/File;") }},
		{"Ljava/io/OutputStream;", func(t *Thread, v Value) (*Object, *Object) {
			if v.R == nil {
				return nil, t.npe("")
			}
			return v.R, nil
		}},
	} {
		dest := dest
		for _, tail := range []struct {
			desc   string
			csDesc string
			hasLoc bool
		}{
			{"", "", false},
			{s, s, false},
			{s + locD, s, true},
			{"Ljava/nio/charset/Charset;" + locD, "Ljava/nio/charset/Charset;", true},
		} {
			tail := tail
			ctors = append(ctors, "<init>("+dest.desc+tail.desc+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				os, exc := dest.open(t, a[1])
				if exc != nil {
					return void, exc
				}
				var cs Value
				if tail.csDesc != "" {
					cs = a[2]
				}
				w, exc := writer(t, os, cs, tail.csDesc)
				if exc != nil {
					return void, exc
				}
				loc := t.defaultLocaleObj()
				if tail.hasLoc {
					loc = a[3].R
				}
				set(a[0].R, w, loc)
				return void, nil
			}))
		}
	}
	isIOE := func(t *Thread, exc *Object) bool { return isA(t, exc, "java/io/IOException") }
	doFormat := func(t *Thread, o *Object, fmtObj, args *Object) (Value, *Object) {
		f, exc := open(t, o)
		if exc != nil {
			return Value{}, exc
		}
		str, exc := t.format(fmtObj, args)
		if exc != nil {
			return Value{}, exc
		}
		if _, exc := t.vcall(f.out, "append", "(Ljava/lang/CharSequence;)Ljava/lang/Appendable;", Ref(str)); exc != nil {
			if !isIOE(t, exc) {
				return Value{}, exc
			}
			f.ioExc = exc
		}
		return Ref(o), nil
	}
	reg(fc, append(ctors,
		"locale()"+locD, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := open(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(f.loc), nil
		}),
		"out()Ljava/lang/Appendable;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := open(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			return Ref(f.out), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := open(t, a[0].R)
			if exc != nil {
				return Value{}, exc
			}
			str, exc := t.toString(f.out)
			return t.str(str), exc
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := open(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if isA(t, f.out, "java/io/Flushable") {
				if _, exc := t.vcall(f.out, "flush", "()V"); exc != nil {
					if !isIOE(t, exc) {
						return void, exc
					}
					f.ioExc = exc
				}
			}
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f := fOf(a[0].R)
			if f.closed {
				return void, nil
			}
			f.closed = true
			if isA(t, f.out, "java/io/Closeable") {
				if _, exc := t.vcall(f.out, "close", "()V"); exc != nil {
					if !isIOE(t, exc) {
						return void, exc
					}
					f.ioExc = exc
				}
			}
			return void, nil
		}),
		"ioException()Ljava/io/IOException;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fOf(a[0].R).ioExc), nil }),
		"format("+s+"[Ljava/lang/Object;)L"+fc+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			return doFormat(t, a[0].R, a[1].R, a[2].R)
		}),
		"format("+locD+s+"[Ljava/lang/Object;)L"+fc+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			return doFormat(t, a[0].R, a[2].R, a[3].R)
		}),
	)...)
	_ = iae
}
