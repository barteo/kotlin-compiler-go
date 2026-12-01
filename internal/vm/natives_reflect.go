package vm

import (
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// arrayElem reads element i of any array, boxing a primitive; kind is
// the element's kind.
func (t *Thread) arrayElem(arr *Object, i int32) (Value, byte, *Object) {
	if arr == nil {
		return void, 0, t.npe("")
	}
	if !arr.class.IsArray() {
		return void, 0, t.throwNew("java/lang/IllegalArgumentException", "Argument is not an array")
	}
	n := arrayLen(arr)
	if i < 0 || int(i) >= n {
		return void, 0, t.aioobe(i, n)
	}
	switch p := arr.native.(type) {
	case []*Object:
		return Ref(p[i]), 'L', nil
	case []int8:
		if arr.class.elemKind == 'Z' {
			return Bool(p[i] != 0), 'Z', nil
		}
		return Int(int32(p[i])), 'B', nil
	case []uint16:
		return Int(int32(p[i])), 'C', nil
	case []int16:
		return Int(int32(p[i])), 'S', nil
	case []int32:
		return Int(p[i]), 'I', nil
	case []int64:
		return Long(p[i]), 'J', nil
	case []float32:
		return Float(p[i]), 'F', nil
	case []float64:
		return Double(p[i]), 'D', nil
	}
	return void, 0, t.throwNew("java/lang/IllegalArgumentException", "Argument is not an array")
}

func arrayLen(arr *Object) int {
	switch p := arr.native.(type) {
	case []*Object:
		return len(p)
	case []int8:
		return len(p)
	case []uint16:
		return len(p)
	case []int16:
		return len(p)
	case []int32:
		return len(p)
	case []int64:
		return len(p)
	case []float32:
		return len(p)
	case []float64:
		return len(p)
	}
	return 0
}

// setArrayElem stores v, of kind k, in element i of an array, widening
// as Array.set does.
func (t *Thread) setArrayElem(arr *Object, i int32, v Value, k byte) *Object {
	if arr == nil {
		return t.npe("")
	}
	if !arr.class.IsArray() {
		return t.throwNew("java/lang/IllegalArgumentException", "Argument is not an array")
	}
	n := arrayLen(arr)
	if i < 0 || int(i) >= n {
		return t.aioobe(i, n)
	}
	ek := arr.class.elemKind
	if ek == '[' {
		ek = 'L'
	}
	if ek == 'L' {
		if k != 'L' {
			return t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
		}
		if v.R != nil && !v.R.class.SubclassOf(arr.class.Elem) {
			return t.throwNew("java/lang/IllegalArgumentException", "array element type mismatch")
		}
		arr.native.([]*Object)[i] = v.R
		return nil
	}
	if k == 'L' {
		if v.R == nil {
			return t.throwNew("java/lang/IllegalArgumentException", "")
		}
		bk, bv := unbox(v.R)
		if bk == 0 {
			return t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
		}
		v, k = bv, bk
	}
	if !widens(k, ek) {
		return t.throwNew("java/lang/IllegalArgumentException", "argument type mismatch")
	}
	v = widen(v, k, ek)
	switch p := arr.native.(type) {
	case []int8:
		if ek == 'Z' {
			p[i] = int8(v.I() & 1)
		} else {
			p[i] = int8(v.I())
		}
	case []uint16:
		p[i] = uint16(v.I())
	case []int16:
		p[i] = int16(v.I())
	case []int32:
		p[i] = v.I()
	case []int64:
		p[i] = v.J()
	case []float32:
		p[i] = v.F()
	case []float64:
		p[i] = v.D()
	}
	return nil
}

// widens reports whether a primitive of kind from widens to kind to.
func widens(from, to byte) bool {
	if from == to {
		return true
	}
	order := map[byte]string{'B': "SIJFD", 'S': "IJFD", 'C': "IJFD", 'I': "JFD", 'J': "FD", 'F': "D"}
	return strings.IndexByte(order[from], to) >= 0
}

func init() {
	nat := func(f func(t *Thread, a []Value) (Value, *Object)) Native { return f }
	const obj = "Ljava/lang/Object;"
	arr := "java/lang/reflect/Array"
	newArray := func(t *Thread, c *Object, dims []int32) (Value, *Object) {
		if c == nil {
			return void, t.npe("")
		}
		ec := classOf(c)
		if ec.Name == "void" || len(dims) == 0 {
			return void, t.throwNew("java/lang/IllegalArgumentException", "")
		}
		ac := ec
		for range dims {
			var err error
			if ac, err = t.vm.arrayOf(ac); err != nil {
				return void, t.throwNew("java/lang/IllegalArgumentException", err.Error())
			}
		}
		ds := make([]int, len(dims))
		for i, d := range dims {
			if d < 0 {
				return void, t.throwNew("java/lang/NegativeArraySizeException", itoa(d))
			}
			ds[i] = int(d)
		}
		o, err := t.vm.multiArray(ac, ds)
		if err != nil {
			return void, t.throwNew("java/lang/IllegalArgumentException", err.Error())
		}
		return Ref(o), nil
	}
	reg(arr,
		"newInstance(Ljava/lang/Class;I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			return newArray(t, a[0].R, []int32{a[1].I()})
		}),
		"newInstance(Ljava/lang/Class;[I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[1].R == nil {
				return void, t.npe("")
			}
			return newArray(t, a[0].R, a[1].R.native.([]int32))
		}),
		"getLength("+obj+")I", nat(func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("")
			}
			if !a[0].R.class.IsArray() {
				return void, t.throwNew("java/lang/IllegalArgumentException", "Argument is not an array")
			}
			return Int(int32(arrayLen(a[0].R))), nil
		}),
		"get("+obj+"I)"+obj, nat(func(t *Thread, a []Value) (Value, *Object) {
			v, k, exc := t.arrayElem(a[0].R, a[1].I())
			if exc != nil || k == 'L' {
				return v, exc
			}
			return Ref(t.vm.box(v, k)), nil
		}),
		"set("+obj+"I"+obj+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
			return void, t.setArrayElem(a[0].R, a[1].I(), a[2], 'L')
		}),
	)
	for _, k := range []struct {
		name string
		kind byte
	}{{"Boolean", 'Z'}, {"Byte", 'B'}, {"Char", 'C'}, {"Short", 'S'}, {"Int", 'I'}, {"Long", 'J'}, {"Float", 'F'}, {"Double", 'D'}} {
		k := k
		d := string(k.kind)
		reg(arr,
			"get"+k.name+"("+obj+"I)"+d, nat(func(t *Thread, a []Value) (Value, *Object) {
				v, ek, exc := t.arrayElem(a[0].R, a[1].I())
				if exc != nil {
					return void, exc
				}
				if ek == 'L' || !widens(ek, k.kind) {
					return void, t.throwNew("java/lang/IllegalArgumentException", "Argument is not an array of primitive type")
				}
				return widen(v, ek, k.kind), nil
			}),
			"set"+k.name+"("+obj+"I"+d+")V", nat(func(t *Thread, a []Value) (Value, *Object) {
				return void, t.setArrayElem(a[0].R, a[1].I(), a[2], k.kind)
			}),
		)
	}

	mod := "java/lang/reflect/Modifier"
	for name, bit := range map[string]int32{"Public": cf.AccPublic, "Private": cf.AccPrivate, "Protected": cf.AccProtected,
		"Static": cf.AccStatic, "Final": cf.AccFinal, "Synchronized": 0x20, "Volatile": 0x40, "Transient": 0x80,
		"Native": cf.AccNative, "Interface": cf.AccInterface, "Abstract": cf.AccAbstract, "Strict": 0x800} {
		bit := bit
		reg(mod, "is"+name+"(I)Z", nat(func(t *Thread, a []Value) (Value, *Object) { return Bool(a[0].I()&bit != 0), nil }))
	}
	reg(mod,
		"toString(I)Ljava/lang/String;", nat(func(t *Thread, a []Value) (Value, *Object) { return t.str(modifierString(a[0].I())), nil }),
		"classModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0xc1f), nil }),
		"interfaceModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0xc0f), nil }),
		"constructorModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0x7), nil }),
		"methodModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0xd3f), nil }),
		"fieldModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0xdf), nil }),
		"parameterModifiers()I", nat(func(t *Thread, a []Value) (Value, *Object) { return Int(0x10), nil }),
	)
}

// modifierString is Modifier.toString.
func modifierString(m int32) string {
	var ws []string
	for _, x := range []struct {
		bit  int32
		name string
	}{{1, "public"}, {4, "protected"}, {2, "private"}, {0x400, "abstract"}, {8, "static"}, {0x10, "final"},
		{0x80, "transient"}, {0x40, "volatile"}, {0x20, "synchronized"}, {0x100, "native"}, {0x800, "strictfp"}, {0x200, "interface"}} {
		if m&x.bit != 0 {
			ws = append(ws, x.name)
		}
	}
	return strings.Join(ws, " ")
}
