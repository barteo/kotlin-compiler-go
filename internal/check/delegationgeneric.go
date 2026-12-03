package check

import (
	"fmt"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// delegationGenericSignatures reports the generic functions of the
// interfaces class d delegates that the delegate's class implements with
// a Java method without type parameters, as JC's List<String> foo()
// implements JI's <C> List<C> foo(): kotlinc's
// FirImplementationByDelegationWithDifferentGenericSignatureChecker
// (IMPLEMENTATION_BY_DELEGATION_WITH_DIFFERENT_GENERIC_SIGNATURE_ERROR,
// Kotlin 2.3's ForbidImplementationByDelegationWithDifferentGenericSignature),
// at the delegated supertype. Only Java overrides a generic method with a
// non-generic one; in Kotlin the two are overloads.
func (c *Checker) delegationGenericSignatures(d *syntax.ClassDecl) {
	for _, dl := range d.Delegated {
		g, st := dl.Target, dl.Super
		if st == nil || g == nil || len(g.TypeParams) == 0 || g.Owner == nil || st.Delegate == nil || st.Type == nil {
			continue
		}
		dt := st.Delegate.Type()
		if dt.K != types.Class || dt.C == nil {
			continue
		}
		if m := javaNonGenericImpl(dt.C, g); m != nil {
			c.errorf(st.Type.P, "IMPLEMENTATION_BY_DELEGATION_WITH_DIFFERENT_GENERIC_SIGNATURE_ERROR",
				"The function %s from an interface is generic, but the function %s from a delegate is not. Such an implementation can provoke runtime errors.",
				renderDefinedIn(g), renderDefinedIn(m))
		}
	}
}

// javaNonGenericImpl returns the method of cls or its superclasses,
// declared in Java without type parameters, that overrides generic
// interface method g by its erased signature, or nil.
func javaNonGenericImpl(cls *types.ClassSym, g *types.FunSym) *types.FunSym {
	var found *types.FunSym
	cls.Supertypes(func(s *types.ClassSym) bool {
		s.Ensure()
		if !isJavaClass(s) || s == g.Owner || !s.IsSubclassOf(g.Owner) {
			return true
		}
		for _, m := range s.Methods[g.Name] {
			if len(m.TypeParams) > 0 || m.Ext || len(m.Params) != len(g.Params) {
				continue
			}
			same := true
			for i, p := range m.Params {
				if types.Erase(p.Type).NonNull().String() != types.Erase(g.Params[i].Type).NonNull().String() {
					same = false
				}
			}
			if same {
				found = m
				return false
			}
		}
		return true
	})
	return found
}

// renderDefinedIn renders f as kotlinc's SYMBOL_WITH_CONTAINING_DECLARATION
// does, roughly: 'fun foo(): T' defined in 'I'.
func renderDefinedIn(f *types.FunSym) string {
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
	owner := ""
	if f.Owner != nil {
		owner = f.Owner.DisplayName()
	}
	return fmt.Sprintf("'%s' defined in '%s'", b.String(), owner)
}
