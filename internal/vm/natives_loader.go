package vm

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// Class loaders. The VM has one class namespace: a class of a name is the
// same class whichever loader asks for it, where a JVM can have one per
// loader. Loaders delegate and define as on a JVM, though:
// ClassLoader.defineClass adds a class to the namespace with its loader
// as its defining loader, which Class.getClassLoader returns, and a
// URLClassLoader finds classes and resources in its URLs. The system
// loader (ClassLoader$App) stands for the whole namespace, and so does a
// loader's null parent, for classes: the classes of a URLClassLoader with
// no parent are found from anywhere.

// classLoader is the state of a ClassLoader the program made.
type classLoader struct {
	obj    *Object
	parent *Object // nil: the bootstrap loader
	name   string  // "" if none

	mu      sync.Mutex
	urls    []*Object // a URLClassLoader's URLs
	entries []loaderEntry
	closed  bool
}

// loaderEntry is a URLClassLoader's URL that names a jar or directory.
type loaderEntry struct {
	path  string // absolute
	dir   bool
	files *classpath.Path
}

// definedClass is a class ClassLoader.defineClass defined.
type definedClass struct {
	data   []byte
	loader *Object
}

// loaderOf returns a loader's state, or nil for the system loader.
func loaderOf(o *Object) *classLoader {
	if o == nil {
		return nil
	}
	l, _ := o.native.(*classLoader)
	return l
}

// binaryToInternal turns java.lang.String into java/lang/String.
func binaryToInternal(name string) string { return strings.ReplaceAll(name, ".", "/") }

// urlLoaderBytes returns a class of a URLClassLoader's URLs, and the loader.
func (vm *VM) urlLoaderBytes(name string) ([]byte, *Object) {
	vm.urlMu.Lock()
	ls := vm.urlLoaders
	vm.urlMu.Unlock()
	for _, l := range ls {
		if data := l.classBytes(name); data != nil {
			return data, l.obj
		}
	}
	return nil, nil
}

func (l *classLoader) classBytes(name string) []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	for _, e := range l.entries {
		if data, err := e.files.Bytes(name); err == nil {
			return data
		}
	}
	return nil
}

// resources returns the URLs of a resource in a URLClassLoader's URLs,
// first only if first.
func (t *Thread) urlResources(l *classLoader, name string, first bool) []*Object {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	name = strings.TrimPrefix(name, "/")
	var us []*Object
	for _, e := range l.entries {
		data, err := e.files.File(name)
		if err != nil || data == nil {
			if !strings.HasSuffix(name, ".class") {
				continue
			}
			if data, err = e.files.Bytes(strings.TrimSuffix(name, ".class")); err != nil {
				continue
			}
		}
		u := &jurl{protocol: "jar", port: -1, file: "file:" + filepath.ToSlash(e.path) + "!/" + name, data: data, resource: true}
		if e.dir {
			u = &jurl{protocol: "file", port: -1, file: filepath.ToSlash(filepath.Join(e.path, name)), data: data, resource: true}
		}
		us = append(us, t.newURL(u))
		if first {
			break
		}
	}
	return us
}

// addURL adds a URL to a URLClassLoader. A URL that isn't a file: or
// jar:file: URL, or names no jar or directory, finds nothing, as on a
// JVM.
func (l *classLoader) addURL(u *Object) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.urls = append(l.urls, u)
	ju, ok := u.nativeURL()
	if !ok {
		return
	}
	var p string
	switch ju.protocol {
	case "file":
		p = ju.path()
	case "jar":
		f, ok := strings.CutPrefix(ju.file, "file:")
		if !ok {
			return
		}
		p, _, _ = strings.Cut(f, "!/")
	default:
		return
	}
	if s, err := url.PathUnescape(p); err == nil {
		p = s
	}
	p = filepath.FromSlash(p)
	fi, err := os.Stat(p)
	if err != nil {
		return
	}
	files, err := classpath.Open("", []string{p})
	if err != nil {
		return
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	l.entries = append(l.entries, loaderEntry{path: p, dir: fi.IsDir(), files: files})
}

func (l *classLoader) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.closed {
		for _, e := range l.entries {
			e.files.Close()
		}
		l.closed = true
	}
}

// loaderName is how messages name a loader.
func loaderName(o *Object) string {
	if l := loaderOf(o); l != nil {
		if l.name != "" {
			return "'" + l.name + "'"
		}
		return o.class.JavaName()
	}
	return "'app'"
}

// loadClassIn is ClassLoader.loadClass(name, false): the class a loader
// has defined, or its parent's, or what its findClass finds.
func (t *Thread) loadClassIn(loader, nameObj *Object) (Value, *Object) {
	if nameObj == nil {
		return void, t.npe("")
	}
	l := loaderOf(loader)
	if l == nil {
		return t.forName(nameObj, false)
	}
	name := GoString(nameObj)
	internal := binaryToInternal(name)
	t.vm.mu.Lock()
	c := t.vm.classes[internal]
	t.vm.mu.Unlock()
	if c != nil && c.loader.Load() == loader {
		return Ref(c.Mirror()), nil
	}
	if p := l.parent; loaderOf(p) != nil {
		v, exc := t.vcall(p, "loadClass", "(Ljava/lang/String;Z)Ljava/lang/Class;", Ref(nameObj), Bool(false))
		if exc == nil {
			return v, nil
		}
		if !exc.class.isA("java/lang/ClassNotFoundException") {
			return void, exc
		}
	} else if !strings.Contains(name, "/") && !strings.HasPrefix(name, "[") {
		c, err := t.vm.Load(internal)
		if err == nil && c.prim == 0 {
			return Ref(c.Mirror()), nil
		}
		if e, ok := err.(*errNoClass); err != nil && (!ok || e.name != internal) {
			return void, t.linkError(err)
		}
	}
	return t.vcall(loader, "findClass", "(Ljava/lang/String;)Ljava/lang/Class;", Ref(nameObj))
}

// forNameIn is Class.forName(name, initialize, loader).
func (t *Thread) forNameIn(nameObj *Object, initialize bool, loader *Object) (Value, *Object) {
	if nameObj == nil {
		return void, t.npe("")
	}
	if loaderOf(loader) == nil || strings.HasPrefix(GoString(nameObj), "[") {
		return t.forName(nameObj, initialize)
	}
	v, exc := t.vcall(loader, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;", Ref(nameObj))
	if exc != nil || v.R == nil {
		if exc == nil {
			exc = t.throwNew("java/lang/ClassNotFoundException", GoString(nameObj))
		}
		return void, exc
	}
	if initialize {
		if exc := t.initClass(classOf(v.R)); exc != nil {
			return void, exc
		}
	}
	return v, nil
}

// defineClass is ClassLoader.defineClass: it adds a class to the VM's,
// defined by loader. A class the VM has already loaded can only be
// defined again with the same bytes, which give the loaded class.
func (t *Thread) defineClass(loader, nameObj *Object, data []byte) (Value, *Object) {
	info, err := cf.Parse(data)
	if err != nil {
		return void, t.throwNew("java/lang/ClassFormatError", err.Error())
	}
	actual := info.Name
	given := actual
	if nameObj != nil {
		given = binaryToInternal(GoString(nameObj))
	}
	if strings.HasPrefix(given, "java/") {
		return void, t.throwNew("java/lang/SecurityException", "Prohibited package name: "+strings.ReplaceAll(packageOf(given), "/", "."))
	}
	if given != actual {
		return void, t.throwNew("java/lang/NoClassDefFoundError", given+" (wrong name: "+actual+")")
	}
	vm := t.vm
	duplicate := func() *Object {
		return t.throwNew("java/lang/LinkageError", "loader "+loaderName(loader)+" attempted duplicate class definition for "+strings.ReplaceAll(actual, "/", ".")+".")
	}
	vm.mu.Lock()
	prev := vm.classes[actual]
	vm.mu.Unlock()
	if prev != nil {
		if old, _, err := vm.classSource(actual); err == nil && bytes.Equal(old, data) && prev.loader.Load() != loader {
			return Ref(prev.Mirror()), nil
		}
		return void, duplicate()
	}
	// The superclass and interfaces come through the loader, as a JVM
	// resolves them.
	if loaderOf(loader) != nil {
		for _, n := range append([]string{info.Super}, info.Interfaces...) {
			if n == "" {
				continue
			}
			if _, err := vm.Load(n); err == nil {
				continue
			}
			if _, exc := t.vcall(loader, "loadClass", "(Ljava/lang/String;Z)Ljava/lang/Class;", t.str(strings.ReplaceAll(n, "/", ".")), Bool(false)); exc != nil {
				if exc.class.isA("java/lang/ClassNotFoundException") {
					return void, t.throwNew("java/lang/NoClassDefFoundError", n)
				}
				return void, exc
			}
		}
	}
	d := &definedClass{data: data, loader: loader}
	if p, loaded := vm.defined.LoadOrStore(actual, d); loaded && !bytes.Equal(p.(*definedClass).data, data) {
		return void, duplicate()
	}
	c, err := vm.Load(actual)
	if err != nil {
		vm.defined.CompareAndDelete(actual, d)
		return void, t.linkError(err)
	}
	return Ref(c.Mirror()), nil
}

// bufferBytes returns a ByteBuffer's remaining bytes and moves its
// position to its limit.
func (t *Thread) bufferBytes(o *Object) ([]byte, *Object) {
	if o == nil {
		return nil, t.npe("")
	}
	b, ok := o.native.(*nbuf)
	if !ok || b.kind != 'B' || b.view || b.str != nil {
		return nil, t.throwNew("java/lang/IllegalArgumentException", "not a ByteBuffer")
	}
	data := bytes.Clone(Bytes(b.arr)[b.off+b.pos : b.off+b.lim])
	b.pos = b.lim
	return data, nil
}

// enumOf returns an Enumeration of urls.
func (t *Thread) enumOf(urls []*Object) *Object {
	return t.vm.newGo("java/util/concurrent/ConcurrentHashMap$Enum", &arrayList{a: urls})
}

// elementsOf drains an Enumeration.
func (t *Thread) elementsOf(e *Object) ([]*Object, *Object) {
	if e == nil {
		return nil, nil
	}
	if l, ok := e.native.(*arrayList); ok && e.class.Name == "java/util/concurrent/ConcurrentHashMap$Enum" {
		return l.a, nil
	}
	var xs []*Object
	for {
		more, exc := t.vcall(e, "hasMoreElements", "()Z")
		if exc != nil {
			return nil, exc
		}
		if !more.Z() {
			return xs, nil
		}
		x, exc := t.vcall(e, "nextElement", "()Ljava/lang/Object;")
		if exc != nil {
			return nil, exc
		}
		xs = append(xs, x.R)
	}
}

// systemResources returns every copy of a resource the VM has.
func (t *Thread) systemResources(name string) []*Object {
	name = strings.TrimPrefix(name, "/")
	var all [][]byte
	if data, ok := t.vm.mem[name]; ok {
		all = append(all, data)
	}
	if t.vm.cp != nil {
		if ds, err := t.vm.cp.FileAll(name); err == nil {
			all = append(all, ds...)
		}
	}
	if len(all) == 0 {
		if data, ok := t.vm.resource(name); ok {
			all = append(all, data)
		}
	}
	var us []*Object
	for _, data := range all {
		us = append(us, t.newURL(&jurl{protocol: "jar", port: -1, file: "file:/kc/classpath!/" + name, data: data, resource: true}))
	}
	return us
}

// protectionDomain and codeSource are the payloads of a ProtectionDomain
// and a CodeSource: kc run checks no permissions.
type protectionDomain struct{ source, perms, loader, principals *Object }

type codeSource struct{ location, certs *Object }

func init() {
	const (
		str    = "Ljava/lang/String;"
		cls    = "Ljava/lang/Class;"
		cl     = "Ljava/lang/ClassLoader;"
		urlD   = "Ljava/net/URL;"
		urls   = "[Ljava/net/URL;"
		enum   = "Ljava/util/Enumeration;"
		is     = "Ljava/io/InputStream;"
		pd     = "Ljava/security/ProtectionDomain;"
		cs     = "Ljava/security/CodeSource;"
		bb     = "Ljava/nio/ByteBuffer;"
		ucl    = "java/net/URLClassLoader"
		perms  = "Ljava/security/PermissionCollection;"
		certsD = "[Ljava/security/cert/Certificate;"
	)
	// newLoader is a ClassLoader constructor: name and parent are the
	// indexes of its arguments, or 0 if it has none (the system loader
	// is the parent then).
	newLoader := func(name, parent, urlsAt int) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			l := &classLoader{obj: a[0].R, parent: t.vm.systemLoader()}
			if parent > 0 {
				l.parent = a[parent].R
			}
			if name > 0 && a[name].R != nil {
				l.name = jstr(a[name])
			}
			if urlsAt > 0 {
				us, _ := a[urlsAt].R.native.([]*Object)
				if a[urlsAt].R == nil {
					return void, t.npe("")
				}
				for _, u := range us {
					if u == nil {
						return void, t.npe("")
					}
					l.addURL(u)
				}
				t.vm.urlMu.Lock()
				t.vm.urlLoaders = append(t.vm.urlLoaders, l)
				t.vm.urlMu.Unlock()
			}
			a[0].R.native = l
			return void, nil
		}
	}
	define := func(name, data, off, n int) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			arr := a[data].R
			if arr == nil {
				return void, t.npe("")
			}
			b := Bytes(arr)
			o, l := int(a[off].I()), int(a[n].I())
			if o < 0 || l < 0 || o+l > len(b) {
				return void, t.throwNew("java/lang/IndexOutOfBoundsException", "")
			}
			var nameObj *Object
			if name > 0 {
				nameObj = a[name].R
			}
			return t.defineClass(a[0].R, nameObj, bytes.Clone(b[o:o+l]))
		}
	}
	defineBuffer := nat(func(t *Thread, a []Value) (Value, *Object) {
		data, exc := t.bufferBytes(a[2].R)
		if exc != nil {
			return void, exc
		}
		return t.defineClass(a[0].R, a[1].R, data)
	})
	void0 := func(t *Thread, a []Value) (Value, *Object) { return void, nil }
	null0 := void0
	resource := func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		l := loaderOf(a[0].R)
		if l == nil {
			return Ref(t.resourceURL(jstr(a[1]))), nil
		}
		if loaderOf(l.parent) != nil {
			v, exc := t.vcall(l.parent, "getResource", "("+str+")"+urlD, a[1])
			if exc != nil || v.R != nil {
				return v, exc
			}
		} else if l.parent != nil {
			if u := t.resourceURL(jstr(a[1])); u != nil {
				return Ref(u), nil
			}
		}
		return t.vcall(a[0].R, "findResource", "("+str+")"+urlD, a[1])
	}
	stream := func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		if loaderOf(a[0].R) == nil {
			data, ok := t.vm.resource(jstr(a[1]))
			if !ok {
				return void, nil
			}
			return Ref(t.newByteStream(data)), nil
		}
		v, exc := t.vcall(a[0].R, "getResource", "("+str+")"+urlD, a[1])
		if exc != nil || v.R == nil {
			return void, exc
		}
		u, ok := v.R.nativeURL()
		if !ok {
			return t.vcall(v.R, "openStream", "()"+is)
		}
		s, exc := t.openURL(u)
		if exc != nil {
			return void, nil // getResourceAsStream gives null for an IOException
		}
		return Ref(s), nil
	}
	resources := func(t *Thread, a []Value) (Value, *Object) {
		if a[1].R == nil {
			return void, t.npe("")
		}
		l := loaderOf(a[0].R)
		if l == nil {
			return Ref(t.enumOf(t.systemResources(jstr(a[1])))), nil
		}
		var all []*Object
		if loaderOf(l.parent) != nil {
			e, exc := t.vcall(l.parent, "getResources", "("+str+")"+enum, a[1])
			if exc != nil {
				return void, exc
			}
			xs, exc := t.elementsOf(e.R)
			if exc != nil {
				return void, exc
			}
			all = append(all, xs...)
		} else if l.parent != nil {
			all = append(all, t.systemResources(jstr(a[1]))...)
		}
		e, exc := t.vcall(a[0].R, "findResources", "("+str+")"+enum, a[1])
		if exc != nil {
			return void, exc
		}
		xs, exc := t.elementsOf(e.R)
		if exc != nil {
			return void, exc
		}
		return Ref(t.enumOf(append(all, xs...))), nil
	}
	system := func(n Native) Native {
		return func(t *Thread, a []Value) (Value, *Object) {
			return n(t, append([]Value{Ref(t.vm.systemLoader())}, a...))
		}
	}
	reg("java/lang/ClassLoader",
		"<init>()V", newLoader(0, 0, 0),
		"<init>("+cl+")V", newLoader(0, 1, 0),
		"<init>("+str+cl+")V", newLoader(1, 2, 0),
		"getSystemClassLoader()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.systemLoader()), nil
		}),
		"getPlatformClassLoader()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.systemLoader()), nil
		}),
		"getParent()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := loaderOf(a[0].R); l != nil {
				return Ref(l.parent), nil
			}
			return void, nil
		}),
		"getName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := loaderOf(a[0].R); l != nil {
				if l.name == "" {
					return void, nil
				}
				return t.str(l.name), nil
			}
			return t.str("app"), nil
		}),
		"loadClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			if loaderOf(a[0].R) == nil {
				return t.forName(a[1].R, false)
			}
			return t.vcall(a[0].R, "loadClass", "("+str+"Z)"+cls, a[1], Bool(false))
		}),
		"loadClass("+str+"Z)"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.loadClassIn(a[0].R, a[1].R)
		}),
		"findClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if loaderOf(a[0].R) == nil {
				return t.forName(a[1].R, false)
			}
			return void, t.throwNew("java/lang/ClassNotFoundException", jstr(a[1]))
		}),
		"findClass("+str+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := t.vcall(a[0].R, "findClass", "("+str+")"+cls, a[2])
			if exc != nil && exc.class.isA("java/lang/ClassNotFoundException") {
				return void, nil
			}
			return v, exc
		}),
		"findLoadedClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, nil
			}
			internal := binaryToInternal(jstr(a[1]))
			t.vm.mu.Lock()
			c := t.vm.classes[internal]
			t.vm.mu.Unlock()
			if c == nil || c.prim != 0 {
				return void, nil
			}
			if l := c.loader.Load(); l == a[0].R || l == nil && loaderOf(a[0].R) == nil {
				return Ref(c.Mirror()), nil
			}
			return void, nil
		}),
		"findSystemClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) { return t.forName(a[1].R, false) }),
		"defineClass([BII)"+cls, define(0, 1, 2, 3),
		"defineClass("+str+"[BII)"+cls, define(1, 2, 3, 4),
		"defineClass("+str+"[BII"+pd+")"+cls, define(1, 2, 3, 4),
		"defineClass("+str+bb+pd+")"+cls, defineBuffer,
		"resolveClass("+cls+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, nil
		}),
		"getClassLoadingLock("+str+")Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) { return a[0], nil }),
		"registerAsParallelCapable()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"isRegisteredAsParallelCapable()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"setSigners("+cls+"[Ljava/lang/Object;)V", nat(void0),
		"findLibrary("+str+")"+str, nat(null0),
		"findResource("+str+")"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if loaderOf(a[0].R) == nil && a[1].R != nil {
				return Ref(t.resourceURL(jstr(a[1]))), nil
			}
			return void, nil
		}),
		"findResource("+str+str+")"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.vcall(a[0].R, "findResource", "("+str+")"+urlD, a[2])
		}),
		"findResources("+str+")"+enum, nat(func(t *Thread, a []Value) (Value, *Object) {
			if loaderOf(a[0].R) == nil && a[1].R != nil {
				return Ref(t.enumOf(t.systemResources(jstr(a[1])))), nil
			}
			return Ref(t.enumOf(nil)), nil
		}),
		"getResource("+str+")"+urlD, nat(resource),
		"getResourceAsStream("+str+")"+is, nat(stream),
		"getResources("+str+")"+enum, nat(resources),
		"resources("+str+")Ljava/util/stream/Stream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			e, exc := t.vcall(a[0].R, "getResources", "("+str+")"+enum, a[1])
			if exc != nil {
				return void, exc
			}
			xs, exc := t.elementsOf(e.R)
			if exc != nil {
				return void, exc
			}
			return t.vcall(t.newFixedList(xs, true), "stream", "()Ljava/util/stream/Stream;")
		}),
		"getSystemResource("+str+")"+urlD, system(resource),
		"getSystemResourceAsStream("+str+")"+is, system(stream),
		"getSystemResources("+str+")"+enum, system(resources),
		"setDefaultAssertionStatus(Z)V", nat(void0),
		"setPackageAssertionStatus("+str+"Z)V", nat(void0),
		"setClassAssertionStatus("+str+"Z)V", nat(void0),
		"clearAssertionStatus()V", nat(void0),
	)
	defGoClass("java/lang/ClassLoader$App", "java/lang/ClassLoader", nil)

	reg("java/security/SecureClassLoader",
		"<init>()V", newLoader(0, 0, 0),
		"<init>("+cl+")V", newLoader(0, 1, 0),
		"<init>("+str+cl+")V", newLoader(1, 2, 0),
		"defineClass("+str+"[BII"+cs+")"+cls, define(1, 2, 3, 4),
		"defineClass("+str+bb+cs+")"+cls, defineBuffer,
		"getPermissions("+cs+")"+perms, nat(null0),
	)

	urlLoaderOf := func(t *Thread, o *Object) (*classLoader, *Object) {
		l := loaderOf(o)
		if l == nil {
			return nil, t.throwNew("java/lang/IllegalStateException", "not a URLClassLoader")
		}
		return l, nil
	}
	newURLLoader := func(t *Thread, us *Object, parent *Object) (Value, *Object) {
		o := t.vm.alloc(t.vm.mustLoad(ucl))
		if _, exc := newLoader(0, 2, 1)(t, []Value{Ref(o), Ref(us), Ref(parent)}); exc != nil {
			return void, exc
		}
		return Ref(o), nil
	}
	reg(ucl,
		"<init>("+urls+cl+")V", newLoader(0, 2, 1),
		"<init>("+urls+")V", newLoader(0, 0, 1),
		"<init>("+str+urls+cl+")V", newLoader(1, 3, 2),
		"newInstance("+urls+cl+")L"+ucl+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newURLLoader(t, a[0].R, a[1].R)
		}),
		"newInstance("+urls+")L"+ucl+";", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newURLLoader(t, a[0].R, t.vm.systemLoader())
		}),
		"getURLs()"+urls, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, exc := urlLoaderOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			l.mu.Lock()
			us := append([]*Object(nil), l.urls...)
			l.mu.Unlock()
			return Ref(t.vm.NewObjectArray("java/net/URL", us)), nil
		}),
		"addURL("+urlD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			l, exc := urlLoaderOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R != nil {
				l.addURL(a[1].R)
			}
			return void, nil
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if l := loaderOf(a[0].R); l != nil {
				l.close()
			}
			return void, nil
		}),
		"findClass("+str+")"+cls, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			l, exc := urlLoaderOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			name := jstr(a[1])
			if data := l.classBytes(binaryToInternal(name)); data != nil && !strings.Contains(name, "/") {
				return t.defineClass(a[0].R, a[1].R, data)
			}
			return void, t.throwNew("java/lang/ClassNotFoundException", name)
		}),
		"findResource("+str+")"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, exc := urlLoaderOf(t, a[0].R)
			if exc != nil || a[1].R == nil {
				return void, exc
			}
			if us := t.urlResources(l, jstr(a[1]), true); len(us) > 0 {
				return Ref(us[0]), nil
			}
			return void, nil
		}),
		"findResources("+str+")"+enum, nat(func(t *Thread, a []Value) (Value, *Object) {
			l, exc := urlLoaderOf(t, a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(t.enumOf(t.urlResources(l, jstr(a[1]), false))), nil
		}),
		"getResourceAsStream("+str+")"+is, nat(stream),
		"definePackage("+str+"Ljava/util/jar/Manifest;"+urlD+")Ljava/lang/Package;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Ref(t.pkgOf(jstr(a[1]))), nil
		}),
		"getPermissions("+cs+")"+perms, nat(null0),
	)

	// Classes and threads.
	reg("java/lang/Class",
		"getClassLoader()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := classOf(a[0].R)
			for c.IsArray() {
				c = c.Elem
			}
			if c.prim != 0 || t.vm.base[c.Name] != nil {
				return void, nil // the bootstrap loader
			}
			if l := c.loader.Load(); l != nil {
				return Ref(l), nil
			}
			return Ref(t.vm.systemLoader()), nil
		}),
		"getProtectionDomain()"+pd, nat(func(t *Thread, a []Value) (Value, *Object) {
			c := classOf(a[0].R)
			o := t.vm.alloc(t.vm.mustLoad("java/security/ProtectionDomain"))
			p := &protectionDomain{}
			if c.prim == 0 && !c.IsArray() && t.vm.base[c.Name] == nil {
				p.loader = t.vm.systemLoader()
				if l := c.loader.Load(); l != nil {
					p.loader = l
				}
			}
			o.native = p
			return Ref(o), nil
		}),
	)
	reg("java/lang/Thread",
		"getContextClassLoader()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) {
			if s, ok := a[0].R.native.(*threadState); ok && s.ctxSet {
				return Ref(s.ctxLoader), nil
			}
			return Ref(t.vm.systemLoader()), nil
		}),
		"setContextClassLoader("+cl+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if s, ok := a[0].R.native.(*threadState); ok {
				s.ctxLoader, s.ctxSet = a[1].R, true
			}
			return void, nil
		}),
	)

	// ProtectionDomain and CodeSource hold what they're given.
	pdOf := func(o *Object) *protectionDomain {
		p, _ := o.native.(*protectionDomain)
		if p == nil {
			p = &protectionDomain{}
		}
		return p
	}
	csOf := func(o *Object) *codeSource {
		c, _ := o.native.(*codeSource)
		if c == nil {
			c = &codeSource{}
		}
		return c
	}
	reg("java/security/ProtectionDomain",
		"<init>("+cs+perms+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &protectionDomain{source: a[1].R, perms: a[2].R}
			return void, nil
		}),
		"<init>("+cs+perms+cl+"[Ljava/security/Principal;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &protectionDomain{source: a[1].R, perms: a[2].R, loader: a[3].R, principals: a[4].R}
			return void, nil
		}),
		"getCodeSource()"+cs, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pdOf(a[0].R).source), nil }),
		"getClassLoader()"+cl, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pdOf(a[0].R).loader), nil }),
		"getPermissions()"+perms, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(pdOf(a[0].R).perms), nil }),
		"getPrincipals()[Ljava/security/Principal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var ps []*Object
			if p := pdOf(a[0].R).principals; p != nil {
				ps, _ = p.native.([]*Object)
			}
			return Ref(t.vm.NewObjectArray("java/security/Principal", append([]*Object(nil), ps...))), nil
		}),
		"staticPermissionsOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := pdOf(a[0].R)
			src := "null"
			if p.source != nil {
				v, exc := t.vcall(p.source, "toString", "()"+str)
				if exc != nil {
					return void, exc
				}
				src = jstr(v)
			}
			return t.str("ProtectionDomain  " + src + "\n " + loaderDesc(p.loader) + "\n <no principals>\n null\n"), nil
		}),
	)
	locString := func(c *codeSource) string {
		if u, ok := c.location.nativeURL(); ok {
			return u.String()
		}
		return "null"
	}
	reg("java/security/CodeSource",
		"<init>("+urlD+certsD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native = &codeSource{location: a[1].R, certs: a[2].R}
			return void, nil
		}),
		"getLocation()"+urlD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(csOf(a[0].R).location), nil }),
		"getCertificates()"+certsD, nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			c := csOf(a[0].R)
			if c.location == nil {
				return Int(0), nil
			}
			return t.vcall(c.location, "hashCode", "()I")
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == a[1].R {
				return Bool(true), nil
			}
			o, ok := a[1].R.nativeOf().(*codeSource)
			if !ok {
				return Bool(false), nil
			}
			return Bool(locString(csOf(a[0].R)) == locString(o)), nil
		}),
		"implies("+cs+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return Bool(false), nil
			}
			c, o := csOf(a[0].R), csOf(a[1].R)
			if c.location == nil {
				return Bool(true), nil
			}
			return Bool(locString(c) == locString(o)), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("(" + locString(csOf(a[0].R)) + " <no signer certificates>)"), nil
		}),
	)
	reg("java/util/jar/JarEntry", "getCertificates()"+certsD, nat(null0))
	reg("java/util/Collections", "list("+enum+")Ljava/util/ArrayList;", nat(func(t *Thread, a []Value) (Value, *Object) {
		if a[0].R == nil {
			return void, t.npe("")
		}
		xs, exc := t.elementsOf(a[0].R)
		if exc != nil {
			return void, exc
		}
		return Ref(t.newArrayList(append([]*Object(nil), xs...))), nil
	}))
}

// loaderDesc is how ProtectionDomain.toString names a loader.
func loaderDesc(o *Object) string {
	if o == nil {
		return "null"
	}
	return o.class.JavaName()
}

// nativeOf returns an object's payload, or nil for null.
func (o *Object) nativeOf() any {
	if o == nil {
		return nil
	}
	return o.native
}
