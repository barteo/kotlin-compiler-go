package inline

import (
	"slices"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// RefLocals splits the reference locals of a body into webs, each the
// values that one local holds between where they are stored and where
// they are loaded: a store or a parameter, and the frames it reaches,
// joined where two meet at a frame. A copy gives each web a local of its
// own, declared with the type that the body's code gives all of its
// values, where they agree, so that loads need no cast: kotlinc's inliner
// copies the body's slots as they are, and the verifier knows their types
// from the body's frames.
//
// The types are the verifier's, found as the JVM's type checker does: one
// pass in order, each frame giving the types where it is.
type RefLocals struct {
	// Store and Load are the webs of the body's astore and aload
	// instructions, by index; Frame those of the reference locals of its
	// frames, by offset and slot; Param those of its reference
	// parameters, by slot.
	Store, Load map[int]int
	Frame       map[[2]int]int
	Param       map[int]int
	// Types are the types of the webs' values, if all agree (but for
	// null); the zero VType where they don't, or the body's code gives
	// them none it knows.
	Types []cf.VType
	// LoadTypes are the types the body's code gives the values of its
	// aload instructions, by index.
	LoadTypes map[int]cf.VType
	// Vars are the webs of the body's local variables (Vars), by their
	// start and slot, where the variable is a reference.
	Vars map[[2]int]int
	// before are the webs that the locals hold before each instruction,
	// by index and slot (-1: none).
	before [][]int32
}

// WebAfter returns the web of the reference that slot holds after
// instruction i, if it holds one.
func (r *RefLocals) WebAfter(i, slot int) (int, bool) {
	if w, ok := r.Store[i]; ok && i < len(r.before) {
		return w, true
	}
	if i >= len(r.before) || slot >= len(r.before[i]) || r.before[i][slot] < 0 {
		return 0, false
	}
	return int(r.before[i][slot]), true
}

// RefLocals returns the webs of the body's reference locals, or nil if
// the body's code isn't as the type checker reads it.
func (b *Body) RefLocals() *RefLocals {
	b.refOnce.Do(func() { b.refLocals = b.findRefLocals() })
	return b.refLocals
}

// A refState is the types of the locals and the stack before an
// instruction, with the def that each local's value comes from (-1:
// none).
type refState struct {
	locals []cf.VType
	defs   []int
	stack  []cf.VType
}

func (b *Body) findRefLocals() *RefLocals {
	n := b.MaxLocals
	var parent []int
	var defTypes []cf.VType
	newDef := func(t cf.VType) int {
		parent = append(parent, len(parent))
		defTypes = append(defTypes, t)
		return len(parent) - 1
	}
	var find func(d int) int
	find = func(d int) int {
		for parent[d] != d {
			parent[d] = parent[parent[d]]
			d = parent[d]
		}
		return d
	}
	union := func(a, b int) {
		if a < 0 || b < 0 {
			return
		}
		if a, b = find(a), find(b); a != b {
			parent[b] = a
		}
	}
	isRef := func(t cf.VType) bool { return t.Tag() == cf.VObject || t.Tag() == cf.VNull }

	r := &RefLocals{Store: map[int]int{}, Load: map[int]int{}, Frame: map[[2]int]int{}, Param: map[int]int{},
		LoadTypes: map[int]cf.VType{}, Vars: map[[2]int]int{}}

	// The state where the code starts: this and the parameters.
	st := refState{locals: make([]cf.VType, n), defs: make([]int, n)}
	for k := range st.defs {
		st.defs[k] = -1
	}
	slot := 0
	if b.Access&cf.AccStatic == 0 {
		if b.Name == "<init>" {
			return nil
		}
		st.locals[0] = cf.ObjectType(b.Class)
		st.defs[0] = newDef(st.locals[0])
		r.Param[0] = st.defs[0]
		slot = 1
	}
	for _, d := range cf.DescParams(b.Desc) {
		if slot >= n {
			return nil
		}
		t := cf.TypeOf(d)
		st.locals[slot] = t
		if isRef(t) {
			st.defs[slot] = newDef(t)
			r.Param[slot] = st.defs[slot]
		}
		slot += cf.KindOf(d).Size
	}

	// The defs of the frames' reference locals.
	frameDefs := map[int][]int{}
	for off, f := range b.Frames {
		defs := make([]int, n)
		for s := range defs {
			defs[s] = -1
			if s < len(f.Locals) && isRef(f.Locals[s]) {
				defs[s] = newDef(f.Locals[s])
			}
		}
		frameDefs[off] = defs
	}
	// enter joins the locals of a state that reaches the frame at off.
	enter := func(off int, defs []int) {
		fd := frameDefs[off]
		if fd == nil {
			return
		}
		for s, d := range fd {
			if d >= 0 && s < len(defs) {
				union(d, defs[s])
			}
		}
	}
	handlersAt := func(off int) []int {
		var out []int
		for _, h := range b.Handlers {
			if h.Start <= off && off < h.End {
				out = append(out, h.Handler)
			}
		}
		return out
	}
	vars := map[int][]int{} // the body's reference variables, by start
	for k, v := range b.Vars {
		if v.Desc != "" && (v.Desc[0] == 'L' || v.Desc[0] == '[') {
			vars[v.Start] = append(vars[v.Start], k)
		}
	}

	reached := true // the code before falls through to this instruction
	for i := range b.Insns {
		in := &b.Insns[i]
		if f := b.Frames[in.Off]; f != nil {
			if reached {
				enter(in.Off, st.defs)
			}
			st.locals = make([]cf.VType, n)
			copy(st.locals, f.Locals)
			st.defs = slices.Clone(frameDefs[in.Off])
			st.stack = slices.Clone(f.Stack)
		} else if !reached {
			return nil // code after a jump that no frame starts
		}
		for _, k := range vars[in.Off] {
			v := b.Vars[k]
			if v.Slot < n && st.defs[v.Slot] >= 0 {
				r.Vars[[2]int{v.Start, v.Slot}] = st.defs[v.Slot]
			}
		}
		before := make([]int32, n)
		for s, d := range st.defs {
			before[s] = int32(d)
		}
		r.before = append(r.before, before)
		handlers := handlersAt(in.Off)
		for _, h := range handlers {
			enter(h, st.defs)
		}
		pop := func(slots int) bool {
			for slots > 0 {
				if len(st.stack) == 0 {
					return false
				}
				slots -= st.stack[len(st.stack)-1].Size()
				st.stack = st.stack[:len(st.stack)-1]
			}
			return slots == 0
		}
		push := func(t cf.VType) { st.stack = append(st.stack, t) }
		reached = true
		switch op := in.Op; {
		case op == cf.ALOAD:
			if in.Local >= n {
				return nil
			}
			t := st.locals[in.Local]
			r.LoadTypes[i] = t
			if d := st.defs[in.Local]; d >= 0 {
				r.Load[i] = d
			}
			push(t)
		case op == cf.ASTORE:
			if in.Local >= n || len(st.stack) == 0 {
				return nil
			}
			t := st.stack[len(st.stack)-1]
			st.stack = st.stack[:len(st.stack)-1]
			st.locals[in.Local] = t
			st.defs[in.Local] = -1
			if isRef(t) {
				st.defs[in.Local] = newDef(t)
				r.Store[i] = st.defs[in.Local]
			}
			for _, h := range handlers {
				enter(h, st.defs)
			}
		case cf.ISTORE <= op && op <= cf.DSTORE:
			pops, _ := in.Effect()
			if in.Local+pops > n || !pop(pops) {
				return nil
			}
			for s := in.Local; s < in.Local+pops; s++ {
				st.locals[s], st.defs[s] = cf.VType{}, -1
			}
			st.locals[in.Local] = [...]cf.VType{cf.TypeOf("I"), cf.TypeOf("J"), cf.TypeOf("F"), cf.TypeOf("D")}[op-cf.ISTORE]
			for _, h := range handlers {
				enter(h, st.defs)
			}
		case op == cf.DUP || op == cf.DUP_X1 || op == cf.DUP_X2 || op == cf.DUP2 || op == cf.DUP2_X1 || op == cf.DUP2_X2 || op == cf.SWAP:
			s, ok := cf.Permute(op, slices.Clone(st.stack), func(t cf.VType) int { return t.Size() })
			if !ok {
				return nil
			}
			st.stack = s
		default:
			pops, pushes := in.Effect()
			var arr cf.VType
			if op == cf.AALOAD && len(st.stack) >= 2 {
				arr = st.stack[len(st.stack)-2]
			}
			if op == cf.INVOKESPECIAL && in.Name == "<init>" {
				// The object it constructs is initialized, wherever it is.
				if k := argsBase(st.stack, argSlots(in.Desc)); k >= 1 {
					// Frames give an uninitialized object only the offset of
					// its new instruction, which names its class.
					recv := st.stack[k-1]
					if n, ok := b.Index[recv.Off()]; ok && recv.Tag() == cf.VUninit && b.Insns[n].Op == cf.NEW {
						init := cf.ObjectType(b.Insns[n].Class)
						same := func(t cf.VType) bool { return t.Tag() == cf.VUninit && t.Off() == recv.Off() }
						for j := range st.stack {
							if same(st.stack[j]) {
								st.stack[j] = init
							}
						}
						for j := range st.locals {
							if same(st.locals[j]) {
								st.locals[j] = init
							}
						}
					}
				}
			}
			if !pop(pops) {
				return nil
			}
			switch r, ok := b.Reified[i]; {
			case pushes == 0:
			case ok && r.Kind == TypeOf && op == cf.ACONST_NULL:
				// A placeholder the copy replaces with typeOf<T>()'s KType.
				push(cf.ObjectType("kotlin/reflect/KType"))
			case ok && op == cf.ACONST_NULL:
				push(cf.ObjectType("java/lang/Object"))
			default:
				push(pushedType(in, pushes, arr))
			}
		}
		switch op := in.Op; {
		case cf.IFEQ <= op && op <= cf.IF_ACMPNE, op == cf.IFNULL, op == cf.IFNONNULL:
			enter(in.Target, st.defs)
		case op == cf.GOTO:
			enter(in.Target, st.defs)
			reached = false
		case op == cf.TABLESWITCH || op == cf.LOOKUPSWITCH:
			enter(in.Target, st.defs)
			for _, t := range in.Targets {
				enter(t, st.defs)
			}
			reached = false
		case cf.IRETURN <= op && op <= cf.RETURN, op == cf.ATHROW:
			reached = false
		}
	}

	// Each web's type: the one all its values have, null aside.
	types := make([]cf.VType, len(parent))
	conflict := make([]bool, len(parent))
	for d, t := range defTypes {
		w := find(d)
		switch {
		case conflict[w] || t.Tag() == cf.VNull:
		case types[w].Tag() == cf.VTop:
			types[w] = t
		case types[w] != t:
			conflict[w], types[w] = true, cf.VType{}
		}
	}
	// Webs are numbered from 0, in the order of their first defs.
	ids := map[int]int{}
	id := func(d int) int {
		w := find(d)
		k, ok := ids[w]
		if !ok {
			k = len(ids)
			ids[w] = k
			r.Types = append(r.Types, types[w])
		}
		return k
	}
	for d := range parent {
		id(d)
	}
	for _, m := range []map[int]int{r.Store, r.Load, r.Param} {
		for k, d := range m {
			m[k] = id(d)
		}
	}
	for k, d := range r.Vars {
		r.Vars[k] = id(d)
	}
	// A load the verifier types null loads a value of its web's type:
	// the web's other values reach it only through a placeholder, as
	// typeOf<T>()'s aconst_null, which the frames after it type null.
	for i, w := range r.Load {
		if r.LoadTypes[i].Tag() == cf.VNull && r.Types[w].Tag() == cf.VObject {
			r.LoadTypes[i] = r.Types[w]
		}
	}
	for _, defs := range r.before {
		for s, d := range defs {
			if d >= 0 {
				defs[s] = int32(id(int(d)))
			}
		}
	}
	for off, defs := range frameDefs {
		for s, d := range defs {
			if d >= 0 {
				r.Frame[[2]int{off, s}] = id(d)
			}
		}
	}
	return r
}

// argSlots returns the size in slots of a method descriptor's parameters.
func argSlots(desc string) (slots int) {
	for _, d := range cf.DescParams(desc) {
		slots += cf.KindOf(d).Size
	}
	return slots
}

// argsBase returns the index in stack of the first value of the
// arguments that take the top slots of it, or -1.
func argsBase(stack []cf.VType, slots int) int {
	k := len(stack)
	for slots > 0 {
		if k == 0 {
			return -1
		}
		k--
		slots -= stack[k].Size()
	}
	return k
}

// pushedType returns the type of the value that instruction in pushes,
// which takes pushes slots; arr is the array an aaload reads from.
func pushedType(in *cf.Insn, pushes int, arr cf.VType) cf.VType {
	object := cf.ObjectType("java/lang/Object")
	switch op := in.Op; {
	case op == cf.ACONST_NULL:
		return cf.NullType
	case op == cf.LDC:
		switch in.Const {
		case cf.ConstString:
			return cf.ObjectType("java/lang/String")
		case cf.ConstClass:
			return cf.ObjectType("java/lang/Class")
		case cf.ConstInt:
			return cf.TypeOf("I")
		case cf.ConstFloat:
			return cf.TypeOf("F")
		case cf.ConstLong:
			return cf.TypeOf("J")
		case cf.ConstDouble:
			return cf.TypeOf("D")
		}
		return object
	case op == cf.GETSTATIC || op == cf.GETFIELD:
		return cf.TypeOf(in.Desc)
	case cf.INVOKEVIRTUAL <= op && op <= cf.INVOKEDYNAMIC:
		return cf.TypeOf(cf.RetDesc(in.Desc))
	case op == cf.NEW:
		return cf.UninitType(in.Class, in.Off)
	case op == cf.NEWARRAY:
		return cf.ObjectType("[" + string("????ZCFDBSIJ"[in.Int&15]))
	case op == cf.ANEWARRAY:
		if in.Class[0] == '[' {
			return cf.ObjectType("[" + in.Class)
		}
		return cf.ObjectType("[L" + in.Class + ";")
	case op == cf.MULTIANEWARRAY:
		return cf.ObjectType(in.Class)
	case op == cf.CHECKCAST:
		return cf.ObjectType(in.Class)
	case op == cf.AALOAD:
		if arr.Tag() == cf.VObject && len(arr.Class()) > 1 && arr.Class()[0] == '[' {
			return cf.TypeOf(arr.Class()[1:])
		}
		return object
	}
	// A primitive: only its size matters here.
	if pushes == 2 {
		return cf.TypeOf("J")
	}
	return cf.TypeOf("I")
}
