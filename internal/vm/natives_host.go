package vm

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unsafe"
)

// Native libraries: kc run runs no native code, but its host can stand in
// for a library (Config.Natives and Config.Libraries), as kc run does for
// libkc, kc's own JNI library.

// mapLibraryName is System.mapLibraryName on the host's OS.
func mapLibraryName(name string) string {
	switch runtime.GOOS {
	case "windows":
		return name + ".dll"
	case "darwin":
		return "lib" + name + ".dylib"
	}
	return "lib" + name + ".so"
}

// libraryOf returns the name System.loadLibrary would take for a library
// file: "kc" for libkc.so, libkc.dylib or kc.dll.
func libraryOf(path string) string {
	name := filepath.Base(path)
	for _, ext := range []string{".so", ".dylib", ".dll", ".jnilib"} {
		if strings.HasSuffix(name, ext) {
			name = strings.TrimSuffix(name, ext)
			if ext != ".dll" {
				name = strings.TrimPrefix(name, "lib")
			}
			break
		}
	}
	return name
}

// loadLibrary succeeds if the host stands in for the library, and throws
// UnsatisfiedLinkError, as a JVM that can't load it does, if not.
func (t *Thread) loadLibrary(v Value, byName bool) (Value, *Object) {
	if v.R == nil {
		return void, t.npe("")
	}
	s := jstr(v)
	name := s
	if !byName {
		if !filepath.IsAbs(s) {
			return void, t.throwNew("java/lang/UnsatisfiedLinkError", "Expecting an absolute path of the library: "+s)
		}
		name = libraryOf(s)
	}
	if slices.Contains(t.vm.hostLibs, name) {
		return void, nil
	}
	if byName {
		return void, t.throwNew("java/lang/UnsatisfiedLinkError", "kc run can't load native libraries: no "+s+" in java.library.path")
	}
	return void, t.throwNew("java/lang/UnsatisfiedLinkError", "kc run can't load native libraries: "+s)
}

func init() {
	load := func(i int, byName bool) Native {
		return func(t *Thread, a []Value) (Value, *Object) { return t.loadLibrary(a[i], byName) }
	}
	reg("java/lang/System",
		"load(Ljava/lang/String;)V", load(0, false),
		"loadLibrary(Ljava/lang/String;)V", load(0, true),
		"mapLibraryName(Ljava/lang/String;)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			return t.str(mapLibraryName(jstr(a[0]))), nil
		}))
	reg("java/lang/Runtime",
		"load(Ljava/lang/String;)V", load(1, false),
		"loadLibrary(Ljava/lang/String;)V", load(1, true))
}

// Bytes returns the elements of a byte[], or nil if o isn't one. They are
// the array's: writing them writes the array.
func Bytes(o *Object) []byte {
	if o == nil || o.class.elemKind != 'B' {
		return nil
	}
	b, _ := o.native.([]int8)
	return unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(b))), len(b))
}

// Ints returns the elements of an int[], or nil if o isn't one.
func Ints(o *Object) []int32 {
	if o == nil {
		return nil
	}
	i, _ := o.native.([]int32)
	return i
}

// NewBytes returns a byte[] holding a copy of b.
func (vm *VM) NewBytes(b []byte) *Object {
	o := vm.newPrimArray('B', len(b))
	copy(Bytes(o), b)
	return o
}

// VM returns the thread's VM.
func (t *Thread) VM() *VM { return t.vm }
