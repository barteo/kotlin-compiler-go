package main

import (
	"errors"

	_ "github.com/barteo/kotlin-compiler-go/internal/kaops" // registers the Analysis API operations
	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// kc run answers libkc's one native method, KcBridge.call, which kc-aa
// (jvm/kc-aa) calls through JNI on a JVM, by calling kc in its own
// process: what libkc's JNI entry (cmd/libkc/jni.go) does, without JNI.

// The values KcBridge.call stores in status[0], as cmd/libkc's.
const (
	libkcOK    = 0
	libkcError = 1
	libkcPanic = 2
)

// libkcNatives are the natives that stand in for libkc, and libkcName its
// name as System.loadLibrary takes it.
var libkcNatives = map[string]vm.Native{
	"io/github/barteo/kc/KcBridge.call(I[B[I)[B": libkcCall,
}

const libkcName = "kc"

// libkcCall is KcBridge.call(int op, byte[] request, int[] status).
func libkcCall(t *vm.Thread, a []vm.Value) (vm.Value, *vm.Object) {
	if a[1].R == nil || a[2].R == nil {
		return vm.Value{}, t.Throw("java/lang/NullPointerException", "")
	}
	status := vm.Ints(a[2].R)
	if len(status) == 0 {
		return vm.Value{}, t.Throw("java/lang/ArrayIndexOutOfBoundsException", "Index 0 out of bounds for length 0")
	}
	st := int32(libkcOK)
	out, err := kcabi.Call(kcabi.Op(a[0].I()), vm.Bytes(a[1].R))
	if err != nil {
		st = libkcError
		var e *kcabi.Error
		if errors.As(err, &e) && e.Panic {
			st = libkcPanic
		}
		out = []byte(err.Error())
	}
	status[0] = st
	return vm.Ref(t.VM().NewBytes(out)), nil
}
