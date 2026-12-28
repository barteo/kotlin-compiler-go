package codegen

import (
	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Arrays: the array classes' members, their constructors and factories,
// vararg arrays and the spread operator, and loops over arrays.

// className returns the class a descriptor names, as instructions take
// it: an internal name, or an array's descriptor.
func className(d string) string {
	if d[0] == 'L' {
		return d[1 : len(d)-1]
	}
	return d
}

// newArray creates an array with descriptor d; the length is on the stack.
// newArrayOf creates an array of descriptor d whose elements have type
// elem: one of a reified type parameter is marked for its copies.
func (g *gen) newArrayOf(d string, elem types.Type) {
	if g.reifiedParam(elem) && d[1] != '[' {
		g.reifiedMarker(elem, reifiedNewArray)
	}
	g.newArray(d)
}

func (g *gen) newArray(d string) {
	comp := d[1:]
	if k := cf.KindOf(comp); k.NewArray != 0 {
		g.code.NewArray(k.NewArray)
		return
	}
	g.code.ANewArray(className(comp))
}

// elemLoad and elemStore load and store an element of an array with
// descriptor d; the array and the index, and for a store the value, are
// on the stack.
func (g *gen) elemLoad(d string)  { g.code.Op(cf.KindOf(d[1:]).ALoad) }
func (g *gen) elemStore(d string) { g.code.Op(cf.KindOf(d[1:]).AStore) }

// arrayMemberType returns the type of the value an array member leaves
// on the stack, for an array of type rt.
func arrayMemberType(b types.Builtin, rt types.Type) types.Type {
	switch b {
	case types.ArrayGet:
		return types.StoredElem(rt)
	case types.ArraySet:
		return types.UnitType
	}
	return rt
}

// arrayMember emits a member of an array of type rt, which is on the
// stack: get, set or clone.
func (g *gen) arrayMember(x *syntax.Call, rt types.Type) {
	d := desc(rt)
	switch x.Builtin {
	case types.ArrayGet:
		g.exprAs(x.Args[0], types.IntType)
		g.elemLoad(d)
	case types.ArraySet:
		g.exprAs(x.Args[0], types.IntType)
		g.exprAs(x.Args[1], types.StoredElem(rt))
		g.elemStore(d)
	case types.ArrayClone:
		g.code.Invoke(cf.INVOKEVIRTUAL, d, "clone", "()Ljava/lang/Object;")
		g.code.Checkcast(d)
	}
}

// arrayFactory generates a call that creates an array of type x.T:
// IntArray(n), Array(n) { init }, arrayOf(...) and the like.
func (g *gen) arrayFactory(x *syntax.Call) {
	t := g.reify(x.T.NonNull())
	d := desc(t)
	switch x.Builtin {
	case types.ArrayLiteral:
		g.varargs(x.Args, d, d, types.StoredElem(t))
	case types.ArrayNew:
		g.exprAs(x.Args[0], types.IntType)
		g.newArrayOf(d, types.ArrayElem(t))
	case types.ArrayInit:
		size, init := arrayInitArgs(x)
		if l, ok := init.(*syntax.Lambda); ok && (l.Inline || g.usesInlined(l)) {
			g.arrayInitInlined(size, l, t)
			return
		}
		if l, _ := g.forwarded(init); l != nil {
			g.arrayInitForwarded(size, init, l, t)
			return
		}
		// The init function is called with each index in turn. The
		// arguments are evaluated in their order: Array(init = f(),
		// size = n()) calls f first.
		ft := x.Sym.Params[1].Type
		n := g.code.AllocLocal("I")
		fn := g.code.AllocLocal(desc(ft))
		sizeFirst := size == x.Args[0]
		if !sizeFirst {
			g.exprAs(init, ft)
			g.code.Local(cf.ASTORE, fn)
		}
		g.exprAs(size, types.IntType)
		g.code.Local(cf.ISTORE, n)
		if sizeFirst {
			g.exprAs(init, ft)
			g.code.Local(cf.ASTORE, fn)
		}
		g.code.Local(cf.ILOAD, n)
		g.newArrayOf(d, types.ArrayElem(t))
		arr := g.code.AllocLocal(d)
		g.code.Local(cf.ASTORE, arr)
		g.indexLoop(n, func(i int) {
			g.code.Local(cf.ALOAD, arr)
			g.code.Local(cf.ILOAD, i)
			g.code.Local(cf.ALOAD, fn)
			g.code.Local(cf.ILOAD, i)
			g.box(types.IntType)
			g.code.InvokeInterface(ft.C.Name, "invoke", "(Ljava/lang/Object;)Ljava/lang/Object;")
			g.castErased(types.AnyType.Nullable(), types.StoredElem(t))
			g.elemStore(d)
		}, nil)
		g.code.Local(cf.ALOAD, arr)
	}
}

// arrayInitArgs returns the size and init arguments of x, a call of an
// array class's constructor Array(size, init), which named arguments
// may pass in the other order: Array(init = { it }, size = 3).
func arrayInitArgs(x *syntax.Call) (size, init syntax.Expr) {
	if len(x.ArgMap) == 2 && x.ArgMap[0] == 1 {
		return x.Args[1], x.Args[0]
	}
	return x.Args[0], x.Args[1]
}

// usesInlined reports whether lambda l, in a copy of an inline function,
// uses one of the copy's inlined lambda parameters, which has no object
// for l to capture.
func (g *gen) usesInlined(l *syntax.Lambda) bool {
	if len(g.srcInl) == 0 {
		return false
	}
	found := false
	syntax.Inspect(l.Body, func(n any) bool {
		if id, ok := n.(*syntax.Ident); ok && id.Sym != nil {
			for _, ctx := range g.srcInl {
				if ctx.lambdas[id.Sym] != nil {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// arrayInitInlined generates Array(n) { init } of type t with init's body
// inlined into the loop, as kotlinc's Array constructor, an inline
// function, is: init uses an inlined lambda parameter of the copy of an
// inline function it is in, as Array(1) { i -> x(i) } in
// inline fun <reified T> f(x: (Int) -> T).
func (g *gen) arrayInitInlined(size syntax.Expr, l *syntax.Lambda, t types.Type) {
	d := desc(t)
	elem := types.StoredElem(t)
	g.exprAs(size, types.IntType)
	n := g.code.AllocLocal("I")
	g.code.Local(cf.ISTORE, n)
	g.refReceiver(l) // a bound reference's, once, after the size
	g.code.Local(cf.ILOAD, n)
	g.newArrayOf(d, types.ArrayElem(t))
	arr := g.code.AllocLocal(d)
	g.code.Local(cf.ASTORE, arr)
	g.indexLoop(n, func(i int) {
		// The index, unboxed, and the lambda's result as its own type, as
		// kotlinc's inlined constructor has them.
		g.code.Local(cf.ILOAD, i)
		// Its return@label is then an inlined lambda's. The copies of
		// inline functions hold inlineMu, which guards l (see lockInline).
		saved := l.Inline
		l.Inline = true
		if r := l.Ret; r.K != types.Unit && r.K != types.Nothing && r.K != types.Invalid {
			g.inlineLambdaAs(l, []string{"I"}, retDesc(r))
			g.coerce(r, elem)
		} else {
			g.box(types.IntType)
			g.inlineLambda(l)
			g.castErased(types.AnyType.Nullable(), elem)
		}
		l.Inline = saved
		v := g.code.AllocLocal(desc(elem))
		g.code.Local(storeOp(elem), v)
		g.code.Local(cf.ALOAD, arr)
		g.code.Local(cf.ILOAD, i)
		g.code.Local(loadOp(elem), v)
		g.elemStore(d)
	}, nil)
	g.code.Local(cf.ALOAD, arr)
}

// arrayInitForwarded generates Array(n, init) of type t, in a copy of an
// inline function, where init is one of the copy's inlined lambda
// parameters, l: l is inlined into the loop as init(i) would inline it,
// as kotlinc's Array constructor, an inline function, does.
func (g *gen) arrayInitForwarded(size, init syntax.Expr, l *syntax.Lambda, t types.Type) {
	d := desc(t)
	elem := types.StoredElem(t)
	ctx := g.srcInl[len(g.srcInl)-1]
	g.exprAs(size, types.IntType)
	n := g.code.AllocLocal("I")
	g.code.Local(cf.ISTORE, n)
	g.code.Local(cf.ILOAD, n)
	g.newArrayOf(d, types.ArrayElem(t))
	arr := g.code.AllocLocal(d)
	g.code.Local(cf.ASTORE, arr)
	g.indexLoop(n, func(i int) {
		iv := &types.VarSym{Name: "i", Type: types.IntType, Kind: types.Local}
		g.setSlot(iv, i)
		arg := &syntax.Ident{Name: iv.Name, Sym: iv}
		arg.P, arg.T = init.Pos(), types.IntType
		call := &syntax.Call{Fun: unconverted(init), Args: []syntax.Expr{arg}, Invoke: true}
		call.P, call.T = init.Pos(), elem
		g.invokeInlined(call, l, ctx)
		v := g.code.AllocLocal(desc(elem))
		g.code.Local(storeOp(elem), v)
		g.code.Local(cf.ALOAD, arr)
		g.code.Local(cf.ILOAD, i)
		g.code.Local(loadOp(elem), v)
		g.elemStore(d)
	}, nil)
	g.code.Local(cf.ALOAD, arr)
}

// enumIntrinsic generates enumValues<T>() as T.values() and
// enumValueOf<T>(name) as T.valueOf(name), with T known in the copy of an
// inline function. In the function's own body, T isn't known, and the
// call throws, as with kotlinc.
func (g *gen) enumIntrinsic(x *syntax.Call) {
	e := g.reify(x.T.NonNull())
	if x.Builtin == types.EnumValues {
		e = types.ArrayElem(e)
	}
	if g.reifiedParam(e) {
		// kotlinc's placeholders, which copies replace, exactly: an empty
		// array of enums for values, and Enum.valueOf(null, name), with
		// the name in a local.
		if x.Builtin == types.EnumValues {
			g.reifiedMarker(e, reifiedEnum)
			g.code.Iconst(0)
			g.code.ANewArray("java/lang/Enum")
			return
		}
		g.exprAs(x.Args[0], types.StringType)
		name := g.code.AllocLocal("Ljava/lang/String;")
		g.code.Local(cf.ASTORE, name)
		g.reifiedMarker(e, reifiedEnum)
		g.code.Op(cf.ACONST_NULL)
		g.code.Local(cf.ALOAD, name)
		g.code.Invoke(cf.INVOKESTATIC, "java/lang/Enum", "valueOf", "(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/Enum;")
		return
	}
	if e.K != types.Class {
		const exc = "java/lang/UnsupportedOperationException"
		g.code.New(exc)
		g.code.Op(cf.DUP)
		g.code.Sconst("This function has a reified type parameter and thus can only be inlined at compilation time, not called directly.")
		g.code.Invoke(cf.INVOKESPECIAL, exc, "<init>", "(Ljava/lang/String;)V")
		g.code.Op(cf.ATHROW)
		return
	}
	cls := e.C.Name
	if x.Builtin == types.EnumValues {
		g.code.Invoke(cf.INVOKESTATIC, cls, "values", "()[L"+cls+";")
		return
	}
	g.exprAs(x.Args[0], types.StringType)
	g.code.Invoke(cf.INVOKESTATIC, cls, "valueOf", "(Ljava/lang/String;)L"+cls+";")
}

// indexLoop generates a loop of index i from 0 to the int in local n,
// exclusive, with body. If labels isn't nil, the body may break and
// continue: labels receives the loop's labels. The stack is moved to
// locals around it, as for a loop statement (see spillStack).
func (g *gen) indexLoop(n int, body func(i int), labels func(brk, cont *cf.Label)) {
	spilled, _ := g.spillStack()
	defer g.unspill(spilled, "V")
	i := g.code.AllocLocal("I")
	g.code.Iconst(0)
	g.code.Local(cf.ISTORE, i)
	top, cont, exit := cf.NewLabel(), cf.NewLabel(), cf.NewLabel()
	g.code.Place(top)
	g.code.Local(cf.ILOAD, i)
	g.code.Local(cf.ILOAD, n)
	g.code.Jump(cf.IF_ICMPGE, exit)
	if labels != nil {
		labels(exit, cont)
	}
	body(i)
	g.code.Place(cont)
	g.code.Iinc(i, 1)
	g.code.Jump(cf.GOTO, top)
	g.code.Place(exit)
}

// forArray generates a loop over an array's elements: by index, as
// kotlinc does.
func (g *gen) forArray(s *syntax.For) {
	rt := s.Range.Type().NonNull()
	d := desc(rt)
	g.expr(s.Range)
	arr := g.code.AllocLocal(d)
	g.code.Local(cf.ASTORE, arr)
	n := g.code.AllocLocal("I")
	g.code.Local(cf.ALOAD, arr)
	g.code.Op(cf.ARRAYLENGTH)
	g.code.Local(cf.ISTORE, n)
	g.setSlot(s.Sym, g.code.AllocLocal(desc(s.Sym.Type)))
	g.named(s.Sym)
	g.indexLoop(n, func(i int) {
		g.line(s.P)
		g.code.Local(cf.ALOAD, arr)
		g.code.Local(cf.ILOAD, i)
		g.elemLoad(d)
		g.coerce(types.StoredElem(rt), s.Sym.Type)
		g.storeLoopVar(s.Sym)
		g.loopBody(func() { g.block(s.Body, types.UnitType, false) })
	}, func(brk, cont *cf.Label) {
		g.pushLoop(s, brk, cont)
	})
}

// forString generates a loop over a String's chars: by index, with
// charAt, as kotlinc does.
func (g *gen) forString(s *syntax.For) {
	g.expr(s.Range)
	str := g.code.AllocLocal("Ljava/lang/String;")
	g.code.Local(cf.ASTORE, str)
	n := g.code.AllocLocal("I")
	g.code.Local(cf.ALOAD, str)
	g.code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "length", "()I")
	g.code.Local(cf.ISTORE, n)
	g.setSlot(s.Sym, g.code.AllocLocal(desc(s.Sym.Type)))
	g.named(s.Sym)
	g.indexLoop(n, func(i int) {
		g.line(s.P)
		g.code.Local(cf.ALOAD, str)
		g.code.Local(cf.ILOAD, i)
		g.code.Invoke(cf.INVOKEVIRTUAL, "java/lang/String", "charAt", "(I)C")
		g.code.Local(storeOp(s.Sym.Type), g.slot(s.Sym))
		g.loopBody(func() { g.block(s.Body, types.UnitType, false) })
	}, func(brk, cont *cf.Label) {
		g.pushLoop(s, brk, cont)
	})
}

// indexLvalue reads and writes an element of an array, a[i], for
// compound assignment: the array and the index are pushed once.
func (g *gen) indexLvalue(x *syntax.Index) lvalue {
	rt := x.X.Type().NonNull()
	d, elem, t := desc(rt), types.StoredElem(rt), x.Call.T
	return lvalue{t: t, recv: 2,
		prepare: func() {
			g.expr(x.X)
			g.exprAs(x.Args[0], types.IntType)
		},
		load: func() {
			g.elemLoad(d)
			g.coerce(elem, t)
		},
		store: func() {
			g.coerce(t, elem)
			g.elemStore(d)
		}}
}

// varargs creates the array with descriptor d for a vararg parameter
// from the arguments passed to it, whose elements have type elem. A
// spread argument passes the elements of an array: as kotlinc's, a lone
// one is copied with Arrays.copyOf, since the callee may change its
// array, unless the array is new (arrayOf, IntArray(n) and the like), and
// several parts are gathered by a SpreadBuilder, or IntSpreadBuilder and
// the others for primitive arrays (without the standard library, see
// spreadCopied).
func (g *gen) varargs(args []syntax.Expr, d, param string, elem types.Type) {
	spreads := 0
	for _, a := range args {
		if _, ok := a.(*syntax.Spread); ok {
			spreads++
		}
	}
	switch {
	case spreads == 0:
		g.code.Iconst(int32(len(args)))
		g.newArrayOf(d, elem)
		for k, a := range args {
			g.code.Op(cf.DUP)
			g.code.Iconst(int32(k))
			g.exprAs(a, elem)
			g.elemStore(d)
		}
		return
	case len(args) == 1:
		x := args[0].(*syntax.Spread).X
		g.expr(x)
		if freshArray(x) {
			return
		}
		g.code.Op(cf.DUP)
		g.code.Op(cf.ARRAYLENGTH)
		if len(d) == 2 {
			g.code.Invoke(cf.INVOKESTATIC, "java/util/Arrays", "copyOf", "("+d+"I)"+d)
			return
		}
		g.code.Invoke(cf.INVOKESTATIC, "java/util/Arrays", "copyOf", "([Ljava/lang/Object;I)[Ljava/lang/Object;")
		if param != "[Ljava/lang/Object;" {
			g.code.Checkcast(param)
		}
		return
	}
	if !g.shared.opts.Stdlib {
		g.spreadCopied(args, spreads, d, elem)
		return
	}
	builder, addDesc := "kotlin/jvm/internal/SpreadBuilder", "(Ljava/lang/Object;)V"
	if len(d) == 2 {
		builder = "kotlin/jvm/internal/" + spreadBuilders[d[1]] + "SpreadBuilder"
		addDesc = "(" + d[1:] + ")V"
	}
	g.code.New(builder)
	g.code.Op(cf.DUP)
	g.code.Iconst(int32(len(args)))
	g.code.Invoke(cf.INVOKESPECIAL, builder, "<init>", "(I)V")
	sb := g.code.AllocLocal("L" + builder + ";")
	g.code.Local(cf.ASTORE, sb)
	for _, a := range args {
		g.code.Local(cf.ALOAD, sb)
		if s, ok := a.(*syntax.Spread); ok {
			g.expr(s.X)
			g.code.Invoke(cf.INVOKEVIRTUAL, builder, "addSpread", "(Ljava/lang/Object;)V")
			continue
		}
		g.exprAs(a, elem)
		g.code.Invoke(cf.INVOKEVIRTUAL, builder, "add", addDesc)
	}
	g.code.Local(cf.ALOAD, sb)
	if len(d) == 2 {
		g.code.Invoke(cf.INVOKEVIRTUAL, builder, "toArray", "()"+d)
		return
	}
	g.code.Local(cf.ALOAD, sb)
	g.code.Invoke(cf.INVOKEVIRTUAL, builder, "size", "()I")
	g.newArrayOf(d, elem)
	g.code.Invoke(cf.INVOKEVIRTUAL, builder, "toArray", "([Ljava/lang/Object;)[Ljava/lang/Object;")
	if param != "[Ljava/lang/Object;" {
		g.code.Checkcast(param)
	}
}

// spreadCopied creates the array of descriptor d from args, of which
// spreads are spread arrays, without the standard library's
// SpreadBuilder: the parts are copied into a new array of their total
// length with System.arraycopy.
func (g *gen) spreadCopied(args []syntax.Expr, spreads int, d string, elem types.Type) {
	// The parts are evaluated in order, into locals, before the array of
	// their total length is created.
	slots := make([]int, len(args))
	for k, a := range args {
		if s, ok := a.(*syntax.Spread); ok {
			sd := desc(s.X.Type().NonNull())
			g.expr(s.X)
			slots[k] = g.code.AllocLocal(sd)
			g.code.Local(cf.ASTORE, slots[k])
			continue
		}
		g.exprAs(a, elem)
		slots[k] = g.code.AllocLocal(desc(elem))
		g.code.Local(storeOp(elem), slots[k])
	}
	g.code.Iconst(int32(len(args) - spreads))
	for k, a := range args {
		if _, ok := a.(*syntax.Spread); ok {
			g.code.Local(cf.ALOAD, slots[k])
			g.code.Op(cf.ARRAYLENGTH)
			g.code.Op(cf.IADD)
		}
	}
	g.newArrayOf(d, elem)
	arr := g.code.AllocLocal(d)
	g.code.Local(cf.ASTORE, arr)
	pos := g.code.AllocLocal("I")
	g.code.Iconst(0)
	g.code.Local(cf.ISTORE, pos)
	for k, a := range args {
		if _, ok := a.(*syntax.Spread); !ok {
			g.code.Local(cf.ALOAD, arr)
			g.code.Local(cf.ILOAD, pos)
			g.code.Local(loadOp(elem), slots[k])
			g.elemStore(d)
			g.code.Iinc(pos, 1)
			continue
		}
		// System.arraycopy(part, 0, arr, pos, part.length)
		g.code.Local(cf.ALOAD, slots[k])
		g.code.Iconst(0)
		g.code.Local(cf.ALOAD, arr)
		g.code.Local(cf.ILOAD, pos)
		g.code.Local(cf.ALOAD, slots[k])
		g.code.Op(cf.ARRAYLENGTH)
		g.code.Invoke(cf.INVOKESTATIC, "java/lang/System", "arraycopy", "(Ljava/lang/Object;ILjava/lang/Object;II)V")
		g.code.Local(cf.ILOAD, pos)
		g.code.Local(cf.ALOAD, slots[k])
		g.code.Op(cf.ARRAYLENGTH)
		g.code.Op(cf.IADD)
		g.code.Local(cf.ISTORE, pos)
	}
	g.code.Local(cf.ALOAD, arr)
}

// spreadBuilders are the prefixes of kotlin.jvm.internal's builders of
// primitive arrays, by the element's descriptor.
var spreadBuilders = map[byte]string{
	'Z': "Boolean", 'B': "Byte", 'C': "Char", 'S': "Short",
	'I': "Int", 'J': "Long", 'F': "Float", 'D': "Double",
}

// freshArray reports whether x creates a new array, which a spread
// passes on without a copy, as kotlinc's: arrayOf(...), intArrayOf(...),
// arrayOfNulls(n), IntArray(n) and Array(n) { ... }, but not emptyArray().
func freshArray(x syntax.Expr) bool {
	c, ok := x.(*syntax.Call)
	if !ok {
		return false
	}
	switch c.Builtin {
	case types.ArrayNew, types.ArrayInit:
		return true
	case types.ArrayLiteral:
		return c.Sym == nil || c.Sym.Name != "emptyArray"
	}
	return false
}

// toTypedArray converts the collection on the stack to an array of type
// t, as Collection<T>.toTypedArray() does: toArray(new T[0]).
func (g *gen) toTypedArray(t types.Type) {
	t = g.reify(t)
	d := desc(t.NonNull())
	g.code.Iconst(0)
	g.newArrayOf(d, types.ArrayElem(t))
	g.code.InvokeInterface("java/util/Collection", "toArray", "([Ljava/lang/Object;)[Ljava/lang/Object;")
	g.code.Checkcast(d)
}
