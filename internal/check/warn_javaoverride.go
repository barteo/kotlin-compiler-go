package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// This file reports kotlinc's WRONG_TYPE_FOR_JAVA_OVERRIDE
// (FirOverrideJavaNullabilityWarningChecker): an override of a Java
// method whose types the nullability that Java annotations kotlinc only
// warns by (types.WarnNull, see jsr305.go), or the mutability
// (types.WarnMut), doesn't allow. With them, the
// Java method's result is a type the override's must be a subtype of, and
// its parameters' types the override's must be: fun get(): T of a
// T get() that a @Nonnull default makes not null, T & Any, may return
// null, and fun set(x: T) of a void set(T x) takes a nullable value where
// the method doesn't.
//
// As the other warnings, each is judged only where kc's types make it
// certain: by the top of the types, of a result or parameter that is a
// platform type in the Java method, the override's written as nullable or
// a type parameter that may be (a bare T), and, for a parameter that the
// annotations make nullable, written as one that can't be null.

// javaOverrideWarning reports override fd of the methods over.
func (c *Checker) javaOverrideWarning(fd *syntax.FunDecl, over []*types.FunSym) {
	f := fd.Sym
	for _, g := range over {
		if !isJavaClass(g.Owner) {
			if c.inferredNotNullOverride(f, g, over) {
				c.warnf(modPos(fd.Written, "override", fd.P), "WRONG_TYPE_FOR_JAVA_OVERRIDE", "override '%s' has incorrect nullability/mutability in its signature compared to the overridden declaration in '%s'", f.Name, g.Owner.DisplayName())
				return
			}
			continue
		}
		if len(g.Params) != len(f.Params) {
			continue
		}
		// Only those it overrides directly: not one that another of
		// them, of a subclass of its class, overrides.
		if slices.ContainsFunc(over, func(h *types.FunSym) bool { return h.Owner != g.Owner && h.Owner.IsSubclassOf(g.Owner) }) {
			continue
		}
		// With the nullability for warnings it inherits from those it
		// overrides.
		if c.wrongJavaOverride(f, c.enhancedOverrides(g.Owner, []*types.FunSym{g})[0]) {
			c.warnf(modPos(fd.Written, "override", fd.P), "WRONG_TYPE_FOR_JAVA_OVERRIDE", "override '%s' has incorrect nullability/mutability in its signature compared to the overridden declaration in '%s'", f.Name, g.Owner.DisplayName())
			return
		}
	}
}

// inferredNotNullOverride reports whether f gives a nullable result in
// place of g's, a Kotlin function it overrides directly whose result type
// is inferred from an expression body that Java annotations only warn is
// not null: of open fun g() = J.foo(), a @NonNull foo in warning mode,
// override fun g(): Foo?.
func (c *Checker) inferredNotNullOverride(f, g *types.FunSym, over []*types.FunSym) bool {
	d, ok := g.Decl.(*syntax.FunDecl)
	if !ok || d.Ret != nil || d.ExprBody == nil || !g.Ret.P || !mayBeNullWritten(f.Ret) {
		return false
	}
	if slices.ContainsFunc(over, func(h *types.FunSym) bool { return h.Owner != g.Owner && h.Owner.IsSubclassOf(g.Owner) }) {
		return false
	}
	return c.warnOfExpr(d.ExprBody) == types.WarnNotNull
}

// wrongJavaOverride reports whether f's types are not those that the
// warning-level nullability of g, a Java method it overrides, allows: at
// their top, and inside them, where the annotations give their type
// arguments or elements nullability (types.FunSym.WarnRetType,
// types.VarSym.WarnElems), f's result must be a subtype of g's, and its
// parameters' types g's, as K2 compares them, a Java collection being
// both the mutable collection and the read-only one.
func (c *Checker) wrongJavaOverride(f, g *types.FunSym) bool {
	if g.Ret.P && g.WarnRet == types.WarnNotNull && mayBeNullWritten(f.Ret) {
		return true
	}
	// A read-only collection result of a method whose mutability
	// annotation, @Mutable, makes it the mutable one.
	if g.WarnRetMut == types.WarnMutable && f.Ret.K == types.Class && f.Ret.C.Mutable != nil && !f.Ret.P {
		return true
	}
	if e := g.WarnRetType; e != nil && c.certainElems(f.Ret, *e) && !c.subtype(f.Ret.NonNull(), e.NonNull()) {
		return true
	}
	for i, p := range g.Params {
		t := f.Params[i].Type
		// A read-only collection where the annotations make the
		// parameter the mutable one, or the other way round.
		if t.K == types.Class && !t.P && !t.F && (p.WarnMut == types.WarnMutable && t.C.Mutable != nil || p.WarnMut == types.WarnReadOnly && t.C.ReadOnly != nil) {
			return true
		}
		if !p.Type.P {
			continue
		}
		switch p.WarnNull {
		case types.WarnNotNull:
			if mayBeNullWritten(t) {
				return true
			}
		case types.WarnNullable:
			if definitelyNonNull(t) {
				return true
			}
		}
		if e := p.WarnElems; e != nil && c.certainElems(t, *e) {
			if u, v := t.NonNull(), invariantArrays(e.NonNull()); !c.subtype(u, v) || !c.subtype(v, u) {
				return true
			}
		}
	}
	return false
}

// certainElems reports whether t, a type of an override, and e, that of
// the Java method it overrides for warnings, can be compared inside: of
// the same class, without type parameters or types kc couldn't resolve.
func (c *Checker) certainElems(t, e types.Type) bool {
	return t.K == types.Class && e.K == types.Class && t.A != nil && e.A != nil && !t.P &&
		!t.HasParams() && !e.HasParams() && !hasInvalid(t, 0) && !hasInvalid(e, 0)
}

// invariantArrays returns t, a Java type, with its arrays' elements
// invariant: K2's Array<(out) String> of a String[] is both Array<String>
// and Array<out String>, so the same as an override's Array<String>.
func invariantArrays(t types.Type) types.Type {
	if t.K != types.Class || t.A == nil || t.A.Len() == 0 {
		return t
	}
	args := slices.Clone(t.A.List)
	for i, a := range args {
		a.T = invariantArrays(a.T)
		if t.C.Array && a.V == types.Out {
			a.V = types.Inv
		}
		args[i] = a
	}
	u := types.GenericType(t.C, args)
	u.N, u.P, u.F, u.Q, u.M = t.N, t.P, t.F, t.Q, t.M
	return u
}

// mayBeNullWritten reports whether t, a type of a Kotlin declaration, may
// be null: nullable, or a type parameter whose bound is.
func mayBeNullWritten(t types.Type) bool {
	return t.K != types.Invalid && !t.P && types.MayBeNull(t)
}
