package vm

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A backtracking matcher of java.util.regex patterns, for the features
// RE2 lacks: lookaround, backreferences, atomic groups, possessive
// quantifiers, \G and class intersections. Patterns without them use
// Go's regexp.

// reEngine is what the regex natives need of a compiled pattern, which
// *regexp.Regexp has.
type reEngine interface {
	FindStringSubmatchIndex(s string) []int
	FindAllStringSubmatchIndex(s string, n int) [][]int
	FindAllStringIndex(s string, n int) [][]int
	MatchString(s string) bool
	NumSubexp() int
	SubexpNames() []string
}

type btOp byte

const (
	btChar    btOp = iota // a char of set
	btSeq                 // subs in order
	btAlt                 // one of subs
	btRepeat              // sub min..max times
	btGroup               // capturing group n
	btLook                // lookahead or lookbehind
	btAtomic              // sub, without backtracking into it
	btBackref             // the text group n matched
	btAssert              // an anchor or boundary
	btEmpty
)

type btNode struct {
	op         btOp
	subs       []*btNode
	set        func(r rune) bool
	min, max   int // max -1: unbounded
	greedy     bool
	possessive bool
	n          int  // group
	behind     bool // a lookbehind
	neg        bool // a negative lookaround
	fold       bool // case-insensitive
	ufold      bool // Unicode case folding
	anchor     byte // ^ $ A z Z b B G
	multiline  bool
	unixLines  bool
}

// btRegex is a pattern for the backtracking matcher.
type btRegex struct {
	root   *btNode
	ngroup int
	names  []string
	full   bool // matches only the whole input
}

type btParser struct {
	src    string
	i      int
	flags  int32
	ngroup int
	names  map[string]int
	err    string
}

const reUnicodeCase = 64

func compileBacktrack(src string, flags int32) (*btRegex, string) {
	p := &btParser{src: src, flags: flags, names: map[string]int{}}
	if flags&reLiteral != 0 {
		var subs []*btNode
		for _, r := range src {
			subs = append(subs, p.char(r))
		}
		return &btRegex{root: &btNode{op: btSeq, subs: subs}, names: []string{""}}, ""
	}
	root := p.alt()
	if p.err == "" && p.i < len(p.src) {
		p.fail("Unmatched closing ')'")
	}
	if p.err != "" {
		return nil, p.err
	}
	names := make([]string, p.ngroup+1)
	for n, i := range p.names {
		names[i] = n
	}
	return &btRegex{root: root, ngroup: p.ngroup, names: names}, ""
}

func (p *btParser) fail(msg string) {
	if p.err == "" {
		p.err = msg + " near index " + strconv.Itoa(p.i)
	}
	p.i = len(p.src)
}

func (p *btParser) more() bool { return p.i < len(p.src) }

func (p *btParser) peek() byte {
	if p.i < len(p.src) {
		return p.src[p.i]
	}
	return 0
}

func (p *btParser) skipComments() {
	if p.flags&reComments == 0 {
		return
	}
	for p.i < len(p.src) {
		switch c := p.src[p.i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			p.i++
		case c == '#':
			for p.i < len(p.src) && p.src[p.i] != '\n' {
				p.i++
			}
		default:
			return
		}
	}
}

func (p *btParser) alt() *btNode {
	var alts []*btNode
	for {
		alts = append(alts, p.seq())
		if p.peek() != '|' {
			break
		}
		p.i++
	}
	if len(alts) == 1 {
		return alts[0]
	}
	return &btNode{op: btAlt, subs: alts}
}

func (p *btParser) seq() *btNode {
	var subs []*btNode
	for {
		p.skipComments()
		if !p.more() || p.peek() == '|' || p.peek() == ')' {
			break
		}
		atom := p.atom()
		if atom == nil {
			continue
		}
		subs = append(subs, p.quantified(atom))
	}
	return &btNode{op: btSeq, subs: subs}
}

func (p *btParser) quantified(atom *btNode) *btNode {
	for {
		p.skipComments()
		min, max := -1, -1
		switch p.peek() {
		case '*':
			min, max = 0, -1
			p.i++
		case '+':
			min, max = 1, -1
			p.i++
		case '?':
			min, max = 0, 1
			p.i++
		case '{':
			j := p.i + 1
			k := j
			for k < len(p.src) && p.src[k] >= '0' && p.src[k] <= '9' {
				k++
			}
			if k == j {
				p.fail("Illegal repetition")
				return atom
			}
			min, _ = strconv.Atoi(p.src[j:k])
			max = min
			if k < len(p.src) && p.src[k] == ',' {
				k++
				l := k
				for k < len(p.src) && p.src[k] >= '0' && p.src[k] <= '9' {
					k++
				}
				max = -1
				if k > l {
					max, _ = strconv.Atoi(p.src[l:k])
				}
			}
			if k >= len(p.src) || p.src[k] != '}' {
				p.fail("Unclosed counted closure")
				return atom
			}
			if max != -1 && max < min {
				p.fail("Illegal repetition range")
				return atom
			}
			p.i = k + 1
		default:
			return atom
		}
		n := &btNode{op: btRepeat, subs: []*btNode{atom}, min: min, max: max, greedy: true}
		switch p.peek() {
		case '?':
			n.greedy = false
			p.i++
		case '+':
			n.possessive = true
			p.i++
		}
		atom = n
	}
}

func (p *btParser) char(r rune) *btNode {
	return p.setNode(func(c rune) bool { return c == r })
}

func (p *btParser) setNode(f func(r rune) bool) *btNode {
	return &btNode{op: btChar, set: f, fold: p.flags&reCaseInsensitive != 0, ufold: p.flags&reUnicodeCase != 0}
}

func (p *btParser) atom() *btNode {
	c := p.peek()
	switch c {
	case '(':
		return p.group()
	case '[':
		p.i++
		f := p.class()
		return p.setNode(f)
	case '.':
		p.i++
		dotall, unix := p.flags&reDotall != 0, p.flags&reUnixLines != 0
		return &btNode{op: btChar, set: func(r rune) bool { return dotall || !isLineTerm(r, unix) }}
	case '^':
		p.i++
		return &btNode{op: btAssert, anchor: '^', multiline: p.flags&reMultiline != 0, unixLines: p.flags&reUnixLines != 0}
	case '$':
		p.i++
		return &btNode{op: btAssert, anchor: '$', multiline: p.flags&reMultiline != 0, unixLines: p.flags&reUnixLines != 0}
	case '\\':
		return p.escape()
	case '*', '+', '?':
		p.fail("Dangling meta character '" + string(c) + "'")
		return nil
	}
	r, n := utf8.DecodeRuneInString(p.src[p.i:])
	p.i += n
	return p.char(r)
}

func (p *btParser) group() *btNode {
	p.i++ // (
	saved := p.flags
	var n *btNode
	switch {
	case strings.HasPrefix(p.src[p.i:], "?:"):
		p.i += 2
		n = p.alt()
	case strings.HasPrefix(p.src[p.i:], "?="), strings.HasPrefix(p.src[p.i:], "?!"):
		neg := p.src[p.i+1] == '!'
		p.i += 2
		n = &btNode{op: btLook, neg: neg, subs: []*btNode{p.alt()}}
	case strings.HasPrefix(p.src[p.i:], "?<="), strings.HasPrefix(p.src[p.i:], "?<!"):
		neg := p.src[p.i+2] == '!'
		p.i += 3
		n = &btNode{op: btLook, behind: true, neg: neg, subs: []*btNode{p.alt()}}
	case strings.HasPrefix(p.src[p.i:], "?>"):
		p.i += 2
		n = &btNode{op: btAtomic, subs: []*btNode{p.alt()}}
	case strings.HasPrefix(p.src[p.i:], "?<"):
		p.i += 2
		j := strings.IndexByte(p.src[p.i:], '>')
		if j <= 0 {
			p.fail("named capturing group is missing trailing '>'")
			return nil
		}
		name := p.src[p.i : p.i+j]
		p.i += j + 1
		if _, dup := p.names[name]; dup {
			p.fail("Named capturing group <" + name + "> is already defined")
			return nil
		}
		p.ngroup++
		idx := p.ngroup
		p.names[name] = idx
		n = &btNode{op: btGroup, n: idx, subs: []*btNode{p.alt()}}
	case strings.HasPrefix(p.src[p.i:], "?"):
		p.i++
		on := true
		for p.more() && p.peek() != ')' && p.peek() != ':' {
			var f int32
			switch p.peek() {
			case 'i':
				f = reCaseInsensitive
			case 'm':
				f = reMultiline
			case 's':
				f = reDotall
			case 'x':
				f = reComments
			case 'd':
				f = reUnixLines
			case 'u':
				f = reUnicodeCase
			case 'U':
				f = 256
			case '-':
				on = false
			default:
				p.fail("Unknown inline modifier")
				return nil
			}
			if on {
				p.flags |= f
			} else {
				p.flags &^= f
			}
			p.i++
		}
		if p.peek() == ')' {
			// The flags hold to the end of the enclosing group.
			p.i++
			return nil
		}
		p.i++ // :
		n = p.alt()
	default:
		p.ngroup++
		idx := p.ngroup
		n = &btNode{op: btGroup, n: idx, subs: []*btNode{p.alt()}}
	}
	p.flags = saved
	if p.peek() != ')' {
		p.fail("Unclosed group")
		return nil
	}
	p.i++
	return n
}

func isLineTerm(r rune, unix bool) bool {
	if unix {
		return r == '\n'
	}
	return r == '\n' || r == '\r' || r == 0x85 || r == 0x2028 || r == 0x2029
}

func isWordChar(r rune) bool {
	return r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}

func (p *btParser) escape() *btNode {
	p.i++ // backslash
	if !p.more() {
		p.fail("Unexpected internal error")
		return nil
	}
	c := p.src[p.i]
	switch c {
	case 'A', 'z', 'Z', 'b', 'B', 'G':
		p.i++
		if c == 'b' && strings.HasPrefix(p.src[p.i:], "{g}") {
			p.fail("\\b{g} is not supported")
			return nil
		}
		return &btNode{op: btAssert, anchor: c, unixLines: p.flags&reUnixLines != 0}
	case 'Q':
		p.i++
		end := strings.Index(p.src[p.i:], `\E`)
		lit := p.src[p.i:]
		if end >= 0 {
			lit = p.src[p.i : p.i+end]
			p.i += end + 2
		} else {
			p.i = len(p.src)
		}
		var subs []*btNode
		for _, r := range lit {
			subs = append(subs, p.char(r))
		}
		return &btNode{op: btSeq, subs: subs}
	case 'k':
		p.i++
		if p.peek() != '<' {
			p.fail("\\k is not followed by '<' for named capturing group")
			return nil
		}
		j := strings.IndexByte(p.src[p.i:], '>')
		if j < 0 {
			p.fail("named capturing group is missing trailing '>'")
			return nil
		}
		name := p.src[p.i+1 : p.i+j]
		p.i += j + 1
		idx, ok := p.names[name]
		if !ok {
			p.fail("named capturing group <" + name + "> does not exist")
			return nil
		}
		return &btNode{op: btBackref, n: idx, fold: p.flags&reCaseInsensitive != 0}
	case 'R':
		p.i++
		// \r\n, or one line terminator: (?>\r\n|[\n\x0B\f\r\x85  ]).
		crlf := &btNode{op: btSeq, subs: []*btNode{p.char('\r'), p.char('\n')}}
		one := p.setNode(func(r rune) bool {
			return r == '\n' || r == 0x0B || r == '\f' || r == '\r' || r == 0x85 || r == 0x2028 || r == 0x2029
		})
		return &btNode{op: btAtomic, subs: []*btNode{{op: btAlt, subs: []*btNode{crlf, one}}}}
	}
	if c >= '1' && c <= '9' {
		// Java takes the longest number that is an existing group.
		j := p.i + 1
		n := int(c - '0')
		for j < len(p.src) && p.src[j] >= '0' && p.src[j] <= '9' {
			m := n*10 + int(p.src[j]-'0')
			if m > p.ngroup {
				break
			}
			n = m
			j++
		}
		p.i = j
		return &btNode{op: btBackref, n: n, fold: p.flags&reCaseInsensitive != 0}
	}
	f := p.classEscape()
	if f == nil {
		return nil
	}
	return p.setNode(f)
}

// classEscape parses an escape that is a char or a class, after its
// backslash.
func (p *btParser) classEscape() func(r rune) bool {
	c := p.src[p.i]
	p.i++
	is := func(x rune) func(r rune) bool { return func(r rune) bool { return r == x } }
	switch c {
	case 'd':
		return func(r rune) bool { return r >= '0' && r <= '9' }
	case 'D':
		return func(r rune) bool { return !(r >= '0' && r <= '9') }
	case 'w':
		return isWordChar
	case 'W':
		return func(r rune) bool { return !isWordChar(r) }
	case 's':
		return func(r rune) bool { return r == ' ' || r >= '\t' && r <= '\r' }
	case 'S':
		return func(r rune) bool { return !(r == ' ' || r >= '\t' && r <= '\r') }
	case 'h':
		return isHSpace
	case 'H':
		return func(r rune) bool { return !isHSpace(r) }
	case 'v':
		return isVSpace
	case 'V':
		return func(r rune) bool { return !isVSpace(r) }
	case 't':
		return is('\t')
	case 'n':
		return is('\n')
	case 'r':
		return is('\r')
	case 'f':
		return is('\f')
	case 'a':
		return is(7)
	case 'e':
		return is(27)
	case 'c':
		if !p.more() {
			p.fail("Illegal control escape sequence")
			return nil
		}
		x := rune(p.src[p.i]) ^ 64
		p.i++
		return is(x)
	case '0':
		v, n := 0, 0
		for n < 3 && p.i < len(p.src) && p.src[p.i] >= '0' && p.src[p.i] <= '7' && v*8+int(p.src[p.i]-'0') <= 0377 {
			v = v*8 + int(p.src[p.i]-'0')
			p.i++
			n++
		}
		if n == 0 {
			p.fail("Illegal octal escape sequence")
			return nil
		}
		return is(rune(v))
	case 'x':
		if p.peek() == '{' {
			j := strings.IndexByte(p.src[p.i:], '}')
			if j < 0 {
				p.fail("Unclosed hexadecimal escape sequence")
				return nil
			}
			v, err := strconv.ParseUint(p.src[p.i+1:p.i+j], 16, 32)
			if err != nil {
				p.fail("Illegal hexadecimal escape sequence")
				return nil
			}
			p.i += j + 1
			return is(rune(v))
		}
		if p.i+2 > len(p.src) {
			p.fail("Illegal hexadecimal escape sequence")
			return nil
		}
		v, err := strconv.ParseUint(p.src[p.i:p.i+2], 16, 8)
		if err != nil {
			p.fail("Illegal hexadecimal escape sequence")
			return nil
		}
		p.i += 2
		return is(rune(v))
	case 'u':
		if p.i+4 > len(p.src) {
			p.fail("Illegal Unicode escape sequence")
			return nil
		}
		v, err := strconv.ParseUint(p.src[p.i:p.i+4], 16, 16)
		if err != nil {
			p.fail("Illegal Unicode escape sequence")
			return nil
		}
		p.i += 4
		r := rune(v)
		// A surrogate pair of escapes is one code point.
		if utf16IsHigh(r) && strings.HasPrefix(p.src[p.i:], `\u`) && p.i+6 <= len(p.src) {
			if w, err := strconv.ParseUint(p.src[p.i+2:p.i+6], 16, 16); err == nil && rune(w) >= 0xDC00 && rune(w) <= 0xDFFF {
				p.i += 6
				r = (r-0xD800)<<10 + (rune(w) - 0xDC00) + 0x10000
			}
		}
		return is(r)
	case 'p', 'P':
		name := ""
		if p.peek() == '{' {
			j := strings.IndexByte(p.src[p.i:], '}')
			if j < 0 {
				p.fail("Unclosed character family")
				return nil
			}
			name = p.src[p.i+1 : p.i+j]
			p.i += j + 1
		} else if p.more() {
			name = p.src[p.i : p.i+1]
			p.i++
		}
		f := unicodeClass(name)
		if f == nil {
			p.fail("Unknown character property name {" + name + "}")
			return nil
		}
		if c == 'P' {
			return func(r rune) bool { return !f(r) }
		}
		return f
	}
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
		p.i--
		p.fail("Illegal/unsupported escape sequence")
		return nil
	}
	p.i--
	r, n := utf8.DecodeRuneInString(p.src[p.i:])
	p.i += n
	return is(r)
}

func utf16IsHigh(r rune) bool { return r >= 0xD800 && r <= 0xDBFF }

func isHSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == 0xA0 || r == 0x1680 || r == 0x180e || r >= 0x2000 && r <= 0x200a || r == 0x202f || r == 0x205f || r == 0x3000
}

func isVSpace(r rune) bool {
	return r == '\n' || r == 0x0B || r == '\f' || r == '\r' || r == 0x85 || r == 0x2028 || r == 0x2029
}

// unicodeClass returns the class of a \p{name}, or nil.
func unicodeClass(name string) func(r rune) bool {
	posix := map[string]func(r rune) bool{
		"Lower": func(r rune) bool { return r >= 'a' && r <= 'z' },
		"Upper": func(r rune) bool { return r >= 'A' && r <= 'Z' },
		"ASCII": func(r rune) bool { return r < 0x80 },
		"Alpha": func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' },
		"Digit": func(r rune) bool { return r >= '0' && r <= '9' },
		"Alnum": func(r rune) bool { return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' },
		"Punct": func(r rune) bool {
			return r >= '!' && r <= '/' || r >= ':' && r <= '@' || r >= '[' && r <= '`' || r >= '{' && r <= '~'
		},
		"Graph":  func(r rune) bool { return r >= '!' && r <= '~' },
		"Print":  func(r rune) bool { return r >= ' ' && r <= '~' },
		"Blank":  func(r rune) bool { return r == ' ' || r == '\t' },
		"Cntrl":  func(r rune) bool { return r < 0x20 || r == 0x7F },
		"XDigit": func(r rune) bool { return r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' },
		"Space":  func(r rune) bool { return r == ' ' || r >= '\t' && r <= '\r' },

		"javaLowerCase": unicode.IsLower,
		"javaUpperCase": unicode.IsUpper,
		"javaWhitespace": func(r rune) bool {
			return r >= '\t' && r <= '\r' || r >= 0x1C && r <= 0x1F || r != 0xA0 && r != 0x2007 && r != 0x202F && unicode.Is(unicode.Z, r)
		},
		"javaLetter":        unicode.IsLetter,
		"javaDigit":         unicode.IsDigit,
		"javaLetterOrDigit": func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
		"javaAlphabetic":    func(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) },
		"IsAlphabetic":      func(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) },
		"IsLetter":          unicode.IsLetter,
		"IsDigit":           unicode.IsDigit,
		"IsUppercase":       unicode.IsUpper,
		"IsLowercase":       unicode.IsLower,
		"IsWhite_Space":     unicode.IsSpace,
		"IsWhiteSpace":      unicode.IsSpace,
		"IsPunctuation":     unicode.IsPunct,
		"IsControl":         unicode.IsControl,
	}
	if f, ok := posix[name]; ok {
		return f
	}
	if b, ok := blockOf(name); ok {
		return func(r rune) bool { return r >= b.lo && r <= b.hi }
	}
	n := name
	for _, prefix := range []string{"Is", "general_category=", "gc=", "script=", "sc=", "In", "block=", "blk="} {
		if t, ok := strings.CutPrefix(n, prefix); ok && t != "" {
			n = t
			break
		}
	}
	if t, ok := unicode.Categories[n]; ok {
		return func(r rune) bool { return unicode.Is(t, r) }
	}
	if n == "LC" || n == "L&" {
		return func(r rune) bool { return unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt) }
	}
	for k, t := range unicode.Scripts {
		if strings.EqualFold(k, n) {
			return func(r rune) bool { return unicode.Is(t, r) }
		}
	}
	return nil
}

// class parses a character class after its '['.
func (p *btParser) class() func(r rune) bool {
	neg := false
	if p.peek() == '^' {
		neg = true
		p.i++
	}
	var items []func(r rune) bool
	var inter func(r rune) bool // the classes intersected so far
	first := true
	for {
		if !p.more() {
			p.fail("Unclosed character class")
			return nil
		}
		c := p.peek()
		if c == ']' && !first {
			p.i++
			break
		}
		first = false
		if strings.HasPrefix(p.src[p.i:], "&&") {
			p.i += 2
			cur := union(items)
			if inter != nil {
				prev := inter
				inter = func(r rune) bool { return prev(r) && cur(r) }
			} else {
				inter = cur
			}
			items = nil
			continue
		}
		if c == '[' {
			p.i++
			items = append(items, p.class())
			continue
		}
		var lo rune
		var single bool
		if c == '\\' {
			p.i++
			if p.peek() == 'Q' {
				p.i++
				end := strings.Index(p.src[p.i:], `\E`)
				lit := p.src[p.i:]
				if end >= 0 {
					lit = p.src[p.i : p.i+end]
					p.i += end + 2
				} else {
					p.i = len(p.src)
				}
				for _, r := range lit {
					r := r
					items = append(items, func(x rune) bool { return x == r })
				}
				continue
			}
			start := p.i
			f := p.classEscape()
			if f == nil {
				return nil
			}
			// A single char escape can start a range.
			if r, ok := escapedChar(p.src[start:p.i]); ok {
				lo, single = r, true
			} else {
				items = append(items, f)
				continue
			}
		} else {
			r, n := utf8.DecodeRuneInString(p.src[p.i:])
			p.i += n
			lo, single = r, true
		}
		if single && p.peek() == '-' && p.i+1 < len(p.src) && p.src[p.i+1] != ']' && p.src[p.i+1] != '[' {
			p.i++
			var hi rune
			if p.peek() == '\\' {
				p.i++
				start := p.i
				if p.classEscape() == nil {
					return nil
				}
				r, ok := escapedChar(p.src[start:p.i])
				if !ok {
					p.fail("Illegal character range")
					return nil
				}
				hi = r
			} else {
				r, n := utf8.DecodeRuneInString(p.src[p.i:])
				p.i += n
				hi = r
			}
			if hi < lo {
				p.fail("Illegal character range")
				return nil
			}
			l, h := lo, hi
			items = append(items, func(r rune) bool { return r >= l && r <= h })
			continue
		}
		l := lo
		items = append(items, func(r rune) bool { return r == l })
	}
	f := union(items)
	if inter != nil {
		cur := f
		prev := inter
		f = func(r rune) bool { return prev(r) && cur(r) }
	}
	if neg {
		g := f
		return func(r rune) bool { return !g(r) }
	}
	return f
}

// escapedChar returns the char of an escape that is one char.
func escapedChar(esc string) (rune, bool) {
	if esc == "" {
		return 0, false
	}
	switch esc[0] {
	case 'd', 'D', 'w', 'W', 's', 'S', 'h', 'H', 'v', 'V', 'p', 'P':
		return 0, false
	}
	p := &btParser{src: esc}
	f := p.classEscape()
	if f == nil {
		return 0, false
	}
	// Find the char: escapes of one char match exactly one.
	switch esc[0] {
	case 't':
		return '\t', true
	case 'n':
		return '\n', true
	case 'r':
		return '\r', true
	case 'f':
		return '\f', true
	case 'a':
		return 7, true
	case 'e':
		return 27, true
	case 'c':
		return rune(esc[1]) ^ 64, true
	case '0':
		v, _ := strconv.ParseUint(esc[1:], 8, 32)
		return rune(v), true
	case 'x':
		s := strings.Trim(esc[1:], "{}")
		v, _ := strconv.ParseUint(s, 16, 32)
		return rune(v), true
	case 'u':
		v, _ := strconv.ParseUint(esc[1:5], 16, 32)
		return rune(v), true
	}
	r, _ := utf8.DecodeRuneInString(esc)
	return r, true
}

func union(fs []func(r rune) bool) func(r rune) bool {
	return func(r rune) bool {
		for _, f := range fs {
			if f(r) {
				return true
			}
		}
		return false
	}
}

// ---- Matching ----

type btMatch struct {
	re    *btRegex
	s     string
	caps  []int
	gpos  int // \G: where the search started
	steps int
}

type btCont func(pos int) bool

func (m *btMatch) charAt(pos int) (rune, int) {
	if pos >= len(m.s) {
		return -1, 0
	}
	return utf8.DecodeRuneInString(m.s[pos:])
}

func (m *btMatch) charBefore(pos int) rune {
	if pos <= 0 {
		return -1
	}
	r, _ := utf8.DecodeLastRuneInString(m.s[:pos])
	return r
}

func foldMatch(n *btNode, r rune) bool {
	if n.set(r) {
		return true
	}
	if !n.fold {
		return false
	}
	if !n.ufold {
		switch {
		case r >= 'a' && r <= 'z':
			return n.set(r - 32)
		case r >= 'A' && r <= 'Z':
			return n.set(r + 32)
		}
		return false
	}
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if n.set(f) {
			return true
		}
	}
	return false
}

func (m *btMatch) match(n *btNode, pos int, k btCont) bool {
	switch n.op {
	case btEmpty:
		return k(pos)
	case btChar:
		r, w := m.charAt(pos)
		if w == 0 || !foldMatch(n, r) {
			return false
		}
		return k(pos + w)
	case btSeq:
		return m.seq(n.subs, pos, k)
	case btAlt:
		for _, a := range n.subs {
			if m.match(a, pos, k) {
				return true
			}
		}
		return false
	case btGroup:
		i := 2 * n.n
		return m.match(n.subs[0], pos, func(p int) bool {
			s0, s1 := m.caps[i], m.caps[i+1]
			m.caps[i], m.caps[i+1] = pos, p
			if k(p) {
				return true
			}
			m.caps[i], m.caps[i+1] = s0, s1
			return false
		})
	case btRepeat:
		if n.possessive {
			return m.atomic(&btNode{op: btRepeat, subs: n.subs, min: n.min, max: n.max, greedy: true}, pos, k)
		}
		return m.repeat(n, 0, pos, -1, k)
	case btAtomic:
		return m.atomic(n.subs[0], pos, k)
	case btLook:
		saved := append([]int(nil), m.caps...)
		var ok bool
		if n.behind {
			ok = m.lookbehind(n.subs[0], pos)
		} else {
			ok = m.match(n.subs[0], pos, func(int) bool { return true })
		}
		if n.neg {
			copy(m.caps, saved)
			if ok {
				return false
			}
			return k(pos)
		}
		if !ok {
			copy(m.caps, saved)
			return false
		}
		if k(pos) {
			return true
		}
		copy(m.caps, saved)
		return false
	case btBackref:
		i := 2 * n.n
		if i+1 >= len(m.caps) || m.caps[i] < 0 {
			return false
		}
		g := m.s[m.caps[i]:m.caps[i+1]]
		if len(m.s)-pos < len(g) {
			if !n.fold {
				return false
			}
		}
		if !n.fold {
			if !strings.HasPrefix(m.s[pos:], g) {
				return false
			}
			return k(pos + len(g))
		}
		// Case-insensitive: compare char by char.
		p := pos
		for _, gr := range g {
			r, w := m.charAt(p)
			if w == 0 || !(r == gr || unicode.SimpleFold(r) == gr || unicode.ToLower(r) == unicode.ToLower(gr)) {
				return false
			}
			p += w
		}
		return k(p)
	case btAssert:
		if m.assert(n, pos) {
			return k(pos)
		}
		return false
	}
	return false
}

func (m *btMatch) seq(subs []*btNode, pos int, k btCont) bool {
	if len(subs) == 0 {
		return k(pos)
	}
	if len(subs) == 1 {
		return m.match(subs[0], pos, k)
	}
	return m.match(subs[0], pos, func(p int) bool { return m.seq(subs[1:], p, k) })
}

// repeat matches n's sub from its i-th time on; last is where the
// previous time started, to stop empty times from looping.
func (m *btMatch) repeat(n *btNode, i, pos, last int, k btCont) bool {
	sub := n.subs[0]
	again := func(p int) bool {
		if p == pos && i >= n.min {
			return false
		}
		return m.repeat(n, i+1, p, pos, k)
	}
	if i < n.min {
		return m.match(sub, pos, again)
	}
	if n.max != -1 && i >= n.max {
		return k(pos)
	}
	if n.greedy {
		if m.match(sub, pos, again) {
			return true
		}
		return k(pos)
	}
	if k(pos) {
		return true
	}
	return m.match(sub, pos, again)
}

func (m *btMatch) atomic(sub *btNode, pos int, k btCont) bool {
	end := -1
	saved := append([]int(nil), m.caps...)
	m.match(sub, pos, func(p int) bool { end = p; return true })
	if end < 0 {
		copy(m.caps, saved)
		return false
	}
	if k(end) {
		return true
	}
	copy(m.caps, saved)
	return false
}

func (m *btMatch) lookbehind(sub *btNode, pos int) bool {
	lo := 0
	if w := maxWidth(sub); w >= 0 && pos-w > 0 {
		lo = pos - w
	}
	for start := pos; start >= lo; start-- {
		if start < len(m.s) && start > 0 && !utf8.RuneStart(m.s[start]) {
			continue
		}
		if m.match(sub, start, func(p int) bool { return p == pos }) {
			return true
		}
	}
	return false
}

// maxWidth is the most bytes a node matches, or -1 if unbounded.
func maxWidth(n *btNode) int {
	switch n.op {
	case btChar:
		return utf8.UTFMax
	case btSeq:
		w := 0
		for _, s := range n.subs {
			x := maxWidth(s)
			if x < 0 {
				return -1
			}
			w += x
		}
		return w
	case btAlt:
		w := 0
		for _, s := range n.subs {
			x := maxWidth(s)
			if x < 0 {
				return -1
			}
			w = max(w, x)
		}
		return w
	case btRepeat:
		if n.max < 0 {
			return -1
		}
		x := maxWidth(n.subs[0])
		if x < 0 {
			return -1
		}
		return x * n.max
	case btGroup, btAtomic:
		return maxWidth(n.subs[0])
	case btBackref:
		return -1
	}
	return 0
}

func (m *btMatch) assert(n *btNode, pos int) bool {
	switch n.anchor {
	case 'A':
		return pos == 0
	case 'z':
		return pos == len(m.s)
	case 'G':
		return pos == m.gpos
	case 'b', 'B':
		a := pos > 0 && isWordChar(m.charBefore(pos))
		r, w := m.charAt(pos)
		b := w > 0 && isWordChar(r)
		return (a != b) == (n.anchor == 'b')
	case '^':
		if pos == 0 {
			return true
		}
		if !n.multiline || pos >= len(m.s) {
			return false
		}
		prev := m.charBefore(pos)
		if !isLineTerm(prev, n.unixLines) {
			return false
		}
		// Not between \r and \n.
		r, _ := m.charAt(pos)
		return !(prev == '\r' && r == '\n' && !n.unixLines)
	case '$', 'Z':
		if pos == len(m.s) {
			return true
		}
		r, w := m.charAt(pos)
		if !isLineTerm(r, n.unixLines) {
			return false
		}
		if n.anchor == '$' && n.multiline {
			return !(r == '\n' && m.charBefore(pos) == '\r' && !n.unixLines)
		}
		// Only before the final line terminator.
		rest := m.s[pos+w:]
		if r == '\r' && !n.unixLines && strings.HasPrefix(rest, "\n") {
			rest = rest[1:]
		}
		if r == '\n' && m.charBefore(pos) == '\r' && !n.unixLines && rest == "" {
			return false
		}
		return rest == ""
	}
	return false
}

// matchAt tries to match at pos, returning the captures.
func (re *btRegex) matchAt(s string, pos, gpos int) []int {
	m := &btMatch{re: re, s: s, caps: make([]int, 2*(re.ngroup+1)), gpos: gpos}
	for i := range m.caps {
		m.caps[i] = -1
	}
	end := -1
	ok := m.match(re.root, pos, func(p int) bool {
		if re.full && p != len(s) {
			return false
		}
		end = p
		return true
	})
	if !ok {
		return nil
	}
	m.caps[0], m.caps[1] = pos, end
	return m.caps
}

func (re *btRegex) find(s string, from int) []int {
	for pos := from; pos <= len(s); {
		if c := re.matchAt(s, pos, from); c != nil {
			return c
		}
		if re.full || pos == len(s) {
			break
		}
		_, w := utf8.DecodeRuneInString(s[pos:])
		pos += w
	}
	return nil
}

func (re *btRegex) FindStringSubmatchIndex(s string) []int { return re.find(s, 0) }

func (re *btRegex) FindAllStringSubmatchIndex(s string, n int) [][]int {
	var out [][]int
	for pos := 0; pos <= len(s) && (n < 0 || len(out) < n); {
		c := re.find(s, pos)
		if c == nil {
			break
		}
		out = append(out, c)
		if c[1] == c[0] {
			if c[1] >= len(s) {
				break
			}
			_, w := utf8.DecodeRuneInString(s[c[1]:])
			pos = c[1] + w
		} else {
			pos = c[1]
		}
		if re.full {
			break
		}
	}
	return out
}

func (re *btRegex) FindAllStringIndex(s string, n int) [][]int {
	all := re.FindAllStringSubmatchIndex(s, n)
	for i, c := range all {
		all[i] = c[:2]
	}
	return all
}

func (re *btRegex) MatchString(s string) bool { return re.find(s, 0) != nil }
func (re *btRegex) NumSubexp() int            { return re.ngroup }
func (re *btRegex) SubexpNames() []string     { return re.names }

// anchoredFull returns the pattern matching only whole inputs.
func (re *btRegex) anchoredFull() *btRegex {
	c := *re
	c.full = true
	return &c
}
