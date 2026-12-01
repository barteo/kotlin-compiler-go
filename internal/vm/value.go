// Package vm is a JVM bytecode interpreter: it runs the class files kc
// compiles, and those of the jars on the class path, inside the kc
// process, without a JVM. The JDK classes they use are kc's own runtime
// library (internal/krt), whose methods are natives implemented here.
package vm

import "math"

// Value is a slot of the operand stack or of the locals, or a field: a
// reference in R, or a primitive in N. A long or double takes two slots
// of the stack and the locals, as on the JVM, with its value in the first.
type Value struct {
	N uint64
	R *Object
}

// Int and the other constructors make Values of primitives.
func Int(i int32) Value      { return Value{N: uint64(uint32(i))} }
func Long(l int64) Value     { return Value{N: uint64(l)} }
func Float(f float32) Value  { return Value{N: uint64(math.Float32bits(f))} }
func Double(d float64) Value { return Value{N: math.Float64bits(d)} }
func Ref(o *Object) Value    { return Value{R: o} }
func Bool(b bool) Value {
	if b {
		return Value{N: 1}
	}
	return Value{}
}

// I and the other accessors read primitives.
func (v Value) I() int32   { return int32(uint32(v.N)) }
func (v Value) J() int64   { return int64(v.N) }
func (v Value) F() float32 { return math.Float32frombits(uint32(v.N)) }
func (v Value) D() float64 { return math.Float64frombits(v.N) }
func (v Value) Z() bool    { return uint32(v.N) != 0 }

// wide reports whether a descriptor's type takes two slots.
func wide(desc byte) bool { return desc == 'J' || desc == 'D' }

// argSlots returns the slots a method descriptor's parameters take, and
// its return type's first character.
func argSlots(desc string) (slots int, ret byte) {
	i := 1
	for desc[i] != ')' {
		switch desc[i] {
		case 'J', 'D':
			slots += 2
			i++
		case 'L':
			slots++
			for desc[i] != ';' {
				i++
			}
			i++
		case '[':
			for desc[i] == '[' {
				i++
			}
			if desc[i] == 'L' {
				for desc[i] != ';' {
					i++
				}
			}
			i++
			slots++
		default:
			slots++
			i++
		}
	}
	return slots, desc[i+1]
}

// paramTypes returns a method descriptor's parameter descriptors.
func paramTypes(desc string) []string {
	var ps []string
	i := 1
	for desc[i] != ')' {
		j := i
		for desc[j] == '[' {
			j++
		}
		if desc[j] == 'L' {
			for desc[j] != ';' {
				j++
			}
		}
		ps = append(ps, desc[i:j+1])
		i = j + 1
	}
	return ps
}

// returnType returns a method descriptor's return type descriptor.
func returnType(desc string) string {
	for i := len(desc) - 1; i >= 0; i-- {
		if desc[i] == ')' {
			return desc[i+1:]
		}
	}
	return "V"
}
