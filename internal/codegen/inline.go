package codegen

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/inline"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The inliner.
//
// A call of an inline function of the class path copies the function's
// body, read from its class file and analyzed by package inline, into the
// code being generated. The arguments are evaluated as for a call, then
// stored in new locals; the body's instructions follow, with:
//
//   - its locals mapped to new locals, one per slot and kind of value, and
//     for references one per web of the slot's values (see
//     inline.RefLocals), declared with the type the body's code gives all
//     of them, so that, as in kotlinc's copy, loads need no cast. Bodies
//     reuse slots for values of unrelated types, which locals of one
//     declared type couldn't hold. A web whose values the body types
//     differently, and a slot the copy keeps otherwise (a typed
//     parameter, a web of a boxed primitive, the continuation), has a
//     local declared Object, and each load is followed by a cast to the
//     type the body's code has there: the type last stored, or the type
//     its stack map frame gives.
//   - a label with the frame of each of the body's stack map frames, below
//     which are the values that were on the stack before the call.
//   - its exception handlers, with their ranges mapped to the copy. Their
//     frames start with an empty stack, so the values on the stack before
//     the call are spilled to locals first, as for a try.
//   - each return replaced by a jump to the end, where the result is on
//     the stack as the call would leave it.
//   - its references to its own class, a multifile part, made through the
//     facade, and calls of its class's private methods inlined in turn.
//   - the null checks of its parameters and kotlinc's InlineMarker calls
//     left out.
//
// A lambda passed for a parameter that the body only invokes (see
// inline.Param.Inlinable) is inlined too: it creates no object, and the
// body's loads of the parameter are left out. At each
// invoke, the invoke's arguments are on the stack, as Objects. They are
// stored in new locals, converted to the lambda's parameter types, and the
// lambda's body is generated there, as part of the enclosing function:
// its locals, this, loops and trys are the function's. Its result is boxed,
// as invoke's is. As in kotlinc's inliner, a primitive that the body boxes
// only for the invoke is passed as it is to a lambda that takes it, and a
// primitive result that the body unboxes right after it is left as it is
// (see inliner.unbox). A body that invokes a lambda twice gets two copies
// of it.

// invokeFun calls a top-level or extension function of the class path,
// whose arguments are on the stack, or copies its body there if it is
// inline. A mask with bits set marks omitted arguments.
func (g *gen) invokeFun(x *syntax.Call, f *types.FunSym, mask argMask) {
	b := inlineBody(f, mask)
	if b == nil {
		if f.Suspend {
			g.calledSuspend(x)
		}
		if f.Facade == "" && f.Owner != nil && !f.Impl && !f.Ext {
			// A class's member, on the receiver below the arguments.
			g.invokeMember(f, f.Owner.This(), mask)
			return
		}
		g.invokeStatic(f.Facade, f, mask, false)
		return
	}
	if mask.any() {
		// name$default takes the masks and a marker after the arguments,
		// but for a copy that folds their tests (see inline.Fold).
		g.copyMasks, g.copyMaskInts = mask, types.MaskInts(types.DefaultBits(f))
		g.copyFolded = foldsMasks(b, defaultMasks(b, mask, g.copyMaskInts))
		if !g.copyFolded {
			g.pushMask(mask, types.DefaultBits(f))
		}
	}
	g.inline(b, x)
	if f.Suspend {
		g.inlinedSuspend(x)
	}
}

// defaultMasks returns the masks of a call's omitted arguments, mask, by
// the slots of the parameters of the name$default body b that take them,
// its last n before the marker; nil if there are none.
func defaultMasks(b *inline.Body, mask argMask, n int) map[int]int32 {
	if mask == nil || n <= 0 || n >= len(b.Params) {
		return nil
	}
	masks := map[int]int32{}
	for k := range n {
		masks[b.Params[len(b.Params)-1-n+k].Slot] = mask.word(k)
	}
	return masks
}

// foldsMasks reports whether a copy of the name$default body b folds all
// the tests of masks, as kotlinc's inliner does, so that it needs neither
// the masks nor the marker, which it never reads otherwise.
func foldsMasks(b *inline.Body, masks map[int]int32) bool {
	f := b.Folded(masks)
	if f == nil {
		return false
	}
	for slot := range masks {
		if b.LoadsUnassigned(f, slot) {
			return false
		}
	}
	return !b.LoadsUnassigned(f, b.Params[len(b.Params)-1].Slot)
}

// inlineBody returns the body that a call of f copies, or nil if it calls
// f: a public inline function whose body kc can't copy is called. With
// omitted arguments, it is f's name$default method's.
func inlineBody(f *types.FunSym, mask argMask) *inline.Body {
	in := f.Inline
	if in == nil {
		return nil
	}
	var b *inline.Body
	var err error
	if mask.any() {
		b, err = in.Defaults(types.DefaultBits(f))
	} else {
		b, err = in.Body()
	}
	switch {
	case err != nil && in.Private:
		panic("can't inline " + f.Name + ": " + err.Error()) // the checker reports it
	case err != nil:
		return nil
	}
	return b
}

// inlineLambda is a lambda whose body is being generated where an inlined
// function invokes it.
type inlineLambda struct {
	l     *syntax.Lambda
	end   *cf.Label // where its result is on the stack, as an Object
	depth int       // the stack depth where its body starts
	tries int       // len(g.tries) where its body starts
	// direct is set on a lambda inlined into a copy of the program's
	// inline function: its result is left as its own type, not boxed.
	direct bool
	// groups is the number of replace groups open where its body starts,
	// which its returns don't end: see composeInlineStart.
	groups int
	// marker is the Composer's marker that its body took, if a return
	// from the lambda of an inline composable returns from it (see
	// syntax.Lambda.Marked).
	marker *jumpMarker
}

type localKey struct {
	slot int
	kind byte // I, J, F, D or A
	web  int  // A: the web of the slot's values (see inline.RefLocals); -1: all of them
}

// inliner copies one body into the code being generated.
type inliner struct {
	// callLine is the caller's line at the call, which an inline-only
	// function's code has.
	callLine int
	g        *gen
	mapped   map[int]int // the body's lines mapped so far: see mapLine
	c        *cf.Code
	b        *inline.Body
	x        *syntax.Call
	locals   map[localKey]int
	// refs holds the type of the reference in each of the body's slots,
	// where it is known to be more specific than Object.
	refs   map[int]cf.VType
	labels map[int]*cf.Label // the frames' labels, by offset in the body
	// point is the suspension point being copied, between its markers,
	// and gaps the code of resume points that the body's handlers don't
	// protect.
	point  *suspendPoint
	gaps   *tryCtx
	finals map[int]int // the depths of the finally blocks copied, by theirs in the body
	// copying is set while a finally block is copied (see copyFinally).
	copying bool
	pos     map[int]int // where the copy of each instruction starts, by offset in the body
	prefix  []cf.VType  // the stack below the body's values
	start   []int       // the locals that hold a value where the body starts
	// callerLocals is the number of the caller's locals, allocated before
	// the body's: frames may add those that an inlined lambda assigns.
	callerLocals int
	end          *cf.Label
	snap         cf.Snapshot
	// lambdas are the inlined lambdas, by parameter; invokes are the
	// instructions that invoke them, and skip the parameters' loads.
	lambdas map[int]*syntax.Lambda
	invokes map[int]*syntax.Lambda
	skip    map[int]bool
	// unboxedArgs are, for the invokes whose arguments' boxes the copy
	// leaves out, the primitives that the lambda takes in their place, by
	// argument ("" for a boxed one); unboxedRet is, for those whose
	// result's unboxing it leaves out, the primitive the lambda leaves, or
	// V for a result that the body drops (see inline.Param.Boxes).
	unboxedArgs map[int][]string
	unboxedRet  map[int]string
	// owners are the copies of the program's inline functions whose
	// callers' code forwarded lambdas are: see srcInline.owners.
	owners map[*syntax.Lambda]*srcInline
	// reified are the classes of the call's type arguments for reified
	// type parameters, by the parameters' names, for the instructions the
	// body marks: also those of the private methods it inlines.
	reified map[string]string
	// renamed are the classes the body creates that the copy creates
	// copies of instead, with the call's type arguments: see
	// inline.Template.
	renamed map[string]string
	// typed are the parameters whose locals have their arguments' types.
	typed map[int]bool
	// regens are the templates the copy regenerates, by the index of
	// their new instruction, and regenAt by that of their constructor's
	// call: see findRegens.
	regens, regenAt map[int]*regenUse

	// cont is the local that holds the caller's continuation, the body's
	// last parameter, and contParam the parameter's slot in the body; -1
	// if the call isn't of a suspend function. suspend is set on the body
	// of a suspend member's twin (see regenSuspendMethod), which no call
	// copies.
	cont, contParam int
	suspend         bool

	// masks are the constant masks of the call's omitted arguments, by
	// the slot of the name$default body's parameter that takes them; nil
	// if the call omits none. fold is the body folded under them, and
	// unassigned the slots of the parameters whose locals the copy
	// doesn't store at its start, which frames before their stores leave
	// out.
	masks      map[int]int32
	fold       *inline.Fold
	unassigned map[int]bool

	// The webs that the copy keeps as primitives (see webs): webSlots are
	// the body's locals that hold them, webParams the parameters whose
	// arguments enter them, and compares the Comparable.compareTo calls of
	// two of their values, each with the primitive's descriptor; retPrim
	// is the call's result type if the body returns one.
	webSlots, webParams, compares map[int]string
	retPrim                       types.Type
	// webStack are the frames' values of webs kept as primitives, by
	// offset and index in the frame's stack.
	webStack map[[2]int]string

	// refWebs are the webs of the body's reference locals, which get
	// locals of their own, of their types (see refLocal); nil if the copy
	// keeps one local of Object for each slot. slotWide are the slots it
	// keeps so all the same: see wholeSlot.
	refWebs  *inline.RefLocals
	slotWide map[int]bool

	// bound are the body's parameters that are the copier's own locals,
	// by index, whose arguments the copier doesn't push: the this and
	// parameters of a template's method, which its copy's method is, as
	// kotlinc copies it in place (see bindParams), whose locals keep
	// their names; boundSlots are their slots in the body. bound is nil
	// for any other copy.
	bound      map[int]int
	boundSlots map[int]bool
}

// nullable reports whether a marked operation's type is nullable: the
// marker's, T?, or the call's type argument for T, String?.
func (in *inliner) nullable(r inline.Reified) bool {
	t, ok := in.g.reifiedTypes[r.Param]
	return r.Nullable || ok && t.N
}

// nullableInstanceOf generates x is C? for x on the stack: true for null
// too, as kotlinc's reifier does, without branches, as a template's copy
// does it in place (see inline.Template.Instantiate).
func nullableInstanceOf(c *cf.Code, cls string) {
	c.Op(cf.DUP)
	c.Invoke(cf.INVOKESTATIC, "java/util/Objects", "isNull", "(Ljava/lang/Object;)Z")
	c.Op(cf.SWAP)
	c.InstanceOf(cls)
	c.Op(cf.IOR)
}

// cls returns the class that the copy refers to for class name.
func (in *inliner) cls(name string) string {
	if n, ok := in.renamed[name]; ok {
		return n
	}
	return name
}

// desc returns a descriptor with the renamed classes.
func (in *inliner) desc(d string) string {
	for old, n := range in.renamed {
		d = strings.ReplaceAll(d, "L"+old+";", "L"+n+";")
	}
	return d
}

// reifiedSigs returns the generic signatures of the copy's type
// arguments for reified type parameters, by name, that aren't reified type
// parameters in turn, for the signatures of the classes it copies.
func (g *gen) reifiedSigs() map[string]string {
	sigs := map[string]string{}
	for p, t := range g.reifiedTypes {
		if !g.reifiedParam(t) {
			var w sigWriter
			w.typ(t, nil, declared)
			sigs[p] = w.String()
		}
	}
	return sigs
}

// instantiate generates the copy of template t that the body's
// instruction creates, as kotlinc names it: Class$method$$inlined$f$N. It
// reports whether the copy still operates on reified type parameters, of
// the inline function whose method this is: the copy keeps its markers,
// and is created after a needClassReification call, so that the
// function's copiers, in other modules too, copy it with their type
// arguments, as kotlinc's are.
func (in *inliner) instantiate(t *inline.Template) bool {
	g := in.g
	key := in.copyClassPrefix()
	g.shared.count[key]++
	name := key + "$" + strconv.Itoa(g.shared.count[key])
	reified, cloned := in.reified, false
	for p, typ := range g.reifiedTypes {
		if cls, ok := reified[p]; ok && typ.N && !strings.HasPrefix(cls, "?") && !strings.HasSuffix(cls, "?") {
			// A nullable type argument, whose checks are true for null.
			if !cloned {
				reified, cloned = maps.Clone(in.reified), true
			}
			reified[p] = cls + "?"
		}
	}
	// The names of non-null type arguments, for the messages of the null
	// checks of casts to them.
	names := map[string]string{}
	for p, typ := range g.reifiedTypes {
		if cls, ok := reified[p]; ok && !strings.HasPrefix(cls, "?") && !types.MayBeNull(typ) {
			names[p] = kotlinName(typ)
		}
	}
	sigs := g.reifiedSigs()
	reifiable := t.Reifiable(reified)
	if r := cmp.Or(t.Twins, t.SafeCasts); r != nil && !reifiable {
		// A class regenerated from its suspend members' twins, or with
		// its as? checks in place. One that keeps its markers is copied
		// instead (see inline.Template.Instantiate).
		in.regenClass(&regenUse{r: r, name: name, ctor: in.desc(r.Ctor), made: true}, sigs)
		if in.renamed == nil {
			in.renamed = map[string]string{}
		}
		in.renamed[t.Name] = name
		return false
	}
	copies, err := t.Instantiate(name, reified, sigs, names, in.renamed)
	if err != nil && reifiable {
		// A class whose markers kc can't keep: a copy erased, which the
		// function's copiers can't copy.
		reified, reifiable = maps.Clone(reified), false
		for p, cls := range reified {
			if strings.HasPrefix(cls, "?") {
				reified[p] = "java/lang/Object"
			}
		}
		copies, err = t.Instantiate(name, reified, sigs, names, in.renamed)
	}
	if err != nil {
		panic(err)
	}
	for _, c := range copies {
		g.shared.extra = append(g.shared.extra, Output{Name: c.Name, Bytes: c.Data})
	}
	if in.renamed == nil {
		in.renamed = map[string]string{}
	}
	in.renamed[t.Name] = name
	if reifiable && g.reifiedUse != nil {
		*g.reifiedUse = true // copies of the enclosing class create copies of this one
	}
	return reifiable
}

// inline copies the body b in place of a call whose arguments are on the
// stack, in the order of b's parameters. It leaves the result, of the
// type of b's descriptor. The call's lambdas marked Inline are inlined;
// x is nil for a body inlined into another.
func (g *gen) inline(b *inline.Body, x *syntax.Call) {
	g.inlineWith(b, x, nil)
}

// inlineWith copies the body b as inline does, after preset sets up the
// inliner: the lambdas of a template's field parameters (see
// regenMethod).
func (g *gen) inlineWith(b *inline.Body, x *syntax.Call, preset func(*inliner)) {
	c := g.code
	callMasks, maskInts, folded := g.copyMasks, g.copyMaskInts, g.copyFolded
	g.copyMasks, g.copyMaskInts, g.copyFolded = nil, 0, false
	if !c.Reachable() {
		return // the call is never reached
	}
	if x != nil {
		saved, savedTypes, savedSers := g.reified, g.reifiedTypes, g.serializers
		g.reified, g.reifiedTypes = g.reifiedClasses(x)
		g.serializers = x.Serializers
		if x.Sym != nil {
			g.serializers = g.callSerializers(x, x.Sym)
		}
		defer func() { g.reified, g.reifiedTypes, g.serializers = saved, savedTypes, savedSers }()
	}
	// The copy's lines are mapped to the function's, for the line of the
	// outermost call, but for an inline-only function's, as kotlinc's;
	// a private method the body calls is copied as the body's.
	savedLine, savedFn := g.libLine, g.libFn
	defer func() { g.libLine, g.libFn = savedLine, savedFn }()
	if x != nil {
		g.libLine, g.libFn = g.callLine(x.Pos()), b.Name
		if i := x.Sym.Inline; i != nil && i.Private && !i.Reified {
			g.libLine = -1
		}
	}
	in := &inliner{g: g, c: c, b: b, x: x, locals: map[localKey]int{}, refs: map[int]cf.VType{}, reified: g.reified,
		labels: map[int]*cf.Label{}, pos: map[int]int{},
		lambdas: map[int]*syntax.Lambda{}, invokes: map[int]*syntax.Lambda{}, skip: map[int]bool{}, typed: map[int]bool{},
		unboxedArgs: map[int][]string{}, unboxedRet: map[int]string{},
		callerLocals: c.MaxLocals(), cont: -1, contParam: -1}
	// name$default's parameters end with the masks and the marker.
	in.masks = defaultMasks(b, callMasks, maskInts)
	in.fold = b.Folded(in.masks)
	// The parameters whose arguments aren't on the stack: the masks and
	// the marker of a copy that folds their tests.
	absent := 0
	if folded && in.fold != nil {
		absent = maskInts + 1
	}
	in.inlineLambdas()
	if preset != nil {
		preset(in)
	}
	in.webs()
	in.refWebs = b.RefLocals()
	in.slotWide = map[int]bool{}
	// The last of the descriptor's parameters, before a template's
	// field parameters (see inline.Param.Field).
	lastParam := len(b.Params) - 1
	for lastParam > 0 && b.Params[lastParam].Field != "" {
		lastParam--
	}
	for i := len(b.Params) - 1; i >= 0; i-- {
		p := b.Params[i]
		if l, ok := in.bound[i]; ok {
			k := kind(p.Desc)
			in.locals[localKey{p.Slot, k, -1}] = l
			if k == 'A' {
				in.typed[p.Slot] = true
			}
			continue
		}
		if i >= len(b.Params)-absent {
			in.unstored(p.Slot)
			continue
		}
		if in.fold != nil && !b.LoadsUnassigned(in.fold, p.Slot) && c.RemovePlaceholder() {
			// An omitted argument whose default value the copy stores
			// before any read, as kotlinc's: its placeholder is taken back.
			in.unstored(p.Slot)
			if kind(p.Desc) == 'A' {
				in.typedLocal(p.Slot, p.Desc)
			}
			continue
		}
		if in.lambdas[i] != nil {
			if p.Field == "" {
				c.Op(cf.POP) // the placeholder of an inlined lambda
			}
			continue
		}
		if prim := in.webParams[i]; prim != "" {
			// The primitive the caller boxed, taken back if nothing since
			// refers to where it is.
			if !c.RemoveBox() {
				box := boxClasses[prim]
				c.Invoke(cf.INVOKEVIRTUAL, box[0], box[1], "()"+prim)
			}
			c.Local(storeOpOf(prim), in.local(p.Slot, 'A'))
			continue
		}
		k := kind(p.Desc)
		isCont := (x != nil && x.Sym.Suspend || in.suspend) && i == lastParam && p.Desc == types.ContinuationDesc
		if k == 'A' && isCont {
			in.slotWide[p.Slot] = true // the caller's continuation, which stays in one local
		}
		if k == 'A' {
			t := c.StackTop()
			in.refs[p.Slot] = t
			stores := b.Stores(p.Slot)
			if in.fold != nil {
				stores = b.StoresReached(in.fold, p.Slot)
			}
			switch {
			case t.Tag() == cf.VObject && !stores:
				// A parameter the body doesn't reassign keeps its
				// argument's type, so loads need no cast: kotlinc's
				// inliner follows a lambda only through plain loads.
				d := t.Class()
				if d[0] != '[' {
					d = "L" + d + ";"
				}
				in.typedLocal(p.Slot, d)
			case in.fold != nil && stores && i < len(b.Params)-maskInts-1 && p.Desc != "Ljava/lang/Object;":
				// A parameter with a default value that the folded body
				// stores: of its declared type, as a frame has it.
				in.typedLocal(p.Slot, p.Desc)
			}
		}
		if k == 'A' && !in.wholeSlot(p.Slot) {
			c.Local(cf.ASTORE, in.refLocal(in.refWebs.Param[p.Slot], p.Slot))
			continue
		}
		c.Local(storeOpOf(kindDesc[k]), in.local(p.Slot, k))
		if isCont {
			// The caller's continuation, which its resume points restore.
			g.continuationAlias(in.local(p.Slot, k))
			in.cont, in.contParam = in.local(p.Slot, k), p.Slot
		}
	}
	// The caller's values go to locals meanwhile (see spillStack): a
	// handler starts with an empty stack, and HotSpot compiles a loop
	// on stack replacement only with one.
	spilled, ok := g.spillStack()
	if !ok && b.HasHandlers() {
		panic("an inlined function with exception handlers can't be an argument of a constructor call")
	}
	in.prefix, in.start, in.snap = c.Stack(), c.Assigned(), c.Snapshot()
	ret := b.Ret()
	in.end = cf.NewLabel()
	if in.retPrim.K != types.Invalid {
		ret = desc(in.retPrim)
	} else if ret[0] == 'L' || ret[0] == '[' {
		in.end = cf.NewJoin(ret)
	}
	line := c.LastLine()
	in.callLine = line
	in.gaps = &tryCtx{loops: len(g.loops)}
	g.tries = append(g.tries, in.gaps)
	scope := c.Scope()
	loops := b.HasBackEdge()
	if loops {
		g.backEdges++
	}
	in.copy()
	if loops {
		g.backEdges--
	}
	g.tries = g.tries[:len(g.tries)-1]
	c.Place(in.end)
	c.EndScope(scope)
	c.LineAfterInline(line) // after the copy's lines and its inlined lambdas', the call's again
	g.unspill(spilled, ret)
	if in.retPrim.K != types.Invalid && c.Reachable() {
		g.inlinedPrim = &in.retPrim // see coerce
	}
	// The copy's temporaries are dead after it: the suspension points
	// after it don't save them.
	for key, l := range in.locals {
		if name, _ := c.Named(l); name == "" && l != in.cont && !in.boundSlots[key.slot] {
			c.Retire(l)
		}
	}
}

// copyLocal is how a local of a copy is at a suspension point: dead, a
// temporary whose value isn't read again, or holding null.
type copyLocal byte

const (
	copyDeadLocal copyLocal = iota + 1
	copyNullLocal
)

// deadAfter returns the copy's temporaries, the locals of the body
// without a name, that are dead after its instruction i, and its locals
// that hold null there: a suspension point there, or in a lambda that it
// invokes, doesn't save them, but restores them as zero, as kotlinc's
// state machine spills only live temporaries, and restores null for the
// locals that hold it, named ones too, as the arguments of omitted
// parameters whose default value is null, where the masks of the call's
// omitted arguments, which kotlinc's inliner folds, decide it.
func (in *inliner) deadAfter(i int) map[int]copyLocal {
	if sm := in.g.sm; sm == nil || sm.cls == "" {
		return nil
	}
	var dead map[int]copyLocal
	for key, l := range in.locals {
		if l == in.cont {
			continue
		}
		var how copyLocal
		name, _ := in.c.Named(l)
		if key.web >= 0 {
			// A web whose value the slot no longer holds: the body
			// overwrote it.
			if w, ok := in.refWebs.WebAfter(i, key.slot); !ok || w != key.web {
				how = copyDeadLocal
			}
		}
		switch {
		case how != 0:
		case key.kind == 'A' && in.b.NullAfterMasked(i, key.slot, in.masks):
			how = copyNullLocal
		case name == "" && !in.b.LiveAfter(i, key.slot):
			how = copyDeadLocal
		default:
			continue
		}
		if dead == nil {
			dead = map[int]copyLocal{}
		}
		dead[l] = how
	}
	return dead
}

// inlineLambdas finds the call's lambdas that are inlined, and the
// instructions that load and invoke their parameters.
func (in *inliner) inlineLambdas() {
	x := in.x
	if x == nil {
		return
	}
	first := 0
	if x.Sym.Ext {
		first = 1 // the receiver comes first on the JVM
	}
	if in.b.This || x.Sym.Impl {
		first++ // after the dispatch receiver, or a value class's value
	}
	for k, a := range x.Args {
		l, ok := a.(*syntax.Lambda)
		if ok && (!l.Inline || l.Template && !in.g.regenerates()) {
			continue // an object: see regenerates
		}
		if !ok {
			var owner *srcInline
			if l, owner = in.g.forwarded(a); l == nil {
				continue
			}
			if in.owners == nil {
				in.owners = map[*syntax.Lambda]*srcInline{}
			}
			in.owners[l] = owner
		}
		i := k
		if x.ArgMap != nil {
			i = x.ArgMap[k]
		}
		p := in.b.Params[first+i]
		if !p.Inlinable && !(p.IntoTemplate && ok && l.Template) {
			panic("a lambda is inlined for a parameter its function doesn't only invoke")
		}
		in.lambdas[first+i] = l
		for _, ld := range slices.Concat(p.Loads, p.Swaps) {
			in.skip[ld] = true
		}
		for _, inv := range p.Invokes {
			in.invokes[inv] = l
			if !l.Composable {
				in.unbox(inv, p, l)
			}
		}
	}
	in.findRegens()
}

// unbox leaves out the boxing of the arguments of the invoke at index
// inv of the lambda l, and the unboxing of its result, where the lambda
// takes or returns the primitive, as kotlinc's inliner does.
func (in *inliner) unbox(inv int, p *inline.Param, l *syntax.Lambda) {
	params := l.ParamSyms()
	boxes := p.Boxes[inv]
	if l.Suspend && len(boxes) == len(params)+1 {
		boxes = boxes[:len(params)] // not the continuation's
	}
	if len(boxes) == len(params) {
		var prims []string
		for k, bi := range boxes {
			if bi < 0 {
				continue
			}
			prim := in.b.BoxPrim(bi)
			if t := params[k].Type; !t.IsPrimitive() || desc(t) != prim {
				continue
			}
			if prims == nil {
				prims = make([]string, len(boxes))
			}
			prims[k] = prim
			in.skip[bi] = true
		}
		if prims != nil {
			in.unboxedArgs[inv] = prims
		}
	}
	if u, ok := p.Unboxes[inv]; ok {
		if r := l.Ret; u.Prim == "V" && r.K == types.Unit && !r.N || r.IsPrimitive() && desc(r) == u.Prim {
			in.unboxedRet[inv] = u.Prim
			for _, k := range u.Insns {
				in.skip[k] = true
			}
		}
	}
}

// webs decides which of the body's webs (inline.Web) the copy keeps as
// primitives, as kotlinc's inliner does: one whose values are all of one
// primitive type, its lambdas' results and parameters, the caller's
// arguments, which it boxed, and the call's result type. It records them
// for the copy.
func (in *inliner) webs() {
	x, c := in.x, in.c
	if x == nil || x.Sym == nil || x.Sym.Suspend || len(in.b.Webs) == 0 || !c.Reachable() {
		return
	}
	onStack := 0
	for _, p := range in.b.Params {
		if p.Field == "" {
			onStack++
		}
	}
	for _, w := range in.b.Webs {
		if in.g.sm != nil && !direct(in.b, w) {
			// In a suspend function's state machine, kotlinc keeps fold's,
			// maxOf's and also's values boxed, with the spills that kc's
			// must have too.
			continue
		}
		prim, ok := "", true
		is := func(d string) {
			if prim == "" {
				prim = d
			}
			ok = ok && d != "" && d == prim
		}
		for _, i := range w.Sources {
			l := in.invokes[i]
			if l == nil || l.Composable || !l.Ret.IsPrimitive() {
				ok = false
				break
			}
			is(desc(l.Ret))
		}
		for inv, args := range w.Args {
			l := in.invokes[inv]
			if l == nil || l.Composable {
				ok = false
				break
			}
			n := strings.Count(in.b.Insns[inv].Desc, ";") - 1 // FunctionN.invoke's Objects
			params := l.ParamSyms()
			if len(params) != n {
				ok = false
				break
			}
			for _, k := range args {
				if t := params[k].Type; t.IsPrimitive() {
					is(desc(t))
				} else {
					ok = false
				}
			}
		}
		for _, d := range w.Unboxes {
			is(d)
		}
		for _, pi := range w.Params {
			if in.b.Params[pi].Field != "" {
				ok = false
				break
			}
			is(c.BoxedPrim(onStack - 1 - pi))
		}
		if w.Returns {
			if t := leftAs(x); t.IsPrimitive() {
				is(desc(t))
			} else {
				ok = false
			}
		}
		if !ok || prim == "" {
			continue
		}
		if in.webSlots == nil {
			in.webSlots, in.webParams, in.compares = map[int]string{}, map[int]string{}, map[int]string{}
		}
		for _, s := range w.Slots {
			in.webSlots[s] = prim
		}
		for off, ks := range w.Stack {
			if in.webStack == nil {
				in.webStack = map[[2]int]string{}
			}
			for _, k := range ks {
				in.webStack[[2]int{off, k}] = prim
			}
		}
		for _, pi := range w.Params {
			in.webParams[pi] = prim
		}
		for _, i := range w.Sources {
			in.unboxedRet[i] = prim
		}
		for inv, args := range w.Args {
			prims := in.unboxedArgs[inv]
			if prims == nil {
				prims = make([]string, len(in.invokes[inv].ParamSyms()))
				in.unboxedArgs[inv] = prims
			}
			for _, k := range args {
				prims[k] = prim
			}
		}
		for i := range w.Unboxes {
			in.skip[i] = true
		}
		for _, i := range w.Casts {
			in.skip[i] = true
		}
		for _, i := range w.Compares {
			in.compares[i] = prim
		}
		if w.Returns {
			in.retPrim = leftAs(x)
		}
	}
}

// direct reports whether a web goes from where it enters to where it is
// used without a local of the body's own, a compareTo or a join, and
// isn't both an argument and the result (also's receiver): let's receiver
// and result.
func direct(b *inline.Body, w *inline.Web) bool {
	if len(w.Compares) > 0 || len(w.Stack) > 0 || len(w.Params) > 0 && w.Returns {
		return false
	}
	for _, s := range w.Slots {
		if !slices.ContainsFunc(w.Params, func(i int) bool { return b.Params[i].Slot == s }) {
			return false
		}
	}
	return true
}

// compare copies the Comparable.compareTo call at index i of two values
// of a web kept as the primitive prim: as kotlinc's inliner, a comparison
// of ints that a branch on its result follows is the branch on the two,
// and one of longs lcmp; other primitives are compared as their boxes'
// compare does.
func (in *inliner) compare(i int, prim string) {
	b, c := in.b, in.c
	switch prim {
	case "J":
		c.Op(cf.LCMP)
	case "F":
		c.Invoke(cf.INVOKESTATIC, "java/lang/Float", "compare", "(FF)I")
	case "D":
		c.Invoke(cf.INVOKESTATIC, "java/lang/Double", "compare", "(DD)I")
	default:
		if i+1 < len(b.Insns) {
			if next := &b.Insns[i+1]; cf.IFEQ <= next.Op && next.Op <= cf.IFLE && !b.Drop[i+1] && !in.skip[i+1] && b.Frames[next.Off] == nil {
				c.Jump(cf.IF_ICMPEQ+(next.Op-cf.IFEQ), in.label(next.Target))
				in.skip[i+1] = true
				return
			}
		}
		c.Invoke(cf.INVOKESTATIC, intrinsics, "compare", "(II)I")
	}
}

// boxClasses are the box class of each primitive, by descriptor, and the
// method that unboxes it.
var boxClasses = map[string][2]string{
	"Z": {"java/lang/Boolean", "booleanValue"}, "B": {"java/lang/Byte", "byteValue"},
	"C": {"java/lang/Character", "charValue"}, "S": {"java/lang/Short", "shortValue"},
	"I": {"java/lang/Integer", "intValue"}, "J": {"java/lang/Long", "longValue"},
	"F": {"java/lang/Float", "floatValue"}, "D": {"java/lang/Double", "doubleValue"},
}

// kind returns the kind of local that holds a value of a JVM type.
func kind(desc string) byte {
	switch desc[0] {
	case 'Z', 'B', 'C', 'S', 'I':
		return 'I'
	case 'J', 'F', 'D':
		return desc[0]
	}
	return 'A'
}

// kindDesc is the declared type of a local of each kind.
var kindDesc = map[byte]string{'I': "I", 'J': "J", 'F': "F", 'D': "D", 'A': "Ljava/lang/Object;"}

// vkind returns the kind of local that holds a value of a verification
// type.
func vkind(t cf.VType) byte {
	switch t.Tag() {
	case cf.VInt:
		return 'I'
	case cf.VLong:
		return 'J'
	case cf.VFloat:
		return 'F'
	case cf.VDouble:
		return 'D'
	}
	return 'A'
}

// unstored records that the copy doesn't store the local of parameter
// slot where it starts.
func (in *inliner) unstored(slot int) {
	if in.unassigned == nil {
		in.unassigned = map[int]bool{}
	}
	in.unassigned[slot] = true
}

// typedLocal allocates the local of reference parameter slot with type
// d, whose loads need no cast.
func (in *inliner) typedLocal(slot int, d string) {
	in.locals[localKey{slot, 'A', -1}] = in.c.AllocLocal(d)
	in.typed[slot] = true
}

// wholeSlot reports whether the copy keeps the body's references in slot
// in one local, of Object or of a typed parameter's type, rather than one
// for each web of its values: if the body's webs aren't known, for a
// typed parameter, a web of a boxed primitive and the continuation.
func (in *inliner) wholeSlot(slot int) bool {
	return in.refWebs == nil || in.typed[slot] || in.webSlots[slot] != "" || in.slotWide[slot]
}

// refLocal returns the local that holds web w of the body's references
// in slot, allocating it on first use, declared with the web's type
// (see inline.RefLocals); Object where its values' types differ or it
// may hold an object of a class that the copy creates in place of the
// body's.
func (in *inliner) refLocal(w, slot int) int {
	key := localKey{slot, 'A', w}
	if l, ok := in.locals[key]; ok {
		return l
	}
	l := in.c.AllocLocal(in.webDesc(w))
	in.locals[key] = l
	return l
}

// webDesc returns the descriptor of the local of web w: see refLocal.
func (in *inliner) webDesc(w int) string {
	t := in.refWebs.Types[w]
	if t.Tag() != cf.VObject || t.Class() == "" {
		return "Ljava/lang/Object;"
	}
	cls := strings.TrimLeft(t.Class(), "[")
	if strings.HasPrefix(cls, "L") && strings.HasSuffix(cls, ";") {
		cls = cls[1 : len(cls)-1]
	}
	if in.createsClass(cls) {
		return "Ljava/lang/Object;"
	}
	if d := t.Class(); d[0] == '[' {
		return d
	}
	return "L" + t.Class() + ";"
}

// createsClass reports whether the body creates objects of class cls
// that the copy creates copies of, or another class's: its templates and
// the classes it regenerates.
func (in *inliner) createsClass(cls string) bool {
	b := in.b
	for _, m := range []map[int]*inline.Template{b.Templates, b.Copies} {
		for _, t := range m {
			if t.Name == cls {
				return true
			}
		}
	}
	for _, r := range b.Regens {
		if r.Name == cls {
			return true
		}
	}
	return in.renamed[cls] != ""
}

// hasLoadWeb reports whether the body's aload i loads a web's value.
func (in *inliner) hasLoadWeb(i int) bool {
	_, ok := in.refWebs.Load[i]
	return ok
}

// frameLocal returns the local that holds the body's reference in slot
// at the frame at offset off.
func (in *inliner) frameLocal(off, slot int) int {
	if in.wholeSlot(slot) {
		return in.local(slot, 'A')
	}
	if w, ok := in.refWebs.Frame[[2]int{off, slot}]; ok {
		return in.refLocal(w, slot)
	}
	return in.local(slot, 'A')
}

// local returns the local that holds the body's slot for values of a
// kind, allocating it on first use: for references, all of them, of
// Object (see wholeSlot).
func (in *inliner) local(slot int, k byte) int {
	key := localKey{slot, k, -1}
	l, ok := in.locals[key]
	if !ok {
		d := kindDesc[k]
		if prim := in.webSlots[slot]; k == 'A' && prim != "" {
			d = prim // a web's, kept as the primitive
		}
		l = in.c.AllocLocal(d)
		in.locals[key] = l
	}
	return l
}

// label returns the label of the frame at an offset of the body. It is
// created when first needed: an object under construction on the frame's
// stack refers to the copy of its new instruction, which comes first.
func (in *inliner) label(off int) *cf.Label {
	if l := in.labels[off]; l != nil {
		return l
	}
	f := in.b.Frames[off]
	if f == nil {
		panic("inlined code jumps to an offset without a frame")
	}
	stack := slices.Clone(in.prefix)
	for k, t := range f.Stack {
		if p := in.b.FrameParams[off][k]; p >= 0 && in.lambdas[p] != nil {
			continue // an inlined lambda, which is never on the stack
		}
		if t.Tag() == cf.VUninit {
			pos, ok := in.pos[t.Off()]
			if !ok {
				panic("inlined code refers to an object it hasn't created")
			}
			n := in.b.Index[t.Off()]
			cls := in.cls(in.b.Insns[n].Class)
			if ru := in.regens[n]; ru != nil {
				cls = ru.name
			}
			t = cf.UninitType(cls, pos)
		} else if prim := in.webStack[[2]int{off, k}]; prim != "" {
			t = cf.TypeOf(prim)
		} else if t.Tag() == cf.VObject && in.renamed[t.Class()] != "" {
			t = cf.ObjectType(in.cls(t.Class()))
		}
		stack = append(stack, t)
	}
	assigned := slices.Clone(in.start)
	for slot, t := range f.Locals {
		if in.unassigned[slot] && !in.fold.Assigned(in.b.Index[off], slot) {
			continue // a parameter the copy hasn't stored yet
		}
		switch {
		case t.Tag() == cf.VTop || in.lambdaSlot(slot):
		case vkind(t) == 'A':
			assigned = append(assigned, in.frameLocal(off, slot))
		default:
			assigned = append(assigned, in.local(slot, vkind(t)))
		}
	}
	l := in.c.NewFrameLabel(stack, assigned)
	l.Below(in.callerLocals)
	in.labels[off] = l
	return l
}

// place places the label of the frame at an offset, and takes the types
// of the references in locals from the frame.
func (in *inliner) place(off int) {
	in.c.Place(in.label(off))
	clear(in.refs)
	for slot, t := range in.b.Frames[off].Locals {
		if t.Tag() == cf.VObject || t.Tag() == cf.VNull {
			in.refs[slot] = t
		}
	}
}

// debugInfo returns, by the body's offsets, the lines its copy records,
// and its local variables, which start and end there, if the copy has
// debug information. Its lines are the body's: see mapLine.
func (in *inliner) debugInfo() (lines map[int]int, starts, ends map[int][]cf.LocalVar) {
	g, b := in.g, in.b
	if g.noLines > 0 || g.libLine < 0 || b.Source == "" {
		return nil, nil, nil
	}
	lines = map[int]int{}
	for _, e := range b.Lines {
		lines[e[0]] = e[1]
	}
	starts, ends = map[int][]cf.LocalVar{}, map[int][]cf.LocalVar{}
	for _, v := range b.Vars {
		// An inline suspend function's $completion isn't in its copy; in
		// a suspend member's twin copied in place, a local it is stored
		// in is, as in kotlinc's copy.
		if in.lambdaSlot(v.Slot) || v.Name == "" || v.Name == "$completion" && (in.bound == nil || v.Slot == in.contParam) {
			continue
		}
		starts[v.Start] = append(starts[v.Start], v)
		ends[v.Start+v.Length] = append(ends[v.Start+v.Length], v)
	}
	return lines, starts, ends
}

// nameLocal names the copy's local of a local variable of the body, as
// kotlinc's copy names it: with $iv after it, but for the markers of
// inlined functions.
func (in *inliner) nameLocal(v cf.LocalVar) {
	name := v.Name
	if !strings.HasPrefix(name, "$i$f$") && in.bound == nil {
		name += "$iv" // not in a template's method copied in place
	}
	l, ok := in.varLocal(v)
	if !ok {
		return
	}
	// As kotlinc's copy, with the body's type for a reference, which a
	// parameter's local may know more of.
	if d := in.c.LocalDesc(l); kind(v.Desc) == 'A' && d != "" && (d[0] == 'L' || d[0] == '[') {
		in.c.NameLocalAs(l, name, in.desc(v.Desc))
		return
	}
	in.c.NameLocal(l, name)
}

// varLocal returns the local of the copy that holds local variable v of
// the body, if it has one.
func (in *inliner) varLocal(v cf.LocalVar) (int, bool) {
	k := kind(v.Desc)
	if k != 'A' || in.wholeSlot(v.Slot) {
		return in.local(v.Slot, k), true
	}
	w, ok := in.refWebs.Vars[[2]int{v.Start, v.Slot}]
	if !ok {
		return 0, false // the body's code never gives it a reference
	}
	return in.refLocal(w, v.Slot), true
}

// endLocal returns the local of local variable v of the body, if the copy
// has allocated it.
func (in *inliner) endLocal(v cf.LocalVar) (int, bool) {
	k := kind(v.Desc)
	key := localKey{v.Slot, k, -1}
	if k == 'A' && !in.wholeSlot(v.Slot) {
		w, ok := in.refWebs.Vars[[2]int{v.Start, v.Slot}]
		if !ok {
			return 0, false
		}
		key.web = w
	}
	l, ok := in.locals[key]
	return l, ok
}

// mapLine returns the class's line for a line of the body, as kotlinc's
// SourceMapCopier maps it when the copy reaches it: its file's line, by
// the body's SMAP past the end of its class's file, for the line of the
// copy's call, the same each time the copy reaches it.
func (in *inliner) mapLine(l int) int {
	if l <= 0 {
		return 0
	}
	if out, ok := in.mapped[l]; ok {
		return out
	}
	g, b := in.g, in.b
	file, src, call := cf.SMAPFile{Name: b.Source, Path: b.Class}, l, g.libLine
	smap := b.SMAP()
	if in.bound != nil && g.regenLine != 0 {
		// A template's method copied in place into its copy, of the
		// template's file (see templateLines): its own lines are the
		// class's, and those of the code inlined into it are mapped
		// again, for the same calls, as they come, as kotlinc's inliner
		// maps them.
		if smap == nil || l <= smap.Lines() {
			return l
		}
		file, src, call = smap.ResolveCall(l)
	} else if smap != nil && l > smap.Lines() {
		file, src = smap.Resolve(l)
	}
	out := g.mapLine(file, src, call)
	if in.mapped == nil {
		in.mapped = map[int]int{}
	}
	in.mapped[l] = out
	return out
}

// copy copies the body's instructions and exception handlers.
func (in *inliner) copy() {
	b, c := in.b, in.c
	lines, starts, ends := in.debugInfo()
	depth := in.g.finallyDepth
	fold := in.fold
	for i := range b.Insns {
		ins := &b.Insns[i]
		if fold != nil && !fold.Reached[i] {
			// Code that the call's arguments don't reach, as a passed
			// argument's default value.
			in.pos[ins.Off] = c.Pos()
			continue
		}
		if b.Frames[ins.Off] != nil && (fold == nil || fold.Targeted[i]) {
			in.place(ins.Off)
		}
		for _, v := range ends[ins.Off] {
			if l, ok := in.endLocal(v); ok {
				c.EndLocal(l)
			}
		}
		for _, v := range starts[ins.Off] {
			in.nameLocal(v)
		}
		if l := in.mapLine(lines[ins.Off]); l > 0 {
			c.Line(l)
		}
		in.pos[ins.Off] = c.Pos()
		in.gaps.protects = b.Covered(ins.Off)
		if k, ok := b.Suspends[i]; ok && c.Reachable() {
			if k == inline.BeforeSuspend && in.cont >= 0 && in.g.wrapsContinuation() {
				// As kotlinc's: the call takes the wrapped continuation
				// in place of its load, or else the wrapped one replaces
				// the caller's.
				in.g.wrapContinuation(in.cont, nil)
				if !in.loadsContinuation(i - 2) {
					c.Local(cf.ASTORE, in.cont)
				}
			}
			if k == inline.BeforeSuspend {
				in.g.copyDead = append(in.g.copyDead, in.deadAfter(i))
				in.point = in.g.inlineSuspend(k, in.point)
				in.g.copyDead = in.g.copyDead[:len(in.g.copyDead)-1]
			} else {
				in.point = in.g.inlineSuspend(k, in.point)
			}
		}
		if in.loadsContinuation(i) && in.g.wrapsContinuation() {
			continue // wrapped at the marker
		}
		if m, ok := b.Finals[i]; ok {
			in.finallyMark(m)
		}
		if fold != nil {
			if jumps, ok := fold.Tests[i]; ok {
				// A folded test of a mask's bit: a jump, if code that's
				// reached is between it and its target.
				if jumps && !fold.Elided[i] {
					c.Jump(cf.GOTO, in.label(ins.Target))
				}
				continue
			}
			if fold.Skip[i] {
				continue
			}
		}
		if !b.Drop[i] && !in.skip[i] {
			in.insn(i)
		}
	}
	in.g.finallyDepth = depth
	in.pos[len(b.Code)] = c.Pos()
	for _, h := range b.Handlers {
		if fold != nil && !fold.Reached[b.Index[h.Handler]] {
			continue
		}
		class := h.Catch
		if r, ok := b.CatchReified(h); ok && !strings.HasPrefix(in.reified[r.Param], "?") {
			class = in.reified[r.Param] // catch (e: E) catches E's type argument
		}
		c.Catch(in.snap, in.gaps.ranges(in.pos[h.Start], in.pos[h.End]), in.label(h.Handler), class)
	}
}

// finallyMark copies a marker of a finally block of the body in the
// method of an inline function, whose copies need it too: with the depth
// that the block has there.
func (in *inliner) finallyMark(m inline.FinallyMark) {
	g := in.g
	if !g.marksFinally {
		return
	}
	if m.Start {
		g.finallyDepth++
		if in.finals == nil {
			in.finals = map[int]int{}
		}
		in.finals[m.Depth] = g.finallyDepth
		g.finallyMark("finallyStart", g.finallyDepth)
	} else if d, ok := in.finals[m.Depth]; ok {
		g.finallyMark("finallyEnd", d)
		g.finallyDepth = d - 1
	}
}

// loadsContinuation reports whether instruction i of the body loads the
// caller's continuation for the call that a suspension point's marker
// after it starts.
func (in *inliner) loadsContinuation(i int) bool {
	b := in.b
	if i < 0 || i+2 >= len(b.Insns) || in.cont < 0 || b.Drop[i] || in.skip[i] {
		return false
	}
	ins := &b.Insns[i]
	k, ok := b.Suspends[i+2]
	return ins.Op == cf.ALOAD && ins.Local == in.contParam && !b.Stores(in.contParam) && ok && k == inline.BeforeSuspend &&
		b.Frames[b.Insns[i+1].Off] == nil && b.Frames[b.Insns[i+2].Off] == nil
}

// serializerCall returns the index of the call of serializer<T>(), or
// of a module's serializer<T>(), as kotlinc compiles it with the
// serialization plugin's marker, whose typeOf<T>() placeholder is at
// index i, if T's serializer is known; else -1. pop is set if the
// module is on the stack below the placeholder.
func (in *inliner) serializerCall(i int, r inline.Reified) (end int, pop bool) {
	b := in.b
	if r.Nullable || in.g.serializers[r.Param] == nil || i+3 >= len(b.Insns) {
		return -1, false
	}
	name, magic := &b.Insns[i+1], &b.Insns[i+2]
	if name.Op != cf.LDC && name.Op != cf.LDC_W || name.Const != cf.ConstString ||
		magic.Op != cf.INVOKESTATIC || magic.Owner != "kotlin/jvm/internal/MagicApiIntrinsics" || magic.Name != "voidMagicApiCall" {
		return -1, false
	}
	end = i + 3
	var desc string
	switch name.Str {
	case "kotlinx.serialization.serializer.simple":
		desc = "(Lkotlin/reflect/KType;)Lkotlinx/serialization/KSerializer;"
	case "kotlinx.serialization.serializer.withModule":
		desc = "(Lkotlinx/serialization/modules/SerializersModule;Lkotlin/reflect/KType;)Lkotlinx/serialization/KSerializer;"
		// The module is below, or loaded and swapped below.
		pop = true
		if i+5 < len(b.Insns) && b.Insns[i+3].Op == cf.ALOAD && b.Insns[i+4].Op == cf.SWAP {
			end, pop = i+5, false
		}
	default:
		return -1, false
	}
	for k := i + 1; k <= end; k++ {
		if b.Frames[b.Insns[k].Off] != nil || b.Drop[k] {
			return -1, false
		}
	}
	call := &b.Insns[end]
	if call.Op != cf.INVOKESTATIC || call.Owner != "kotlinx/serialization/SerializersKt" || call.Name != "serializer" || call.Desc != desc {
		return -1, false
	}
	return end, pop
}

// insn copies the instruction at index i.
func (in *inliner) insn(i int) {
	b, c := in.b, in.c
	if !c.Reachable() {
		return // after a lambda that doesn't complete normally
	}
	ins := &b.Insns[i]
	if b.Fakes[i] {
		if in.g.sm != nil {
			in.g.currentContinuation()
			return
		}
		in.g.mark(inline.FakeContinuation) // still a placeholder, in a copy that is inlined in turn
	}
	if in.regenInsn(i) {
		return
	}
	if t := b.Templates[i]; t != nil && in.instantiate(t) {
		c.Invoke(cf.INVOKESTATIC, intrinsics, "needClassReification", "()V")
	}
	if t := b.Copies[i]; t != nil && in.g.publicInline && in.renamed[t.Name] == "" {
		// In the method of a public inline function, which kotlinc's
		// inliner copies into callers in other modules with the classes
		// it creates: they must be this module's, as kotlinc's copy is.
		in.instantiate(t)
	}
	if r, ok := b.Reified[i]; ok && r.Kind == inline.Catch {
		// The astore of a catch block of a reified type, whose handler
		// copy catches the type argument: still a reified type parameter,
		// the marker for the copies of this copy.
		if name, ok := strings.CutPrefix(in.reified[r.Param], "?"); ok {
			if r.Nullable && !strings.HasSuffix(name, "?") {
				name += "?"
			}
			c.Iconst(int32(r.Kind))
			c.Sconst(name)
			c.Invoke(cf.INVOKESTATIC, intrinsics, "reifiedOperationMarker", "(ILjava/lang/String;)V")
		}
	} else if ok {
		cls, ok := in.reified[r.Param]
		if !ok {
			panic("no type argument for reified type parameter " + r.Param)
		}
		if name, ok := strings.CutPrefix(cls, "?"); ok {
			// Still a reified type parameter: the marker, with its name,
			// and the erased instruction, for the copies of this copy.
			if r.Nullable && !strings.HasSuffix(name, "?") {
				name += "?"
			}
			c.Iconst(int32(r.Kind))
			c.Sconst(name)
			c.Invoke(cf.INVOKESTATIC, intrinsics, "reifiedOperationMarker", "(ILjava/lang/String;)V")
			switch {
			case r.Kind == inline.TypeOf:
				c.Op(cf.ACONST_NULL)
			case r.Kind == inline.Enum && ins.Op == cf.ICONST_0:
				c.Iconst(0)
				c.ANewArray("java/lang/Enum") // the placeholder's dropped anewarray
			case r.Kind == inline.Enum:
				c.Op(cf.ACONST_NULL)
			case r.Kind == inline.SafeAs || r.Kind == inline.As:
				c.Checkcast(ins.Class)
			case r.Kind == inline.NewArray:
				c.ANewArray(ins.Class)
			case r.Kind == inline.Is:
				c.InstanceOf(ins.Class)
			case r.Kind == inline.JavaClass:
				c.LdcClass(ins.Class)
			}
			return
		}
		switch r.Kind {
		case inline.TypeOf:
			if end, pop := in.serializerCall(i, r); end > 0 {
				// serializer<T>() of a T whose serializer is known: the
				// plugin's serializer.
				if pop {
					c.Op(cf.POP)
				}
				in.g.expr(in.g.serializers[r.Param])
				for k := i + 1; k <= end; k++ {
					in.skip[k] = true
				}
				return
			}
			t := in.g.reifiedTypes[r.Param]
			if r.Nullable {
				t = t.Nullable()
			}
			in.g.typeOf(t)
		case inline.NewArray:
			c.ANewArray(cls)
		case inline.As:
			if t, ok := in.g.reifiedTypes[r.Param]; ok && !r.Nullable && !types.MayBeNull(t) {
				// x as String throws for null, as kotlinc's reifier has it.
				in.g.checkCastNotNull(t)
			}
			c.Checkcast(cls)
		case inline.SafeAs:
			// x as? C: x if it is a C, else null, cast to C either way, as
			// kotlinc's reifier writes it.
			ok := cf.NewJoin("Ljava/lang/Object;")
			c.Op(cf.DUP)
			c.InstanceOf(cls)
			c.Jump(cf.IFNE, ok)
			c.Op(cf.POP)
			c.Op(cf.ACONST_NULL)
			c.Place(ok)
			c.Checkcast(cls)
		case inline.Is:
			if in.nullable(r) {
				nullableInstanceOf(c, cls)
			} else {
				c.InstanceOf(cls)
			}
		case inline.JavaClass:
			c.LdcClass(cls)
		case inline.Enum:
			if ins.Op == cf.ICONST_0 {
				c.Invoke(cf.INVOKESTATIC, cls, "values", "()[L"+cls+";") // enumValues
			} else {
				c.LdcClass(cls) // enumValueOf: Enum.valueOf(C.class, name)
			}
		}
		return
	}
	switch op := ins.Op; {
	case op == cf.BIPUSH || op == cf.SIPUSH:
		c.Iconst(int32(ins.Int))
	case op == cf.LDC:
		switch ins.Const {
		case cf.ConstInt:
			c.Iconst(int32(ins.Int))
		case cf.ConstFloat:
			c.Fconst(float32(ins.Float))
		case cf.ConstLong:
			c.Lconst(ins.Int)
		case cf.ConstDouble:
			c.Dconst(ins.Float)
		case cf.ConstString:
			c.Sconst(ins.Str)
		case cf.ConstClass:
			c.LdcClass(ins.Class)
		}
	case op == cf.ALOAD && in.webSlots[ins.Local] != "":
		c.Local(loadOpOf(in.webSlots[ins.Local]), in.local(ins.Local, 'A'))
	case op == cf.ASTORE && in.webSlots[ins.Local] != "":
		c.Local(storeOpOf(in.webSlots[ins.Local]), in.local(ins.Local, 'A'))
	case op == cf.ALOAD && !in.wholeSlot(ins.Local) && in.refWebs.LoadTypes[i].Tag() == cf.VNull:
		c.Op(cf.ACONST_NULL) // the verifier knows it is null
	case op == cf.ALOAD && !in.wholeSlot(ins.Local) && in.hasLoadWeb(i):
		bt := in.refWebs.LoadTypes[i]
		l := in.refLocal(in.refWebs.Load[i], ins.Local)
		c.Local(cf.ALOAD, l)
		if bt.Tag() == cf.VObject && bt.Class() != "" && bt.Class() != "java/lang/Object" && in.c.LocalDesc(l) != refDesc(bt.Class()) && !nullChecked(b.Insns, i) {
			// A value of a type of its own in a web of others.
			c.Checkcast(in.cls(bt.Class()))
		}
	case op == cf.ASTORE && !in.wholeSlot(ins.Local):
		t := c.StackTop()
		if t.Tag() == cf.VUninit {
			panic("inlined code stores an object under construction")
		}
		w, ok := in.refWebs.Store[i]
		if !ok {
			panic("inlined code stores a value that isn't a reference in a reference local")
		}
		l := in.refLocal(w, ins.Local)
		if d := in.c.LocalDesc(l); d != "Ljava/lang/Object;" && t.Tag() == cf.VObject && t.Class() == "java/lang/Object" {
			c.Checkcast(className(d)) // a value the copy knows less of than the body
		}
		c.Local(cf.ASTORE, l)
	case op == cf.ALOAD:
		t, ok := in.refs[ins.Local]
		if ok && t.Tag() == cf.VNull {
			c.Op(cf.ACONST_NULL) // the verifier knows it is null
			break
		}
		c.Local(cf.ALOAD, in.local(ins.Local, 'A'))
		if ok && t.Tag() == cf.VObject && t.Class() != "java/lang/Object" && !in.typed[ins.Local] && !nullChecked(b.Insns, i) {
			c.Checkcast(in.cls(t.Class()))
		}
	case cf.ILOAD <= op && op <= cf.DLOAD:
		c.Local(op, in.local(ins.Local, "IJFD"[op-cf.ILOAD]))
	case op == cf.ASTORE:
		t := c.StackTop()
		if t.Tag() == cf.VUninit {
			panic("inlined code stores an object under construction")
		}
		if in.typed[ins.Local] && t.Tag() == cf.VObject && t.Class() == "java/lang/Object" {
			// A value the body's frames take as the parameter's type.
			if d := in.c.LocalDesc(in.local(ins.Local, 'A')); d != "Ljava/lang/Object;" {
				c.Checkcast(className(d))
				t = c.StackTop()
			}
		}
		in.refs[ins.Local] = t
		c.Local(cf.ASTORE, in.local(ins.Local, 'A'))
	case cf.ISTORE <= op && op <= cf.DSTORE:
		c.Local(op, in.local(ins.Local, "IJFD"[op-cf.ISTORE]))
	case op == cf.IINC:
		c.Iinc(in.local(ins.Local, 'I'), int(ins.Int))
	case cf.IFEQ <= op && op <= cf.IF_ACMPNE, op == cf.GOTO, op == cf.IFNULL, op == cf.IFNONNULL:
		c.Jump(op, in.label(ins.Target))
	case op == cf.TABLESWITCH || op == cf.LOOKUPSWITCH:
		targets := make([]*cf.Label, len(ins.Targets))
		for k, t := range ins.Targets {
			targets[k] = in.label(t)
		}
		if op == cf.TABLESWITCH {
			c.TableSwitch(ins.Keys[0], in.label(ins.Target), targets)
		} else {
			c.LookupSwitch(in.label(ins.Target), ins.Keys, targets)
		}
	case cf.IRETURN <= op && op <= cf.ARETURN:
		if c.Depth() > len(in.prefix)+1 {
			// Values the body left below its result are dropped.
			d := typeDesc(c.StackTop())
			tmp := c.AllocLocal(d)
			c.Local(storeOpOf(d), tmp)
			c.PopTo(len(in.prefix))
			c.Local(loadOpOf(d), tmp)
		}
		in.toEnd(i)
	case op == cf.RETURN:
		c.PopTo(len(in.prefix))
		in.toEnd(i)
	case op == cf.GETSTATIC && ins.Name == assertionsDisabled && ins.Desc == "Z":
		// An inline function compiled with -Xassertions=jvm reads its
		// class's field, package-private: the copy asks the class it is
		// copied into, as kotlinc's inliner does.
		in.g.assertionsDisabled()
	case cf.GETSTATIC <= op && op <= cf.PUTFIELD:
		c.FieldInsn(op, in.cls(b.Owner(ins.Owner)), ins.Name, in.desc(ins.Desc))
	case cf.INVOKEVIRTUAL <= op && op <= cf.INVOKEINTERFACE:
		in.invoke(i)
	case op == cf.INVOKEDYNAMIC:
		// The same call site, with the bootstrap method in this class,
		// as kotlinc's inliner copies it (see inline.Analyze), and a
		// lambda's method, if the body's class's private one, this
		// class's copy of it. A serializable lambda's site is made again
		// by this class's $deserializeLambda$.
		bsm, p := ins.Bootstrap, &in.g.cls.Pool
		impl := (*cf.Handle)(nil)
		handle := func(h *cf.Handle) uint16 {
			owner, desc := in.cls(h.Owner), in.desc(h.Desc)
			if h.Iface {
				return p.MethodHandle(h.Kind, p.InterfaceMethod(owner, h.Name, desc))
			}
			return p.MethodHandle(h.Kind, p.Method(owner, h.Name, desc))
		}
		args := []uint16{}
		for k, a := range bsm.Args {
			switch a.Kind {
			case cf.ConstMethodType:
				args = append(args, p.MethodType(in.desc(a.Str)))
			case cf.ConstMethodHandle:
				if l := b.Lambdas[i]; l != nil && k == 1 {
					h, ref := in.copyLambdaMethod(l, a.Handle)
					impl = &h
					args = append(args, ref)
					break
				}
				if k == 1 {
					impl = &cf.Handle{Kind: a.Handle.Kind, Owner: in.cls(a.Handle.Owner), Name: a.Handle.Name, Desc: in.desc(a.Handle.Desc), Iface: a.Handle.Iface}
				}
				args = append(args, handle(a.Handle))
			case cf.ConstInt:
				args = append(args, p.Int(int32(a.Int)))
			case cf.ConstFloat:
				args = append(args, p.Float(float32(a.Float)))
			case cf.ConstLong:
				args = append(args, p.Long(a.Int))
			case cf.ConstDouble:
				args = append(args, p.Double(a.Float))
			case cf.ConstString:
				args = append(args, p.String(a.Str))
			case cf.ConstClass:
				args = append(args, p.Class(in.cls(a.Str)))
			default:
				panic("invokedynamic with a dynamic constant argument") // see inline.Analyze
			}
		}
		site, desc := p.Bootstrap(handle(&bsm.Handle), args...), in.desc(ins.Desc)
		if inline.SerializableSite(bsm) {
			in.serialSite(site, ins.Name, desc, in.desc(bsm.Args[0].Str), impl)
		}
		c.InvokeDynamic(site, ins.Name, desc)
	case op == cf.NEW:
		c.New(in.cls(ins.Class))
	case op == cf.NEWARRAY:
		c.NewArray(byte(ins.Int))
	case op == cf.ANEWARRAY:
		c.ANewArray(ins.Class)
	case op == cf.CHECKCAST:
		c.Checkcast(in.cls(ins.Class))
	case op == cf.INSTANCEOF:
		c.InstanceOf(in.cls(ins.Class))
	case op == cf.MULTIANEWARRAY:
		c.MultiANewArray(ins.Class, int(ins.Int))
	default:
		c.Op(op)
	}
}

// nullChecked reports whether load i is of a parameter that the next
// instructions pass to Intrinsics.checkNotNullParameter, which needs no
// cast: kotlinc's inliner, run with assertions, wants the load right
// before the parameter's name, where it removes the checks of lambdas.
func nullChecked(insns []cf.Insn, i int) bool {
	if i+2 >= len(insns) {
		return false
	}
	name, call := &insns[i+1], &insns[i+2]
	return name.Op == cf.LDC && name.Const == cf.ConstString && call.Op == cf.INVOKESTATIC && call.Owner == intrinsics &&
		(call.Name == "checkNotNullParameter" || call.Name == "checkParameterIsNotNull")
}

// lambdaSlot reports whether a slot holds the parameter of an inlined
// lambda, which the copy never assigns.
func (in *inliner) lambdaSlot(slot int) bool {
	for j := range in.lambdas {
		if in.b.Params[j].Slot == slot {
			return true
		}
	}
	// A local that holds a template's field parameter.
	if pi, ok := in.b.Aliases[slot]; ok && in.lambdas[pi] != nil {
		return true
	}
	return false
}

// toEnd jumps from the return at index i to the end of the copy, unless
// the return is the body's last instruction: the end follows it, but for
// a return in a copy of a finally block.
func (in *inliner) toEnd(i int) {
	if i < len(in.b.Insns)-1 || in.copying {
		in.c.Jump(cf.GOTO, in.end)
		return
	}
	if in.c.LineHere() {
		// kotlinc's inliner makes a return a NOP and a jump to the end,
		// which it drops here; the NOP stays where a line of the body
		// (as the one it marks again after an inlined call) would have
		// no code of its own.
		in.c.Op(cf.NOP)
	}
}

// invoke copies a method call: a private method of the body's class is
// inlined.
func (in *inliner) invoke(i int) {
	b, c := in.b, in.c
	ins := &b.Insns[i]
	if sub := b.Calls[i]; sub != nil {
		in.g.inline(sub, nil)
		return
	}
	if prim := in.compares[i]; prim != "" {
		in.compare(i, prim)
		return
	}
	if l := in.invokes[i]; l != nil {
		g := in.g
		if l.Suspend {
			// A suspend lambda's invoke takes the continuation last, which
			// its inlined body, code of the caller's state machine, doesn't
			// use; kotlinc's keeps it in a local $completion all the same
			// (see inlineLambdaAs).
			if g.noLines == 0 {
				g.refCompletion = true
			} else {
				c.Op(cf.POP)
			}
		}
		// A jump out of the lambda leaves the body's trys around the
		// invoke, whose finally blocks it runs: withLock's unlock().
		fs, _ := b.Finallies(ins.Off)
		n := len(g.tries)
		for k := len(fs) - 1; k >= 0; k-- {
			f := fs[k]
			g.tries = append(g.tries, &tryCtx{loops: len(g.loops), copyFinally: func() { in.copyFinally(f) }})
		}
		line := c.LastLine()
		g.copyDead = append(g.copyDead, in.deadAfter(i))
		if owner := in.owners[l]; owner != nil {
			// A forwarded lambda: the code of that copy's caller.
			saved, savedNoLines, savedLines := g.srcInl, g.noLines, g.lines
			g.srcInl, g.noLines, g.lines = owner.outer, owner.noLines, owner.lines
			g.inlineLambdaAs(l, in.unboxedArgs[i], in.unboxedRet[i])
			g.srcInl, g.noLines, g.lines = saved, savedNoLines, savedLines
		} else {
			g.inlineLambdaAs(l, in.unboxedArgs[i], in.unboxedRet[i])
		}
		g.copyDead = g.copyDead[:len(g.copyDead)-1]
		switch {
		case g.libLine > 0:
			c.LineKept(line) // after the lambda's lines, the body's again, as kotlinc's MethodInliner
		case g.libLine < 0:
			c.LineKept(in.callLine) // an inline-only function's, whose lines are the call's
		}
		g.tries = g.tries[:n]
		return
	}
	owner, d := in.cls(b.Owner(ins.Owner)), in.desc(ins.Desc)
	switch {
	case ins.Op == cf.INVOKEINTERFACE:
		c.InvokeInterface(owner, ins.Name, d)
	case ins.Iface && ins.Op == cf.INVOKESTATIC:
		c.InvokeStaticInterface(owner, ins.Name, d)
	case ins.Iface && ins.Op == cf.INVOKESPECIAL:
		c.InvokeSpecialInterface(owner, ins.Name, d)
	default:
		c.Invoke(ins.Op, owner, ins.Name, d)
	}
}

// copyFinally copies the finally block f of the body, for a jump out of
// its try in an inlined lambda. The copy isn't in the range of the body's
// handlers, and the locals' references have their types at the handler.
// Its jump targets have labels of their own, whose frames the copy's
// edges give: the handler's frames have its exception in a local. The
// block's own handlers protect their copied ranges.
func (in *inliner) copyFinally(f inline.Finally) {
	c := in.c
	if !c.Reachable() {
		return // after a finally block inside it that throws
	}
	if f.Exits && c.Depth() > len(in.prefix) {
		// A block that returns or jumps out of the body's loop takes the
		// stack its exits' labels have: the values above the body's are
		// those of the jump out of the lambda, which drops them anyway.
		c.PopTo(len(in.prefix))
	}
	start := c.Pos()
	exits := map[int]*cf.Label{} // the body's labels that the block jumps to
	for k := f.Start; k < f.End; k++ {
		for _, t := range inline.Targets(&in.b.Insns[k]) {
			if j := in.b.Index[t]; j < f.Start || j >= f.End {
				exits[t] = in.label(t)
			}
		}
	}
	saved, savedLabels, savedFinals, savedCopying := maps.Clone(in.refs), in.labels, in.finals, in.copying
	in.finals, in.copying = nil, true
	clear(in.refs)
	for slot, t := range in.b.Frames[f.Frame].Locals {
		if t.Tag() == cf.VObject || t.Tag() == cf.VNull {
			in.refs[slot] = t
		}
	}
	in.labels = exits
	for k := f.Start; k < f.End; k++ {
		off := in.b.Insns[k].Off
		fr := in.b.Frames[off]
		if fr == nil {
			continue
		}
		in.labels[off] = cf.NewLabel()
		if n := len(fr.Stack); n > 0 && !slices.ContainsFunc(f.Handlers, func(h cf.Handler) bool { return h.Handler == off }) {
			in.labels[off] = cf.NewJoin(typeDesc(fr.Stack[n-1])) // of x in println(if (b) x else y)
		}
	}
	type tryStart struct {
		snap cf.Snapshot
		pos  int
	}
	starts := map[int]tryStart{} // by the handler's index in f.Handlers
	for k := f.Start; k < f.End; k++ {
		off := in.b.Insns[k].Off
		// A range ends before its handler's code, whose label is
		// reachable once the handler is added.
		for i, h := range f.Handlers {
			if s, ok := starts[i]; ok && h.End == off {
				c.Catch(s.snap, [][2]int{{s.pos, c.Pos()}}, in.labels[h.Handler], h.Catch)
				delete(starts, i)
			}
		}
		if in.b.Frames[off] != nil {
			in.place(off)
		}
		for i, h := range f.Handlers {
			if h.Start == off {
				starts[i] = tryStart{c.Snapshot(), c.Pos()}
			}
		}
		if m, ok := in.b.Finals[k]; ok {
			in.finallyMark(m)
		}
		if !in.b.Drop[k] && !in.skip[k] {
			in.insn(k)
		}
	}
	in.refs, in.labels, in.finals, in.copying = saved, savedLabels, savedFinals, savedCopying
	in.gaps.gaps = append(in.gaps.gaps, [2]int{start, c.Pos()})
}

// typeDesc returns the descriptor of a local that can hold a value of a
// verification type.
func typeDesc(t cf.VType) string {
	switch t.Tag() {
	case cf.VInt:
		return "I"
	case cf.VLong:
		return "J"
	case cf.VFloat:
		return "F"
	case cf.VDouble:
		return "D"
	case cf.VObject:
		if c := t.Class(); c[0] == '[' {
			return c
		}
		return "L" + t.Class() + ";"
	}
	return "Ljava/lang/Object;"
}

// refDesc returns the descriptor of a reference type by its internal
// name: an array's is its name.
func refDesc(cls string) string {
	if strings.HasPrefix(cls, "[") {
		return cls
	}
	return "L" + cls + ";"
}

// reifiedClasses returns the classes of call x's type arguments for its
// function's reified type parameters, by name: boxes for primitives.
func (g *gen) reifiedClasses(x *syntax.Call) (map[string]string, map[string]types.Type) {
	if x.Reified == nil || x.Sym == nil {
		return nil, nil
	}
	m := map[string]string{}
	ts := map[string]types.Type{}
	for i, tp := range x.Sym.TypeParams {
		if tp.Reified && i < len(x.Reified) {
			t := g.reify(x.Reified[i])
			ts[tp.Name] = t
			if g.reifiedParam(t) {
				// A reified type parameter of the inline function whose
				// method this is: the copy keeps the markers, with its name.
				name := t.Param().Name
				if t.N {
					name += "?"
				}
				m[tp.Name] = "?" + name
				continue
			}
			m[tp.Name] = types.ClassName(types.Erase(t))
		}
	}
	return m, ts
}

// inlineLambda generates the body of an inlined lambda where the function
// invokes it. The invoke's arguments are on the stack, as Objects; the
// lambda's result is left there, as an Object.
func (g *gen) inlineLambda(l *syntax.Lambda) { g.inlineLambdaAs(l, nil, "") }

// inlineLambdaAs is inlineLambda where the arguments whose prims are set
// are those primitives, the boxes that the body leaves out (see
// inliner.unbox), and where ret, if set, is the primitive that the
// lambda's result is left as, or V for none.
func (g *gen) inlineLambdaAs(l *syntax.Lambda, prims []string, ret string) {
	c := g.code
	refCont := g.refCompletion
	g.refCompletion = false
	if !c.Reachable() {
		return
	}
	scope := c.Scope()
	defer c.EndScope(scope)
	composer, flags := -1, []int(nil)
	if l.Composable {
		composer, flags = g.composeInvoke(l)
	}
	// Each argument, from the last, on the top of the stack, is converted
	// to its parameter's type there and stored in the parameter's local,
	// as kotlinc's copy does: a primitive that the body leaves unboxed as
	// it is.
	if refCont {
		k := c.AllocLocal(types.ContinuationDesc)
		c.Checkcast(continuationName)
		c.Local(cf.ASTORE, k)
		c.NameLocal(k, "$completion")
	}
	params := l.ParamSyms()
	for k := len(params) - 1; k >= 0; k-- {
		p := params[k]
		if size(p.Type) == 0 {
			c.Op(cf.POP) // a Unit parameter, which takes no local
			continue
		}
		if k >= len(prims) || prims[k] == "" {
			g.castErased(types.AnyType.Nullable(), p.Type)
		}
		g.setSlot(p, c.AllocLocal(desc(p.Type)))
		g.named(p)
		if p == l.Recv {
			g.nameLambdaRecv(l)
		}
		if n, ok := strings.CutPrefix(p.Name, "$p"); ok && l.Ref != nil && g.noLines == 0 {
			// A callable reference's parameter, which kotlinc's inlined
			// adapter names p0, p1, ...
			c.NameLocal(g.slot(p), g.ivName("p"+n))
		}
		c.Local(storeOp(p.Type), g.slot(p))
	}
	// The lambda is the caller's code: its calls of inline functions
	// are mapped for their own lines.
	fn, savedLine := g.libFn, g.libLine
	g.libLine = 0
	defer func() { g.libLine = savedLine }()
	defer g.lambdaMarker(fn, l)()
	defer g.inlinedScope(l)()
	// The function's values on the stack, as sum in sum += f(x), go to
	// locals meanwhile: see spillStack.
	spilled, _ := g.spillStack()
	ctx := &inlineLambda{l: l, end: cf.NewJoin("Ljava/lang/Object;"), depth: c.Depth(), tries: len(g.tries)}
	resultDesc := "Ljava/lang/Object;"
	if ret != "" {
		// The result as the body takes it after leaving out its unboxing:
		// the primitive, or none.
		ctx.end, ctx.direct, resultDesc = join(l.Ret), true, retDesc(l.Ret)
	}
	g.inl = append(g.inl, ctx)
	restore := g.composeInlineStart(ctx, composer, flags, g.scope())
	if l.Ret.K == types.Unit {
		g.block(l.Body, types.UnitType, false)
	} else {
		g.block(l.Body, l.Ret, true)
	}
	g.inlinedLambdaEnd(l)
	g.composeInlineEnd(ctx)
	g.inlineResult(ctx)
	restore()
	g.inl = g.inl[:len(g.inl)-1]
	c.Place(ctx.end)
	g.unspill(spilled, resultDesc)
}

// inlinedLambdaEnd marks the end of an inlined lambda's code as kotlinc's
// copy has it: the line of its method's return, the closing brace of a
// lambda that returns Unit or else its last expression's, on a NOP if no
// code would carry it, where kotlinc's inliner leaves the return's NOP.
func (g *gen) inlinedLambdaEnd(l *syntax.Lambda) {
	c := g.code
	if !c.Reachable() || g.noLines > 0 || l.Body == nil {
		return
	}
	if l.Ret.K == types.Unit {
		g.line(l.Body.End)
	} else if n := len(l.Body.Stmts); n > 0 {
		g.line(syntax.StmtPos(l.Body.Stmts[n-1]))
	}
	if c.LineHere() {
		c.Op(cf.NOP)
	}
}

// inlineResult boxes the result of an inlined lambda, of its result type
// (nothing for Unit), as invoke returns it.
func (g *gen) inlineResult(ctx *inlineLambda) {
	if !g.code.Reachable() || ctx.direct {
		return
	}
	if ret := ctx.l.Ret; ret.K == types.Unit {
		g.code.FieldInsn(cf.GETSTATIC, "kotlin/Unit", "INSTANCE", "Lkotlin/Unit;")
	} else {
		g.coerce(ret, types.AnyType.Nullable())
	}
}

// inlineReturn generates return@label from an inlined lambda, which may
// be left from inlined lambdas inside it: the value is computed, the
// finally blocks of the trys in the lambda that it leaves run, and the
// values left on the stack in the lambda are dropped.
func (g *gen) inlineReturn(x *syntax.Jump) {
	c := g.code
	var ctx *inlineLambda
	for _, l := range g.inl {
		if l.l == x.Lambda {
			ctx = l
		}
	}
	if ctx == nil {
		panic("return@" + x.Label + " leaves a lambda that isn't being generated")
	}
	ret := ctx.l.Ret
	g.resultAs(x.X, ret)
	if !c.Reachable() {
		return
	}
	tmp := -1
	if size(ret) > 0 {
		tmp = c.AllocLocal(desc(ret))
		c.Local(storeOp(ret), tmp)
	}
	if x.ToMarker {
		defer g.toMarker(ctx.marker)()
	}
	ended := g.leaveGrouped(ctx.tries, ctx.groups, false)
	c.PopTo(ctx.depth)
	if tmp >= 0 {
		c.Local(loadOp(ret), tmp)
	}
	if !ended {
		g.endGroups(ctx.groups)
	}
	g.inlineResult(ctx)
	c.Jump(cf.GOTO, ctx.end)
}

// copyLambdaMethod makes this class's copy of l, the private method h of
// a library inline function's class that a lambda's call site in its
// body implements the lambda with, and returns its handle, and that
// handle in the class's pool: a private static synthetic method, named as
// the class's own lambdas' methods are, that copies l's body. An
// instance method's copy takes its receiver first, as the call site
// captures it.
func (in *inliner) copyLambdaMethod(l *inline.Body, h *cf.Handle) (cf.Handle, uint16) {
	g := in.g
	name := g.nextLambdaName()
	desc := in.desc(h.Desc)
	if l.This {
		desc = "(L" + in.cls(h.Owner) + ";" + desc[1:]
	}
	lg := &gen{file: g.file, cls: g.cls, owner: g.thisClass(), shared: g.shared, copied: g.copyStack(), prefix: name, lambdaScope: true,
		lam: &lambdaCtx{slots: map[*types.VarSym]int{}}, noLines: g.noLines, lines: g.lines.inLambda(),
		lambdaReified: g.reifiedSubst(), libLine: g.libLine, libFn: g.libFn, reified: in.reified, reifiedTypes: g.reifiedTypes}
	access := uint16(cf.AccPrivate | cf.AccStatic | cf.AccFinal | cf.AccSynthetic)
	if g.inInterface() {
		access &^= cf.AccFinal
	}
	lg.code = g.cls.NewMethod(access, name, desc)
	code := lg.code
	ds := cf.DescParams(desc)
	slots := make([]int, len(ds))
	for k, d := range ds {
		slots[k] = code.AllocLocal(d)
	}
	for k, d := range ds {
		code.Local(loadOpOf(d), slots[k])
	}
	lg.inlineWith(l, nil, nil)
	if code.Reachable() {
		if ret := cf.RetDesc(desc); ret == "V" {
			code.Op(cf.RETURN)
		} else {
			code.Op(cf.KindOf(ret).Return)
		}
	}
	lg.check()
	p := &g.cls.Pool
	ref := cf.Handle{Kind: cf.RefInvokeStatic, Owner: g.cls.Name, Name: name, Desc: desc, Iface: g.inInterface()}
	if ref.Iface {
		return ref, p.MethodHandle(cf.RefInvokeStatic, p.InterfaceMethod(g.cls.Name, name, desc))
	}
	return ref, p.MethodHandle(cf.RefInvokeStatic, p.Method(g.cls.Name, name, desc))
}

// serialSite records the copy of a serializable lambda's call site, of
// bootstrap method bsm, interface method name and type samDesc,
// descriptor desc and implementation method impl, for this class's
// $deserializeLambda$, as kc records its own (see serialsam.go). The
// captured values aren't checked for null when read back: their Kotlin
// types aren't known.
func (in *inliner) serialSite(bsm uint16, name, desc, samDesc string, impl *cf.Handle) {
	g := in.g
	var caps []serialCapture
	for _, d := range cf.DescParams(desc) {
		caps = append(caps, serialCapture{desc: d})
	}
	line := 0
	if in.x != nil {
		line = g.lineOf(in.x.Pos())
	}
	g.addSerialSite(serialSite{iface: className(cf.RetDesc(desc)), samName: name, samDesc: samDesc,
		impl: impl.Name, implDesc: impl.Desc, implClass: impl.Owner, implKind: impl.Kind,
		captures: caps, bsm: bsm, line: line})
}
