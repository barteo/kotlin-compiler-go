package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// delegationHidesWarnings reports DELEGATED_MEMBER_HIDES_SUPERTYPE_OVERRIDE
// for class d, as kotlinc: each member that delegation to an interface
// implements, where another supertype has an implementation of it that
// overrides the interface's (one of a class or interface that isn't the
// interface or its supertype). Delegation, not that override, wins. A
// library's member counts too, Java's AbstractList's remove(int) as
// removeAt. But, as with kotlinc, not a Java class's member that a
// superclass inherits along with the interface again: not one a library's
// Kotlin class inherits so, as AbstractMutableList's of
// java.util.AbstractList, nor one of a type parameter's type, as its set.
func (c *Checker) delegationHidesWarnings(d *syntax.ClassDecl) {
	cls := d.Sym
	// relisted reports whether cls inherits o, a Java class's member of
	// interface iface, through a Kotlin superclass that lists iface, or a
	// supertype of it, again, which kotlinc takes for the interface's
	// member: a library's class always, the program's only where o
	// returns a type parameter's type (Java's E set(int, E)).
	relisted := func(iface *types.ClassSym, o *types.FunSym) bool {
		if !isJavaClass(o.Owner) {
			return false
		}
		found := false
		cls.Supertypes(func(s *types.ClassSym) bool {
			found = s != cls && !isJavaClass(s) && !s.Interface && s.IsSubclassOf(o.Owner) &&
				slices.ContainsFunc(s.Interfaces, func(t *types.ClassSym) bool { return iface.IsSubclassOf(t) }) &&
				(s.External || o.Ret.K == types.TypeParam)
			return !found
		})
		return found
	}
	// hides returns, of the members over a delegated member of interface
	// iface overrides, with whether they are final, one that no other
	// overrides that is an implementation from elsewhere, or nil. With a
	// final one, it is an error (OVERRIDING_FINAL_MEMBER_BY_DELEGATION).
	hides := func(iface *types.ClassSym, ret types.Type, over []*types.FunSym, final []bool) *types.FunSym {
		if slices.Contains(final, true) {
			return nil
		}
		for _, o := range over {
			if o.Abstract || iface.IsSubclassOf(o.Owner) || relisted(iface, o) {
				continue
			}
			// Nor a Java member of a subclass of result, as
			// NavigableMap's reversed() of SortedMap's.
			if isJavaClass(o.Owner) && ret.K == types.Class && o.Ret.K == types.Class && o.Ret.C.Name != ret.C.Name &&
				o.Ret.C.IsSubclassOf(ret.C) && !ret.C.IsSubclassOf(o.Ret.C) {
				continue
			}
			if !slices.ContainsFunc(over, func(h *types.FunSym) bool { return h.Owner != o.Owner && h.Owner.IsSubclassOf(o.Owner) }) {
				return o
			}
		}
		return nil
	}
	report := func(f, o string) {
		c.warnf(d.P, "DELEGATED_MEMBER_HIDES_SUPERTYPE_OVERRIDE", "Delegated member '%s' hides supertype override '%s'. Specify proper override explicitly.", f, o)
	}
	// javaImpls returns the methods of the Java classes cls extends named
	// jvm, of parameters of primitive shape: a built-in member's of
	// another JVM name, as remove(int) is MutableList's removeAt.
	javaImpls := func(jvm, shape string) []*types.FunSym {
		var out []*types.FunSym
		cls.Supertypes(func(s *types.ClassSym) bool {
			if isJavaClass(s) && !s.Interface {
				for _, g := range s.Methods[jvm] {
					if !g.Static && !g.Private && primitiveShape(jvmDesc(g)) == shape {
						out = append(out, g)
					}
				}
			}
			return true
		})
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(cls.Methods)) {
		for _, f := range cls.Methods[name] {
			dl, ok := f.Decl.(*syntax.Delegated)
			// A Java interface's keySet() is the property keys.
			if !ok || dl.Super == nil || dl.Super.T.K != types.Class || f.Ext || f.Static || f.Name != "remove" && renamedJDK(f) {
				continue
			}
			over := c.overridden(cls, f)
			switch f.Name {
			case "removeAt":
				over = append(slices.Clone(over), javaImpls("remove", "I")...)
			case "remove":
				// Not a Java List's remove(int), which is removeAt.
				over = slices.DeleteFunc(slices.Clone(over), func(o *types.FunSym) bool { return isJavaClass(o.Owner) && renamedJDK(o) })
			}
			var final []bool
			for _, o := range over {
				switch od := o.Decl.(type) {
				case *syntax.FunDecl:
					final = append(final, isFinal(od.Modifiers, o.Owner))
				case *syntax.Delegated:
					final = append(final, false)
				default:
					// A library's: unknown of the program's others.
					final = append(final, !o.Owner.External || o.Final)
				}
			}
			if o := hides(dl.Super.T.C, f.Ret, over, final); o != nil {
				report(renderFun(f), renderFun(o))
			}
		}
	}
	for _, p := range cls.Props {
		dl, ok := p.Decl.(*syntax.Delegated)
		if !ok || dl.Super == nil || dl.Super.T.K != types.Class {
			continue
		}
		// Each as a getter, of its owner.
		var over []*types.FunSym
		var final []bool
		for _, o := range c.overriddenProps(cls, p) {
			over = append(over, &types.FunSym{Name: p.Name, Owner: o.owner, Abstract: o.abstract, Ret: o.t})
			final = append(final, o.final)
		}
		if jvm, ok := builtinJVMNames[p.Name]; ok && p.Name != "removeAt" {
			for _, g := range javaImpls(jvm, "") {
				over = append(over, g)
				final = append(final, g.Final)
			}
		}
		if o := hides(dl.Super.T.C, p.Type, over, final); o != nil {
			kind := "val"
			if p.Mutable {
				kind = "var"
			}
			report(kind+" "+p.Name+": "+p.Type.String(), kind+" "+p.Name)
		}
	}
}

// renderFun renders function f as kotlinc's messages do, roughly:
// fun foo(x: Int): T.
func renderFun(f *types.FunSym) string {
	var b strings.Builder
	b.WriteString("fun ")
	if len(f.TypeParams) > 0 {
		names := make([]string, len(f.TypeParams))
		for i, tp := range f.TypeParams {
			names[i] = tp.Name
		}
		fmt.Fprintf(&b, "<%s> ", strings.Join(names, ", "))
	}
	b.WriteString(f.Name)
	b.WriteString("(")
	for i, p := range f.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s: %s", p.Name, p.Type)
	}
	fmt.Fprintf(&b, "): %s", f.Ret)
	return b.String()
}
