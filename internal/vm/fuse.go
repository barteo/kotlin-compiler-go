package vm

import cf "github.com/barteo/kotlin-compiler-go/internal/classfile"

// Superinstructions: opcodes the JVM leaves unassigned, for common
// sequences of instructions run as one. A superinstruction replaces the
// first instruction of its sequence and jumps past the others, which stay
// in place: a branch into the middle of a sequence, the exception table
// and the line table see the original code. None of the fused sequences
// can throw.
const (
	// iload a; iconst, bipush, sipush or ldc b; if_icmp<cond> c
	opIfIconstEQ = 0xcb + iota
	opIfIconstNE
	opIfIconstLT
	opIfIconstGE
	opIfIconstGT
	opIfIconstLE
	// iload a; iload b; if_icmp<cond> c
	opIfIloadEQ
	opIfIloadNE
	opIfIloadLT
	opIfIloadGE
	opIfIloadGT
	opIfIloadLE
	// iload a; iconst, bipush, sipush or ldc; iadd or isub: pushes a+b
	opIloadAdd
	// i2l; ladd
	opI2lLadd
	// load a; load b, of any kinds: x is b's width
	opLoad2
	opLoad2Wide // a is wide
	// i2l; lcmp; if<cond> c
	opI2lLcmpEQ
	opI2lLcmpNE
	opI2lLcmpLT
	opI2lLcmpGE
	opI2lLcmpGT
	opI2lLcmpLE
	// iinc a b; goto c
	opIincGoto
	// store a; goto c: x is the store's width
	opStoreGoto
)

// intConst returns the int that in pushes, if it's a constant.
func intConst(in *instr) (int32, bool) {
	switch op := in.op; {
	case op >= cf.ICONST_M1 && op <= cf.ICONST_5, op == cf.BIPUSH, op == cf.SIPUSH:
		return in.a, true
	case op == cf.LDC && in.sym.kind == cf.ConstInt:
		return in.sym.value.I(), true
	}
	return 0, false
}

// isLoad reports whether op loads a local, and its width.
func isLoad(op byte) (ok, wide bool) {
	switch op {
	case cf.ILOAD, cf.FLOAD, cf.ALOAD:
		return true, false
	case cf.LLOAD, cf.DLOAD:
		return true, true
	}
	return false, false
}

// fuse replaces the first instruction of each sequence with a
// superinstruction for it, when there is one.
func (m *Method) fuse() {
	orig := append([]instr(nil), m.code...)
	for i := range orig {
		in, out := &orig[i], &m.code[i]
		var next, next2 *instr
		if i+1 < len(orig) {
			next = &orig[i+1]
		}
		if i+2 < len(orig) {
			next2 = &orig[i+2]
		}
		if next == nil {
			continue
		}
		switch {
		case in.op == cf.ILOAD && next2 != nil && next2.op >= cf.IF_ICMPEQ && next2.op <= cf.IF_ICMPLE:
			if k, ok := intConst(next); ok {
				out.op, out.b, out.c = opIfIconstEQ+(next2.op-cf.IF_ICMPEQ), k, next2.a
			} else if next.op == cf.ILOAD {
				out.op, out.b, out.c = opIfIloadEQ+(next2.op-cf.IF_ICMPEQ), next.a, next2.a
			}
		case in.op == cf.ILOAD && next2 != nil && (next2.op == cf.IADD || next2.op == cf.ISUB):
			if k, ok := intConst(next); ok {
				if next2.op == cf.ISUB {
					k = -k
				}
				out.op, out.b = opIloadAdd, k
			}
		case in.op == cf.I2L && next2 != nil && next.op == cf.LCMP && next2.op >= cf.IFEQ && next2.op <= cf.IFLE:
			out.op, out.c = opI2lLcmpEQ+(next2.op-cf.IFEQ), next2.a
		case in.op == cf.IINC && next.op == cf.GOTO:
			out.op, out.c = opIincGoto, next.a
		case in.op >= cf.ISTORE && in.op <= cf.ASTORE && next.op == cf.GOTO:
			out.op, out.c, out.x = opStoreGoto, next.a, 1+byte(btoi(in.op == cf.LSTORE || in.op == cf.DSTORE))
		case in.op == cf.I2L && next.op == cf.LADD:
			out.op = opI2lLadd
		}
		if out.op != in.op {
			continue
		}
		if ok, w := isLoad(in.op); ok {
			if ok2, w2 := isLoad(next.op); ok2 {
				out.op, out.b, out.x = opLoad2, next.a, 1+byte(btoi(w2))
				if w {
					out.op = opLoad2Wide
				}
			}
		}
	}
}
