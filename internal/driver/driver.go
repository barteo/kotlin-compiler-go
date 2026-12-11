// Package driver runs the compilation pipeline.
package driver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/barteo/kotlin-compiler-go/internal/check"
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/codegen"
	"github.com/barteo/kotlin-compiler-go/internal/javasrc"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/lower"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
	"github.com/barteo/kotlin-compiler-go/psi"
)

type Options struct {
	// Frontend picks the parser: "syntax", kc's token parser, the
	// default, or "psi", which parses a lossless psi tree and lowers it.
	// If empty, $KC_FRONTEND picks it.
	Frontend  string
	OutDir    string
	Jobs      int
	Timing    io.Writer // if set, per-phase timings are written here
	ClassPath []string  // jars and directories, searched after the JDK
	// SyncOutput makes OutDir hold this compile's output and nothing of
	// an earlier compile's, without deleting it first, as a build that
	// compiles into the same directory again wants: a class or module
	// file whose bytes are those the compile writes is kept as it is, the
	// others are written, and the class and module files under OutDir
	// that the compile doesn't write are deleted, with the directories
	// that leaves empty. Other files are kept. Creating thousands of
	// files where a build just deleted them can take longer than the
	// compile (see classWriter).
	SyncOutput bool
	// ShadowDir, if set, is a directory outside OutDir where the compile
	// keeps a copy of its output, synced as SyncOutput syncs OutDir, and
	// OutDir's files are hard links to the copy's. It implies SyncOutput.
	// A build that deletes OutDir before each compile, as Gradle does
	// when it reruns a task, then deletes only names, and refilling it
	// creates no files: linking kotlinx-coroutines-core's 904 files took
	// 5 to 14 ms where writing them took up to 180 ms. Where a link can't
	// be made, as on another file system, the file is written instead.
	ShadowDir string
	// JavaSourceRoots are directories of Java sources, as kotlinc's
	// -Xjava-source-roots: the Kotlin code sees a top-level class of
	// one of their .java files only if the file is where the class's
	// name puts it, <package's directories>/<Name>.java under the root
	// (see javaRootClasses).
	JavaSourceRoots []string
	// FriendPaths are the entries of ClassPath whose internal declarations
	// the module sees, as with kotlinc's -Xfriend-paths: a unit test's main
	// code.
	FriendPaths []string
	// BuildClassPath names the entries of ClassPath that the build
	// writes, as its earlier modules' jars and class directories, which
	// Libraries reads anew for each compile over the others, which it
	// keeps (see Libraries). It doesn't change what a compile sees: if an
	// output and another entry have classes of a package, the compile
	// reads its class path unshared, in its own order.
	BuildClassPath []string
	// KeepHidden keeps Java classes' members that Kotlin can't use, for
	// the Analysis API: see check.Library.KeepHidden.
	KeepHidden bool
	// JavaTypes reads Java declarations' types as kotlinc does where
	// checking approximates them, for the Analysis API: see
	// check.Library.JavaTypes.
	JavaTypes bool
	JDKHome   string // JDK whose classes are used; found automatically if empty
	NoJDK     bool   // don't use JDK classes
	// ModuleName is the module's name, which the JVM names of internal
	// members end with, as with kotlinc's -module-name; "main" if empty.
	ModuleName string
	// JVMTarget is the JVM version the class files are for, as kotlinc's
	// -jvm-target names it: "1.8" (also if empty), or "9" to "28". It
	// sets their version, and inline functions of class files built for a
	// higher one are errors, as with kotlinc.
	JVMTarget string
	// NoJVMDefault compiles interfaces without JVM default methods, their
	// bodies in DefaultImpls classes, as kotlinc's -jvm-default=disable.
	NoJVMDefault bool
	// JVMDefaultCompat compiles interfaces with JVM default methods and
	// their bodies also in DefaultImpls classes, and classes with bridges
	// to the default methods they inherit, as kotlinc's -jvm-default=enable.
	JVMDefaultCompat bool
	// Parcelize compiles as kotlinc does with the parcelize compiler
	// plugin: classes annotated @Parcelize get their Parcelable members.
	Parcelize bool
	// Serialization compiles as kotlinc does with the kotlinx.serialization
	// compiler plugin: classes annotated @Serializable get their
	// serializers.
	Serialization bool
	// Compose compiles as kotlinc does with the Compose compiler plugin:
	// @Composable functions take a Composer and change flags.
	Compose bool
	// Metro compiles as kotlinc does with the Metro dependency injection
	// compiler plugin: @DependencyGraph interfaces get implementations
	// that build what they return.
	Metro bool
	// MetroOptions are the Metro plugin's options, by key, as kotlinc's
	// -P plugin:dev.zacsweers.metro.compiler:key=value passes them.
	MetroOptions map[string]string
	// Debug compiles as kotlinc's -Xdebug: suspend functions save dead
	// variables' values in their continuations as they are, not nulled
	// out, for debuggers.
	Debug bool
	// OptIns are the qualified names of the requirement markers the whole
	// module opts in to, as kotlinc's -opt-in.
	OptIns []string
	// ExtraWarnings also reports the warnings kotlinc reports with
	// -Wextra, and ExperimentalWarnings those it reports with
	// -Xuse-fir-experimental-checkers: see check.Options.
	ExtraWarnings, ExperimentalWarnings bool
	// NoWarn leaves out the warnings, as kotlinc's -nowarn: the checker
	// doesn't look for those it finds in passes of their own.
	NoWarn bool
	// ExplicitAPI is kotlinc's -Xexplicit-api and ExplicitReturnTypes
	// its -XXexplicit-return-types: see check.Options.
	ExplicitAPI, ExplicitReturnTypes check.APIMode
	// ReturnValues is kotlinc's -Xreturn-value-checker: see check.Options.
	ReturnValues check.ReturnValueMode
	// MultiPlatform is kotlinc's -Xmulti-platform: the sources may have
	// expect and actual declarations, which are otherwise errors.
	MultiPlatform bool
	// JvmExposeBoxed is kotlinc's -Xjvm-expose-boxed: see
	// check.Options.
	JvmExposeBoxed bool
	// AllowKotlinPackage is kotlinc's -Xallow-kotlin-package: the
	// program's files may be in the kotlin package, which only the
	// standard library may otherwise use (KOTLIN_PACKAGE_USAGE).
	AllowKotlinPackage bool
	// Features are the language features turned on or off: see
	// check.Options.
	Features langfeat.Set
	// APIVersion is kotlinc's -api-version, checked by
	// classfile.ParseAPIVersion, or "" for its default: see
	// check.Library.SetAPIVersion.
	APIVersion string
	// JSR305 is kotlinc's -Xjsr305: see check.Library.SetJSR305.
	JSR305 check.JSR305
	// JSpecify is kotlinc's -Xjspecify-annotations, check.ParseJSpecify's
	// level, zero for its default, strict: see check.Library.SetJSpecify.
	JSpecify check.ReportLevel
	// NullabilityAnnotations is kotlinc's -Xnullability-annotations, as
	// check.ParseNullabilityAnnotations reads it: see
	// check.Library.SetNullabilityAnnotations.
	NullabilityAnnotations check.NullabilityAnnotations
	// Libraries, if set, keeps the class path and library for later
	// compiles of the same configuration, and gives this compile those
	// of an earlier one: see Libraries.
	Libraries *Libraries
	// Lost, if set, is told what recovery from syntax errors left out of
	// each file that has them, and so wasn't checked (syntax.Lost): all
	// of each file, if a file can't be recovered.
	Lost func(path string, lost *syntax.Lost)
}

// parallel runs fn(i) for i in [0, n) on up to jobs goroutines.
func parallel(n, jobs int, fn func(i int)) {
	if jobs < 1 {
		jobs = 1
	}
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(jobs, n) {
		wg.Go(func() {
			for i := range next {
				fn(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// classWriter writes class files on goroutines of its own, so that code
// generation, also with -j 1, doesn't wait for the file system: creating
// thousands of files took a fifth of a large project's code generation.
//
// With sync set (Options.SyncOutput), a file already there with the same
// bytes is kept, and finish deletes the class and module files of an
// earlier compile that this one doesn't write. Creating files where many
// were just deleted is slow on some file systems: on an ext4 disk
// without a journal, writing kotlinx-coroutines-core's 904 files into
// the directory a build had just emptied took from 9 to 470 ms, more
// with each rebuild, and comparing them with the files kept 4 to 5 ms.
//
// With a shadow directory (Options.ShadowDir), the files are synced
// there, a changed one replaced by a new file rather than written over,
// so that no link to it changes, and each file under the output
// directory is made a hard link to its copy in the shadow directory.
type classWriter struct {
	major  uint16 // the class files' major version: see cf.SetMajor
	sync   bool
	outDir string
	shadow string // the shadow directory, or ""
	jobs   chan classFile
	wg     sync.WaitGroup
	mkdir  func(dir string) error
	mu     sync.Mutex
	errs   []error
	// written are the paths of the files queued, each written once:
	// copies of an inline function's object can come from more than
	// one file's code, with the same bytes.
	written map[string]bool
	// old are the class and module files under the output directory
	// before the compile, which a goroutine finds while the compile
	// writes (with sync), and oldErr its error.
	// The shadow directory's are oldShadow, found the same way.
	old       chan []string
	oldFiles  []string
	oldShadow []string
	oldErr    error
	nanos     atomic.Int64 // spent writing, summed over the writers
	count     atomic.Int64 // files written
	kept      atomic.Int64 // files kept as they were (with sync)
	linked    atomic.Int64 // links made to the shadow directory's files
	removed   int          // files of an earlier compile deleted (with sync)
}

type classFile struct {
	path string
	data []byte
}

// newClassWriter starts the writers of the files under outDir. mkdir
// creates a file's directory. With syncOut or a shadow directory, see
// classWriter.
func newClassWriter(outDir, shadow string, mkdir func(dir string) error, major uint16, syncOut bool) *classWriter {
	w := &classWriter{jobs: make(chan classFile, 256), mkdir: mkdir, major: major, outDir: outDir, shadow: shadow,
		sync: syncOut || shadow != "", written: map[string]bool{}}
	if w.sync {
		w.old = make(chan []string, 1)
		go func() {
			files, err := outputFiles(outDir)
			if err == nil && shadow != "" {
				w.oldShadow, err = outputFiles(shadow)
			}
			w.oldErr = err
			w.old <- files
		}()
	}
	for range max(2, min(4, runtime.NumCPU())) {
		w.wg.Go(func() {
			var buf []byte // with sync, a file read to compare
			for f := range w.jobs {
				start := time.Now()
				var err error
				if w.shadow != "" {
					err = w.link(f, &buf)
				} else {
					err = w.sync1(f.path, f.data, &buf)
				}
				w.nanos.Add(int64(time.Since(start)))
				if err != nil {
					w.fail(err)
				}
			}
		})
	}
	return w
}

// sync1 writes data to the file at path, unless with sync the file holds
// it already.
func (w *classWriter) sync1(path string, data []byte, buf *[]byte) error {
	if w.sync {
		same, err := sameFile(path, data, buf)
		if same {
			w.kept.Add(1)
			return nil
		}
		if err != nil {
			return err
		}
	}
	if err := w.mkdir(filepath.Dir(path)); err != nil {
		return err
	}
	w.count.Add(1)
	return os.WriteFile(path, data, 0o644)
}

// link syncs the shadow directory's copy of f, then makes f's file a
// hard link to the copy, or, where it can't be one, writes it.
func (w *classWriter) link(f classFile, buf *[]byte) error {
	rel, err := filepath.Rel(w.outDir, f.path)
	if err != nil {
		return err
	}
	sp := filepath.Join(w.shadow, rel)
	same, err := sameFile(sp, f.data, buf)
	if err != nil {
		return err
	}
	if !same {
		if err := w.mkdir(filepath.Dir(sp)); err != nil {
			return err
		}
		// A new file, not the old one written over: the output
		// directory, or one a build copied it to, may link to it.
		if err := replaceFile(sp, f.data); err != nil {
			return err
		}
		w.count.Add(1)
	}
	si, err := os.Stat(sp)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(f.path)
	switch {
	case err == nil && os.SameFile(fi, si):
		if same {
			w.kept.Add(1)
		}
		return nil
	case err == nil:
		if err := os.RemoveAll(f.path); err != nil {
			return err
		}
	}
	if err := w.mkdir(filepath.Dir(f.path)); err != nil {
		return err
	}
	if os.Link(sp, f.path) == nil {
		w.linked.Add(1)
		return nil
	}
	w.count.Add(1)
	return os.WriteFile(f.path, f.data, 0o644)
}

// replaceFile writes data to a new file that then takes path's place.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".kc-*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (w *classWriter) fail(err error) {
	w.mu.Lock()
	w.errs = append(w.errs, err)
	w.mu.Unlock()
}

// write queues the class file data of class name, in internal form, to
// be written to its file under outDir. It blocks only if the writers are
// far behind. A name whose file would not be under outDir is an error,
// and nothing is written for it.
func (w *classWriter) write(outDir, name string, data []byte) {
	path, err := classFilePath(outDir, name)
	if err != nil {
		w.fail(err)
		return
	}
	w.put(path, cf.SetMajor(data, w.major))
}

// put queues data to be written to the file at path, unless it was
// queued already.
func (w *classWriter) put(path string, data []byte) {
	w.mu.Lock()
	dup := w.written[path]
	w.written[path] = true
	w.mu.Unlock()
	if !dup {
		w.jobs <- classFile{path, data}
	}
}

// sameFile reports whether the file at path holds data. A file that
// isn't a regular one, such as a link, is deleted: the file written in
// its place must not go where the link points.
func sameFile(path string, data []byte, buf *[]byte) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, nil // not there, or written over below
	}
	if !fi.Mode().IsRegular() {
		return false, os.RemoveAll(path)
	}
	if fi.Size() != int64(len(data)) {
		return false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return false, nil
	}
	defer f.Close()
	// One byte more, to see a file that grew since Lstat.
	if cap(*buf) <= len(data) {
		*buf = make([]byte, len(data)+1)
	}
	b := (*buf)[:len(data)+1]
	n, _ := io.ReadFull(f, b)
	return n == len(data) && string(b[:n]) == string(data), nil
}

// outputFiles returns the class and module files under dir, which a
// compile into it writes: nothing if dir doesn't exist.
func outputFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == dir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(path, ".class") || strings.HasSuffix(path, ".kotlin_module")) {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

// checkShadowDir returns an error if shadow and outDir are the same
// directory or one is under the other: syncing one would delete the
// other's files.
func checkShadowDir(outDir, shadow string) error {
	a, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	b, err := filepath.Abs(shadow)
	if err != nil {
		return err
	}
	in := func(dir, d string) bool {
		rel, err := filepath.Rel(dir, d)
		return err == nil && (rel == "." || filepath.IsLocal(rel))
	}
	if in(a, b) || in(b, a) {
		return fmt.Errorf("the shadow directory %s must be outside the output directory %s, and the other way around", shadow, outDir)
	}
	return nil
}

// classFilePath returns the path of the class file of class name, in
// internal form (a/b/C), under outDir. The name's segments, separated by
// '/', must not be empty, "." or "..", and it must have no backslash, a
// separator on Windows: such a name, of a declaration in backticks or of
// a method read from the class path, would put the file outside outDir.
func classFilePath(outDir, name string) (string, error) {
	ok := !strings.ContainsRune(name, '\\')
	for seg := range strings.SplitSeq(name, "/") {
		ok = ok && seg != "" && seg != "." && seg != ".."
	}
	rel := filepath.FromSlash(name) + ".class"
	if !ok || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("can't write class %q: its name would put its file outside %s", name, outDir)
	}
	return filepath.Join(outDir, rel), nil
}

// wait waits for the queued files to be written and returns the errors
// writing them. No more files may be queued after it.
func (w *classWriter) wait() error {
	close(w.jobs)
	w.wg.Wait()
	if w.old != nil {
		w.oldFiles = <-w.old // the walk mustn't outlive the compile
		w.old = nil
	}
	return errors.Join(w.errs...)
}

// finish waits for the queued files to be written, and with sync then
// deletes the class and module files under outDir, and the shadow
// directory, that the compile didn't write, and the directories that
// leaves empty, up to outDir.
func (w *classWriter) finish(outDir string) error {
	if err := w.wait(); err != nil || !w.sync {
		return err
	}
	if w.oldErr != nil {
		return fmt.Errorf("reading the output directory %s: %w", outDir, w.oldErr)
	}
	err := w.removeStale(outDir, w.oldFiles, func(path string) bool { return w.written[path] })
	if w.shadow != "" {
		err = errors.Join(err, w.removeStale(w.shadow, w.oldShadow, func(path string) bool {
			rel, err := filepath.Rel(w.shadow, path)
			return err == nil && w.written[filepath.Join(outDir, rel)]
		}))
	}
	return err
}

// removeStale deletes the files of old, under outDir, that written says
// the compile didn't write, and the directories that leaves empty.
func (w *classWriter) removeStale(outDir string, old []string, written func(path string) bool) error {
	var errs []error
	dirs := map[string]bool{}
	for _, path := range old {
		if written(path) {
			continue
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
			continue
		}
		w.removed++
		dirs[filepath.Dir(path)] = true
	}
	// The deepest first, so that a directory's emptied subdirectories
	// are gone when it is tried. Removing one that isn't empty fails.
	sorted := slices.SortedFunc(maps.Keys(dirs), func(a, b string) int { return len(b) - len(a) })
	under := func(d string) bool { // and not outDir itself
		rel, err := filepath.Rel(outDir, d)
		return err == nil && rel != "." && filepath.IsLocal(rel)
	}
	for _, d := range sorted {
		for under(d) && os.Remove(d) == nil {
			d = filepath.Dir(d)
		}
	}
	return errors.Join(errs...)
}

// OpenLibrary opens the class path opts names (the JDK, unless NoJDK, and
// ClassPath and FriendPaths) and returns the library the checker reads it
// through, set up as opts says. The caller closes the class path when it
// is done with the library. Java sources are not read.
func OpenLibrary(opts Options) (*classpath.Path, *check.Library, error) {
	cp, err := openClassPath(opts)
	if err != nil {
		return nil, nil, err
	}
	return cp, newLibrary(cp, opts), nil
}

// openClassPath opens the class path opts names.
func openClassPath(opts Options) (*classpath.Path, error) {
	jdk := opts.JDKHome
	if jdk == "" && !opts.NoJDK {
		// Without a JDK, programs can use everything but Java classes.
		jdk, _ = classpath.FindJDK()
	}
	return classpath.Open(jdk, opts.ClassPath, opts.FriendPaths...)
}

// newLibrary returns the library over cp, set up as opts says.
func newLibrary(cp *classpath.Path, opts Options) *check.Library {
	lib := check.NewLibrary(cp)
	lib.Module = opts.ModuleName
	lib.NoJVMDefault = opts.NoJVMDefault
	lib.JVMDefaultCompat = opts.JVMDefaultCompat
	lib.Parcelize = opts.Parcelize
	lib.Compose = opts.Compose
	lib.OptIns = opts.OptIns
	lib.SetAPIVersion(opts.APIVersion)
	lib.SetJSR305(opts.JSR305)
	lib.SetJSpecify(opts.JSpecify)
	lib.SetNullabilityAnnotations(opts.NullabilityAnnotations)
	if opts.KeepHidden {
		lib.KeepHidden()
	}
	if opts.JavaTypes {
		lib.JavaTypes()
	}
	if opts.Serialization {
		lib.EnableSerialization()
	}
	return lib
}

// Compile compiles the given .kt files into class files in opts.OutDir.
// The .java files among them are the module's Java sources, whose
// declarations the Kotlin code sees, as kotlinc's; javac compiles them.
// Diagnostics are returned as a joined error.
func Compile(paths []string, opts Options) error {
	_, err := CompileWarnings(paths, opts)
	return err
}

// CompileWarnings is Compile, which also returns the warnings, whether
// or not the compile fails: those of the files checked, if they were.
func CompileWarnings(paths []string, opts Options) (warnings []*syntax.Error, err error) {
	err = compile(paths, opts, &warnings)
	return warnings, err
}

func compile(paths []string, opts Options, warnings *[]*syntax.Error) error {
	major, ok := cf.TargetMajor(opts.JVMTarget)
	if !ok {
		return fmt.Errorf("unsupported JVM target %q: 1.8, or 9 to 28", opts.JVMTarget)
	}
	var javaPaths []string
	paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool {
		if strings.HasSuffix(p, ".java") {
			javaPaths = append(javaPaths, p)
			return true
		}
		return false
	})
	javaRoot := map[string]string{} // the root of each Java source of JavaSourceRoots
	for _, root := range opts.JavaSourceRoots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, ".java") {
				if _, dup := javaRoot[p]; !dup && !slices.Contains(javaPaths, p) {
					javaPaths = append(javaPaths, p)
					javaRoot[p] = root
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	start := time.Now()
	phase := func(name string) {
		if opts.Timing != nil {
			now := time.Now()
			fmt.Fprintf(opts.Timing, "%-8s %v\n", name, now.Sub(start).Round(time.Microsecond))
			start = now
		}
	}

	// The class path is indexed while the sources are parsed. Then the
	// Kotlin standard library's default imports are read, also in the
	// background: checking waits for a package only if it is not read yet.
	type cpResult struct {
		cp     *classpath.Path
		lib    *check.Library
		done   func() // called once the compile is done with cp
		shared bool   // cp and lib's classes are opts.Libraries': see Libraries
		err    error
	}
	cpDone := make(chan cpResult, 1)
	// The classes the Java sources name that aren't theirs. The program's
	// Kotlin classes are added once they are parsed, before checking reads
	// any Java source's class.
	java := &javaOutside{}
	var prefetch time.Duration
	prefetched := make(chan struct{})
	go func() {
		var r cpResult
		if opts.Libraries != nil && len(javaPaths) == 0 {
			// A shared library's default imports are read once: then
			// Prefetch finds them read.
			r.cp, r.lib, r.done, r.shared, r.err = opts.Libraries.get(opts)
		} else {
			r.cp, r.err = openClassPath(opts)
			if r.err == nil && len(javaPaths) > 0 {
				r.err = addJava(r.cp, javaPaths, javaRoot, opts.Jobs, java)
			}
			if r.err == nil {
				r.lib = newLibrary(r.cp, opts)
				r.done = func() { r.cp.Close() }
			}
		}
		if r.err == nil {
			r.cp.Warm()
		}
		lib := r.lib
		cpDone <- r
		if lib != nil {
			start := time.Now()
			lib.Prefetch()
			prefetch = time.Since(start)
		}
		close(prefetched)
	}()
	openCP := sync.OnceValue(func() cpResult { return <-cpDone })
	defer func() {
		if r := openCP(); r.err == nil {
			<-prefetched
			r.done()
		}
	}()

	frontend, err := frontendOf(opts)
	if err != nil {
		return err
	}
	files := make([]*syntax.File, len(paths))
	srcs := make([]string, len(paths))
	errLists := make([][]*syntax.Error, len(paths))
	softLists := make([][]*syntax.Error, len(paths))
	ioErrs := make([]error, len(paths))
	parallel(len(paths), opts.Jobs, func(i int) {
		src, err := os.ReadFile(paths[i])
		if err != nil {
			ioErrs[i] = err
			return
		}
		srcs[i] = psi.SourceText(src)
		files[i], errLists[i], softLists[i] = parse(frontend, paths[i], srcs[i])
	})
	if err := errors.Join(ioErrs...); err != nil {
		return err
	}
	// After syntax errors, the files are checked as far as the parser
	// recovered them, as kotlinc does, for the errors it finds besides
	// (see checkRecovered); a file the lexer rejects isn't.
	var diags []error
	broken, unrecovered := false, false
	for i, es := range errLists {
		for _, e := range es {
			diags = append(diags, e)
		}
		broken = broken || len(es)+len(softLists[i]) > 0
		unrecovered = unrecovered || len(es)+len(softLists[i]) > 0 && files[i] == nil
	}
	// Until the checker runs, kc's parser's errors are all reported.
	early := slices.Clip(diags)
	for _, es := range softLists {
		for _, e := range es {
			early = append(early, e)
		}
	}
	if opts.Lost != nil {
		reportLost(opts.Lost, paths, srcs, files, unrecovered)
	}
	if unrecovered {
		return errors.Join(early...)
	}
	classes := map[string]string{} // the files' facades and parts, by name
	multifile := map[string]bool{} // the multi-file classes' facades
	for _, f := range files {
		if !f.HasFacade() {
			continue // a file of expect declarations, as a common one
		}
		if prev, dup := classes[f.Class()]; dup && broken {
			return errors.Join(early...) // as when only the syntax was checked
		} else if dup {
			return fmt.Errorf("%s: duplicate JVM class name %s (also from %s)", f.Path, f.Class(), prev)
		}
		classes[f.Class()] = f.Path
		if f.Part != "" {
			multifile[f.Facade] = true
		}
	}
	for name := range multifile {
		if prev, dup := classes[name]; dup && broken {
			return errors.Join(early...)
		} else if dup {
			return fmt.Errorf("%s: duplicate JVM class name %s (also a multi-file class)", prev, name)
		}
	}
	phase("parse")
	r := openCP()
	if r.err != nil && broken {
		return errors.Join(early...) // as without the class path
	}
	if r.err != nil {
		return r.err
	}
	cp := r.cp
	java.cp = cp
	if len(javaPaths) > 0 {
		java.kotlin = kotlinClasses(files)
	}
	if opts.Timing != nil && r.shared {
		fmt.Fprintf(opts.Timing, "%-8s 0s (%d classes, indexed by an earlier compile; waited %v after parse)\n", "index",
			cp.Len(), time.Since(start).Round(time.Microsecond))
	} else if opts.Timing != nil {
		fmt.Fprintf(opts.Timing, "%-8s %v (%d classes, concurrent with parse; waited %v after it)\n", "index",
			cp.IndexTime.Round(time.Microsecond), cp.Len(), time.Since(start).Round(time.Microsecond))
	}
	start = time.Now()

	if broken {
		return checkRecovered(files, errLists, softLists, r.lib, opts, major, diags, warnings)
	}
	if opts.Metro && opts.MetroOptions["enabled"] != "false" && slices.ContainsFunc(files, check.MetroFiles(opts.MetroOptions)) {
		r.lib.MetroOptions = opts.MetroOptions
		var err error
		if files, err = planMetro(files, srcs, frontend, r.lib, opts.Jobs); err != nil {
			return err
		}
		phase("metro")
	}
	checked, _ := check.CheckOptions(context.Background(), files, r.lib, opts.Jobs, nil, check.Options{Warnings: !opts.NoWarn,
		JVMTarget: major, ExtraWarnings: opts.ExtraWarnings, ExperimentalWarnings: opts.ExperimentalWarnings,
		ExplicitAPI: opts.ExplicitAPI, ExplicitReturnTypes: opts.ExplicitReturnTypes, NotMultiplatform: !opts.MultiPlatform, ReturnValues: opts.ReturnValues, JvmExposeBoxed: opts.JvmExposeBoxed, KotlinPackage: !opts.AllowKotlinPackage, Features: opts.Features})
	for _, e := range checked {
		if e.IsWarning() {
			*warnings = append(*warnings, e)
		} else {
			diags = append(diags, e)
		}
	}
	if len(diags) > 0 {
		return errors.Join(diags...)
	}
	phase("check")
	if opts.Timing != nil {
		<-prefetched
		if cp.HasKotlin() {
			fmt.Fprintf(opts.Timing, "%-8s %v (Kotlin default imports, after index, concurrent with parse and check)\n", "prefetch",
				prefetch.Round(time.Microsecond))
		}
		if r.shared {
			fmt.Fprintf(opts.Timing, "(load, kmeta and inline: over all the compiles that share the class path)\n")
		}
		n, d := cp.Loaded()
		fmt.Fprintf(opts.Timing, "%-8s %v (%d classes, part of check and prefetch)\n", "load", d.Round(time.Microsecond), n)
		if cp.HasKotlin() {
			n, d := cp.Kotlin.Get()
			fmt.Fprintf(opts.Timing, "%-8s %v (%d Kotlin declarations from metadata, part of check and prefetch)\n", "kmeta", d.Round(time.Microsecond), n)
			n, d = cp.Inline.Get()
			fmt.Fprintf(opts.Timing, "%-8s %v (%d bodies of inline functions read and analyzed, part of check)\n", "inline", d.Round(time.Microsecond), n)
		}
	}

	codegen.HostCompanionStatics(files)
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return err
	}
	// Classes go to directories by package, each created once.
	var dirs sync.Map
	mkdir := func(dir string) error {
		if _, ok := dirs.Load(dir); ok {
			return nil
		}
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			dirs.Store(dir, true)
		}
		return err
	}
	if opts.ShadowDir != "" {
		if err := checkShadowDir(opts.OutDir, opts.ShadowDir); err != nil {
			return err
		}
		if err := os.MkdirAll(opts.ShadowDir, 0o755); err != nil {
			return err
		}
	}
	w := newClassWriter(opts.OutDir, opts.ShadowDir, mkdir, major, opts.SyncOutput)
	// The interfaces of the function types the program uses.
	var arities uint32
	for _, f := range files {
		arities |= f.Arities
	}
	// With the Kotlin standard library, function types are its interfaces.
	if arities != 0 && !cp.HasKotlin() {
		for n := range types.MaxArity + 1 {
			if arities&(1<<n) != 0 {
				c := codegen.FunctionInterface(n)
				w.write(opts.OutDir, c.Name, c.Bytes)
			}
		}
	}
	genErrs := make([]error, len(files))
	hasFacade := make([]bool, len(files))
	genOpts := codegen.Options{Stdlib: cp.HasKotlin(), Module: opts.ModuleName,
		Spilling: cp.Has("kotlin/coroutines/jvm/internal/SpillingKt") && !opts.Debug, Compose: opts.Compose,
		JVMDefaultCompat: opts.JVMDefaultCompat, JVMTarget: major, Cache: &codegen.Cache{},
		APIVersion: opts.APIVersion, Program: codegen.ProgramClasses(files), ClassFile: cp.Load,
		Inlines: codegen.InlineFiles(files), Lambdas: codegen.LambdaNames(files),
		PreRelease: opts.Features.PreRelease()}
	if opts.Compose {
		genOpts.ShouldExecute = hasMethod(cp, "androidx/compose/runtime/Composer", "shouldExecute", "(ZI)Z")
	}
	parts := make([]*cf.Class, len(files)) // the files' parts of multi-file classes
	parallel(len(files), opts.Jobs, func(i int) {
		classes, err := codegen.GenerateFile(files[i], genOpts)
		if err != nil {
			genErrs[i] = err
			return
		}
		for _, c := range classes {
			if c.Part != nil {
				parts[i] = c.Part
			}
			hasFacade[i] = hasFacade[i] || c.Name == files[i].Class()
			w.write(opts.OutDir, c.Name, c.Bytes)
		}
	})
	if err := errors.Join(genErrs...); err != nil {
		w.wait()
		return err
	}
	// The facades of multi-file classes, from all their parts.
	byFacade := map[string][]*cf.Class{}
	for i, f := range files {
		if parts[i] != nil {
			byFacade[f.Facade] = append(byFacade[f.Facade], parts[i])
		}
	}
	for name, ps := range byFacade {
		c, err := codegen.MultifileFacade(name, ps)
		if err != nil {
			w.wait()
			return err
		}
		w.write(opts.OutDir, c.Name, c.Bytes)
	}
	path, data := moduleFile(opts, files, hasFacade)
	w.put(path, data)
	if err := w.finish(opts.OutDir); err != nil {
		return err
	}
	phase("codegen")
	if opts.Timing != nil {
		var synced string
		if opts.ShadowDir != "" {
			synced = fmt.Sprintf(", %d linked", w.linked.Load())
		}
		if w.sync {
			synced += fmt.Sprintf(", %d kept as they were, %d of an earlier compile deleted", w.kept.Load(), w.removed)
		}
		fmt.Fprintf(opts.Timing, "%-8s %v (%d files written%s, part of codegen, summed over writers)\n", "write",
			time.Duration(w.nanos.Load()).Round(time.Microsecond), w.count.Load(), synced)
		fmt.Fprintf(opts.Timing, "%-8s %v (Kotlin metadata, part of codegen, summed over workers)\n", "meta",
			time.Duration(codegen.MetaTime.Swap(0)).Round(time.Microsecond))
	}
	return nil
}

// moduleFile returns the path and bytes of META-INF/<module>.kotlin_module,
// which lists the file facades of each package, as kotlinc writes it:
// Kotlin compilers and reflection read it to find top-level declarations.
func moduleFile(opts Options, files []*syntax.File, hasFacade []bool) (string, []byte) {
	facades := map[string][]kmeta.ModulePart{}
	for i, f := range files {
		if !hasFacade[i] {
			continue
		}
		pkg, name := "", f.Class()
		if j := strings.LastIndexByte(name, '/'); j >= 0 {
			pkg, name = strings.ReplaceAll(name[:j], "/", "."), name[j+1:]
		}
		part := kmeta.ModulePart{Name: name}
		if f.Part != "" {
			part.Facade = f.Facade[strings.LastIndexByte(f.Facade, '/')+1:]
		}
		facades[pkg] = append(facades[pkg], part)
	}
	module := opts.ModuleName
	if module == "" {
		module = "main"
	}
	// As kotlinc names it: a Gradle module name, root:project, has a ':'.
	file := strings.ReplaceAll(module, ":", "_") + ".kotlin_module"
	return filepath.Join(opts.OutDir, "META-INF", file), kmeta.WriteModule(facades)
}

// hasMethod reports whether class name on class path cp has method
// name with descriptor desc.
func hasMethod(cp *classpath.Path, class, name, desc string) bool {
	info, err := cp.Load(class)
	if err != nil {
		return false
	}
	for _, m := range info.Methods {
		if m.Name == name && m.Desc == desc {
			return true
		}
	}
	return false
}

// addJava parses the module's Java sources and adds their classes to the
// class path, ahead of its own.
func addJava(cp *classpath.Path, paths []string, roots map[string]string, jobs int, outside *javaOutside) error {
	files := make([]*javasrc.File, len(paths))
	errs := make([]error, len(paths))
	parallel(len(paths), jobs, func(i int) {
		src, err := os.ReadFile(paths[i])
		if err != nil {
			errs[i] = err
			return
		}
		files[i], errs[i] = javasrc.Parse(paths[i], string(src))
		if files[i] != nil {
			// A member left out, as Java PSI leaves it, but for which
			// kotlinc goes on as well: javac reports Java's syntax
			// errors.
			errs[i] = nil
			if root, ok := roots[paths[i]]; ok {
				javaRootClasses(files[i], root)
			}
		}
	})
	if err := errors.Join(errs...); err != nil {
		return err
	}
	addJavaSet(cp, files, outside)
	return nil
}

// javaRootClasses leaves out of f, a Java source of the source root
// root, the top-level classes that kotlinc doesn't find there: it looks
// a class pkg.Name up as the file pkg/Name.java under the root, so
// another class of that file, and every class of a file in another
// directory than its package's, are missing to the Kotlin code, which
// sees the Java types that name them as classes it can't access (as the
// test infrastructure's java-sources directory has them). So are the
// package's annotations of a package-info.java in another directory.
func javaRootClasses(f *javasrc.File, root string) {
	rel, err := filepath.Rel(root, f.Path)
	if err != nil {
		return
	}
	dir, file := filepath.Split(filepath.ToSlash(rel))
	if strings.TrimSuffix(dir, "/") != strings.ReplaceAll(f.Package, ".", "/") {
		f.Classes = nil
		f.PackageAnnotations = nil
		return
	}
	name := strings.TrimSuffix(file, ".java")
	f.Classes = slices.DeleteFunc(f.Classes, func(c *javasrc.Class) bool { return c.Name != name })
}

// addJavaSet adds the classes of parsed Java sources files to the class
// path, ahead of its own, and returns them.
func addJavaSet(cp *classpath.Path, files []*javasrc.File, outside *javaOutside) *javasrc.Set {
	set := javasrc.NewSet(files)
	set.Outside = outside
	for _, name := range set.Names() {
		cp.AddSource(name, sync.OnceValues(func() (*cf.Info, error) { return set.Info(name) }))
	}
	return set
}

// JavaSources are a module's Java sources, whose classes AddJavaSources
// put over a class path.
type JavaSources struct {
	*javasrc.Set
	// Path is the class path with the sources' classes: an overlay of
	// the class path AddJavaSources was given, which it leaves as it is.
	Path    *classpath.Path
	outside *javaOutside
}

// AddJavaSources returns the classes of a module's parsed Java sources
// over class path cp, ahead of its own, which checks of other sources can
// go on sharing. The classes they name may be the module's Kotlin
// classes, which SetKotlin tells them of before any of their classes is
// read.
func AddJavaSources(cp *classpath.Path, files []*javasrc.File) *JavaSources {
	outside := &javaOutside{cp: cp}
	o := cp.Overlay()
	return &JavaSources{Set: addJavaSet(o, files, outside), Path: o, outside: outside}
}

// SetKotlin sets the module's Kotlin sources.
func (j *JavaSources) SetKotlin(files []*syntax.File) {
	j.outside.kotlin = kotlinClasses(files)
}

// javaOutside looks up the classes the Java sources name that aren't
// theirs: the class path's, and the program's Kotlin classes.
type javaOutside struct {
	cp     *classpath.Path
	kotlin map[string]*kotlinClass // by internal name
}

// kotlinClass is a class of the program's Kotlin sources, as the Java
// sources see it.
type kotlinClass struct {
	decl  *syntax.ClassDecl
	file  *syntax.File
	outer string // the internal name of the class it is nested in, or ""
}

func (o *javaOutside) Has(name string) bool {
	return o.kotlin[name] != nil || o.cp.Has(name) && !o.cp.IsSource(name)
}

func (o *javaOutside) Supers(name string) ([]string, bool) {
	if k := o.kotlin[name]; k != nil {
		// Its supertypes by the names written, which Java sources need
		// for the member types it inherits: KotlinInner3 in a Java
		// subclass of a Kotlin class whose superclass declares it. A
		// supertype with type arguments is left out: the inner classes
		// inherited through it would lose them, as SuperClass<String>'s
		// NestedInSuperClass, whose T the Java sources' signatures can't
		// give, so they stay unresolved.
		var supers []string
		for _, st := range k.decl.Supers {
			if st.Type == nil || st.Type.Name == "" || len(st.Type.Args) > 0 {
				continue
			}
			if n := o.kotlinType(k, st.Type.Name); n != "" {
				supers = append(supers, n)
			}
		}
		return supers, k.decl.Interface
	}
	info, err := o.cp.Load(name)
	if err != nil {
		return nil, false
	}
	supers := info.Interfaces
	if info.Super != "" {
		supers = append([]string{info.Super}, supers...)
	}
	return supers, info.Access&cf.AccInterface != 0
}

// exists reports whether a class of the program or the class path has an
// internal name.
func (o *javaOutside) exists(name string) bool {
	return o.kotlin[name] != nil || o.cp.Has(name)
}

// qualified returns the internal name of a class by its dotted name, with
// the longest package prefix it exists in, or "".
func (o *javaOutside) qualified(dotted string) string {
	segs := strings.Split(dotted, ".")
	for i := len(segs) - 1; i >= 0; i-- {
		n := strings.Join(segs[i:], "$")
		if i > 0 {
			n = strings.Join(segs[:i], "/") + "/" + n
		}
		if o.exists(n) {
			return n
		}
	}
	return ""
}

// kotlinType resolves the name of a type written in Kotlin class k's
// supertypes, without type arguments, to an internal name, or "". It
// looks in the classes k is nested in, the file's explicit imports, its
// package, its star imports and java.lang, and takes the name as
// qualified last. It doesn't know type aliases.
func (o *javaOutside) kotlinType(k *kotlinClass, written string) string {
	first, rest, _ := strings.Cut(written, ".")
	nested := func(n string) string {
		if n == "" || rest == "" {
			return n
		}
		n += "$" + strings.ReplaceAll(rest, ".", "$")
		if !o.exists(n) {
			return ""
		}
		return n
	}
	for outer := k.outer; outer != ""; outer = o.kotlin[outer].outer {
		if n := outer + "$" + first; o.exists(n) {
			return nested(n)
		}
	}
	f := k.file
	for _, imp := range f.Imports {
		if imp.Star {
			continue
		}
		name := imp.Alias
		if name == "" {
			name = imp.Path[strings.LastIndex(imp.Path, ".")+1:]
		}
		if name == first {
			return nested(o.qualified(imp.Path))
		}
	}
	pkg := ""
	if f.Package != "" {
		pkg = strings.ReplaceAll(f.Package, ".", "/") + "/"
	}
	if o.exists(pkg + first) {
		return nested(pkg + first)
	}
	for _, imp := range f.Imports {
		if !imp.Star {
			continue
		}
		if q := o.qualified(imp.Path + "." + first); q != "" {
			return nested(q)
		}
	}
	if o.exists("java/lang/" + first) {
		return nested("java/lang/" + first)
	}
	return o.qualified(written)
}

// IsKotlin reports whether a class is one of the program's Kotlin classes
// or facades, whose const vals the Java sources can't evaluate.
func (o *javaOutside) IsKotlin(class string) bool { return o.kotlin[class] != nil }

func (o *javaOutside) Constant(class, field string) (any, string) {
	if o.kotlin[class] != nil {
		return nil, ""
	}
	info, err := o.cp.Load(class)
	if err != nil {
		return nil, ""
	}
	for _, f := range info.Fields {
		if f.Name == field {
			return f.Constant, f.Desc
		}
	}
	return nil, ""
}

// kotlinClasses returns the program's classes by internal name, nested
// ones too, and its files' facades.
func kotlinClasses(files []*syntax.File) map[string]*kotlinClass {
	m := map[string]*kotlinClass{}
	var add func(f *syntax.File, outer, prefix string, d *syntax.ClassDecl)
	add = func(f *syntax.File, outer, prefix string, d *syntax.ClassDecl) {
		name := prefix + d.Name
		m[name] = &kotlinClass{decl: d, file: f, outer: outer}
		for _, n := range d.Members {
			if n, ok := n.(*syntax.ClassDecl); ok {
				add(f, name, name+"$", n)
			}
		}
	}
	for _, f := range files {
		prefix := ""
		if f.Package != "" {
			prefix = strings.ReplaceAll(f.Package, ".", "/") + "/"
		}
		for _, d := range f.Decls {
			if d, ok := d.(*syntax.ClassDecl); ok {
				add(f, "", prefix, d)
			}
		}
		if f.HasFacade() {
			m[f.Class()] = &kotlinClass{decl: &syntax.ClassDecl{}, file: f}
		}
	}
	return m
}

// frontendOf returns the parser opts pick.
func frontendOf(opts Options) (string, error) {
	f := opts.Frontend
	if f == "" {
		f = os.Getenv("KC_FRONTEND")
	}
	switch f {
	case "", "syntax":
		return "syntax", nil
	case "psi":
		return "psi", nil
	}
	return "", fmt.Errorf("unknown frontend %q: want syntax or psi", f)
}

// MetroPluginID is the id of Metro's compiler plugin, whose options
// MetroOptions are.
const MetroPluginID = "dev.zacsweers.metro.compiler"

// planMetro returns the files, parsed again from srcs, to check with what
// the Metro plugin adds to them, in lib, and the files of Kotlin it adds.
func planMetro(files []*syntax.File, srcs []string, frontend string, lib *check.Library, jobs int) ([]*syntax.File, error) {
	plan, errs := check.PlanMetro(files, lib)
	if len(errs) > 0 {
		diags := make([]error, len(errs))
		for i, e := range errs {
			diags[i] = e
		}
		return nil, errors.Join(diags...)
	}
	again := make([]*syntax.File, len(files), len(files)+len(plan.Files))
	parallel(len(files), jobs, func(i int) {
		again[i], _, _ = parse(frontend, files[i].Path, srcs[i])
	})
	for _, f := range plan.Files {
		pf, perrs := syntax.Parse(f.Path, f.Src)
		if len(perrs) > 0 {
			return nil, perrs[0]
		}
		again = append(again, pf)
	}
	lib.MetroPlan = plan
	return again, nil
}

// reportLost tells lost what recovery left out of files: all of every
// file if one can't be recovered, as none is then checked.
func reportLost(lost func(string, *syntax.Lost), paths, srcs []string, files []*syntax.File, unrecovered bool) {
	for i, f := range files {
		switch {
		case unrecovered:
			end := syntax.Pos{Line: strings.Count(srcs[i], "\n") + 2, Col: 1}
			lost(paths[i], &syntax.Lost{Decls: true, Dropped: []syntax.Span{{From: syntax.Pos{Line: 1, Col: 1}, To: end}}})
		case f.Lost != nil:
			lost(paths[i], f.Lost)
		}
	}
}

// parse parses a source file with frontend. If it has syntax errors, it
// returns all of them, as kotlinc reports them (see syntaxErrors), with
// the file as far as parsing recovered: without the declarations and
// statements that failed, or nil if it can't. soft are the errors of kc's
// parser where it is stricter than kotlinc's, which checkRecovered
// reports unless the checker reports an error on the same line.
//
// kc's parser is the faster, and parses nearly every file that compiles;
// a file it rejects is lowered from psi's tree, which has kotlinc's
// grammar: as a whole if kotlinc's parser accepts it and kc lowers all of
// it, as it does type arguments without a call (Unit<Int>, C<Int>.x,
// which kc's parser doesn't take), else recovered.
func parse(frontend, path, src string) (f *syntax.File, errs, soft []*syntax.Error) {
	if frontend != "psi" {
		f, perrs := syntax.Parse(path, src)
		if len(perrs) == 0 && !f.AmbiguousLT {
			return f, nil, nil
		}
		s := psi.Parse(path, src)
		if len(s.Diagnostics()) == 0 {
			if len(perrs) == 0 {
				return f, nil, nil // a comparison for kotlinc too
			}
			if pf := lowerWhole(path, src, s); pf != nil {
				return pf, nil, nil
			}
		}
		f, lerrs := lowerRecovering(s)
		errs, soft = syntaxErrors(path, src, s, perrs, lerrs)
		return f, errs, soft
	}
	s := psi.Parse(path, src)
	f, _, lerrs := lower.File(s)
	if len(lerrs) > 0 {
		// Checked as far as statement-level recovery gets, as with kc's
		// parser.
		rf, rerrs := lowerRecovering(s)
		errs, soft = syntaxErrors(path, src, s, lerrs, rerrs)
		return rf, errs, soft
	}
	return f, nil, nil
}

// lowerWhole returns the file of psi tree s of source src, which has no
// syntax errors but which kc's parser rejects, as lower.File lowers it,
// if what kc's parser rejects is only type arguments without a call,
// Unit<Int> and C<Int>.x: the source parses with them blanked out, so
// that kc's parser reports the other errors it finds, which kotlinc
// reports in later phases. Else, or if it can't lower all of it, nil.
func lowerWhole(path, src string, s *psi.Snapshot) (f *syntax.File) {
	masked, ok := blankTypeArgsWithoutCall(s, src)
	if !ok {
		return nil
	}
	if _, errs := syntax.Parse(path, masked); len(errs) > 0 {
		return nil
	}
	defer func() {
		if recover() != nil {
			f = nil
		}
	}()
	f, _, errs := lower.File(s)
	if len(errs) > 0 {
		return nil
	}
	return f
}

// blankTypeArgsWithoutCall returns src with the type argument lists of
// psi tree s's calls without arguments, x<Int>, blanked out, each rune
// but newlines a space, so that the rest keeps its positions, and
// whether there were any.
func blankTypeArgsWithoutCall(s *psi.Snapshot, src string) (string, bool) {
	var sb strings.Builder
	end := 0 // of the source written to sb
	for id := 1; id <= s.NodeCount(); id++ {
		n := s.Node(psi.NodeID(id))
		if n.NumericKind() != psi.KindCALL_EXPRESSION || n.ChildKind(psi.KindVALUE_ARGUMENT_LIST).Valid() ||
			n.ChildKind(psi.KindLAMBDA_ARGUMENT).Valid() {
			continue
		}
		ta := n.ChildKind(psi.KindTYPE_ARGUMENT_LIST)
		if !ta.Valid() {
			continue
		}
		r := ta.Range()
		if r.Start < end {
			continue // in a list blanked out already
		}
		sb.WriteString(src[end:r.Start])
		for _, c := range src[r.Start:r.End] {
			if c == '\n' {
				sb.WriteByte('\n')
			} else {
				sb.WriteByte(' ')
			}
		}
		end = r.End
	}
	if end == 0 {
		return "", false
	}
	sb.WriteString(src[end:])
	return sb.String(), true
}

// lowerRecovering returns the file of psi tree s as lower.FileRecovering
// recovers it, and its errors, or nil if it can't.
func lowerRecovering(s *psi.Snapshot) (f *syntax.File, errs []*syntax.Error) {
	defer func() {
		// A file the token parser rejects can hold what lowering has no
		// case for; it is then left unchecked, with its syntax errors.
		if recover() != nil {
			f, errs = nil, nil
		}
	}()
	f, _, errs = lower.FileRecovering(s)
	return f, errs
}

// checkRecovered checks files, some of which have syntax errors, errLists
// by file, as far as the parser recovered them, and returns the syntax
// errors, diags, with the checker's errors but for those at or after a
// syntax error on a line recovery left code out of: a declaration or
// statement with a syntax error is left out of its file, so the
// checker's errors there would be about what parsing left
// (syntax.ErrorLines).
// Of its warnings, added to warnings, only those are reported that what
// is left out can't be the reason for (check.Options.Recovered): many
// are about what isn't used, which a declaration left out may use. The
// errors of softLists, kc's parser's where kotlinc's parser reports
// none, are reported only on lines the checker reports no error on:
// there, the checker's is kotlinc's error.
// ownSyntaxErrors are the checker's errors judged by the syntax of the
// declaration they are on alone, which code recovery left out of the
// line can't be the reason for: kotlinc reports them on what it keeps.
var ownSyntaxErrors = map[string]bool{
	"VARIABLE_WITH_NO_TYPE_NO_INITIALIZER": true, // var (var x) = p
}

func checkRecovered(files []*syntax.File, errLists, softLists [][]*syntax.Error, lib *check.Library, opts Options, major uint16, diags []error, warnings *[]*syntax.Error) error {
	syntaxLines := map[string]syntax.ErrorLines{}
	for i, es := range errLists {
		ps := make([]syntax.Pos, len(es))
		for j, e := range es {
			ps[j] = e.Pos
		}
		syntaxLines[files[i].Path] = syntax.NewErrorLines(files[i], ps)
	}
	checked, _ := check.CheckOptions(context.Background(), files, lib, opts.Jobs, nil, check.Options{JVMTarget: major,
		Warnings: true, Recovered: true, ExtraWarnings: opts.ExtraWarnings, ExperimentalWarnings: opts.ExperimentalWarnings, ReturnValues: opts.ReturnValues, KotlinPackage: !opts.AllowKotlinPackage, Features: opts.Features})
	checkerLines := map[string]map[int]bool{}
	for _, e := range checked {
		if e.IsWarning() {
			*warnings = append(*warnings, e)
			continue
		}
		if !syntaxLines[e.File].Hides(e.Pos) || ownSyntaxErrors[e.Name] {
			diags = append(diags, e)
			if checkerLines[e.File] == nil {
				checkerLines[e.File] = map[int]bool{}
			}
			checkerLines[e.File][e.Pos.Line] = true
		}
	}
	for _, es := range softLists {
		for _, e := range es {
			if !checkerLines[e.File][e.Pos.Line] {
				diags = append(diags, e)
			}
		}
	}
	return errors.Join(diags...)
}
