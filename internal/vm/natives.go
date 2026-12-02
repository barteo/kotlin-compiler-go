package vm

import (
	"strings"
)

// Native is a method implemented in Go. args has one Value per
// parameter, this first for an instance method, whatever their types.
// It returns the method's result, or the exception it throws.
type Native func(t *Thread, args []Value) (Value, *Object)

// natives are the runtime library's methods, by class.name+descriptor.
var natives = map[string]Native{}

// clinits are the static initializers of the runtime library's classes,
// whose class files have none, by class.
var clinits = map[string]func(t *Thread, c *Class) *Object{}

// patterns find natives that many methods share, such as exceptions'
// constructors, when natives has none for a method.
var patterns []func(m *Method) Native

// reg registers natives of a class: pairs of name+descriptor and Native.
func reg(class string, pairs ...any) {
	for i := 0; i < len(pairs); i += 2 {
		natives[class+"."+pairs[i].(string)] = pairs[i+1].(Native)
	}
}

// HasNative reports whether the VM implements a native method of the
// runtime library, given its class's internal name, its name and its
// descriptor: false if the class doesn't declare the method.
func (vm *VM) HasNative(class, name, desc string) bool {
	c, err := vm.Load(class)
	if err != nil {
		return false
	}
	m := c.DeclaredMethod(name, desc)
	return m != nil && vm.findNative(m) != nil
}

// findNative returns the Native of a method, or nil.
func (vm *VM) findNative(m *Method) Native {
	key := m.Class.Name + "." + m.Name + m.Desc
	n := vm.hostNatives[key]
	if n == nil {
		n = natives[key]
	}
	if n == nil {
		for _, p := range patterns {
			if n = p(m); n != nil {
				break
			}
		}
	}
	if n == nil {
		return nil
	}
	return adapt(m, n)
}

// adapt returns n as a method's code, taking the method's arguments as
// slots: natives take one Value per parameter, so it gathers a long's
// or a double's two slots into one.
func adapt(m *Method, n Native) Native {
	ps := paramTypes(m.Desc)
	hasWide := false
	for _, p := range ps {
		hasWide = hasWide || wide(p[0])
	}
	if !hasWide {
		return n
	}
	static := m.Static()
	return func(t *Thread, slots []Value) (Value, *Object) {
		args := make([]Value, 0, len(ps)+1)
		i := 0
		if !static {
			args = append(args, slots[0])
			i = 1
		}
		for _, p := range ps {
			args = append(args, slots[i])
			i++
			if wide(p[0]) {
				i++
			}
		}
		return n(t, args)
	}
}

// void is the result of a method that returns nothing.
var void = Value{}

// str returns a java.lang.String Value of a Go string.
func (t *Thread) str(s string) Value { return Ref(t.vm.NewString(s)) }

// jstr returns the Go string of a String argument, or "null".
func jstr(v Value) string { return GoString(v.R) }

// toString returns String.valueOf(o).
func (t *Thread) toString(o *Object) (string, *Object) {
	if o == nil {
		return "null", nil
	}
	if o.class == t.vm.stringClass {
		return GoString(o), nil
	}
	v, exc := t.InvokeVirtual(o, "toString", "()Ljava/lang/String;")
	if exc != nil {
		return "", exc
	}
	return GoString(v.R), nil
}

// toStringObj returns String.valueOf(o) as a String object.
func (t *Thread) toStringObj(o *Object) (*Object, *Object) {
	if o == nil {
		return t.vm.Intern("null"), nil
	}
	if o.class == t.vm.stringClass {
		return o, nil
	}
	v, exc := t.InvokeVirtual(o, "toString", "()Ljava/lang/String;")
	if exc != nil {
		return nil, exc
	}
	if v.R == nil {
		return t.vm.Intern("null"), nil
	}
	return v.R, nil
}

// equals calls a.equals(b).
func (t *Thread) equals(a, b *Object) (bool, *Object) {
	if a == b {
		return true, nil
	}
	if a == nil || b == nil {
		return false, nil
	}
	if a.class == t.vm.stringClass && b.class == t.vm.stringClass {
		return equalChars(chars(a), chars(b)), nil
	}
	v, exc := t.InvokeVirtual(a, "equals", "(Ljava/lang/Object;)Z", Ref(b))
	return v.Z(), exc
}

// hashCode calls o.hashCode(), 0 for null.
func (t *Thread) hashCode(o *Object) (int32, *Object) {
	if o == nil {
		return 0, nil
	}
	if o.class == t.vm.stringClass {
		return stringHash(chars(o)), nil
	}
	v, exc := t.InvokeVirtual(o, "hashCode", "()I")
	return v.I(), exc
}

// compareTo calls a.compareTo(b), of Comparable.
func (t *Thread) compareTo(a, b *Object) (int32, *Object) {
	if a == nil {
		return 0, t.npe("Cannot invoke \"java.lang.Comparable.compareTo(Object)\" because value is null")
	}
	v, exc := t.InvokeVirtual(a, "compareTo", "(Ljava/lang/Object;)I", Ref(b))
	return v.I(), exc
}

func equalChars(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// isSubclassOfName reports whether c is a subclass of the class named.
func (c *Class) isSubclassOfName(name string) bool {
	for k := c; k != nil; k = k.Super {
		if k.Name == name {
			return true
		}
	}
	return false
}

func dotted(name string) string { return strings.ReplaceAll(name, "/", ".") }
