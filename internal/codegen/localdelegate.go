package codegen

import (
	"slices"
	"strconv"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Local delegated properties' accessors.
//
// As kotlinc's, a local delegated property val x by d declared in f has a
// getter, and a var a setter, that are private static methods of the
// class being generated, named and numbered as f's lambdas are
// (f$lambda$1), where x is declared, after its delegate is evaluated. The
// getter takes the delegate, $x$delegate, and calls its getValue; the
// setter also takes the value, <set-?>, and calls setValue. Reading x
// passes the hidden local that holds the delegate to the getter, and
// code in another class, an object's or a lambda's, calls it through an
// accessor, access$f$lambda$1. In the code of inline functions, whose
// copies kotlinc names otherwise, the accessors' calls stay inlined
// where x is used.

// localAccessor is where a local delegated property's accessors are.
type localAccessor struct {
	owner            string // the class whose static methods they are
	iface            bool   // an interface's
	get, set         string // the methods' names: set for a var
	getDesc, setDesc string
}

// localAccessors generates the accessors of local delegated property s,
// whose delegate the local DelegateSym holds, unless the code being
// generated inlines them (see above).
func (g *gen) localAccessors(s *syntax.VarStmt) {
	if s.Get == nil || s.Get.Sym == nil || s.Get.Sym.Suspend || s.Set != nil && (s.Set.Sym == nil || s.Set.Sym.Suspend) ||
		g.publicInline || g.privateInline || len(g.srcInl) > 0 || len(g.copied) > 0 || g.regen != nil ||
		g.copyThis != nil || g.inlineSingletons || g.lambdaReified != nil || g.compose != nil || g.lines != nil {
		return
	}
	d, t := s.DelegateSym, s.Sym.Type
	la := &localAccessor{owner: g.cls.Name, iface: g.inInterface()}
	key := g.cls.Name + "." + g.prefix
	next := func() string {
		n := g.prefix + "$" + strconv.Itoa(g.shared.count[key])
		g.shared.count[key]++
		return n
	}
	la.get, la.getDesc = next(), "("+desc(d.Type)+")"+desc(t)
	if s.Set != nil {
		la.set, la.setDesc = next(), "("+desc(d.Type)+desc(t)+")V"
	}
	g.localAccessor(s, la.get, la.getDesc, false)
	if s.Set != nil {
		g.localAccessor(s, la.set, la.setDesc, true)
	}
	if g.shared.localAccessors == nil {
		g.shared.localAccessors = map[*types.VarSym]*localAccessor{}
	}
	g.shared.localAccessors[s.Sym] = la
}

// localAccessor generates the getter, or the setter if set, of local
// delegated property s: method name of descriptor d.
func (g *gen) localAccessor(s *syntax.VarStmt, name, d string, set bool) {
	access := uint16(cf.AccPrivate | cf.AccStatic | cf.AccFinal)
	if g.inInterface() {
		access &^= cf.AccFinal // interface methods can't be final
	}
	dv, t := s.DelegateSym, s.Sym.Type
	lc := &lambdaCtx{slots: map[*types.VarSym]int{}, fun: true}
	lg := &gen{file: g.file, cls: g.cls, owner: g.owner, shared: g.shared, prefix: name + "$lambda", lam: lc, noLines: g.noLines}
	lg.code = g.cls.NewMethod(access, name, d)
	mr := g.cls.LastMethod()
	lc.slots[dv] = lg.code.AllocLocal(desc(dv.Type))
	if g.noLines == 0 {
		lg.code.NameLocal(lc.slots[dv], "$"+s.Sym.Name+"$delegate")
	}
	call := s.Get
	if set {
		v := s.ValueSym
		lc.slots[v] = lg.code.AllocLocal(desc(t))
		if g.noLines == 0 {
			lg.code.NameLocal(lc.slots[v], "<set-?>")
		}
		call = s.Set
	}
	lg.line(s.P)
	if set {
		lg.retType = types.UnitType
		lg.expr(call)
		lg.pop(call.T)
		lg.code.Op(cf.RETURN)
	} else {
		lg.retType = t
		lg.expr(call)
		lg.coerce(call.T, t)
		lg.ret(t)
	}
	lg.check()
	g.signLocalAccessor(mr, s, d, set)
}

// signLocalAccessor gives mr, accessor d of local delegated property s,
// its generic signature, which declares the type parameters that its
// types use, as kotlinc's.
func (g *gen) signLocalAccessor(mr cf.MemberRef, s *syntax.VarStmt, d string, set bool) {
	var tps []*types.TypeParamSym
	var see func(t types.Type)
	see = func(t types.Type) {
		t.Has(func(u types.Type) bool {
			if u.K == types.TypeParam && !slices.Contains(tps, u.Param()) {
				tps = append(tps, u.Param())
				for _, b := range u.Param().Bounds {
					see(b)
				}
			}
			return false
		})
	}
	dv, t := s.DelegateSym, s.Sym.Type
	see(dv.Type)
	see(t)
	parts := []sigPart{typedPart(dv.Type, nil)}
	ret := typedPart(t, s.Type)
	if set {
		parts, ret = append(parts, typedPart(t, s.Type)), sigPart{t: types.UnitType}
	}
	if sig := methodSig(tps, parts, ret, d, 0, inParam); sig != "" {
		mr.SetSignature(sig)
	}
	if g.shared.opts.JavaParameters {
		names := []cf.ParamName{{Name: "$" + s.Sym.Name + "$delegate"}}
		if set {
			names = append(names, cf.ParamName{Name: "<set-?>"})
		}
		mr.NameParams(names...)
	}
}

// localAccessorOf returns the accessors of local delegated property v, or
// nil if its uses call getValue and setValue themselves.
func (g *gen) localAccessorOf(v *types.VarSym) *localAccessor {
	return g.shared.localAccessors[v]
}

// callLocalAccessor calls accessor name, of descriptor d, of la, with its
// arguments on the stack.
func (g *gen) callLocalAccessor(la *localAccessor, name, d string) {
	switch {
	case la.owner == g.cls.Name && la.iface:
		g.code.InvokeStaticInterface(la.owner, name, d)
	case la.owner == g.cls.Name:
		g.code.Invoke(cf.INVOKESTATIC, la.owner, name, d)
	default:
		// From an object's or a lambda's class: through an accessor, as
		// the method is private.
		g.shared.methods[privateMethod{class: la.owner, name: name, desc: d, static: true}] = true
		g.code.Invoke(cf.INVOKESTATIC, la.owner, "access$"+name, d)
	}
}
