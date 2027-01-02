package codegen

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Lambdas.
//
// Each lambda's body becomes a private static method of the class being
// generated, named after the function it appears in (main$lambda$0, and
// main$lambda$0$0 for a lambda inside that one, inlined or not), as
// kotlinc names them (see lambdanames.go).
// The method takes the enclosing object if the lambda uses it, then the
// captured variables, then the parameters of its function type's
// interface (or, when SAM-converted, of the Java interface's method), with
// that method's erased types. An invokedynamic call site creates the
// lambda object through LambdaMetafactory, passing the captured values.
//
// A captured var lives in a kotlin.jvm.internal.Ref (see refbox.go), so
// the lambda and the enclosing function see each other's assignments.

// metafactory is the bootstrap method of lambda call sites.
const metafactory = "(Ljava/lang/invoke/MethodHandles$Lookup;Ljava/lang/String;Ljava/lang/invoke/MethodType;" +
	"Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodHandle;Ljava/lang/invoke/MethodType;)Ljava/lang/invoke/CallSite;"

// lambdaCtx describes the lambda whose method is being generated.
type lambdaCtx struct {
	slots map[*types.VarSym]int // captured variables
	this  int                   // slot of the enclosing object, if it is captured
	// objThis is set on the method of an object's lambda, which doesn't
	// capture the object: its this is the object's instance.
	objThis bool
	out     types.Type // the method's erased result type
	unit    bool       // a Unit result is kotlin.Unit, not null
	fun     bool       // a local function's method: return is a plain return
	// valueThis is set where this, captured, is a value class's
	// underlying value (see valueFrame).
	valueThis bool
	class     bool // the method of a lambda's class: see lambdaClass
	// private is set with class on the method of a lambda's class that
	// isn't in the code of an inline function that other modules copy:
	// its code is generated as publicInline's, which calls private
	// members through accessors, but its classes aren't public ABI.
	private bool
}

// frameDesc is the start of the descriptor of the method of a lambda or
// a local function: the enclosing object if it uses this, then the
// captured variables.
func (g *gen) frameDesc(x *syntax.Lambda) string { return g.frameDescIn(x, false) }

// allocFrame allocates the locals of a lambda's or local function's
// method that frameDesc describes, and records them in lc.
func (g *gen) allocFrame(x *syntax.Lambda, lc *lambdaCtx) { g.allocFrameIn(x, lc, false) }

// loadFrame pushes the values that frameDesc describes.
func (g *gen) loadFrame(x *syntax.Lambda) { g.loadFrameIn(x, false) }

// thisAt returns where the frame of lambda x has the enclosing object,
// among its captures, or -1 if it has none: first, or for the method of
// a lambda created with invokedynamic, indy, where it first uses it, as
// kotlinc's, which doesn't capture an object's (see objectFrame).
func (g *gen) thisAt(x *syntax.Lambda, indy bool) int {
	switch {
	case !x.This || indy && g.objectFrame() || g.shared.objLambdas[x]:
		return -1
	case indy || g.valueFrame():
		return min(x.ThisAt, len(x.Captures))
	}
	return 0
}

// valueFrame reports whether the enclosing object of the code being
// generated is a value class's, whose lambdas and local functions
// capture its underlying value, as kotlinc's capture the $this of its
// static member, where they first use it, as another variable ($arg0 of
// a class: see thisField).
func (g *gen) valueFrame() bool {
	c := g.thisClass()
	return c != nil && c.Value && c.Underlying != nil
}

// frameThisDesc returns the descriptor of the enclosing object in the
// frame of a lambda or a local function: a value class's underlying
// value (see valueFrame).
func (g *gen) frameThisDesc() string {
	if g.valueFrame() {
		return desc(g.thisClass().Underlying.Type)
	}
	return "L" + g.thisClass().Name + ";"
}

// thisField returns the name of the field of a lambda's class that keeps
// the enclosing object: $arg0 for a value class's value, as kotlinc's.
func (g *gen) thisField() string {
	if g.valueFrame() {
		return "$arg0"
	}
	return "this$0"
}

// objectFrame reports whether the lambdas of the code being generated
// are in an object's or a companion's code, whose methods created with
// invokedynamic read the object's instance rather than capture it, as
// kotlinc's.
func (g *gen) objectFrame() bool {
	c := g.thisClass()
	return c != nil && c.Object && !c.Anonymous && g.copyThis == nil
}

// eachFrame calls this for the enclosing object, at its place (see
// thisAt), and capture for each captured variable, in frame order.
func (g *gen) eachFrame(x *syntax.Lambda, indy bool, this func(), capture func(*types.VarSym)) {
	at := g.thisAt(x, indy)
	for i, v := range x.Captures {
		if i == at {
			this()
		}
		capture(v)
	}
	if at >= 0 && at == len(x.Captures) {
		this()
	}
}

// frameDescIn is frameDesc, for the method of a lambda created with
// invokedynamic if indy is set.
func (g *gen) frameDescIn(x *syntax.Lambda, indy bool) string {
	d := ""
	g.eachFrame(x, indy, func() { d += g.frameThisDesc() }, func(v *types.VarSym) { d += storageDesc(v) })
	return d
}

// allocFrameIn is allocFrame, for the method of a lambda created with
// invokedynamic if indy is set.
func (g *gen) allocFrameIn(x *syntax.Lambda, lc *lambdaCtx, indy bool) {
	if x.This && g.thisAt(x, indy) < 0 {
		lc.objThis = true
	}
	lc.valueThis = g.valueFrame()
	g.eachFrame(x, indy, func() { lc.this = g.code.AllocLocal(g.frameThisDesc()) }, func(v *types.VarSym) { lc.slots[v] = g.code.AllocLocal(storageDesc(v)) })
}

// loadFrameIn is loadFrame, for the method of a lambda created with
// invokedynamic if indy is set.
func (g *gen) loadFrameIn(x *syntax.Lambda, indy bool) {
	g.eachFrame(x, indy, func() {
		g.loadThis()
		if g.thisClass().Value && !g.valueFrame() {
			g.boxValue(g.thisClass().This())
		}
	}, g.loadStorage)
}

// FunctionInterface generates the interface for function types with n
// parameters: one erased invoke method, as in kotlin.jvm.functions.
func FunctionInterface(n int) Output {
	name := types.KcFunctions.Class(n).Name
	c := cf.NewClass(cf.AccPublic|cf.AccInterface|cf.AccAbstract, name, "java/lang/Object")
	c.AddAbstractMethod(cf.AccPublic|cf.AccAbstract, "invoke", "("+strings.Repeat("Ljava/lang/Object;", n)+")Ljava/lang/Object;")
	return Output{Name: name, Bytes: c.Bytes()}
}

// spreadArgs copies the arguments of FunctionN's invoke, the array in
// local args, to the n locals slots, throwing an IllegalArgumentException
// if there aren't n of them, as kotlinc's bridges do.
func spreadArgs(code *cf.Code, args int, slots []int) {
	n := len(slots)
	ok := cf.NewLabel()
	code.Local(cf.ALOAD, args)
	code.Op(cf.ARRAYLENGTH)
	code.Iconst(int32(n))
	code.Jump(cf.IF_ICMPEQ, ok)
	code.New("java/lang/IllegalArgumentException")
	code.Op(cf.DUP)
	code.Sconst("Expected " + strconv.Itoa(n) + " arguments")
	code.Invoke(cf.INVOKESPECIAL, "java/lang/IllegalArgumentException", "<init>", "(Ljava/lang/String;)V")
	code.Op(cf.ATHROW)
	code.Place(ok)
	for i, slot := range slots {
		code.Local(cf.ALOAD, args)
		code.Iconst(int32(i))
		code.Op(cf.AALOAD)
		code.Local(cf.ASTORE, slot)
	}
}

// argArray pushes the arguments of a call of FunctionN's invoke, which
// takes them in an array: a suspend function type's continuation last.
func (g *gen) argArray(x *syntax.Call, f *types.FunSym) {
	n := len(x.Args)
	if f.Suspend {
		n++
	}
	g.code.Iconst(int32(n))
	g.code.ANewArray("java/lang/Object")
	for i, a := range x.Args {
		g.code.Op(cf.DUP)
		g.code.Iconst(int32(i))
		g.argAs(a, f.Params[i].Type)
		g.code.Op(cf.AASTORE)
	}
	point := false
	if f.Suspend {
		g.code.Op(cf.DUP)
		g.code.Iconst(int32(len(x.Args)))
		if sm := g.sm; sm != nil && len(sm.points) > 0 && sm.points[len(sm.points)-1].call == x {
			sm.points[len(sm.points)-1].noWrap = true
		}
		point = g.passesContinuation(x) // which marks the call's line
		g.code.Op(cf.AASTORE)
	}
	if !point {
		g.line(x.Pos()) // the call, after arguments on other lines
	}
}

// varArity reports whether lambda x implements FunctionN, which
// LambdaMetafactory can't: its arity comes from kotlin.jvm.internal.Lambda.
func varArity(x *syntax.Lambda) bool {
	return x.SAM == nil && x.KProp == nil && x.T.K == types.Class && x.T.C.VarArity()
}

// storageDesc is the descriptor of the local holding v: a Ref (or an
// array) for a captured var (see boxDesc).
func storageDesc(v *types.VarSym) string {
	if v.Boxed() {
		return boxDesc(v)
	}
	return desc(v.Type)
}

// lamCaptures reports whether the lambda whose method is being generated
// captures v.
func (g *gen) lamCaptures(v *types.VarSym) bool {
	if g.lam == nil {
		return false
	}
	_, ok := g.lam.slots[v]
	return ok
}

// classCaptures reports whether the local or anonymous class whose method
// is being generated captures v, which loadCaptures copied to a local.
func (g *gen) classCaptures(v *types.VarSym) bool {
	if g.owner == nil {
		return false
	}
	cd, ok := g.owner.Decl.(*syntax.ClassDecl)
	return ok && slices.Contains(cd.Captures, v)
}

// loadStorage pushes what holds v: its value, or its array if boxed.
func (g *gen) loadStorage(v *types.VarSym) {
	if v == g.liftOuter && v != nil {
		g.loadThis() // in an argument that an object's creation evaluates
		return
	}
	if v.OuterOf != nil && !g.lamCaptures(v) && !g.classCaptures(v) {
		g.loadStorage(v.OuterOf)
		g.code.FieldInsn(cf.GETFIELD, v.OuterCls.Name, "this$0", desc(v.OuterCls.Outer.This()))
		return
	}
	if p := g.fieldParams[v]; p != nil && g.lam == nil {
		// A primary constructor's parameter in the serialization
		// plugin's synthetic constructor: its property's field.
		g.code.Local(cf.ALOAD, 0)
		g.code.FieldInsn(cf.GETFIELD, p.Owner.Name, p.FieldName(), desc(p.Type))
		return
	}
	if p, ok := g.webPrim(v); ok {
		g.loadWebBoxed(v, p) // see srcWeb
		return
	}
	slot := g.slot(v)
	if g.lam != nil {
		if s, ok := g.lam.slots[v]; ok {
			slot = s
		}
	}
	if v.Boxed() {
		g.code.Local(cf.ALOAD, slot)
		return
	}
	g.code.Local(loadOp(v.Type), slot)
}

// loadThis pushes the object whose members are being generated: this, or
// in a lambda, the enclosing object.
func (g *gen) loadThis() {
	switch n := len(g.srcInl); {
	case n > 0 && g.srcInl[n-1].self >= 0:
		// The receiver of a copy of an inline member: a value class's
		// underlying value.
		inl := g.srcInl[n-1]
		g.code.Local(loadOp(selfType(inl.d.Sym.Owner)), inl.self)
	case g.copyThis != nil:
		// A copied lambda's, in a nested lambda's or object's code.
		g.loadStorage(g.copyThis)
	case g.lam != nil && g.lam.objThis:
		g.objectRef(g.owner) // an object's lambda's: the object's instance
	case g.lam != nil && g.lam.valueThis:
		g.code.Local(loadOp(g.owner.Underlying.Type), g.lam.this)
	case g.lam != nil:
		g.code.Local(cf.ALOAD, g.lam.this)
		if g.owner != nil && g.owner.Value {
			// A class regenerated from an inline function's keeps a value
			// class's this boxed (see regenInsn).
			g.code.Invoke(cf.INVOKEVIRTUAL, g.owner.Name, "unbox-impl", "()"+desc(g.owner.Underlying.Type))
		}
	case g.objThis:
		g.objectRef(g.owner) // in static code: the object's instance
	case g.valueThis:
		g.code.Local(loadOp(g.owner.Underlying.Type), g.valueSelf)
	default:
		g.code.Local(cf.ALOAD, g.self)
	}
}

// inInterface reports whether the code being generated is in an
// interface's class file, where lambdas' and local functions' methods are
// interface methods: not in its DefaultImpls class. The initializers of a
// companion's @JvmField properties are, which the interface's static
// initializer runs.
func (g *gen) inInterface() bool {
	return g.cls.Access&cf.AccInterface != 0
}

// thisClass returns the class of this: the class of an inline member
// whose copy is being generated, or else the class being generated.
func (g *gen) thisClass() *types.ClassSym {
	if n := len(g.srcInl); n > 0 && g.srcInl[n-1].self >= 0 {
		return g.srcInl[n-1].d.Sym.Owner
	}
	if g.copyThis != nil {
		return g.copyThis.Type.C
	}
	return g.owner
}

// lambdaReturn returns value (nil: none) from a lambda's method.
func (g *gen) lambdaReturn(value syntax.Expr) {
	g.lambdaValue(value)
	g.lambdaFinish()
}

// lambdaValue pushes a lambda's result, of its result type: nothing for
// Unit.
func (g *gen) lambdaValue(value syntax.Expr) {
	g.resultAs(value, g.retType)
}

// resultAs pushes a lambda's result, value, as type t: a bare return@label
// returns Unit, which is kotlin.Unit.INSTANCE when the lambda's result
// type isn't Unit.
func (g *gen) resultAs(value syntax.Expr, t types.Type) {
	switch {
	case t.K == types.Unit:
		if value != nil {
			g.exprAs(value, types.UnitType)
		}
	case value == nil:
		g.code.FieldInsn(cf.GETSTATIC, "kotlin/Unit", "INSTANCE", "Lkotlin/Unit;")
	default:
		g.exprAs(value, t)
	}
}

// lambdaFinish returns the result that lambdaValue pushed, as the
// interface method's erased result type.
func (g *gen) lambdaFinish() {
	out := g.lam.out
	if g.retType.K == types.Unit {
		switch {
		case out.K == types.Unit:
		case g.lam.unit:
			g.code.FieldInsn(cf.GETSTATIC, "kotlin/Unit", "INSTANCE", "Lkotlin/Unit;")
		default:
			g.code.Op(cf.ACONST_NULL)
		}
	} else {
		g.coerce(g.retType, out)
	}
	g.composeLambdaEnd()
	g.code.Op(returnOp(out))
}

// lambda creates the object for a lambda, generating its method: in
// composable code, a remembered one (see skip.go).
func (g *gen) lambda(x *syntax.Lambda) {
	if g.memoized(x) {
		g.memoize(x, func() { g.newLambda(x) })
		return
	}
	g.newLambda(x)
}

// newLambda creates a new object for a lambda, generating its method.
func (g *gen) newLambda(x *syntax.Lambda) {
	if x.Class != "" {
		g.suspendLambda(x)
		return
	}
	if fx := g.kpropSAM(x); fx != nil {
		w := &syntax.Checked{X: fx, SAM: x.SAM}
		w.SetType(x.T)
		g.samWrap(w)
		return
	}
	if g.shared.regen[x] == "" && (regenerable(x) || funRef(x)) && g.copyDeclaring(x) != nil && g.copyLambda(x) {
		return
	}
	if s := g.copyDeclaring(x); s != nil && g.shared.regen[x] == "" && serialShared(x, s.d) && g.copyLambda(x) {
		return
	}
	if g.shared.regen[x] != "" {
		g.lambdaClass(x)
		return
	}
	if inl, _ := g.inlineScope(); inl && !x.Composable || g.publicInline || x.KProp != nil || x.KFun != nil || varArity(x) || serialLambda(x) || samImpls(x) || g.classLambda(x) || g.samClassLambda(x) || indyConflict(x) {
		g.compatSingleton(x)
		g.lambdaClass(x)
		return
	}
	if g.singleton(x) {
		g.singletonLambda(x)
		return
	}
	g.indyLambda(x)
}

// kpropSAM returns, for reference x to a property converted to a Kotlin
// fun interface, the reference as a function value, its KProperty, which
// the interface's object wraps (see samWrap), as kotlinc writes it: two
// objects of the interface that refer to the same property are equal, as
// FunctionAdapters of equal references. It returns nil for other lambdas,
// whose objects implement the interface themselves.
func (g *gen) kpropSAM(x *syntax.Lambda) *syntax.Lambda {
	if x.SAM == nil || x.Ref == nil || x.Ref.Prop == nil || x.KFun != nil || x.KProp != nil || !g.shared.opts.Stdlib ||
		x.Inline || x.Suspend || x.Composable || g.publicInline {
		return nil
	}
	k := x.Ref.Prop
	if k.Prop != nil && len(k.Prop.Contexts) > 0 {
		return nil // which binds its context arguments
	}
	iface := x.T.NonNull().C
	if iface == nil || !iface.Fun && !g.shared.opts.SAMClass || g.indySAM(iface) {
		return nil // a Java interface's is a call site unless -Xsam-conversions=class, as kotlinc's
	}
	var params []types.Type
	for _, p := range x.ParamSyms() {
		params = append(params, p.Type)
	}
	ret := types.AnyType.Nullable()
	switch {
	case k.Getter != nil:
		ret = k.Getter.Ret
	case k.Prop != nil:
		ret = k.Prop.Type
	}
	fx := *x
	fx.SAM, fx.KProp = nil, k
	fx.T = types.KotlinFunctions.Type(params, ret)
	return &fx
}

// indyConflict reports whether LambdaMetafactory can't create the object
// of lambda x, as kotlinc decides (LambdaMetafactoryArguments: a CONFLICT
// of its signature adaptation), which compiles it to a class of its own
// that implements its interface directly: its interface's method, as the
// expected type instantiates it, takes or returns Nothing or Nothing?, or
// a value class over a non-null reference, which can't be boxed
// trivially, or a value class where the method declares one, whose name
// is mangled. A Unit result is boxed, as LambdaMetafactory can.
func indyConflict(x *syntax.Lambda) bool {
	if x.Ref != nil || x.KFun != nil || x.KProp != nil || x.Suspend || x.Composable || x.Inline || x.Class != "" {
		return false
	}
	conflict := func(t, declared types.Type) bool {
		switch t.K {
		case types.Nothing, types.Null:
			return true
		}
		v := types.HeldAs(t)
		if !types.IsValue(v) {
			return false
		}
		u := v.C.Underlying.Type
		if !types.MayBeNull(u) && !u.IsPrimitive() {
			return true
		}
		return types.IsValue(types.HeldAs(declared))
	}
	if x.SAM == nil {
		if x.T.K != types.Class || x.T.C == nil || !strings.HasPrefix(x.T.C.Name, types.KotlinFunctionPackage) {
			return false
		}
		n := x.T.A.Len()
		for i := range n {
			t := x.T.A.Get(i).T
			if i == n-1 && t.K == types.Unit && !t.N {
				continue
			}
			if conflict(t, types.AnyType.Nullable()) {
				return true
			}
		}
		return false
	}
	// The interface's types, or the lambda's own where the interface
	// declares a type parameter, which the expected type instantiates.
	syms := x.ParamSyms()
	var declared []types.Type
	for _, p := range x.SAM.Contexts {
		declared = append(declared, p.Type)
	}
	if x.SAM.Ext {
		declared = append(declared, x.SAM.Recv)
	}
	for _, p := range x.SAM.Params {
		declared = append(declared, p.Type)
	}
	if len(declared) != len(syms) {
		return false
	}
	for i, d := range declared {
		t := d
		if hasTypeParam(d) && syms[i] != nil {
			t = syms[i].Type
		}
		if conflict(t, d) {
			return true
		}
	}
	ret := x.SAM.Ret
	if hasTypeParam(ret) {
		ret = x.Ret
	}
	return !(ret.K == types.Unit && !ret.N) && conflict(ret, x.SAM.Ret)
}

// indyLambda creates a new object for a lambda with an invokedynamic call
// site, generating its method.
// serialLambda reports whether lambda x, annotated
// @JvmSerializableLambda, is an object of a class of its own that extends
// kotlin.jvm.internal.Lambda, which is Serializable, as kotlinc's.
func serialLambda(x *syntax.Lambda) bool {
	return x.SerialClass != "" && x.SAM == nil && x.KFun == nil && x.KProp == nil && !x.Suspend && !x.Composable
}

func (g *gen) indyLambda(x *syntax.Lambda) {
	// Code generated more than once, the body of a lambda that an inline
	// function invokes twice or a finally block, creates its lambdas with
	// the methods it generated the first time, as kotlinc's, which names
	// the lambdas before it inlines them.
	memo := g.copyDeclaring(x) == nil && g.regen == nil && !x.Composable &&
		!(x.SAM != nil && serializableSAM(x.T.NonNull().C))
	ik := indyKey{g.cls.Name, x}
	if m, ok := g.shared.indyDone[ik]; ok && memo {
		g.indySite(x, m)
		return
	}
	key := g.counterKey()
	var name string
	if f := refFunName(x); f != "" {
		// A function reference's method is named after the function, as
		// kotlinc names it: f$foo, then f$foo$N, of the lambdas' count,
		// if that is taken.
		name = strings.TrimSuffix(g.lprefix(), "$lambda") + "$" + f
		used := "\x00ref:" + g.cls.Name + "." + name
		if g.shared.count[used] > 0 {
			name += "$" + strconv.Itoa(g.shared.count[key])
			g.shared.count[key]++
		}
		g.shared.count[used]++
	} else if n, ok := g.shared.preNamed[x]; ok {
		name = n
		delete(g.shared.preNamed, x)
	} else {
		name = g.nextLambdaName()
	}
	wrap := g.composeLambdaWrap(x)
	m := indyMethod{name: name}
	m.method, m.samDesc, m.implDesc, m.instDesc = g.lambdaMethod(x, name)
	if memo {
		if g.shared.indyDone == nil {
			g.shared.indyDone = map[indyKey]indyMethod{}
		}
		g.shared.indyDone[ik] = m
	}
	g.indySite(x, m)
	wrap()
}

// indyKey is a lambda of a class, whose method indyMethod describes.
type indyKey struct {
	cls string
	x   *syntax.Lambda
}

// indyMethod is the method of a lambda that invokedynamic call sites
// create: its name, the name and erased descriptor of the interface
// method it implements, its descriptor, and the instantiated descriptor.
type indyMethod struct{ name, method, samDesc, implDesc, instDesc string }

// indySite creates lambda x with an invokedynamic call site that
// implements it with method m.
func (g *gen) indySite(x *syntax.Lambda, m indyMethod) {
	g.loadFrameIn(x, true)
	site := "(" + g.frameDescIn(x, true) + ")L" + x.T.C.Name + ";"
	p := &g.cls.Pool
	impl := p.Method(g.cls.Name, m.name, m.implDesc)
	if g.inInterface() {
		// A lambda in an interface's default method is a method of the
		// interface.
		impl = p.InterfaceMethod(g.cls.Name, m.name, m.implDesc)
	}
	var bsm uint16
	if x.SAM != nil && serializableSAM(x.T.NonNull().C) {
		bsm = g.serialBootstrap(m.samDesc, impl, m.instDesc)
		g.addSerialSite(serialSite{iface: x.T.NonNull().C.Name, samName: m.method, samDesc: m.samDesc,
			impl: m.name, implDesc: m.implDesc, captures: g.frameCaptures(x), bsm: bsm, line: g.lineOf(x.Pos())})
	} else {
		bsm = p.Bootstrap(
			p.MethodHandle(cf.RefInvokeStatic, p.Method("java/lang/invoke/LambdaMetafactory", "metafactory", metafactory)),
			p.MethodType(m.samDesc),
			p.MethodHandle(cf.RefInvokeStatic, impl),
			p.MethodType(m.instDesc))
	}
	g.code.InvokeDynamic(bsm, m.method, site)
}

// refFunName returns the name of the function that reference x calls,
// which names its method, or "" if x isn't a reference to a function by
// its name: a lambda, or a reference to a constructor or a property.
func refFunName(x *syntax.Lambda) string {
	call := refCall(x)
	if call == nil || call.Ctor != nil || call.Sym == nil || call.Sym.Name != x.Ref.Name {
		return ""
	}
	return x.Ref.Name
}

// refCall returns the call of the function that reference x names, the
// first of its body, or nil if it isn't a function's reference.
func refCall(x *syntax.Lambda) *syntax.Call {
	if x.Ref == nil || x.Ref.Prop != nil || x.KProp != nil || x.Body == nil {
		return nil
	}
	var call *syntax.Call
	syntax.Inspect(x.Body, func(n any) bool {
		if c, ok := n.(*syntax.Call); ok && call == nil {
			call = c
		}
		return call == nil
	})
	return call
}

// frameCaptures describes the values that the invokedynamic call site of
// lambda x captures, in the order of frameDescIn, for a serializable
// site's $deserializeLambda$.
func (g *gen) frameCaptures(x *syntax.Lambda) []serialCapture {
	var cs []serialCapture
	g.eachFrame(x, true, func() {
		cs = append(cs, serialCaptureOf("L"+g.thisClass().Name+";", types.Type{K: types.Invalid}))
	}, func(v *types.VarSym) {
		d := storageDesc(v)
		if d == desc(v.Type) {
			cs = append(cs, serialCaptureOf(d, v.Type))
		} else {
			cs = append(cs, serialCaptureOf(d, types.Type{K: types.Invalid}))
		}
	})
	return cs
}

// samImpls reports whether lambda x is converted to a fun interface that
// has bodies in DefaultImpls classes, which its class calls: see
// types.ClassSym.SAMImpls.
func samImpls(x *syntax.Lambda) bool {
	t := x.T.NonNull()
	return x.SAM != nil && t.K == types.Class && t.C.SAMImpls() != nil
}

// samForwarders generates, in class c of a lambda or function value
// converted to fun interface iface, the methods that call the bodies in
// DefaultImpls classes that iface inherits, if it has any.
func (g *gen) samForwarders(c *cf.Class, iface *types.ClassSym) {
	cd, ok := iface.SAMImpls().(*syntax.ClassDecl)
	if !ok {
		return
	}
	owner := &types.ClassSym{Name: c.Name, TypeParams: cd.Sym.TypeParams, Super: cd.Sym.Super, Interfaces: cd.Sym.Interfaces, Supers: cd.Sym.Supers, Methods: cd.Sym.Methods, Final: true}
	fg := &gen{file: g.file, cls: c, owner: owner, shared: g.shared, noLines: 1}
	for _, dl := range cd.Delegated {
		fg.delegated(dl)
	}
}

// samIface returns the interface that the class of lambda x, converted to a
// fun interface or Java interface, implements: the interface it is
// converted to, as kotlinc's, also where that inherits its method, as a
// fun interface Step<P> : suspend (P) -> Unit inherits invoke.
func samIface(x *syntax.Lambda) string {
	if t := x.T.NonNull(); t.K == types.Class && t.C.IsSubclassOf(x.SAM.Owner) {
		return t.C.Name
	}
	return x.SAM.Owner.Name
}

// samMethodDesc returns the JVM descriptor of an interface's method: one of
// the class path has it, one of the program's fun interfaces computes it.
func samMethodDesc(f *types.FunSym) string {
	if f.Desc != "" {
		return f.Desc
	}
	return funDesc(f)
}

// lambdaMethod generates the method of a lambda. It returns the name and
// erased descriptor of the interface method the lambda implements, and the
// descriptor of the generated method.
func (g *gen) lambdaMethod(x *syntax.Lambda, name string) (method, samDesc, implDesc, instDesc string) {
	var in []types.Type
	var out types.Type
	if x.SAM != nil {
		method, samDesc = x.SAM.JVM(), samMethodDesc(x.SAM)
		for _, p := range x.SAM.Contexts {
			in = append(in, types.Erase(p.Type))
		}
		if x.SAM.Ext {
			in = append(in, types.Erase(x.SAM.Recv))
		}
		for _, p := range x.SAM.Params {
			in = append(in, types.Erase(p.Type))
		}
		out = types.Erase(types.JVMRet(x.SAM)) // boxed, if the method overrides a T f()
	} else {
		n := x.T.A.Len() - 1
		if x.Composable {
			n += 1 + x.T.C.Methods["invoke"][0].Changed // the Composer and the change flags
		}
		method = "invoke"
		samDesc = "(" + strings.Repeat("Ljava/lang/Object;", n) + ")Ljava/lang/Object;"
		out = types.AnyType.Nullable()
		for range n {
			in = append(in, out)
		}
	}

	// Kotlin's function types return kotlin.Unit for Unit, as kotlinc's
	// lambdas do; kc's own return null.
	unit := x.SAM == nil && strings.HasPrefix(x.T.C.Name, types.KotlinFunctionPackage)
	// As kotlinc's, the method takes the lambda's own types and returns
	// its result's, where the call site's instantiated method type, with
	// primitives boxed, can adapt them (see indyTypes).
	sig, inst := samDesc, samDesc
	typed := false
	if ti, to, ok := indyTypes(x, in, unit); ok && !g.hidesAny(append(ti, to)) {
		erased := in
		typed, in = true, ti
		ret := cf.RetDesc(samDesc)
		samRet := "" // the instantiated type's result, if not ret
		switch {
		case x.SAM != nil && !out.IsPrimitive() && out.K != types.Unit && to.K != types.Invalid:
			// A generic interface's, the lambda's own, as kotlinc's.
			out, ret, samRet = to, desc(to), desc(boxedJVM(to))
		case x.SAM != nil:
			ret = desc(out)
		case to.K == types.Unit:
			ret = "Lkotlin/Unit;" // out stays the erased Object, which holds Unit
		default:
			out, ret = to, desc(to)
		}
		ps, is := "", ""
		for i, t := range in {
			ps += paramDesc(t)
			if erased[i].IsPrimitive() {
				is += desc(t) // the interface's method's primitive, as kotlinc's
			} else {
				is += paramDesc(boxedJVM(t))
			}
		}
		sig, inst = "("+ps+")"+ret, "("+is+")"+ret
		switch {
		case samRet != "":
			inst = "(" + is + ")" + samRet
		case x.SAM == nil && to.K != types.Unit:
			inst = "(" + is + ")" + desc(boxedJVM(to))
		}
	}
	// The enclosing object and the captured variables come first.
	implDesc, instDesc = "("+g.frameDescIn(x, true)+sig[1:], inst
	lc := &lambdaCtx{slots: map[*types.VarSym]int{}, out: out, unit: unit}
	lg := &gen{file: g.file, cls: g.cls, owner: g.thisClass(), shared: g.shared, copied: g.copyStack(), prefix: name, lambdaPrefix: g.bodyLambdaPrefix(name), lambdaScope: true,
		lam: lc, noLines: g.noLines, lines: g.lines.inLambda(), publicInline: g.publicInline, privateInline: g.privateInline, regen: g.regen, reifiedUse: g.reifiedUse, // copies of an inline function copy its lambdas
		lambdaReified: g.reifiedSubst(), inlineSingletons: g.inlineSingletons}
	access := uint16(cf.AccPrivate | cf.AccStatic | cf.AccFinal) // not synthetic, as kotlinc's
	if g.inInterface() {
		access &^= cf.AccFinal // interface methods can't be final
	}
	lg.code = g.cls.NewMethod(access, name, implDesc)
	if x.Composable && typed {
		// As kotlinc's, whose plugin marks the method it lowers the
		// lambda to.
		g.cls.LastMethod().Annotate(cf.Annotation{Type: "Landroidx/compose/runtime/Composable;"}, false)
	}
	if g.shared.opts.JavaParameters {
		g.cls.LastMethod().NameParams(g.lambdaParams(x)...)
	}
	lg.retType = x.Ret
	lg.allocFrameIn(x, lc, true)

	// Parameters arrive erased and are converted to the lambda's
	// parameter types.
	syms := x.ParamSyms()
	slots := make([]int, len(in))
	for i := range in {
		slots[i] = lg.code.AllocLocal(paramDesc(in[i]))
	}
	for i, p := range syms {
		// A value class whose underlying type is Any has its descriptor,
		// but arrives boxed for a type parameter.
		boxed := types.Unboxed(p.Type) && !types.IsValue(types.HeldAs(in[i]))
		// A Unit parameter is never read: a Unit value is nothing on
		// the stack. A Nothing or Nothing? one, as for a star
		// projection's type argument, is null, which needs no cast.
		unit := p.Type.K == types.Unit && !p.Type.N || p.Type.K == types.Null || p.Type.K == types.Nothing
		if desc(in[i]) == desc(p.Type) && !boxed || unit {
			g.setSlot(p, slots[i])
			lg.named(p)
			if typed && x.SAM == nil && (!unit || in[i].K == types.Unit) {
				lg.checkParam(slots[i], p.Type, paramName(p.Name)) // as kotlinc checks its typed parameters
			}
			continue
		}
		lg.code.Local(loadOp(in[i]), slots[i])
		if in[i].IsPrimitive() {
			lg.coerce(in[i], p.Type)
		} else {
			lg.castErased(in[i], p.Type)
		}
		g.setSlot(p, lg.code.AllocLocal(desc(p.Type)))
		lg.named(p)
		lg.code.Local(storeOp(p.Type), g.slot(p))
	}
	if x.Composable {
		lg.composeLambdaStart(x, slots[len(syms):], typed)
	}
	if x.Ret.K == types.Unit {
		lg.block(x.Body, types.UnitType, false)
		if lg.code.Reachable() {
			lg.line(x.Body.End)
			lg.lambdaReturn(nil)
		}
		if x.Composable {
			lg.composeLambdaSkip()
		}
	} else {
		lg.block(x.Body, x.Ret, true)
		lg.coerce(x.Ret, out)
		lg.composeLambdaEnd()
		lg.code.Op(returnOp(out))
	}
	lg.check()
	return method, samDesc, implDesc, instDesc
}

// indyTypes returns the types that the method of lambda x, created with
// invokedynamic, takes and, of a function type's, returns, as kotlinc's:
// the lambda's parameters' and its result's, primitives unboxed, which
// the call site's instantiated method type adapts. erased are the
// interface method's parameter types. It reports false where the method
// keeps them: a composable lambda, one of kc's own function types, one
// that takes or returns a value class's value or Unit, Nothing or null
// as a value, or a type that names a reified type parameter, which
// copies of an inline function substitute; and for a SAM conversion,
// where the interface's method takes a primitive the lambda doesn't. A
// composable lambda's takes the Composer and the change flags after its
// parameters, as a Composer and ints, as kotlinc's.
func indyTypes(x *syntax.Lambda, erased []types.Type, unit bool) (in []types.Type, out types.Type, ok bool) {
	syms := x.ParamSyms()
	extra := 0 // the Composer and the change flags
	if x.Composable {
		extra = len(erased) - len(syms)
		if extra < 1 || x.SAM != nil {
			return nil, out, false
		}
	}
	if x.Suspend || len(syms) != len(erased)-extra || x.SAM == nil && !unit {
		return nil, out, false
	}
	defer func() {
		if ok && extra > 0 {
			in = append(in, types.ClassType(composerSym))
			for range extra - 1 {
				in = append(in, types.IntType)
			}
		}
	}()
	special := func(t types.Type) bool {
		switch t.K {
		case types.Unit, types.Nothing, types.Null, types.Invalid:
			return true
		}
		return types.IsValue(types.HeldAs(t)) || reifiedIn(t)
	}
	// A function type's lambda takes and returns a value class over a
	// primitive as its box, as kotlinc's, which LambdaMetafactory doesn't
	// unbox; and takes Unit as kotlin.Unit.
	own := func(t types.Type) (types.Type, bool) {
		switch {
		case x.SAM != nil:
		case t.K == types.Unit && !t.N:
			return t, true
		case boxedValue(t):
			return t.Nullable(), true
		}
		return t, !special(t)
	}
	for i, p := range syms {
		if p == nil || erased[i].IsPrimitive() && desc(erased[i]) != desc(p.Type) {
			return nil, out, false
		}
		t, ok := own(p.Type)
		if !ok {
			return nil, out, false
		}
		in = append(in, t)
	}
	out = x.Ret
	if x.SAM != nil {
		if special(out) {
			out = types.InvalidType // the interface's result, then
		}
		return in, out, true
	}
	if out.K == types.Unit && !out.N {
		return in, out, true
	}
	out, ok = own(out)
	if !ok {
		return nil, out, false
	}
	return in, out, true
}

// boxedValue reports whether t is a value class over a primitive or a
// nullable type, which a lambda's method takes and returns as the
// class's box, as kotlinc's: one over a non-null reference makes it
// compile the lambda as a class instead (see indyConflict).
func boxedValue(t types.Type) bool {
	if t.K != types.Class || t.C == nil || !t.C.Value || t.C.Underlying == nil {
		return false
	}
	u := t.C.Underlying.Type
	return (u.IsPrimitive() || types.MayBeNull(u)) && types.IsValue(types.HeldAs(t))
}

// hidesAny reports whether a type of ts names a class that the file's
// classes can't name (see hidden), which kotlinc approximates by a
// supertype: then the lambda keeps the erased types.
func (g *gen) hidesAny(ts []types.Type) bool {
	for _, t := range ts {
		if t.K == types.Invalid {
			continue // a SAM's result, of the interface's type
		}
		d := strings.TrimLeft(desc(t), "[")
		if strings.HasPrefix(d, "L") && g.hidden(d[1:len(d)-1]) {
			return true
		}
	}
	return false
}

// reifiedIn reports whether type t names a reified type parameter.
func reifiedIn(t types.Type) bool {
	if t.IsParam() {
		return t.Param().Reified
	}
	for i := range t.A.Len() {
		if reifiedIn(t.A.Get(i).T) {
			return true
		}
	}
	return false
}

// boxedJVM returns type t, of a lambda's parameter or result, as the
// instantiated method type of its call site has it: a primitive boxed.
func boxedJVM(t types.Type) types.Type {
	if t.IsPrimitive() {
		return t.Nullable()
	}
	return t
}

// lambdaClass creates the object of a lambda in the code of an inline
// function that isn't private, which other modules copy, as kotlinc
// does: an instance of a class of its own, Owner$fun$1, rather than of an
// invokedynamic call site, whose method other classes can't call. The
// class implements the function type's interface (or the SAM-converted
// one) with a final method; its constructor takes what the lambda
// captures, and keeps it in fields, $x for a local x and this$0 for the
// enclosing object, which the method copies to locals. A lambda that
// captures nothing is the class's INSTANCE. If its code operates on the
// function's reified type parameters, Intrinsics.needClassReification()
// comes first: copiers create copies of the class with the call's type
// arguments.
//
// A property reference's KProperty is also an object of a class of its
// own, as kotlinc's, which extends the standard library's for its kind
// of reference (see kpropSuper) and whose get is the lambda. So is a
// lambda of a function type with more than MaxArity parameters, which
// extends kotlin.jvm.internal.Lambda for its arity, and whose invoke
// takes the arguments in an array.
// newLambdaName returns the name of a new class of a lambda of the code
// being generated that the checker didn't name: Outer$1 in a lambda's
// class, else Outer$method$1.
func (g *gen) newLambdaName() string {
	name := ""
	if g.lam != nil && g.lam.class {
		key := g.cls.Name + ".class"
		for name == "" || g.lambdaNameUsed(name) {
			g.shared.count[key]++
			name = g.cls.Name + "$" + strconv.Itoa(g.shared.count[key])
		}
		return name
	}
	// A function's default values' lambdas are named after the
	// function, as its body's are.
	base := strings.TrimSuffix(strings.TrimSuffix(g.prefix, "$lambda"), "$default")
	if p, ok := accessorProperty(base); ok {
		base = p // as kotlinc, after the property
	}
	key := g.cls.Name + ".class." + base
	for name == "" || g.file.Named[name] || g.lambdaNameUsed(name) {
		g.shared.count[key]++
		name = g.cls.Name + "$" + base + "$" + strconv.Itoa(g.shared.count[key])
	}
	return name
}

func (g *gen) lambdaClass(x *syntax.Lambda) {
	var name string
	serial := serialLambda(x) || g.classLambda(x)
	if n := g.shared.regen[x]; n != "" {
		name = n // a copy's: see nameObjects
	} else if x.KFunClass != "" && !g.declaredInCopy(x) {
		name = x.KFunClass
	} else if x.SerialClass != "" && !g.declaredInCopy(x) {
		name = x.SerialClass
	} else if n := g.classLambdaName(x); n != "" {
		name = n
	} else {
		name = g.newLambdaName()
	}
	g.useLambdaName(name)
	self := "L" + name + ";"

	var iface, method, samDesc string
	var in []types.Type
	var out types.Type
	super, kprop := "java/lang/Object", x.KProp
	switch {
	case kprop != nil:
		// A property reference's KProperty: see kpropSuper.
		iface, method = x.T.C.Name, "get"
		super = kpropSuper(x)
		n := len(x.ParamSyms())
		samDesc = "(" + strings.Repeat("Ljava/lang/Object;", n) + ")Ljava/lang/Object;"
		out = types.AnyType.Nullable()
		for range n {
			in = append(in, out)
		}
	case x.SAM != nil:
		iface, method, samDesc = samIface(x), x.SAM.JVM(), samMethodDesc(x.SAM)
		for _, p := range x.SAM.Contexts {
			in = append(in, types.Erase(p.Type))
		}
		if x.SAM.Ext {
			in = append(in, types.Erase(x.SAM.Recv))
		}
		for _, p := range x.SAM.Params {
			in = append(in, types.Erase(p.Type))
		}
		out = types.Erase(types.JVMRet(x.SAM)) // boxed, if the method overrides a T f()
	default:
		n := x.T.A.Len() - 1
		if x.Composable {
			// The Composer and the change flags, of the lambda's
			// object too, as its function type's (or KComposableFunctionN's)
			// interface takes them.
			n += 1 + types.ChangedInts(n+1)
		}
		if x.KFun != nil && x.Suspend {
			n++ // the continuation, which the function doesn't take
		}
		iface, method = x.T.C.Name, "invoke"
		samDesc = "(" + strings.Repeat("Ljava/lang/Object;", n) + ")Ljava/lang/Object;"
		if varArity(x) {
			samDesc, super = types.VarArityDesc, "kotlin/jvm/internal/Lambda"
		}
		if serial {
			super = "kotlin/jvm/internal/Lambda"
		}
		if x.KFun != nil {
			// A function reference's KFunction: see kfunInit.
			super = kfunSuper(x)
			if x.T.C.Ensure(); x.T.C.KFunctionN() {
				iface = x.T.C.Interfaces[1].Name
			}
		}
		out = types.AnyType.Nullable()
		for range n {
			in = append(in, out)
		}
	}
	// A reference converted to a fun interface implements it by calling
	// the function, and FunctionAdapter by a FunctionReference to it, as
	// kotlinc's: two of the same function are equal.
	adapted := x.KFun != nil && x.SAM != nil
	synthetic := adapted || samRefClass(x)
	access := uint16(cf.AccPublic)
	if synthetic {
		access = cf.AccSynthetic
	}
	conflict := indyConflict(x)
	inl, public := g.inlineScope()
	private := (serial || samImpls(x) || g.samClassLambda(x) || conflict || inl && !public) && (!g.publicInline || g.inPrivateClass())
	if private && !synthetic {
		access = 0 // as kotlinc's
	}
	c := g.newClass(access|cf.AccFinal|cf.AccSuper, name, super)
	c.SourceFile = filepath.Base(g.file.Path) // for the methods' lines: see mapLine
	if g.shared.regen[x] != "" {
		g.regenOf(x).apply(c) // see regenSrc
	} else if g.directInline() {
		g.keepSMAP(c)
	}
	if kprop == nil {
		c.Interfaces = []string{iface}
	}
	// A function type's lambda, as kotlinc's: the class has the function
	// type's signature, as a supertype's (see classSignature), and its
	// invoke the lambda's own types, which a bridge with the interface
	// method's calls.
	plain := x.SAM == nil && kprop == nil && x.KFun == nil && (super == "java/lang/Object" || serial && !varArity(x)) && x.T.K == types.Class && x.T.C.Name == iface
	bridge := ""
	own := method // the name of the lambda's method, if a bridge calls it
	erasedIn, erasedOut := in, out
	if plain {
		var w sigWriter
		w.WriteString("L" + super + ";")
		w.typ(x.T, nil, useSite)
		if s := w.String(); strings.Contains(s, "<") {
			c.Signature = s
		}
		if tin, tout, ok := ownTypes(x, len(in)); ok {
			// A value class over Any has the descriptor of its box's
			// erasure, but the method still takes the value, under a
			// mangled name.
			if d, o := descOf(tin, tout), ownName(method, tin, tout); d != samDesc || o != method {
				bridge, samDesc, own = samDesc, d, o
			}
			in, out = tin, tout
		}
	}
	// A generic interface's lambda or reference, as kotlinc's: the
	// class's method takes the instantiated types, and a bridge with the
	// interface method's erased descriptor calls it.
	typedSAM := false
	if x.SAM != nil {
		if tin, tout, ok := samOwnTypes(x, in, out); ok {
			// An interface method that declares a value class is mangled
			// already, and takes its values as the lambda does.
			if d, o := descOf(tin, tout), ownName(method, tin, tout); d != samDesc || o != method && !strings.Contains(method, "-") {
				bridge, samDesc, typedSAM, own = samDesc, d, true, o
				in, out = tin, tout
			}
		}
	}
	// A lambda's class that implements a generic interface declares its
	// type parameters, which it doesn't use, as kotlinc's.
	var samParams []*types.TypeParamSym
	if x.SAM != nil && x.Ref == nil && x.KFun == nil && kprop == nil {
		if ic := x.T.NonNull().C; ic != nil {
			ic.Ensure()
			samParams = ic.TypeParams
		}
	}
	if len(samParams) > 0 {
		var w sigWriter
		w.typeParams(samParams)
		w.WriteString("L" + super + ";")
		for _, i := range c.Interfaces {
			w.WriteString("L" + i + ";")
		}
		c.Signature = w.String()
	}
	if adapted {
		c.Interfaces = append(c.Interfaces, adapter)
	}
	if x.KFun != nil && x.SAM == nil && x.KFunClass != "" && !x.KFun.SAM && !x.Composable {
		c.Signature = refSignature(x, super, iface)
	}
	if x.KFun != nil && x.Suspend {
		c.Interfaces = append(c.Interfaces, "kotlin/coroutines/jvm/internal/SuspendFunction")
	}
	if x.This && x.KFun == nil && x.KProp == nil && x.Ref == nil && g.objectFrame() {
		// An object's lambda reads the object's instance rather than
		// capture it, as kotlinc's (see objectFrame).
		if g.shared.objLambdas == nil {
			g.shared.objLambdas = map[*syntax.Lambda]bool{}
		}
		g.shared.objLambdas[x] = true
		defer delete(g.shared.objLambdas, x) // for this class: a copy elsewhere may capture it
	}
	capThis := x.This && !g.shared.objLambdas[x]
	owner, thisField := "", g.thisField()
	if capThis {
		owner = g.frameThisDesc()
	}
	g.eachFrame(x, false, func() {
		c.AddField(cf.AccFinal|cf.AccSynthetic, thisField, owner)
	}, func(v *types.VarSym) {
		c.AddField(cf.AccFinal|cf.AccSynthetic, lambdaCaptureField(x, v), storageDesc(v))
	})
	// A class a copy regenerates is not a singleton, as kotlinc's.
	single := !capThis && len(x.Captures) == 0 && g.shared.regen[x] == ""

	// The constructor takes the captures, in the order of frameDesc.
	ctor := "(" + g.frameDesc(x) + ")V"
	ctorAccess := access & cf.AccPublic
	if inl && !public {
		ctorAccess = cf.AccPublic // as kotlinc's, in a class that isn't
	}
	code := c.NewMethod(ctorAccess, "<init>", ctor)
	c.LastMethod().NameParams(g.frameParamsOf(x)...)
	if s := methodSig(nil, g.frameParts(x), sigPart{t: types.UnitType}, ctor, 0, inParam); s != "" && x.KFun == nil && kprop == nil {
		// As kotlinc's: the captures' types.
		c.LastMethod().SetSignature(s)
	}
	code.AllocLocal(self)
	thisSlot := -1
	bound := -1 // the slot of a bound property reference's receiver
	slots := map[*types.VarSym]int{}
	g.eachFrame(x, false, func() {
		slot := code.AllocLocal(owner)
		thisSlot = slot
		code.Local(cf.ALOAD, 0)
		code.Local(loadOpOf(owner), slot)
		code.FieldInsn(cf.PUTFIELD, name, thisField, owner)
	}, func(v *types.VarSym) {
		slot := code.AllocLocal(storageDesc(v))
		slots[v] = slot
		code.Local(cf.ALOAD, 0)
		code.Local(loadOpOf(storageDesc(v)), slot)
		code.FieldInsn(cf.PUTFIELD, name, lambdaCaptureField(x, v), storageDesc(v))
		if (kprop != nil && kprop.Bound || x.KFun != nil) && v == x.Ref.Bound {
			bound = slot
		}
	})
	code.Local(cf.ALOAD, 0)
	// The context arguments a reference binds, which its superclass
	// keeps, as kotlinc's, for equals and boundContextArguments; the
	// lambda's code reads them from its captures.
	var ctx func()
	if args := refContextArgs(x); len(args) > 0 {
		ctx = func() {
			g.refContextArray(code, args, func(v *types.VarSym) {
				code.Local(loadOpOf(storageDesc(v)), slots[v])
			}, func() { code.Local(cf.ALOAD, thisSlot) })
		}
	}
	switch {
	case kprop != nil:
		g.kpropInit(code, x, super, bound, ctx)
	case adapted:
		code.Invoke(cf.INVOKESPECIAL, "java/lang/Object", "<init>", "()V")
	case x.KFun != nil:
		g.kfunInit(code, x, super, bound, ctx)
	case varArity(x) || serial:
		code.Iconst(int32(len(in)))
		code.Invoke(cf.INVOKESPECIAL, super, "<init>", "(I)V")
	default:
		code.Invoke(cf.INVOKESPECIAL, "java/lang/Object", "<init>", "()V")
	}
	code.Op(cf.RETURN)
	finishCode(code)
	if single {
		c.AddField(cf.AccPublic|cf.AccStatic|cf.AccFinal, "INSTANCE", self)
		if len(samParams) > 0 {
			sig := "L" + name + "<"
			for _, p := range samParams {
				sig += "T" + p.Name + ";"
			}
			c.LastField().SetSignature(sig + ">;")
		}
		// The initializer is written last, as kotlinc's: see below.
		defer func() {
			code := c.NewMethod(cf.AccStatic, "<clinit>", "()V")
			code.New(name)
			code.Op(cf.DUP)
			code.Invoke(cf.INVOKESPECIAL, name, "<init>", "()V")
			code.FieldInsn(cf.PUTSTATIC, name, "INSTANCE", self)
			code.Op(cf.RETURN)
			finishCode(code)
		}()
	}

	// The interface's method: the lambda's body.
	unit := x.SAM == nil && kprop == nil && strings.HasPrefix(iface, types.KotlinFunctionPackage)
	reified := false
	g.classMethod(c, x, own, samDesc, in, out, unit, &reified)
	g.lambdaBodyMethod(c, own, samDesc)
	if serial {
		// The lambda's annotations, as kotlinc's: @JvmSerializableLambda,
		// of SOURCE retention, isn't written.
		writeAnnotations(methodAdder(c.LastMethod()), g.file.Annotated[x], all)
	}
	if plain || typedSAM {
		parts := make([]sigPart, len(in))
		for i, t := range in {
			parts[i] = sigPart{t: t}
		}
		ret := x.Ret
		if typedSAM {
			ret = out
		}
		if s := methodSig(nil, parts, sigPart{t: ret}, samDesc, 0, inParam); s != "" {
			c.LastMethod().SetSignature(s)
		}
	}
	if bridge != "" {
		g.invokeBridge(c, method, bridge, own, samDesc, erasedIn, erasedOut, in, out)
		if serial {
			writeAnnotations(methodAdder(c.LastMethod()), g.file.Annotated[x], all)
		}
	}
	if kprop != nil && kprop.Set != nil {
		set := kprop.Set
		n := len(set.ParamSyms())
		in := make([]types.Type, n)
		for i := range in {
			in[i] = types.AnyType.Nullable()
		}
		g.classMethod(c, set, "set", "("+strings.Repeat("Ljava/lang/Object;", n)+")V", in, types.UnitType, false, &reified)
	}
	if adapted {
		ag := &gen{file: g.file, cls: c, owner: g.owner, shared: g.shared, noLines: 1}
		ag.funAdapter(c, x, func(v *types.VarSym) string { return lambdaCaptureField(x, v) })
	}
	if samImpls(x) {
		g.samForwarders(c, x.T.NonNull().C)
	}
	h := kmeta.WriteSynthetic()
	if x.KFun != nil || g.samClassLambda(x) || conflict && !serial {
		h.XI = kmeta.XILambda // as kotlinc's function references and SAM lambdas' classes
	}
	if serial {
		// The lambda's function, which reflect() reads, as kotlinc
		// writes it: with invoke's signature and its annotations.
		f := g.lambdaMeta(x)
		if x.Anon {
			f.Name = "<no name provided>"
		}
		f.JVM = kmeta.JVMSig{Name: method, Desc: samDesc}
		for i := range g.file.Annotated[x] {
			if a := &g.file.Annotated[x][i]; a.Class != nil && a.Class.Retention != types.RetentionSource {
				f.Flags |= kmeta.FlagAnnotations
				f.AnnotationArgs = append(f.AnnotationArgs, annotationMeta(annotationOf(a)))
			}
		}
		h = kmeta.WriteLambda(f)
	}
	if !g.inPrivateClass() {
		h = g.inlineXI(h, kmeta.XIInlineLambda)
	}
	if serial && g.copiedFromPublicInline(x) {
		// A copy of the class of a public inline function's lambda,
		// which kotlinc would use: as public as it.
		h.XI = kmeta.XIInlineLambda
	}
	g.localClass(c, g.cls, g.code.Name(), g.code.Desc(), x.P.Line, h)
	if synthetic {
		// Synthetic, as the class is, and kotlinc's entries: Class.isSynthetic
		// reads them.
		c.InnerClasses[len(c.InnerClasses)-1].Access |= cf.AccSynthetic
		g.cls.InnerClasses[len(g.cls.InnerClasses)-1].Access |= cf.AccSynthetic
	}
	if !synthetic && !private {
		// Public, as kotlinc's: a copier that needn't copy the class
		// creates it where it copies the function.
		c.InnerClasses[len(c.InnerClasses)-1].Access |= cf.AccPublic
		g.cls.InnerClasses[len(g.cls.InnerClasses)-1].Access |= cf.AccPublic
	}
	if reified && g.reifiedUse != nil {
		*g.reifiedUse = true // copies of the enclosing class create copies of this one
	}

	wrap := g.composeLambdaWrap(x)
	if reified {
		g.code.Invoke(cf.INVOKESTATIC, intrinsics, "needClassReification", "()V")
	}
	// The cast to the interface, as kotlinc's, ends the instructions that
	// kotlinc's inliner recognizes as the creation of a default value's
	// lambda.
	if single {
		g.code.FieldInsn(cf.GETSTATIC, name, "INSTANCE", self)
		g.code.Checkcast(iface)
		wrap()
		return
	}
	g.code.New(name)
	g.code.Op(cf.DUP)
	g.loadFrame(x)
	g.code.Invoke(cf.INVOKESPECIAL, name, "<init>", ctor)
	if !x.Composable || x.ComposableRef() {
		g.code.Checkcast(iface)
	}
	wrap()
}

// refSignature returns the generic signature of the class of function
// reference x, as kotlinc's, whose superclass is super and which
// implements function type iface: an adapted reference's toString is its
// Function1<A, B>, with the function's own types.
func refSignature(x *syntax.Lambda, super, iface string) string {
	ps := x.T.A.List[:x.T.A.Len()-1]
	ret := x.T.A.Get(x.T.A.Len() - 1).T
	params := make([]types.Type, len(ps))
	for i, p := range ps {
		params[i] = p.T
	}
	if syms := x.ParamSyms(); len(syms) == len(params) {
		for i, p := range syms {
			params[i] = p.Type
		}
	}
	if f := x.KFun.Sym; f != nil {
		// Its parameters', and its result's unless that is ignored, where
		// they don't depend on its type arguments.
		own := params
		if x.Ref.Bound == nil && x.Ref.Recv.K != types.Invalid && len(own) > 0 {
			own = own[1:]
		}
		for i := range own {
			k := i
			if x.KFun.ArgMap != nil && i < len(x.KFun.ArgMap) {
				k = x.KFun.ArgMap[i]
			}
			if n := len(f.Params); k >= n && n > 0 && f.Params[n-1].Vararg {
				k = n - 1
			}
			if k < 0 || k >= len(f.Params) || hasTypeParam(f.Params[k].Type) {
				continue
			}
			p := f.Params[k]
			if own[i] = p.Type; p.Vararg && x.KFunFlags&2 != 0 {
				own[i] = types.ArrayElem(p.Type)
			}
		}
		if ret.K != types.Unit && x.KFun.T.K != types.Invalid && x.KFun.T.K != types.Nothing {
			ret = x.KFun.T
		}
	}
	var w sigWriter
	w.WriteString("L" + super + ";L" + iface + "<")
	arg := func(t types.Type) {
		if t.K == types.Unit {
			w.WriteString("Lkotlin/Unit;")
			return
		}
		w.typ(t, nil, declared)
	}
	for _, p := range params {
		arg(p)
	}
	if x.Suspend {
		w.WriteString("Lkotlin/coroutines/Continuation<-")
		arg(ret)
		w.WriteString(">;Ljava/lang/Object;")
	} else {
		arg(ret)
	}
	w.WriteString(">;")
	if x.Suspend {
		w.WriteString("Lkotlin/coroutines/jvm/internal/SuspendFunction;")
	}
	return w.String()
}

// hasTypeParam reports whether type t names a type parameter.
func hasTypeParam(t types.Type) bool {
	if t.K == types.TypeParam || t.K == types.TypeVar {
		return true
	}
	for i := range t.A.Len() {
		if hasTypeParam(t.A.Get(i).T) {
			return true
		}
	}
	return false
}

// ownTypes returns the types that the invoke of the class of lambda x, of
// a function type with n parameters, takes and returns, as kotlinc's:
// the lambda's parameters' types and its result's, which is a box if a
// primitive's: a value class's underlying value, Void for Nothing and
// Nothing?, and kotlin.Unit for a Unit parameter (see ownName for the
// name). It reports false for a lambda whose invoke has the interface
// method's erased types: a composable or suspend one.
func ownTypes(x *syntax.Lambda, n int) (in []types.Type, out types.Type, ok bool) {
	syms := x.ParamSyms()
	if x.Composable || x.Suspend || len(syms) != n {
		return nil, out, false
	}
	for _, p := range syms {
		if p == nil || p.Type.K == types.Invalid {
			return nil, out, false
		}
		in = append(in, p.Type) // a Unit one is a kotlin.Unit: see paramDesc
	}
	out = x.Ret
	switch {
	case out.K == types.Invalid:
		return nil, out, false
	case out.K == types.Unit && !out.N, out.K == types.Null, out.K == types.Nothing, types.IsValue(types.HeldAs(out)):
	case types.HeldAs(out).IsPrimitive():
		out = types.HeldAs(out).Nullable()
	}
	return in, out, true
}

// ownName returns the name of the method of a lambda's class that takes
// types in and returns out (see ownTypes), which overrides the interface
// method name with a bridge: as kotlinc's, name with a hash if a type is
// a value class's, as a member's of those types.
func ownName(name string, in []types.Type, out types.Type) string {
	var ret *types.Type
	if types.IsValue(types.HeldAs(out)) {
		ret = &out
	}
	mangle := ret != nil
	for _, t := range in {
		mangle = mangle || types.Mangles(t)
	}
	if !mangle {
		return name
	}
	return name + "-" + types.Mangle(in, ret)
}

// samOwnTypes returns the parameter and result types of the method of
// the class of lambda or reference x, converted to a SAM interface whose
// method's erased types are in and out: the lambda's own, as kotlinc's,
// but for a primitive or void result, which the interface's method
// fixes, and a primitive result of a generic one, which is boxed.
func samOwnTypes(x *syntax.Lambda, in []types.Type, out types.Type) ([]types.Type, types.Type, bool) {
	tin, tout, ok := ownTypes(x, len(in))
	if !ok || x.SAM.Ext || len(x.SAM.Contexts) > 0 {
		return nil, out, false
	}
	for i, t := range in {
		if t.IsPrimitive() != tin[i].IsPrimitive() && t.IsPrimitive() {
			return nil, out, false
		}
	}
	switch {
	case out.IsPrimitive(), out.K == types.Unit && !out.N:
		tout = out
	case tout.K == types.Unit && !tout.N:
		return nil, out, false // a generic result of Unit, which is kotlin.Unit
	}
	// A reference's takes the function's own parameters' types, where
	// they name no type parameter: CharSequence for x::f of an
	// f(s: CharSequence) converted to a GI<String>.
	for i := range tin {
		if t, ok := refParam(x, i); ok && !t.IsPrimitive() && !tin[i].IsPrimitive() {
			tin[i] = t
		}
	}
	return tin, tout, true
}

// refParam returns the type of the parameter of the function that
// reference x calls which its own i-th parameter is passed to, if the
// reference passes each of its parameters to the function's, in order,
// and that type names no type parameter and isn't a value class's.
func refParam(x *syntax.Lambda, i int) (types.Type, bool) {
	call := refCall(x)
	if call != nil && call.Sym == nil && call.Builtin != 0 && x.Ref.Name == "plus" && x.Ref.Bound != nil && i == 0 &&
		len(x.ParamSyms()) == 1 && refRecv(x).NonNull().K == types.String {
		return types.AnyType.Nullable(), true // String's plus(Any?), which the compiler builds in
	}
	if call == nil || call.Sym == nil || call.Sym.ViewOf != nil || len(call.Sym.Contexts) > 0 || len(x.Ctx) > 0 ||
		len(call.Sym.Params) != len(x.ParamSyms()) || i >= len(call.Sym.Params) {
		return types.Type{}, false
	}
	for _, p := range call.Sym.Params {
		if p.Vararg {
			return types.Type{}, false
		}
	}
	t := call.Sym.Params[i].Type
	switch {
	case hasTypeParam(t), t.K == types.Invalid, t.K == types.Unit, t.K == types.Nothing, t.K == types.Null,
		types.IsValue(types.HeldAs(t)):
		return types.Type{}, false
	}
	return t, true
}

// refTakes reports whether the function that reference l calls takes its
// i-th parameter, of type t, as it is: refParam's, of t's descriptor.
func refTakes(l *syntax.Lambda, i int, t types.Type) bool {
	if c := refCall(l); c != nil && c.Sym == nil {
		return false // a built-in's, whose code takes the parameter's own type: see refParam
	}
	p, ok := refParam(l, i)
	return ok && !t.IsPrimitive() && desc(p) == desc(t)
}

// descOf returns the descriptor of a method that takes in and returns out.
func descOf(in []types.Type, out types.Type) string {
	d := "("
	for _, t := range in {
		d += paramDesc(t)
	}
	return d + ")" + desc(out)
}

// invokeBridge writes the bridge of a lambda's class c: the interface's
// method name of descriptor d, which takes erasedIn and returns
// erasedOut, which calls the class's own, own of descriptor target,
// which takes in and returns out: a value class's value is unboxed for it
// and its result's boxed, as kotlinc's.
func (g *gen) invokeBridge(c *cf.Class, name, d, own, target string, erasedIn []types.Type, erasedOut types.Type, in []types.Type, out types.Type) {
	bg := &gen{file: g.file, cls: c, owner: g.owner, shared: g.shared, noLines: 1}
	bg.code = c.NewMethod(cf.AccPublic|cf.AccSynthetic|cf.AccBridge, name, d)
	bg.code.AllocLocal("L" + c.Name + ";")
	bg.code.Local(cf.ALOAD, 0)
	to := cf.DescParams(target)
	for i, pd := range cf.DescParams(d) {
		bg.code.Local(loadOpOf(pd), bg.code.AllocLocal(pd))
		if i < len(in) && i < len(erasedIn) && types.IsValue(types.HeldAs(in[i])) && !erasedIn[i].IsPrimitive() {
			bg.castErased(erasedIn[i], in[i])
			continue
		}
		bg.convertDesc(pd, to[i])
	}
	bg.code.Invoke(cf.INVOKEVIRTUAL, c.Name, own, target)
	switch r, tr := cf.RetDesc(d), cf.RetDesc(target); {
	case r == "V":
		bg.code.Op(cf.RETURN)
	case tr == "V":
		bg.unitValue()
		bg.code.Op(cf.ARETURN)
	case types.IsValue(types.HeldAs(out)) && !erasedOut.IsPrimitive():
		bg.coerce(out, erasedOut)
		bg.code.Op(returnOpOf(r))
	default:
		bg.convertDesc(tr, r)
		bg.code.Op(returnOpOf(r))
	}
	bg.check()
}

// funAdapter writes the FunctionAdapter methods of class c, the object of
// reference x converted to a fun interface: getFunctionDelegate returns a
// new FunctionReference to the function, with the receiver of x::f that
// c holds in the field that field names, and equals and hashCode compare
// them.
func (g *gen) funAdapter(c *cf.Class, x *syntax.Lambda, field func(*types.VarSym) string) {
	g.code = c.NewMethod(cf.AccPublic|cf.AccFinal, "getFunctionDelegate", "()Lkotlin/Function;")
	c.LastMethod().SetSignature("()Lkotlin/Function<*>;")
	g.code.AllocLocal("L" + c.Name + ";")
	super := kfunSuper(x)
	g.code.New(super)
	g.code.Op(cf.DUP)
	var load func()
	if v := x.Ref.Bound; v != nil {
		load = func() {
			g.code.Local(cf.ALOAD, 0)
			g.code.FieldInsn(cf.GETFIELD, c.Name, field(v), storageDesc(v))
			g.boxReceiver(v.Type)
		}
	}
	var ctx func()
	if args := refContextArgs(x); len(args) > 0 {
		ctx = func() {
			g.refContextArray(g.code, args, func(v *types.VarSym) {
				g.code.Local(cf.ALOAD, 0)
				g.code.FieldInsn(cf.GETFIELD, c.Name, field(v), storageDesc(v))
			}, func() {
				g.code.Local(cf.ALOAD, 0)
				g.code.FieldInsn(cf.GETFIELD, c.Name, "this$0", "L"+g.thisClass().Name+";")
			})
		}
	}
	g.kfunArgs(g.code, x, super, ctx, load)
	g.code.Checkcast("kotlin/Function")
	g.code.Op(cf.ARETURN)
	g.check()
	g.adapterEquality(c, samIface(x))
}

// lambdaField returns the name of the field of a lambda's class that
// holds captured variable v, as kotlinc names it: $x for a local x, and
// $this_f for the receiver of extension function f, whose local is
// $this$f.
func lambdaField(v *types.VarSym) string {
	return "$" + strings.ReplaceAll(strings.TrimPrefix(v.Name, "$"), "$", "_")
}

// lambdaCaptureField returns the name of the field of the class of lambda x
// that holds captured variable v: lambdaField's, but $tmp0 for the bound
// receiver of a reference converted to an interface, as kotlinc names it.
func lambdaCaptureField(x *syntax.Lambda, v *types.VarSym) string {
	if x.Ref != nil && v == x.Ref.Bound && x.SAM != nil && x.KProp == nil {
		return "$tmp0"
	}
	return lambdaField(v)
}

// classMethod generates a method of a lambda's class, c: l's body,
// which is the lambda's or a property reference's setter, whose captures
// are among the getter's. It takes in and returns out, erased types, and
// reads the captures from c's fields.
func (g *gen) classMethod(c *cf.Class, l *syntax.Lambda, method, samDesc string, in []types.Type, out types.Type, unit bool, reified *bool) {
	name, self := c.Name, "L"+c.Name+";"
	inl, public := g.inlineScope()
	lc := &lambdaCtx{slots: map[*types.VarSym]int{}, out: out, unit: unit, class: true, private: !g.publicInline || g.inPrivateClass()}
	lg := &gen{file: g.file, cls: c, owner: g.thisClass(), shared: g.shared, copied: g.copyStack(), prefix: "invoke$lambda", lam: lc, noLines: g.noLines, lines: g.lines.inLambda(),
		publicInline: true, privateInline: inl && !public, reifiedUse: reified, lambdaReified: g.reifiedSubst()}
	if g.shared.regen[l] != "" {
		if r := g.regenOf(l); r != nil {
			lg.regen, lg.lines = r, nil // a copy's class: see regenSrc
		}
	}
	lg.code = c.NewMethod(cf.AccPublic|cf.AccFinal, method, samDesc)
	lg.retType = l.Ret
	code := lg.code
	code.AllocLocal(self)
	syms := l.ParamSyms()
	if g.shared.opts.JavaParameters {
		names := make([]cf.ParamName, len(syms))
		for i, p := range syms {
			names[i].Name = erasedName(p)
		}
		c.LastMethod().NameParams(names...)
	}
	args := -1 // FunctionN's invoke takes an array
	if samDesc == types.VarArityDesc && len(in) > types.MaxArity {
		args = code.AllocLocal("[Ljava/lang/Object;")
	}
	slots := make([]int, len(in)) // and a composable's Composer and change flags
	for i := range in {
		slots[i] = code.AllocLocal(paramDesc(in[i]))
	}
	if args >= 0 {
		spreadArgs(code, args, slots)
	}
	if l.This && g.shared.objLambdas[l] {
		lc.objThis = true
	} else if l.This {
		owner := g.frameThisDesc()
		lc.this, lc.valueThis = code.AllocLocal(owner), g.valueFrame()
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, name, g.thisField(), owner)
		code.Local(storeOpOf(owner), lc.this)
	}
	for _, v := range l.Captures {
		slot := code.AllocLocal(storageDesc(v))
		code.Local(cf.ALOAD, 0)
		code.FieldInsn(cf.GETFIELD, name, lambdaCaptureField(l, v), storageDesc(v))
		code.Local(storeOpOf(storageDesc(v)), slot)
		lc.slots[v] = slot
	}
	for i, p := range syms {
		boxed := types.Unboxed(p.Type) && !types.IsValue(types.HeldAs(in[i]))
		// A Unit parameter is never read: a Unit value is nothing on
		// the stack. A Nothing or Nothing? one, as for a star
		// projection's type argument, is null, which needs no cast.
		unit := p.Type.K == types.Unit && !p.Type.N || p.Type.K == types.Null || p.Type.K == types.Nothing
		if desc(in[i]) == desc(p.Type) && !boxed || unit || refTakes(l, i, in[i]) {
			g.setSlot(p, slots[i])
			lg.named(p)
			continue
		}
		code.Local(loadOp(in[i]), slots[i])
		if in[i].IsPrimitive() {
			lg.coerce(in[i], p.Type)
		} else {
			lg.castErased(in[i], p.Type)
		}
		g.setSlot(p, code.AllocLocal(desc(p.Type)))
		lg.named(p)
		code.Local(storeOp(p.Type), g.slot(p))
	}
	if l.Composable {
		lg.composeLambdaStart(l, slots[len(syms):], false)
	}
	if l.KFun != nil && l.Suspend && l.KFun.Sym != nil && l.KFun.Sym.Suspend {
		// A reference to a suspend function, whose invoke passes the
		// function its continuation, the last parameter, and returns
		// what it returns, as a suspend function in tail form does.
		for i, k := range slots[:len(slots)-1] {
			code.NameLocal(k, "p"+strconv.Itoa(i)) // as kotlinc's, for wrapContinuation
		}
		lg.sm = &stateMachine{name: code.Name(), completion: slots[len(slots)-1], ret: types.AnyType.Nullable(), tails: map[*syntax.Call]bool{l.KFun: true}}
		lg.expr(l.KFun)
		lg.check()
		return
	}
	if l.Ret.K == types.Unit {
		lg.block(l.Body, types.UnitType, false)
		if code.Reachable() {
			lg.line(l.Body.End)
			lg.lambdaReturn(nil)
		}
		if l.Composable {
			lg.composeLambdaSkip()
		}
	} else {
		lg.block(l.Body, l.Ret, true)
		lg.coerce(l.Ret, out)
		lg.composeLambdaEnd()
		code.Op(returnOp(out))
	}
	lg.check()
}
