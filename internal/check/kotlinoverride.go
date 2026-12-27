package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// kotlinEnhancedOverrides replaces each Java method of ms that overrides
// Kotlin members with a copy whose platform types take their nullability
// from those members' types, as K2's signature enhancement does: a type
// of theirs that can't be null makes the Java method's not null, and one
// marked nullable makes it nullable, at the top of the result's and the
// parameters' types and in their type arguments. So HashMap's put(K, V)
// returns the V? of MutableMap's put, and a Java class's String foo()
// that implements a Kotlin interface's fun foo(): String? returns a
// String?. A type parameter T of theirs, which may stand for a nullable
// type, gives nothing: the Java method's T stays a platform type. A
// result takes not null where any of the members says so, else nullable
// where any does (a covariant position); a parameter or a type argument
// only what all of them say. What enhancedOverrides gave a type already,
// from annotations, the Java method's or those of the Java methods it
// overrides, stays.
func (c *Checker) kotlinEnhancedOverrides(ms []*types.FunSym) []*types.FunSym {
	var out []*types.FunSym
	for i, f := range ms {
		if f.Static || f.Owner == nil || f.Name == "<init>" || !(isJavaClass(f.Owner) || f.Platform && f.Owner.Java != nil) {
			continue
		}
		if !platformIn(f.Ret) && !slices.ContainsFunc(f.Params, func(p *types.VarSym) bool { return platformIn(p.Type) }) {
			continue
		}
		gs := c.kotlinOverridden(f)
		if len(gs) == 0 {
			continue
		}
		var fo *types.FunSym
		copyF := func() {
			if fo == nil {
				cp := *f
				cp.Params = slices.Clone(f.Params)
				fo = &cp
			}
		}
		if !f.MergedRet && !f.MarkedRet {
			rets := make([]types.Type, len(gs))
			for k, g := range gs {
				rets[k] = g.ret
			}
			if r := enhanceFromKotlin(f.Ret, rets, true); r != f.Ret {
				copyF()
				fo.Ret = r
			}
		}
		for j, p := range f.Params {
			if p.Merged || !platformIn(p.Type) {
				continue
			}
			ps := make([]types.Type, len(gs))
			for k, g := range gs {
				ps[k] = g.params[j]
			}
			if t := enhanceFromKotlin(p.Type, ps, false); t != p.Type {
				copyF()
				v := *p
				v.Type = t
				fo.Params[j] = &v
			}
		}
		if fo == nil {
			continue
		}
		if out == nil {
			out = slices.Clone(ms)
		}
		out[i] = fo
	}
	if out == nil {
		return ms
	}
	return out
}

// kotlinSig is the signature of a Kotlin member that a Java method
// overrides, as the Java method's class sees it: its result's and its
// parameters' types, with the type arguments the class gives its
// supertype.
type kotlinSig struct {
	ret    types.Type
	params []types.Type
}

// kotlinOverridden returns the members of the Kotlin supertypes of Java
// method f's class, the built-in collection types' among them, and the
// JDK's members of predefined nullability, that f overrides: of its name, parameters and type parameters, by descriptor
// or through the type arguments its class gives them (see
// substOverrides).
func (c *Checker) kotlinOverridden(f *types.FunSym) []kotlinSig {
	var gs []kotlinSig
	desc := jvmDesc(f)
	f.Owner.Supertypes(func(s *types.ClassSym) bool {
		// And a JDK class's members that K2 enhances by its predefined
		// nullability (see jdkEnhancements), which their overrides take
		// too: a HashMap subclass's compute returns Map's V?.
		if s == f.Owner || isJavaClass(s) && jdkEnhancements[s.Name][f.Name] == nil {
			return true
		}
		for _, g := range s.Methods[f.Name] {
			if g.Static || g.Private || g.Ext || len(g.Params) != len(f.Params) || len(g.TypeParams) != len(f.TypeParams) {
				continue
			}
			// Of a Java class, or a member of a Kotlin collection type that
			// only its Java interface declares, as Map's compute, only one
			// of predefined nullability.
			if _, ok := jdkEnhancements[s.Name][g.Name][len(g.Params)]; (isJavaClass(s) || g.Platform) && !ok {
				continue
			}
			if d := jvmDesc(g); (d == "" || d != desc) && !c.substOverrides(f, g) {
				continue
			}
			sig := kotlinSig{ret: g.Ret, params: make([]types.Type, len(g.Params))}
			for j, p := range g.Params {
				sig.params[j] = p.Type
			}
			if sub := c.memberSubst(f.Owner.This(), g.Owner); sub != nil {
				sig.ret = sub.Apply(sig.ret)
				for j, p := range sig.params {
					sig.params[j] = sub.ApplyIn(p)
				}
			}
			gs = append(gs, sig)
		}
		return true
	})
	return gs
}

// sameShape reports whether t, a Java method's type, and u, a Kotlin
// member's, are types of one kind and class, or of a collection's
// read-only and mutable forms, whose nullability K2 merges: not a Java
// FunctionN and the Kotlin function type of more than 22 parameters it
// stands for.
func sameShape(t, u types.Type) bool {
	if t.K != u.K {
		return false
	}
	if t.K != types.Class {
		return true
	}
	return u.C == t.C || t.C.ReadOnly == u.C || u.C.ReadOnly == t.C
}

// platformIn reports whether t, or one of its type arguments, is a
// platform type.
func platformIn(t types.Type) bool {
	if t.P {
		return true
	}
	if t.K == types.Class && t.A != nil {
		for _, a := range t.A.List {
			if a.V != types.Star && platformIn(a.T) {
				return true
			}
		}
	}
	return false
}

// enhanceFromKotlin returns t, a Java method's type, with the nullability
// that us, the types of the Kotlin members it overrides there, give its
// platform parts (see kotlinEnhancedOverrides). covariant is set for a
// result's top: there one of us that can't be null wins over one that
// is nullable.
func enhanceFromKotlin(t types.Type, us []types.Type, covariant bool) types.Type {
	shaped := slices.DeleteFunc(slices.Clone(us), func(u types.Type) bool { return !sameShape(t, u) })
	if len(shaped) == 0 || !covariant && len(shaped) != len(us) {
		return t
	}
	us = shaped
	if t.P {
		notNull, nullable := 0, 0
		for _, u := range us {
			switch {
			case u.P || u.K == types.Invalid:
			case u.N:
				nullable++
			case definitelyNonNull(u):
				notNull++
			}
		}
		switch {
		case covariant && notNull > 0 || !covariant && notNull == len(us):
			coll := javaCollection(t)
			t = t.NonNull()
			t.F = coll
		case covariant && nullable > 0 || !covariant && nullable == len(us):
			t = nullableJava(t)
		}
	}
	if t.K != types.Class || t.A == nil || slices.ContainsFunc(us, func(u types.Type) bool { return u.A == nil || u.A.Len() != t.A.Len() }) {
		return t
	}
	// The type arguments, which all the members must agree on: a Java
	// List<T> for a Kotlin List<T?> is a List<T?>.
	args := slices.Clone(t.A.List)
	changed := false
	for i, a := range args {
		if a.V == types.Star || !platformIn(a.T) {
			continue
		}
		var uas []types.Type
		for _, u := range us {
			if ua := u.A.Get(i); ua.V != types.Star {
				uas = append(uas, ua.T)
			}
		}
		if len(uas) != len(us) {
			continue
		}
		if e := enhanceFromKotlin(a.T, uas, false); e != a.T {
			args[i].T, changed = e, true
		}
	}
	if changed {
		t.A = types.MakeArgs(args)
	}
	return t
}
