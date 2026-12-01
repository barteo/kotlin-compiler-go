package vm

import (
	"strings"
	"unicode/utf8"
)

// matcher is the payload of a Matcher. Offsets are bytes of s, the input
// as UTF-8; char maps them to the input's UTF-16 indices.
type matcher struct {
	pattern  *Object
	r        *jregex
	input    *Object
	s        string
	char     []int // byte offset -> char index
	from, to int   // the region, in bytes
	m        []int // the last match's submatch offsets, or nil
	next     int   // where find searches next
	append   int   // appendReplacement's position
}

func (m *matcher) reset() {
	m.from, m.to = 0, len(m.s)
	m.m = nil
	m.next = 0
	m.append = 0
}

// byteOf returns the byte offset of char index i of the input.
func (m *matcher) byteOf(i int) int {
	for b, c := range m.char {
		if c >= i {
			return b
		}
	}
	return len(m.s)
}

func (t *Thread) newMatcher(p *Object, input *Object) (*Object, *Object) {
	s, exc := t.toStringObj(input)
	if exc != nil {
		return nil, exc
	}
	str := GoString(s)
	m := &matcher{pattern: p, r: p.native.(*jregex), input: input, s: str, char: byteToCharIndex(str)}
	m.reset()
	return t.vm.newGoOf("java/util/regex/Matcher", m), nil
}

// search finds the next match at or after byte offset at, within the
// region.
func (m *matcher) search(at int) bool {
	if at > m.to {
		m.m = nil
		return false
	}
	loc := m.r.re.FindStringSubmatchIndex(m.s[at:m.to])
	if loc == nil {
		m.m = nil
		return false
	}
	for i := range loc {
		if loc[i] >= 0 {
			loc[i] += at
		}
	}
	m.m = loc
	m.next = loc[1]
	if loc[0] == loc[1] {
		// After an empty match, the next search starts a char later.
		if loc[1] < len(m.s) {
			_, n := utf8.DecodeRuneInString(m.s[loc[1]:])
			m.next = loc[1] + n
		} else {
			m.next = loc[1] + 1
		}
	}
	return true
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		str = "Ljava/lang/String;"
		cs  = "Ljava/lang/CharSequence;"
		pat = "Ljava/util/regex/Pattern;"
		mat = "Ljava/util/regex/Matcher;"
	)
	newPattern := func(t *Thread, src *Object, flags int32) (Value, *Object) {
		if src == nil {
			return void, t.npe("")
		}
		r, exc := t.regex(GoString(src), flags)
		if exc != nil {
			return void, exc
		}
		return Ref(t.vm.newGoOf("java/util/regex/Pattern", r)), nil
	}
	pr := func(a []Value) *jregex { return a[0].R.native.(*jregex) }
	reg("java/util/regex/Pattern",
		"compile("+str+")"+pat, nat(func(t *Thread, a []Value) (Value, *Object) { return newPattern(t, a[0].R, 0) }),
		"compile("+str+"I)"+pat, nat(func(t *Thread, a []Value) (Value, *Object) { return newPattern(t, a[0].R, a[1].I()) }),
		"pattern()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pr(a).src), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pr(a).src), nil }),
		"flags()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(pr(a).flags), nil }),
		"matcher("+cs+")"+mat, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			o, exc := t.newMatcher(a[0].R, a[1].R)
			return Ref(o), exc
		}),
		"matches("+str+cs+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil || a[1].R == nil {
				return void, t.npe("")
			}
			r, exc := t.regex(GoString(a[0].R), 0)
			if exc != nil {
				return void, exc
			}
			s, exc := t.toString(a[1].R)
			return Bool(r.fullMatch(s)), exc
		}),
		"split("+cs+"I)[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			parts, exc := t.splitRe(s, pr(a), int(a[2].I()))
			if exc != nil {
				return void, exc
			}
			return t.stringArray(parts), nil
		}),
		"split("+cs+")[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			parts, exc := t.splitRe(s, pr(a), 0)
			if exc != nil {
				return void, exc
			}
			return t.stringArray(parts), nil
		}),
		"quote("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := GoString(a[0].R)
			if !strings.Contains(s, `\E`) {
				return t.str(`\Q` + s + `\E`), nil
			}
			return t.str(`\Q` + strings.ReplaceAll(s, `\E`, `\E\\E\Q`) + `\E`), nil
		}),
		"namedGroups()Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.namedGroups(pr(a))
		}),
	)

	mm := func(a []Value) *matcher { return a[0].R.native.(*matcher) }
	noMatch := func(t *Thread) *Object { return t.throwNew("java/lang/IllegalStateException", "No match found") }
	group := func(t *Thread, m *matcher, g int) (int, int, *Object) {
		if m.m == nil {
			return 0, 0, noMatch(t)
		}
		if g < 0 || g > len(m.m)/2-1 {
			return 0, 0, t.throwNew("java/lang/IndexOutOfBoundsException", "No group "+itoa(g))
		}
		return m.m[2*g], m.m[2*g+1], nil
	}
	named := func(t *Thread, m *matcher, name *Object) (int, *Object) {
		if name == nil {
			return 0, t.npe("Group name")
		}
		n := GoString(name)
		for i, x := range m.r.names {
			if i > 0 && x == n {
				return i, nil
			}
		}
		return 0, t.throwNew("java/lang/IllegalArgumentException", "No group with name <"+n+">")
	}
	charAt := func(m *matcher, b int) Value {
		if b < 0 {
			return Int(-1)
		}
		return Int(int32(m.char[b]))
	}
	groupStr := func(t *Thread, m *matcher, g int) (Value, *Object) {
		s, e, exc := group(t, m, g)
		if exc != nil || s < 0 {
			return void, exc
		}
		return t.str(m.s[s:e]), nil
	}
	appendTo := func(t *Thread, sb *Object, s string) {
		b := sb.native.(*strBuf)
		b.b = append(b.b, toUTF16(s)...)
	}
	replace := func(t *Thread, a []Value, n int) (Value, *Object) {
		m := mm(a)
		m.reset()
		out, exc := t.regexReplace(m.r, m.s, GoString(a[1].R), n)
		return t.str(out), exc
	}
	replaceFn := func(t *Thread, a []Value, n int) (Value, *Object) {
		m := mm(a)
		m.reset()
		var b strings.Builder
		last := 0
		for count := 0; (n < 0 || count < n) && m.search(m.next); count++ {
			b.WriteString(m.s[last:m.m[0]])
			r, exc := t.apply(a[1].R, a[0].R)
			if exc != nil {
				return void, exc
			}
			s, exc := t.toString(r)
			if exc != nil {
				return void, exc
			}
			if exc := t.expandReplacement(&b, m.r, m.s, m.m, s); exc != nil {
				return void, exc
			}
			last = m.m[1]
		}
		b.WriteString(m.s[last:])
		return t.str(b.String()), nil
	}
	appendRepl := func(t *Thread, a []Value) (Value, *Object) {
		m := mm(a)
		if m.m == nil {
			return void, noMatch(t)
		}
		var b strings.Builder
		b.WriteString(m.s[m.append:m.m[0]])
		if exc := t.expandReplacement(&b, m.r, m.s, m.m, GoString(a[2].R)); exc != nil {
			return void, exc
		}
		appendTo(t, a[1].R, b.String())
		m.append = m.m[1]
		return a[0], nil
	}
	appendTail := func(t *Thread, a []Value) (Value, *Object) {
		m := mm(a)
		appendTo(t, a[1].R, m.s[m.append:])
		return a[1], nil
	}
	matcherNatives := []any{
		"pattern()" + pat, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(mm(a).pattern), nil }),
		"reset()" + mat, nat(func(t *Thread, a []Value) (Value, *Object) {
			mm(a).reset()
			return a[0], nil
		}),
		"reset(" + cs + ")" + mat, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			s, exc := t.toStringObj(a[1].R)
			if exc != nil {
				return void, exc
			}
			m.input, m.s = a[1].R, GoString(s)
			m.char = byteToCharIndex(m.s)
			m.reset()
			return a[0], nil
		}),
		"usePattern(" + pat + ")" + mat, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Pattern cannot be null")
			}
			m := mm(a)
			m.pattern, m.r, m.m = a[1].R, a[1].R.native.(*jregex), nil
			return a[0], nil
		}),
		"start()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _, exc := group(t, mm(a), 0)
			return charAt(mm(a), s), exc
		}),
		"start(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _, exc := group(t, mm(a), int(a[1].I()))
			return charAt(mm(a), s), exc
		}),
		"start(" + str + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			g, exc := named(t, mm(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			s, _, exc := group(t, mm(a), g)
			return charAt(mm(a), s), exc
		}),
		"end()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, e, exc := group(t, mm(a), 0)
			return charAt(mm(a), e), exc
		}),
		"end(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, e, exc := group(t, mm(a), int(a[1].I()))
			return charAt(mm(a), e), exc
		}),
		"end(" + str + ")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			g, exc := named(t, mm(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			_, e, exc := group(t, mm(a), g)
			return charAt(mm(a), e), exc
		}),
		"group()" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return groupStr(t, mm(a), 0) }),
		"group(I)" + str, nat(func(t *Thread, a []Value) (Value, *Object) { return groupStr(t, mm(a), int(a[1].I())) }),
		"group(" + str + ")" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			g, exc := named(t, mm(a), a[1].R)
			if exc != nil {
				return void, exc
			}
			return groupStr(t, mm(a), g)
		}),
		"groupCount()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(mm(a).r.re.NumSubexp())), nil }),
		"hasMatch()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(mm(a).m != nil), nil }),
		"namedGroups()Ljava/util/Map;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.namedGroups(mm(a).r) }),
		"toString()" + str, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			last := ""
			if m.m != nil {
				last = m.s[m.m[0]:m.m[1]]
			}
			return t.str("java.util.regex.Matcher[pattern=" + m.r.src + " region=" + itoa(m.char[m.from]) + "," + itoa(m.char[m.to]) + " lastmatch=" + last + "]"), nil
		}),
	}
	reg("java/util/regex/Matcher", matcherNatives...)
	defGoClass("java/util/regex/Matcher$Result", "", []string{"java/util/regex/MatchResult"}, matcherNatives...)
	reg("java/util/regex/Matcher",
		"toMatchResult()Ljava/util/regex/MatchResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := *mm(a)
			return Ref(t.vm.newGo("java/util/regex/Matcher$Result", &c)), nil
		}),
		"matches()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			loc := m.r.full.FindStringSubmatchIndex(m.s[m.from:m.to])
			if loc == nil {
				m.m = nil
				return Bool(false), nil
			}
			for i := range loc {
				if loc[i] >= 0 {
					loc[i] += m.from
				}
			}
			m.m, m.next = loc, loc[1]
			return Bool(true), nil
		}),
		"lookingAt()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			if !m.search(m.from) || m.m[0] != m.from {
				m.m = nil
				return Bool(false), nil
			}
			return Bool(true), nil
		}),
		"find()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			return Bool(m.search(max(m.next, m.from))), nil
		}),
		"find(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			i := int(a[1].I())
			if i < 0 || i > m.char[len(m.s)] {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "Illegal start index")
			}
			m.reset()
			return Bool(m.search(m.byteOf(i))), nil
		}),
		"region(II)"+mat, nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			s, e := int(a[1].I()), int(a[2].I())
			n := m.char[len(m.s)]
			if s < 0 || s > n || e < s || e > n {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "start")
			}
			m.reset()
			m.from, m.to = m.byteOf(s), m.byteOf(e)
			m.next = m.from
			return a[0], nil
		}),
		"regionStart()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(mm(a).char[mm(a).from])), nil }),
		"regionEnd()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(mm(a).char[mm(a).to])), nil }),
		"hitEnd()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			m := mm(a)
			return Bool(m.m == nil || m.m[1] == m.to), nil
		}),
		"requireEnd()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"hasTransparentBounds()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"hasAnchoringBounds()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"useTransparentBounds(Z)"+mat, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"useAnchoringBounds(Z)"+mat, nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"quoteReplacement("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := GoString(a[0].R)
			if !strings.ContainsAny(s, `\$`) {
				return a[0], nil
			}
			var b strings.Builder
			for _, r := range s {
				if r == '\\' || r == '$' {
					b.WriteByte('\\')
				}
				b.WriteRune(r)
			}
			return t.str(b.String()), nil
		}),
		"appendReplacement(Ljava/lang/StringBuffer;"+str+")"+mat, nat(appendRepl),
		"appendReplacement(Ljava/lang/StringBuilder;"+str+")"+mat, nat(appendRepl),
		"appendTail(Ljava/lang/StringBuffer;)Ljava/lang/StringBuffer;", nat(appendTail),
		"appendTail(Ljava/lang/StringBuilder;)Ljava/lang/StringBuilder;", nat(appendTail),
		"replaceAll("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return replace(t, a, -1) }),
		"replaceFirst("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return replace(t, a, 1) }),
		"replaceAll(Ljava/util/function/Function;)"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return replaceFn(t, a, -1) }),
		"replaceFirst(Ljava/util/function/Function;)"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return replaceFn(t, a, 1) }),
	)

	// PatternSyntaxException.
	type pse struct {
		desc, pattern *Object
		index         int32
	}
	px := func(o *Object) *pse {
		p, _ := throwableOf(o).extra.(*pse)
		return p
	}
	reg("java/util/regex/PatternSyntaxException",
		"<init>("+str+str+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			throwableOf(a[0].R).extra = &pse{a[1].R, a[2].R, a[3].I()}
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := px(a[0].R); p != nil {
				return Int(p.index), nil
			}
			return Int(-1), nil
		}),
		"getDescription()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := px(a[0].R); p != nil {
				return Ref(p.desc), nil
			}
			return Ref(throwableOf(a[0].R).message), nil
		}),
		"getPattern()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p := px(a[0].R); p != nil {
				return Ref(p.pattern), nil
			}
			return void, nil
		}),
		"getMessage()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := px(a[0].R)
			if p == nil {
				return Ref(throwableOf(a[0].R).message), nil
			}
			s := ""
			if p.desc != nil {
				s = GoString(p.desc)
			}
			if p.index >= 0 {
				s += " near index " + itoa(p.index)
			}
			pat := "null"
			if p.pattern != nil {
				pat = GoString(p.pattern)
			}
			s += "\n" + pat
			if p.index >= 0 && p.pattern != nil && int(p.index) < len(pat) {
				s += "\n" + strings.Repeat(" ", int(p.index)) + "^"
			}
			return t.str(s), nil
		}),
	)
}

// namedGroups returns a pattern's named groups as a Map.
func (t *Thread) namedGroups(r *jregex) (Value, *Object) {
	o := t.vm.alloc(t.vm.mustLoad("java/util/HashMap"))
	m := newHashMap(-1, 0.75, false)
	m.owner = o
	o.native = m
	for i, n := range r.names {
		if i > 0 && n != "" {
			if _, _, exc := t.mapPut(m, t.vm.NewString(n), t.vm.box(Int(int32(i)), 'I'), false); exc != nil {
				return void, exc
			}
		}
	}
	return Ref(o), nil
}

// newGoOf returns a new object of a runtime library class with a Go
// payload.
func (vm *VM) newGoOf(class string, payload any) *Object {
	o := vm.alloc(vm.mustLoad(class))
	o.native = payload
	return o
}
