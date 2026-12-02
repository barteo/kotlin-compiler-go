package vm

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
	"github.com/barteo/kotlin-compiler-go/internal/krt"
)

// VM is a Java virtual machine.
type VM struct {
	cp   *classpath.Path   // the class path, or nil
	mem  map[string][]byte // the program's classes
	base map[string][]byte // the runtime library's classes

	mu      sync.Mutex
	classes map[string]*Class

	groupsOnce sync.Once
	sysGroup   *Object // the ThreadGroups "system" and "main"
	mainGroup  *Object
	live       sync.Map // started threads' objects that haven't ended
	mainObj    *Object  // the main thread's object
	prims      map[byte]*Class

	stringClass *Class
	internMu    sync.Mutex
	interned    map[string]*Object

	clinits map[string]func(t *Thread, c *Class) *Object

	stdout, stderr *bufio.Writer
	outMu          sync.Mutex // guards stdout and stderr
	errMu          sync.Mutex
	stdin          *bufio.Reader

	ioMu         sync.Mutex
	nioFS        *Object                   // the default java.nio.file FileSystem
	jrtImages    map[string]*classpath.JRT // jrt:/ images, by java.home; guarded by ioMu
	charsets     map[string]*Object        // by canonical name
	deleteOnExit []string
	args         []string
	props        map[string]string
	propsMu      sync.RWMutex
	hooks        []*Object // the shutdown hooks, guarded by propsMu
	hooksRun     bool      // whether they've started, guarded by propsMu

	runtime *Object // the java.lang.Runtime

	hostNatives map[string]Native // Config.Natives
	hostLibs    []string          // Config.Libraries

	libMu    sync.Mutex
	packages map[string]*Object // the java.lang.Packages, by name
	loggers  map[string]*Object // the named java.util.logging.Loggers
	locale   *Object            // the default java.util.Locale
	zone     *Object            // the default java.util.TimeZone

	boxOnce sync.Once

	modOnce      sync.Once
	modSlot      int
	abstractList *Class

	boxClass map[byte]*Class
	boxCache map[byte][]*Object

	halted   atomic.Bool
	exitCode atomic.Int32

	missMu   sync.Mutex
	misses   map[string]int
	threads  sync.WaitGroup
	mainDone chan struct{}

	// stop is closed when the run ends, to release daemon threads that
	// wait; stopOnce closes it.
	stop     chan struct{}
	stopOnce sync.Once

	sysLoader  *Object  // the system ClassLoader
	defined    sync.Map // name -> *definedClass: ClassLoader.defineClass's
	urlMu      sync.Mutex
	urlLoaders []*classLoader // the URLClassLoaders, in creation order
	defaultUEH *Object        // Thread.setDefaultUncaughtExceptionHandler's
	loaderOnce sync.Once

	poolNumber atomic.Int64 // Executors.defaultThreadFactory's
	asyncPool  *Object      // CompletableFuture's default executor
	asyncOnce  sync.Once

	reflMu sync.Mutex
	refl   map[*Class]*cf.Reflect

	goMu        sync.Mutex
	goDefs      map[string]*goClassDef // the Go classes made at run time
	annotations map[*Class]string      // annotation -> its instances' class
	proxies     map[string]string      // interfaces -> proxy class
	nproxies    int
}

// Config configures a VM.
type Config struct {
	// Classes are the program's class files, by internal name, which
	// come before the class path's.
	Classes map[string][]byte
	// ClassPath is the class path, or nil. Its JDK classes, if it has
	// any, are not used: the runtime library stands in for them.
	ClassPath *classpath.Path
	// Stdout, Stderr and Stdin are System.out, System.err and System.in:
	// os.Stdout, os.Stderr and os.Stdin if nil.
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	// Properties are system properties, as java's -D sets them.
	Properties map[string]string
	// Natives implement native methods of the program's classes, by
	// class.name+descriptor, as the runtime library's are: the host's
	// answer to what a JVM would load a native library for.
	Natives map[string]Native
	// Libraries are the names of the native libraries that Natives stand
	// in for, as System.loadLibrary takes them ("kc" for libkc.so):
	// System.load and loadLibrary succeed for these and fail for others.
	Libraries []string
}

// New returns a VM.
func New(cfg Config) (*VM, error) {
	base, err := krt.Classes()
	if err != nil {
		return nil, err
	}
	if cfg.Stdout == nil {
		cfg.Stdout = os.Stdout
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	if cfg.Stdin == nil {
		cfg.Stdin = os.Stdin
	}
	vm := &VM{cp: cfg.ClassPath, mem: cfg.Classes, base: base, classes: map[string]*Class{}, prims: map[byte]*Class{},
		interned: map[string]*Object{}, clinits: clinits,
		stdout: bufio.NewWriterSize(cfg.Stdout, 1<<16), stderr: bufio.NewWriter(cfg.Stderr), stdin: bufio.NewReader(cfg.Stdin),
		props: map[string]string{}, hostNatives: cfg.Natives, hostLibs: cfg.Libraries, misses: map[string]int{}, stop: make(chan struct{})}
	for k, v := range defaultProps {
		vm.props[k] = v
	}
	for k, v := range hostProps() {
		vm.props[k] = v
	}
	for k, v := range cfg.Properties {
		vm.props[k] = v
	}
	if vm.stringClass, err = vm.Load("java/lang/String"); err != nil {
		return nil, err
	}
	vm.stringClass.state.Store(stateInitialized)
	vm.initString()
	return vm, nil
}

var defaultProps = map[string]string{
	"line.separator": "\n", "file.separator": "/", "path.separator": ":",
	"java.version": "21", "java.vendor": "kc", "java.vm.name": "kc", "os.name": "Linux",
	"file.encoding": "UTF-8", "native.encoding": "UTF-8", "user.dir": ".", "java.specification.version": "21",
	"java.specification.name": "Java Platform API Specification", "java.specification.vendor": "Oracle Corporation",
	"java.vm.specification.version": "21", "java.class.version": "65.0",
}

// exit is the panic that ends a run: System.exit, or Runtime.halt.
type exit struct{ code int }

// RunMain runs a class's main(String[]) with args and returns the exit
// code: 0 if main returns, System.exit's argument, or 1 if main throws.
func (vm *VM) RunMain(class string, args []string) (code int) {
	vm.args = args
	t := vm.newThread()
	defer vm.flush()
	defer printOpStats()
	defer vm.deleteFiles()
	defer vm.stopDaemons()
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(exit); ok {
				code = e.code
				return
			}
			panic(r)
		}
	}()
	c, err := vm.Load(class)
	if err != nil {
		fmt.Fprintf(vm.stderr, "Error: Could not find or load main class %s\nCaused by: java.lang.NoClassDefFoundError: %s\n", strings.ReplaceAll(class, "/", "."), err)
		return 1
	}
	m := c.methods["main([Ljava/lang/String;)V"]
	if m == nil || !m.Static() {
		fmt.Fprintf(vm.stderr, "Error: Main method not found in class %s, please define the main method as:\n   public static void main(String[] args)\n", c.JavaName())
		return 1
	}
	if exc := vm.startMain(t); exc != nil {
		vm.uncaught(t, exc)
		return 1
	}
	jargs := make([]*Object, len(args))
	for i, a := range args {
		jargs[i] = vm.NewString(a)
	}
	sa, _ := vm.Load("[Ljava/lang/String;")
	_, exc := t.Invoke(m, Ref(&Object{class: sa, native: jargs}))
	if exc != nil {
		vm.uncaught(t, exc)
		vm.waitThreads()
		vm.runHooks(t)
		return 1
	}
	vm.waitThreads()
	if !vm.halted.Load() {
		vm.runHooks(t)
	}
	if vm.halted.Load() {
		return int(vm.exitCode.Load())
	}
	return 0
}

// startMain makes the main thread's java.lang.Thread.
func (vm *VM) startMain(t *Thread) *Object {
	tc, err := vm.Load("java/lang/Thread")
	if err != nil {
		return nil // a runtime without threads
	}
	t.obj = vm.alloc(tc)
	t.obj.native = &threadState{t: t, name: "main", priority: 5, id: 1, main: true, started: true}
	vm.mainObj = t.obj
	return nil
}

func (vm *VM) waitThreads() { vm.threads.Wait() }

func (vm *VM) flush() {
	vm.outMu.Lock()
	vm.stdout.Flush()
	vm.stderr.Flush()
	vm.outMu.Unlock()
}

// writeErr writes to System.err after flushing System.out.
func (vm *VM) writeErr(s string) {
	vm.outMu.Lock()
	vm.stdout.Flush()
	vm.stderr.WriteString(s)
	vm.stderr.Flush()
	vm.outMu.Unlock()
}

// stopDaemons ends the daemon threads still running when the run ends.
func (vm *VM) stopDaemons() {
	vm.stopOnce.Do(func() {
		vm.halted.Store(true)
		close(vm.stop)
	})
}

// Exit ends the run with an exit code, as System.exit.
func (vm *VM) Exit(code int) {
	vm.flush()
	vm.halted.Store(true)
	vm.exitCode.Store(int32(code))
	panic(exit{code})
}

// Halt stops a run from another goroutine: its threads end at their next
// backward branch or call, and RunMain returns code.
func (vm *VM) Halt(code int) {
	vm.exitCode.Store(int32(code))
	vm.halted.Store(true)
}

func (t *Thread) halt() *Object {
	panic(exit{int(t.vm.exitCode.Load())})
}

// Missing returns what the program used that the runtime lacks: natives,
// classes and members, with how often each was asked for.
func (vm *VM) Missing() map[string]int {
	vm.missMu.Lock()
	defer vm.missMu.Unlock()
	m := make(map[string]int, len(vm.misses))
	for k, v := range vm.misses {
		m[k] = v
	}
	return m
}

// MissingList returns Missing's keys, most asked for first.
func (vm *VM) MissingList() []string {
	m := vm.Missing()
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return keys
}

func (vm *VM) missing(what string) {
	vm.missMu.Lock()
	vm.misses[what]++
	vm.missMu.Unlock()
}

// isBase reports whether a class is the runtime library's.
func (vm *VM) isBase(c *Class) bool {
	for c.IsArray() {
		c = c.Elem
	}
	return c.prim != 0 || vm.base[c.Name] != nil && vm.mem[c.Name] == nil
}

func (vm *VM) mustLoad(name string) *Class {
	c, err := vm.Load(name)
	if err != nil {
		panic(fmt.Sprintf("kc run: the runtime has no %s: %v", name, err))
	}
	return c
}

// alloc returns a new object of a class.
func (vm *VM) alloc(c *Class) *Object { return newObject(c, c.nslots) }

// newObject returns a new object of class c with n field slots. An
// object with up to 8 slots is one allocation, with its fields.
func newObject(c *Class, n int) *Object {
	switch n {
	case 0:
		return &Object{class: c, fields: []Value{}}
	case 1:
		p := new(struct {
			o Object
			f [1]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 2:
		p := new(struct {
			o Object
			f [2]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 3:
		p := new(struct {
			o Object
			f [3]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 4:
		p := new(struct {
			o Object
			f [4]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 5:
		p := new(struct {
			o Object
			f [5]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 6:
		p := new(struct {
			o Object
			f [6]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 7:
		p := new(struct {
			o Object
			f [7]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	case 8:
		p := new(struct {
			o Object
			f [8]Value
		})
		p.o.class, p.o.fields = c, p.f[:]
		return &p.o
	}
	return &Object{class: c, fields: make([]Value, n)}
}

// New allocates an object of a class without running a constructor.
func (vm *VM) New(c *Class) *Object { return vm.alloc(c) }

func (vm *VM) newPrimArray(kind byte, n int) *Object {
	c, _ := vm.Load("[" + string(kind))
	o := &Object{class: c}
	switch kind {
	case 'Z', 'B':
		o.native = make([]int8, n)
	case 'C':
		o.native = make([]uint16, n)
	case 'S':
		o.native = make([]int16, n)
	case 'I':
		o.native = make([]int32, n)
	case 'J':
		o.native = make([]int64, n)
	case 'F':
		o.native = make([]float32, n)
	case 'D':
		o.native = make([]float64, n)
	}
	return o
}

// NewArray returns a new array of a class's arrays, with n zero elements.
func (vm *VM) NewArray(ac *Class, n int) *Object {
	if ac.elemKind != 'L' && ac.elemKind != '[' {
		return vm.newPrimArray(ac.elemKind, n)
	}
	return &Object{class: ac, native: make([]*Object, n)}
}

// NewObjectArray returns an array of class elem's arrays holding elems.
func (vm *VM) NewObjectArray(elem string, elems []*Object) *Object {
	c := vm.mustLoad("[L" + elem + ";")
	return &Object{class: c, native: elems}
}

// multiArray makes the array of multianewarray: class c is the array's.
func (vm *VM) multiArray(c *Class, dims []int) (*Object, error) {
	o := vm.NewArray(c, dims[0])
	if len(dims) > 1 {
		elems := o.native.([]*Object)
		for i := range elems {
			e, err := vm.multiArray(c.Elem, dims[1:])
			if err != nil {
				return nil, err
			}
			elems[i] = e
		}
	}
	return o, nil
}

// Intern returns the interned java.lang.String of a Go string.
func (vm *VM) Intern(s string) *Object {
	vm.internMu.Lock()
	defer vm.internMu.Unlock()
	if o, ok := vm.interned[s]; ok {
		return o
	}
	o := vm.NewString(s)
	vm.interned[s] = o
	return o
}

// Mirror returns the class's java.lang.Class object.
func (c *Class) Mirror() *Object {
	c.mirrorOnce.Do(func() {
		cc := c.vm.mustLoad("java/lang/Class")
		c.mirror = newObject(cc, cc.nslots)
		c.mirror.native = c
	})
	return c.mirror
}

// classOf returns the class a java.lang.Class object stands for.
func classOf(o *Object) *Class {
	c, _ := o.native.(*Class)
	return c
}

// Mains returns the classes among a program's that have a
// main(String[]), in name order.
func Mains(classes map[string][]byte) []string {
	var mains []string
	for name, data := range classes {
		info, err := cf.Parse(data)
		if err != nil {
			continue
		}
		for _, m := range info.Methods {
			if m.Name == "main" && m.Desc == "([Ljava/lang/String;)V" && m.Access&cf.AccStatic != 0 && m.Access&cf.AccPublic != 0 {
				mains = append(mains, name)
			}
		}
	}
	slices.Sort(mains)
	return mains
}

// flushOut flushes System.out.
func (vm *VM) flushOut() {
	vm.outMu.Lock()
	vm.stdout.Flush()
	vm.outMu.Unlock()
}

// CallString runs a class's static method of no arguments that returns
// a String, as a test runner calls box(). It returns the String, or
// "null"; if the method throws, the exception's stack trace in thrown;
// if the run ends with System.exit, the exit code in thrown.
func (vm *VM) CallString(class, name string) (result, thrown string, err error) {
	t := vm.newThread()
	defer vm.flush()
	defer vm.deleteFiles()
	defer vm.stopDaemons()
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(exit)
			if !ok {
				panic(r)
			}
			thrown = fmt.Sprintf("System.exit(%d)", e.code)
		}
	}()
	c, lerr := vm.Load(class)
	if lerr != nil {
		return "", "", lerr
	}
	m := c.methods[name+"()Ljava/lang/String;"]
	if m == nil || !m.Static() {
		return "", "", fmt.Errorf("%s has no static %s()", c.JavaName(), name)
	}
	if exc := vm.startMain(t); exc != nil {
		return "", t.stackTrace(exc), nil
	}
	v, exc := t.Invoke(m)
	if exc != nil {
		return "", t.stackTrace(exc), nil
	}
	if v.R == nil {
		return "null", "", nil
	}
	return GoString(v.R), "", nil
}
