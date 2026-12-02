package main

import (
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/vm"
)

// TestLibkcCall checks that kc run answers KcBridge.call, libkc's native
// method, as libkc does: the response, or the error's message with
// status 1, or a panic's with status 2.
func TestLibkcCall(t *testing.T) {
	const bridge = "io/github/barteo/kc/KcBridge"
	b := cf.NewClass(cf.AccPublic|cf.AccSuper|cf.AccFinal, bridge, "java/lang/Object")
	b.AddAbstractMethod(cf.AccPublic|cf.AccStatic|cf.AccNative, "call", "(I[B[I)[B")

	// main prints, for each call, status[0], a space and the response.
	m := cf.NewClass(cf.AccPublic|cf.AccSuper, "Main", "java/lang/Object")
	c := m.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
	c.AllocLocal("[Ljava/lang/String;")
	status := c.AllocLocal("[I")
	c.Iconst(1)
	c.NewArray(cf.TInt)
	c.Local(cf.ASTORE, status)
	calls := []struct {
		op  int32
		req string
	}{{1, ""}, {2, "abc"}, {3, "boom"}, {99, ""}}
	for _, call := range calls {
		resp := c.AllocLocal("[B")
		c.Iconst(call.op)
		c.Sconst(call.req)
		c.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "getBytes", "()[B")
		c.Local(cf.ALOAD, status)
		c.Invoke(cf.INVOKESTATIC, bridge, "call", "(I[B[I)[B")
		c.Local(cf.ASTORE, resp)
		c.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		c.Local(cf.ALOAD, status)
		c.Iconst(0)
		c.Op(cf.IALOAD)
		c.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "print", "(I)V")
		c.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		c.New("java/lang/String")
		c.Op(cf.DUP)
		c.Local(cf.ALOAD, resp)
		c.Invoke(cf.INVOKESPECIAL, "java/lang/String", "<init>", "([B)V")
		c.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "(Ljava/lang/String;)V")
	}
	c.Op(cf.RETURN)
	if err := c.Err(); err != nil {
		t.Fatal(err)
	}

	var out, errs strings.Builder
	v, err := vm.New(vm.Config{Classes: map[string][]byte{bridge: b.Bytes(), "Main": m.Bytes()}, Stdout: &out, Stderr: &errs,
		Natives: libkcNatives, Libraries: []string{libkcName}})
	if err != nil {
		t.Fatal(err)
	}
	if code := v.RunMain("Main", nil); code != 0 {
		t.Fatalf("exit code %d; stderr:\n%s", code, errs.String())
	}
	// A panic's message ends with its goroutine's stack.
	got := out.String()
	if !strings.HasPrefix(got, "0kc-aa/0\n0abc\n2kc: operation 3 panicked: boom\n") ||
		!strings.HasSuffix(got, "\n1kc: operation 99: unknown operation\n") {
		t.Errorf("output:\n%s", got)
	}
}
