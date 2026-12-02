package vm

import (
	"strings"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestPolymorphicSites checks MethodHandle.invokeExact and invoke call
// sites, which kotlinc and javac compile with the descriptor of each
// call's arguments and expected result: an exact call, invoke's
// conversions, a long's two slots, and invokeExact with the wrong type.
func TestPolymorphicSites(t *testing.T) {
	const (
		mh  = "java/lang/invoke/MethodHandle"
		mt  = "Ljava/lang/invoke/MethodType;"
		cls = "Ljava/lang/Class;"
		out = "Ljava/io/PrintStream;"
	)
	c := cf.NewClass(cf.AccPublic|cf.AccSuper, "Main", "java/lang/Object")
	add := c.NewMethod(cf.AccPublic|cf.AccStatic, "add", "(II)I")
	add.AllocLocal("I")
	add.AllocLocal("I")
	add.Local(cf.ILOAD, 0)
	add.Local(cf.ILOAD, 1)
	add.Op(cf.IADD)
	add.Op(cf.IRETURN)
	if err := add.Err(); err != nil {
		t.Fatal(err)
	}

	code := c.NewMethod(cf.AccPublic|cf.AccStatic, "main", "([Ljava/lang/String;)V")
	code.AllocLocal("[Ljava/lang/String;")
	prim := func(box, desc string) { code.FieldInsn(cf.GETSTATIC, box, "TYPE", cls) }
	// methodType(ret, [params...])
	methodType := func(ret func(), params ...func()) {
		ret()
		code.Iconst(int32(len(params)))
		code.ANewArray("java/lang/Class")
		for i, p := range params {
			code.Op(cf.DUP)
			code.Iconst(int32(i))
			p()
			code.Op(cf.AASTORE)
		}
		code.Invoke(cf.INVOKESTATIC, "java/lang/invoke/MethodType", "methodType", "("+cls+"[Ljava/lang/Class;)"+mt)
	}
	intT := func() { prim("java/lang/Integer", "I") }
	longT := func() { prim("java/lang/Long", "J") }
	find := func(kind, owner, name string, ret func(), params ...func()) int {
		code.Invoke(cf.INVOKESTATIC, "java/lang/invoke/MethodHandles", "lookup", "()Ljava/lang/invoke/MethodHandles$Lookup;")
		code.LdcClass(owner)
		code.Sconst(name)
		methodType(ret, params...)
		code.Invoke(cf.INVOKEVIRTUAL, "java/lang/invoke/MethodHandles$Lookup", kind, "("+cls+"Ljava/lang/String;"+mt+")L"+mh+";")
		l := code.AllocLocal("L" + mh + ";")
		code.Local(cf.ASTORE, l)
		return l
	}
	println := func(desc string, push func()) {
		code.FieldInsn(cf.GETSTATIC, "java/lang/System", "out", out)
		push()
		code.Invoke(cf.INVOKEVIRTUAL, "java/io/PrintStream", "println", "("+desc+")V")
	}
	addH := find("findStatic", "Main", "add", intT, intT, intT)
	sumH := find("findStatic", "java/lang/Long", "sum", longT, longT, longT)
	lenH := find("findVirtual", "java/lang/String", "length", intT)
	call := func(h int, name, desc string, args func()) func() {
		return func() {
			code.Local(cf.ALOAD, h)
			args()
			code.Invoke(cf.INVOKEVIRTUAL, mh, name, desc)
		}
	}
	boxed := func(v int32) {
		code.Iconst(v)
		code.Invoke(cf.INVOKESTATIC, "java/lang/Integer", "valueOf", "(I)Ljava/lang/Integer;")
	}
	println("I", call(addH, "invokeExact", "(II)I", func() { code.Iconst(3); code.Iconst(4) }))
	println("Ljava/lang/Object;", call(addH, "invoke", "(Ljava/lang/Integer;Ljava/lang/Integer;)Ljava/lang/Object;", func() { boxed(5); boxed(6) }))
	println("J", call(addH, "invoke", "(II)J", func() { code.Iconst(1); code.Iconst(2) }))
	println("J", call(sumH, "invokeExact", "(JJ)J", func() { code.Lconst(40); code.Lconst(2) }))
	println("Ljava/lang/Object;", call(sumH, "invoke", "(IJ)Ljava/lang/Object;", func() { code.Iconst(7); code.Lconst(8) }))
	println("I", call(lenH, "invokeExact", "(Ljava/lang/String;)I", func() { code.Sconst("hello") }))
	println("Ljava/lang/Object;", call(addH, "type", "()"+mt, func() {}))
	println("J", call(addH, "invokeExact", "(II)J", func() { code.Iconst(1); code.Iconst(2) }))
	code.Op(cf.RETURN)
	if err := code.Err(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder
	m, err := New(Config{Classes: map[string][]byte{"Main": c.Bytes()}, Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		t.Fatal(err)
	}
	if code := m.RunMain("Main", nil); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if want := "7\n11\n3\n42\n15\n5\n(int,int)int\n"; stdout.String() != want {
		t.Errorf("stdout %q, want %q; stderr:\n%s", stdout.String(), want, stderr.String())
	}
	if want := "java.lang.invoke.WrongMethodTypeException: handle's method type (int,int)int but found (int,int)long"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr %q doesn't contain %q", stderr.String(), want)
	}
}
