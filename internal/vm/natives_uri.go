package vm

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file has java.net.URI and URISyntaxException. URIs parse by
// RFC 2396 with the JDK's deviations, a port of its parser, so they
// accept, reject and report what the JDK does.

// The character classes of RFC 2396, as sets of ASCII characters; esc
// marks the classes that allow escapes and non-ASCII characters.
type uriClass struct {
	set [128]bool
	esc bool
}

func newURIClass(esc bool, parts ...string) *uriClass {
	c := &uriClass{esc: esc}
	for _, p := range parts {
		for i := 0; i < len(p); i++ {
			c.set[p[i]] = true
		}
	}
	return c
}

const (
	uriDigit    = "0123456789"
	uriAlpha    = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	uriMark     = "-_.!~*'()"
	uriReserved = ";/?:@&=+$,[]"
)

var (
	ucDigit     = newURIClass(false, uriDigit)
	ucAlpha     = newURIClass(false, uriAlpha)
	ucAlphanum  = newURIClass(false, uriDigit, uriAlpha)
	ucAlnumDash = newURIClass(false, uriDigit, uriAlpha, "-")
	ucScheme    = newURIClass(false, uriDigit, uriAlpha, "+-.")
	ucURIC      = newURIClass(true, uriReserved, uriDigit, uriAlpha, uriMark)
	ucPath      = newURIClass(true, uriDigit, uriAlpha, uriMark, ":@&=+$,", ";/")
	ucUserInfo  = newURIClass(true, uriDigit, uriAlpha, uriMark, ";:&=+$,")
	ucRegName   = newURIClass(true, uriDigit, uriAlpha, uriMark, "$,;:@&=+")
	ucServer    = newURIClass(true, uriDigit, uriAlpha, uriMark, ";:&=+$,", "-", ".:@[]")
	ucRegServer = newURIClass(true, uriDigit, uriAlpha, uriMark, "$,;:@&=+", ";:&=+$,", "-", ".:@[]")
)

func isOtherChar(c rune) bool {
	return c >= 128 && !unicode.Is(unicode.Zs, c) && !unicode.Is(unicode.Zl, c) && !unicode.Is(unicode.Zp, c) && !unicode.IsControl(c)
}

// juri is a URI's payload; a nil component is absent.
type juri struct {
	str                                    string
	scheme, ssp, authority, userInfo, host *string
	port                                   int
	path, query, fragment                  *string
}

func sp(s string) *string { return &s }

func (u *juri) opaque() bool { return u.path == nil }

// uriError is a URISyntaxException's parts.
type uriError struct {
	input, reason string
	index         int
}

type uriParser struct {
	in  []rune
	u   *juri
	err *uriError
}

func (p *uriParser) fail(reason string, at int) bool {
	if p.err == nil {
		p.err = &uriError{string(p.in), reason, at}
	}
	return false
}

func (p *uriParser) sub(a, b int) string { return string(p.in[a:b]) }

func (p *uriParser) at(i, n int, c rune) bool { return i < n && p.in[i] == c }

// scanStop returns the index of the first of stops in [i, n), or n; or,
// with err set, of err, or -1 if a stop comes first.
func (p *uriParser) scanFor(i, n int, stops string, want rune) int {
	for ; i < n; i++ {
		c := p.in[i]
		if c == want {
			return i
		}
		if strings.ContainsRune(stops, c) {
			return -1
		}
	}
	return -1
}

func (p *uriParser) scanTo(i, n int, stops string) int {
	for ; i < n; i++ {
		if strings.ContainsRune(stops, p.in[i]) {
			return i
		}
	}
	return n
}

func isHex(c rune) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// scanClass returns the end of the run of characters of class c from i,
// or -1 after a malformed escape.
func (p *uriParser) scanClass(i, n int, c *uriClass) int {
	for i < n {
		r := p.in[i]
		switch {
		case r < 128 && c.set[r]:
			i++
		case r == '%' && c.esc:
			if i+2 < n+0 && i+2 <= n-1 && isHex(p.in[i+1]) && isHex(p.in[i+2]) {
				i += 3
			} else {
				p.fail("Malformed escape pair", i)
				return -1
			}
		case c.esc && isOtherChar(r):
			i++
		default:
			return i
		}
	}
	return i
}

func (p *uriParser) check(i, n int, c *uriClass, what string) bool {
	q := p.scanClass(i, n, c)
	if q < 0 {
		return false
	}
	if q < n {
		return p.fail("Illegal character in "+what, q)
	}
	return true
}

func (p *uriParser) parse(requireServer bool) bool {
	n := len(p.in)
	u := p.u
	q := p.scanFor(0, n, "/?#", ':')
	start := 0
	var pos int
	if q >= 0 {
		if q == 0 {
			return p.fail("Expected scheme name", 0)
		}
		if p.in[0] >= 128 || !ucAlpha.set[p.in[0]] {
			return p.fail("Illegal character in scheme name", 0)
		}
		if !p.check(1, q, ucScheme, "scheme name") {
			return false
		}
		u.scheme = sp(p.sub(0, q))
		pos = q + 1
		start = pos
		if p.at(pos, n, '/') {
			var ok bool
			if pos, ok = p.hierarchical(pos, n, requireServer); !ok {
				return false
			}
		} else {
			e := p.scanTo(pos, n, "#")
			if e <= pos {
				return p.fail("Expected scheme-specific part", pos)
			}
			if !p.check(pos, e, ucURIC, "opaque part") {
				return false
			}
			pos = e
		}
	} else {
		var ok bool
		if pos, ok = p.hierarchical(0, n, requireServer); !ok {
			return false
		}
	}
	u.ssp = sp(p.sub(start, pos))
	if p.at(pos, n, '#') {
		if !p.check(pos+1, n, ucURIC, "fragment") {
			return false
		}
		u.fragment = sp(p.sub(pos+1, n))
		pos = n
	}
	if pos < n {
		return p.fail("end of URI", pos)
	}
	return true
}

func (p *uriParser) hierarchical(start, n int, requireServer bool) (int, bool) {
	pos := start
	u := p.u
	if p.at(pos, n, '/') && p.at(pos+1, n, '/') {
		pos += 2
		q := p.scanTo(pos, n, "/?#")
		if q > pos {
			var ok bool
			if pos, ok = p.authority(pos, q, requireServer); !ok {
				return 0, false
			}
		} else if q >= n {
			return 0, p.fail("Expected authority", pos)
		}
	}
	q := p.scanTo(pos, n, "?#")
	if !p.check(pos, q, ucPath, "path") {
		return 0, false
	}
	u.path = sp(p.sub(pos, q))
	pos = q
	if p.at(pos, n, '?') {
		pos++
		q = p.scanTo(pos, n, "#")
		if !p.check(pos, q, ucURIC, "query") {
			return 0, false
		}
		u.query = sp(p.sub(pos, q))
		pos = q
	}
	return pos, true
}

func (p *uriParser) authority(start, n int, requireServer bool) (int, bool) {
	u := p.u
	serverChars := p.scanClass(start, n, ucServer) == n
	if p.err != nil {
		return 0, false
	}
	qreg := p.scanClass(start, n, ucRegName)
	if p.err != nil {
		return 0, false
	}
	regChars := qreg == n
	if regChars && !serverChars {
		u.authority = sp(p.sub(start, n))
		return n, true
	}
	q := start
	var serr *uriError
	if serverChars {
		sub := &uriParser{in: p.in, u: &juri{port: -1}}
		if end, ok := sub.server(start, n); ok {
			q = end
			u.userInfo, u.host, u.port = sub.u.userInfo, sub.u.host, sub.u.port
		} else {
			if requireServer {
				p.err = sub.err
				return 0, false
			}
			serr = sub.err
			q = start
		}
	}
	if q < n {
		if regChars {
			u.userInfo, u.host, u.port = nil, nil, -1
		} else if serr != nil {
			p.err = serr
			return 0, false
		} else {
			if !serverChars {
				q = qreg
			}
			return 0, p.fail("Illegal character in authority", q)
		}
	}
	u.authority = sp(p.sub(start, n))
	return n, true
}

func (p *uriParser) server(start, n int) (int, bool) {
	u := p.u
	pos := start
	if q := p.scanFor(pos, n, "/?#", '@'); q >= pos {
		if !p.check(pos, q, ucUserInfo, "user info") {
			return 0, false
		}
		u.userInfo = sp(p.sub(pos, q))
		pos = q + 1
	}
	if p.at(pos, n, '[') {
		pos++
		q := p.scanTo(pos, n, "/?#]")
		if q <= pos || !p.at(q, n, ']') {
			return 0, p.fail("Expected closing bracket for IPv6 address", q)
		}
		for i := pos; i < q; i++ {
			c := p.in[i]
			if !(isHex(c) || c == ':' || c == '.' || c == '%' || c < 128 && ucAlphanum.set[c]) {
				return 0, p.fail("Malformed IPv6 address", i)
			}
		}
		u.host = sp(p.sub(pos-1, q+1))
		pos = q + 1
	} else {
		q := p.ipv4(pos, n)
		if q <= pos {
			var ok bool
			if q, ok = p.hostname(pos, n); !ok {
				return 0, false
			}
		}
		pos = q
	}
	if p.at(pos, n, ':') {
		pos++
		q := p.scanTo(pos, n, "/")
		if q > pos {
			if !p.check(pos, q, ucDigit, "port number") {
				return 0, false
			}
			v, err := strconv.ParseInt(p.sub(pos, q), 10, 32)
			if err != nil {
				return 0, p.fail("Malformed port number", pos)
			}
			u.port = int(v)
			pos = q
		}
	}
	if pos < n {
		return 0, p.fail("Illegal character in port number", pos)
	}
	return pos, true
}

// ipv4 returns the end of a dotted-quad address at start, or start.
func (p *uriParser) ipv4(start, n int) int {
	pos := start
	for k := 0; k < 4; k++ {
		if k > 0 {
			if !p.at(pos, n, '.') {
				return start
			}
			pos++
		}
		q := p.scanClass(pos, n, ucDigit)
		if q <= pos || q-pos > 3 {
			return start
		}
		if v, _ := strconv.Atoi(p.sub(pos, q)); v > 255 {
			return start
		}
		pos = q
	}
	if pos < n && !p.at(pos, n, ':') {
		return start
	}
	p.u.host = sp(p.sub(start, pos))
	return pos
}

func (p *uriParser) hostname(start, n int) (int, bool) {
	pos := start
	l := -1
	for pos < n {
		q := p.scanClass(pos, n, ucAlphanum)
		if q <= pos {
			break
		}
		l = pos
		pos = q
		q = p.scanClass(pos, n, ucAlnumDash)
		if q > pos {
			if p.in[q-1] == '-' {
				return 0, p.fail("Illegal character in hostname", q-1)
			}
			pos = q
		}
		if !p.at(pos, n, '.') {
			break
		}
		pos++
	}
	if pos < n && !p.at(pos, n, ':') {
		return 0, p.fail("Illegal character in hostname", pos)
	}
	if l < 0 {
		return 0, p.fail("Expected hostname", start)
	}
	if l > start && !(p.in[l] < 128 && ucAlpha.set[p.in[l]]) {
		return 0, p.fail("Illegal character in hostname", l)
	}
	p.u.host = sp(p.sub(start, pos))
	return pos, true
}

func parseURI(s string, requireServer bool) (*juri, *uriError) {
	p := &uriParser{in: []rune(s), u: &juri{str: s, port: -1}}
	if !p.parse(requireServer) {
		return nil, p.err
	}
	return p.u, nil
}

// uriQuote escapes the characters of s that class c doesn't allow.
func uriQuote(s string, c *uriClass) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 128:
			if c.set[r] {
				b.WriteRune(r)
			} else {
				uriEncode(&b, r)
			}
		case unicode.Is(unicode.Zs, r) || unicode.IsControl(r):
			if c.esc {
				uriEncode(&b, r)
			} else {
				b.WriteRune(r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func uriEncode(b *strings.Builder, r rune) {
	var buf [4]byte
	n := utf8.EncodeRune(buf[:], r)
	for _, x := range buf[:n] {
		b.WriteByte('%')
		b.WriteByte(upperHex[x>>4])
		b.WriteByte(upperHex[x&15])
	}
}

// uriDecode decodes a component's escapes as UTF-8.
func uriDecode(s *string) *string {
	if s == nil || !strings.Contains(*s, "%") {
		return s
	}
	var out []byte
	in := *s
	for i := 0; i < len(in); i++ {
		if in[i] == '%' && i+2 < len(in) && isHex(rune(in[i+1])) && isHex(rune(in[i+2])) {
			v, _ := strconv.ParseUint(in[i+1:i+3], 16, 8)
			out = append(out, byte(v))
			i += 2
			continue
		}
		out = append(out, in[i])
	}
	r := strings.ToValidUTF8(string(out), "�")
	return &r
}

// uriString builds a URI's string from its components, as the JDK's
// defineString does.
func (u *juri) build() string {
	var b strings.Builder
	if u.scheme != nil {
		b.WriteString(*u.scheme + ":")
	}
	if u.opaque() {
		b.WriteString(*u.ssp)
	} else {
		if u.host != nil {
			b.WriteString("//")
			if u.userInfo != nil {
				b.WriteString(*u.userInfo + "@")
			}
			b.WriteString(*u.host)
			if u.port != -1 {
				b.WriteString(":" + strconv.Itoa(u.port))
			}
		} else if u.authority != nil {
			b.WriteString("//" + *u.authority)
		}
		if u.path != nil {
			b.WriteString(*u.path)
		}
		if u.query != nil {
			b.WriteString("?" + *u.query)
		}
	}
	if u.fragment != nil {
		b.WriteString("#" + *u.fragment)
	}
	return b.String()
}

// String returns the URI's string, building it if it was made from
// components.
func (u *juri) String() string {
	if u.str == "" {
		u.str = u.build()
	}
	return u.str
}

func eqStr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	if *a == *b {
		return true
	}
	if len(*a) != len(*b) || !strings.Contains(*a, "%") {
		return false
	}
	x, y := *a, *b
	for i := 0; i < len(x); i++ {
		if x[i] != y[i] {
			if x[i] == '%' || y[i] == '%' {
				return false
			}
			// Only an escape's hex digits may differ in case.
			if i >= 1 && (x[i-1] == '%' || i >= 2 && x[i-2] == '%') && strings.EqualFold(x[i:i+1], y[i:i+1]) {
				continue
			}
			return false
		}
	}
	return true
}

func eqFold(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return strings.EqualFold(*a, *b)
}

func (u *juri) equals(v *juri) bool {
	if u.opaque() != v.opaque() || !eqFold(u.scheme, v.scheme) || !eqStr(u.fragment, v.fragment) {
		return false
	}
	if u.opaque() {
		return eqStr(u.ssp, v.ssp)
	}
	if !eqStr(u.path, v.path) || !eqStr(u.query, v.query) {
		return false
	}
	if u.authority == v.authority || u.authority != nil && v.authority != nil && *u.authority == *v.authority && u.host == nil && v.host == nil {
		return true
	}
	if u.host != nil {
		return eqStr(u.userInfo, v.userInfo) && eqFold(u.host, v.host) && u.port == v.port
	}
	if u.authority != nil {
		return eqStr(u.authority, v.authority)
	}
	return u.authority == v.authority
}

func uriHash(h int32, s *string) int32 {
	if s == nil {
		return h
	}
	if !strings.Contains(*s, "%") {
		return h*127 + javaStringHash(*s)
	}
	cs := toUTF16(*s)
	var n int32
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		n = 31*n + int32(c)
		if c == '%' {
			for k := i + 1; k < i+3 && k < len(cs); k++ {
				n = 31*n + int32(unicode.ToUpper(rune(cs[k])))
			}
			i += 2
		}
	}
	return h*127 + n
}

func uriHashFold(h int32, s *string) int32 {
	if s == nil {
		return h
	}
	for _, c := range toUTF16(*s) {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		h = 31*h + int32(c)
	}
	return h
}

func (u *juri) hash() int32 {
	h := uriHashFold(0, u.scheme)
	h = uriHash(h, u.fragment)
	if u.opaque() {
		return uriHash(h, u.ssp)
	}
	h = uriHash(h, u.path)
	h = uriHash(h, u.query)
	if u.host != nil {
		h = uriHash(h, u.userInfo)
		h = uriHashFold(h, u.host)
		h += int32(1949 * u.port)
	} else {
		h = uriHash(h, u.authority)
	}
	return h
}

func cmpStr(a, b *string, fold bool) int32 {
	if a == b {
		return 0
	}
	if a == nil {
		return -1
	}
	if b == nil {
		return 1
	}
	x, y := toUTF16(*a), toUTF16(*b)
	if fold {
		return compareFold(x, y)
	}
	return compareChars(x, y)
}

func (u *juri) compare(v *juri) int32 {
	if c := cmpStr(u.scheme, v.scheme, true); c != 0 {
		return c
	}
	if u.opaque() {
		if v.opaque() {
			if c := cmpStr(u.ssp, v.ssp, false); c != 0 {
				return c
			}
			return cmpStr(u.fragment, v.fragment, false)
		}
		return 1
	} else if v.opaque() {
		return -1
	}
	if u.host != nil && v.host != nil {
		if c := cmpStr(u.userInfo, v.userInfo, false); c != 0 {
			return c
		}
		if c := cmpStr(u.host, v.host, true); c != 0 {
			return c
		}
		if c := int32(u.port - v.port); c != 0 {
			return c
		}
	} else if c := cmpStr(u.authority, v.authority, false); c != 0 {
		return c
	}
	if c := cmpStr(u.path, v.path, false); c != 0 {
		return c
	}
	if c := cmpStr(u.query, v.query, false); c != 0 {
		return c
	}
	return cmpStr(u.fragment, v.fragment, false)
}

// uriNormalizePath removes a path's . and .. segments and redundant
// slashes, as URI.normalize does.
func uriNormalizePath(path string) string {
	if path == "" {
		return path
	}
	abs := strings.HasPrefix(path, "/")
	segs := strings.Split(path, "/")
	var out []string
	trailing := strings.HasSuffix(path, "/")
	for i, s := range segs {
		last := i == len(segs)-1
		switch s {
		case "":
			continue
		case ".":
			if last {
				trailing = true
			}
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
				if last {
					trailing = true
				}
			} else {
				out = append(out, "..")
				if last {
					trailing = false
				}
			}
		default:
			out = append(out, s)
		}
	}
	r := strings.Join(out, "/")
	if abs {
		r = "/" + r
	}
	if trailing && len(out) > 0 {
		r += "/"
	}
	if !abs && len(out) > 0 && strings.Contains(out[0], ":") {
		r = "./" + r
	}
	return r
}

func (u *juri) normalize() *juri {
	if u.opaque() || *u.path == "" {
		return u
	}
	np := uriNormalizePath(*u.path)
	if np == *u.path {
		return u
	}
	v := *u
	v.str = ""
	v.path = sp(np)
	v.ssp = nil
	return &v
}

func (u *juri) resolve(c *juri) *juri {
	if c.opaque() || u.opaque() {
		return c
	}
	if c.scheme == nil && c.authority == nil && *c.path == "" && c.fragment != nil && c.query == nil {
		if u.fragment != nil && *c.fragment == *u.fragment {
			return u
		}
		v := *u
		v.str, v.ssp = "", nil
		v.fragment = c.fragment
		return &v
	}
	if c.scheme != nil {
		return c
	}
	r := &juri{scheme: u.scheme, query: c.query, fragment: c.fragment, port: -1}
	if c.authority == nil {
		r.authority, r.host, r.userInfo, r.port = u.authority, u.host, u.userInfo, u.port
		cp := *c.path
		if cp != "" && cp[0] == '/' {
			r.path = c.path
		} else {
			bp := *u.path
			path := cp
			if i := strings.LastIndexByte(bp, '/'); i >= 0 {
				path = bp[:i+1] + cp
			}
			r.path = sp(uriNormalizePath(path))
		}
	} else {
		r.authority, r.host, r.userInfo, r.port = c.authority, c.host, c.userInfo, c.port
		r.path = c.path
	}
	return r
}

func (u *juri) relativize(c *juri) *juri {
	if c.opaque() || u.opaque() || !eqFold(u.scheme, c.scheme) || !eqStr(u.authority, c.authority) {
		return c
	}
	bp, cp := uriNormalizePath(*u.path), uriNormalizePath(*c.path)
	if bp != cp {
		if !strings.HasSuffix(bp, "/") {
			bp += "/"
		}
		if !strings.HasPrefix(cp, bp) {
			return c
		}
	}
	return &juri{path: sp(cp[len(bp):]), query: c.query, fragment: c.fragment, port: -1}
}

func init() {
	const s = "Ljava/lang/String;"
	const uri = "java/net/URI"
	const uriD = "Ljava/net/URI;"
	ur := func(o *Object) *juri {
		if u, ok := o.native.(*juri); ok {
			return u
		}
		return &juri{path: sp(""), port: -1}
	}
	syntaxErr := func(t *Thread, e *uriError) *Object {
		o := t.newThrowable("java/net/URISyntaxException", nil, nil)
		if o.class.Name == "java/net/URISyntaxException" {
			throwableOf(o).extra = e
		}
		return o
	}
	newURI := func(t *Thread, u *juri) Value {
		o := t.vm.alloc(t.vm.mustLoad(uri))
		o.native = u
		return Ref(o)
	}
	opt := func(v Value) *string {
		if v.R == nil {
			return nil
		}
		return sp(jstr(v))
	}
	// fromParts parses the string of a constructor from components.
	fromParts := func(t *Thread, o *Object, str string, requireServer bool, scheme, path *string) *Object {
		if scheme != nil && path != nil && *path != "" && (*path)[0] != '/' {
			return syntaxErr(t, &uriError{str, "Relative path in absolute URI", -1})
		}
		u, e := parseURI(str, requireServer)
		if e != nil {
			return syntaxErr(t, e)
		}
		o.native = u
		return nil
	}
	sevenArgs := func(t *Thread, o *Object, scheme, userInfo, host *string, port int, path, query, fragment *string) *Object {
		var b strings.Builder
		if scheme != nil {
			b.WriteString(*scheme + ":")
		}
		if host != nil {
			b.WriteString("//")
			if userInfo != nil {
				b.WriteString(uriQuote(*userInfo, ucUserInfo) + "@")
			}
			h := *host
			brackets := strings.Contains(h, ":") && !strings.HasPrefix(h, "[") && !strings.HasSuffix(h, "]")
			if brackets {
				h = "[" + h + "]"
			}
			b.WriteString(h)
			if port != -1 {
				b.WriteString(":" + strconv.Itoa(port))
			}
		}
		if path != nil {
			b.WriteString(uriQuote(*path, ucPath))
		}
		if query != nil {
			b.WriteString("?" + uriQuote(*query, ucURIC))
		}
		if fragment != nil {
			b.WriteString("#" + uriQuote(*fragment, ucURIC))
		}
		return fromParts(t, o, b.String(), true, scheme, path)
	}
	str := func(t *Thread, p *string) Value {
		if p == nil {
			return Value{}
		}
		return t.str(*p)
	}
	getter := func(f func(u *juri) *string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return str(t, f(ur(a[0].R))), nil })
	}
	reg(uri,
		"<init>("+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			u, e := parseURI(jstr(a[1]), false)
			if e != nil {
				return void, syntaxErr(t, e)
			}
			a[0].R.native = u
			return void, nil
		}),
		"<init>("+s+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			if a[1].R != nil {
				b.WriteString(jstr(a[1]) + ":")
			}
			if a[2].R != nil {
				b.WriteString(uriQuote(jstr(a[2]), ucURIC))
			}
			if a[3].R != nil {
				b.WriteString("#" + uriQuote(jstr(a[3]), ucURIC))
			}
			return void, fromParts(t, a[0].R, b.String(), false, nil, nil)
		}),
		"<init>("+s+s+s+"I"+s+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, sevenArgs(t, a[0].R, opt(a[1]), opt(a[2]), opt(a[3]), int(a[4].I()), opt(a[5]), opt(a[6]), opt(a[7]))
		}),
		"<init>("+s+s+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, sevenArgs(t, a[0].R, opt(a[1]), nil, opt(a[2]), -1, opt(a[3]), nil, opt(a[4]))
		}),
		"<init>("+s+s+s+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			scheme, auth, path, query, frag := opt(a[1]), opt(a[2]), opt(a[3]), opt(a[4]), opt(a[5])
			var b strings.Builder
			if scheme != nil {
				b.WriteString(*scheme + ":")
			}
			if auth != nil {
				b.WriteString("//")
				if strings.HasPrefix(*auth, "[") {
					b.WriteString(*auth)
				} else {
					b.WriteString(uriQuote(*auth, ucRegServer))
				}
			}
			if path != nil {
				b.WriteString(uriQuote(*path, ucPath))
			}
			if query != nil {
				b.WriteString("?" + uriQuote(*query, ucURIC))
			}
			if frag != nil {
				b.WriteString("#" + uriQuote(*frag, ucURIC))
			}
			return void, fromParts(t, a[0].R, b.String(), false, scheme, path)
		}),
		"create("+s+")"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return Value{}, t.npe("")
			}
			u, e := parseURI(jstr(a[0]), false)
			if e != nil {
				cause := syntaxErr(t, e)
				return Value{}, t.newThrowable("java/lang/IllegalArgumentException", t.vm.NewString(e.message()), cause)
			}
			return newURI(t, u), nil
		}),
		"parseServerAuthority()"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			u := ur(a[0].R)
			if u.host != nil || u.authority == nil {
				return a[0], nil
			}
			v, e := parseURI(u.String(), true)
			if e != nil {
				return Value{}, syntaxErr(t, e)
			}
			return newURI(t, v), nil
		}),
		"normalize()"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			u := ur(a[0].R)
			if v := u.normalize(); v != u {
				return newURI(t, v), nil
			}
			return a[0], nil
		}),
		"resolve("+uriD+")"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			u, c := ur(a[0].R), ur(a[1].R)
			switch r := u.resolve(c); r {
			case u:
				return a[0], nil
			case c:
				return a[1], nil
			default:
				return newURI(t, r), nil
			}
		}),
		"resolve("+s+")"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			c, e := parseURI(jstr(a[1]), false)
			if e != nil {
				cause := syntaxErr(t, e)
				return Value{}, t.newThrowable("java/lang/IllegalArgumentException", t.vm.NewString(e.message()), cause)
			}
			u := ur(a[0].R)
			switch r := u.resolve(c); r {
			case u:
				return a[0], nil
			default:
				return newURI(t, r), nil
			}
		}),
		"relativize("+uriD+")"+uriD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			c := ur(a[1].R)
			if r := ur(a[0].R).relativize(c); r != c {
				return newURI(t, r), nil
			}
			return a[1], nil
		}),
		"toURL()Ljava/net/URL;", nat(func(t *Thread, a []Value) (Value, *Object) {
			u := ur(a[0].R)
			if u.scheme == nil {
				return Value{}, t.throwNew("java/lang/IllegalArgumentException", "URI is not absolute")
			}
			j, msg := parseURL(u.String())
			if msg != "" {
				return Value{}, t.throwNew("java/net/MalformedURLException", msg)
			}
			return Ref(t.newURL(j)), nil
		}),
		"getScheme()"+s, getter(func(u *juri) *string { return u.scheme }),
		"isAbsolute()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ur(a[0].R).scheme != nil), nil }),
		"isOpaque()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(ur(a[0].R).opaque()), nil }),
		"getRawSchemeSpecificPart()"+s, getter(func(u *juri) *string { return u.rawSSP() }),
		"getSchemeSpecificPart()"+s, getter(func(u *juri) *string { return uriDecode(u.rawSSP()) }),
		"getRawAuthority()"+s, getter(func(u *juri) *string { return u.authorityStr() }),
		"getAuthority()"+s, getter(func(u *juri) *string { return uriDecode(u.authorityStr()) }),
		"getRawUserInfo()"+s, getter(func(u *juri) *string { return u.userInfo }),
		"getUserInfo()"+s, getter(func(u *juri) *string { return uriDecode(u.userInfo) }),
		"getHost()"+s, getter(func(u *juri) *string { return u.host }),
		"getPort()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(ur(a[0].R).port)), nil }),
		"getRawPath()"+s, getter(func(u *juri) *string { return u.path }),
		"getPath()"+s, getter(func(u *juri) *string { return uriDecode(u.path) }),
		"getRawQuery()"+s, getter(func(u *juri) *string { return u.query }),
		"getQuery()"+s, getter(func(u *juri) *string { return uriDecode(u.query) }),
		"getRawFragment()"+s, getter(func(u *juri) *string { return u.fragment }),
		"getFragment()"+s, getter(func(u *juri) *string { return uriDecode(u.fragment) }),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			if a[1].R == nil || a[1].R.class != a[0].R.class {
				return Bool(false), nil
			}
			return Bool(ur(a[0].R).equals(ur(a[1].R))), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(ur(a[0].R).hash()), nil }),
		"compareTo("+uriD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Value{}, t.npe("")
			}
			return Int(ur(a[0].R).compare(ur(a[1].R))), nil
		}),
		"toString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ur(a[0].R).String()), nil }),
		"toASCIIString()"+s, nat(func(t *Thread, a []Value) (Value, *Object) {
			var b strings.Builder
			for _, r := range ur(a[0].R).String() {
				if r >= 128 && isOtherChar(r) {
					uriEncode(&b, r)
				} else {
					b.WriteRune(r)
				}
			}
			return t.str(b.String()), nil
		}),
	)
	ue := func(o *Object) *uriError {
		e, _ := throwableOf(o).extra.(*uriError)
		if e == nil {
			return &uriError{index: -1}
		}
		return e
	}
	reg("java/net/URISyntaxException",
		"<init>("+s+s+"I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			if a[3].I() < -1 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			throwableOf(a[0].R).extra = &uriError{jstr(a[1]), jstr(a[2]), int(a[3].I())}
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"<init>("+s+s+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			throwableOf(a[0].R).extra = &uriError{jstr(a[1]), jstr(a[2]), -1}
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getInput()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ue(a[0].R).input), nil }),
		"getReason()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ue(a[0].R).reason), nil }),
		"getIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(ue(a[0].R).index)), nil }),
		"getMessage()"+s, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ue(a[0].R).message()), nil }),
	)
}

func (e *uriError) message() string {
	m := e.reason
	if e.index > -1 {
		m += " at index " + strconv.Itoa(e.index)
	}
	return m + ": " + e.input
}

// rawSSP is the raw scheme-specific part, built for a URI made by
// resolve or normalize.
func (u *juri) rawSSP() *string {
	if u.ssp != nil {
		return u.ssp
	}
	v := *u
	v.scheme, v.fragment = nil, nil
	v.str = ""
	return sp(v.build())
}

func (u *juri) authorityStr() *string {
	if u.authority != nil || u.host == nil {
		return u.authority
	}
	a := *u.host
	if u.userInfo != nil {
		a = *u.userInfo + "@" + a
	}
	if u.port != -1 {
		a += ":" + strconv.Itoa(u.port)
	}
	return &a
}
