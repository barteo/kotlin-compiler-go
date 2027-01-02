package codegen

import (
	"strconv"
	"strings"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/kmeta"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Object expressions (see check/anon.go) are instances of anonymous
// classes, which are generated after the file's other classes. A class's
// constructor takes what its members capture, and keeps it in fields:
// this$0 for the enclosing class's this, $x for a local x (its array, if
// it is a var). Each method first copies the fields to locals, which the
// captured variables' slots then are, so that the members' code reads
// them as the enclosing code does.

// anonClasses generates the classes of the file's object expressions.
func (g *gen) anonClasses(out []Output) []Output {
	for _, cd := range g.file.Anon {
		saved := map[*types.VarSym]int{}
		for _, v := range cd.Captures {
			saved[v] = g.slot(v)
		}
		out = g.classes(cd, out)
		g.restoreSlots(saved)
	}
	return out
}

// captureField returns the field that holds a capture of an object
// expression's class.
func captureField(cd *syntax.ClassDecl, v *types.VarSym) string {
	if v == cd.OuterThis || v.Name == copiedThis && cd.OuterThis == nil {
		if c := v.Type.C; (cd.Anonymous || cd.Local) && v.Type.K == types.Class && c != nil && c.Value && c.Underlying != nil {
			return "$arg0" // a value class's value, as kotlinc's
		}
		return "this$0"
	}
	return "$" + v.Name
}

// anonCtorDesc returns the descriptor of an object expression's class's
// constructor, which takes its captures.
func anonCtorDesc(cd *syntax.ClassDecl) string {
	d := "("
	for _, v := range cd.Captures {
		d += storageDesc(v)
	}
	for _, l := range cd.SuperLift() {
		d += liftDesc(cd, l)
	}
	return d + ")V"
}

// liftDesc returns the descriptor of the constructor parameter of object
// expression cd's class that takes l, an argument of its superclass's
// constructor evaluated where the object is created (see
// LocalInfo.SuperLift): of the argument's own type, as kotlinc's
// $super_call_param$N.
func liftDesc(cd *syntax.ClassDecl, l syntax.SuperLift) string {
	if l.Vararg < 0 {
		if t := l.X.Type(); t.K == types.Unit && !t.N {
			return "Lkotlin/Unit;"
		}
		return desc(l.X.Type())
	}
	x := cd.SuperCall
	d, _ := varargDesc(x, x.Sym.Params[l.Vararg], superParamDescs(x.Sym)[l.Vararg])
	return d
}

// superParamDescs returns the descriptors of the value parameters of
// constructor f, as valueArgs passes them.
func superParamDescs(f *types.FunSym) []string {
	jvm := cf.DescParams(funDesc(f))
	if f.Impl {
		jvm = jvm[1:]
	}
	jvm = jvm[len(f.Contexts):]
	if f.Ext {
		jvm = jvm[1:]
	}
	return jvm
}

// liftArgs evaluates, where object expression cd's object is created,
// the arguments of its superclass's constructor that its constructor
// takes (see LocalInfo.SuperLift), each to a local, as kotlinc does
// before it creates the object, and returns the locals.
func (g *gen) liftArgs(cd *syntax.ClassDecl) []int {
	if len(cd.SuperLift()) == 0 {
		return nil
	}
	if o := cd.Info.LiftOuter; o != nil {
		saved := g.liftOuter
		g.liftOuter = o
		defer func() { g.liftOuter = saved }()
	}
	x := cd.SuperCall
	slots := make([]int, len(cd.SuperLift()))
	for i, l := range cd.SuperLift() {
		d := liftDesc(cd, l)
		if l.Vararg >= 0 {
			var args []syntax.Expr
			for k := range x.Args {
				if x.ArgMap[k] == l.Vararg {
					args = append(args, passedArg(x, k, true))
				}
			}
			vd, elem := varargDesc(x, x.Sym.Params[l.Vararg], superParamDescs(x.Sym)[l.Vararg])
			g.varargs(args, vd, superParamDescs(x.Sym)[l.Vararg], elem)
		} else if t := l.X.Type(); t.K == types.Unit && !t.N {
			g.exprAs(l.X, types.UnitType)
			g.coerce(types.UnitType, types.AnyType)
		} else {
			g.expr(l.X)
		}
		slots[i] = g.code.AllocLocal(d)
		g.code.Local(storeOpOf(d), slots[i])
	}
	return slots
}

// loadLifted loads argument x of an object expression's superclass's
// constructor, if its creation evaluated it, from the parameter of the
// object's constructor that took it, and reports whether it did.
func (g *gen) loadLifted(x syntax.Expr) bool {
	slot, ok := g.lifted[x]
	if !ok {
		return false
	}
	if t := x.Type(); t.K == types.Unit && !t.N {
		return true // nothing on the stack, as a Unit expression
	}
	g.code.Local(loadOp(x.Type()), slot)
	return true
}

// objectExpr creates an object expression's object, passing its class's
// constructor what it captures. In a copy of an inline function with
// reified type parameters, it is an object of a copy of the class, with
// the copy's type arguments, and so it is in one whose crossinline
// parameter it captures takes a lambda (see nameObjects); in the
// function's method, copiers are told to copy the class, as kotlinc's
// are.
func (g *gen) objectExpr(x *syntax.ObjectExpr) {
	cd := x.Decl
	reified := inReifiedInline(cd)
	if oc := g.shared.copies[cd.Sym]; oc != nil {
		if !oc.done {
			oc.reified, oc.done = g.copyObject(cd), true
		}
		reified = oc.reified
	}
	if reified && g.reifiedUse != nil {
		*g.reifiedUse = true // copies of the enclosing class create copies of this one
	}
	// The arguments the object's creation evaluates come first, before
	// the copier's marker of the object's creation, as kotlinc's.
	lifted := g.liftArgs(cd)
	if reified && g.shared.opts.Stdlib {
		g.code.Invoke(cf.INVOKESTATIC, intrinsics, "needClassReification", "()V")
	}
	if g.directInline() && g.shared.copies[cd.Sym] == nil {
		if g.shared.keepSMAP == nil {
			g.shared.keepSMAP = map[*types.ClassSym]bool{}
		}
		g.shared.keepSMAP[cd.Sym] = true // see classes
	}
	name := cd.Sym.Name
	g.code.New(name)
	g.code.Op(cf.DUP)
	for _, v := range cd.Captures {
		if v == cd.OuterThis {
			g.loadThis()
		} else {
			g.loadStorage(v)
		}
	}
	for i, slot := range lifted {
		g.code.Local(loadOpOf(liftDesc(cd, cd.Info.SuperLift[i])), slot)
		g.code.Retire(slot)
	}
	g.code.Invoke(cf.INVOKESPECIAL, name, "<init>", anonCtorDesc(cd))
}

// inReifiedInline reports whether object expression cd is in an inline
// function with reified type parameters.
func inReifiedInline(cd *syntax.ClassDecl) bool {
	return cd.InlineFun != nil && reifiedInline(cd.InlineFun.Decl.(*syntax.FunDecl))
}

// objectCopy is the copy of an object expression's class for a copy of
// the inline function it is in, which is generated where the copy first
// creates its object; reified is set if the copy still operates on
// reified type parameters, those of the inline function the copy is in,
// whose copiers then copy it again.
type objectCopy struct {
	done, reified bool
}

// renamed is a class that nameObjects renamed, with its name and copy
// before, or the suspend member fun of one, whose continuation class it
// renamed, with its name before.
type renamed struct {
	cls  *types.ClassSym
	name string
	copy *objectCopy
	fun  *syntax.FunDecl
	lam  *syntax.Lambda // a lambda whose class the copy regenerates
}

// nameObjects names the copies of the classes of the object expressions
// in inline function d that keep accepts, and of its lambdas that
// keepLambda accepts, for a copy of d, as kotlinc names them:
// Caller$method$$inlined$d$1, numbered together in the order they are
// written. kotlinc regenerates an object's class at each call site if the
// call has reified type arguments, or if the object captures a
// crossinline parameter that the call passes a lambda: the copies are
// classes of their own, even if kc's, unlike kotlinc's, still take the
// lambda as a function object. A lambda's class, a @JvmSerializableLambda's
// too, is regenerated where its code uses the reified type arguments or
// captures such a parameter; otherwise the copy creates an object of the
// function's own class (see copyLambda and serialShared). The classes of the objects and the lambdas in a copied
// class or lambda that it regenerates are named after it, Copy$1. The
// classes are renamed until the copy ends (see restoreNames), so that its
// code, from the locals that hold the objects, uses the copies. The copies
// hold inlineMu, as does the classes' own file while it reads their names
// (see GenerateFile).
func (g *gen) nameObjects(d *syntax.FunDecl, keep func(*syntax.ObjectExpr) bool, keepLambda func(*syntax.Lambda) bool) {
	if g.shared.copies == nil {
		g.shared.copies = map[*types.ClassSym]*objectCopy{}
	}
	base := g.cls.Name + "$" + g.copyMethod() + "$$inlined$" + g.copyName(d)
	if g.shared.templates == nil {
		g.shared.templates = map[any]template{}
	}
	file := g.shared.opts.Inlines[d]
	tmpl := func(n any, name string, last int, direct bool) {
		if _, ok := g.shared.templates[n]; !ok {
			g.shared.templates[n] = template{name: name, file: file, direct: direct, last: last}
		}
	}
	var rename func(cd *syntax.ClassDecl, from, to string)
	rename = func(cd *syntax.ClassDecl, from, to string) {
		g.shared.renamed = append(g.shared.renamed, renamed{cls: cd.Sym, name: cd.Sym.Name, copy: g.shared.copies[cd.Sym]})
		cd.Sym.Name = to + strings.TrimPrefix(cd.Sym.Name, from)
		// The continuation classes of its suspend members are the copy's
		// own too, Copy$f$1, whose constructors take the copy.
		cont := func(fd *syntax.FunDecl) {
			if fd != nil && strings.HasPrefix(fd.Continuation, from+"$") {
				g.shared.renamed = append(g.shared.renamed, renamed{name: fd.Continuation, fun: fd})
				fd.Continuation = to + strings.TrimPrefix(fd.Continuation, from)
			}
		}
		for _, m := range cd.Members {
			switch m := m.(type) {
			case *syntax.ClassDecl:
				if m.Sym != nil {
					rename(m, from, to)
				}
			case *syntax.FunDecl:
				cont(m)
			case *syntax.PropDecl:
				cont(m.Getter)
				cont(m.Setter)
			}
		}
	}
	// nested names the classes of the object expressions, and the
	// regenerated lambdas, in the code of a copied class or lambda, after
	// it: Copy$1.
	var copied func(cd *syntax.ClassDecl, name string, direct bool)
	var copiedLambda func(l *syntax.Lambda, name string, direct bool)
	nested := func(name string, inspect func(func(any) bool), object bool) {
		n := 0
		inspect(func(m any) bool {
			switch x := m.(type) {
			case *syntax.ObjectExpr:
				if x.Decl.Sym != nil {
					n++
					copied(x.Decl, name+"$"+strconv.Itoa(n), false)
				}
			case *syntax.Lambda:
				if (regenerable(x) || serialLambda(x) && !x.Inline) && (keepLambda(x) || object && x.This) {
					n++
					copiedLambda(x, name+"$"+strconv.Itoa(n), false)
					return false
				}
			}
			return true
		})
	}
	copied = func(cd *syntax.ClassDecl, name string, direct bool) {
		tmpl(cd.Sym, cd.Sym.Name, cd.End.Line, direct)
		rename(cd, cd.Sym.Name, name)
		g.shared.copies[cd.Sym] = &objectCopy{}
		nested(name, func(f func(any) bool) { syntax.InspectClass(cd, f) }, true)
	}
	copiedLambda = func(l *syntax.Lambda, name string, direct bool) {
		if g.shared.regen == nil {
			g.shared.regen = map[*syntax.Lambda]string{}
		}
		last := l.P.Line
		if l.Body != nil {
			last = max(last, l.Body.End.Line)
		}
		tmpl(l, g.shared.opts.Lambdas[l], last, direct)
		g.shared.renamed = append(g.shared.renamed, renamed{lam: l, name: g.shared.regen[l]})
		g.shared.regen[l] = name
		nested(name, func(f func(any) bool) {
			syntax.Inspect(l.Body, f)
		}, false)
	}
	next := func() string {
		var name string
		for name == "" || g.file.Named[name] {
			g.shared.count[base]++
			name = base + "$" + strconv.Itoa(g.shared.count[base])
		}
		return name
	}
	visit := func(n any) bool {
		switch x := n.(type) {
		case *syntax.ObjectExpr:
			if x.Decl.Sym == nil || !keep(x) {
				return true
			}
			copied(x.Decl, next(), true)
		case *syntax.Lambda:
			if (regenerable(x) || serialLambda(x) && !x.Inline) && keepLambda(x) {
				copiedLambda(x, next(), true)
				return false
			}
		}
		return true
	}
	inspectFun(d, visit)
}

// funRef reports whether x is a reference to a function, bound or not,
// whose class in an inline function the function's copies create objects
// of, as kotlinc's (see copyLambda): one that binds nothing is a
// singleton, and one that binds a receiver takes it, as the copy has it.
func funRef(x *syntax.Lambda) bool {
	return x.Ref != nil && x.KFun != nil && x.KProp == nil && x.KFunClass != "" && x.SAM == nil && !x.Suspend && !x.Composable &&
		x.Class == "" && x.SerialClass == ""
}

// regenerable reports whether lambda x, in an inline function, is a
// plain lambda, of a function type or converted to a fun interface, whose
// class the function's copies regenerate or create objects of (see
// copyLambda).
func regenerable(x *syntax.Lambda) bool {
	return !x.Inline && x.Ref == nil && x.KFun == nil && x.KProp == nil && !x.Suspend && !x.Composable &&
		x.Class == "" && x.SerialClass == "" && x.KFunClass == "" && !varArity(x)
}

// usesReified reports whether the code of lambda x operates on the
// reified type parameters of inline function d, as kotlinc's markers do:
// its copies with type arguments for them regenerate the lambda's class.
func usesReified(x *syntax.Lambda, d *syntax.FunDecl) bool {
	if d.Sym == nil {
		return false
	}
	var mentions func(t types.Type) bool
	mentions = func(t types.Type) bool {
		if t.IsParam() {
			p := t.Param()
			return p.Reified && p.Owner == d.Sym
		}
		for i := range t.A.Len() {
			if mentions(t.A.Get(i).T) {
				return true
			}
		}
		return false
	}
	found := false
	var visit func(n any) bool
	visit = func(n any) bool {
		switch n := n.(type) {
		case *syntax.ObjectExpr:
			if n.Decl != nil {
				syntax.InspectClass(n.Decl, visit)
			}
		case *syntax.Is:
			found = found || mentions(n.Target)
		case *syntax.As:
			found = found || mentions(n.Target)
		case *syntax.ClassLit:
			found = found || !n.Bound && mentions(n.Class)
		case *syntax.Call:
			for _, t := range n.Reified {
				found = found || mentions(t)
			}
		case *syntax.Member:
			for _, t := range n.Reified {
				found = found || mentions(t)
			}
		}
		return !found
	}
	syntax.Inspect(x.Body, visit)
	return found
}

// restoreNames restores the names, and copies, of the classes renamed
// after the first n renames.
func (g *gen) restoreNames(n int) {
	r := g.shared.renamed
	for i := len(r) - 1; i >= n; i-- {
		if r[i].lam != nil {
			if r[i].name == "" {
				delete(g.shared.regen, r[i].lam)
			} else {
				g.shared.regen[r[i].lam] = r[i].name
			}
			continue
		}
		if r[i].fun != nil {
			r[i].fun.Continuation = r[i].name
			continue
		}
		r[i].cls.Name = r[i].name
		if r[i].copy != nil {
			g.shared.copies[r[i].cls] = r[i].copy
		} else {
			delete(g.shared.copies, r[i].cls)
		}
	}
	g.shared.renamed = r[:n]
}

// copyObject generates the copy of the class of object expression cd, as
// nameObjects named it, with the type arguments of the copy being
// generated, and reports whether it still operates on reified type
// parameters.
func (g *gen) copyObject(cd *syntax.ClassDecl) bool {
	saved := map[*types.VarSym]int{}
	for _, v := range cd.Captures {
		saved[v] = g.slot(v)
	}
	defer g.restoreSlots(saved)
	used := false
	// The class is of the function's file, as its template, whose SMAP
	// maps the lines of the caller's code it inlines (see regenSrc); one
	// that kc copied without a template is of the caller's, whose SMAP maps
	// the copy's lines.
	cg := &gen{file: g.file, shared: g.shared, copied: g.copyStack(), lambdaReified: g.reifiedSubst(), reifiedUse: &used, noLines: g.noLines, lines: g.lines.inLambda()}
	if r := g.regenOf(cd.Sym); r != nil {
		cg.regen, cg.lines = r, nil
	}
	out := cg.classes(cd, nil)
	c := g.shared.classes[cd.Sym.Name]
	h := kmeta.WriteClass(cg.classMeta(cd))
	if g.publicInline && !g.inPrivateClass() || g.owner != nil && publicABI(g.owner.Decl) {
		h.XI |= kmeta.XIPublicABI
	}
	delete(g.shared.classes, c.Name) // added again, with what the class is in
	g.localClass(c, g.cls, g.code.Name(), g.code.Desc(), cd.P.Line, h)
	c.InnerClasses[len(c.InnerClasses)-1].Access |= cf.AccPublic
	g.cls.InnerClasses[len(g.cls.InnerClasses)-1].Access |= cf.AccPublic
	for _, o := range out[1:] {
		g.shared.later = append(g.shared.later, o.Name)
	}
	return used
}

// storeCaptures stores the captures, in the constructor's parameters, in
// their fields.
func (g *gen) storeCaptures(cd *syntax.ClassDecl) {
	for _, v := range cd.Captures {
		if !hasField(cd, v) {
			continue
		}
		g.code.Local(cf.ALOAD, 0)
		g.code.Local(storageLoadOp(v), g.slot(v))
		g.code.FieldInsn(cf.PUTFIELD, cd.Sym.Name, captureField(cd, v), storageDesc(v))
	}
}

// loadCaptures copies the captures of class cd, of the instance in local
// self, to locals, which the captured variables' slots become: those of
// the class whose method is being generated, or of an inlined member's
// receiver.
func (g *gen) loadCaptures(cd *syntax.ClassDecl, self int) {
	for _, v := range cd.Captures {
		if !hasField(cd, v) {
			continue // only its constructor uses it
		}
		d := storageDesc(v)
		slot := g.code.AllocLocal(d)
		g.code.Local(cf.ALOAD, self)
		if v == cd.OuterThis && cd.Sym.Inner && !cd.Sym.Local && !cd.Sym.Anonymous && (g.publicInline || g.cls.Name != cd.Sym.Name) {
			// A copy of a public inline function, which can be in
			// another package, reads this$0 through its accessor.
			g.shared.outers[cd.Sym] = true
			g.code.Invoke(cf.INVOKESTATIC, cd.Sym.Name, outerAccessor, "(L"+cd.Sym.Name+";)"+d)
		} else {
			g.code.FieldInsn(cf.GETFIELD, cd.Sym.Name, captureField(cd, v), d)
		}
		if v.Boxed() {
			g.code.Local(cf.ASTORE, slot)
		} else {
			g.code.Local(storeOp(v.Type), slot)
		}
		g.setSlot(v, slot)
	}
	if cd.Sym.Inner {
		g.outerCaptures(cd)
	}
}

// outerCaptures copies, in the code of inner class cd of a local class or
// an object expression's class, or of an inner class of one, that class's
// captures to locals, from its instance, as kotlinc reads them:
// this$0.$x, or this$0.this$0.$x. cd.OuterThis is in its slot.
func (g *gen) outerCaptures(cd *syntax.ClassDecl) {
	o, od := outerLocal(cd)
	if od == nil {
		return
	}
	for _, v := range od.Captures {
		if !hasField(od, v) {
			continue
		}
		d := storageDesc(v)
		g.code.Local(cf.ALOAD, g.slot(cd.OuterThis))
		for k := cd.Sym.Outer; k != o; k = k.Outer {
			g.code.FieldInsn(cf.GETFIELD, k.Name, "this$0", desc(k.Outer.This()))
		}
		g.code.FieldInsn(cf.GETFIELD, o.Name, captureField(od, v), d)
		slot := g.code.AllocLocal(d)
		if v.Boxed() {
			g.code.Local(cf.ASTORE, slot)
		} else {
			g.code.Local(storeOp(v.Type), slot)
		}
		g.setSlot(v, slot)
	}
}

// outerLocal returns the local class or object expression's class that
// inner class cd is in, through other inner classes, and its declaration,
// or nils.
func outerLocal(cd *syntax.ClassDecl) (*types.ClassSym, *syntax.ClassDecl) {
	if !cd.Sym.Inner {
		return nil, nil
	}
	o := cd.Sym.Outer
	for o != nil && o.Inner {
		o = o.Outer
	}
	if o == nil || !o.Anonymous && !o.Local {
		return nil, nil
	}
	return o, o.Decl.(*syntax.ClassDecl)
}

func storageLoadOp(v *types.VarSym) byte {
	if v.Boxed() {
		return cf.ALOAD
	}
	return loadOp(v.Type)
}

// copyMethod returns the name of the method being generated as the names
// of the classes of the copies of inline functions in it have it, as
// kotlinc's: special for a constructor, a static initializer and a
// property's accessor, whose names in kotlinc's IR are <init>, <clinit>
// and <get-p>.
func (g *gen) copyMethod() string {
	n := g.code.Name()
	if strings.HasPrefix(n, "<") {
		return "special"
	}
	if _, ok := accessorProperty(strings.TrimSuffix(g.prefix, "$lambda")); ok {
		return "special"
	}
	return n
}

// hasField reports whether the class of local class or object expression
// cd keeps its capture v in a field: see LocalInfo.FieldCaps.
func hasField(cd *syntax.ClassDecl, v *types.VarSym) bool {
	// (A class in an inline function keeps them all: its copies capture
	// what the lambdas inlined into them use.)
	return cd.Info == nil || cd.Info.FieldCaps == nil || cd.InlineFun != nil || cd.Info.FieldCaps[v]
}

// enclosingInit returns cd's LocalInfo.EnclosingInit.
func enclosingInit(cd *syntax.ClassDecl) *syntax.ClassDecl {
	if cd.Info == nil {
		return nil
	}
	return cd.Info.EnclosingInit
}
