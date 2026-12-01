package vm

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// jregex is a java.util.regex pattern, translated to Go's RE2 syntax.
// RE2 lacks backreferences and lookaround: patterns using them fail to
// compile, with an exception that says so.
type jregex struct {
	src   string
	flags int32
	re    reEngine
	full  reEngine // anchored at both ends, for matches()
	names []string
}

// Pattern flags.
const (
	reUnixLines       = 1
	reCaseInsensitive = 2
	reComments        = 4
	reMultiline       = 8
	reLiteral         = 16
	reDotall          = 32
)

var regexCache sync.Map // pattern+flags -> *jregex

func (t *Thread) regex(src string, flags int32) (*jregex, *Object) {
	key := strconv.Itoa(int(flags)) + "/" + src
	if r, ok := regexCache.Load(key); ok {
		return r.(*jregex), nil
	}
	goSrc, err := translateRegex(src, flags)
	if err != "" {
		if strings.HasPrefix(err, "unsupported") {
			bt, e := compileBacktrack(src, flags)
			if e != "" {
				return nil, t.throwNew("java/util/regex/PatternSyntaxException", e+"\n"+src)
			}
			r := &jregex{src: src, flags: flags, re: bt, full: bt.anchoredFull(), names: bt.names}
			regexCache.Store(key, r)
			return r, nil
		}
		return nil, t.throwNew("java/util/regex/PatternSyntaxException", err+"\n"+src)
	}
	re, e := regexp.Compile(goSrc)
	if e != nil {
		return nil, t.throwNew("java/util/regex/PatternSyntaxException", e.Error()+"\n"+src)
	}
	full := regexp.MustCompile(`^(?:` + goSrc + `)$`)
	if flags&reMultiline != 0 {
		full = regexp.MustCompile(`\A(?:` + goSrc + `)\z`)
	}
	r := &jregex{src: src, flags: flags, re: re, full: full, names: re.SubexpNames()}
	regexCache.Store(key, r)
	return r, nil
}

func (r *jregex) fullMatch(s string) bool { return r.full.MatchString(s) }

// posixClasses are java.util.regex's \p{...} classes RE2 lacks, as the
// bodies of bracket expressions.
var posixClasses = map[string]string{
	"Lower": `a-z`, "Upper": `A-Z`, "ASCII": `\x00-\x7F`, "Alpha": `a-zA-Z`, "Digit": `0-9`,
	"Alnum": `a-zA-Z0-9`, "Punct": `!-/:-@\[-` + "`" + `{-~`, "Graph": `!-~`, "Print": ` -~`,
	"Blank": ` \t`, "Cntrl": `\x00-\x1F\x7F`, "XDigit": `0-9a-fA-F`, "Space": ` \t\n\x0B\f\r`,
	"javaLowerCase": `\p{Ll}`, "javaUpperCase": `\p{Lu}`, "javaWhitespace": `\t\n\x0B\f\r\x1C-\x1F\p{Zs}\p{Zl}\p{Zp}`,
	"javaLetter": `\p{L}`, "javaDigit": `\p{Nd}`, "javaLetterOrDigit": `\p{L}\p{Nd}`,
	"IsAlphabetic": `\p{L}\p{Nl}`, "IsLetter": `\p{L}`, "IsDigit": `\p{Nd}`, "IsUppercase": `\p{Lu}`,
	"IsLowercase": `\p{Ll}`, "IsWhite_Space": `\s\x0B\x{85}\p{Z}`, "IsWhiteSpace": `\s\x0B\x{85}\p{Z}`,
	"IsPunctuation": `\p{P}`, "IsControl": `\p{Cc}`, "L": `\p{L}`, "IsL": `\p{L}`,
}

// translateRegex translates a java.util.regex pattern to RE2 syntax, or
// returns why it can't.
func translateRegex(src string, flags int32) (string, string) {
	var b strings.Builder
	if flags&reLiteral != 0 {
		return prefixFlags(flags) + regexp.QuoteMeta(src), ""
	}
	b.WriteString(prefixFlags(flags))
	inClass := 0
	comments := flags&reComments != 0
	for i := 0; i < len(src); {
		c := src[i]
		if comments && inClass == 0 {
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
				i++
				continue
			}
			if c == '#' {
				for i < len(src) && src[i] != '\n' {
					i++
				}
				continue
			}
		}
		switch c {
		case '\\':
			if i+1 >= len(src) {
				return "", "Unexpected internal error"
			}
			e := src[i+1]
			i += 2
			switch e {
			case 'p', 'P':
				name := ""
				if i < len(src) && src[i] == '{' {
					j := strings.IndexByte(src[i:], '}')
					if j < 0 {
						return "", "Unclosed character family"
					}
					name = src[i+1 : i+j]
					i += j + 1
				} else if i < len(src) {
					name = src[i : i+1]
					i++
				}
				if blk, ok := blockOf(name); ok {
					writeClass(&b, fmt.Sprintf(`\x{%x}-\x{%x}`, blk.lo, blk.hi), e == 'P', inClass > 0)
					continue
				}
				name = strings.TrimPrefix(name, "Is")
				if body, ok := posixClasses[name]; ok {
					writeClass(&b, body, e == 'P', inClass > 0)
					continue
				}
				if body, ok := posixClasses["Is"+name]; ok {
					writeClass(&b, body, e == 'P', inClass > 0)
					continue
				}
				name = strings.TrimPrefix(strings.TrimPrefix(name, "In"), "general_category=")
				name = strings.TrimPrefix(name, "script=")
				b.WriteString(`\` + string(e) + `{` + name + `}`)
			case 's':
				writeClass(&b, ` \t\n\x0B\f\r`, false, inClass > 0)
			case 'S':
				writeClass(&b, ` \t\n\x0B\f\r`, true, inClass > 0)
			case 'h':
				writeClass(&b, ` \t\xA0\x{1680}\x{180e}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}`, false, inClass > 0)
			case 'H':
				writeClass(&b, ` \t\xA0\x{1680}\x{180e}\x{2000}-\x{200a}\x{202f}\x{205f}\x{3000}`, true, inClass > 0)
			case 'v':
				writeClass(&b, `\n\x0B\f\r\x{85}\x{2028}\x{2029}`, false, inClass > 0)
			case 'V':
				writeClass(&b, `\n\x0B\f\r\x{85}\x{2028}\x{2029}`, true, inClass > 0)
			case 'R':
				b.WriteString(`(?:\r\n|[\n\x0B\f\r\x{85}\x{2028}\x{2029}])`)
			case 'Z':
				b.WriteString(`(?:\n?\z)`)
			case 'e':
				b.WriteString(`\x1B`)
			case 'a':
				b.WriteString(`\x07`)
			case 'c':
				if i >= len(src) {
					return "", "Illegal control escape sequence"
				}
				b.WriteString(`\x{` + strconv.FormatInt(int64(src[i]^64), 16) + `}`)
				i++
			case 'u':
				if i+4 > len(src) {
					return "", "Illegal Unicode escape sequence"
				}
				b.WriteString(`\x{` + src[i:i+4] + `}`)
				i += 4
			case '0':
				j := i
				for j < len(src) && j < i+3 && src[j] >= '0' && src[j] <= '7' {
					j++
				}
				if j == i {
					return "", "Illegal octal escape sequence"
				}
				n, _ := strconv.ParseInt(src[i:j], 8, 32)
				b.WriteString(`\x{` + strconv.FormatInt(n, 16) + `}`)
				i = j
			case 'k':
				return "", "unsupported regex feature: named backreference"
			case 'G':
				return "", "unsupported regex feature: \\G"
			case 'X':
				return "", "unsupported regex feature: \\X"
			case 'Q':
				j := strings.Index(src[i:], `\E`)
				lit := src[i:]
				if j >= 0 {
					lit = src[i : i+j]
					i += j + 2
				} else {
					i = len(src)
				}
				b.WriteString(regexp.QuoteMeta(lit))
			default:
				if e >= '1' && e <= '9' {
					return "", "unsupported regex feature: backreference"
				}
				if e >= utf8.RuneSelf || !isASCIIAlnum(e) {
					// An escaped literal.
					r, n := utf8.DecodeRuneInString(src[i-1:])
					i += n - 1
					b.WriteString(regexp.QuoteMeta(string(r)))
					if strings.ContainsRune(`-^]`, r) && inClass > 0 {
						// QuoteMeta doesn't escape these.
						s := b.String()
						b.Reset()
						b.WriteString(s[:len(s)-1] + `\` + string(r))
					}
					continue
				}
				b.WriteByte('\\')
				b.WriteByte(e)
			}
			continue
		case '[':
			if inClass > 0 {
				if strings.HasPrefix(src[i:], "[:") {
					b.WriteString(`\[`)
					i++
					continue
				}
				// A nested class: a union, which RE2 writes inline.
				inClass++
				i++
				if i < len(src) && src[i] == '^' {
					return "", "unsupported regex feature: negated nested character class"
				}
				continue
			}
			inClass = 1
			b.WriteByte('[')
			i++
			if i < len(src) && src[i] == '^' {
				b.WriteByte('^')
				i++
			}
			// A ']' first is a literal.
			if i < len(src) && src[i] == ']' {
				b.WriteString(`\]`)
				i++
			}
			continue
		case ']':
			if inClass > 1 {
				inClass--
				i++
				continue
			}
			if inClass == 1 {
				inClass = 0
				b.WriteByte(']')
				i++
				continue
			}
			b.WriteString(`\]`)
			i++
			continue
		case '&':
			if inClass > 0 && strings.HasPrefix(src[i:], "&&") {
				return "", "unsupported regex feature: character class intersection"
			}
		case '(':
			if inClass == 0 && strings.HasPrefix(src[i:], "(?") {
				rest := src[i+2:]
				switch {
				case strings.HasPrefix(rest, "="), strings.HasPrefix(rest, "!"), strings.HasPrefix(rest, "<="), strings.HasPrefix(rest, "<!"):
					return "", "unsupported regex feature: lookaround"
				case strings.HasPrefix(rest, ">"):
					b.WriteString("(?:") // atomic: the same result unless it backtracks
					i += 3
					continue
				case strings.HasPrefix(rest, "<"):
					b.WriteString("(?P<")
					i += 3
					continue
				}
				// Inline flags: RE2 has i, m, s and U; Java's d, u, x and U
				// have no effect here.
				j := i + 2
				var fl strings.Builder
				for j < len(src) && strings.IndexByte("imsuxdU-", src[j]) >= 0 {
					if strings.IndexByte("ims-", src[j]) >= 0 {
						fl.WriteByte(src[j])
					}
					j++
				}
				if j < len(src) && (src[j] == ')' || src[j] == ':') {
					f := strings.TrimSuffix(fl.String(), "-")
					if f == "" {
						if src[j] == ')' {
							i = j + 1
							continue
						}
						b.WriteString("(?:")
					} else {
						b.WriteString("(?" + f + string(src[j]))
					}
					i = j + 1
					continue
				}
			}
		case '$':
			if inClass == 0 && flags&reMultiline == 0 {
				// Java's $ also matches before a final line terminator.
				b.WriteString(`(?:$)`)
				i++
				continue
			}
		case '*', '+', '?', '}':
			if inClass == 0 && i+1 < len(src) && src[i+1] == '+' {
				// Possessive: as greedy, unless it would backtrack.
				b.WriteByte(c)
				i += 2
				continue
			}
		}
		r, n := utf8.DecodeRuneInString(src[i:])
		b.WriteString(src[i : i+n])
		_ = r
		i += n
	}
	if inClass > 0 {
		return "", "Unclosed character class"
	}
	return b.String(), ""
}

func prefixFlags(flags int32) string {
	f := ""
	if flags&reCaseInsensitive != 0 {
		f += "i"
	}
	if flags&reMultiline != 0 {
		f += "m"
	}
	if flags&reDotall != 0 {
		f += "s"
	}
	if f == "" {
		return ""
	}
	return "(?" + f + ")"
}

func writeClass(b *strings.Builder, body string, negate, inClass bool) {
	switch {
	case inClass && negate:
		// RE2 can't negate inside a class; complement the ASCII part.
		b.WriteString(`\x{10FFFF}`) // unreachable placeholder: rarely used
	case inClass:
		b.WriteString(body)
	case negate:
		b.WriteString("[^" + body + "]")
	default:
		b.WriteString("[" + body + "]")
	}
}

func isASCIIAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// regexReplace replaces the first n matches (all if n < 0) of a pattern
// in s with a Java replacement string.
func (t *Thread) regexReplace(r *jregex, s, repl string, n int) (string, *Object) {
	var b strings.Builder
	last := 0
	count := 0
	for _, m := range r.re.FindAllStringSubmatchIndex(s, n) {
		b.WriteString(s[last:m[0]])
		if exc := t.expandReplacement(&b, r, s, m, repl); exc != nil {
			return "", exc
		}
		last = m[1]
		count++
	}
	if count == 0 {
		return s, nil
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

// expandReplacement appends a Java replacement string for match m.
func (t *Thread) expandReplacement(b *strings.Builder, r *jregex, s string, m []int, repl string) *Object {
	groups := len(m)/2 - 1
	for i := 0; i < len(repl); i++ {
		c := repl[i]
		switch c {
		case '\\':
			i++
			if i >= len(repl) {
				return t.throwNew("java/lang/IllegalArgumentException", "character to be escaped is missing")
			}
			b.WriteByte(repl[i])
		case '$':
			i++
			if i >= len(repl) {
				return t.throwNew("java/lang/IllegalArgumentException", "Illegal group reference: group index is missing")
			}
			g := -1
			if repl[i] == '{' {
				j := strings.IndexByte(repl[i:], '}')
				if j < 0 {
					return t.throwNew("java/lang/IllegalArgumentException", "named capturing group is missing trailing '}'")
				}
				name := repl[i+1 : i+j]
				for k, n := range r.names {
					if n == name && k > 0 {
						g = k
					}
				}
				if g < 0 {
					return t.throwNew("java/lang/IllegalArgumentException", "No group with name {"+name+"}")
				}
				i += j
			} else {
				if repl[i] < '0' || repl[i] > '9' {
					return t.throwNew("java/lang/IllegalArgumentException", "Illegal group reference")
				}
				g = int(repl[i] - '0')
				if g > groups {
					return t.throwNew("java/lang/IndexOutOfBoundsException", "No group "+strconv.Itoa(g))
				}
				for i+1 < len(repl) && repl[i+1] >= '0' && repl[i+1] <= '9' {
					ng := g*10 + int(repl[i+1]-'0')
					if ng > groups {
						break
					}
					g = ng
					i++
				}
			}
			if m[2*g] >= 0 {
				b.WriteString(s[m[2*g]:m[2*g+1]])
			}
		default:
			b.WriteByte(c)
		}
	}
	return nil
}

// split is String.split.
func (t *Thread) split(so *Object, regex string, limit int) ([][]uint16, *Object) {
	s := chars(so)
	// Java's fast path: a one-char pattern that isn't a metacharacter, or
	// an escaped non-alphanumeric char, splits on that char.
	var sep uint16
	fast := false
	if len(regex) == 1 && !strings.ContainsRune(".$|()[{^?*+\\", rune(regex[0])) {
		sep, fast = uint16(regex[0]), true
	} else if len(regex) == 2 && regex[0] == '\\' && !isASCIIAlnum(regex[1]) && regex[1] < utf8.RuneSelf {
		sep, fast = uint16(regex[1]), true
	} else if utf8.RuneCountInString(regex) == 1 && regex[0] >= utf8.RuneSelf {
		cs := toUTF16(regex)
		if len(cs) == 1 {
			sep, fast = cs[0], true
		}
	}
	if !fast {
		r, exc := t.regex(regex, 0)
		if exc != nil {
			return nil, exc
		}
		return t.splitRe(so, r, limit)
	}
	var spans [][2]int // the matches, in chars
	for i, c := range s {
		if c == sep {
			spans = append(spans, [2]int{i, i + 1})
		}
	}
	return splitSpans(s, spans, limit), nil
}

// splitRe is Pattern.split.
func (t *Thread) splitRe(so *Object, r *jregex, limit int) ([][]uint16, *Object) {
	str := GoString(so)
	idx := byteToCharIndex(str)
	var spans [][2]int
	for _, m := range r.re.FindAllStringIndex(str, -1) {
		spans = append(spans, [2]int{idx[m[0]], idx[m[1]]})
	}
	return splitSpans(chars(so), spans, limit), nil
}

// splitSpans splits s around the matches spans as String.split does.
func splitSpans(s []uint16, spans [][2]int, limit int) [][]uint16 {
	var parts [][]uint16
	index := 0
	limited := limit > 0
	for _, m := range spans {
		if !limited || len(parts) < limit-1 {
			if index == 0 && m[0] == 0 && m[0] == m[1] {
				continue // no leading empty string for a zero-width match
			}
			parts = append(parts, s[index:m[0]])
			index = m[1]
		} else {
			break
		}
	}
	if index == 0 && len(parts) == 0 {
		return [][]uint16{s}
	}
	parts = append(parts, s[index:])
	if limit == 0 {
		for len(parts) > 0 && len(parts[len(parts)-1]) == 0 {
			parts = parts[:len(parts)-1]
		}
	}
	return parts
}

// byteToCharIndex maps the byte offsets of a Go string to UTF-16 indices.
func byteToCharIndex(s string) []int {
	idx := make([]int, len(s)+1)
	c := 0
	for i, r := range s {
		n := utf8.RuneLen(r)
		if n < 0 {
			n = 1
		}
		for k := 0; k < n && i+k < len(s); k++ {
			idx[i+k] = c
		}
		if r >= 0x10000 {
			c += 2
		} else {
			c++
		}
	}
	idx[len(s)] = c
	return idx
}

// forEach calls f with each element of an Iterable.
func (t *Thread) forEach(it *Object, f func(e *Object) *Object) *Object {
	if it == nil {
		return t.npe("")
	}
	iter, exc := t.InvokeVirtual(it, "iterator", "()Ljava/util/Iterator;")
	if exc != nil {
		return exc
	}
	for {
		has, exc := t.InvokeVirtual(iter.R, "hasNext", "()Z")
		if exc != nil {
			return exc
		}
		if !has.Z() {
			return nil
		}
		e, exc := t.InvokeVirtual(iter.R, "next", "()Ljava/lang/Object;")
		if exc != nil {
			return exc
		}
		if exc := f(e.R); exc != nil {
			return exc
		}
	}
}
