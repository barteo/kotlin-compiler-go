package vm

import (
	"os"
	"strconv"
	"strings"
)

// This file has java.net.URL and URLConnection, enough for the class
// path's resources and file: URLs, and the resource lookups of Class and
// ClassLoader.

// jurl is the payload of a URL.
type jurl struct {
	protocol, authority, userInfo, host string
	port                                int
	file, ref                           string // file is the path and query
	data                                []byte // a resource's bytes
	resource                            bool
}

func (u *jurl) path() string {
	if i := strings.IndexByte(u.file, '?'); i >= 0 {
		return u.file[:i]
	}
	return u.file
}

func (u *jurl) query() (string, bool) {
	if i := strings.IndexByte(u.file, '?'); i >= 0 {
		return u.file[i+1:], true
	}
	return "", false
}

func (u *jurl) String() string {
	var b strings.Builder
	b.WriteString(u.protocol + ":")
	if u.authority != "" {
		b.WriteString("//" + u.authority)
	}
	b.WriteString(u.file)
	if u.ref != "" {
		b.WriteString("#" + u.ref)
	}
	return b.String()
}

// parseURL parses a URL as java.net.URL(String) does, or returns why it
// can't.
func parseURL(spec string) (*jurl, string) {
	s := strings.TrimSpace(spec)
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return nil, "no protocol: " + spec
	}
	for j, c := range s[:i] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || j > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return nil, "no protocol: " + spec
		}
	}
	u := &jurl{protocol: strings.ToLower(s[:i]), port: -1}
	rest := s[i+1:]
	if j := strings.IndexByte(rest, '#'); j >= 0 {
		u.ref, rest = rest[j+1:], rest[:j]
	}
	if u.protocol == "jar" {
		u.file = rest
		return u, ""
	}
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		end := strings.IndexAny(rest, "/?")
		if end < 0 {
			end = len(rest)
		}
		u.authority, rest = rest[:end], rest[end:]
		hp := u.authority
		if k := strings.LastIndexByte(hp, '@'); k >= 0 {
			u.userInfo, hp = hp[:k], hp[k+1:]
		}
		if k := strings.LastIndexByte(hp, ':'); k >= 0 && !strings.HasSuffix(hp, "]") {
			p, err := strconv.Atoi(hp[k+1:])
			if err != nil && hp[k+1:] != "" {
				return nil, "For input string: \"" + hp[k+1:] + "\""
			}
			if hp[k+1:] != "" {
				u.port = p
			}
			hp = hp[:k]
		}
		u.host = hp
	}
	u.file = rest
	return u, ""
}

// resource returns a resource of the program or its class path.
func (vm *VM) resource(name string) ([]byte, bool) {
	name = strings.TrimPrefix(name, "/")
	if data, ok := vm.mem[name]; ok {
		return data, true
	}
	if strings.HasSuffix(name, ".class") {
		if data, err := vm.classBytes(strings.TrimSuffix(name, ".class")); err == nil {
			return data, true
		}
	}
	if vm.cp == nil {
		return nil, false
	}
	data, err := vm.cp.Resource(name)
	return data, err == nil && data != nil
}

func (t *Thread) newURL(u *jurl) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/net/URL"))
	o.native = u
	return o
}

func (t *Thread) resourceURL(name string) *Object {
	name = strings.TrimPrefix(name, "/")
	data, ok := t.vm.resource(name)
	if !ok {
		return nil
	}
	return t.newURL(&jurl{protocol: "jar", port: -1, file: "file:/kc/classpath!/" + name, data: data, resource: true})
}

func (t *Thread) newByteStream(data []byte) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/io/ByteArrayInputStream"))
	b := int8sOf(data)
	o.native = &byteSource{buf: b, count: len(b)}
	return o
}

// openURL returns a stream of what a URL has.
func (t *Thread) openURL(u *jurl) (*Object, *Object) {
	switch {
	case u.resource:
		return t.newByteStream(u.data), nil
	case u.protocol == "file":
		data, err := os.ReadFile(u.path())
		if err != nil {
			return nil, t.throwNew("java/io/FileNotFoundException", u.path()+" (No such file or directory)")
		}
		return t.newByteStream(data), nil
	}
	return nil, t.throwNew("java/io/IOException", "kc run can't open "+u.protocol+": URLs")
}

// classResource resolves a name as Class.getResource does.
func classResource(c *Class, name string) string {
	if strings.HasPrefix(name, "/") {
		return name[1:]
	}
	for c.IsArray() {
		c = c.Elem
	}
	if i := strings.LastIndexByte(c.Name, '/'); i >= 0 {
		return c.Name[:i+1] + name
	}
	return name
}

// urlConn is the payload of a URLConnection.
type urlConn struct {
	url                    *Object
	useCaches              bool
	connectTimeout, readTO int32
	doInput, doOutput      bool
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		str  = "Ljava/lang/String;"
		obj  = "Ljava/lang/Object;"
		urlD = "Ljava/net/URL;"
		is   = "Ljava/io/InputStream;"
	)
	u := func(a []Value) *jurl { return a[0].R.native.(*jurl) }
	malformed := func(t *Thread, msg string) *Object { return t.throwNew("java/net/MalformedURLException", msg) }
	setURL := func(t *Thread, o *Object, spec string) *Object {
		p, msg := parseURL(spec)
		if p == nil {
			return malformed(t, msg)
		}
		o.native = p
		return nil
	}
	gstr := func(f func(u *jurl) (string, bool)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			s, ok := f(u(a))
			if !ok {
				return void, nil
			}
			return t.str(s), nil
		})
	}
	reg("java/net/URL",
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, malformed(t, "Cannot invoke \"String.length()\" because \"spec\" is null")
			}
			return void, setURL(t, a[0].R, GoString(a[1].R))
		}),
		"<init>("+urlD+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			spec := GoString(a[2].R)
			if a[1].R == nil || strings.Contains(spec, "://") {
				return void, setURL(t, a[0].R, spec)
			}
			base := *a[1].R.native.(*jurl)
			base.data, base.resource, base.ref = nil, false, ""
			switch {
			case strings.HasPrefix(spec, "/"):
				base.file = spec
			default:
				p := base.path()
				base.file = p[:strings.LastIndexByte(p, '/')+1] + spec
			}
			a[0].R.native = &base
			return void, nil
		}),
		"<init>("+str+str+"I"+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			host := GoString(a[2].R)
			auth := host
			if a[3].I() != -1 {
				auth += ":" + strconv.Itoa(int(a[3].I()))
			}
			a[0].R.native = &jurl{protocol: strings.ToLower(GoString(a[1].R)), host: host, authority: auth, port: int(a[3].I()), file: GoString(a[4].R)}
			return void, nil
		}),
		"<init>("+str+str+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			host := GoString(a[2].R)
			a[0].R.native = &jurl{protocol: strings.ToLower(GoString(a[1].R)), host: host, authority: host, port: -1, file: GoString(a[3].R)}
			return void, nil
		}),
		"getProtocol()"+str, gstr(func(u *jurl) (string, bool) { return u.protocol, true }),
		"getHost()"+str, gstr(func(u *jurl) (string, bool) { return u.host, true }),
		"getAuthority()"+str, gstr(func(u *jurl) (string, bool) { return u.authority, u.authority != "" }),
		"getUserInfo()"+str, gstr(func(u *jurl) (string, bool) { return u.userInfo, u.userInfo != "" }),
		"getFile()"+str, gstr(func(u *jurl) (string, bool) { return u.file, true }),
		"getPath()"+str, gstr(func(u *jurl) (string, bool) { return u.path(), true }),
		"getQuery()"+str, gstr(func(u *jurl) (string, bool) { return u.query() }),
		"getRef()"+str, gstr(func(u *jurl) (string, bool) { return u.ref, u.ref != "" }),
		"getPort()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(int32(u(a).port)), nil }),
		"getDefaultPort()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			switch u(a).protocol {
			case "http":
				return Int(80), nil
			case "https":
				return Int(443), nil
			case "ftp":
				return Int(21), nil
			}
			return Int(-1), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(u(a).String()), nil }),
		"toExternalForm()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(u(a).String()), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(javaStringHash(u(a).String())), nil }),
		"equals("+obj+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeURL()
			return Bool(ok && o.String() == u(a).String()), nil
		}),
		"sameFile("+urlD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeURL()
			if !ok {
				return Bool(false), nil
			}
			x, y := *u(a), *o
			x.ref, y.ref = "", ""
			return Bool(x.String() == y.String()), nil
		}),
		"openStream()"+is, nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.openURL(u(a))
			return Ref(s), exc
		}),
		"openConnection()Ljava/net/URLConnection;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.newGo("java/net/URLConnection$Go", &urlConn{url: a[0].R, useCaches: true, doInput: true})), nil
		}),
	)

	conn := func(a []Value) *urlConn {
		c, _ := a[0].R.native.(*urlConn)
		if c == nil {
			c = &urlConn{useCaches: true, doInput: true}
			a[0].R.native = c
		}
		return c
	}
	reg("java/net/URLConnection",
		"<init>("+urlD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &urlConn{url: a[1].R, useCaches: true, doInput: true}
			return void, nil
		}),
		"getURL()"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(conn(a).url), nil }),
		"setUseCaches(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { conn(a).useCaches = a[1].Z(); return void, nil }),
		"getUseCaches()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(conn(a).useCaches), nil }),
		"getDefaultUseCaches()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"setDefaultUseCaches(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"setConnectTimeout(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { conn(a).connectTimeout = a[1].I(); return void, nil }),
		"getConnectTimeout()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(conn(a).connectTimeout), nil }),
		"setReadTimeout(I)V", nat(func(t *Thread, a []Value) (Value, *Object) { conn(a).readTO = a[1].I(); return void, nil }),
		"getReadTimeout()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(conn(a).readTO), nil }),
		"setDoInput(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { conn(a).doInput = a[1].Z(); return void, nil }),
		"getDoInput()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(conn(a).doInput), nil }),
		"setDoOutput(Z)V", nat(func(t *Thread, a []Value) (Value, *Object) { conn(a).doOutput = a[1].Z(); return void, nil }),
		"getDoOutput()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(conn(a).doOutput), nil }),
		"getInputStream()"+is, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := conn(a)
			if c.url == nil {
				return void, t.npe("")
			}
			s, exc := t.openURL(c.url.native.(*jurl))
			return Ref(s), exc
		}),
		"getContentLength()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if c := conn(a); c.url != nil && c.url.native.(*jurl).resource {
				return Int(int32(len(c.url.native.(*jurl).data))), nil
			}
			return Int(-1), nil
		}),
		"getContentLengthLong()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if c := conn(a); c.url != nil && c.url.native.(*jurl).resource {
				return Long(int64(len(c.url.native.(*jurl).data))), nil
			}
			return Long(-1), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := a[0].R.class.JavaName() + ":"
			if c := conn(a); c.url != nil {
				s += c.url.native.(*jurl).String()
			} else {
				s += "null"
			}
			return t.str(s), nil
		}),
	)
	defGoClass("java/net/URLConnection$Go", "java/net/URLConnection", nil,
		"connect()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
	)

	// Resources.
	loaderResource := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		return Ref(t.resourceURL(GoString(a[1].R))), nil
	})
	loaderStream := nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		data, ok := t.vm.resource(GoString(a[1].R))
		if !ok {
			return void, nil
		}
		return Ref(t.newByteStream(data)), nil
	})
	shift := func(n Native) Native {
		return func(t *Thread, a []Value) (Value, *Object) { return n(t, append([]Value{void}, a...)) }
	}
	reg("java/lang/ClassLoader",
		"getResource("+str+")"+urlD, loaderResource,
		"getResourceAsStream("+str+")"+is, loaderStream,
		"getSystemResource("+str+")"+urlD, shift(loaderResource),
		"getSystemResourceAsStream("+str+")"+is, shift(loaderStream),
	)
	reg("java/lang/Class",
		"getResource("+str+")"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(t.resourceURL(classResource(classOf(a[0].R), GoString(a[1].R)))), nil
		}),
		"getResourceAsStream("+str+")"+is, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			data, ok := t.vm.resource(classResource(classOf(a[0].R), GoString(a[1].R)))
			if !ok {
				return void, nil
			}
			return Ref(t.newByteStream(data)), nil
		}),
	)
}

func (o *Object) nativeURL() (*jurl, bool) {
	if o == nil {
		return nil, false
	}
	u, ok := o.native.(*jurl)
	return u, ok
}
