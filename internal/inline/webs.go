package inline

import (
	"slices"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// A Web is a set of the body's references that only carry a boxed
// primitive from where it enters to where it is used, which a copy can
// keep as the primitive, as kotlinc's inliner's RedundantBoxing pass
// does: fold's accumulator, maxOf's maximum, and the value let and run
// return.
//
// It enters as the argument of a parameter (fold's initial, let's
// receiver), which a caller that boxes a primitive for it can pass as it
// is, or as the result of an invoke of an inlinable parameter, which an
// inlined lambda that returns the primitive leaves as it is. It goes
// through the body's locals, checkcasts to the box's supertypes, and
// ends as an argument of such an invoke, the receiver or argument of a
// Comparable.compareTo of two of its values, the value of an unboxing
// call, or the body's result. Any other use, a value of it on the stack
// where paths meet, or a local it is stored in that holds other values
// too, leaves it out; where paths meet with a value on the stack, each
// path's must be one of its. The copy decides which primitive it is, if any
// (see codegen's inliner.webs).
type Web struct {
	Slots    []int         // the locals that hold it
	Params   []int         // the parameters whose arguments enter it, by index
	Sources  []int         // the invokes whose results enter it
	Args     map[int][]int // the invokes it is passed to, and the arguments it is
	Compares []int         // Comparable.compareTo calls on two of its values
	Unboxes  map[int]string
	Casts    []int // checkcasts of it, which a copy leaves out
	Returns  bool  // it is the body's result
	// Stack are the frames where paths meet with a value of it on the
	// stack, by offset, and the value's index in the frame's stack.
	Stack map[int][]int
}

// webVal is a value on the stack in findWebs: its size in slots and its
// node, or -1.
type webVal struct {
	size int8
	node int32
}

// transparentCasts are the classes a checkcast of a boxed primitive may
// name that a copy that keeps the primitive leaves out: the box classes'
// supertypes, and the box classes themselves.
var transparentCasts = map[string]bool{
	"java/lang/Object": true, "java/lang/Number": true, "java/lang/Comparable": true, "java/io/Serializable": true,
	"java/lang/Boolean": true, "java/lang/Byte": true, "java/lang/Character": true, "java/lang/Short": true,
	"java/lang/Integer": true, "java/lang/Long": true, "java/lang/Float": true, "java/lang/Double": true,
}

// findWebs finds the body's webs (see Web). It runs after flow, whose
// Invokes of the inlinable parameters are where lambdas' results enter.
// A suspend function's body has none: its suspension points spill and
// box its values.
func (b *Body) findWebs() {
	b.Webs = nil
	if len(b.Suspends) > 0 {
		return
	}
	invokes := map[int]bool{}
	for _, p := range b.Params {
		if p.Inlinable {
			for _, i := range p.Invokes {
				invokes[i] = true
			}
		}
	}
	lambdaSlots := map[int]bool{}
	for _, p := range b.Params {
		if p.Arity >= 0 && p.Slot >= 0 {
			lambdaSlots[p.Slot] = true
		}
	}
	// Nodes, joined into webs by a union-find: a node per local and per
	// invoke whose result may enter a web.
	var parent []int32
	var tainted []bool
	newNode := func() int32 {
		parent = append(parent, int32(len(parent)))
		tainted = append(tainted, false)
		return int32(len(parent) - 1)
	}
	var find func(n int32) int32
	find = func(n int32) int32 {
		for parent[n] != n {
			parent[n] = parent[parent[n]]
			n = parent[n]
		}
		return n
	}
	union := func(a, c int32) {
		a, c = find(a), find(c)
		if a != c {
			parent[a] = c
			tainted[c] = tainted[c] || tainted[a]
		}
	}
	taint := func(v webVal) {
		if v.node >= 0 {
			tainted[find(v.node)] = true
		}
	}
	slotNodes := map[int]int32{}
	slotNode := func(slot int) int32 {
		n, ok := slotNodes[slot]
		if !ok {
			n = newNode()
			slotNodes[slot] = n
		}
		return n
	}
	params := map[int32][]int{} // the parameters whose slots' nodes these are
	for i, p := range b.Params {
		if p.Arity < 0 && p.Slot >= 0 && p.Field == "" && (p.Desc[0] == 'L') {
			n := slotNode(p.Slot)
			params[n] = append(params[n], i)
		}
	}
	srcNodes := map[int]int32{}
	type use struct {
		at   int
		arg  int
		node int32
	}
	var args, compares, casts, returns []use
	unboxes := map[int]use{}
	unboxPrim := map[int]string{}
	returnsOther := false

	joins := b.joins()
	states := map[int][]webVal{}
	// A node per reference on the stack where paths meet, by offset: each
	// path's value joins it, and one not in a web taints it.
	type stackPos struct{ off, k int }
	stackNodes := map[stackPos]int32{}
	var work []int
	reach := func(off int, st []webVal) {
		i, ok := b.Index[off]
		if !ok {
			return
		}
		at, seen := states[off]
		if !seen {
			at = slices.Clone(st)
		}
		for k, v := range st {
			if v.size != 1 || k >= len(at) {
				continue
			}
			pos := stackPos{off, k}
			n, ok := stackNodes[pos]
			if !ok {
				n = newNode()
				stackNodes[pos] = n
			}
			if v.node >= 0 {
				union(v.node, n)
			} else {
				tainted[find(n)] = true
			}
			at[k].node = n
		}
		if !seen {
			states[off] = at
			work = append(work, i)
		}
	}
	reach(0, nil)
	for len(work) > 0 {
		i := work[len(work)-1]
		work = work[:len(work)-1]
		in := &b.Insns[i]
		st := slices.Clone(states[in.Off])
		for _, h := range b.Handlers {
			if h.Start <= in.Off && in.Off < h.End {
				reach(h.Handler, []webVal{{size: 1, node: -1}})
			}
		}
		popSlots := func(n int, keep bool) {
			for n > 0 && len(st) > 0 {
				v := st[len(st)-1]
				st = st[:len(st)-1]
				if !keep {
					taint(v)
				}
				n -= int(v.size)
			}
		}
		pop := func() webVal {
			if len(st) == 0 {
				return webVal{size: 1, node: -1}
			}
			v := st[len(st)-1]
			st = st[:len(st)-1]
			return v
		}
		push := func(size int, node int32) {
			if size > 0 {
				st = append(st, webVal{size: int8(size), node: node})
			}
		}
		next := true
		var targets []int
		op := in.Op
		switch {
		case b.Drop[i]:
			// Not copied: a marker, or a parameter's null check, whose
			// values the copy doesn't use.
			pops, pushes := in.Effect()
			popSlots(pops, true)
			push(pushes, -1)
		case op == cf.ALOAD && !lambdaSlots[in.Local]:
			push(1, slotNode(in.Local))
		case op == cf.ASTORE:
			v := pop()
			if lambdaSlots[in.Local] {
				taint(v)
				break
			}
			n := slotNode(in.Local)
			if v.node >= 0 {
				union(v.node, n)
			} else {
				tainted[find(n)] = true // the local holds another value too
			}
		case op == cf.CHECKCAST && len(st) > 0 && st[len(st)-1].node >= 0:
			if transparentCasts[in.Class] {
				casts = append(casts, use{at: i, node: st[len(st)-1].node})
			} else {
				v := pop()
				taint(v)
				push(1, -1)
			}
		case op == cf.INVOKEINTERFACE && invokes[i]:
			n, _ := isInvoke(in)
			for k := n - 1; k >= 0; k-- {
				if v := pop(); v.node >= 0 {
					args = append(args, use{at: i, arg: k, node: v.node})
				}
			}
			pop() // the parameter's function, never in a web
			src, ok := srcNodes[i]
			if !ok {
				src = newNode()
				srcNodes[i] = src
			}
			push(1, src)
		case op == cf.INVOKEINTERFACE && in.Owner == "java/lang/Comparable" && in.Name == "compareTo" && in.Desc == "(Ljava/lang/Object;)I":
			a, r := pop(), pop()
			if a.node >= 0 && r.node >= 0 {
				union(a.node, r.node)
				compares = append(compares, use{at: i, node: a.node})
			} else {
				taint(a)
				taint(r)
			}
			push(1, -1)
		case op == cf.INVOKEVIRTUAL && unboxPrims[in.Name] != "" && in.Desc == "()"+unboxPrims[in.Name] &&
			(in.Owner == "java/lang/Number" || in.Owner == boxClasses[unboxPrims[in.Name]]):
			v := pop()
			prim := unboxPrims[in.Name]
			if v.node >= 0 {
				unboxes[i] = use{at: i, node: v.node}
				unboxPrim[i] = prim
			}
			push(cf.KindOf(prim).Size, -1)
		case op == cf.ARETURN:
			v := pop()
			if v.node >= 0 {
				returns = append(returns, use{at: i, node: v.node})
			} else {
				returnsOther = true
			}
			next = false
		default:
			switch op {
			case cf.DUP, cf.DUP_X1, cf.DUP_X2, cf.DUP2, cf.DUP2_X1, cf.DUP2_X2, cf.SWAP:
				for k := range st {
					taint(st[k])
					st[k].node = -1
				}
				var ok bool
				if st, ok = cf.Permute(op, st, func(v webVal) int { return int(v.size) }); !ok {
					return // the flow analysis accepted the body
				}
			default:
				pops, pushes := in.Effect()
				popSlots(pops, false)
				push(pushes, -1)
			}
			switch {
			case cf.IFEQ <= op && op <= cf.IF_ACMPNE, op == cf.IFNULL, op == cf.IFNONNULL:
				targets = append(targets, in.Target)
			case op == cf.GOTO:
				targets, next = append(targets, in.Target), false
			case op == cf.TABLESWITCH, op == cf.LOOKUPSWITCH:
				targets, next = append(append(targets, in.Target), in.Targets...), false
			case cf.IRETURN <= op && op <= cf.RETURN, op == cf.ATHROW:
				next = false
			}
		}
		for _, t := range targets {
			reach(t, st)
		}
		if next && i+1 < len(b.Insns) {
			off := b.Insns[i+1].Off
			if joins[off] {
				reach(off, st)
			} else if _, seen := states[off]; !seen {
				states[off] = st
				work = append(work, i+1)
			}
		}
	}
	// The values returned meet where the copy ends: one web, and none if
	// the body returns other values too.
	for k, r := range returns {
		if returnsOther {
			tainted[find(r.node)] = true
		}
		if k > 0 {
			union(returns[0].node, r.node)
		}
	}
	webs := map[int32]*Web{}
	web := func(n int32) *Web {
		root := find(n)
		if tainted[root] {
			return nil
		}
		w := webs[root]
		if w == nil {
			w = &Web{}
			webs[root] = w
		}
		return w
	}
	for slot, n := range slotNodes {
		if w := web(n); w != nil {
			w.Slots = append(w.Slots, slot)
			w.Params = append(w.Params, params[n]...)
		}
	}
	for i, n := range srcNodes {
		if w := web(n); w != nil {
			w.Sources = append(w.Sources, i)
		}
	}
	for _, u := range args {
		if w := web(u.node); w != nil {
			if w.Args == nil {
				w.Args = map[int][]int{}
			}
			w.Args[u.at] = append(w.Args[u.at], u.arg)
		}
	}
	for _, u := range compares {
		if w := web(u.node); w != nil {
			w.Compares = append(w.Compares, u.at)
		}
	}
	for i, u := range unboxes {
		if w := web(u.node); w != nil {
			if w.Unboxes == nil {
				w.Unboxes = map[int]string{}
			}
			w.Unboxes[i] = unboxPrim[i]
		}
	}
	for _, u := range casts {
		if w := web(u.node); w != nil {
			w.Casts = append(w.Casts, u.at)
		}
	}
	for _, r := range returns {
		if w := web(r.node); w != nil {
			w.Returns = true
		}
	}
	for pos, n := range stackNodes {
		if w := web(n); w != nil {
			if w.Stack == nil {
				w.Stack = map[int][]int{}
			}
			w.Stack[pos.off] = append(w.Stack[pos.off], pos.k)
		}
	}
	for _, w := range webs {
		// Only a web that a value enters, and that is used other than by
		// being stored, saves a box.
		if len(w.Params)+len(w.Sources) == 0 || len(w.Args)+len(w.Compares)+len(w.Unboxes) == 0 && !w.Returns {
			continue
		}
		slices.Sort(w.Slots)
		slices.Sort(w.Params)
		slices.Sort(w.Sources)
		slices.Sort(w.Compares)
		slices.Sort(w.Casts)
		b.Webs = append(b.Webs, w)
	}
	// In a stable order: by their first local, parameter or source.
	slices.SortFunc(b.Webs, func(x, y *Web) int { return webKey(x) - webKey(y) })
}

func webKey(w *Web) int {
	switch {
	case len(w.Slots) > 0:
		return w.Slots[0]
	case len(w.Sources) > 0:
		return 1<<16 + w.Sources[0]
	}
	return 1 << 30
}
