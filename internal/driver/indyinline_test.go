package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/inline"
)

// indyLib declares the library's functions, whose metadata kc writes;
// indyLibrary gives the inline ones bodies with lambdas made by
// LambdaMetafactory, as older kotlinc versions with -Xlambdas=indy, or
// other compilers, write them, where kotlinc 2.x compiles them to
// classes.
const indyLib = `package ilib

fun interface F { fun run(x: Int): Int }

fun helper(x: Int) = x + 3

inline fun a(): Runnable = TODO()
inline fun cap(s: String): Runnable = TODO()
inline fun fn(n: Int): () -> Int = TODO()
inline fun pub(): F = TODO()
inline fun twice(f: () -> Unit): Runnable = TODO()
inline fun later(crossinline f: () -> Unit): Runnable = TODO()
inline fun <reified T> named(x: Any): Runnable = TODO()
fun interface SF : java.io.Serializable { fun get(): String }
inline fun ser(s: String): SF = TODO()
inline fun sw(x: Any?): Int = TODO()

class Box(val v: Int) {
    inline fun show(): Runnable = TODO()
}
`

const indyApp = `import ilib.*
import java.io.*

fun roundTrip(x: Any): Any {
    val b = ByteArrayOutputStream()
    ObjectOutputStream(b).use { it.writeObject(x) }
    return ObjectInputStream(ByteArrayInputStream(b.toByteArray())).use { it.readObject() }
}

fun find(xs: List<Int>): String {
    xs.forEach { x -> twice { if (x > 1) return "found $x" } }
    return "none"
}

fun main() {
    a().run()
    cap("hi").run()
    println(fn(21)())
    println(pub().run(4))
    var k = 0
    twice { k++ }.run()
    println(k)
    var n = 0
    val r = later { n += 10; println("later $n") }
    r.run()
    r.run()
    named<String>("s").run()
    named<Int>("s").run()
    println(find(listOf(1, 2, 3)))
    println((roundTrip(ser("x")) as SF).get())
    Box(9).show().run()
    println("${sw("s")} ${sw(3)} ${sw(2.0)} ${sw(null)}")
}
`

// indyLibrary writes ilib/LibKt.class into dir, over kc's, with kc's
// metadata: inline functions whose lambdas are invokedynamic calls of
// LambdaMetafactory.metafactory, of the class's private static methods,
// and of a public one (pub's, helper).
func indyLibrary(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "ilib", "LibKt.class")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := cf.ParseDetails(data)
	if err != nil {
		t.Fatal(err)
	}
	const name = "ilib/LibKt"
	c := cf.NewClass(cf.AccPublic|cf.AccFinal|cf.AccSuper, name, "java/lang/Object")
	for _, a := range d.Annotations {
		if a.Type == "Lkotlin/Metadata;" {
			c.Annotate(a, true)
		}
	}
	p := &c.Pool
	const metafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;" +
		"Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodHandle;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"
	// lambda makes the lambda of interface method sam, of type samType,
	// that impl, a static method of owner, implements.
	lambda := func(code *cf.Code, sam, site, samType, owner, impl, implDesc, inst string) {
		code.InvokeDynamic(p.Bootstrap(
			p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/invoke/LambdaMetafactory", "metafactory", metafactory)),
			p.MethodType(samType), p.MethodHandle(cf.RefInvokeStatic, p.Method(owner, impl, implDesc)), p.MethodType(inst)),
			sam, site)
	}
	method := func(access uint16, name, desc string, body func(*cf.Code)) {
		code := c.NewMethod(access, name, desc)
		for _, d := range cf.DescParams(desc) {
			code.AllocLocal(d)
		}
		body(code)
		if err := code.Err(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	const public, private = cf.AccPublic | cf.AccStatic | cf.AccFinal, cf.AccPrivate | cf.AccStatic | cf.AccSynthetic
	println := func(code *cf.Code, load func()) {
		code.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		load()
		code.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "(Ljava/lang/Object;)V")
	}
	method(public, "helper", "(I)I", func(code *cf.Code) {
		code.Local(cf.ILOAD, 0)
		code.Iconst(3)
		code.Op(cf.IADD)
		code.Op(cf.IRETURN)
	})
	method(public, "a", "()Ljava/lang/Runnable;", func(code *cf.Code) {
		lambda(code, "run", "()Ljava/lang/Runnable;", "()V", name, "lambda$a$0", "()V", "()V")
		code.Op(cf.ARETURN)
	})
	method(public, "cap", "(Ljava/lang/String;)Ljava/lang/Runnable;", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		lambda(code, "run", "(Ljava/lang/String;)Ljava/lang/Runnable;", "()V", name, "lambda$cap$0", "(Ljava/lang/String;)V", "()V")
		code.Op(cf.ARETURN)
	})
	method(public, "fn", "(I)Lkotlin/jvm/functions/Function0;", func(code *cf.Code) {
		code.Local(cf.ILOAD, 0)
		lambda(code, "invoke", "(I)Lkotlin/jvm/functions/Function0;", "()Ljava/lang/Object;", name, "lambda$fn$0",
			"(I)Ljava/lang/Integer;", "()Ljava/lang/Integer;")
		code.Op(cf.ARETURN)
	})
	method(public, "pub", "()Lilib/F;", func(code *cf.Code) {
		lambda(code, "run", "()Lilib/F;", "(I)I", name, "helper", "(I)I", "(I)I")
		code.Op(cf.ARETURN)
	})
	method(public, "twice", "(Lkotlin/jvm/functions/Function0;)Ljava/lang/Runnable;", func(code *cf.Code) {
		for range 2 {
			code.Local(cf.ALOAD, 0)
			code.InvokeInterface("kotlin/jvm/functions/Function0", "invoke", "()Ljava/lang/Object;")
			code.Op(cf.POP)
		}
		lambda(code, "run", "()Ljava/lang/Runnable;", "()V", name, "lambda$twice$0", "()V", "()V")
		code.Op(cf.ARETURN)
	})
	method(public, "later", "(Lkotlin/jvm/functions/Function0;)Ljava/lang/Runnable;", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		lambda(code, "run", "(Lkotlin/jvm/functions/Function0;)Ljava/lang/Runnable;", "()V", name, "lambda$later$0",
			"(Lkotlin/jvm/functions/Function0;)V", "()V")
		code.Op(cf.ARETURN)
	})
	method(public, "named", "(Ljava/lang/Object;)Ljava/lang/Runnable;", func(code *cf.Code) {
		println(code, func() {
			code.Local(cf.ALOAD, 0)
			code.Iconst(3) // is T
			code.Sconst("T")
			code.Invoke(cf.INVOKESTATIC, "kotlin/jvm/internal/Intrinsics", "reifiedOperationMarker", "(ILjava/lang/String;)V")
			code.InstanceOf("java/lang/Object")
			code.Invoke(cf.INVOKESTATIC, "java/lang/Boolean", "valueOf", "(Z)Ljava/lang/Boolean;")
		})
		lambda(code, "run", "()Ljava/lang/Runnable;", "()V", name, "lambda$a$0", "()V", "()V")
		code.Op(cf.ARETURN)
	})
	for _, l := range []struct{ name, text string }{{"lambda$a$0", "a"}, {"lambda$twice$0", "twice"}} {
		method(private, l.name, "()V", func(code *cf.Code) {
			println(code, func() { code.Sconst(l.text) })
			code.Op(cf.RETURN)
		})
	}
	method(private, "lambda$cap$0", "(Ljava/lang/String;)V", func(code *cf.Code) {
		println(code, func() { code.Local(cf.ALOAD, 0) })
		code.Op(cf.RETURN)
	})
	method(private, "lambda$fn$0", "(I)Ljava/lang/Integer;", func(code *cf.Code) {
		code.Local(cf.ILOAD, 0)
		code.Iconst(2)
		code.Op(cf.IMUL)
		code.Invoke(cf.INVOKESTATIC, "java/lang/Integer", "valueOf", "(I)Ljava/lang/Integer;")
		code.Op(cf.ARETURN)
	})
	const altMetafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;" +
		"[Ljava/lang/Object;)Ljava/lang/invoke/CallSite;"
	method(public, "ser", "(Ljava/lang/String;)Lilib/SF;", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.InvokeDynamic(p.Bootstrap(
			p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/invoke/LambdaMetafactory", "altMetafactory", altMetafactory)),
			p.MethodType("()Ljava/lang/String;"),
			p.MethodHandle(cf.RefInvokeStatic, p.Method(name, "lambda$ser$0", "(Ljava/lang/String;)Ljava/lang/String;")),
			p.MethodType("()Ljava/lang/String;"), p.Int(1)), // FLAG_SERIALIZABLE
			"get", "(Ljava/lang/String;)Lilib/SF;")
		code.Op(cf.ARETURN)
	})
	method(private, "lambda$ser$0", "(Ljava/lang/String;)Ljava/lang/String;", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.Sconst("!")
		code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "concat", "(Ljava/lang/String;)Ljava/lang/String;")
		code.Op(cf.ARETURN)
	})
	// sw switches on x's type with SwitchBootstraps.typeSwitch, a call
	// site the copy makes as it is.
	method(public, "sw", "(Ljava/lang/Object;)I", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.Iconst(0)
		code.InvokeDynamic(p.Bootstrap(
			p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/runtime/SwitchBootstraps", "typeSwitch", altMetafactory)),
			p.Class("java/lang/String"), p.Class("java/lang/Integer")),
			"typeSwitch", "(Ljava/lang/Object;I)I")
		code.Op(cf.IRETURN)
	})
	method(private, "lambda$later$0", "(Lkotlin/jvm/functions/Function0;)V", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.InvokeInterface("kotlin/jvm/functions/Function0", "invoke", "()Ljava/lang/Object;")
		code.Op(cf.POP)
		code.Op(cf.RETURN)
	})
	if err := os.WriteFile(path, c.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	indyBox(t, dir)
}

// indyBox writes ilib/Box.class into dir, over kc's, with kc's metadata:
// a class whose inline member show makes a lambda of a private instance
// method of the class, which the call site binds to the receiver.
func indyBox(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, "ilib", "Box.class")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := cf.ParseDetails(data)
	if err != nil {
		t.Fatal(err)
	}
	const name = "ilib/Box"
	c := cf.NewClass(cf.AccPublic|cf.AccFinal|cf.AccSuper, name, "java/lang/Object")
	for _, a := range d.Annotations {
		if a.Type == "Lkotlin/Metadata;" {
			c.Annotate(a, true)
		}
	}
	p := &c.Pool
	c.AddField(cf.AccPrivate|cf.AccFinal, "v", "I")
	method := func(access uint16, mname, desc string, body func(*cf.Code)) {
		code := c.NewMethod(access, mname, desc)
		code.AllocLocal("L" + name + ";")
		for _, d := range cf.DescParams(desc) {
			code.AllocLocal(d)
		}
		body(code)
		if err := code.Err(); err != nil {
			t.Fatalf("%s: %v", mname, err)
		}
	}
	method(cf.AccPublic, "<init>", "(I)V", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.Invoke(cf.INVOKESPECIAL, "java/lang/Object", "<init>", "()V")
		code.Local(cf.ALOAD, 0)
		code.Local(cf.ILOAD, 1)
		code.FieldInsn(cf.PUTFIELD, name, "v", "I")
		code.Op(cf.RETURN)
	})
	method(cf.AccPublic|cf.AccFinal, "getV", "()I", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, name, "v", "I")
		code.Op(cf.IRETURN)
	})
	const metafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;" +
		"Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodHandle;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"
	method(cf.AccPublic|cf.AccFinal, "show", "()Ljava/lang/Runnable;", func(code *cf.Code) {
		code.Local(cf.ALOAD, 0)
		code.InvokeDynamic(p.Bootstrap(
			p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/invoke/LambdaMetafactory", "metafactory", metafactory)),
			p.MethodType("()V"), p.MethodHandle(7, p.Method(name, "lambda$show$0", "()V")), p.MethodType("()V")), // REF_invokeSpecial
			"run", "(Lilib/Box;)Ljava/lang/Runnable;")
		code.Op(cf.ARETURN)
	})
	method(cf.AccPrivate|cf.AccSynthetic, "lambda$show$0", "()V", func(code *cf.Code) {
		code.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", "Ljava/io/PrintStream;")
		code.Sconst("box ")
		code.Local(cf.ALOAD, 0)
		code.Invoke(cf.INVOKEVIRTUAL, name, "getV", "()I")
		code.Invoke(cf.INVOKESTATIC, "java/lang/String", "valueOf", "(I)Ljava/lang/String;")
		code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "concat", "(Ljava/lang/String;)Ljava/lang/String;")
		code.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "(Ljava/lang/String;)V")
		code.Op(cf.RETURN)
	})
	if err := os.WriteFile(path, c.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestInlineIndyLambdas compiles a program against a library whose inline
// functions make lambdas with LambdaMetafactory (see indyLibrary). kc
// inlines them: a copy makes the lambda of a public method as the body
// does, and of the library class's private method, which the program's
// class can't call, with a private copy of that method in the program's
// class, named as its own lambdas' methods are. kotlinc's inliner copies
// the call site as it is, which fails with IllegalAccessError when it
// runs.
func TestInlineIndyLambdas(t *testing.T) {
	lib := stdlib()
	if lib == "" {
		t.Skip("kotlin-stdlib.jar not found: set KOTLIN_HOME")
	}
	java, err := exec.LookPath("java")
	if err != nil {
		t.Skip("java not found on PATH")
	}
	tmp := t.TempDir()
	write := func(name, src string) string {
		path := filepath.Join(tmp, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	libDir, appDir := filepath.Join(tmp, "lib"), filepath.Join(tmp, "app")
	if err := Compile([]string{write("lib.kt", indyLib)}, Options{OutDir: libDir, Jobs: 1, ClassPath: []string{lib}, ModuleName: "ilib"}); err != nil {
		t.Fatalf("kc lib: %v", err)
	}
	indyLibrary(t, libDir)
	if err := Compile([]string{write("main.kt", indyApp)}, Options{OutDir: appDir, Jobs: 1, ClassPath: []string{lib, libDir}}); err != nil {
		t.Fatalf("kc: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(appDir, "MainKt.class"))
	if err != nil {
		t.Fatal(err)
	}
	ms, err := cf.ReadMethods(data)
	if err != nil {
		t.Fatal(err)
	}
	var copies []string
	for _, m := range ms {
		if m.Access&cf.AccSynthetic != 0 && strings.Contains(m.Name, "$lambda$") {
			copies = append(copies, m.Name+m.Desc)
		}
		insns, err := m.Decode()
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		for _, in := range insns {
			if cf.INVOKEVIRTUAL <= in.Op && in.Op <= cf.INVOKEINTERFACE && (in.Owner == "ilib/LibKt" || in.Owner == "ilib/Box" && in.Name == "show") {
				t.Errorf("%s calls %s rather than inline it", m.Name, in.Name)
			}
			if in.Op == cf.INVOKEDYNAMIC && inline.LambdaSite(in.Bootstrap) && strings.HasPrefix(in.Bootstrap.Args[1].Handle.Owner, "ilib/") &&
				in.Bootstrap.Args[1].Handle.Name != "helper" {
				t.Errorf("%s makes a lambda of the library's private %s", m.Name, in.Bootstrap.Args[1].Handle.Name)
			}
		}
	}
	slices.Sort(copies)
	// The inlined lambdas take numbers, with no methods: main$lambda$3 is
	// twice's. find's copy is in forEach's lambda, find$lambda$0, after
	// twice's, find$lambda$0$0. main$lambda$5 is later's lambda, kc's
	// own, which the copy main$lambda$6 invokes.
	want := []string{
		"find$lambda$0$1()V", "main$lambda$0()V", "main$lambda$1(Ljava/lang/String;)V", "main$lambda$10(Lilib/Box;)V",
		"main$lambda$2(I)Ljava/lang/Integer;", "main$lambda$4()V", "main$lambda$6(Lkotlin/jvm/functions/Function0;)V",
		"main$lambda$7()V", "main$lambda$8()V", "main$lambda$9(Ljava/lang/String;)Ljava/lang/String;",
	}
	if !slices.Equal(copies, want) {
		t.Errorf("copies of the lambdas' methods:\n got %v\nwant %v", copies, want)
	}

	cmd := exec.Command(java, "-Xverify:all", "-cp", strings.Join([]string{appDir, libDir, lib}, string(os.PathListSeparator)), "MainKt")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(e string) bool {
		return strings.HasPrefix(e, "JAVA_TOOL_OPTIONS=") || strings.HasPrefix(e, "_JAVA_OPTIONS=")
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("java: %v\n%s", err, out)
	}
	const wantOut = "a\nhi\n42\n7\ntwice\n2\nlater 10\nlater 20\ntrue\na\nfalse\na\nfound 2\nx!\nbox 9\n0 1 2 -1\n"
	if string(out) != wantOut {
		t.Errorf("output:\n%s\nwant:\n%s", out, wantOut)
	}
}
