package vm

import (
	"io/fs"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// The jrt:/ file system of a JDK's module image, which
// FileSystems.newFileSystem(URI.create("jrt:/"), {"java.home": dir})
// opens: read-only, served by internal/classpath's jimage reader, so
// nothing of the JDK runs. Its paths share the default file system's
// path algebra (unixPathMethods) and Files' natives check for them.

const (
	jrtPathImpl = "jdk/internal/jrtfs/JrtPath"
	jrtFSImpl   = "jdk/internal/jrtfs/JrtFileSystem"
)

// jrtFS is a jrt file system's payload.
type jrtFS struct {
	r   *classpath.JRT
	obj *Object
}

func (t *Thread) newJrtPath(f *jrtFS, s string) *Object {
	return t.vm.newGo(jrtPathImpl, &upath{s: s, jrt: f})
}

// jrtOf returns the file system and string of a jrt path, or nil.
func jrtOf(v Value) (*jrtFS, string) {
	if v.R == nil {
		return nil, ""
	}
	if p, ok := v.R.native.(*upath); ok && p.jrt != nil {
		return p.jrt, p.s
	}
	return nil, ""
}

// jrtAbs is a jrt path made absolute.
func jrtAbs(s string) string {
	if !strings.HasPrefix(s, "/") {
		return resolveNames("/", s)
	}
	return normalizeNames(s)
}

func (t *Thread) jrtNoFile(p string) *Object {
	return t.fsException("java/nio/file/NoSuchFileException", p, "", "")
}

// openJRT returns the image of the JDK at home, opened once per VM.
func (t *Thread) openJRT(home string) (*classpath.JRT, *Object) {
	t.vm.ioMu.Lock()
	defer t.vm.ioMu.Unlock()
	if r := t.vm.jrtImages[home]; r != nil {
		return r, nil
	}
	r, err := classpath.OpenJRT(home)
	if err != nil {
		return nil, t.throwNew("java/io/IOException", "kc run: can't open the JDK image of "+home+": "+err.Error())
	}
	if t.vm.jrtImages == nil {
		t.vm.jrtImages = map[string]*classpath.JRT{}
	}
	t.vm.jrtImages[home] = r
	return r, nil
}

func init() {
	const (
		files   = "java/nio/file/Files."
		linkA   = "[Ljava/nio/file/LinkOption;"
		openA   = "[Ljava/nio/file/OpenOption;"
		str     = "Ljava/lang/String;"
		obj     = "Ljava/lang/Object;"
		streamD = "Ljava/util/stream/Stream;"
	)
	fsOf := func(a []Value) *jrtFS { return a[0].R.native.(*upath).jrt }

	// Paths: the default file system's methods, their paths made jrt
	// paths, and the methods that differ.
	var methods []any
	for i := 0; i < len(unixPathMethods); i += 2 {
		n := unixPathMethods[i+1].(Native)
		methods = append(methods, unixPathMethods[i], Native(func(t *Thread, a []Value) (Value, *Object) {
			v, exc := n(t, a)
			if exc == nil && v.R != nil && v.R.class.Name == pathImpl {
				v = Ref(t.newJrtPath(fsOf(a), v.R.native.(*upath).s))
			}
			return v, exc
		}))
	}
	methods = append(methods,
		"getFileSystem()Ljava/nio/file/FileSystem;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fsOf(a).obj), nil }),
		"toFile()Ljava/io/File;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"toAbsolutePath()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, s := jrtOf(a[0])
			return Ref(t.newJrtPath(f, jrtAbs(s))), nil
		}),
		"toRealPath("+linkA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			f, s := jrtOf(a[0])
			p := jrtAbs(s)
			if _, _, ok := f.r.Stat(p); !ok {
				return void, t.jrtNoFile(s)
			}
			return Ref(t.newJrtPath(f, p)), nil
		}),
		"toUri()Ljava/net/URI;", nat(func(t *Thread, a []Value) (Value, *Object) {
			_, s := jrtOf(a[0])
			p := strings.TrimPrefix(jrtAbs(s), "/modules")
			if p == "" {
				p = "/"
			}
			u, exc := t.construct("java/net/URI", "("+str+")V", t.str("jrt:"+p))
			return Ref(u), exc
		}),
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, s := jrtOf(a[0])
			var xs []*Object
			if s != "/" {
				for _, n := range pathNames(s) {
					xs = append(xs, t.newJrtPath(f, n))
				}
			}
			return t.vcall(t.newFixedList(xs, true), "iterator", "()Ljava/util/Iterator;")
		}),
	)
	defGoClass(jrtPathImpl, "", []string{"java/nio/file/Path"}, methods...)

	defGoClass(jrtFSImpl, "java/nio/file/FileSystem", nil,
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"isOpen()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"isReadOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"getSeparator()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("/"), nil }),
		"getRootDirectories()Ljava/lang/Iterable;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newFixedList([]*Object{t.newJrtPath(a[0].R.native.(*jrtFS), "/")}, true)), nil
		}),
		"supportedFileAttributeViews()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.newColl("java/util/HashSet", []*Object{t.vm.NewString("basic"), t.vm.NewString("jrt")})
			return Ref(o), exc
		}),
		"getPath("+str+"[Ljava/lang/String;)"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			parts := []string{GoString(a[1].R)}
			if a[2].R != nil {
				for _, m := range a[2].R.native.([]*Object) {
					if m == nil {
						return void, t.npe("")
					}
					parts = append(parts, GoString(m))
				}
			}
			var nonEmpty []string
			for _, p := range parts {
				if p != "" {
					nonEmpty = append(nonEmpty, p)
				}
			}
			s, exc := t.parsePath(strings.Join(nonEmpty, "/"))
			if exc != nil {
				return void, exc
			}
			return Ref(t.newJrtPath(a[0].R.native.(*jrtFS), s)), nil
		}),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("jrt:/"), nil }),
	)

	// FileSystems.newFileSystem of a jrt: URI.
	for _, d := range []string{"(Ljava/net/URI;Ljava/util/Map;)", "(Ljava/net/URI;Ljava/util/Map;Ljava/lang/ClassLoader;)"} {
		key := "java/nio/file/FileSystems.newFileSystem" + d + "Ljava/nio/file/FileSystem;"
		other := natives[key]
		natives[key] = Native(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			s, exc := t.vcall(a[0].R, "getScheme", "()"+str)
			if exc != nil {
				return void, exc
			}
			if !strings.EqualFold(jstr(s), "jrt") || a[1].R == nil {
				return other(t, a)
			}
			home, exc := t.vcall(a[1].R, "get", "("+obj+")"+obj, t.str("java.home"))
			if exc != nil {
				return void, exc
			}
			if home.R == nil || classpath.IsRuntimeHome(GoString(home.R)) {
				// The running JDK's image: kc run has none.
				return other(t, a)
			}
			r, exc := t.openJRT(GoString(home.R))
			if exc != nil {
				return void, exc
			}
			f := &jrtFS{r: r}
			f.obj = t.vm.newGo(jrtFSImpl, f)
			return Ref(f.obj), nil
		})
	}

	// Files' natives over jrt paths.
	wrap := func(desc string, f func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object)) {
		key := files + desc
		other := natives[key]
		if other == nil {
			panic("natives_nfile_jrt: no native " + key)
		}
		natives[key] = Native(func(t *Thread, a []Value) (Value, *Object) {
			if fsys, s := jrtOf(a[0]); fsys != nil {
				return f(t, fsys, jrtAbs(s), a)
			}
			return other(t, a)
		})
	}
	stat := func(fsys *jrtFS, p string) (bool, int64, bool) { return fsys.r.Stat(p) }
	wrap("exists("+pathD+linkA+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		_, _, ok := stat(fsys, p)
		return Bool(ok), nil
	})
	wrap("notExists("+pathD+linkA+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		_, _, ok := stat(fsys, p)
		return Bool(!ok), nil
	})
	wrap("isReadable("+pathD+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		_, _, ok := stat(fsys, p)
		return Bool(ok), nil
	})
	wrap("isDirectory("+pathD+linkA+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		dir, _, ok := stat(fsys, p)
		return Bool(ok && dir), nil
	})
	wrap("isRegularFile("+pathD+linkA+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		dir, _, ok := stat(fsys, p)
		return Bool(ok && !dir), nil
	})
	wrap("isSymbolicLink("+pathD+")Z", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		return Bool(false), nil
	})
	wrap("size("+pathD+")J", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		_, n, ok := stat(fsys, p)
		if !ok {
			return void, t.jrtNoFile(p)
		}
		return Long(n), nil
	})
	wrap("getLastModifiedTime("+pathD+linkA+")"+fileTimeD, func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		if _, _, ok := stat(fsys, p); !ok {
			return void, t.jrtNoFile(p)
		}
		return Ref(t.newFileTime(fsys.r.ModTime.UnixNano(), "NANOSECONDS")), nil
	})
	wrap("readAttributes("+pathD+"Ljava/lang/Class;"+linkA+")Ljava/nio/file/attribute/BasicFileAttributes;", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		dir, n, ok := stat(fsys, p)
		if !ok {
			return void, t.jrtNoFile(p)
		}
		mod := fsys.r.ModTime.UnixNano()
		at := &fileAttrs{mod: mod, acc: mod, ctime: mod, size: n, mode: 0o444}
		if dir {
			at.mode = fs.ModeDir | 0o555
		}
		return Ref(t.newAttrs(at)), nil
	})
	read := func(t *Thread, fsys *jrtFS, p string) ([]byte, *Object) {
		dir, _, ok := stat(fsys, p)
		if !ok {
			return nil, t.jrtNoFile(p)
		}
		if dir {
			return nil, t.fsException("java/io/IOException", p, "", "Is a directory")
		}
		b, err := fsys.r.Read(p)
		if err != nil {
			return nil, t.throwNew("java/io/IOException", p+": "+err.Error())
		}
		return b, nil
	}
	wrap("readAllBytes("+pathD+")[B", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		b, exc := read(t, fsys, p)
		if exc != nil {
			return void, exc
		}
		return Ref(t.vm.NewBytes(b)), nil
	})
	wrap("newInputStream("+pathD+openA+")Ljava/io/InputStream;", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		b, exc := read(t, fsys, p)
		if exc != nil {
			return void, exc
		}
		return Ref(t.newByteStream(b)), nil
	})
	children := func(t *Thread, fsys *jrtFS, p string) ([]*Object, *Object) {
		names, ok := fsys.r.List(p)
		if !ok {
			if _, _, ok := stat(fsys, p); ok {
				if dir, _, _ := stat(fsys, p); dir {
					// A /packages/<package>/<module> link: its module.
					names, _ = fsys.r.List("/modules/" + p[strings.LastIndexByte(p, '/')+1:])
				} else {
					return nil, t.fsException("java/nio/file/NotDirectoryException", p, "", "")
				}
			} else {
				return nil, t.jrtNoFile(p)
			}
		}
		xs := make([]*Object, len(names))
		for i, n := range names {
			xs[i] = t.newJrtPath(fsys, resolveNames(p, n))
		}
		return xs, nil
	}
	wrap("newDirectoryStream("+pathD+")Ljava/nio/file/DirectoryStream;", func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		xs, exc := children(t, fsys, p)
		if exc != nil {
			return void, exc
		}
		return Ref(t.vm.newGo(dirsImpl, &dirStream{paths: xs})), nil
	})
	wrap("list("+pathD+")"+streamD, func(t *Thread, fsys *jrtFS, p string, a []Value) (Value, *Object) {
		xs, exc := children(t, fsys, p)
		if exc != nil {
			return void, exc
		}
		return t.streamOfObjects(xs)
	})
}
