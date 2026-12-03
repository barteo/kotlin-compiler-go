package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
)

// defaultParamMissing reports call x, by its callee's name, if it leaves
// out an argument of a parameter with a default value whose type is a
// class the class path doesn't have, and nothing else is reported there,
// the warning MISSING_DEPENDENCY_CLASS_IN_PARAMETER_WITH_DEFAULT_VALUE,
// as K2's FirMissingDependencyClassChecker: the default value is computed
// by the callee, which may be a problem if the class is an inline class.
// (ForbidUsingParameterWithDefaultValueTypesWithInaccessibleContent,
// which makes it an error, is off in 2.5.) A constructor call is checked
// too.
func (c *Checker) defaultParamMissing(x *syntax.Call, reported map[syntax.Pos]bool) {
	f := x.Sym
	if f == nil || x.Invoke || x.Fun == nil {
		return
	}
	p := x.Fun.Pos()
	if m, ok := x.Fun.(*syntax.Member); ok {
		p = m.P
	}
	if reported[p] {
		return
	}
	given := make([]bool, len(f.Params))
	for i := range x.Args {
		j := i
		if x.ArgMap != nil {
			if i >= len(x.ArgMap) {
				continue
			}
			j = x.ArgMap[i]
		}
		if j >= 0 && j < len(given) {
			given[j] = true
		}
	}
	var s missingSet
	for j, prm := range f.Params {
		if !given[j] && !prm.Vararg {
			s.top(prm.Type)
		}
	}
	if len(s) == 0 {
		return
	}
	reported[p] = true
	for _, cls := range s {
		c.warnf(p, "MISSING_DEPENDENCY_CLASS_IN_PARAMETER_WITH_DEFAULT_VALUE", "cannot access class '%s' in the parameter type when a default value of that parameter is in use. This may cause problems in cases such as when this type is based on an inline class. Check the module classpath for missing or conflicting dependencies", missingName(cls))
	}
}
