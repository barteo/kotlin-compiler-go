package vm

import (
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// java.io's files: File, whose payload is its path, and the file
// streams, whose payload is an *os.File. The streams of FileDescriptor
// in, out and err are the VM's System.in, out and err.

type jfile struct{ path string }

// fileStream is the payload of a FileInputStream, FileOutputStream or
// RandomAccessFile.
type fileStream struct {
	f      *os.File
	std    int // stdIn, stdOut or stdErr, or noStd
	fd     *Object
	closed bool
	ch     *Object // getChannel's FileChannel
}

// fdesc is the payload of a FileDescriptor.
type fdesc struct {
	s   *fileStream
	std int
}

const (
	noStd = iota
	stdIn
	stdOut
	stdErr
)

// filePathOf returns a File's path.
func filePathOf(o *Object) string {
	if f, ok := o.native.(*jfile); ok {
		return f.path
	}
	return ""
}

// normalizePath is UnixFileSystem.normalize: no repeated or trailing
// separators.
func normalizePath(p string) string {
	var b strings.Builder
	prev := byte(0)
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c == '/' && prev == '/' {
			continue
		}
		b.WriteByte(c)
		prev = c
	}
	s := b.String()
	if len(s) > 1 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return s
}

// resolvePath is File(parent, child)'s path.
func resolvePath(parent, child string) string {
	child = normalizePath(child)
	if parent == "" {
		return normalizePath("/" + child)
	}
	parent = normalizePath(parent)
	if child == "" {
		return parent
	}
	if parent == "/" {
		return normalizePath("/" + child)
	}
	return normalizePath(parent + "/" + strings.TrimPrefix(child, "/"))
}

func absPath(p string) string {
	if strings.HasPrefix(p, "/") {
		return p
	}
	wd, err := os.Getwd()
	if err != nil {
		wd = "/"
	}
	if p == "" {
		return wd
	}
	return resolvePath(wd, p)
}

func parentPath(p string) (string, bool) {
	prefix := 0
	if strings.HasPrefix(p, "/") {
		prefix = 1
	}
	i := strings.LastIndexByte(p, '/')
	if i < prefix {
		if prefix > 0 && len(p) > prefix {
			return p[:prefix], true
		}
		return "", false
	}
	return p[:i], true
}

func (t *Thread) newFile(path string) *Object {
	o := t.vm.alloc(t.vm.mustLoad("java/io/File"))
	o.native = &jfile{path: path}
	return o
}

// fileErr is the FileNotFoundException of opening a file.
func (t *Thread) fileErr(path string, err error) *Object {
	reason := "No such file or directory"
	var errno syscall.Errno
	switch {
	case errors.Is(err, syscall.EISDIR):
		reason = "Is a directory"
	case errors.Is(err, fs.ErrPermission):
		reason = "Permission denied"
	case errors.As(err, &errno) && !errors.Is(err, fs.ErrNotExist):
		reason = errno.Error()
		if reason != "" {
			reason = strings.ToUpper(reason[:1]) + reason[1:]
		}
	}
	return t.throwNew("java/io/FileNotFoundException", path+" ("+reason+")")
}

func (t *Thread) openFile(path string, flag int) (*os.File, *Object) {
	f, err := os.OpenFile(path, flag, 0o666)
	if err != nil {
		return nil, t.fileErr(path, err)
	}
	if st, err := f.Stat(); err == nil && st.IsDir() {
		f.Close()
		return nil, t.fileErr(path, syscall.EISDIR)
	}
	return f, nil
}

// openFileOut returns a FileOutputStream of a path.
func (t *Thread) openFileOut(path string, append bool) (*Object, *Object) {
	flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if append {
		flag = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}
	f, exc := t.openFile(path, flag)
	if exc != nil {
		return nil, exc
	}
	o := t.vm.alloc(t.vm.mustLoad("java/io/FileOutputStream"))
	o.native = &fileStream{f: f}
	return o, nil
}

// openFileIn returns a FileInputStream of a path.
func (t *Thread) openFileIn(path string) (*Object, *Object) {
	f, exc := t.openFile(path, os.O_RDONLY)
	if exc != nil {
		return nil, exc
	}
	o := t.vm.alloc(t.vm.mustLoad("java/io/FileInputStream"))
	o.native = &fileStream{f: f}
	return o, nil
}

func (s *fileStream) read(vm *VM, b []byte) (int, error) {
	if s.std == stdIn {
		return vm.stdin.Read(b)
	}
	return s.f.Read(b)
}

func (s *fileStream) write(vm *VM, b []byte) error {
	switch s.std {
	case stdOut:
		vm.outMu.Lock()
		vm.stdout.Write(b)
		vm.outMu.Unlock()
		return nil
	case stdErr:
		vm.writeErr(string(b))
		return nil
	}
	_, err := s.f.Write(b)
	return err
}

func (t *Thread) streamOf(o *Object) (*fileStream, *Object) {
	s, _ := o.native.(*fileStream)
	if s == nil || s.closed {
		return nil, t.streamClosed()
	}
	return s, nil
}

// ioFail is the IOException of a failed read or write.
func (t *Thread) ioFail(err error) *Object {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	msg := err.Error()
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	return t.ioErr(msg)
}

func (t *Thread) fdOf(o *Object, s *fileStream) *Object {
	if s.fd == nil {
		fd := t.vm.alloc(t.vm.mustLoad("java/io/FileDescriptor"))
		fd.native = &fdesc{s: s, std: s.std}
		s.fd = fd
	}
	return s.fd
}

// deleteFiles deletes the files of File.deleteOnExit.
func (vm *VM) deleteFiles() {
	vm.ioMu.Lock()
	files := vm.deleteOnExit
	vm.deleteOnExit = nil
	vm.ioMu.Unlock()
	for i := len(files) - 1; i >= 0; i-- {
		os.Remove(files[i])
	}
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const (
		fileC = "java/io/File"
		fileD = "Ljava/io/File;"
		str   = "Ljava/lang/String;"
	)
	path := func(a []Value) string { return filePathOf(a[0].R) }
	stat := func(a []Value) (fs.FileInfo, bool) {
		st, err := os.Stat(path(a))
		return st, err == nil
	}
	pred := func(f func(st fs.FileInfo) bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			st, ok := stat(a)
			return Bool(ok && f(st)), nil
		})
	}
	access := func(mode uint32) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			return Bool(syscall.Access(absPath(path(a)), mode) == nil), nil
		})
	}
	setPerm := func(bits fs.FileMode) func(t *Thread, a []Value, on, ownerOnly bool) (Value, *Object) {
		return func(t *Thread, a []Value, on, ownerOnly bool) (Value, *Object) {
			st, ok := stat(a)
			if !ok {
				return Bool(false), nil
			}
			b := bits
			if ownerOnly {
				b &= 0o700
			}
			m := st.Mode().Perm()
			if on {
				m |= b
			} else {
				m &^= b
			}
			return Bool(os.Chmod(path(a), m) == nil), nil
		}
	}
	setters := func(name string, bits fs.FileMode) []any {
		f := setPerm(bits)
		return []any{
			name + "(ZZ)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return f(t, a, a[1].Z(), a[2].Z()) }),
			name + "(Z)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return f(t, a, a[1].Z(), true) }),
		}
	}
	names := func(a []Value) ([]string, bool) {
		es, err := os.ReadDir(path(a))
		if err != nil {
			return nil, false
		}
		ns := make([]string, len(es))
		for i, e := range es {
			ns[i] = e.Name()
		}
		return ns, true
	}
	child := func(a []Value, n string) string { return resolvePath(path(a), n) }
	reg(fileC,
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			a[0].R.native = &jfile{path: normalizePath(jstr(a[1]))}
			return void, nil
		}),
		"<init>("+str+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			p := normalizePath(jstr(a[2]))
			if a[1].R != nil {
				p = resolvePath(jstr(a[1]), jstr(a[2]))
			}
			a[0].R.native = &jfile{path: p}
			return void, nil
		}),
		"<init>("+fileD+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			p := normalizePath(jstr(a[2]))
			if a[1].R != nil {
				p = resolvePath(filePathOf(a[1].R), jstr(a[2]))
			}
			a[0].R.native = &jfile{path: p}
			return void, nil
		}),
		"getName()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := path(a)
			return t.str(p[strings.LastIndexByte(p, '/')+1:]), nil
		}),
		"getParent()"+str, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p, ok := parentPath(path(a)); ok {
				return t.str(p), nil
			}
			return Ref(nil), nil
		}),
		"getParentFile()"+fileD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if p, ok := parentPath(path(a)); ok {
				return Ref(t.newFile(p)), nil
			}
			return Ref(nil), nil
		}),
		"getPath()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(path(a)), nil }),
		"toString()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(path(a)), nil }),
		"isAbsolute()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(strings.HasPrefix(path(a), "/")), nil }),
		"getAbsolutePath()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(absPath(path(a))), nil }),
		"getAbsoluteFile()"+fileD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newFile(absPath(path(a)))), nil }),
		"getCanonicalPath()"+str, nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(canonicalPath(path(a))), nil }),
		"getCanonicalFile()"+fileD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newFile(canonicalPath(path(a)))), nil }),
		"canRead()Z", access(4),
		"canWrite()Z", access(2),
		"canExecute()Z", access(1),
		"exists()Z", pred(func(fs.FileInfo) bool { return true }),
		"isDirectory()Z", pred(func(st fs.FileInfo) bool { return st.IsDir() }),
		"isFile()Z", pred(func(st fs.FileInfo) bool { return st.Mode().IsRegular() }),
		"isHidden()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			p := path(a)
			return Bool(strings.HasPrefix(p[strings.LastIndexByte(p, '/')+1:], ".")), nil
		}),
		"lastModified()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if st, ok := stat(a); ok {
				return Long(st.ModTime().UnixMilli()), nil
			}
			return Long(0), nil
		}),
		"length()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if st, ok := stat(a); ok {
				return Long(st.Size()), nil
			}
			return Long(0), nil
		}),
		"createNewFile()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, err := os.OpenFile(path(a), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
			if err != nil {
				if errors.Is(err, fs.ErrExist) {
					return Bool(false), nil
				}
				return void, t.ioFail(err)
			}
			f.Close()
			return Bool(true), nil
		}),
		"delete()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(os.Remove(path(a)) == nil), nil }),
		"deleteOnExit()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			t.vm.ioMu.Lock()
			t.vm.deleteOnExit = append(t.vm.deleteOnExit, absPath(path(a)))
			t.vm.ioMu.Unlock()
			return void, nil
		}),
		"list()[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, ok := names(a)
			if !ok {
				return Ref(nil), nil
			}
			os := make([]*Object, len(ns))
			for i, n := range ns {
				os[i] = t.vm.NewString(n)
			}
			return Ref(t.vm.NewObjectArray("java/lang/String", os)), nil
		}),
		"list(Ljava/io/FilenameFilter;)[Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, ok := names(a)
			if !ok {
				return Ref(nil), nil
			}
			var os []*Object
			for _, n := range ns {
				s := t.vm.NewString(n)
				if a[1].R != nil {
					v, exc := t.vcall(a[1].R, "accept", "("+fileD+str+")Z", a[0], Ref(s))
					if exc != nil {
						return void, exc
					}
					if !v.Z() {
						continue
					}
				}
				os = append(os, s)
			}
			return Ref(t.vm.NewObjectArray("java/lang/String", os)), nil
		}),
		"listFiles()[Ljava/io/File;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, ok := names(a)
			if !ok {
				return Ref(nil), nil
			}
			fs := make([]*Object, len(ns))
			for i, n := range ns {
				fs[i] = t.newFile(child(a, n))
			}
			return Ref(t.vm.NewObjectArray(fileC, fs)), nil
		}),
		"listFiles(Ljava/io/FilenameFilter;)[Ljava/io/File;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, ok := names(a)
			if !ok {
				return Ref(nil), nil
			}
			var fs []*Object
			for _, n := range ns {
				if a[1].R != nil {
					v, exc := t.vcall(a[1].R, "accept", "("+fileD+str+")Z", a[0], t.str(n))
					if exc != nil {
						return void, exc
					}
					if !v.Z() {
						continue
					}
				}
				fs = append(fs, t.newFile(child(a, n)))
			}
			return Ref(t.vm.NewObjectArray(fileC, fs)), nil
		}),
		"listFiles(Ljava/io/FileFilter;)[Ljava/io/File;", nat(func(t *Thread, a []Value) (Value, *Object) {
			ns, ok := names(a)
			if !ok {
				return Ref(nil), nil
			}
			var fs []*Object
			for _, n := range ns {
				f := t.newFile(child(a, n))
				if a[1].R != nil {
					v, exc := t.vcall(a[1].R, "accept", "("+fileD+")Z", Ref(f))
					if exc != nil {
						return void, exc
					}
					if !v.Z() {
						continue
					}
				}
				fs = append(fs, f)
			}
			return Ref(t.vm.NewObjectArray(fileC, fs)), nil
		}),
		"mkdir()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(os.Mkdir(path(a), 0o777) == nil), nil }),
		"mkdirs()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if _, ok := stat(a); ok {
				return Bool(false), nil
			}
			return Bool(os.MkdirAll(path(a), 0o777) == nil), nil
		}),
		"renameTo("+fileD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Bool(os.Rename(path(a), filePathOf(a[1].R)) == nil), nil
		}),
		"setLastModified(J)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].J() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Negative time")
			}
			m := time.UnixMilli(a[1].J())
			return Bool(os.Chtimes(path(a), m, m) == nil), nil
		}),
		"setReadOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			st, ok := stat(a)
			return Bool(ok && os.Chmod(path(a), st.Mode().Perm()&^0o222) == nil), nil
		}),
		"listRoots()[Ljava/io/File;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray(fileC, []*Object{t.newFile("/")})), nil
		}),
		"getTotalSpace()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(diskSpace(path(a), 0)), nil }),
		"getFreeSpace()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(diskSpace(path(a), 1)), nil }),
		"getUsableSpace()J", nat(func(t *Thread, a []Value) (Value, *Object) { return Long(diskSpace(path(a), 2)), nil }),
		"createTempFile("+str+str+")"+fileD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.tempFile(a[0].R, a[1].R, nil)
		}),
		"createTempFile("+str+str+fileD+")"+fileD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.tempFile(a[0].R, a[1].R, a[2].R)
		}),
		"compareTo("+fileD+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(compareChars(toUTF16(path(a)), toUTF16(filePathOf(a[1].R)))), nil
		}),
		"compareTo(Ljava/lang/Object;)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return Int(compareChars(toUTF16(path(a)), toUTF16(filePathOf(a[1].R)))), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, ok := a[1].R.nativeOrNil().(*jfile)
			return Bool(ok && f.path == path(a)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(stringHash(toUTF16(path(a))) ^ 1234321), nil
		}),
	)
	reg(fileC, setters("setWritable", 0o222)...)
	reg(fileC, setters("setReadable", 0o444)...)
	reg(fileC, setters("setExecutable", 0o111)...)
	clinits[fileC] = func(t *Thread, c *Class) *Object {
		setStatic(c, "separatorChar", Int('/'))
		setStatic(c, "separator", t.str("/"))
		setStatic(c, "pathSeparatorChar", Int(':'))
		setStatic(c, "pathSeparator", t.str(":"))
		return nil
	}

	// FileDescriptor.
	reg("java/io/FileDescriptor",
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { a[0].R.native = &fdesc{}; return void, nil }),
		"valid()Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			d, _ := a[0].R.native.(*fdesc)
			return Bool(d != nil && (d.std != noStd || d.s != nil && !d.s.closed)), nil
		}),
		"sync()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			d, _ := a[0].R.native.(*fdesc)
			if d == nil || d.std == noStd && (d.s == nil || d.s.closed) {
				return void, t.throwNew("java/io/SyncFailedException", "sync failed")
			}
			if d.s != nil && d.s.f != nil {
				d.s.f.Sync()
			}
			return void, nil
		}),
	)
	clinits["java/io/FileDescriptor"] = func(t *Thread, c *Class) *Object {
		for n, std := range map[string]int{"in": stdIn, "out": stdOut, "err": stdErr} {
			o := t.vm.alloc(c)
			o.native = &fdesc{std: std}
			setStatic(c, n, Ref(o))
		}
		return nil
	}
	fromFD := func(t *Thread, a []Value) (*fileStream, *Object) {
		if a[1].R == nil {
			return nil, t.npe("")
		}
		d, _ := a[1].R.native.(*fdesc)
		if d == nil {
			return nil, t.streamClosed()
		}
		if d.s != nil {
			return d.s, nil
		}
		s := &fileStream{std: d.std, fd: a[1].R}
		return s, nil
	}

	// FileInputStream.
	readInto := func(t *Thread, s *fileStream, b []int8) (int, *Object) {
		if len(b) == 0 {
			return 0, nil
		}
		buf := make([]byte, len(b))
		n, err := s.read(t.vm, buf)
		for i := 0; i < n; i++ {
			b[i] = int8(buf[i])
		}
		if n == 0 && err == io.EOF {
			return -1, nil
		}
		if n == 0 && err != nil {
			return 0, t.ioFail(err)
		}
		return n, nil
	}
	readAll := func(t *Thread, s *fileStream, max int) ([]byte, *Object) {
		var out []byte
		buf := make([]byte, 8192)
		for len(out) < max {
			n, err := s.read(t.vm, buf[:min(len(buf), max-len(out))])
			out = append(out, buf[:n]...)
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, t.ioFail(err)
			}
		}
		return out, nil
	}
	fis := "java/io/FileInputStream"
	reg(fis,
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f, exc := t.openFile(jstr(a[1]), os.O_RDONLY)
			if exc != nil {
				return void, exc
			}
			a[0].R.native = &fileStream{f: f}
			return void, nil
		}),
		"<init>("+fileD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			f, exc := t.openFile(filePathOf(a[1].R), os.O_RDONLY)
			if exc != nil {
				return void, exc
			}
			a[0].R.native = &fileStream{f: f}
			return void, nil
		}),
		"<init>(Ljava/io/FileDescriptor;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := fromFD(t, a)
			if exc != nil {
				return void, exc
			}
			a[0].R.native = s
			return void, nil
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			var b [1]int8
			n, exc := readInto(t, s, b[:])
			if exc != nil || n < 1 {
				return Int(-1), exc
			}
			return Int(int32(uint8(b[0]))), nil
		}),
		"read([B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("")
			}
			n, exc := readInto(t, s, a[1].R.native.([]int8))
			return Int(int32(n)), exc
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			n, exc := readInto(t, s, b)
			return Int(int32(n)), exc
		}),
		"readAllBytes()[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := readAll(t, s, math.MaxInt32-8)
			return t.newByteArray(int8sOf(b)), exc
		}),
		"readNBytes(I)[B", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "len < 0")
			}
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			b, exc := readAll(t, s, int(a[1].I()))
			return t.newByteArray(int8sOf(b)), exc
		}),
		"transferTo(Ljava/io/OutputStream;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("out")
			}
			b, exc := readAll(t, s, math.MaxInt32-8)
			if exc != nil {
				return void, exc
			}
			return Long(int64(len(b))), t.writeTo(a[1].R, b)
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if s.f == nil {
				b, exc := readAll(t, s, int(max(0, min(a[1].J(), math.MaxInt32))))
				return Long(int64(len(b))), exc
			}
			cur, err := s.f.Seek(0, io.SeekCurrent)
			if err != nil {
				return void, t.ioFail(err)
			}
			end, err := s.f.Seek(a[1].J(), io.SeekCurrent)
			if err != nil {
				return void, t.ioFail(err)
			}
			return Long(end - cur), nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.streamOf(a[0].R)
			if exc != nil {
				return void, exc
			}
			if s.std == stdIn {
				return Int(int32(t.vm.stdin.Buffered())), nil
			}
			cur, err := s.f.Seek(0, io.SeekCurrent)
			st, err2 := s.f.Stat()
			if err != nil || err2 != nil {
				return Int(0), nil
			}
			return Int(int32(max(0, min(st.Size()-cur, math.MaxInt32)))), nil
		}),
	)

	// FileOutputStream.
	fos := "java/io/FileOutputStream"
	openOut := func(t *Thread, a []Value, p string, append bool) (Value, *Object) {
		flag := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		if append {
			flag = os.O_WRONLY | os.O_CREATE | os.O_APPEND
		}
		f, exc := t.openFile(p, flag)
		if exc != nil {
			return void, exc
		}
		a[0].R.native = &fileStream{f: f}
		return void, nil
	}
	write := func(t *Thread, o *Object, b []byte) *Object {
		s, exc := t.streamOf(o)
		if exc != nil {
			return exc
		}
		if err := s.write(t.vm, b); err != nil {
			return t.ioFail(err)
		}
		return nil
	}
	reg(fos,
		"<init>("+str+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return openOut(t, a, jstr(a[1]), false)
		}),
		"<init>("+str+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return openOut(t, a, jstr(a[1]), a[2].Z())
		}),
		"<init>("+fileD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return openOut(t, a, filePathOf(a[1].R), false)
		}),
		"<init>("+fileD+"Z)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return openOut(t, a, filePathOf(a[1].R), a[2].Z())
		}),
		"<init>(Ljava/io/FileDescriptor;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := fromFD(t, a)
			if exc != nil {
				return void, exc
			}
			a[0].R.native = s
			return void, nil
		}),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, write(t, a[0].R, []byte{byte(a[1].I())})
		}),
		"write([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, write(t, a[0].R, bytesOf8(a[1].R.native.([]int8)))
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, write(t, a[0].R, bytesOf8(b))
		}),
	)
	closeStream := nat(func(t *Thread, a []Value) (Value, *Object) {
		s, _ := a[0].R.native.(*fileStream)
		if s == nil || s.closed {
			return void, nil
		}
		s.closed = true
		if s.f != nil {
			s.f.Close()
		}
		return void, nil
	})
	getFD := nat(func(t *Thread, a []Value) (Value, *Object) {
		s, _ := a[0].R.native.(*fileStream)
		if s == nil {
			return void, t.streamClosed()
		}
		return Ref(t.fdOf(a[0].R, s)), nil
	})
	for _, c := range []string{fis, fos, "java/io/RandomAccessFile"} {
		reg(c, "close()V", closeStream, "getFD()Ljava/io/FileDescriptor;", getFD)
	}
	reg(fos, "flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
		if s, _ := a[0].R.native.(*fileStream); s != nil && s.std == stdOut {
			t.vm.outMu.Lock()
			t.vm.stdout.Flush()
			t.vm.outMu.Unlock()
		}
		return void, nil
	}))

	// FileReader and FileWriter.
	newReader := func(t *Thread, a []Value, in *Object, cs string) (Value, *Object) {
		setLock(a[0].R, in)
		a[0].R.native = &isReader{in: in, dec: charDecoder{cs: cs}}
		return void, nil
	}
	newWriter := func(t *Thread, a []Value, out *Object, cs string) (Value, *Object) {
		setLock(a[0].R, out)
		a[0].R.native = &osWriter{out: out, enc: charEncoder{cs: cs}}
		return void, nil
	}
	pathArg := func(t *Thread, o *Object, isFile bool) (string, *Object) {
		if o == nil {
			return "", t.npe("")
		}
		if isFile {
			return filePathOf(o), nil
		}
		return GoString(o), nil
	}
	readerCtor := func(isFile, withCS bool) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := pathArg(t, a[1].R, isFile)
			if exc != nil {
				return void, exc
			}
			cs := "UTF-8"
			if withCS {
				if cs, exc = t.charsetOf(a[2].R); exc != nil {
					return void, exc
				}
			}
			in, exc := t.openFileIn(p)
			if exc != nil {
				return void, exc
			}
			return newReader(t, a, in, cs)
		})
	}
	// writerCtor makes a FileWriter constructor: args says what follows
	// the path, of 'Z' (append) and 'C' (a Charset).
	writerCtor := func(isFile bool, args string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := pathArg(t, a[1].R, isFile)
			if exc != nil {
				return void, exc
			}
			cs, app := "UTF-8", false
			for i, k := range args {
				switch k {
				case 'Z':
					app = a[2+i].Z()
				case 'C':
					if cs, exc = t.charsetOf(a[2+i].R); exc != nil {
						return void, exc
					}
				}
			}
			out, exc := t.openFileOut(p, app)
			if exc != nil {
				return void, exc
			}
			return newWriter(t, a, out, cs)
		})
	}
	const csD = "Ljava/nio/charset/Charset;"
	reg("java/io/FileReader",
		"<init>("+str+")V", readerCtor(false, false),
		"<init>("+fileD+")V", readerCtor(true, false),
		"<init>("+str+csD+")V", readerCtor(false, true),
		"<init>("+fileD+csD+")V", readerCtor(true, true),
		"<init>(Ljava/io/FileDescriptor;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := fromFD(t, a)
			if exc != nil {
				return void, exc
			}
			in := t.vm.alloc(t.vm.mustLoad(fis))
			in.native = s
			return newReader(t, a, in, "UTF-8")
		}),
	)
	reg("java/io/FileWriter",
		"<init>("+str+")V", writerCtor(false, ""),
		"<init>("+str+"Z)V", writerCtor(false, "Z"),
		"<init>("+fileD+")V", writerCtor(true, ""),
		"<init>("+fileD+"Z)V", writerCtor(true, "Z"),
		"<init>("+str+csD+")V", writerCtor(false, "C"),
		"<init>("+str+csD+"Z)V", writerCtor(false, "CZ"),
		"<init>("+fileD+csD+")V", writerCtor(true, "C"),
		"<init>("+fileD+csD+"Z)V", writerCtor(true, "CZ"),
		"<init>(Ljava/io/FileDescriptor;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := fromFD(t, a)
			if exc != nil {
				return void, exc
			}
			out := t.vm.alloc(t.vm.mustLoad(fos))
			out.native = s
			return newWriter(t, a, out, "UTF-8")
		}),
	)

	regRandomAccessFile()
	regBufferedStreams()
}

func canonicalPath(p string) string {
	a := filepath.Clean(absPath(p))
	if r, err := filepath.EvalSymlinks(a); err == nil {
		return r
	}
	// Resolve the longest existing prefix.
	dir, rest := a, ""
	for dir != "/" && dir != "." {
		if r, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(r, rest)
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = filepath.Dir(dir)
	}
	return a
}

func diskSpace(p string, kind int) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(p, &st) != nil {
		return 0
	}
	switch kind {
	case 0:
		return int64(st.Blocks) * int64(st.Bsize)
	case 1:
		return int64(st.Bfree) * int64(st.Bsize)
	}
	return int64(st.Bavail) * int64(st.Bsize)
}

// tempFile is File.createTempFile.
func (t *Thread) tempFile(prefix, suffix, dir *Object) (Value, *Object) {
	if prefix == nil {
		return void, t.npe("")
	}
	p := GoString(prefix)
	if len(chars(prefix)) < 3 {
		return void, t.throwNew("java/lang/IllegalArgumentException", "Prefix string \""+p+"\" too short: length must be at least 3")
	}
	s := ".tmp"
	if suffix != nil {
		s = GoString(suffix)
	}
	d := os.TempDir()
	if v, ok := t.vm.props["java.io.tmpdir"]; ok && v != "" {
		d = v
	}
	if dir != nil {
		d = filePathOf(dir)
	}
	f, err := os.CreateTemp(d, strings.ReplaceAll(p, "*", "")+"*"+strings.ReplaceAll(s, "*", ""))
	if err != nil {
		return void, t.ioFail(err)
	}
	name := f.Name()
	f.Close()
	if dir == nil {
		return Ref(t.newFile(name)), nil
	}
	return Ref(t.newFile(resolvePath(filePathOf(dir), filepath.Base(name)))), nil
}

func regRandomAccessFile() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const raf = "java/io/RandomAccessFile"
	open := func(t *Thread, a []Value, p string) (Value, *Object) {
		if a[2].R == nil {
			return void, t.npe("")
		}
		var flag int
		switch jstr(a[2]) {
		case "r":
			flag = os.O_RDONLY
		case "rw", "rws", "rwd":
			flag = os.O_RDWR | os.O_CREATE
		default:
			return void, t.throwNew("java/lang/IllegalArgumentException", "Illegal mode \""+jstr(a[2])+"\" must be one of \"r\", \"rw\", \"rws\", or \"rwd\"")
		}
		f, exc := t.openFile(p, flag)
		if exc != nil {
			return void, exc
		}
		a[0].R.native = &fileStream{f: f}
		return void, nil
	}
	file := func(t *Thread, a []Value) (*os.File, *Object) {
		s, exc := t.streamOf(a[0].R)
		if exc != nil {
			return nil, exc
		}
		return s.f, nil
	}
	// readN reads n bytes, or throws EOFException.
	readN := func(t *Thread, a []Value, n int) ([]byte, *Object) {
		f, exc := file(t, a)
		if exc != nil {
			return nil, exc
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(f, b); err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return nil, t.throwNew("java/io/EOFException", "")
			}
			return nil, t.ioFail(err)
		}
		return b, nil
	}
	writeB := func(t *Thread, a []Value, b []byte) *Object {
		f, exc := file(t, a)
		if exc != nil {
			return exc
		}
		if _, err := f.Write(b); err != nil {
			return t.ioFail(err)
		}
		return nil
	}
	readInto := func(t *Thread, a []Value, b []int8) (Value, *Object) {
		f, exc := file(t, a)
		if exc != nil {
			return void, exc
		}
		if len(b) == 0 {
			return Int(0), nil
		}
		buf := make([]byte, len(b))
		n, err := f.Read(buf)
		if n == 0 && err == io.EOF {
			return Int(-1), nil
		}
		if n == 0 && err != nil {
			return void, t.ioFail(err)
		}
		for i := 0; i < n; i++ {
			b[i] = int8(buf[i])
		}
		return Int(int32(n)), nil
	}
	readFully := func(t *Thread, a []Value, b []int8) (Value, *Object) {
		bs, exc := readN(t, a, len(b))
		if exc != nil {
			return void, exc
		}
		for i, x := range bs {
			b[i] = int8(x)
		}
		return void, nil
	}
	be := binary.BigEndian
	num := func(n int, f func(b []byte) Value) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := readN(t, a, n)
			if exc != nil {
				return void, exc
			}
			return f(b), nil
		})
	}
	put := func(f func(a []Value) []byte) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) { return void, writeB(t, a, f(a)) })
	}
	reg(raf,
		"<init>(Ljava/lang/String;Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return open(t, a, jstr(a[1]))
		}),
		"<init>(Ljava/io/File;Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return open(t, a, filePathOf(a[1].R))
		}),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			var b [1]int8
			v, exc := readInto(t, a, b[:])
			if exc != nil || v.I() < 1 {
				return Int(-1), exc
			}
			return Int(int32(uint8(b[0]))), nil
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return readInto(t, a, b)
		}),
		"read([B)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return readInto(t, a, a[1].R.native.([]int8))
		}),
		"readFully([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return readFully(t, a, a[1].R.native.([]int8))
		}),
		"readFully([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return readFully(t, a, b)
		}),
		"skipBytes(I)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil || a[1].I() <= 0 {
				return Int(0), exc
			}
			cur, _ := f.Seek(0, io.SeekCurrent)
			st, err := f.Stat()
			if err != nil {
				return void, t.ioFail(err)
			}
			n := min(int64(a[1].I()), max(0, st.Size()-cur))
			f.Seek(n, io.SeekCurrent)
			return Int(int32(n)), nil
		}),
		"write(I)V", put(func(a []Value) []byte { return []byte{byte(a[1].I())} }),
		"write([B)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return void, writeB(t, a, bytesOf8(a[1].R.native.([]int8)))
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, writeB(t, a, bytesOf8(b))
		}),
		"getFilePointer()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil {
				return void, exc
			}
			p, err := f.Seek(0, io.SeekCurrent)
			if err != nil {
				return void, t.ioFail(err)
			}
			return Long(p), nil
		}),
		"seek(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil {
				return void, exc
			}
			if a[1].J() < 0 {
				return void, t.ioErr("Negative seek offset")
			}
			_, err := f.Seek(a[1].J(), io.SeekStart)
			if err != nil {
				return void, t.ioFail(err)
			}
			return void, nil
		}),
		"length()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil {
				return void, exc
			}
			st, err := f.Stat()
			if err != nil {
				return void, t.ioFail(err)
			}
			return Long(st.Size()), nil
		}),
		"setLength(J)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil {
				return void, exc
			}
			if err := f.Truncate(a[1].J()); err != nil {
				return void, t.ioFail(err)
			}
			if p, _ := f.Seek(0, io.SeekCurrent); p > a[1].J() {
				f.Seek(a[1].J(), io.SeekStart)
			}
			return void, nil
		}),
		"readBoolean()Z", num(1, func(b []byte) Value { return Bool(b[0] != 0) }),
		"readByte()B", num(1, func(b []byte) Value { return Int(int32(int8(b[0]))) }),
		"readUnsignedByte()I", num(1, func(b []byte) Value { return Int(int32(b[0])) }),
		"readShort()S", num(2, func(b []byte) Value { return Int(int32(int16(be.Uint16(b)))) }),
		"readUnsignedShort()I", num(2, func(b []byte) Value { return Int(int32(be.Uint16(b))) }),
		"readChar()C", num(2, func(b []byte) Value { return Int(int32(be.Uint16(b))) }),
		"readInt()I", num(4, func(b []byte) Value { return Int(int32(be.Uint32(b))) }),
		"readLong()J", num(8, func(b []byte) Value { return Long(int64(be.Uint64(b))) }),
		"readFloat()F", num(4, func(b []byte) Value { return Float(math.Float32frombits(be.Uint32(b))) }),
		"readDouble()D", num(8, func(b []byte) Value { return Double(math.Float64frombits(be.Uint64(b))) }),
		"readLine()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			f, exc := file(t, a)
			if exc != nil {
				return void, exc
			}
			var cs []uint16
			var b [1]byte
			read := false
			for {
				n, _ := f.Read(b[:])
				if n == 0 {
					break
				}
				read = true
				if b[0] == '\n' {
					break
				}
				if b[0] == '\r' {
					p, _ := f.Seek(0, io.SeekCurrent)
					if n, _ := f.Read(b[:]); n == 0 || b[0] != '\n' {
						f.Seek(p, io.SeekStart)
					}
					break
				}
				cs = append(cs, uint16(b[0]))
			}
			if !read {
				return Ref(nil), nil
			}
			return Ref(t.vm.NewStringUTF16(cs)), nil
		}),
		"readUTF()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			h, exc := readN(t, a, 2)
			if exc != nil {
				return void, exc
			}
			b, exc := readN(t, a, int(be.Uint16(h)))
			if exc != nil {
				return void, exc
			}
			cs, ok := decodeModifiedUTF8(b)
			if !ok {
				return void, t.throwNew("java/io/UTFDataFormatException", "malformed input")
			}
			return Ref(t.vm.NewStringUTF16(cs)), nil
		}),
		"writeBoolean(Z)V", put(func(a []Value) []byte {
			if a[1].Z() {
				return []byte{1}
			}
			return []byte{0}
		}),
		"writeByte(I)V", put(func(a []Value) []byte { return []byte{byte(a[1].I())} }),
		"writeShort(I)V", put(func(a []Value) []byte { return be.AppendUint16(nil, uint16(a[1].I())) }),
		"writeChar(I)V", put(func(a []Value) []byte { return be.AppendUint16(nil, uint16(a[1].I())) }),
		"writeInt(I)V", put(func(a []Value) []byte { return be.AppendUint32(nil, uint32(a[1].I())) }),
		"writeLong(J)V", put(func(a []Value) []byte { return be.AppendUint64(nil, uint64(a[1].J())) }),
		"writeFloat(F)V", put(func(a []Value) []byte { return be.AppendUint32(nil, math.Float32bits(a[1].F())) }),
		"writeDouble(D)V", put(func(a []Value) []byte { return be.AppendUint64(nil, math.Float64bits(a[1].D())) }),
		"writeBytes(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			var b []byte
			for _, c := range chars(a[1].R) {
				b = append(b, byte(c))
			}
			return void, writeB(t, a, b)
		}),
		"writeChars(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			var b []byte
			for _, c := range chars(a[1].R) {
				b = be.AppendUint16(b, c)
			}
			return void, writeB(t, a, b)
		}),
		"writeUTF(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b := encodeModifiedUTF8(chars(a[1].R))
			if len(b) > 65535 {
				return void, t.throwNew("java/io/UTFDataFormatException", "encoded string too long: "+itoa(len(b))+" bytes")
			}
			return void, writeB(t, a, append(be.AppendUint16(nil, uint16(len(b))), b...))
		}),
	)
}

// bufIn is the payload of a BufferedInputStream.
type bufIn struct {
	buf         []byte
	pos         int
	mark, limit int // mark -1: none
	size        int
	closed      bool
	in          *Object
}

// bufOut is the payload of a BufferedOutputStream.
type bufOut struct {
	buf  []byte
	size int
}

func regBufferedStreams() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const bis, bos = "java/io/BufferedInputStream", "java/io/BufferedOutputStream"
	setField := func(o *Object, name string, v Value) {
		if f := o.class.field(name, ""); f != nil {
			o.fields[f.slot] = v
		}
	}
	newBIS := func(t *Thread, a []Value, size int32) (Value, *Object) {
		if size <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Buffer size <= 0")
		}
		setField(a[0].R, "in", a[1])
		a[0].R.native = &bufIn{in: a[1].R, mark: -1, size: int(size)}
		return void, nil
	}
	state := func(t *Thread, a []Value) (*bufIn, *Object) {
		p, _ := a[0].R.native.(*bufIn)
		if p == nil || p.closed || p.in == nil {
			return nil, t.streamClosed()
		}
		return p, nil
	}
	// fill reads more into the buffer; it returns false at the end.
	fill := func(t *Thread, p *bufIn) (bool, *Object) {
		switch {
		case p.mark < 0:
			p.buf, p.pos = p.buf[:0], 0
		case p.pos-p.mark >= p.limit:
			p.mark = -1
			p.buf, p.pos = p.buf[:0], 0
		default:
			p.buf = append([]byte(nil), p.buf[p.mark:]...)
			p.pos -= p.mark
			p.mark = 0
		}
		arr := t.vm.newPrimArray('B', p.size)
		for {
			v, exc := t.vcall(p.in, "read", "([BII)I", Ref(arr), Int(0), Int(int32(p.size)))
			if exc != nil {
				return false, exc
			}
			if v.I() < 0 {
				return false, nil
			}
			if v.I() > 0 {
				p.buf = append(p.buf, bytesOf8(arr.native.([]int8)[:v.I()])...)
				return true, nil
			}
		}
	}
	reg(bis,
		"<init>(Ljava/io/InputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBIS(t, a, 8192) }),
		"<init>(Ljava/io/InputStream;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBIS(t, a, a[2].I()) }),
		"read()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			if p.pos >= len(p.buf) {
				ok, exc := fill(t, p)
				if exc != nil || !ok {
					return Int(-1), exc
				}
			}
			p.pos++
			return Int(int32(p.buf[p.pos-1])), nil
		}),
		"read([BII)I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			if len(b) == 0 {
				return Int(0), nil
			}
			if p.pos >= len(p.buf) {
				ok, exc := fill(t, p)
				if exc != nil || !ok {
					return Int(-1), exc
				}
			}
			n := 0
			for n < len(b) && p.pos < len(p.buf) {
				b[n] = int8(p.buf[p.pos])
				n++
				p.pos++
			}
			return Int(int32(n)), nil
		}),
		"skip(J)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			if a[1].J() <= 0 {
				return Long(0), nil
			}
			if p.pos >= len(p.buf) {
				ok, exc := fill(t, p)
				if exc != nil || !ok {
					return Long(0), exc
				}
			}
			n := min(int64(len(p.buf)-p.pos), a[1].J())
			p.pos += int(n)
			return Long(n), nil
		}),
		"available()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			v, exc := t.vcall(p.in, "available", "()I")
			if exc != nil {
				return void, exc
			}
			return Int(int32(min(int64(len(p.buf)-p.pos)+int64(v.I()), math.MaxInt32))), nil
		}),
		"mark(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if p, _ := a[0].R.native.(*bufIn); p != nil {
				p.mark, p.limit = p.pos, int(a[1].I())
			}
			return void, nil
		}),
		"reset()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			if p.mark < 0 {
				return void, t.ioErr("Resetting to invalid mark")
			}
			p.pos = p.mark
			return void, nil
		}),
		"markSupported()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, _ := a[0].R.native.(*bufIn)
			if p == nil || p.closed {
				return void, nil
			}
			p.closed = true
			in := p.in
			p.in, p.buf = nil, nil
			setField(a[0].R, "in", Ref(nil))
			if in == nil {
				return void, nil
			}
			return t.vcall(in, "close", "()V")
		}),
		"transferTo(Ljava/io/OutputStream;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := state(t, a)
			if exc != nil {
				return void, exc
			}
			if a[1].R == nil {
				return void, t.npe("out")
			}
			rest := p.buf[p.pos:]
			p.pos = len(p.buf)
			if exc := t.writeTo(a[1].R, rest); exc != nil {
				return void, exc
			}
			b, exc := t.readAll(p.in, math.MaxInt32-8)
			if exc != nil {
				return void, exc
			}
			return Long(int64(len(rest) + len(b))), t.writeTo(a[1].R, b)
		}),
	)

	outOf := func(o *Object) *Object {
		if f := o.class.field("out", ""); f != nil {
			return o.fields[f.slot].R
		}
		return nil
	}
	newBOS := func(t *Thread, a []Value, size int32) (Value, *Object) {
		if size <= 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Buffer size <= 0")
		}
		setField(a[0].R, "out", a[1])
		a[0].R.native = &bufOut{size: int(size)}
		return void, nil
	}
	flushBuf := func(t *Thread, o *Object) *Object {
		p, _ := o.native.(*bufOut)
		if p == nil || len(p.buf) == 0 {
			return nil
		}
		b := p.buf
		p.buf = nil
		return t.writeTo(outOf(o), b)
	}
	write := func(t *Thread, o *Object, b []byte) *Object {
		p, _ := o.native.(*bufOut)
		if p == nil {
			return t.writeTo(outOf(o), b)
		}
		if len(b) >= p.size {
			if exc := flushBuf(t, o); exc != nil {
				return exc
			}
			return t.writeTo(outOf(o), b)
		}
		if len(p.buf)+len(b) > p.size {
			if exc := flushBuf(t, o); exc != nil {
				return exc
			}
		}
		p.buf = append(p.buf, b...)
		return nil
	}
	reg(bos,
		"<init>(Ljava/io/OutputStream;)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBOS(t, a, 8192) }),
		"<init>(Ljava/io/OutputStream;I)V", nat(func(t *Thread, a []Value) (Value, *Object) { return newBOS(t, a, a[2].I()) }),
		"write(I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, write(t, a[0].R, []byte{byte(a[1].I())})
		}),
		"write([BII)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			b, exc := t.byteRange(a[1].R, a[2].I(), a[3].I())
			if exc != nil {
				return void, exc
			}
			return void, write(t, a[0].R, bytesOf8(b))
		}),
		"flush()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if exc := flushBuf(t, a[0].R); exc != nil {
				return void, exc
			}
			out := outOf(a[0].R)
			if out == nil {
				return void, t.npe("")
			}
			return t.vcall(out, "flush", "()V")
		}),
	)
}
