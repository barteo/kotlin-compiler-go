package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// paramNameWarnings reports PARAMETER_NAME_CHANGED_ON_OVERRIDE, as
// kotlinc's FirOverrideChecker: a parameter of override fd that the
// function it directly overrides names otherwise, for each such function
// whose parameter names are stable, a Kotlin function's. A Java method's
// aren't: through a Java override in between, nothing is reported.
func (c *Checker) paramNameWarnings(fd *syntax.FunDecl, over []*types.FunSym) {
	for _, o := range over {
		if !stableParamNames(o) || len(o.Params) != len(fd.Params) || overriddenByAnother(o, over) {
			continue
		}
		for i, p := range fd.Params {
			if q := o.Params[i].Name; q != "" && p.Name != q {
				c.warnf(p.P, "PARAMETER_NAME_CHANGED_ON_OVERRIDE", "The corresponding parameter in the supertype '%s' is named '%s'. This may cause problems when calling this function with named arguments.", superName(o.Owner), q)
			}
		}
		// Context parameters too, an anonymous one's name being _.
		for i, p := range fd.Contexts {
			if len(o.Contexts) != len(fd.Contexts) {
				break
			}
			if q := contextName(o.Contexts[i]); q != "" && p.Name != "" && p.Name != q {
				c.warnf(p.P, "PARAMETER_NAME_CHANGED_ON_OVERRIDE", "The corresponding parameter in the supertype '%s' is named '%s'. This may cause problems when calling this function with named arguments.", superName(o.Owner), q)
			}
		}
	}
}

// superName returns the simple name of class cls, as kotlinc names a
// supertype: Any for java.lang.Object, MutableEntry for MutableMap's.
func superName(cls *types.ClassSym) string {
	n := cls.DisplayName()
	if k, ok := platformMapped[cls.Name]; ok && cls.KotlinName == "" {
		n = k
	}
	return n[strings.LastIndexByte(n, '.')+1:]
}

// contextName returns the name of context parameter p as written: _ for
// an anonymous one.
func contextName(p *types.VarSym) string {
	if strings.HasPrefix(p.Name, "$context-") {
		return "_"
	}
	return p.Name
}

// stableParamNames reports whether function f's parameter names are
// part of its API: it is the program's Kotlin function, or a Kotlin
// library's, read from its metadata, or a member of a Java class that is
// a Kotlin built-in one, which has the names Kotlin gives it, as
// element of List's contains(element).
func stableParamNames(f *types.FunSym) bool {
	if f.Owner == nil || f.Owner.Func {
		return false // a function type's invoke
	}
	if _, ok := f.Decl.(*syntax.FunDecl); ok {
		return true
	}
	if _, ok := platformMapped[f.Owner.Name]; ok && f.Owner.External {
		return !slices.ContainsFunc(f.Params, func(p *types.VarSym) bool { return p.Name == "p" })
	}
	return f.Owner.External && f.Owner.FromKotlin
}

// overriddenByAnother reports whether another of the functions over,
// one of a subclass of o's class, overrides o: then o isn't overridden
// directly. As with kotlinc, a Java interface's equals(Object), as
// Comparator's, doesn't override Any's.
func overriddenByAnother(o *types.FunSym, over []*types.FunSym) bool {
	for _, g := range over {
		if o.Owner.Name == "java/lang/Object" && g.Owner.Interface && isJavaClass(g.Owner) {
			continue
		}
		if g != o && g.Owner != o.Owner && g.Owner.IsSubclassOf(o.Owner) {
			return true
		}
	}
	return false
}

// supertypeParamNameWarnings reports DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
// for class d, as kotlinc: the functions gr it inherits as one member
// from several supertypes and doesn't override name one of their
// parameters differently. A Java method among them has no stable names,
// and then nothing is reported.
func (c *Checker) supertypeParamNameWarnings(d *syntax.ClassDecl, gr []*types.FunSym) {
	if slices.ContainsFunc(gr, func(g *types.FunSym) bool {
		return !stableParamNames(g) || len(g.Params) != len(gr[0].Params) || len(g.Contexts) != len(gr[0].Contexts)
	}) {
		return
	}
	// The context parameters, then the parameters.
	names := func(g *types.FunSym) []string {
		var out []string
		for _, p := range g.Contexts {
			out = append(out, contextName(p))
		}
		for _, p := range g.Params {
			out = append(out, p.Name)
		}
		return out
	}
	first := names(gr[0])
	for i := range first {
		for _, g := range gr[1:] {
			if a, b := first[i], names(g)[i]; a != b && (i >= len(g.Contexts) || a != "" && b != "") {
				c.warnf(d.P, "DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES", "Names '%s' and '%s' of parameter #%d conflict in the following members of supertypes: '%s' defined in '%s', '%s' defined in '%s'. This may cause problems when calling this function with named arguments.",
					a, b, i, gr[0].Name, gr[0].Owner.DisplayName(), g.Name, g.Owner.DisplayName())
				return
			}
		}
	}
}

// ambiguousNamedArgs reports the named arguments of call x of member
// x.Sym on a receiver of class cls and type rt for a parameter that the
// functions it is inherited from as one member name differently
// (NAME_FOR_AMBIGUOUS_PARAMETER), as kotlinc: interface C : A, B, with
// A's foo(x: Int) and B's foo(y: Int), takes neither c.foo(x = 0) nor
// c.foo(y = 0). An override in between names them: nothing is reported.
// As the warning, nothing is reported of a Java method's names.
func (c *Checker) ambiguousNamedArgs(x *syntax.Call, cls *types.ClassSym, rt types.Type) {
	f := x.Sym
	if f == nil || f.Owner == nil || f.Static || f.Owner == cls || !stableParamNames(f) {
		return
	}
	if f.ViewOf != nil {
		if gr := c.javaOverridden(cls, rt, f.ViewOf); gr != nil {
			c.ambiguousJavaNamedArgs(x, f.ViewOf, gr)
			return
		}
	}
	var gr []*types.FunSym
	own := false
	cls.Supertypes(func(s *types.ClassSym) bool {
		for _, g := range s.Methods[f.Name] {
			// Not another overload of f's class, Base<T>'s foo(x: T) and
			// foo(y: String) on a Base<String>.
			if g.Static || g.Private || g.Ext != f.Ext || g != f && g.Owner == f.Owner || !c.sameParams(rt, f, g) {
				continue
			}
			if s == cls {
				own = true
			} else if !slices.Contains(gr, g) {
				gr = append(gr, g)
			}
		}
		return !own
	})
	if own {
		return
	}
	gr = slices.DeleteFunc(gr, func(g *types.FunSym) bool { return overriddenByAnother(g, gr) })
	if len(gr) < 2 || slices.ContainsFunc(gr, func(g *types.FunSym) bool { return !stableParamNames(g) || len(g.Params) != len(f.Params) }) {
		return
	}
	for i, a := range x.Args {
		name := x.Name(i)
		if name == "" {
			continue
		}
		j := slices.IndexFunc(f.Params, func(p *types.VarSym) bool { return p.Name == name })
		if j < 0 {
			continue
		}
		if slices.ContainsFunc(gr, func(g *types.FunSym) bool { return g.Params[j].Name != name }) {
			c.errorf(a.Pos(), "NAME_FOR_AMBIGUOUS_PARAMETER", "named argument is prohibited for parameter with an ambiguous name")
		}
	}
}

// javaOverridden returns the Kotlin functions that a Java method of cls,
// or of a superclass of it, overrides together with f, a member with
// context parameters that the Java method takes first (see
// kotlinShaped), f among them; or nil if no Java method overrides f. K2
// sees such a call as one of the Java method, whose names aren't stable:
// a name is ambiguous if any of the functions it overrides, directly or
// not, names its parameter otherwise.
func (c *Checker) javaOverridden(cls *types.ClassSym, rt types.Type, f *types.FunSym) []*types.FunSym {
	if len(f.Contexts) == 0 || f.Owner == nil || !c.u.features.On(langfeat.ExplicitContextArguments) {
		return nil
	}
	java := false
	cls.Supertypes(func(s *types.ClassSym) bool {
		java = slices.ContainsFunc(s.Methods[f.JVM()], func(m *types.FunSym) bool {
			return len(m.Params) == jvmArity(f) && kotlinShaped(s, m)
		})
		return !java
	})
	if !java {
		return nil
	}
	var gr []*types.FunSym
	cls.Supertypes(func(s *types.ClassSym) bool {
		if isJavaClass(s) {
			return true
		}
		for _, g := range s.Methods[f.Name] {
			if g.Static || g.Private || g.Ext != f.Ext || g.JVM() != f.JVM() || !stableParamNames(g) || slices.Contains(gr, g) || !c.sameParams(rt, f, g) {
				continue
			}
			gr = append(gr, g)
		}
		return true
	})
	if !slices.Contains(gr, f) {
		return nil
	}
	return gr
}

// ambiguousJavaNamedArgs is ambiguousNamedArgs for call x of f, which a
// Java method overrides with the functions gr (see javaOverridden): a
// named argument, for a context parameter or another, is ambiguous if one
// of gr names its parameter otherwise. An anonymous context parameter, _,
// names none.
func (c *Checker) ambiguousJavaNamedArgs(x *syntax.Call, f *types.FunSym, gr []*types.FunSym) {
	for i, a := range x.Args {
		name := x.Name(i)
		if name == "" {
			continue
		}
		var names func(g *types.FunSym) string
		if k := contextIndex(f.Contexts, name); k >= 0 {
			names = func(g *types.FunSym) string { return contextName(g.Contexts[k]) }
		} else if j := paramIndex(f.Params, name); j >= 0 {
			names = func(g *types.FunSym) string { return g.Params[j].Name }
		} else {
			continue
		}
		if slices.ContainsFunc(gr, func(g *types.FunSym) bool { n := names(g); return n != name && n != "_" }) {
			c.errorf(a.Pos(), "NAME_FOR_AMBIGUOUS_PARAMETER", "named argument is prohibited for parameter with an ambiguous name")
		}
	}
}

// namedRecv is the class, and the type, of the receiver of a member call
// with named arguments.
type namedRecv struct {
	cls *types.ClassSym
	t   types.Type
}

// ambiguousParamName reports whether name, which no candidate of member
// call x has a parameter of, names a parameter of another function its
// receiver's class inherits with a candidate: one of the functions of
// several supertypes that the class's member overrides together, which
// K2 takes no name for that the others call otherwise.
func (c *Checker) ambiguousParamName(x *syntax.Call, cands []callee, name string) bool {
	r, ok := c.namedRecv[x]
	if !ok {
		return false
	}
	found := false
	for _, cl := range cands {
		f := cl.f
		if f.ViewOf != nil {
			f = f.ViewOf
		}
		if gr := c.javaOverridden(r.cls, r.t, f); gr != nil {
			// A context parameter's name too, of a call K2 sees as the
			// Java method's.
			found = found || slices.ContainsFunc(gr, func(g *types.FunSym) bool {
				return contextIndex(g.Contexts, name) >= 0 || paramIndex(g.Params, name) >= 0
			})
			continue
		}
		if f.Owner == nil || f.Static || !stableParamNames(f) && !f.KotlinNames {
			continue
		}
		r.cls.Supertypes(func(s *types.ClassSym) bool {
			for _, g := range s.Methods[f.Name] {
				if g != f && !g.Static && !g.Private && g.Ext == f.Ext && len(g.Params) == len(f.Params) && stableParamNames(g) &&
					paramIndex(g.Params, name) >= 0 && c.sameParams(r.t, f, g) {
					found = true
				}
			}
			return !found
		})
	}
	return found
}

// equalsParamNameWarnings reports DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES
// of equals for class d, as kotlinc: each supertype d declares brings
// its most specific equals, Any's, of a parameter named other, if it
// doesn't override it, and a class that doesn't override equals itself
// inherits them all. interface I { override fun equals(o: Any?): Boolean }
// is reported in class C : I, Runnable, not in class C : I.
func (c *Checker) equalsParamNameWarnings(d *syntax.ClassDecl) {
	cls := d.Sym
	if cls == nil || d.Data || d.Value || d.Inline || d.Enum || d.EnumEntry {
		return
	}
	isEquals := func(g *types.FunSym) bool {
		return !g.Static && !g.Ext && len(g.Params) == 1 && len(g.Contexts) == 0 && g.Params[0].Type.K == types.Any
	}
	if slices.ContainsFunc(cls.Methods["equals"], isEquals) {
		return
	}
	// The equals of each supertype, nil for Any's.
	var eqs []*types.FunSym
	for _, st := range d.Supers {
		if st.T.K == types.Any || c.writtenAny[st] {
			eqs = append(eqs, nil)
			continue
		}
		if st.T.K != types.Class || st.Delegate != nil {
			return
		}
		var found []*types.FunSym
		st.T.C.Supertypes(func(s *types.ClassSym) bool {
			if s.Name != "java/lang/Object" && s.Name != "kotlin/Any" {
				for _, g := range s.Methods["equals"] {
					if isEquals(g) && !slices.Contains(found, g) {
						found = append(found, g)
					}
				}
			}
			return true
		})
		found = slices.DeleteFunc(found, func(g *types.FunSym) bool {
			return slices.ContainsFunc(found, func(h *types.FunSym) bool { return h.Owner != g.Owner && h.Owner.IsSubclassOf(g.Owner) })
		})
		switch {
		case len(found) > 1:
			return // reported of the supertype
		case len(found) == 1 && !stableParamNames(found[0]):
			return
		case len(found) == 1:
			eqs = append(eqs, found[0])
		default:
			eqs = append(eqs, nil)
		}
	}
	name := func(g *types.FunSym) string {
		if g == nil {
			return "other"
		}
		return g.Params[0].Name
	}
	owner := func(g *types.FunSym) string {
		if g == nil {
			return "kotlin.Any"
		}
		return g.Owner.DisplayName()
	}
	for i, g := range eqs {
		for _, h := range eqs[i+1:] {
			if a, b := name(g), name(h); g != h && a != b {
				c.warnf(d.P, "DIFFERENT_NAMES_FOR_THE_SAME_PARAMETER_IN_SUPERTYPES", "Names '%s' and '%s' of parameter #0 conflict in the following members of supertypes: 'fun equals(%s: Any?): Boolean' defined in '%s', 'fun equals(%s: Any?): Boolean' defined in '%s'. This may cause problems when calling this function with named arguments.",
					a, b, a, owner(g), b, owner(h))
				return
			}
		}
	}
}
