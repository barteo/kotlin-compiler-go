package inline

import (
	"fmt"
	"slices"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// LiveAfter reports whether the value of local slot may be read after
// instruction i of the body completes: on some path from its successors,
// a load of the local comes before a store to it. A copy's suspension
// points don't save the locals of the body that are dead there, as
// kotlinc's state machines spill only live temporaries.
func (b *Body) LiveAfter(i, slot int) bool {
	if b.liveOut == nil {
		b.liveness()
	}
	return slot < len(b.liveOut[i])*64 && b.liveOut[i][slot/64]&(1<<(slot%64)) != 0
}

// NullAfter reports whether local slot holds null after instruction i
// on every path, as stored by aconst_null: kotlinc's state machine
// doesn't save such a local, but restores null (StrictBasicValue's
// NULL_VALUE), as use's cause before its block runs.
func (b *Body) NullAfter(i, slot int) bool {
	if b.nullOut == nil {
		b.nulls()
	}
	return slot < len(b.nullOut[i])*64 && b.nullOut[i][slot/64]&(1<<(slot%64)) != 0
}

// NullAfterMasked is NullAfter for a copy of a name$default body whose
// int locals masks hold constants, the masks of the call's omitted
// arguments: the tests of their bits, iload; const; iand; ifeq or ifne,
// branch one way only, so the default values that the omitted arguments
// take are stored on every path, as kotlinc's inliner folds them.
func (b *Body) NullAfterMasked(i, slot int, masks map[int]int32) bool {
	if len(masks) == 0 {
		return b.NullAfter(i, slot)
	}
	key := fmt.Sprint(masks)
	b.maskedMu.Lock()
	out, ok := b.nullMasked[key]
	if !ok {
		if b.nullMasked == nil {
			b.nullMasked = map[string][][]uint64{}
		}
		out = b.nullsWith(masks)
		b.nullMasked[key] = out
	}
	b.maskedMu.Unlock()
	return slot < len(out[i])*64 && out[i][slot/64]&(1<<(slot%64)) != 0
}

// maskTest returns, for instruction i, a branch on a bit of a mask that
// masks gives, whether it jumps. The mask must still hold the argument
// there: the body stores the parameter only after, as name$default
// bodies reuse its slot for their own locals, and nothing after jumps
// back to the test, of the successors succ and handlers.
func (b *Body) maskTest(i int, masks map[int]int32, succ, handlers [][]int) (jumps, ok bool) {
	if i < 3 || (b.Insns[i].Op != cf.IFEQ && b.Insns[i].Op != cf.IFNE) || b.Insns[i-1].Op != cf.IAND {
		return false, false
	}
	load, k := b.Insns[i-3], b.Insns[i-2]
	mask, known := masks[load.Local]
	if load.Op != cf.ILOAD || !known {
		return false, false
	}
	for _, in := range b.Insns[:i] {
		if (cf.ISTORE <= in.Op && in.Op <= cf.ASTORE || in.Op == cf.IINC) && in.Local == load.Local {
			return false, false
		}
	}
	for j := i; j < len(b.Insns); j++ {
		for _, t := range slices.Concat(succ[j], handlers[j]) {
			if t <= i {
				return false, false
			}
		}
	}
	switch {
	case cf.ICONST_M1 <= k.Op && k.Op <= cf.ICONST_5, k.Op == cf.BIPUSH, k.Op == cf.SIPUSH, k.Op == cf.LDC && k.Const == cf.ConstInt:
	default:
		return false, false
	}
	for j := i - 2; j <= i; j++ {
		if b.targeted(j) {
			return false, false
		}
	}
	zero := mask&int32(k.Int) == 0
	return zero == (b.Insns[i].Op == cf.IFEQ), true
}

// HasBackEdge reports whether the body branches backward: a loop, in
// which a suspension point of its copy may be reached again.
func (b *Body) HasBackEdge() bool {
	for _, in := range b.Insns {
		if (isBranch(in.Op) || isSwitch(in.Op)) && in.Target <= in.Off {
			return true
		}
		for _, t := range in.Targets {
			if t <= in.Off {
				return true
			}
		}
	}
	return false
}

func isSwitch(op byte) bool { return op == cf.TABLESWITCH || op == cf.LOOKUPSWITCH }

// edges returns the successors of each instruction, and separately the
// handlers that its exceptions go to.
func (b *Body) edges() (succ, handlers [][]int) {
	n := len(b.Insns)
	succ, handlers = make([][]int, n), make([][]int, n)
	for i, in := range b.Insns {
		switch in.Op {
		case cf.GOTO, cf.ATHROW, cf.IRETURN, cf.LRETURN, cf.FRETURN, cf.DRETURN, cf.ARETURN, cf.RETURN:
		case cf.TABLESWITCH, cf.LOOKUPSWITCH:
		default:
			if i+1 < n {
				succ[i] = append(succ[i], i+1)
			}
		}
		if isBranch(in.Op) || isSwitch(in.Op) {
			if t, ok := b.Index[in.Target]; ok {
				succ[i] = append(succ[i], t)
			}
		}
		for _, off := range in.Targets {
			if t, ok := b.Index[off]; ok {
				succ[i] = append(succ[i], t)
			}
		}
		for _, h := range b.Handlers {
			if h.Start <= in.Off && in.Off < h.End {
				if t, ok := b.Index[h.Handler]; ok {
					handlers[i] = append(handlers[i], t)
				}
			}
		}
	}
	return succ, handlers
}

// words returns the number of words a set of the body's locals takes.
func (b *Body) words() int { return max(1, (b.MaxLocals+63)/64) }

func setBit(s []uint64, slot int, on bool) {
	if slot/64 >= len(s) {
		return
	}
	if on {
		s[slot/64] |= 1 << (slot % 64)
	} else {
		s[slot/64] &^= 1 << (slot % 64)
	}
}

// liveness computes the locals live after each instruction.
func (b *Body) liveness() {
	n := len(b.Insns)
	words := b.words()
	succ, handlers := b.edges()
	for i := range succ {
		succ[i] = append(succ[i], handlers[i]...)
	}
	in := make([][]uint64, n)
	out := make([][]uint64, n)
	for i := range in {
		in[i], out[i] = make([]uint64, words), make([]uint64, words)
	}
	next := make([]uint64, words)
	for changed := true; changed; {
		changed = false
		for i := n - 1; i >= 0; i-- {
			clear(out[i])
			for _, s := range succ[i] {
				for k, w := range in[s] {
					out[i][k] |= w
				}
			}
			copy(next, out[i])
			ins := &b.Insns[i]
			switch op := ins.Op; {
			case cf.ISTORE <= op && op <= cf.ASTORE:
				setBit(next, ins.Local, false)
			case cf.ILOAD <= op && op <= cf.ALOAD, op == cf.IINC:
				setBit(next, ins.Local, true)
			}
			if !slices.Equal(next, in[i]) {
				copy(in[i], next)
				changed = true
			}
		}
	}
	b.liveOut = out
}

// nulls computes the locals that hold null after each instruction on
// every path: stored by an astore right after an aconst_null.
func (b *Body) nulls() { b.nullOut = b.nullsWith(nil) }

// nullsWith is nulls, where the masks' tests branch one way only (see
// NullAfterMasked).
func (b *Body) nullsWith(masks map[int]int32) [][]uint64 {
	n := len(b.Insns)
	words := b.words()
	succ, handlers := b.edges()
	for i := range succ {
		if jumps, ok := b.maskTest(i, masks, succ, handlers); ok {
			if t, found := b.Index[b.Insns[i].Target]; found && jumps {
				succ[i] = []int{t}
			} else if !jumps && i+1 < n {
				succ[i] = []int{i + 1}
			}
		}
	}
	// in and out start full, but for the entry's, which holds none, and
	// shrink to the intersection of the paths that reach them.
	in, out := make([][]uint64, n), make([][]uint64, n)
	reached := make([]bool, n)
	for i := range in {
		in[i], out[i] = make([]uint64, words), make([]uint64, words)
		for k := range in[i] {
			in[i][k], out[i][k] = ^uint64(0), ^uint64(0)
		}
	}
	if n == 0 {
		return out
	}
	clear(in[0])
	reached[0] = true
	meet := func(to int, s []uint64) bool {
		changed := !reached[to]
		reached[to] = true
		for k, w := range s {
			if v := in[to][k] & w; v != in[to][k] {
				in[to][k], changed = v, true
			}
		}
		return changed
	}
	next := make([]uint64, words)
	for changed := true; changed; {
		changed = false
		for i := range n {
			if !reached[i] {
				continue
			}
			copy(next, in[i])
			ins := &b.Insns[i]
			if cf.ISTORE <= ins.Op && ins.Op <= cf.ASTORE {
				null := ins.Op == cf.ASTORE && i > 0 && b.Insns[i-1].Op == cf.ACONST_NULL && !b.Fakes[i-1] && !b.targeted(i)
				setBit(next, ins.Local, null)
			}
			if !slices.Equal(next, out[i]) {
				copy(out[i], next)
				changed = true
			}
			for _, s := range succ[i] {
				changed = meet(s, out[i]) || changed
			}
			// An exception leaves the locals as before or after it.
			for k := range next {
				next[k] = in[i][k] & out[i][k]
			}
			for _, h := range handlers[i] {
				changed = meet(h, next) || changed
			}
		}
	}
	for i := range n {
		if !reached[i] {
			clear(out[i])
		}
	}
	return out
}

// targeted reports whether a branch, a switch or a handler goes to
// instruction i, which another path than the one before it then reaches.
func (b *Body) targeted(i int) bool {
	return b.Frames[b.Insns[i].Off] != nil
}
