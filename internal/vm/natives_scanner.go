package vm

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// scanner is the payload of a java.util.Scanner. It reads its source a
// chunk at a time, as the JDK's does, so that a Scanner over System.in
// answers a line as soon as it's typed. buf holds the text read and not
// yet discarded, as UTF-8; pos is the byte offset of the position.
type scanner struct {
	src       *Object // a Readable
	reader    bool    // src is a java.io.Reader
	chunk     *Object // the char[] or CharBuffer reads go through
	buf       string
	pos       int
	eof       bool   // the source has no more input
	high      uint16 // a high surrogate that ended the last chunk
	closed    bool
	ioExc     *Object
	delim     *jregex
	delimObj  *Object // the delimiter's Pattern, made when asked for
	radix     int
	locale    *Object
	matchRe   *jregex // the last successful match, for match()
	matchLoc  []int
	matchBuf  string
	skipped   bool
	needInput bool
}

const scanChunk = 1024

// read reads the next chunk of the source into the buffer, and returns
// false at its end.
func (t *Thread) scanRead(s *scanner) (bool, *Object) {
	if s.eof || s.src == nil {
		s.eof = true
		return false, nil
	}
	// Drop what's been consumed, but not past the last match, which
	// match() can still report.
	if s.pos > 4*scanChunk && s.matchLoc == nil {
		s.buf, s.pos = s.buf[s.pos:], 0
	}
	var n int
	var cs []uint16
	if s.reader {
		if s.chunk == nil {
			s.chunk = t.vm.newPrimArray('C', scanChunk)
		}
		v, exc := t.vcall(s.src, "read", "([CII)I", Ref(s.chunk), Int(0), Int(scanChunk))
		if exc != nil {
			return t.scanIOExc(s, exc)
		}
		n = int(v.I())
		if n > 0 {
			cs = s.chunk.native.([]uint16)[:n]
		}
	} else {
		if s.chunk == nil {
			v, exc := t.InvokeStatic("java/nio/CharBuffer", "allocate", "(I)Ljava/nio/CharBuffer;", Int(scanChunk))
			if exc != nil {
				return false, exc
			}
			s.chunk = v.R
		}
		if _, exc := t.vcall(s.chunk, "clear", "()Ljava/nio/CharBuffer;"); exc != nil {
			return false, exc
		}
		v, exc := t.vcall(s.src, "read", "(Ljava/nio/CharBuffer;)I", Ref(s.chunk))
		if exc != nil {
			return t.scanIOExc(s, exc)
		}
		n = int(v.I())
		if n > 0 {
			arr, exc := t.vcall(s.chunk, "array", "()[C")
			if exc != nil {
				return false, exc
			}
			cs = arr.R.native.([]uint16)[:n]
		}
	}
	if n < 0 {
		s.eof = true
		if s.high != 0 {
			s.buf += string(utf8.RuneError)
			s.high = 0
		}
		return false, nil
	}
	if s.high != 0 {
		cs = append([]uint16{s.high}, cs...)
		s.high = 0
	}
	if k := len(cs); k > 0 && utf16.IsSurrogate(rune(cs[k-1])) && cs[k-1] < 0xDC00 {
		s.high = cs[k-1]
		cs = cs[:k-1]
	}
	s.buf += string(utf16.Decode(cs))
	return true, nil
}

// scanIOExc keeps an IOException the source threw, which ends the input,
// as the JDK's Scanner does; other exceptions propagate.
func (t *Thread) scanIOExc(s *scanner, exc *Object) (bool, *Object) {
	if exc.class.isSubclassOfName("java/io/IOException") {
		s.ioExc = exc
		s.eof = true
		return false, nil
	}
	return false, exc
}

// lookingAt matches r at byte offset at of the buffer: the match's
// offsets, absolute, or nil.
func lookingAt(r *jregex, buf string, at int) []int {
	loc := r.re.FindStringSubmatchIndex(buf[at:])
	if loc == nil || loc[0] != 0 {
		return nil
	}
	return shift(loc, at)
}

// findFrom finds r at or after byte offset at, within buf[:end].
func findFrom(r *jregex, buf string, at, end int) []int {
	loc := r.re.FindStringSubmatchIndex(buf[at:end])
	if loc == nil {
		return nil
	}
	return shift(loc, at)
}

func shift(loc []int, by int) []int {
	for i := range loc {
		if loc[i] >= 0 {
			loc[i] += by
		}
	}
	return loc
}

// token returns the next complete token's offsets, reading input as
// needed, and moves the position past the delimiters before it. ok is
// false at the end of the input.
func (t *Thread) scanToken(s *scanner) (start, end int, ok bool, exc *Object) {
	for {
		// Skip the delimiters at the position.
		if loc := lookingAt(s.delim, s.buf, s.pos); loc != nil {
			if loc[1] == len(s.buf) && !s.eof {
				if _, exc := t.scanRead(s); exc != nil {
					return 0, 0, false, exc
				}
				continue
			}
			s.pos = loc[1]
		}
		if s.pos == len(s.buf) {
			if s.eof {
				return 0, 0, false, nil
			}
			if _, exc := t.scanRead(s); exc != nil {
				return 0, 0, false, exc
			}
			continue
		}
		// The token ends at the next delimiter: one that isn't empty at
		// the position, nor possibly longer with more input.
		loc := findFrom(s.delim, s.buf, s.pos, len(s.buf))
		if loc != nil && loc[1] == s.pos {
			_, n := utf8.DecodeRuneInString(s.buf[s.pos:])
			loc = findFrom(s.delim, s.buf, s.pos+n, len(s.buf))
		}
		if loc != nil && (loc[1] < len(s.buf) || s.eof) {
			return s.pos, loc[0], true, nil
		}
		if s.eof {
			return s.pos, len(s.buf), true, nil
		}
		if _, exc := t.scanRead(s); exc != nil {
			return 0, 0, false, exc
		}
	}
}

// scanNext returns the next token if it matches r entirely (any token if
// r is nil). With consume, it moves past the token if it matches, and
// past the delimiters before it either way.
func (t *Thread) scanNext(s *scanner, r *jregex, consume bool) (string, bool, bool, *Object) {
	save := s.pos
	start, end, ok, exc := t.scanToken(s)
	if exc != nil || !ok {
		if !consume {
			s.pos = save
		}
		return "", false, false, exc
	}
	tok := s.buf[start:end]
	if r != nil && !r.fullMatch(tok) {
		if !consume {
			s.pos = save
		}
		return tok, true, false, nil
	}
	if consume {
		s.pos = end
		s.matchRe, s.matchLoc, s.matchBuf = r, []int{start, end}, s.buf
		if r != nil {
			if loc := r.full.FindStringSubmatchIndex(tok); loc != nil {
				s.matchLoc = shift(loc, start)
			}
		}
	} else {
		s.pos = save
	}
	return tok, true, true, nil
}

// lineSep finds the first line separator at or after the position: its
// offsets, or nil if more input is needed or there's none.
var lineSeps = "\r\n\u2028\u2029\u0085"

func (t *Thread) scanLine(s *scanner, consume bool) (string, bool, *Object) {
	for {
		rest := s.buf[s.pos:]
		if i := strings.IndexAny(rest, lineSeps); i >= 0 {
			c, n := utf8.DecodeRuneInString(rest[i:])
			if c == '\r' && i+1 == len(rest) && !s.eof {
				if _, exc := t.scanRead(s); exc != nil {
					return "", false, exc
				}
				continue
			}
			if c == '\r' && strings.HasPrefix(rest[i:], "\r\n") {
				n = 2
			}
			line := rest[:i]
			if consume {
				s.matchRe, s.matchLoc, s.matchBuf = nil, []int{s.pos, s.pos + i + n}, s.buf
				s.pos += i + n
			}
			return line, true, nil
		}
		if s.eof {
			if rest == "" {
				return "", false, nil
			}
			if consume {
				s.matchRe, s.matchLoc, s.matchBuf = nil, []int{s.pos, len(s.buf)}, s.buf
				s.pos = len(s.buf)
			}
			return rest, true, nil
		}
		if _, exc := t.scanRead(s); exc != nil {
			return "", false, exc
		}
	}
}

// scanFind finds r from the position within horizon chars (0: no
// limit), or within the current line; it moves past the match.
func (t *Thread) scanFind(s *scanner, r *jregex, horizon int, inLine bool) (string, bool, *Object) {
	for {
		end := len(s.buf)
		complete := s.eof
		if inLine {
			if i := strings.IndexAny(s.buf[s.pos:], lineSeps); i >= 0 {
				end, complete = s.pos+i, true
			}
		} else if horizon > 0 {
			if n := utf8.RuneCountInString(s.buf[s.pos:]); n >= horizon {
				end, complete = s.pos+len(string([]rune(s.buf[s.pos:])[:horizon])), true
			}
		}
		loc := findFrom(r, s.buf, s.pos, end)
		if loc != nil && (complete || loc[1] < end) {
			s.matchRe, s.matchLoc, s.matchBuf = r, loc, s.buf
			s.pos = loc[1]
			return s.buf[loc[0]:loc[1]], true, nil
		}
		if complete {
			return "", false, nil
		}
		more, exc := t.scanRead(s)
		if exc != nil {
			return "", false, exc
		}
		if !more && !inLine && horizon == 0 {
			// Search once more over everything.
			if loc := findFrom(r, s.buf, s.pos, len(s.buf)); loc != nil {
				s.matchRe, s.matchLoc, s.matchBuf = r, loc, s.buf
				s.pos = loc[1]
				return s.buf[loc[0]:loc[1]], true, nil
			}
			return "", false, nil
		}
	}
}

// Number syntax, in the US locale's symbols: the JDK's patterns.
func scanDigits(radix int) string {
	if radix <= 10 {
		return "[0-" + strconv.Itoa(radix-1) + "]"
	}
	return "(?i:[0-9a-" + string(rune('a'+radix-11)) + "])"
}

func scanIntPattern(radix int) string {
	d := scanDigits(radix)
	nz := d
	if radix <= 10 {
		nz = "[1-" + strconv.Itoa(radix-1) + "]"
	}
	grouped := nz + d + "?" + d + "?(?:," + d + d + d + ")+"
	return `[-+]?(?:` + d + `+|` + grouped + `)`
}

const scanFloatPattern = `[-+]?(?:(?:[0-9]+|[1-9][0-9]?[0-9]?(?:,[0-9][0-9][0-9])+)(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][-+]?[0-9]+)?` +
	`|[-+]?0[xX][0-9a-fA-F]*\.[0-9a-fA-F]+(?:[pP][-+]?[0-9]+)?` +
	`|[-+]?(?:NaN|Infinity|\x{221E})`

const scanDecimalPattern = `[-+]?(?:(?:[0-9]+|[1-9][0-9]?[0-9]?(?:,[0-9][0-9][0-9])+)(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][-+]?[0-9]+)?`

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		sc   = "java/util/Scanner"
		scD  = "Ljava/util/Scanner;"
		str  = "Ljava/lang/String;"
		pat  = "Ljava/util/regex/Pattern;"
		cs   = "Ljava/nio/charset/Charset;"
		file = "Ljava/io/File;"
		path = "Ljava/nio/file/Path;"
		is   = "Ljava/io/InputStream;"
		ch   = "Ljava/nio/channels/ReadableByteChannel;"
	)
	open := func(t *Thread, a []Value) (*scanner, *Object) {
		s, _ := a[0].R.native.(*scanner)
		if s == nil || s.closed {
			return nil, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
		}
		return s, nil
	}
	whitespace := func(t *Thread) *jregex {
		r, _ := t.regex(`\p{javaWhitespace}+`, 0)
		return r
	}
	initOn := func(t *Thread, o, src *Object) *Object {
		if src == nil {
			return t.npe("source")
		}
		o.native = &scanner{
			src:    src,
			reader: src.class.isSubclassOfName("java/io/Reader"),
			delim:  whitespace(t),
			radix:  10,
			locale: t.defaultLocaleObj(),
		}
		return nil
	}
	// overStream makes a Reader over an InputStream in a charset, given
	// as a Charset, a name or nil (UTF-8).
	overStream := func(t *Thread, in *Object, charset Value, named bool) (*Object, *Object) {
		if in == nil {
			return nil, t.npe("")
		}
		switch {
		case charset.R == nil && named:
			return nil, t.npe("charsetName")
		case charset.R == nil:
			return t.construct("java/io/InputStreamReader", "("+is+")V", Ref(in))
		case named:
			v, exc := t.InvokeStatic("java/nio/charset/Charset", "forName", "("+str+")"+cs, charset)
			if exc != nil {
				if exc.class.isSubclassOfName("java/nio/charset/IllegalCharsetNameException") || exc.class.isSubclassOfName("java/nio/charset/UnsupportedCharsetException") {
					return nil, t.throwNew("java/lang/IllegalArgumentException", GoString(charset.R))
				}
				return nil, exc
			}
			charset = v
		}
		return t.construct("java/io/InputStreamReader", "("+is+cs+")V", Ref(in), charset)
	}
	fromStream := func(named bool, open func(t *Thread, src *Object) (*Object, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			var charset Value
			if len(a) > 2 {
				charset = a[2]
				if charset.R == nil {
					if named {
						return void, t.npe("charsetName")
					}
					return void, t.npe("charset")
				}
			}
			in, exc := open(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			r, exc := overStream(t, in, charset, named)
			if exc != nil {
				return void, exc
			}
			return void, initOn(t, a[0].R, r)
		})
	}
	stream := func(t *Thread, in *Object) (*Object, *Object) { return in, nil }
	fileIn := func(t *Thread, f *Object) (*Object, *Object) {
		return t.construct("java/io/FileInputStream", "("+file+")V", Ref(f))
	}
	pathIn := func(t *Thread, p *Object) (*Object, *Object) {
		opts := t.vm.NewArray(t.vm.mustLoad("[Ljava/nio/file/OpenOption;"), 0)
		v, exc := t.InvokeStatic("java/nio/file/Files", "newInputStream", "("+path+"[Ljava/nio/file/OpenOption;)"+is, Ref(p), Ref(opts))
		return v.R, exc
	}
	chanIn := func(t *Thread, c *Object) (*Object, *Object) {
		v, exc := t.InvokeStatic("java/nio/channels/Channels", "newInputStream", "("+ch+")"+is, Ref(c))
		return v.R, exc
	}
	sv := func(a []Value) *scanner { return a[0].R.native.(*scanner) }
	patternArg := func(t *Thread, p Value) (*jregex, *Object) {
		if p.R == nil {
			return nil, t.npe("")
		}
		return p.R.native.(*jregex), nil
	}
	stringArg := func(t *Thread, p Value) (*jregex, *Object) {
		if p.R == nil {
			return nil, t.npe("")
		}
		return t.regex(GoString(p.R), 0)
	}
	// noToken throws what next does without a token: NoSuchElementException
	// at the end of the input, else InputMismatchException.
	noToken := func(t *Thread, s *scanner, got bool, msg string) *Object {
		if !got {
			return t.throwNew("java/util/NoSuchElementException", "")
		}
		if msg == "" {
			return t.throwNew("java/util/InputMismatchException", "")
		}
		return t.throwNew("java/util/InputMismatchException", msg)
	}
	hasNextRe := func(t *Thread, a []Value, r *jregex) (Value, *Object) {
		s, exc := open(t, a)
		if exc != nil {
			return void, exc
		}
		_, _, ok, exc := t.scanNext(s, r, false)
		return Bool(ok), exc
	}
	nextRe := func(t *Thread, a []Value, r *jregex) (Value, *Object) {
		s, exc := open(t, a)
		if exc != nil {
			return void, exc
		}
		tok, got, ok, exc := t.scanNext(s, r, true)
		if exc != nil {
			return void, exc
		}
		if !ok {
			return void, noToken(t, s, got, "")
		}
		return t.str(tok), nil
	}
	compiled := func(src string) func(t *Thread) *jregex {
		return func(t *Thread) *jregex {
			r, exc := t.regex(src, 0)
			if exc != nil {
				panic("scanner pattern: " + src)
			}
			return r
		}
	}
	floatRe := compiled(scanFloatPattern)
	decimalRe := compiled(scanDecimalPattern)
	boolRe := func(t *Thread) *jregex { r, _ := t.regex("true|false", reCaseInsensitive); return r }
	intRe := func(t *Thread, radix int) *jregex { r, _ := t.regex(scanIntPattern(radix), 0); return r }
	radixArg := func(t *Thread, a []Value, i int) (int, *Object) {
		if len(a) <= i {
			return sv(a).radix, nil
		}
		r := int(a[i].I())
		if r < 2 || r > 36 {
			return 0, t.throwNew("java/lang/IllegalArgumentException", "radix:"+strconv.Itoa(r))
		}
		return r, nil
	}
	// integer parses an integer token of bits bits in radix: the value,
	// or the NumberFormatException's message.
	integer := func(tok string, radix, bits int) (int64, string) {
		digits := strings.ReplaceAll(tok, ",", "")
		v, err := strconv.ParseInt(strings.TrimPrefix(digits, "+"), radix, bits)
		if err != nil {
			if radix == 10 {
				return 0, `For input string: "` + digits + `"`
			}
			return 0, `For input string: "` + digits + `" under radix ` + strconv.Itoa(radix)
		}
		return v, ""
	}
	// integral registers hasNextX/nextX for an integer type.
	integral := func(name string, bits int, desc byte, box func(int64) Value) []any {
		has := nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			radix, exc := radixArg(t, a, 1)
			if exc != nil {
				return void, exc
			}
			tok, _, ok, exc := t.scanNext(s, intRe(t, radix), false)
			if exc != nil || !ok {
				return Bool(false), exc
			}
			_, msg := integer(tok, radix, bits)
			return Bool(msg == ""), nil
		})
		next := nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			radix, exc := radixArg(t, a, 1)
			if exc != nil {
				return void, exc
			}
			// Match without consuming, so that a token out of range stays.
			tok, got, ok, exc := t.scanNext(s, intRe(t, radix), false)
			if exc != nil {
				return void, exc
			}
			if !ok {
				if got {
					t.scanToken(s) // the delimiters before it go
				}
				return void, noToken(t, s, got, "")
			}
			v, msg := integer(tok, radix, bits)
			if msg != "" {
				t.scanToken(s)
				return void, noToken(t, s, true, msg)
			}
			t.scanNext(s, intRe(t, radix), true)
			return box(v), nil
		})
		return []any{
			"hasNext" + name + "()Z", has, "hasNext" + name + "(I)Z", has,
			"next" + name + "()" + string(desc), next, "next" + name + "(I)" + string(desc), next,
		}
	}
	floatValue := func(tok string, bits int) float64 {
		tok = strings.ReplaceAll(tok, ",", "")
		tok = strings.ReplaceAll(tok, "\u221E", "Infinity")
		neg := strings.HasPrefix(tok, "-")
		body := strings.TrimLeft(tok, "+-")
		switch body {
		case "NaN":
			v, _ := strconv.ParseFloat("NaN", bits)
			return v
		case "Infinity":
			v, _ := strconv.ParseFloat(tok[:len(tok)-len(body)]+"Inf", bits)
			return v
		}
		if strings.HasPrefix(body, "0x") || strings.HasPrefix(body, "0X") {
			if !strings.ContainsAny(body, "pP") {
				body += "p0"
			}
			if neg {
				body = "-" + body
			}
			v, _ := strconv.ParseFloat(body, bits)
			return v
		}
		v, err := strconv.ParseFloat(tok, bits)
		if err != nil {
			// Out of range: the infinity or zero ParseFloat returns.
			return v
		}
		return v
	}
	floating := func(name string, bits int, desc byte, box func(float64) Value) []any {
		return []any{
			"hasNext" + name + "()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return hasNextRe(t, a, floatRe(t)) }),
			"next" + name + "()" + string(desc), nat(func(t *Thread, a []Value) (Value, *Object) {
				s, exc := open(t, a)
				if exc != nil {
					return void, exc
				}
				tok, got, ok, exc := t.scanNext(s, floatRe(t), true)
				if exc != nil {
					return void, exc
				}
				if !ok {
					return void, noToken(t, s, got, "")
				}
				return box(floatValue(tok, bits)), nil
			}),
		}
	}
	var methods []any
	methods = append(methods, integral("Byte", 8, 'B', func(v int64) Value { return Int(int32(v)) })...)
	methods = append(methods, integral("Short", 16, 'S', func(v int64) Value { return Int(int32(v)) })...)
	methods = append(methods, integral("Int", 32, 'I', func(v int64) Value { return Int(int32(v)) })...)
	methods = append(methods, integral("Long", 64, 'J', func(v int64) Value { return Long(v) })...)
	methods = append(methods, floating("Float", 32, 'F', func(v float64) Value { return Float(float32(v)) })...)
	methods = append(methods, floating("Double", 64, 'D', func(v float64) Value { return Double(v) })...)
	reg(sc, methods...)
	bigInt := func(t *Thread, a []Value, consume bool) (Value, *Object) {
		s, exc := open(t, a)
		if exc != nil {
			return void, exc
		}
		radix, exc := radixArg(t, a, 1)
		if exc != nil {
			return void, exc
		}
		tok, got, ok, exc := t.scanNext(s, intRe(t, radix), consume)
		if exc != nil {
			return void, exc
		}
		if !consume {
			return Bool(ok), nil
		}
		if !ok {
			return void, noToken(t, s, got, "")
		}
		o, exc := t.construct("java/math/BigInteger", "("+str+"I)V", t.str(strings.TrimPrefix(strings.ReplaceAll(tok, ",", ""), "+")), Int(int32(radix)))
		return Ref(o), exc
	}
	reg(sc,
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			r, exc := t.construct("java/io/StringReader", "("+str+")V", a[1])
			if exc != nil {
				return void, exc
			}
			return void, initOn(t, a[0].R, r)
		}),
		"<init>(Ljava/lang/Readable;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, initOn(t, a[0].R, a[1].R)
		}),
		"<init>("+is+")V", fromStream(false, stream),
		"<init>("+is+str+")V", fromStream(true, stream),
		"<init>("+is+cs+")V", fromStream(false, stream),
		"<init>("+file+")V", fromStream(false, fileIn),
		"<init>("+file+str+")V", fromStream(true, fileIn),
		"<init>("+file+cs+")V", fromStream(false, fileIn),
		"<init>("+path+")V", fromStream(false, pathIn),
		"<init>("+path+str+")V", fromStream(true, pathIn),
		"<init>("+path+cs+")V", fromStream(false, pathIn),
		"<init>("+ch+")V", fromStream(false, chanIn),
		"<init>("+ch+str+")V", fromStream(true, chanIn),
		"<init>("+ch+cs+")V", fromStream(false, chanIn),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, _ := a[0].R.native.(*scanner)
			if s == nil || s.closed {
				return void, nil
			}
			s.closed = true
			if s.src != nil && s.src.class.implements(t.vm.mustLoad("java/io/Closeable")) {
				if _, exc := t.vcall(s.src, "close", "()V"); exc != nil {
					if !exc.class.isSubclassOfName("java/io/IOException") {
						return void, exc
					}
					s.ioExc = exc
				}
			}
			return void, nil
		}),
		"ioException()Ljava/io/IOException;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(sv(a).ioExc), nil }),
		"delimiter()"+pat, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sv(a)
			if s.delimObj == nil {
				s.delimObj = t.vm.newGoOf("java/util/regex/Pattern", s.delim)
			}
			return Ref(s.delimObj), nil
		}),
		"useDelimiter("+pat+")"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			sv(a).delim, sv(a).delimObj = r, a[1].R
			return a[0], nil
		}),
		"useDelimiter("+str+")"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			sv(a).delim, sv(a).delimObj = r, nil
			return a[0], nil
		}),
		"locale()Ljava/util/Locale;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(sv(a).locale), nil }),
		"useLocale(Ljava/util/Locale;)"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			sv(a).locale = a[1].R
			return a[0], nil
		}),
		"radix()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(sv(a).radix)), nil }),
		"useRadix(I)"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := radixArg(t, a, 1)
			if exc != nil {
				return void, exc
			}
			sv(a).radix = r
			return a[0], nil
		}),
		"reset()"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sv(a)
			s.delim, s.delimObj, s.radix, s.locale = whitespace(t), nil, 10, t.defaultLocaleObj()
			return a[0], nil
		}),
		"match()Ljava/util/regex/MatchResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sv(a)
			if s.matchLoc == nil {
				return void, t.throwNew("java/lang/IllegalStateException", "No match result available")
			}
			r := s.matchRe
			if r == nil {
				r, _ = t.regex("(?s).*", 0)
			}
			m := &matcher{r: r, s: s.matchBuf, char: byteToCharIndex(s.matchBuf), m: s.matchLoc}
			m.from, m.to = 0, len(m.s)
			return Ref(t.vm.newGo("java/util/regex/Matcher$Result", m)), nil
		}),
		"hasNext()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return hasNextRe(t, a, nil) }),
		"hasNext("+str+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return hasNextRe(t, a, r)
		}),
		"hasNext("+pat+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return hasNextRe(t, a, r)
		}),
		"next()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return nextRe(t, a, nil) }),
		"next("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return nextRe(t, a, r)
		}),
		"next("+pat+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return nextRe(t, a, r)
		}),
		"hasNextBoolean()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return hasNextRe(t, a, boolRe(t)) }),
		"nextBoolean()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := nextRe(t, a, boolRe(t))
			if exc != nil {
				return void, exc
			}
			return Bool(strings.EqualFold(GoString(v.R), "true")), nil
		}),
		"hasNextBigInteger()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return bigInt(t, a, false) }),
		"hasNextBigInteger(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return bigInt(t, a, false) }),
		"nextBigInteger()Ljava/math/BigInteger;", nat(func(t *Thread, a []Value) (Value, *Object) { return bigInt(t, a, true) }),
		"nextBigInteger(I)Ljava/math/BigInteger;", nat(func(t *Thread, a []Value) (Value, *Object) { return bigInt(t, a, true) }),
		"hasNextBigDecimal()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return hasNextRe(t, a, decimalRe(t)) }),
		"nextBigDecimal()Ljava/math/BigDecimal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := nextRe(t, a, decimalRe(t))
			if exc != nil {
				return void, exc
			}
			o, exc := t.construct("java/math/BigDecimal", "("+str+")V", t.str(strings.TrimPrefix(strings.ReplaceAll(GoString(v.R), ",", ""), "+")))
			return Ref(o), exc
		}),
		"hasNextLine()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			_, ok, exc := t.scanLine(s, false)
			return Bool(ok), exc
		}),
		"nextLine()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			line, ok, exc := t.scanLine(s, true)
			if exc != nil {
				return void, exc
			}
			if !ok {
				return void, t.throwNew("java/util/NoSuchElementException", "No line found")
			}
			return t.str(line), nil
		}),
		"findInLine("+str+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findIn(t, a, r, 0, true)
		}),
		"findInLine("+pat+")"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findIn(t, a, r, 0, true)
		}),
		"findWithinHorizon("+str+"I)"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findIn(t, a, r, int(a[2].I()), false)
		}),
		"findWithinHorizon("+pat+"I)"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findIn(t, a, r, int(a[2].I()), false)
		}),
		"skip("+str+")"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return skipRe(t, a, r)
		}),
		"skip("+pat+")"+scD, nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return skipRe(t, a, r)
		}),
		"remove()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, t.uoe() }),
		"tokens()Ljava/util/stream/Stream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := open(t, a)
			if exc != nil {
				return void, exc
			}
			return t.source('L', func(t *Thread) (pull, *Object) {
				return func(t *Thread) (Value, bool, *Object) {
					if s.closed {
						return void, false, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
					}
					tok, _, ok, exc := t.scanNext(s, nil, true)
					if exc != nil || !ok {
						return void, false, exc
					}
					return t.str(tok), true, nil
				}, nil
			}, nil), nil
		}),
		"findAll("+str+")Ljava/util/stream/Stream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := stringArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findAll(t, a, r)
		}),
		"findAll("+pat+")Ljava/util/stream/Stream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			r, exc := patternArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return findAll(t, a, r)
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := sv(a)
			pos := len(utf16.Encode([]rune(s.buf[:s.pos])))
			return t.str("java.util.Scanner[delimiters=" + s.delim.src + "][position=" + strconv.Itoa(pos) +
				"][match valid=" + strconv.FormatBool(s.matchLoc != nil) + "][need input=false][source closed=" +
				strconv.FormatBool(s.eof) + "][skipped=" + strconv.FormatBool(s.skipped) +
				"][group separator=\\x{2c}][decimal separator=\\x{2e}][positive prefix=][negative prefix=\\Q-\\E]" +
				"[positive suffix=][negative suffix=][NaN string=\\QNaN\\E][infinity string=\\Q\u221E\\E]"), nil
		}),
	)
}

// findIn is Scanner's findInLine and findWithinHorizon.
func findIn(t *Thread, a []Value, r *jregex, horizon int, inLine bool) (Value, *Object) {
	s, _ := a[0].R.native.(*scanner)
	if s == nil || s.closed {
		return void, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
	}
	if horizon < 0 {
		return void, t.throwNew("java/lang/IllegalArgumentException", "horizon < 0")
	}
	m, found, exc := t.scanFind(s, r, horizon, inLine)
	if exc != nil || !found {
		return void, exc
	}
	return t.str(m), nil
}

// skipRe is Scanner.skip: the pattern must match at the position.
func skipRe(t *Thread, a []Value, r *jregex) (Value, *Object) {
	s, _ := a[0].R.native.(*scanner)
	if s == nil || s.closed {
		return void, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
	}
	for {
		loc := lookingAt(r, s.buf, s.pos)
		if loc != nil && (loc[1] < len(s.buf) || s.eof) {
			s.matchRe, s.matchLoc, s.matchBuf = r, loc, s.buf
			s.pos = loc[1]
			s.skipped = true
			return a[0], nil
		}
		if s.eof {
			return void, t.throwNew("java/util/NoSuchElementException", "")
		}
		if _, exc := t.scanRead(s); exc != nil {
			return void, exc
		}
	}
}

// findAll is Scanner.findAll: a stream of the matches' results.
func findAll(t *Thread, a []Value, r *jregex) (Value, *Object) {
	s, _ := a[0].R.native.(*scanner)
	if s == nil || s.closed {
		return void, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
	}
	return t.source('L', func(t *Thread) (pull, *Object) {
		return func(t *Thread) (Value, bool, *Object) {
			if s.closed {
				return void, false, t.throwNew("java/lang/IllegalStateException", "Scanner closed")
			}
			if s.pos > len(s.buf) {
				return void, false, nil
			}
			_, found, exc := t.scanFind(s, r, 0, false)
			if exc != nil || !found {
				return void, false, exc
			}
			m := &matcher{r: r, s: s.matchBuf, char: byteToCharIndex(s.matchBuf), m: s.matchLoc}
			m.from, m.to = 0, len(m.s)
			if s.matchLoc[0] == s.matchLoc[1] {
				// Past an empty match, as Matcher.find goes.
				if s.pos < len(s.buf) {
					_, n := utf8.DecodeRuneInString(s.buf[s.pos:])
					s.pos += n
				} else {
					s.pos++
				}
			}
			return Ref(t.vm.newGo("java/util/regex/Matcher$Result", m)), true, nil
		}, nil
	}, nil), nil
}
