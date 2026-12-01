package vm

import (
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"strconv"
	"strings"
)

func init() {
	patterns = append(patterns, baseEnum)
	reg("java/lang/NullPointerException",
		"getMessage()Ljava/lang/String;", Native(func(t *Thread, a []Value) (Value, *Object) { return Ref(throwableOf(a[0].R).message), nil }),
		"fillInStackTrace()Ljava/lang/Throwable;", Native(func(t *Thread, a []Value) (Value, *Object) {
			t.fillInStackTrace(a[0].R)
			return a[0], nil
		}),
	)
	// Integer.getInteger and Long.getLong: a system property as a number.
	prop := func(t *Thread, name *Object, bits int) (int64, bool) {
		if name == nil {
			return 0, false
		}
		v, ok := t.vm.props[GoString(name)]
		if !ok {
			return 0, false
		}
		n, err := parseJavaLongDecode(v, bits)
		return n, err == nil
	}
	for _, k := range []struct {
		class, name string
		d           byte
		bits        int
	}{{"java/lang/Integer", "getInteger", 'I', 32}, {"java/lang/Long", "getLong", 'J', 64}} {
		k := k
		box := "L" + k.class + ";"
		get := func(t *Thread, a []Value, def Value) (Value, *Object) {
			if n, ok := prop(t, a[0].R, k.bits); ok {
				if k.d == 'I' {
					return Ref(t.vm.box(Int(int32(n)), 'I')), nil
				}
				return Ref(t.vm.box(Long(n), 'J')), nil
			}
			return def, nil
		}
		reg(k.class,
			k.name+"(Ljava/lang/String;)"+box, Native(func(t *Thread, a []Value) (Value, *Object) { return get(t, a, void) }),
			k.name+"(Ljava/lang/String;"+box+")"+box, Native(func(t *Thread, a []Value) (Value, *Object) { return get(t, a, a[1]) }),
			k.name+"(Ljava/lang/String;"+string(k.d)+")"+box, Native(func(t *Thread, a []Value) (Value, *Object) {
				return get(t, a, Ref(t.vm.box(a[1], k.d)))
			}),
		)
	}
}

// parseJavaLongDecode is Long.decode: an optional sign, then decimal,
// 0x, 0X or # hex, or 0 octal.
func parseJavaLongDecode(s string, bits int) (int64, error) {
	neg := false
	if strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		neg = s[0] == '-'
		s = s[1:]
	}
	base := 10
	switch {
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "#"):
		base, s = 16, s[1:]
	case len(s) > 1 && s[0] == '0':
		base, s = 8, s[1:]
	}
	if s == "" || s[0] == '-' || s[0] == '+' {
		return 0, strconv.ErrSyntax
	}
	if neg {
		s = "-" + s
	}
	return strconv.ParseInt(s, base, bits)
}

func isEnum(c *Class) bool {
	return c.Access&cf.AccEnum != 0 && c.Super != nil && c.Super.Name == "java/lang/Enum"
}

// initBaseEnum makes the constants of a runtime library enum, as its
// static initializer would.
func (t *Thread) initBaseEnum(c *Class) {
	var ord int32
	for _, f := range c.fields {
		if f.Static() && f.Access&cf.AccEnum != 0 {
			o := t.vm.alloc(c)
			o.native = &enumState{name: t.vm.Intern(f.Name), ordinal: ord}
			c.statics[f.slot] = Ref(o)
			ord++
		}
	}
}

// baseEnumConstants returns the constants of a runtime library enum.
func baseEnumConstants(c *Class) []*Object {
	var out []*Object
	for _, f := range c.fields {
		if f.Static() && f.Access&cf.AccEnum != 0 {
			out = append(out, c.statics[f.slot].R)
		}
	}
	return out
}

// baseEnum gives the runtime library's enums values and valueOf.
func baseEnum(m *Method) Native {
	c := m.Class
	if !isEnum(c) {
		return nil
	}
	switch m.Name + m.Desc {
	case "values()[L" + c.Name + ";":
		return func(t *Thread, a []Value) (Value, *Object) {
			return Ref(t.vm.NewObjectArray(c.Name, baseEnumConstants(c))), nil
		}
	case "valueOf(Ljava/lang/String;)L" + c.Name + ";":
		return func(t *Thread, a []Value) (Value, *Object) {
			if a[0].R == nil {
				return void, t.npe("Name is null")
			}
			name := GoString(a[0].R)
			for _, o := range baseEnumConstants(c) {
				if GoString(enumOf(o).name) == name {
					return Ref(o), nil
				}
			}
			return void, t.throwNew("java/lang/IllegalArgumentException", "No enum constant "+c.JavaName()+"."+name)
		}
	}
	return nil
}
