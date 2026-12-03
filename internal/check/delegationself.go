package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// delegationToItself reports object d that delegates an interface to
// itself, object B : A by B, whose delegated members would call
// themselves (ABSTRACT_MEMBER_INCORRECTLY_DELEGATED_ERROR, Kotlin 2.3's
// ForbidObjectDelegationToItself), at the object, as kotlinc's
// FirNotImplementedOverrideChecker does when a member is delegated.
func (c *Checker) delegationToItself(d *syntax.ClassDecl) {
	if !d.Object || d.Sym == nil || d.Anonymous {
		return
	}
	var names []string
	seen := map[string]bool{}
	for _, dl := range d.Delegated {
		st := dl.Super
		if st == nil || st.Delegate == nil || dl.Target == nil {
			continue
		}
		if t := st.Delegate.Type(); t.K != types.Class || t.C != d.Sym {
			continue
		}
		name := dl.Target.Name
		if dl.ExtProp != "" {
			name = dl.ExtProp
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, "'"+name+"'")
		}
	}
	if len(names) == 0 {
		return
	}
	what := "member"
	if len(names) > 1 {
		what = "members"
	}
	c.errorf(d.P, "ABSTRACT_MEMBER_INCORRECTLY_DELEGATED_ERROR", "Object '%s' is not abstract and implements abstract %s: %s by delegation to itself.", d.Sym.DisplayName(), what, strings.Join(names, ", "))
}
