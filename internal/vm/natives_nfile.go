package vm

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"mime"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// java.nio.file on Go's os package: Path is a Go class, sun/nio/fs/
// UnixPath, whose payload is its normalized path string; Files' methods
// are natives over that string.

const (
	pathImpl   = "sun/nio/fs/UnixPath"
	fsImpl     = "sun/nio/fs/LinuxFileSystem"
	attrsImpl  = "sun/nio/fs/UnixFileAttributes"
	viewImpl   = "sun/nio/fs/UnixFileAttributeViews$Basic"
	dirsImpl   = "sun/nio/fs/UnixDirectoryStream"
	matchImpl  = "sun/nio/fs/UnixFileSystem$3"
	fattrImpl  = "java/nio/file/attribute/PosixFilePermissions$1"
	pathD      = "Ljava/nio/file/Path;"
	fileTimeC  = "java/nio/file/attribute/FileTime"
	fileTimeD  = "L" + fileTimeC + ";"
	fsExcClass = "java/nio/file/FileSystemException"
)

// upath is a Path's payload: its string, and its jrt:/ file system if
// it's one of those (natives_nfile_jrt.go).
type upath struct {
	s   string
	jrt *jrtFS
}

// unixPathMethods are the methods of the default file system's paths.
var unixPathMethods []any

// fsExc is a FileSystemException's state.
type fsExc struct{ file, other, reason *Object }

// invalidPath is an InvalidPathException's state.
type invalidPath struct {
	input, reason *Object
	index         int32
}

// fileTime is a FileTime's payload: a value in a TimeUnit.
type fileTime struct {
	v    int64
	unit string
}

// fileAttrs is a BasicFileAttributes' payload.
type fileAttrs struct {
	mod, acc, ctime int64 // nanoseconds since the epoch
	size            int64
	mode            fs.FileMode
	dev, ino        uint64
	uid, gid        uint32
}

// principal is a UserPrincipal's or GroupPrincipal's payload.
type principal struct {
	name  string
	id    uint32
	group bool
}

const principalImpl = "sun/nio/fs/UnixUserPrincipals$User"

func (t *Thread) newPrincipal(id uint32, group bool) *Object {
	name := strconv.FormatUint(uint64(id), 10)
	if group {
		if g, err := user.LookupGroupId(name); err == nil {
			name = g.Name
		}
	} else if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	return t.vm.newGo(principalImpl, &principal{name, id, group})
}

// dirStream is a DirectoryStream's payload.
type dirStream struct {
	paths  []*Object
	taken  bool
	closed bool
}

func (t *Thread) newPath(s string) *Object { return t.vm.newGo(pathImpl, &upath{s: s}) }

// pathOf returns a Path's string, or a Path of the program's own's
// toString.
func (t *Thread) pathOf(v Value) (string, *Object) {
	if v.R == nil {
		return "", t.npe("")
	}
	if p, ok := v.R.native.(*upath); ok {
		return p.s, nil
	}
	return t.toString(v.R)
}

// parsePath is UnixFileSystem.getPath's path, normalized: no repeated
// or trailing slashes.
func (t *Thread) parsePath(s string) (string, *Object) {
	if i := strings.IndexByte(s, 0); i >= 0 {
		return "", t.invalidPathExc(s, "Nul character not allowed", -1)
	}
	return normalizePath(s), nil
}

func (t *Thread) invalidPathExc(input, reason string, index int32) *Object {
	o := t.newThrowable("java/nio/file/InvalidPathException", nil, nil)
	throwableOf(o).extra = &invalidPath{t.vm.NewString(input), t.vm.NewString(reason), index}
	return o
}

// pathNames returns a path's name elements.
func pathNames(s string) []string {
	if s == "" {
		return []string{""}
	}
	var ns []string
	for _, n := range strings.Split(s, "/") {
		if n != "" {
			ns = append(ns, n)
		}
	}
	return ns
}

func joinNames(abs bool, ns []string) string {
	s := strings.Join(ns, "/")
	if abs {
		return "/" + s
	}
	return s
}

func normalizeNames(s string) string {
	abs := strings.HasPrefix(s, "/")
	var out []string
	for _, n := range pathNames(s) {
		switch n {
		case ".", "":
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
			} else if !abs {
				out = append(out, n)
			}
		default:
			out = append(out, n)
		}
	}
	return joinNames(abs, out)
}

func resolveNames(base, other string) string {
	switch {
	case strings.HasPrefix(other, "/"):
		return other
	case other == "":
		return base
	case base == "":
		return other
	case base == "/":
		return "/" + other
	}
	return base + "/" + other
}

func pathStartsWith(s, o string) bool {
	if strings.HasPrefix(s, "/") != strings.HasPrefix(o, "/") {
		return false
	}
	if o == "" {
		return s == ""
	}
	if s == "" {
		return false
	}
	sn, on := pathNames(s), pathNames(o)
	if strings.HasPrefix(s, "/") && s == "/" {
		sn = nil
	}
	if o == "/" {
		on = nil
	}
	if len(on) > len(sn) {
		return false
	}
	for i := range on {
		if sn[i] != on[i] {
			return false
		}
	}
	return true
}

func pathEndsWith(s, o string) bool {
	if o == "" {
		return s == ""
	}
	if s == "" {
		return false
	}
	if strings.HasPrefix(o, "/") {
		return s == o
	}
	sn, on := pathNames(s), pathNames(o)
	if s == "/" {
		sn = nil
	}
	if len(on) > len(sn) {
		return false
	}
	for i := range on {
		if sn[len(sn)-len(on)+i] != on[i] {
			return false
		}
	}
	return true
}

// relativizeNames is UnixPath.relativize: both paths are normalized
// first when either has a "." or ".." name, and it fails (false) when
// what's left of the base past the common names still has a "..".
func relativizeNames(s, o string) (string, bool) {
	if s == o {
		return "", true
	}
	if s == "" {
		return o, true
	}
	dots := func(p string) bool {
		for _, n := range pathNames(p) {
			if n == "." || n == ".." {
				return true
			}
		}
		return false
	}
	if dots(s) || dots(o) {
		s, o = normalizeNames(s), normalizeNames(o)
		if s == "" {
			return o, true
		}
	}
	sn, on := pathNames(s), pathNames(o)
	if s == "/" {
		sn = nil
	}
	if o == "/" || o == "" {
		on = nil
	}
	i := 0
	for i < len(sn) && i < len(on) && sn[i] == on[i] {
		i++
	}
	var out []string
	for _, n := range sn[i:] {
		if n == ".." {
			return "", false
		}
		out = append(out, "..")
	}
	out = append(out, on[i:]...)
	return strings.Join(out, "/"), true
}

// stat returns a file's attributes, following links unless nofollow.
func statAttrs(p string, nofollow bool) (*fileAttrs, error) {
	if p == "" {
		p = "."
	}
	var fi fs.FileInfo
	var err error
	if nofollow {
		fi, err = os.Lstat(p)
	} else {
		fi, err = os.Stat(p)
	}
	if err != nil {
		return nil, err
	}
	a := &fileAttrs{mod: fi.ModTime().UnixNano(), size: fi.Size(), mode: fi.Mode()}
	a.acc, a.ctime = a.mod, a.mod
	sysAttrs(fi, a)
	return a, nil
}

// osPath is the path the OS sees: "" is the current directory.
func osPath(p string) string {
	if p == "" {
		return "."
	}
	return p
}

// nioErr is the exception of a failed file operation on file (and
// other, if not ""), as UnixException.translateToIOException makes it.
func (t *Thread) nioErr(file, other string, err error) *Object {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		err = le.Err
	}
	class := fsExcClass
	reason := ""
	switch {
	case errors.Is(err, syscall.ENOTEMPTY):
		class, other = "java/nio/file/DirectoryNotEmptyException", ""
	case errors.Is(err, fs.ErrNotExist):
		class = "java/nio/file/NoSuchFileException"
	case errors.Is(err, fs.ErrExist):
		class = "java/nio/file/FileAlreadyExistsException"
	case errors.Is(err, fs.ErrPermission):
		class = "java/nio/file/AccessDeniedException"
	default:
		reason = err.Error()
		if reason != "" {
			reason = strings.ToUpper(reason[:1]) + reason[1:]
		}
	}
	return t.fsException(class, file, other, reason)
}

// fsException returns a FileSystemException of a class; "" leaves a
// part out.
func (t *Thread) fsException(class, file, other, reason string) *Object {
	o := t.newThrowable(class, nil, nil)
	s := func(x string) *Object {
		if x == "" {
			return nil
		}
		return t.vm.NewString(x)
	}
	throwableOf(o).extra = &fsExc{s(file), s(other), s(reason)}
	return o
}

func fsExcOf(o *Object) *fsExc {
	if e, ok := throwableOf(o).extra.(*fsExc); ok {
		return e
	}
	return &fsExc{}
}

// options returns the names of an option array's enums.
func (t *Thread) options(arr *Object) (map[string]bool, *Object) {
	opts := map[string]bool{}
	if arr == nil {
		return opts, nil
	}
	for _, o := range arr.native.([]*Object) {
		if o == nil {
			return nil, t.npe("")
		}
		e, ok := o.native.(*enumState)
		if !ok {
			s, _ := t.toString(o)
			return nil, t.throwNew("java/lang/UnsupportedOperationException", "'"+s+"' not supported")
		}
		opts[GoString(e.name)] = true
	}
	return opts, nil
}

// setOptions returns the names of a Set of options.
func (t *Thread) setOptions(set *Object) (map[string]bool, *Object) {
	xs, exc := t.elems(set)
	if exc != nil {
		return nil, exc
	}
	arr := t.vm.NewObjectArray("java/lang/Object", xs)
	return t.options(arr)
}

// openFlags turns open options into os.OpenFile's flags.
func (t *Thread) openFlags(opts map[string]bool, write bool) (int, *Object) {
	read := opts["READ"]
	if opts["WRITE"] || opts["APPEND"] {
		write = true
	}
	if !write {
		read = true
	}
	if opts["APPEND"] && read {
		return 0, t.throwNew("java/lang/IllegalArgumentException", "READ + APPEND not allowed")
	}
	if opts["APPEND"] && opts["TRUNCATE_EXISTING"] {
		return 0, t.throwNew("java/lang/IllegalArgumentException", "APPEND + TRUNCATE_EXISTING not allowed")
	}
	flag := os.O_RDONLY
	switch {
	case read && write:
		flag = os.O_RDWR
	case write:
		flag = os.O_WRONLY
	}
	if write {
		switch {
		case opts["CREATE_NEW"]:
			flag |= os.O_CREATE | os.O_EXCL
		case opts["CREATE"]:
			flag |= os.O_CREATE
		}
		if opts["TRUNCATE_EXISTING"] {
			flag |= os.O_TRUNC
		}
		if opts["APPEND"] {
			flag |= os.O_APPEND
		}
	}
	return flag, nil
}

// writeOpts returns the options of a write: CREATE, TRUNCATE_EXISTING
// and WRITE if none are given.
func (t *Thread) writeOpts(arr *Object) (map[string]bool, *Object) {
	opts, exc := t.options(arr)
	if exc != nil {
		return nil, exc
	}
	if len(opts) == 0 {
		opts = map[string]bool{"CREATE": true, "TRUNCATE_EXISTING": true, "WRITE": true}
	}
	if opts["READ"] {
		return nil, t.throwNew("java/lang/IllegalArgumentException", "READ not allowed")
	}
	opts["WRITE"] = true
	return opts, nil
}

func (t *Thread) openPath(p string, opts map[string]bool, write bool) (*os.File, *Object) {
	flag, exc := t.openFlags(opts, write)
	if exc != nil {
		return nil, exc
	}
	f, err := os.OpenFile(osPath(p), flag, 0o666)
	if err != nil {
		return nil, t.nioErr(p, "", err)
	}
	if opts["DELETE_ON_CLOSE"] {
		os.Remove(osPath(p))
	}
	return f, nil
}

func (t *Thread) writeFile(p string, data []byte, arr *Object) *Object {
	opts, exc := t.writeOpts(arr)
	if exc != nil {
		return exc
	}
	f, exc := t.openPath(p, opts, true)
	if exc != nil {
		return exc
	}
	_, err := f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return t.ioFail(err)
	}
	return nil
}

func (t *Thread) readFile(p string) ([]byte, *Object) {
	b, err := os.ReadFile(osPath(p))
	if err != nil {
		if errors.Is(err, syscall.EISDIR) {
			return nil, t.ioErr("Is a directory")
		}
		return nil, t.nioErr(p, "", err)
	}
	return b, nil
}

// decodeStrict decodes bytes, throwing MalformedInputException as the
// JDK's REPORT decoders do.
func (t *Thread) decodeStrict(b []byte, cs string) ([]uint16, *Object) {
	if cs == "UTF-8" && !utf8.Valid(b) {
		return nil, t.codingExc(true, 1)
	}
	if cs == "US-ASCII" {
		for _, x := range b {
			if x >= 0x80 {
				return nil, t.codingExc(true, 1)
			}
		}
	}
	return decodeIn(b, cs), nil
}

// splitLines splits text at \n, \r and \r\n, as BufferedReader does.
func splitLines(cs []uint16) [][]uint16 {
	var out [][]uint16
	start := 0
	for i := 0; i < len(cs); i++ {
		if cs[i] == '\n' || cs[i] == '\r' {
			out = append(out, cs[start:i])
			if cs[i] == '\r' && i+1 < len(cs) && cs[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(cs) {
		out = append(out, cs[start:])
	}
	return out
}

// construct makes an object of a class through a constructor.
func (t *Thread) construct(class, desc string, args ...Value) (*Object, *Object) {
	o, exc := t.allocInit(class)
	if exc != nil {
		return nil, exc
	}
	m := o.class.DeclaredMethod("<init>", desc)
	if m == nil {
		panic("kc run: no constructor " + class + "." + desc)
	}
	_, exc = t.Invoke(m, append([]Value{Ref(o)}, args...)...)
	return o, exc
}

// newColl makes a collection of a class with a no-argument constructor
// holding xs.
func (t *Thread) newColl(class string, xs []*Object) (*Object, *Object) {
	o, exc := t.construct(class, "()V")
	if exc != nil {
		return nil, exc
	}
	for _, x := range xs {
		if _, exc := t.vcall(o, "add", "(Ljava/lang/Object;)Z", Ref(x)); exc != nil {
			return nil, exc
		}
	}
	return o, nil
}

// listDir returns a directory's entries' names, sorted.
func (t *Thread) listDir(p string) ([]string, *Object) {
	st, err := os.Stat(osPath(p))
	if err != nil {
		return nil, t.nioErr(p, "", err)
	}
	if !st.IsDir() {
		return nil, t.fsException("java/nio/file/NotDirectoryException", p, "", "")
	}
	es, err := os.ReadDir(osPath(p))
	if err != nil {
		return nil, t.nioErr(p, "", err)
	}
	names := make([]string, len(es))
	for i, e := range es {
		names[i] = e.Name()
	}
	sort.Strings(names)
	return names, nil
}

// globRegexp translates a glob to a regular expression, as
// sun.nio.fs.Globs does.
func globRegexp(glob string) (string, error) {
	var b strings.Builder
	b.WriteString("^")
	inGroup := false
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch c {
		case '\\':
			if i+1 >= len(glob) {
				return "", fmt.Errorf("No character to escape")
			}
			i++
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
		case '/':
			b.WriteByte('/')
		case '[':
			b.WriteString("[[^/]&&[")
			j := i + 1
			if j < len(glob) && glob[j] == '^' {
				b.WriteString("\\^")
				j++
			} else if j < len(glob) && glob[j] == '!' {
				b.WriteByte('^')
				j++
			}
			start := j
			for ; j < len(glob) && glob[j] != ']'; j++ {
				if glob[j] == '/' {
					return "", fmt.Errorf("Explicit 'name separator' in class")
				}
				if glob[j] == '\\' || glob[j] == '[' || glob[j] == '&' && j+1 < len(glob) && glob[j+1] == '&' {
					b.WriteByte('\\')
				}
				b.WriteByte(glob[j])
			}
			if j >= len(glob) {
				return "", fmt.Errorf("Missing ']")
			}
			_ = start
			b.WriteString("]]")
			i = j
		case '{':
			if inGroup {
				return "", fmt.Errorf("Cannot nest groups")
			}
			b.WriteString("(?:(?:")
			inGroup = true
		case '}':
			if inGroup {
				b.WriteString("))")
				inGroup = false
			} else {
				b.WriteByte('}')
			}
		case ',':
			if inGroup {
				b.WriteString(")|(?:")
			} else {
				b.WriteByte(',')
			}
		case '*':
			if i+1 < len(glob) && glob[i+1] == '*' {
				b.WriteString(".*")
				i++
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if inGroup {
		return "", fmt.Errorf("Missing '}")
	}
	b.WriteString("$")
	// Go's regexp has no class intersection: [[^/]&&[x]] is [x] minus '/'.
	s := strings.ReplaceAll(b.String(), "[[^/]&&[", "[")
	s = strings.ReplaceAll(s, "]]", "]")
	return s, nil
}

// pathMatcher compiles a FileSystem.getPathMatcher pattern.
func (t *Thread) pathMatcher(spec string) (*regexp.Regexp, *Object) {
	i := strings.IndexByte(spec, ':')
	if i <= 0 || i == len(spec) {
		return nil, t.throwNew("java/lang/IllegalArgumentException", "")
	}
	syntax, pat := spec[:i], spec[i+1:]
	var expr string
	switch strings.ToLower(syntax) {
	case "glob":
		e, err := globRegexp(pat)
		if err != nil {
			return nil, t.throwNew("java/util/regex/PatternSyntaxException", err.Error()+" near index 0\n"+pat)
		}
		expr = e
	case "regex":
		expr = "^(?:" + pat + ")$"
	default:
		return nil, t.throwNew("java/lang/UnsupportedOperationException", "Syntax '"+syntax+"' not recognized")
	}
	re, err := regexp.Compile("(?s)" + expr)
	if err != nil {
		return nil, t.throwNew("java/util/regex/PatternSyntaxException", err.Error())
	}
	return re, nil
}

// fileTimeUnits are TimeUnit's nanoseconds.
var fileTimeUnits = map[string]int64{
	"NANOSECONDS": 1, "MICROSECONDS": 1e3, "MILLISECONDS": 1e6, "SECONDS": 1e9,
	"MINUTES": 60e9, "HOURS": 3600e9, "DAYS": 86400e9,
}

func (f *fileTime) nanos() *big.Int {
	return new(big.Int).Mul(big.NewInt(f.v), big.NewInt(fileTimeUnits[f.unit]))
}

// convertUnit is TimeUnit.convert: truncating, saturating.
func convertUnit(v int64, from, to string) int64 {
	n := new(big.Int).Mul(big.NewInt(v), big.NewInt(fileTimeUnits[from]))
	n.Quo(n, big.NewInt(fileTimeUnits[to]))
	switch {
	case n.IsInt64():
		return n.Int64()
	case n.Sign() < 0:
		return -1 << 63
	}
	return 1<<63 - 1
}

// secNanos splits a FileTime into floored seconds and nanoseconds.
func (f *fileTime) secNanos() (int64, int64) {
	n := f.nanos()
	s, r := new(big.Int).DivMod(n, big.NewInt(1e9), new(big.Int))
	return s.Int64(), r.Int64()
}

func (f *fileTime) String() string {
	s, ns := f.secNanos()
	tm := time.Unix(s, ns).UTC()
	out := tm.Format("2006-01-02T15:04:05")
	if y := tm.Year(); y > 9999 {
		out = "+" + out
	}
	if ns != 0 {
		frac := strings.TrimRight(fmt.Sprintf("%09d", ns), "0")
		out += "." + frac
	}
	return out + "Z"
}

func (t *Thread) newFileTime(v int64, unit string) *Object {
	return t.vm.newGoOf(fileTimeC, &fileTime{v, unit})
}

func (t *Thread) fileTimeOf(v Value) (*fileTime, *Object) {
	if v.R == nil {
		return nil, t.npe("")
	}
	return v.R.native.(*fileTime), nil
}

func (t *Thread) defaultFS() *Object {
	t.vm.ioMu.Lock()
	defer t.vm.ioMu.Unlock()
	if t.vm.nioFS == nil {
		t.vm.nioFS = t.vm.newGo(fsImpl, nil)
	}
	return t.vm.nioFS
}

// copyFile copies a file's bytes and permissions.
func copyFileData(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// removeExisting deletes a copy's or a move's target if it exists.
func (t *Thread) removeTarget(dst string, replace bool) *Object {
	st, err := os.Lstat(osPath(dst))
	if err != nil {
		return nil
	}
	if !replace {
		return t.fsException("java/nio/file/FileAlreadyExistsException", dst, "", "")
	}
	if st.IsDir() {
		err = syscall.Rmdir(dst)
	} else {
		err = os.Remove(dst)
	}
	if err != nil {
		return t.nioErr(dst, "", err)
	}
	return nil
}

func (t *Thread) copyPath(src, dst string, opts map[string]bool) *Object {
	for o := range opts {
		switch o {
		case "REPLACE_EXISTING", "COPY_ATTRIBUTES", "NOFOLLOW_LINKS":
		default:
			return t.throwNew("java/lang/UnsupportedOperationException", "Unsupported copy option")
		}
	}
	st, err := os.Lstat(osPath(src))
	if err == nil && st.Mode()&fs.ModeSymlink != 0 && !opts["NOFOLLOW_LINKS"] {
		st, err = os.Stat(osPath(src))
	}
	if err != nil {
		return t.nioErr(src, "", err)
	}
	if same, _ := sameFile(src, dst); same {
		return nil
	}
	if exc := t.removeTarget(dst, opts["REPLACE_EXISTING"]); exc != nil {
		return exc
	}
	switch {
	case st.IsDir():
		err = os.Mkdir(dst, st.Mode().Perm())
	case st.Mode()&fs.ModeSymlink != 0:
		var target string
		if target, err = os.Readlink(src); err == nil {
			err = os.Symlink(target, dst)
		}
	default:
		err = copyFileData(osPath(src), dst, st.Mode())
	}
	if err != nil {
		return t.nioErr(dst, "", err)
	}
	if opts["COPY_ATTRIBUTES"] {
		os.Chtimes(dst, time.Time{}, st.ModTime())
	}
	return nil
}

func sameFile(a, b string) (bool, error) {
	if a == b {
		return true, nil
	}
	sa, err := os.Stat(osPath(a))
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(osPath(b))
	if err != nil {
		return false, err
	}
	return os.SameFile(sa, sb), nil
}

func (t *Thread) movePath(src, dst string, opts map[string]bool) *Object {
	for o := range opts {
		switch o {
		case "REPLACE_EXISTING", "ATOMIC_MOVE", "NOFOLLOW_LINKS", "COPY_ATTRIBUTES":
		default:
			return t.throwNew("java/lang/UnsupportedOperationException", "Unsupported copy option")
		}
	}
	if opts["ATOMIC_MOVE"] {
		if err := os.Rename(osPath(src), dst); err != nil {
			if errors.Is(err, syscall.EXDEV) {
				return t.fsException("java/nio/file/AtomicMoveNotSupportedException", src, dst, "Invalid cross-device link")
			}
			return t.nioErr(src, dst, err)
		}
		return nil
	}
	if _, err := os.Lstat(osPath(src)); err != nil {
		return t.nioErr(src, "", err)
	}
	if same, _ := sameFile(src, dst); same {
		return nil
	}
	if exc := t.removeTarget(dst, opts["REPLACE_EXISTING"]); exc != nil {
		return exc
	}
	err := os.Rename(osPath(src), dst)
	if errors.Is(err, syscall.EXDEV) {
		if exc := t.copyPath(src, dst, map[string]bool{"COPY_ATTRIBUTES": true, "NOFOLLOW_LINKS": true}); exc != nil {
			return exc
		}
		err = os.RemoveAll(osPath(src))
	}
	if err != nil {
		return t.nioErr(src, dst, err)
	}
	return nil
}

// walkPaths lists a tree depth first, a directory before its entries,
// down to maxDepth.
func (t *Thread) walkPaths(start string, maxDepth int, follow bool, fn func(p string, a *fileAttrs) *Object) *Object {
	var walk func(p string, depth int) *Object
	walk = func(p string, depth int) *Object {
		a, err := statAttrs(p, !follow)
		if err != nil {
			return t.nioErr(p, "", err)
		}
		if exc := fn(p, a); exc != nil {
			return exc
		}
		if depth >= maxDepth || !a.mode.IsDir() {
			return nil
		}
		names, exc := t.listDir(p)
		if exc != nil {
			return exc
		}
		for _, n := range names {
			if exc := walk(resolveNames(p, n), depth+1); exc != nil {
				return exc
			}
		}
		return nil
	}
	return walk(start, 0)
}

// streamOf returns a Stream over objects.
func (t *Thread) streamOfObjects(xs []*Object) (Value, *Object) {
	l := t.newArrayList(xs)
	return t.vcall(l, "stream", "()Ljava/util/stream/Stream;")
}

func (t *Thread) newAttrs(a *fileAttrs) *Object { return t.vm.newGo(attrsImpl, a) }

// visit is walkFileTree's walk; it returns the visitor's result's name.
func (t *Thread) visitTree(p string, depth, maxDepth int, follow bool, v *Object) (string, *Object) {
	call := func(name, desc string, args ...Value) (string, *Object) {
		r, exc := t.vcall(v, name, desc, args...)
		if exc != nil {
			return "", exc
		}
		if r.R == nil {
			return "", t.npe("")
		}
		return GoString(enumOf(r.R).name), nil
	}
	const (
		visitD  = "(Ljava/lang/Object;Ljava/nio/file/attribute/BasicFileAttributes;)Ljava/nio/file/FileVisitResult;"
		failedD = "(Ljava/lang/Object;Ljava/io/IOException;)Ljava/nio/file/FileVisitResult;"
	)
	path := Ref(t.newPath(p))
	a, err := statAttrs(p, !follow)
	if err != nil && follow {
		a, err = statAttrs(p, true)
	}
	if err != nil {
		return call("visitFileFailed", failedD, path, Ref(t.nioErr(p, "", err)))
	}
	if depth >= maxDepth || !a.mode.IsDir() {
		return call("visitFile", visitD, path, Ref(t.newAttrs(a)))
	}
	names, exc := t.listDir(p)
	if exc != nil {
		return call("visitFileFailed", failedD, path, Ref(exc))
	}
	r, exc := call("preVisitDirectory", visitD, path, Ref(t.newAttrs(a)))
	if exc != nil || r != "CONTINUE" {
		if r == "SKIP_SUBTREE" {
			r = "CONTINUE"
		}
		return r, exc
	}
	for _, n := range names {
		r, exc := t.visitTree(resolveNames(p, n), depth+1, maxDepth, follow, v)
		if exc != nil || r == "TERMINATE" {
			return r, exc
		}
		if r == "SKIP_SIBLINGS" {
			break
		}
	}
	return call("postVisitDirectory", failedD, path, Value{})
}

// posixNames are PosixFilePermission's constants, in ordinal order:
// bit 8 down to bit 0 of a mode.
var posixNames = []string{"OWNER_READ", "OWNER_WRITE", "OWNER_EXECUTE", "GROUP_READ", "GROUP_WRITE", "GROUP_EXECUTE", "OTHERS_READ", "OTHERS_WRITE", "OTHERS_EXECUTE"}

func (t *Thread) permSet(mode fs.FileMode) (*Object, *Object) {
	var xs []*Object
	for i, n := range posixNames {
		if mode&(1<<(8-i)) != 0 {
			o, exc := t.staticRef("java/nio/file/attribute/PosixFilePermission", n)
			if exc != nil {
				return nil, exc
			}
			xs = append(xs, o)
		}
	}
	return t.newColl("java/util/HashSet", xs)
}

func (t *Thread) permMode(set *Object) (fs.FileMode, *Object) {
	xs, exc := t.elems(set)
	if exc != nil {
		return 0, exc
	}
	var m fs.FileMode
	for _, x := range xs {
		if x == nil {
			return 0, t.npe("")
		}
		e, ok := x.native.(*enumState)
		if !ok {
			return 0, t.throwNew("java/lang/ClassCastException", "")
		}
		m |= 1 << (8 - e.ordinal)
	}
	return m, nil
}

func permString(m fs.FileMode) string {
	const rwx = "rwxrwxrwx"
	b := []byte("---------")
	for i := 0; i < 9; i++ {
		if m&(1<<(8-i)) != 0 {
			b[i] = rwx[i]
		}
	}
	return string(b)
}

// applyAttrs applies FileAttributes given at creation: posix
// permissions only.
func (t *Thread) applyAttrs(p string, attrs *Object) *Object {
	if attrs == nil {
		return nil
	}
	for _, a := range attrs.native.([]*Object) {
		if a == nil {
			return t.npe("")
		}
		n, exc := t.vcall(a, "name", "()Ljava/lang/String;")
		if exc != nil {
			return exc
		}
		if jstr(n) != "posix:permissions" {
			return t.throwNew("java/lang/UnsupportedOperationException", "'"+jstr(n)+"' not supported as initial attribute")
		}
		v, exc := t.vcall(a, "value", "()Ljava/lang/Object;")
		if exc != nil {
			return exc
		}
		m, exc := t.permMode(v.R)
		if exc != nil {
			return exc
		}
		os.Chmod(osPath(p), m)
	}
	return nil
}

// attrValue returns a "basic" or "posix" attribute's value.
func (t *Thread) attrValue(a *fileAttrs, name string) (Value, bool, *Object) {
	switch name {
	case "lastModifiedTime":
		return Ref(t.newFileTime(a.mod, "NANOSECONDS")), true, nil
	case "lastAccessTime":
		return Ref(t.newFileTime(a.acc, "NANOSECONDS")), true, nil
	case "creationTime":
		return Ref(t.newFileTime(a.mod, "NANOSECONDS")), true, nil
	case "size":
		return Ref(t.vm.box(Long(a.size), 'J')), true, nil
	case "isRegularFile":
		return Ref(t.vm.box(Bool(a.mode.IsRegular()), 'Z')), true, nil
	case "isDirectory":
		return Ref(t.vm.box(Bool(a.mode.IsDir()), 'Z')), true, nil
	case "isSymbolicLink":
		return Ref(t.vm.box(Bool(a.mode&fs.ModeSymlink != 0), 'Z')), true, nil
	case "isOther":
		return Ref(t.vm.box(Bool(!a.mode.IsRegular() && !a.mode.IsDir() && a.mode&fs.ModeSymlink == 0), 'Z')), true, nil
	case "fileKey":
		return t.str(fmt.Sprintf("(dev=%x,ino=%d)", a.dev, a.ino)), true, nil
	case "permissions":
		o, exc := t.permSet(a.mode)
		return Ref(o), true, exc
	case "owner":
		return Ref(t.newPrincipal(a.uid, false)), true, nil
	case "group":
		return Ref(t.newPrincipal(a.gid, true)), true, nil
	}
	return Value{}, false, nil
}

var basicAttrNames = []string{"lastModifiedTime", "lastAccessTime", "creationTime", "size", "isRegularFile", "isDirectory", "isSymbolicLink", "isOther", "fileKey"}

// splitAttr splits "view:names" into the view and the names.
func (t *Thread) splitAttr(spec string) (string, []string, *Object) {
	view, names := "basic", spec
	if i := strings.IndexByte(spec, ':'); i >= 0 {
		view, names = spec[:i], spec[i+1:]
	}
	if view != "basic" && view != "posix" && view != "unix" {
		return "", nil, t.throwNew("java/lang/UnsupportedOperationException", "View '"+view+"' not available")
	}
	return view, strings.Split(names, ","), nil
}

func (t *Thread) setAttr(p, spec string, v Value) *Object {
	view, names, exc := t.splitAttr(spec)
	if exc != nil {
		return exc
	}
	if len(names) != 1 {
		return t.throwNew("java/lang/IllegalArgumentException", "'"+spec+"' not recognized")
	}
	switch names[0] {
	case "lastModifiedTime", "lastAccessTime":
		ft, exc := t.fileTimeOf(v)
		if exc != nil {
			return exc
		}
		s, ns := ft.secNanos()
		tm := time.Unix(s, ns)
		var err error
		if names[0] == "lastModifiedTime" {
			err = os.Chtimes(osPath(p), time.Time{}, tm)
		} else {
			err = os.Chtimes(osPath(p), tm, time.Time{})
		}
		if err != nil {
			return t.nioErr(p, "", err)
		}
	case "creationTime":
	case "permissions":
		if view == "basic" {
			return t.throwNew("java/lang/IllegalArgumentException", "'"+names[0]+"' not recognized")
		}
		m, exc := t.permMode(v.R)
		if exc != nil {
			return exc
		}
		if err := os.Chmod(osPath(p), m); err != nil {
			return t.nioErr(p, "", err)
		}
	default:
		return t.throwNew("java/lang/IllegalArgumentException", "'"+names[0]+"' not recognized")
	}
	return nil
}

func hasOpt(t *Thread, arr *Object, name string) (bool, *Object) {
	opts, exc := t.options(arr)
	return opts[name], exc
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	str := func(t *Thread, v Value) (string, *Object) {
		if v.R == nil {
			return "", t.npe("")
		}
		return GoString(v.R), nil
	}
	pp := func(a []Value) string { return a[0].R.native.(*upath).s }
	pathRes := func(t *Thread, s string) (Value, *Object) { return Ref(t.newPath(s)), nil }
	pathOrNull := func(t *Thread, s string, ok bool) (Value, *Object) {
		if !ok {
			return Value{}, nil
		}
		return Ref(t.newPath(s)), nil
	}

	// getPath is FileSystem.getPath and Path.of.
	getPath := func(t *Thread, first, more Value) (Value, *Object) {
		s, exc := str(t, first)
		if exc != nil {
			return void, exc
		}
		if more.R != nil {
			var b strings.Builder
			b.WriteString(s)
			for _, m := range more.R.native.([]*Object) {
				if m == nil {
					return void, t.npe("")
				}
				if seg := GoString(m); seg != "" {
					if b.Len() > 0 {
						b.WriteByte('/')
					}
					b.WriteString(seg)
				}
			}
			s = b.String()
		}
		p, exc := t.parsePath(s)
		if exc != nil {
			return void, exc
		}
		return pathRes(t, p)
	}
	fromURI := func(t *Thread, u Value) (Value, *Object) {
		if u.R == nil {
			return void, t.npe("")
		}
		scheme, exc := t.vcall(u.R, "getScheme", "()Ljava/lang/String;")
		if exc != nil {
			return void, exc
		}
		if scheme.R == nil {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Missing scheme")
		}
		if !strings.EqualFold(jstr(scheme), "file") {
			return void, t.throwNew("java/nio/file/FileSystemNotFoundException", "Provider \""+jstr(scheme)+"\" not installed")
		}
		p, exc := t.vcall(u.R, "getPath", "()Ljava/lang/String;")
		if exc != nil {
			return void, exc
		}
		if p.R == nil || jstr(p) == "" {
			return void, t.throwNew("java/lang/IllegalArgumentException", "URI path component is empty")
		}
		return pathRes(t, normalizePath(jstr(p)))
	}

	const (
		strArr  = "[Ljava/lang/String;"
		linkA   = "[Ljava/nio/file/LinkOption;"
		openA   = "[Ljava/nio/file/OpenOption;"
		copyA   = "[Ljava/nio/file/CopyOption;"
		attrA   = "[Ljava/nio/file/attribute/FileAttribute;"
		visitA  = "[Ljava/nio/file/FileVisitOption;"
		csD     = "Ljava/nio/charset/Charset;"
		streamD = "Ljava/util/stream/Stream;"
	)
	reg("java/nio/file/Path",
		"of(Ljava/lang/String;"+strArr+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return getPath(t, a[0], a[1]) }),
		"of(Ljava/net/URI;)"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return fromURI(t, a[0]) }),
	)
	reg("java/nio/file/Paths",
		"get(Ljava/lang/String;"+strArr+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return getPath(t, a[0], a[1]) }),
		"get(Ljava/net/URI;)"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return fromURI(t, a[0]) }),
	)
	reg("java/io/File", "toURI()Ljava/net/URI;", nat(func(t *Thread, a []Value) (Value, *Object) {
		u, exc := t.construct("java/net/URI", "(Ljava/lang/String;)V", t.str(fileURI(absPath(filePathOf(a[0].R)), "file:")))
		return Ref(u), exc
	}))
	reg("java/io/File", "toPath()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
		p, exc := t.parsePath(filePathOf(a[0].R))
		if exc != nil {
			return void, exc
		}
		return pathRes(t, p)
	}))

	// Path's default methods, for any Path.
	viaPath := func(f func(t *Thread, s, o string) (Value, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.pathOf(a[0])
			if exc != nil {
				return void, exc
			}
			var o string
			if a[1].R != nil {
				if _, ok := a[1].R.native.(*upath); ok {
					o, exc = t.pathOf(a[1])
				} else {
					o, exc = str(t, a[1])
					if exc == nil {
						o, exc = t.parsePath(o)
					}
				}
			} else {
				exc = t.npe("")
			}
			if exc != nil {
				return void, exc
			}
			return f(t, s, o)
		})
	}
	resolve := viaPath(func(t *Thread, s, o string) (Value, *Object) { return pathRes(t, resolveNames(s, o)) })
	sibling := viaPath(func(t *Thread, s, o string) (Value, *Object) {
		if par, ok := parentPath(s); ok && s != "" && s != "/" {
			return pathRes(t, resolveNames(par, o))
		}
		return pathRes(t, o)
	})
	starts := viaPath(func(t *Thread, s, o string) (Value, *Object) { return Bool(pathStartsWith(s, o)), nil })
	ends := viaPath(func(t *Thread, s, o string) (Value, *Object) { return Bool(pathEndsWith(s, o)), nil })
	toFile := nat(func(t *Thread, a []Value) (Value, *Object) {
		s, exc := t.pathOf(a[0])
		if exc != nil {
			return void, exc
		}
		return Ref(t.newFile(s)), nil
	})
	iter := nat(func(t *Thread, a []Value) (Value, *Object) {
		s, exc := t.pathOf(a[0])
		if exc != nil {
			return void, exc
		}
		var xs []*Object
		if s != "/" {
			for _, n := range pathNames(s) {
				xs = append(xs, t.newPath(n))
			}
		}
		return t.vcall(t.newFixedList(xs, true), "iterator", "()Ljava/util/Iterator;")
	})
	defaults := []any{
		"startsWith(Ljava/lang/String;)Z", starts,
		"endsWith(Ljava/lang/String;)Z", ends,
		"resolve(Ljava/lang/String;)" + pathD, resolve,
		"resolveSibling(" + pathD + ")" + pathD, sibling,
		"resolveSibling(Ljava/lang/String;)" + pathD, sibling,
		"toFile()Ljava/io/File;", toFile,
		"iterator()Ljava/util/Iterator;", iter,
	}
	reg("java/nio/file/Path", defaults...)

	cmpPath := nat(func(t *Thread, a []Value) (Value, *Object) {
		o, exc := t.pathOf(a[1])
		if exc != nil {
			return void, exc
		}
		return Int(int32(strings.Compare(pp(a), o))), nil
	})
	normalize := nat(func(t *Thread, a []Value) (Value, *Object) { return pathRes(t, normalizeNames(pp(a))) })
	unixPathMethods = append(defaults,
		"getFileSystem()Ljava/nio/file/FileSystem;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.defaultFS()), nil }),
		"isAbsolute()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(strings.HasPrefix(pp(a), "/")), nil }),
		"getRoot()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return pathOrNull(t, "/", strings.HasPrefix(pp(a), "/")) }),
		"getFileName()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := pp(a)
			switch s {
			case "":
				return a[0], nil
			case "/":
				return Value{}, nil
			}
			ns := pathNames(s)
			return pathRes(t, ns[len(ns)-1])
		}),
		"getParent()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			s := pp(a)
			if s == "" || s == "/" {
				return Value{}, nil
			}
			p, ok := parentPath(s)
			return pathOrNull(t, p, ok && p != "")
		}),
		"getNameCount()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if pp(a) == "/" {
				return Int(0), nil
			}
			return Int(int32(len(pathNames(pp(a))))), nil
		}),
		"getName(I)"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			ns := pathNames(pp(a))
			if pp(a) == "/" {
				ns = nil
			}
			i := int(a[1].I())
			if i < 0 || i >= len(ns) {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			return pathRes(t, ns[i])
		}),
		"subpath(II)"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			ns := pathNames(pp(a))
			if pp(a) == "/" {
				ns = nil
			}
			b, e := int(a[1].I()), int(a[2].I())
			if b < 0 || b >= len(ns) || e > len(ns) || b >= e {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			return pathRes(t, strings.Join(ns[b:e], "/"))
		}),
		"startsWith("+pathD+")Z", starts,
		"endsWith("+pathD+")Z", ends,
		"normalize()"+pathD, normalize,
		"resolve("+pathD+")"+pathD, resolve,
		"relativize("+pathD+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			if strings.HasPrefix(pp(a), "/") != strings.HasPrefix(o, "/") {
				return void, t.throwNew("java/lang/IllegalArgumentException", "'other' is different type of Path")
			}
			r, ok := relativizeNames(pp(a), o)
			if !ok {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Unable to compute relative  path from "+pp(a)+" to "+o)
			}
			return pathRes(t, r)
		}),
		"toUri()Ljava/net/URI;", nat(func(t *Thread, a []Value) (Value, *Object) {
			u, exc := t.construct("java/net/URI", "(Ljava/lang/String;)V", t.str(fileURI(absPath(pp(a)), "file://")))
			return Ref(u), exc
		}),
		"toAbsolutePath()"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return pathRes(t, absPath(pp(a))) }),
		"toRealPath("+linkA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			p := absPath(pp(a))
			if _, err := os.Lstat(p); err != nil {
				return void, t.nioErr(pp(a), "", err)
			}
			nofollow, exc := hasOpt(t, a[1].R, "NOFOLLOW_LINKS")
			if exc != nil {
				return void, exc
			}
			if nofollow {
				return pathRes(t, normalizeNames(p))
			}
			r, err := filepath.EvalSymlinks(p)
			if err != nil {
				return void, t.nioErr(pp(a), "", err)
			}
			return pathRes(t, r)
		}),
		"compareTo("+pathD+")I", cmpPath,
		"compareTo(Ljava/lang/Object;)I", cmpPath,
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeOrNil().(*upath)
			return Bool(ok && o.s == pp(a)), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			h := int32(0)
			for _, c := range []byte(pp(a)) {
				h = 31*h + int32(c)
			}
			return Int(h), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pp(a)), nil }),
	)
	defGoClass(pathImpl, "", []string{"java/nio/file/Path"}, unixPathMethods...)

	// The default FileSystem.
	defGoClass(fsImpl, "java/nio/file/FileSystem", nil,
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.throwNew("java/lang/UnsupportedOperationException", "")
		}),
		"isOpen()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(true), nil }),
		"isReadOnly()Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(false), nil }),
		"getSeparator()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("/"), nil }),
		"getRootDirectories()Ljava/lang/Iterable;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.newFixedList([]*Object{t.newPath("/")}, true)), nil
		}),
		"supportedFileAttributeViews()Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			var xs []*Object
			for _, n := range []string{"basic", "posix", "unix", "owner"} {
				xs = append(xs, t.vm.NewString(n))
			}
			o, exc := t.newColl("java/util/HashSet", xs)
			return Ref(o), exc
		}),
		"getPath(Ljava/lang/String;"+strArr+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) { return getPath(t, a[1], a[2]) }),
		"getPathMatcher(Ljava/lang/String;)Ljava/nio/file/PathMatcher;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := str(t, a[1])
			if exc != nil {
				return void, exc
			}
			re, exc := t.pathMatcher(s)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(matchImpl, re)), nil
		}),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return t.str("sun.nio.fs.LinuxFileSystem@" + fmt.Sprintf("%x", a[0].R.IdentityHash())), nil
		}),
	)
	defGoClass(matchImpl, "", []string{"java/nio/file/PathMatcher"},
		"matches("+pathD+")Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			return Bool(a[0].R.native.(*regexp.Regexp).MatchString(s)), nil
		}),
	)
	reg("java/nio/file/FileSystems",
		"getDefault()Ljava/nio/file/FileSystem;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.defaultFS()), nil }),
		"getFileSystem(Ljava/net/URI;)Ljava/nio/file/FileSystem;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			s, exc := t.vcall(a[0].R, "getScheme", "()Ljava/lang/String;")
			if exc != nil {
				return void, exc
			}
			if !strings.EqualFold(jstr(s), "file") {
				return void, t.throwNew("java/nio/file/FileSystemNotFoundException", "Provider \""+jstr(s)+"\" not installed")
			}
			return Ref(t.defaultFS()), nil
		}),
	)
	noProvider := nat(func(t *Thread, a []Value) (Value, *Object) {
		return void, t.throwNew("java/nio/file/ProviderNotFoundException", "Provider not found")
	})
	for _, d := range []string{"(Ljava/net/URI;Ljava/util/Map;)", "(Ljava/net/URI;Ljava/util/Map;Ljava/lang/ClassLoader;)", "(" + pathD + "Ljava/lang/ClassLoader;)", "(" + pathD + "Ljava/util/Map;)", "(" + pathD + ")", "(" + pathD + "Ljava/util/Map;Ljava/lang/ClassLoader;)"} {
		reg("java/nio/file/FileSystems", "newFileSystem"+d+"Ljava/nio/file/FileSystem;", noProvider)
	}

	// The exceptions.
	for _, c := range []string{fsExcClass, "java/nio/file/NoSuchFileException", "java/nio/file/FileAlreadyExistsException", "java/nio/file/DirectoryNotEmptyException", "java/nio/file/NotDirectoryException", "java/nio/file/AccessDeniedException", "java/nio/file/NotLinkException", "java/nio/file/AtomicMoveNotSupportedException", "java/nio/file/FileSystemLoopException"} {
		reg(c,
			"<init>(Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				throwableOf(a[0].R).extra = &fsExc{file: a[1].R}
				t.fillInStackTrace(a[0].R)
				return void, nil
			}),
			"<init>(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
				throwableOf(a[0].R).extra = &fsExc{a[1].R, a[2].R, a[3].R}
				t.fillInStackTrace(a[0].R)
				return void, nil
			}),
		)
	}
	reg(fsExcClass,
		"getFile()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fsExcOf(a[0].R).file), nil }),
		"getOtherFile()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fsExcOf(a[0].R).other), nil }),
		"getReason()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(fsExcOf(a[0].R).reason), nil }),
		"getMessage()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			e := fsExcOf(a[0].R)
			if e.file == nil && e.other == nil {
				return Ref(e.reason), nil
			}
			var b strings.Builder
			if e.file != nil {
				b.WriteString(GoString(e.file))
			}
			if e.other != nil {
				b.WriteString(" -> " + GoString(e.other))
			}
			if e.reason != nil {
				b.WriteString(": " + GoString(e.reason))
			}
			return t.str(b.String()), nil
		}),
	)
	ipe := func(a []Value) *invalidPath {
		if e, ok := throwableOf(a[0].R).extra.(*invalidPath); ok {
			return e
		}
		return &invalidPath{index: -1}
	}
	const ipeC = "java/nio/file/InvalidPathException"
	reg(ipeC,
		"<init>(Ljava/lang/String;Ljava/lang/String;I)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			if a[3].I() < -1 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "")
			}
			throwableOf(a[0].R).extra = &invalidPath{a[1].R, a[2].R, a[3].I()}
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"<init>(Ljava/lang/String;Ljava/lang/String;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			throwableOf(a[0].R).extra = &invalidPath{a[1].R, a[2].R, -1}
			t.fillInStackTrace(a[0].R)
			return void, nil
		}),
		"getInput()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ipe(a).input), nil }),
		"getReason()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(ipe(a).reason), nil }),
		"getIndex()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(ipe(a).index), nil }),
		"getMessage()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			e := ipe(a)
			s := GoString(e.reason)
			if e.index > -1 {
				s += " at index " + itoa(e.index)
			}
			return t.str(s + ": " + GoString(e.input)), nil
		}),
	)

	// FileTime.
	ft := func(a []Value) *fileTime { return a[0].R.native.(*fileTime) }
	unitName := func(t *Thread, v Value) (string, *Object) {
		if v.R == nil {
			return "", t.npe("")
		}
		return GoString(enumOf(v.R).name), nil
	}
	cmpTime := nat(func(t *Thread, a []Value) (Value, *Object) {
		o, exc := t.fileTimeOf(a[1])
		if exc != nil {
			return void, exc
		}
		return Int(int32(ft(a).nanos().Cmp(o.nanos()))), nil
	})
	reg(fileTimeC,
		"from(JLjava/util/concurrent/TimeUnit;)"+fileTimeD, nat(func(t *Thread, a []Value) (Value, *Object) {
			u, exc := unitName(t, a[1])
			if exc != nil {
				return void, exc
			}
			return Ref(t.newFileTime(a[0].J(), u)), nil
		}),
		"fromMillis(J)"+fileTimeD, nat(func(t *Thread, a []Value) (Value, *Object) { return Ref(t.newFileTime(a[0].J(), "MILLISECONDS")), nil }),
		"to(Ljava/util/concurrent/TimeUnit;)J", nat(func(t *Thread, a []Value) (Value, *Object) {
			u, exc := unitName(t, a[1])
			if exc != nil {
				return void, exc
			}
			return Long(convertUnit(ft(a).v, ft(a).unit, u)), nil
		}),
		"toMillis()J", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Long(convertUnit(ft(a).v, ft(a).unit, "MILLISECONDS")), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeOrNil().(*fileTime)
			return Bool(ok && ft(a).nanos().Cmp(o.nanos()) == 0), nil
		}),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, ns := ft(a).secNanos()
			return Int(int32(s^int64(uint64(s)>>32)) + 51*int32(ns)), nil
		}),
		"compareTo("+fileTimeD+")I", cmpTime,
		"compareTo(Ljava/lang/Object;)I", cmpTime,
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(ft(a).String()), nil }),
	)

	// The attributes and their view.
	fa := func(a []Value) *fileAttrs { return a[0].R.native.(*fileAttrs) }
	attr := func(name string) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			v, _, exc := t.attrValue(fa(a), name)
			if exc != nil {
				return void, exc
			}
			switch name {
			case "size":
				return Long(fa(a).size), nil
			case "isRegularFile", "isDirectory", "isSymbolicLink", "isOther":
				_, u := unbox(v.R)
				return u, nil
			}
			return v, nil
		})
	}
	attrMs := []any{"fileKey()Ljava/lang/Object;", attr("fileKey")}
	for _, n := range []string{"lastModifiedTime", "lastAccessTime", "creationTime"} {
		attrMs = append(attrMs, n+"()"+fileTimeD, attr(n))
	}
	for _, n := range []string{"isRegularFile", "isDirectory", "isSymbolicLink", "isOther"} {
		attrMs = append(attrMs, n+"()Z", attr(n))
	}
	attrMs = append(attrMs, "size()J", attr("size"),
		"owner()Ljava/nio/file/attribute/UserPrincipal;", attr("owner"),
		"group()Ljava/nio/file/attribute/GroupPrincipal;", attr("group"),
		"permissions()Ljava/util/Set;", attr("permissions"))
	defGoClass(attrsImpl, "", []string{"java/nio/file/attribute/PosixFileAttributes"}, attrMs...)

	pr := func(a []Value) *principal { return a[0].R.native.(*principal) }
	defGoClass(principalImpl, "", []string{"java/nio/file/attribute/GroupPrincipal"},
		"getName()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pr(a).name), nil }),
		"toString()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(pr(a).name), nil }),
		"hashCode()I", nat(func(t *Thread, a []Value) (Value, *Object) {
			return Int(int32(pr(a).id) ^ int32(pr(a).id>>16)), nil
		}),
		"equals(Ljava/lang/Object;)Z", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, ok := a[1].R.nativeOrNil().(*principal)
			return Bool(ok && o.id == pr(a).id && o.group == pr(a).group), nil
		}),
	)

	readView := nat(func(t *Thread, a []Value) (Value, *Object) {
		v := a[0].R.native.(*attrView)
		at, err := statAttrs(v.path, v.nofollow)
		if err != nil {
			return void, t.nioErr(v.path, "", err)
		}
		return Ref(t.newAttrs(at)), nil
	})
	chown := func(t *Thread, v *attrView, p Value, group bool) *Object {
		if p.R == nil {
			return t.npe("")
		}
		pp, ok := p.R.native.(*principal)
		if !ok {
			return t.throwNew("java/nio/file/ProviderMismatchException", "")
		}
		uid, gid := -1, -1
		if group {
			gid = int(pp.id)
		} else {
			uid = int(pp.id)
		}
		var err error
		if v.nofollow {
			err = os.Lchown(osPath(v.path), uid, gid)
		} else {
			err = os.Chown(osPath(v.path), uid, gid)
		}
		if err != nil {
			return t.nioErr(v.path, "", err)
		}
		return nil
	}
	defGoClass(viewImpl, "", []string{"java/nio/file/attribute/PosixFileAttributeView"},
		"name()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(a[0].R.native.(*attrView).kind), nil }),
		"readAttributes()Ljava/nio/file/attribute/BasicFileAttributes;", readView,
		"readAttributes()Ljava/nio/file/attribute/PosixFileAttributes;", readView,
		"setPermissions(Ljava/util/Set;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := a[0].R.native.(*attrView)
			return void, t.setAttr(v.path, "posix:permissions", a[1])
		}),
		"getOwner()Ljava/nio/file/attribute/UserPrincipal;", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := a[0].R.native.(*attrView)
			at, err := statAttrs(v.path, v.nofollow)
			if err != nil {
				return void, t.nioErr(v.path, "", err)
			}
			return Ref(t.newPrincipal(at.uid, false)), nil
		}),
		"setOwner(Ljava/nio/file/attribute/UserPrincipal;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, chown(t, a[0].R.native.(*attrView), a[1], false)
		}),
		"setGroup(Ljava/nio/file/attribute/GroupPrincipal;)V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, chown(t, a[0].R.native.(*attrView), a[1], true)
		}),
		"setTimes("+fileTimeD+fileTimeD+fileTimeD+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			v := a[0].R.native.(*attrView)
			if a[1].R != nil {
				if exc := t.setAttr(v.path, "lastModifiedTime", a[1]); exc != nil {
					return void, exc
				}
			}
			if a[2].R != nil {
				if exc := t.setAttr(v.path, "lastAccessTime", a[2]); exc != nil {
					return void, exc
				}
			}
			return void, nil
		}),
	)

	// DirectoryStream.
	defGoClass(dirsImpl, "", []string{"java/nio/file/DirectoryStream"},
		"iterator()Ljava/util/Iterator;", nat(func(t *Thread, a []Value) (Value, *Object) {
			d := a[0].R.native.(*dirStream)
			if d.closed {
				return void, t.throwNew("java/lang/IllegalStateException", "Directory stream is closed")
			}
			if d.taken {
				return void, t.throwNew("java/lang/IllegalStateException", "Iterator already obtained")
			}
			d.taken = true
			return t.vcall(t.newFixedList(d.paths, true), "iterator", "()Ljava/util/Iterator;")
		}),
		"close()V", nat(func(t *Thread, a []Value) (Value, *Object) {
			a[0].R.native.(*dirStream).closed = true
			return void, nil
		}),
	)
	newDirStream := func(t *Thread, dir Value, accept func(p *Object) (bool, *Object)) (Value, *Object) {
		s, exc := t.pathOf(dir)
		if exc != nil {
			return void, exc
		}
		names, exc := t.listDir(s)
		if exc != nil {
			return void, exc
		}
		var ps []*Object
		for _, n := range names {
			p := t.newPath(resolveNames(s, n))
			if accept != nil {
				ok, exc := accept(p)
				if exc != nil {
					return void, exc
				}
				if !ok {
					continue
				}
			}
			ps = append(ps, p)
		}
		return Ref(t.vm.newGo(dirsImpl, &dirStream{paths: ps})), nil
	}

	// PosixFilePermissions.
	defGoClass(fattrImpl, "", []string{"java/nio/file/attribute/FileAttribute"},
		"name()Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str("posix:permissions"), nil }),
		"value()Ljava/lang/Object;", nat(func(t *Thread, a []Value) (Value, *Object) {
			o, exc := t.permSet(a[0].R.native.(fs.FileMode))
			return Ref(o), exc
		}),
	)
	reg("java/nio/file/attribute/PosixFilePermissions",
		"toString(Ljava/util/Set;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.permMode(a[0].R)
			if exc != nil {
				return void, exc
			}
			return t.str(permString(m)), nil
		}),
		"fromString(Ljava/lang/String;)Ljava/util/Set;", nat(func(t *Thread, a []Value) (Value, *Object) {
			s, exc := str(t, a[0])
			if exc != nil {
				return void, exc
			}
			bad := t.throwNew("java/lang/IllegalArgumentException", "Invalid mode")
			if len(s) != 9 {
				return void, bad
			}
			var m fs.FileMode
			const rwx = "rwxrwxrwx"
			for i := 0; i < 9; i++ {
				switch s[i] {
				case rwx[i]:
					m |= 1 << (8 - i)
				case '-':
				default:
					return void, bad
				}
			}
			o, exc := t.permSet(m)
			return Ref(o), exc
		}),
		"asFileAttribute(Ljava/util/Set;)Ljava/nio/file/attribute/FileAttribute;", nat(func(t *Thread, a []Value) (Value, *Object) {
			m, exc := t.permMode(a[0].R)
			if exc != nil {
				return void, exc
			}
			return Ref(t.vm.newGo(fattrImpl, m)), nil
		}),
	)

	// SimpleFileVisitor.
	cont := func(t *Thread) (Value, *Object) {
		o, exc := t.staticRef("java/nio/file/FileVisitResult", "CONTINUE")
		return Ref(o), exc
	}
	const sfv = "java/nio/file/SimpleFileVisitor"
	reg(sfv,
		"<init>()V", nat(func(t *Thread, a []Value) (Value, *Object) { return void, nil }),
		"preVisitDirectory(Ljava/lang/Object;Ljava/nio/file/attribute/BasicFileAttributes;)Ljava/nio/file/FileVisitResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return cont(t)
		}),
		"visitFile(Ljava/lang/Object;Ljava/nio/file/attribute/BasicFileAttributes;)Ljava/nio/file/FileVisitResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return cont(t)
		}),
		"visitFileFailed(Ljava/lang/Object;Ljava/io/IOException;)Ljava/nio/file/FileVisitResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil || a[2].R == nil {
				return void, t.npe("")
			}
			return void, a[2].R
		}),
		"postVisitDirectory(Ljava/lang/Object;Ljava/io/IOException;)Ljava/nio/file/FileVisitResult;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			if a[2].R != nil {
				return void, a[2].R
			}
			return cont(t)
		}),
	)

	// Files.
	path1 := func(f func(t *Thread, p string, a []Value) (Value, *Object)) Native {
		return nat(func(t *Thread, a []Value) (Value, *Object) {
			p, exc := t.pathOf(a[0])
			if exc != nil {
				return void, exc
			}
			return f(t, p, a)
		})
	}
	nofollowOf := func(t *Thread, arr *Object) (bool, *Object) { return hasOpt(t, arr, "NOFOLLOW_LINKS") }
	statIs := func(test func(m fs.FileMode) bool) Native {
		return path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			nf, exc := nofollowOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			st, err := statAttrs(p, nf)
			return Bool(err == nil && test(st.mode)), nil
		})
	}
	access := func(mode uint32) Native {
		return path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return Bool(canAccess(osPath(p), mode)), nil
		})
	}
	charsetArg := func(t *Thread, v Value) (string, *Object) {
		if v.R == nil {
			return "", t.npe("")
		}
		return t.charsetOf(v.R)
	}
	readString := func(t *Thread, p string, cs string) (Value, *Object) {
		b, exc := t.readFile(p)
		if exc != nil {
			return void, exc
		}
		s, exc := t.decodeStrict(b, cs)
		if exc != nil {
			return void, exc
		}
		return t.newString(s), nil
	}
	readLines := func(t *Thread, p string, cs string) ([]*Object, *Object) {
		b, exc := t.readFile(p)
		if exc != nil {
			return nil, exc
		}
		s, exc := t.decodeStrict(b, cs)
		if exc != nil {
			return nil, exc
		}
		var xs []*Object
		for _, l := range splitLines(s) {
			xs = append(xs, t.vm.NewStringUTF16(l))
		}
		return xs, nil
	}
	writeLines := func(t *Thread, p string, lines Value, cs string, opts *Object) (Value, *Object) {
		if lines.R == nil {
			return void, t.npe("")
		}
		var data []byte
		exc := t.forEach(lines.R, func(e *Object) *Object {
			s, exc := t.charSeq(e)
			if exc != nil {
				return exc
			}
			data = append(data, encodeChars(append(s, '\n'), cs, len(data) == 0)...)
			return nil
		})
		if exc != nil {
			return void, exc
		}
		return void, t.writeFile(p, data, opts)
	}
	writeString := func(t *Thread, p string, csq Value, cs string, opts *Object) *Object {
		s, exc := t.charSeq(csq.R)
		if exc != nil {
			return exc
		}
		if !canEncode(cs, s) {
			for i, c := range s {
				if !canEncode(cs, []uint16{c}) {
					_ = i
					return t.codingExc(c >= 0xD800 && c <= 0xDFFF, 1)
				}
			}
		}
		return t.writeFile(p, encodeChars(s, cs, true), opts)
	}
	newIn := func(t *Thread, p string, arr *Object) (*Object, *Object) {
		opts, exc := t.options(arr)
		if exc != nil {
			return nil, exc
		}
		for _, o := range []string{"APPEND", "WRITE"} {
			if opts[o] {
				return nil, t.throwNew("java/lang/UnsupportedOperationException", "'"+o+"' not allowed")
			}
		}
		f, exc := t.openPath(p, opts, false)
		if exc != nil {
			return nil, exc
		}
		o, exc := t.allocInit("java/io/FileInputStream")
		if exc != nil {
			return nil, exc
		}
		o.native = &fileStream{f: f}
		return o, nil
	}
	newOut := func(t *Thread, p string, arr *Object) (*Object, *Object) {
		opts, exc := t.writeOpts(arr)
		if exc != nil {
			return nil, exc
		}
		f, exc := t.openPath(p, opts, true)
		if exc != nil {
			return nil, exc
		}
		o, exc := t.allocInit("java/io/FileOutputStream")
		if exc != nil {
			return nil, exc
		}
		o.native = &fileStream{f: f}
		return o, nil
	}
	newReader := func(t *Thread, p string, cs Value) (Value, *Object) {
		in, exc := newIn(t, p, nil)
		if exc != nil {
			return void, exc
		}
		r, exc := t.construct("java/io/InputStreamReader", "(Ljava/io/InputStream;"+csD+")V", Ref(in), cs)
		if exc != nil {
			return void, exc
		}
		br, exc := t.construct("java/io/BufferedReader", "(Ljava/io/Reader;)V", Ref(r))
		return Ref(br), exc
	}
	newWriter := func(t *Thread, p string, cs string, opts *Object) (Value, *Object) {
		out, exc := newOut(t, p, opts)
		if exc != nil {
			return void, exc
		}
		return Ref(t.newBufWriter(t.newOSWriter(out, cs))), nil
	}
	createTemp := func(t *Thread, dir Value, hasDir bool, prefix, suffix Value, attrs *Object, isDir bool) (Value, *Object) {
		d := os.TempDir()
		if v, ok := t.vm.prop("java.io.tmpdir"); ok && v != "" {
			d = v
		}
		var base string
		if hasDir {
			s, exc := t.pathOf(dir)
			if exc != nil {
				return void, exc
			}
			d, base = osPath(s), s
		}
		pre, suf := "", ".tmp"
		if prefix.R != nil {
			pre = jstr(prefix)
		}
		if isDir {
			suf = ""
		} else if suffix.R != nil {
			suf = jstr(suffix)
		}
		if strings.ContainsRune(pre+suf, '/') {
			return void, t.throwNew("java/lang/IllegalArgumentException", "Invalid prefix or suffix")
		}
		var name string
		var err error
		if isDir {
			name, err = os.MkdirTemp(d, strings.ReplaceAll(pre, "*", "")+"*")
		} else {
			var f *os.File
			if f, err = os.CreateTemp(d, strings.ReplaceAll(pre, "*", "")+"*"+strings.ReplaceAll(suf, "*", "")); err == nil {
				name = f.Name()
				f.Close()
			}
		}
		if err != nil {
			return void, t.nioErr(d, "", err)
		}
		p := name
		if hasDir {
			p = resolveNames(base, filepath.Base(name))
		}
		if exc := t.applyAttrs(name, attrs); exc != nil {
			return void, exc
		}
		return pathRes(t, p)
	}
	walkStream := func(t *Thread, start string, maxDepth int, opts *Object, test func(p *Object, a *fileAttrs) (bool, *Object)) (Value, *Object) {
		if maxDepth < 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "'maxDepth' is negative")
		}
		follow, exc := hasOpt(t, opts, "FOLLOW_LINKS")
		if exc != nil {
			return void, exc
		}
		var xs []*Object
		exc = t.walkPaths(start, maxDepth, follow, func(p string, a *fileAttrs) *Object {
			o := t.newPath(p)
			if test != nil {
				ok, exc := test(o, a)
				if exc != nil || !ok {
					return exc
				}
			}
			xs = append(xs, o)
			return nil
		})
		if exc != nil {
			return void, exc
		}
		return t.streamOfObjects(xs)
	}
	linesStream := func(t *Thread, p string, cs string) (Value, *Object) {
		xs, exc := readLines(t, p, cs)
		if exc != nil {
			return void, exc
		}
		return t.streamOfObjects(xs)
	}
	utf8cs := func(t *Thread) Value { return Ref(t.vm.charset("UTF-8")) }

	reg("java/nio/file/Files",
		"newInputStream("+pathD+openA+")Ljava/io/InputStream;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			o, exc := newIn(t, p, a[1].R)
			return Ref(o), exc
		}),
		"newOutputStream("+pathD+openA+")Ljava/io/OutputStream;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			o, exc := newOut(t, p, a[1].R)
			return Ref(o), exc
		}),
		"newByteChannel("+pathD+"Ljava/util/Set;"+attrA+")Ljava/nio/channels/SeekableByteChannel;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			opts, exc := t.setOptions(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.openChannel(p, opts, a[2].R)
		}),
		"newByteChannel("+pathD+openA+")Ljava/nio/channels/SeekableByteChannel;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			opts, exc := t.options(a[1].R)
			if exc != nil {
				return void, exc
			}
			return t.openChannel(p, opts, nil)
		}),
		"newDirectoryStream("+pathD+")Ljava/nio/file/DirectoryStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			return newDirStream(t, a[0], nil)
		}),
		"newDirectoryStream("+pathD+"Ljava/lang/String;)Ljava/nio/file/DirectoryStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			g, exc := str(t, a[1])
			if exc != nil {
				return void, exc
			}
			if g == "*" {
				return newDirStream(t, a[0], nil)
			}
			re, exc := t.pathMatcher("glob:" + g)
			if exc != nil {
				return void, exc
			}
			return newDirStream(t, a[0], func(p *Object) (bool, *Object) {
				ns := pathNames(p.native.(*upath).s)
				return re.MatchString(ns[len(ns)-1]), nil
			})
		}),
		"newDirectoryStream("+pathD+"Ljava/nio/file/DirectoryStream$Filter;)Ljava/nio/file/DirectoryStream;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return newDirStream(t, a[0], func(p *Object) (bool, *Object) {
				v, exc := t.vcall(a[1].R, "accept", "(Ljava/lang/Object;)Z", Ref(p))
				return v.Z(), exc
			})
		}),
		"createFile("+pathD+attrA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			f, err := os.OpenFile(osPath(p), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			f.Close()
			return a[0], t.applyAttrs(p, a[1].R)
		}),
		"createDirectory("+pathD+attrA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if err := os.Mkdir(osPath(p), 0o777); err != nil {
				return void, t.nioErr(p, "", err)
			}
			return a[0], t.applyAttrs(p, a[1].R)
		}),
		"createDirectories("+pathD+attrA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if st, err := os.Stat(osPath(p)); err == nil {
				if st.IsDir() {
					return a[0], nil
				}
				return void, t.fsException("java/nio/file/FileAlreadyExistsException", p, "", "")
			}
			if err := os.MkdirAll(osPath(p), 0o777); err != nil {
				var pe *fs.PathError
				if errors.As(err, &pe) && errors.Is(err, syscall.ENOTDIR) {
					return void, t.fsException("java/nio/file/FileAlreadyExistsException", pe.Path, "", "")
				}
				return void, t.nioErr(p, "", err)
			}
			return a[0], t.applyAttrs(p, a[1].R)
		}),
		"createTempFile("+pathD+"Ljava/lang/String;Ljava/lang/String;"+attrA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return createTemp(t, a[0], true, a[1], a[2], a[3].R, false)
		}),
		"createTempFile(Ljava/lang/String;Ljava/lang/String;"+attrA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return createTemp(t, Value{}, false, a[0], a[1], a[2].R, false)
		}),
		"createTempDirectory("+pathD+"Ljava/lang/String;"+attrA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return createTemp(t, a[0], true, a[1], Value{}, a[2].R, true)
		}),
		"createTempDirectory(Ljava/lang/String;"+attrA+")"+pathD, nat(func(t *Thread, a []Value) (Value, *Object) {
			return createTemp(t, Value{}, false, a[0], Value{}, a[1].R, true)
		}),
		"createSymbolicLink("+pathD+pathD+attrA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			target, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			if err := os.Symlink(target, osPath(p)); err != nil {
				return void, t.nioErr(p, "", err)
			}
			return a[0], nil
		}),
		"createLink("+pathD+pathD+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			existing, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			if err := os.Link(osPath(existing), osPath(p)); err != nil {
				return void, t.nioErr(p, existing, err)
			}
			return a[0], nil
		}),
		"delete("+pathD+")V", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			st, err := os.Lstat(osPath(p))
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			if st.IsDir() {
				err = syscall.Rmdir(osPath(p))
			} else {
				err = syscall.Unlink(osPath(p))
			}
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return void, nil
		}),
		"deleteIfExists("+pathD+")Z", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			st, err := os.Lstat(osPath(p))
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return Bool(false), nil
				}
				return void, t.nioErr(p, "", err)
			}
			if st.IsDir() {
				err = syscall.Rmdir(osPath(p))
			} else {
				err = syscall.Unlink(osPath(p))
			}
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return Bool(false), nil
				}
				return void, t.nioErr(p, "", err)
			}
			return Bool(true), nil
		}),
		"copy("+pathD+pathD+copyA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			dst, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			opts, exc := t.options(a[2].R)
			if exc != nil {
				return void, exc
			}
			return a[1], t.copyPath(p, dst, opts)
		}),
		"move("+pathD+pathD+copyA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			dst, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			opts, exc := t.options(a[2].R)
			if exc != nil {
				return void, exc
			}
			return a[1], t.movePath(p, dst, opts)
		}),
		"readSymbolicLink("+pathD+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			s, err := os.Readlink(osPath(p))
			if err != nil {
				if errors.Is(err, syscall.EINVAL) {
					return void, t.fsException("java/nio/file/NotLinkException", p, "", "")
				}
				return void, t.nioErr(p, "", err)
			}
			return pathRes(t, normalizePath(s))
		}),
		"isSameFile("+pathD+pathD+")Z", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			o, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			same, err := sameFile(p, o)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return Bool(same), nil
		}),
		"mismatch("+pathD+pathD+")J", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			o, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			x, exc := t.readFile(p)
			if exc != nil {
				return void, exc
			}
			y, exc := t.readFile(o)
			if exc != nil {
				return void, exc
			}
			n := min(len(x), len(y))
			for i := 0; i < n; i++ {
				if x[i] != y[i] {
					return Long(int64(i)), nil
				}
			}
			if len(x) != len(y) {
				return Long(int64(n)), nil
			}
			return Long(-1), nil
		}),
		"isHidden("+pathD+")Z", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			ns := pathNames(p)
			return Bool(p != "/" && strings.HasPrefix(ns[len(ns)-1], ".")), nil
		}),
		"probeContentType("+pathD+")Ljava/lang/String;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			typ := mime.TypeByExtension(filepath.Ext(p))
			if i := strings.IndexByte(typ, ';'); i >= 0 {
				typ = typ[:i]
			}
			if typ == "" {
				return Value{}, nil
			}
			return t.str(typ), nil
		}),
		"getFileAttributeView("+pathD+"Ljava/lang/Class;"+linkA+")Ljava/nio/file/attribute/FileAttributeView;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			c, ok := a[1].R.nativeOrNil().(*Class)
			if !ok {
				return void, t.npe("")
			}
			nf, exc := nofollowOf(t, a[2].R)
			if exc != nil {
				return void, exc
			}
			kind := map[string]string{
				"java/nio/file/attribute/BasicFileAttributeView": "basic",
				"java/nio/file/attribute/FileAttributeView":      "basic",
				"java/nio/file/attribute/PosixFileAttributeView": "posix",
				"java/nio/file/attribute/FileOwnerAttributeView": "owner",
			}[c.Name]
			if kind == "" {
				return Value{}, nil
			}
			return Ref(t.vm.newGo(viewImpl, &attrView{p, nf, kind})), nil
		}),
		"readAttributes("+pathD+"Ljava/lang/Class;"+linkA+")Ljava/nio/file/attribute/BasicFileAttributes;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			c, ok := a[1].R.nativeOrNil().(*Class)
			if !ok {
				return void, t.npe("")
			}
			if c.Name != "java/nio/file/attribute/BasicFileAttributes" && c.Name != "java/nio/file/attribute/PosixFileAttributes" {
				return void, t.throwNew("java/lang/UnsupportedOperationException", "")
			}
			nf, exc := nofollowOf(t, a[2].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return Ref(t.newAttrs(at)), nil
		}),
		"setAttribute("+pathD+"Ljava/lang/String;Ljava/lang/Object;"+linkA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			s, exc := str(t, a[1])
			if exc != nil {
				return void, exc
			}
			return a[0], t.setAttr(p, s, a[2])
		}),
		"getAttribute("+pathD+"Ljava/lang/String;"+linkA+")Ljava/lang/Object;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			s, exc := str(t, a[1])
			if exc != nil {
				return void, exc
			}
			_, names, exc := t.splitAttr(s)
			if exc != nil {
				return void, exc
			}
			if len(names) != 1 || names[0] == "*" {
				return void, t.throwNew("java/lang/IllegalArgumentException", "'"+s+"' not recognized")
			}
			nf, exc := nofollowOf(t, a[2].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			v, ok, exc := t.attrValue(at, names[0])
			if exc != nil {
				return void, exc
			}
			if !ok {
				return void, t.throwNew("java/lang/IllegalArgumentException", "'"+names[0]+"' not recognized")
			}
			return v, nil
		}),
		"readAttributes("+pathD+"Ljava/lang/String;"+linkA+")Ljava/util/Map;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			s, exc := str(t, a[1])
			if exc != nil {
				return void, exc
			}
			view, names, exc := t.splitAttr(s)
			if exc != nil {
				return void, exc
			}
			nf, exc := nofollowOf(t, a[2].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			m, exc := t.construct("java/util/HashMap", "()V")
			if exc != nil {
				return void, exc
			}
			put := func(n string) (bool, *Object) {
				v, ok, exc := t.attrValue(at, n)
				if exc != nil || !ok {
					return ok, exc
				}
				_, exc = t.vcall(m, "put", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", t.str(n), v)
				return true, exc
			}
			for _, n := range names {
				if n == "*" {
					all := basicAttrNames
					if view != "basic" {
						all = append(append([]string{}, basicAttrNames...), "permissions")
					}
					for _, x := range all {
						if _, exc := put(x); exc != nil {
							return void, exc
						}
					}
					continue
				}
				if n == "permissions" && view == "basic" {
					return void, t.throwNew("java/lang/IllegalArgumentException", "'"+n+"' not recognized")
				}
				ok, exc := put(n)
				if exc != nil {
					return void, exc
				}
				if !ok {
					return void, t.throwNew("java/lang/IllegalArgumentException", "'"+n+"' not recognized")
				}
			}
			return Ref(m), nil
		}),
		"getPosixFilePermissions("+pathD+linkA+")Ljava/util/Set;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			nf, exc := nofollowOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			o, exc := t.permSet(at.mode)
			return Ref(o), exc
		}),
		"setPosixFilePermissions("+pathD+"Ljava/util/Set;)"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			m, exc := t.permMode(a[1].R)
			if exc != nil {
				return void, exc
			}
			if err := os.Chmod(osPath(p), m); err != nil {
				return void, t.nioErr(p, "", err)
			}
			return a[0], nil
		}),
		"getOwner("+pathD+linkA+")Ljava/nio/file/attribute/UserPrincipal;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			nf, exc := nofollowOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return Ref(t.newPrincipal(at.uid, false)), nil
		}),
		"setOwner("+pathD+"Ljava/nio/file/attribute/UserPrincipal;)"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return a[0], chown(t, &attrView{path: p}, a[1], false)
		}),
		"isSymbolicLink("+pathD+")Z", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			st, err := os.Lstat(osPath(p))
			return Bool(err == nil && st.Mode()&fs.ModeSymlink != 0), nil
		}),
		"isDirectory("+pathD+linkA+")Z", statIs(func(m fs.FileMode) bool { return m.IsDir() }),
		"isRegularFile("+pathD+linkA+")Z", statIs(func(m fs.FileMode) bool { return m.IsRegular() }),
		"exists("+pathD+linkA+")Z", statIs(func(m fs.FileMode) bool { return true }),
		"notExists("+pathD+linkA+")Z", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			nf, exc := nofollowOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			_, err := statAttrs(p, nf)
			return Bool(errors.Is(err, fs.ErrNotExist)), nil
		}),
		"isReadable("+pathD+")Z", access(4),
		"isWritable("+pathD+")Z", access(2),
		"isExecutable("+pathD+")Z", access(1),
		"getLastModifiedTime("+pathD+linkA+")"+fileTimeD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			nf, exc := nofollowOf(t, a[1].R)
			if exc != nil {
				return void, exc
			}
			at, err := statAttrs(p, nf)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return Ref(t.newFileTime(at.mod, "NANOSECONDS")), nil
		}),
		"setLastModifiedTime("+pathD+fileTimeD+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return a[0], t.setAttr(p, "lastModifiedTime", a[1])
		}),
		"size("+pathD+")J", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			at, err := statAttrs(p, false)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			return Long(at.size), nil
		}),
		"walkFileTree("+pathD+"Ljava/util/Set;ILjava/nio/file/FileVisitor;)"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			opts, exc := t.setOptions(a[1].R)
			if exc != nil {
				return void, exc
			}
			if a[2].I() < 0 {
				return void, t.throwNew("java/lang/IllegalArgumentException", "'maxDepth' is negative")
			}
			if a[3].R == nil {
				return void, t.npe("")
			}
			_, exc = t.visitTree(p, 0, int(a[2].I()), opts["FOLLOW_LINKS"], a[3].R)
			return a[0], exc
		}),
		"walkFileTree("+pathD+"Ljava/nio/file/FileVisitor;)"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			_, exc := t.visitTree(p, 0, 1<<31-1, false, a[1].R)
			return a[0], exc
		}),
		"newBufferedReader("+pathD+csD+")Ljava/io/BufferedReader;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return newReader(t, p, a[1])
		}),
		"newBufferedReader("+pathD+")Ljava/io/BufferedReader;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return newReader(t, p, utf8cs(t))
		}),
		"newBufferedWriter("+pathD+csD+openA+")Ljava/io/BufferedWriter;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return newWriter(t, p, cs, a[2].R)
		}),
		"newBufferedWriter("+pathD+openA+")Ljava/io/BufferedWriter;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return newWriter(t, p, "UTF-8", a[1].R)
		}),
		"copy(Ljava/io/InputStream;"+pathD+copyA+")J", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			p, exc := t.pathOf(a[1])
			if exc != nil {
				return void, exc
			}
			opts, exc := t.options(a[2].R)
			if exc != nil {
				return void, exc
			}
			for o := range opts {
				if o != "REPLACE_EXISTING" {
					return void, t.throwNew("java/lang/UnsupportedOperationException", "Unsupported copy option")
				}
			}
			if exc := t.removeTarget(p, opts["REPLACE_EXISTING"]); exc != nil {
				return void, exc
			}
			f, err := os.OpenFile(osPath(p), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
			if err != nil {
				return void, t.nioErr(p, "", err)
			}
			defer f.Close()
			buf := t.vm.newPrimArray('B', 8192)
			var n int64
			for {
				r, exc := t.vcall(a[0].R, "read", "([BII)I", Ref(buf), Int(0), Int(8192))
				if exc != nil {
					return void, exc
				}
				k := int(r.I())
				if k < 0 {
					break
				}
				bs := buf.native.([]int8)[:k]
				out := make([]byte, k)
				for i, x := range bs {
					out[i] = byte(x)
				}
				if _, err := f.Write(out); err != nil {
					return void, t.ioFail(err)
				}
				n += int64(k)
			}
			return Long(n), nil
		}),
		"copy("+pathD+"Ljava/io/OutputStream;)J", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			b, exc := t.readFile(p)
			if exc != nil {
				return void, exc
			}
			bs := make([]int8, len(b))
			for i, x := range b {
				bs[i] = int8(x)
			}
			if _, exc := t.vcall(a[1].R, "write", "([BII)V", t.newByteArray(bs), Int(0), Int(int32(len(bs)))); exc != nil {
				return void, exc
			}
			return Long(int64(len(b))), nil
		}),
		"readAllBytes("+pathD+")[B", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			b, exc := t.readFile(p)
			if exc != nil {
				return void, exc
			}
			bs := make([]int8, len(b))
			for i, x := range b {
				bs[i] = int8(x)
			}
			return t.newByteArray(bs), nil
		}),
		"readString("+pathD+")Ljava/lang/String;", path1(func(t *Thread, p string, a []Value) (Value, *Object) { return readString(t, p, "UTF-8") }),
		"readString("+pathD+csD+")Ljava/lang/String;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return readString(t, p, cs)
		}),
		"readAllLines("+pathD+csD+")Ljava/util/List;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			xs, exc := readLines(t, p, cs)
			return Ref(t.newArrayList(xs)), exc
		}),
		"readAllLines("+pathD+")Ljava/util/List;", path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			xs, exc := readLines(t, p, "UTF-8")
			return Ref(t.newArrayList(xs)), exc
		}),
		"write("+pathD+"[B"+openA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			bs := a[1].R.native.([]int8)
			b := make([]byte, len(bs))
			for i, x := range bs {
				b[i] = byte(x)
			}
			return a[0], t.writeFile(p, b, a[2].R)
		}),
		"write("+pathD+"Ljava/lang/Iterable;"+csD+openA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[2])
			if exc != nil {
				return void, exc
			}
			_, exc = writeLines(t, p, a[1], cs, a[3].R)
			return a[0], exc
		}),
		"write("+pathD+"Ljava/lang/Iterable;"+openA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			_, exc := writeLines(t, p, a[1], "UTF-8", a[2].R)
			return a[0], exc
		}),
		"writeString("+pathD+"Ljava/lang/CharSequence;"+openA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return a[0], writeString(t, p, a[1], "UTF-8", a[2].R)
		}),
		"writeString("+pathD+"Ljava/lang/CharSequence;"+csD+openA+")"+pathD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[2])
			if exc != nil {
				return void, exc
			}
			return a[0], writeString(t, p, a[1], cs, a[3].R)
		}),
		"list("+pathD+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			names, exc := t.listDir(p)
			if exc != nil {
				return void, exc
			}
			xs := make([]*Object, len(names))
			for i, n := range names {
				xs[i] = t.newPath(resolveNames(p, n))
			}
			return t.streamOfObjects(xs)
		}),
		"walk("+pathD+"I"+visitA+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return walkStream(t, p, int(a[1].I()), a[2].R, nil)
		}),
		"walk("+pathD+visitA+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			return walkStream(t, p, 1<<31-1, a[1].R, nil)
		}),
		"find("+pathD+"ILjava/util/function/BiPredicate;"+visitA+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			if a[2].R == nil {
				return void, t.npe("")
			}
			return walkStream(t, p, int(a[1].I()), a[3].R, func(o *Object, at *fileAttrs) (bool, *Object) {
				v, exc := t.vcall(a[2].R, "test", "(Ljava/lang/Object;Ljava/lang/Object;)Z", Ref(o), Ref(t.newAttrs(at)))
				return v.Z(), exc
			})
		}),
		"lines("+pathD+csD+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) {
			cs, exc := charsetArg(t, a[1])
			if exc != nil {
				return void, exc
			}
			return linesStream(t, p, cs)
		}),
		"lines("+pathD+")"+streamD, path1(func(t *Thread, p string, a []Value) (Value, *Object) { return linesStream(t, p, "UTF-8") }),
	)
}

// attrView is a file attribute view's payload: kind is its name().
type attrView struct {
	path     string
	nofollow bool
	kind     string
}

// fileURI is the URI of an absolute path, with a / at the end for a
// directory, as Path.toUri (prefix file://) and File.toURI (file:) make it.
func fileURI(p, prefix string) string {
	if st, err := os.Stat(p); err == nil && st.IsDir() && !strings.HasSuffix(p, "/") {
		p += "/"
	}
	var b strings.Builder
	b.WriteString(prefix)
	for _, c := range []byte(p) {
		if c < 0x80 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()/:@&=+$,;", c) >= 0) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
