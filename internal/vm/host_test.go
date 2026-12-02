package vm

import (
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestHostNatives checks that Config.Natives implement a program's native
// methods, and that System.load and loadLibrary accept the libraries
// Config.Libraries names and reject the others.
func TestHostNatives(t *testing.T) {
	build := func(body func(c *cf.Code)) map[string][]byte {
		c := cf.NewClass(cf.AccPublic|cf.AccSuper, "Main", "java/lang/Object")
		c.AddAbstractMethod(cf.AccStatic|cf.AccNative, "twice", "(I)I")
		code := c.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
		code.AllocLocal("[Ljava/lang/String;")
		body(code)
		code.Op(cf.RETURN)
		if err := code.Err(); err != nil {
			t.Fatal(err)
		}
		return map[string][]byte{"Main": c.Bytes()}
	}
	println := func(c *cf.Code, push func()) {
		c.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		push()
		c.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "(I)V")
	}
	load := func(c *cf.Code, method, arg string) {
		c.Sconst(arg)
		c.Invoke(cf.INVOKESTATIC, "java/lang/System", method, "(Ljava/lang/String;)V")
	}
	natives := map[string]Native{"Main.twice(I)I": func(t *Thread, a []Value) (Value, *Object) { return Int(2 * a[0].I()), nil }}
	tests := []struct {
		name      string
		body      func(c *cf.Code)
		code      int
		out, errs string
		noLibs    bool
		noNatives bool
	}{
		{name: "native", body: func(c *cf.Code) {
			println(c, func() { c.Iconst(21); c.Invoke(cf.INVOKESTATIC, "Main", "twice", "(I)I") })
		}, out: "42\n"},
		{name: "no native", noNatives: true, body: func(c *cf.Code) {
			println(c, func() { c.Iconst(21); c.Invoke(cf.INVOKESTATIC, "Main", "twice", "(I)I") })
		}, code: 1, errs: "java.lang.UnsatisfiedLinkError"},
		{name: "load", body: func(c *cf.Code) {
			load(c, "load", "/opt/kc/libkc.so")
			load(c, "load", "/opt/kc/kc.dll")
			load(c, "loadLibrary", "kc")
			println(c, func() { c.Iconst(1) })
		}, out: "1\n"},
		{name: "load other", body: func(c *cf.Code) { load(c, "load", "/opt/x/libother.so") },
			code: 1, errs: "java.lang.UnsatisfiedLinkError: kc run can't load native libraries: /opt/x/libother.so"},
		{name: "load relative", body: func(c *cf.Code) { load(c, "load", "libkc.so") },
			code: 1, errs: "java.lang.UnsatisfiedLinkError: Expecting an absolute path of the library: libkc.so"},
		{name: "loadLibrary other", body: func(c *cf.Code) { load(c, "loadLibrary", "other") },
			code: 1, errs: "java.lang.UnsatisfiedLinkError: kc run can't load native libraries: no other in java.library.path"},
		{name: "no libraries", noLibs: true, body: func(c *cf.Code) { load(c, "loadLibrary", "kc") },
			code: 1, errs: "java.lang.UnsatisfiedLinkError"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errs strings.Builder
			cfg := Config{Classes: build(tt.body), Stdout: &out, Stderr: &errs, Natives: natives, Libraries: []string{"kc"}}
			if tt.noLibs {
				cfg.Libraries = nil
			}
			if tt.noNatives {
				cfg.Natives = nil
			}
			m, err := New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if code := m.RunMain("Main", nil); code != tt.code {
				t.Errorf("exit code %d, want %d; stderr:\n%s", code, tt.code, errs.String())
			}
			if out.String() != tt.out {
				t.Errorf("stdout %q, want %q", out.String(), tt.out)
			}
			if !strings.Contains(errs.String(), tt.errs) {
				t.Errorf("stderr %q doesn't contain %q", errs.String(), tt.errs)
			}
		})
	}
}

func TestMapLibraryName(t *testing.T) {
	for in, want := range map[string]string{"libkc.so": "kc", "/a/libkc.dylib": "kc", `C:\a\kc.dll`: "kc", "kc": "kc", "libfoo.jnilib": "foo"} {
		if got := libraryOf(strings.ReplaceAll(in, `\`, "/")); got != want {
			t.Errorf("libraryOf(%q) = %q, want %q", in, got, want)
		}
	}
}
