package vm

import (
	"math"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// Opcodes the classfile package doesn't name.
const (
	opNop        = 0x00
	opIload0     = 0x1a
	opLshl       = 0x79
	opIshl       = 0x78
	opIshr       = 0x7a
	opLshr       = 0x7b
	opIushr      = 0x7c
	opLushr      = 0x7d
	opLand       = 0x7f
	opIor        = 0x80
	opLor        = 0x81
	opLxor       = 0x83
	opDupX2      = 0x5b
	opDup2X1     = 0x5d
	opDup2X2     = 0x5e
	opSwap       = 0x5f
	opMonEnter   = 0xc2
	opMonExit    = 0xc3
	opMultiANew  = 0xc5
	opTableswtch = 0xaa
	opLookupswch = 0xab
)

// run interprets a method's code in frame f: its locals, then its
// operand stack. It returns the method's result, or the exception it
// throws.
func (t *Thread) run(m *Method, f []Value, fr *frame) (ret Value, exc *Object) {
	code := m.code
	locals := f[:m.maxLocals]
	stack := f[m.maxLocals:]
	sp := 0
	pc := 0
	for {
		in := &code[pc]
		fr.pc = pc
		if opStats {
			countOp(code, pc)
		}
		pc++
		switch in.op {
		case opNop:
		case cf.ACONST_NULL:
			stack[sp] = Value{}
			sp++
		case cf.ICONST_M1, cf.ICONST_M1 + 1, cf.ICONST_M1 + 2, cf.ICONST_M1 + 3, cf.ICONST_M1 + 4, cf.ICONST_M1 + 5, cf.ICONST_5:
			stack[sp] = Int(in.a)
			sp++
		case cf.LCONST_0, cf.LCONST_1:
			stack[sp] = Long(int64(in.op - cf.LCONST_0))
			sp += 2
		case cf.FCONST_0, cf.FCONST_1, cf.FCONST_2:
			stack[sp] = Float(float32(in.op - cf.FCONST_0))
			sp++
		case cf.DCONST_0, cf.DCONST_1:
			stack[sp] = Double(float64(in.op - cf.DCONST_0))
			sp += 2
		case cf.BIPUSH, cf.SIPUSH:
			stack[sp] = Int(in.a)
			sp++
		case cf.LDC:
			s := in.sym
			switch s.kind {
			case cf.ConstInt, cf.ConstFloat:
				stack[sp] = s.value
				sp++
			case cf.ConstLong, cf.ConstDouble:
				stack[sp] = s.value
				sp += 2
			default:
				v, e := t.ldc(s)
				if e != nil {
					exc = e
					break
				}
				stack[sp] = v
				sp++
			}
		case cf.ILOAD, cf.FLOAD, cf.ALOAD:
			stack[sp] = locals[in.a]
			sp++
		case cf.LLOAD, cf.DLOAD:
			stack[sp] = locals[in.a]
			sp += 2
		case cf.ISTORE, cf.FSTORE, cf.ASTORE:
			sp--
			locals[in.a] = stack[sp]
		case cf.LSTORE, cf.DSTORE:
			sp -= 2
			locals[in.a] = stack[sp]
		case cf.IALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]int32); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Int(arr[i])
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.LALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]int64); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Long(arr[i])

					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v

		case cf.FALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]float32); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Float(arr[i])
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.DALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]float64); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Double(arr[i])

					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v

		case cf.AALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]*Object); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Ref(arr[i])
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.BALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]int8); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Int(int32(arr[i]))
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.CALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]uint16); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Int(int32(arr[i]))
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.SALOAD:
			a, i := stack[sp-2].R, stack[sp-1].I()
			if a != nil {
				if arr, ok := a.native.([]int16); ok && uint32(i) < uint32(len(arr)) {
					stack[sp-2] = Int(int32(arr[i]))
					sp--
					break
				}
			}
			v, e := t.arrayLoad(a, i)
			if e != nil {
				sp -= 2
				exc = e
				break
			}
			stack[sp-2] = v
			sp--
		case cf.IASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]int32); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = v.I()
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.LASTORE:
			v, i, a := stack[sp-2], stack[sp-3].I(), stack[sp-4].R
			sp -= 4
			if a != nil {
				if arr, ok := a.native.([]int64); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = v.J()
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.FASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]float32); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = v.F()
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.DASTORE:
			v, i, a := stack[sp-2], stack[sp-3].I(), stack[sp-4].R
			sp -= 4
			if a != nil {
				if arr, ok := a.native.([]float64); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = v.D()
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.CASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]uint16); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = uint16(v.I())
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.SASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]int16); ok && uint32(i) < uint32(len(arr)) {
					arr[i] = int16(v.I())
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.BASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]int8); ok && uint32(i) < uint32(len(arr)) {
					if a.class.elemKind == 'Z' {
						arr[i] = int8(v.I() & 1)
					} else {
						arr[i] = int8(v.I())
					}
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.AASTORE:
			v, i, a := stack[sp-1], stack[sp-2].I(), stack[sp-3].R
			sp -= 3
			if a != nil {
				if arr, ok := a.native.([]*Object); ok && uint32(i) < uint32(len(arr)) && (v.R == nil || a.class.Elem.Name == "java/lang/Object" || v.R.class.SubclassOf(a.class.Elem)) {
					arr[i] = v.R
					break
				}
			}
			exc = t.arrayStore(a, i, v)
		case cf.POP:
			sp--
		case cf.POP2:
			sp -= 2
		case cf.DUP:
			stack[sp] = stack[sp-1]
			sp++
		case cf.DUP_X1:
			v1, v2 := stack[sp-1], stack[sp-2]
			stack[sp-2], stack[sp-1], stack[sp] = v1, v2, v1
			sp++
		case opDupX2:
			v1, v2, v3 := stack[sp-1], stack[sp-2], stack[sp-3]
			stack[sp-3], stack[sp-2], stack[sp-1], stack[sp] = v1, v3, v2, v1
			sp++
		case cf.DUP2:
			stack[sp], stack[sp+1] = stack[sp-2], stack[sp-1]
			sp += 2
		case opDup2X1:
			v1, v2, v3 := stack[sp-1], stack[sp-2], stack[sp-3]
			stack[sp-3], stack[sp-2], stack[sp-1], stack[sp], stack[sp+1] = v2, v1, v3, v2, v1
			sp += 2
		case opDup2X2:
			v1, v2, v3, v4 := stack[sp-1], stack[sp-2], stack[sp-3], stack[sp-4]
			stack[sp-4], stack[sp-3], stack[sp-2], stack[sp-1], stack[sp], stack[sp+1] = v2, v1, v4, v3, v2, v1
			sp += 2
		case opSwap:
			stack[sp-1], stack[sp-2] = stack[sp-2], stack[sp-1]
		case cf.IADD:
			stack[sp-2] = Int(stack[sp-2].I() + stack[sp-1].I())
			sp--
		case cf.LADD:
			stack[sp-4] = Long(stack[sp-4].J() + stack[sp-2].J())
			sp -= 2
		case cf.FADD:
			stack[sp-2] = Float(stack[sp-2].F() + stack[sp-1].F())
			sp--
		case cf.DADD:
			stack[sp-4] = Double(stack[sp-4].D() + stack[sp-2].D())
			sp -= 2
		case cf.ISUB:
			stack[sp-2] = Int(stack[sp-2].I() - stack[sp-1].I())
			sp--
		case cf.LSUB:
			stack[sp-4] = Long(stack[sp-4].J() - stack[sp-2].J())
			sp -= 2
		case cf.FSUB:
			stack[sp-2] = Float(stack[sp-2].F() - stack[sp-1].F())
			sp--
		case cf.DSUB:
			stack[sp-4] = Double(stack[sp-4].D() - stack[sp-2].D())
			sp -= 2
		case cf.IMUL:
			stack[sp-2] = Int(stack[sp-2].I() * stack[sp-1].I())
			sp--
		case cf.LMUL:
			stack[sp-4] = Long(stack[sp-4].J() * stack[sp-2].J())
			sp -= 2
		case cf.FMUL:
			stack[sp-2] = Float(stack[sp-2].F() * stack[sp-1].F())
			sp--
		case cf.DMUL:
			stack[sp-4] = Double(stack[sp-4].D() * stack[sp-2].D())
			sp -= 2
		case cf.IDIV, cf.IREM:
			b := stack[sp-1].I()
			if b == 0 {
				exc = t.throwNew("java/lang/ArithmeticException", "/ by zero")
				break
			}
			a := stack[sp-2].I()
			if in.op == cf.IDIV {
				stack[sp-2] = Int(a / b)
			} else {
				stack[sp-2] = Int(a % b)
			}
			sp--
		case cf.LDIV, cf.LREM:
			b := stack[sp-2].J()
			if b == 0 {
				exc = t.throwNew("java/lang/ArithmeticException", "/ by zero")
				break
			}
			a := stack[sp-4].J()
			if in.op == cf.LDIV {
				stack[sp-4] = Long(a / b)
			} else {
				stack[sp-4] = Long(a % b)
			}
			sp -= 2
		case cf.FDIV:
			stack[sp-2] = Float(stack[sp-2].F() / stack[sp-1].F())
			sp--
		case cf.DDIV:
			stack[sp-4] = Double(stack[sp-4].D() / stack[sp-2].D())
			sp -= 2
		case cf.FREM:
			stack[sp-2] = Float(float32(math.Mod(float64(stack[sp-2].F()), float64(stack[sp-1].F()))))
			sp--
		case cf.DREM:
			stack[sp-4] = Double(math.Mod(stack[sp-4].D(), stack[sp-2].D()))
			sp -= 2
		case cf.INEG:
			stack[sp-1] = Int(-stack[sp-1].I())
		case cf.LNEG:
			stack[sp-2] = Long(-stack[sp-2].J())
		case cf.FNEG:
			stack[sp-1] = Float(-stack[sp-1].F())
		case cf.DNEG:
			stack[sp-2] = Double(-stack[sp-2].D())
		case opIshl:
			stack[sp-2] = Int(stack[sp-2].I() << (stack[sp-1].I() & 31))
			sp--
		case opLshl:
			stack[sp-3] = Long(stack[sp-3].J() << (stack[sp-1].I() & 63))
			sp--
		case opIshr:
			stack[sp-2] = Int(stack[sp-2].I() >> (stack[sp-1].I() & 31))
			sp--
		case opLshr:
			stack[sp-3] = Long(stack[sp-3].J() >> (stack[sp-1].I() & 63))
			sp--
		case opIushr:
			stack[sp-2] = Int(int32(uint32(stack[sp-2].I()) >> (stack[sp-1].I() & 31)))
			sp--
		case opLushr:
			stack[sp-3] = Long(int64(uint64(stack[sp-3].J()) >> (stack[sp-1].I() & 63)))
			sp--
		case cf.IAND:
			stack[sp-2] = Int(stack[sp-2].I() & stack[sp-1].I())
			sp--
		case opLand:
			stack[sp-4] = Long(stack[sp-4].J() & stack[sp-2].J())
			sp -= 2
		case opIor:
			stack[sp-2] = Int(stack[sp-2].I() | stack[sp-1].I())
			sp--
		case opLor:
			stack[sp-4] = Long(stack[sp-4].J() | stack[sp-2].J())
			sp -= 2
		case cf.IXOR:
			stack[sp-2] = Int(stack[sp-2].I() ^ stack[sp-1].I())
			sp--
		case opLxor:
			stack[sp-4] = Long(stack[sp-4].J() ^ stack[sp-2].J())
			sp -= 2
		case cf.IINC:
			locals[in.a] = Int(locals[in.a].I() + in.b)
		case cf.I2L:
			stack[sp-1] = Long(int64(stack[sp-1].I()))
			sp++
		case cf.I2F:
			stack[sp-1] = Float(float32(stack[sp-1].I()))
		case cf.I2D:
			stack[sp-1] = Double(float64(stack[sp-1].I()))
			sp++
		case cf.L2I:
			stack[sp-2] = Int(int32(stack[sp-2].J()))
			sp--
		case cf.L2F:
			stack[sp-2] = Float(float32(stack[sp-2].J()))
			sp--
		case cf.L2D:
			stack[sp-2] = Double(float64(stack[sp-2].J()))
		case cf.F2I:
			stack[sp-1] = Int(f2i(float64(stack[sp-1].F())))
		case cf.F2L:
			stack[sp-1] = Long(f2l(float64(stack[sp-1].F())))
			sp++
		case cf.F2D:
			stack[sp-1] = Double(float64(stack[sp-1].F()))
			sp++
		case cf.D2I:
			stack[sp-2] = Int(f2i(stack[sp-2].D()))
			sp--
		case cf.D2L:
			stack[sp-2] = Long(f2l(stack[sp-2].D()))
		case cf.D2F:
			stack[sp-2] = Float(float32(stack[sp-2].D()))
			sp--
		case cf.I2B:
			stack[sp-1] = Int(int32(int8(stack[sp-1].I())))
		case cf.I2C:
			stack[sp-1] = Int(int32(uint16(stack[sp-1].I())))
		case cf.I2S:
			stack[sp-1] = Int(int32(int16(stack[sp-1].I())))
		case cf.LCMP:
			a, b := stack[sp-4].J(), stack[sp-2].J()
			sp -= 3
			stack[sp-1] = Int(cmp3(a < b, a > b))
		case cf.FCMPL, cf.FCMPG:
			a, b := stack[sp-2].F(), stack[sp-1].F()
			sp--
			stack[sp-1] = Int(fcmp(float64(a), float64(b), in.op == cf.FCMPG))
		case cf.DCMPL, cf.DCMPG:
			a, b := stack[sp-4].D(), stack[sp-2].D()
			sp -= 3
			stack[sp-1] = Int(fcmp(a, b, in.op == cf.DCMPG))
		case cf.IFEQ:
			sp--
			if stack[sp].I() == 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFNE:
			sp--
			if stack[sp].I() != 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFLT:
			sp--
			if stack[sp].I() < 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFGE:
			sp--
			if stack[sp].I() >= 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFGT:
			sp--
			if stack[sp].I() > 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFLE:
			sp--
			if stack[sp].I() <= 0 {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPEQ:
			sp -= 2
			if stack[sp].I() == stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPNE:
			sp -= 2
			if stack[sp].I() != stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPLT:
			sp -= 2
			if stack[sp].I() < stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPGE:
			sp -= 2
			if stack[sp].I() >= stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPGT:
			sp -= 2
			if stack[sp].I() > stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ICMPLE:
			sp -= 2
			if stack[sp].I() <= stack[sp+1].I() {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ACMPEQ:
			sp -= 2
			if stack[sp].R == stack[sp+1].R {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IF_ACMPNE:
			sp -= 2
			if stack[sp].R != stack[sp+1].R {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFNULL:
			sp--
			if stack[sp].R == nil {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.IFNONNULL:
			sp--
			if stack[sp].R != nil {
				if int(in.a) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.a)
			}
		case cf.GOTO:
			pc = int(in.a)
			if t.vm.halted.Load() {
				return Value{}, t.halt()
			}
		case opTableswtch:
			sp--
			k := stack[sp].I()
			s := in.sym
			next := pc
			pc = int(in.a)
			if len(s.keys) > 0 && k >= s.keys[0] && int(k-s.keys[0]) < len(s.keys) {
				pc = int(s.targets[k-s.keys[0]])
			}
			if pc < next && t.vm.halted.Load() {
				return Value{}, t.halt()
			}
		case opLookupswch:
			sp--
			k := stack[sp].I()
			s := in.sym
			next := pc
			pc = int(in.a)
			for i, key := range s.keys {
				if key == k {
					pc = int(s.targets[i])
					break
				}
			}
			if pc < next && t.vm.halted.Load() {
				return Value{}, t.halt()
			}
		case cf.IRETURN, cf.FRETURN, cf.ARETURN, cf.LRETURN, cf.DRETURN:
			return stack[sp-1-isWideReturn(in.op)], nil
		case cf.RETURN:
			return Value{}, nil
		case cf.GETSTATIC, cf.PUTSTATIC:
			r, e := in.sym.res.Load(), (*Object)(nil)
			if r == nil {
				r, e = t.resolveField(in.sym, true)
			}
			if e != nil {
				exc = e
				break
			}
			fd := r.field
			c := fd.Class
			if c.state.Load() != stateInitialized {
				if e := t.initClass(c); e != nil {
					exc = e
					break
				}
			}
			w := r.wide
			if in.op == cf.GETSTATIC {
				if r.volatile {
					l := slotLock(&c.statics[r.slot])
					l.Lock()
					stack[sp] = c.statics[r.slot]
					l.Unlock()
				} else {
					stack[sp] = c.statics[r.slot]
				}
				sp++
				if w {
					sp++
				}
			} else {
				sp--
				if w {
					sp--
				}
				if r.volatile {
					// A Value is two words: a lock keeps another
					// thread from reading half of a write.
					l := slotLock(&c.statics[r.slot])
					l.Lock()
					c.statics[r.slot] = stack[sp]
					l.Unlock()
				} else {
					c.statics[r.slot] = stack[sp]
				}
			}
		case cf.GETFIELD:
			r, e := in.sym.res.Load(), (*Object)(nil)
			if r == nil {
				r, e = t.resolveField(in.sym, false)
			}
			if e != nil {
				exc = e
				break
			}
			o := stack[sp-1].R
			if o == nil {
				exc = t.npe("Cannot read field \"" + in.sym.name + "\" because value is null")
				break
			}
			if r.volatile {
				// As PUTFIELD: a field updater's writes hold this lock.
				l := atomicLock(o)
				l.Lock()
				stack[sp-1] = o.fields[r.slot]
				l.Unlock()
			} else {
				stack[sp-1] = o.fields[r.slot]
			}
			if r.wide {
				sp++
			}
		case cf.PUTFIELD:
			r, e := in.sym.res.Load(), (*Object)(nil)
			if r == nil {
				r, e = t.resolveField(in.sym, false)
			}
			if e != nil {
				exc = e
				break
			}
			n := 1
			if r.wide {
				n = 2
			}
			o := stack[sp-n-1].R
			if o == nil {
				exc = t.npe("Cannot assign field \"" + in.sym.name + "\" because value is null")
				break
			}
			if r.volatile {
				// A field updater's compareAndSet holds this lock.
				l := atomicLock(o)
				l.Lock()
				o.fields[r.slot] = stack[sp-n]
				l.Unlock()
			} else {
				o.fields[r.slot] = stack[sp-n]
			}
			sp -= n + 1
		case cf.INVOKEVIRTUAL, cf.INVOKEINTERFACE, cf.INVOKESPECIAL, cf.INVOKESTATIC:
			r, e := in.sym.res.Load(), (*Object)(nil)
			if r == nil {
				r, e = t.resolveMethod(in.sym, in.op)
			}
			if e != nil {
				exc = e
				break
			}
			m := r.method
			n := m.slots
			switch r.call {
			case callStatic:
				if c := m.Class; c.state.Load() != stateInitialized {
					if e := t.initClass(c); e != nil {
						exc = e
					}
				}
			case callVirtual:
				recv := stack[sp-n].R
				if recv == nil {
					exc = t.npe("Cannot invoke \"" + javaMethodName(in.sym) + "\" because value is null")
				} else if ic := r.ic.Load(); ic != nil && ic.classes[0] == recv.class {
					m = ic.methods[0]
				} else if hit := ic.lookupOrNil(recv.class); hit != nil {
					m = hit
				} else if hit = r.mega.Load().lookupOrNil(recv.class); hit != nil {
					m = hit
				} else if target := recv.class.findVirtual(r.key); target != nil {
					t.cacheTarget(r, ic, recv.class, target)
					m = target
				} else {
					exc = t.throwNew("java/lang/AbstractMethodError", recv.class.JavaName()+"."+m.Name+m.Desc)
				}
			default:
				if stack[sp-n].R == nil {
					exc = t.npe("Cannot invoke \"" + javaMethodName(in.sym) + "\" because value is null")
				}
			}
			if exc != nil {
				break
			}
			if m.ready.Load() && m.field != nil {
				// An accessor: read or write its field here. Its symbol
				// resolves the first time the method runs.
				if fa := m.field.res.Load(); fa != nil && !fa.volatile && !traceOn {
					recv := stack[sp-n].R
					if m.accessor == 'g' {
						stack[sp-n] = recv.fields[fa.slot]
						sp -= n - 1
						if m.ret == 'J' || m.ret == 'D' {
							sp++
						}
					} else {
						recv.fields[fa.slot] = stack[sp-n+1]
						sp -= n
					}
					break
				}
			}
			v, e := t.invoke(m, stack[sp-n:sp])
			sp -= n
			if e != nil {
				exc = e
				break
			}
			switch m.ret {
			case 'V':
			case 'J', 'D':
				stack[sp] = v
				sp += 2
			default:
				stack[sp] = v
				sp++
			}
		case cf.INVOKEDYNAMIC:
			v, n, e := t.invokeDynamic(in.sym, stack[:sp])
			sp -= n
			if e != nil {
				exc = e
				break
			}
			stack[sp] = v
			sp++
		case cf.NEW:
			var c *Class
			var e *Object
			if r := in.sym.res.Load(); r != nil {
				c = r.class
			} else {
				c, e = t.resolveClass(in.sym)
			}
			if e != nil {
				exc = e
				break
			}
			if c.state.Load() != stateInitialized {
				if e := t.initClass(c); e != nil {
					exc = e
					break
				}
			}
			if c.Access&(cf.AccAbstract|cf.AccInterface) != 0 {
				exc = t.throwNew("java/lang/InstantiationError", c.JavaName())
				break
			}
			stack[sp] = Ref(t.vm.alloc(c))
			sp++
		case cf.NEWARRAY:
			n := stack[sp-1].I()
			if n < 0 {
				exc = t.throwNew("java/lang/NegativeArraySizeException", itoa(n))
				break
			}
			stack[sp-1] = Ref(t.vm.newPrimArray(newarrayKinds[in.a], int(n)))
		case cf.ANEWARRAY:
			var c *Class
			var e *Object
			if r := in.sym.res.Load(); r != nil {
				c = r.class
			} else {
				c, e = t.resolveClass(in.sym)
			}
			if e != nil {
				exc = e
				break
			}
			n := stack[sp-1].I()
			if n < 0 {
				exc = t.throwNew("java/lang/NegativeArraySizeException", itoa(n))
				break
			}
			ac, err := t.vm.arrayOf(c)
			if err != nil {
				exc = t.linkError(err)
				break
			}
			stack[sp-1] = Ref(&Object{class: ac, native: make([]*Object, n)})
		case opMultiANew:
			var c *Class
			var e *Object
			if r := in.sym.res.Load(); r != nil {
				c = r.class
			} else {
				c, e = t.resolveClass(in.sym)
			}
			if e != nil {
				exc = e
				break
			}
			dims := make([]int, in.a)
			neg := false
			for i := range dims {
				dims[i] = int(stack[sp-int(in.a)+i].I())
				neg = neg || dims[i] < 0
			}
			sp -= int(in.a)
			if neg {
				exc = t.throwNew("java/lang/NegativeArraySizeException", "")
				break
			}
			o, err := t.vm.multiArray(c, dims)
			if err != nil {
				exc = t.linkError(err)
				break
			}
			stack[sp] = Ref(o)
			sp++
		case cf.ARRAYLENGTH:
			a := stack[sp-1].R
			if a == nil {
				exc = t.npe("Cannot read the array length because value is null")
				break
			}
			stack[sp-1] = Int(int32(a.ArrayLength()))
		case cf.ATHROW:
			o := stack[sp-1].R
			if o == nil {
				exc = t.npe("Cannot throw exception because value is null")
				break
			}
			exc = o
		case cf.CHECKCAST:
			o := stack[sp-1].R
			if o == nil {
				break
			}
			var c *Class
			var e *Object
			if r := in.sym.res.Load(); r != nil {
				c = r.class
			} else {
				c, e = t.resolveClass(in.sym)
			}
			if e != nil {
				exc = e
				break
			}
			if !o.class.SubclassOf(c) {
				exc = t.throwNew("java/lang/ClassCastException", castMessage(o.class, c))
			}
		case cf.INSTANCEOF:
			o := stack[sp-1].R
			if o == nil {
				stack[sp-1] = Int(0)
				break
			}
			var c *Class
			var e *Object
			if r := in.sym.res.Load(); r != nil {
				c = r.class
			} else {
				c, e = t.resolveClass(in.sym)
			}
			if e != nil {
				exc = e
				break
			}
			stack[sp-1] = Bool(o.class.SubclassOf(c))
		case opMonEnter:
			sp--
			o := stack[sp].R
			if o == nil {
				exc = t.npe("Cannot enter synchronized block because value is null")
				break
			}
			o.monitor().enter(t)
		case opMonExit:
			sp--
			o := stack[sp].R
			if o == nil {
				exc = t.npe("Cannot exit synchronized block because value is null")
				break
			}
			if !o.monitor().exit(t) {
				exc = t.throwNew("java/lang/IllegalMonitorStateException", "")
			}
		case opIfIconstEQ:
			if locals[in.a].I() == in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIconstNE:
			if locals[in.a].I() != in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIconstLT:
			if locals[in.a].I() < in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIconstGE:
			if locals[in.a].I() >= in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIconstGT:
			if locals[in.a].I() > in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIconstLE:
			if locals[in.a].I() <= in.b {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadEQ:
			if locals[in.a].I() == locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadNE:
			if locals[in.a].I() != locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadLT:
			if locals[in.a].I() < locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadGE:
			if locals[in.a].I() >= locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadGT:
			if locals[in.a].I() > locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIfIloadLE:
			if locals[in.a].I() <= locals[in.b].I() {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIloadAdd:
			stack[sp] = Int(locals[in.a].I() + in.b)
			sp++
			pc += 2
		case opI2lLadd:
			stack[sp-3] = Long(stack[sp-3].J() + int64(stack[sp-1].I()))
			sp--
			pc++
		case opI2lLcmpEQ:
			sp -= 3
			if stack[sp].J() == int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opI2lLcmpNE:
			sp -= 3
			if stack[sp].J() != int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opI2lLcmpLT:
			sp -= 3
			if stack[sp].J() < int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opI2lLcmpGE:
			sp -= 3
			if stack[sp].J() >= int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opI2lLcmpGT:
			sp -= 3
			if stack[sp].J() > int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opI2lLcmpLE:
			sp -= 3
			if stack[sp].J() <= int64(stack[sp+2].I()) {
				if int(in.c) < pc && t.vm.halted.Load() {
					return Value{}, t.halt()
				}
				pc = int(in.c)
			} else {
				pc += 2
			}
		case opIincGoto:
			locals[in.a] = Int(locals[in.a].I() + in.b)
			pc = int(in.c)
			if t.vm.halted.Load() {
				return Value{}, t.halt()
			}
		case opStoreGoto:
			sp -= int(in.x)
			locals[in.a] = stack[sp]
			pc = int(in.c)
			if t.vm.halted.Load() {
				return Value{}, t.halt()
			}
		case opLoad2:
			stack[sp] = locals[in.a]
			stack[sp+1] = locals[in.b]
			sp += 1 + int(in.x)
			pc++
		case opLoad2Wide:
			stack[sp] = locals[in.a]
			stack[sp+2] = locals[in.b]
			sp += 2 + int(in.x)
			pc++
		default:
			exc = t.throwNew("java/lang/InternalError", "kc run: unsupported opcode "+itoa(int32(in.op)))
		}
		if exc != nil {
			h := t.findHandler(m, pc-1, exc)
			if h < 0 {
				return Value{}, exc
			}
			sp = 1
			stack[0] = Ref(exc)
			pc = h
			exc = nil
		}
	}
}

// arrayLoad loads element i of array a, as the array load instructions
// do when their fast paths don't apply: a is null, i is out of bounds, or
// a's elements aren't the instruction's kind.
func (t *Thread) arrayLoad(a *Object, i int32) (Value, *Object) {
	if a == nil {
		return Value{}, t.npe("Cannot load from array because it is null")
	}
	var v Value
	ok := true
	switch arr := a.native.(type) {
	case []int32:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Int(arr[i])
		}
	case []*Object:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Ref(arr[i])
		}
	case []int64:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Long(arr[i])
		}
	case []float64:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Double(arr[i])
		}
	case []float32:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Float(arr[i])
		}
	case []int8:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Int(int32(arr[i]))
		}
	case []uint16:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Int(int32(arr[i]))
		}
	case []int16:
		if ok = uint32(i) < uint32(len(arr)); ok {
			v = Int(int32(arr[i]))
		}
	}
	if !ok {
		return Value{}, t.aioobe(i, a.ArrayLength())
	}
	return v, nil
}

// arrayStore stores v as element i of array a, as the array store
// instructions do when their fast paths don't apply.
func (t *Thread) arrayStore(a *Object, i int32, v Value) *Object {
	if a == nil {
		return t.npe("Cannot store to array because it is null")
	}
	ok := true
	switch arr := a.native.(type) {
	case []int32:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = v.I()
		}
	case []*Object:
		if ok = uint32(i) < uint32(len(arr)); ok {
			if v.R != nil && a.class.Elem.Name != "java/lang/Object" && !v.R.class.SubclassOf(a.class.Elem) {
				return t.throwNew("java/lang/ArrayStoreException", v.R.class.JavaName())
			}
			arr[i] = v.R
		}
	case []int64:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = v.J()
		}
	case []float64:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = v.D()
		}
	case []float32:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = v.F()
		}
	case []int8:
		if ok = uint32(i) < uint32(len(arr)); ok {
			if a.class.elemKind == 'Z' {
				arr[i] = int8(v.I() & 1)
			} else {
				arr[i] = int8(v.I())
			}
		}
	case []uint16:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = uint16(v.I())
		}
	case []int16:
		if ok = uint32(i) < uint32(len(arr)); ok {
			arr[i] = int16(v.I())
		}
	}
	if !ok {
		return t.aioobe(i, a.ArrayLength())
	}
	return nil
}

func isWideReturn(op byte) int {
	if op == cf.LRETURN || op == cf.DRETURN {
		return 1
	}
	return 0
}

var newarrayKinds = [12]byte{4: 'Z', 5: 'C', 6: 'F', 7: 'D', 8: 'B', 9: 'S', 10: 'I', 11: 'J'}

func cmp3(lt, gt bool) int32 {
	switch {
	case lt:
		return -1
	case gt:
		return 1
	}
	return 0
}

func fcmp(a, b float64, g bool) int32 {
	switch {
	case a > b:
		return 1
	case a < b:
		return -1
	case a == b:
		return 0
	case g:
		return 1
	}
	return -1
}

// f2i converts as the JVM's d2i: NaN is 0, and values out of range are
// the nearest int.
func f2i(d float64) int32 {
	switch {
	case d != d:
		return 0
	case d >= math.MaxInt32:
		return math.MaxInt32
	case d <= math.MinInt32:
		return math.MinInt32
	}
	return int32(d)
}

func f2l(d float64) int64 {
	switch {
	case d != d:
		return 0
	case d >= math.MaxInt64:
		return math.MaxInt64
	case d <= math.MinInt64:
		return math.MinInt64
	}
	return int64(d)
}

func itoa[T ~int | ~int32 | ~int64](i T) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	u := int64(i)
	if neg {
		u = -u
	}
	var b [12]byte
	n := len(b)
	for u > 0 {
		n--
		b[n] = byte('0' + u%10)
		u /= 10
	}
	if neg {
		n--
		b[n] = '-'
	}
	return string(b[n:])
}
