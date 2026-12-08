package check

import (
	"fmt"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// componentMismatch reports the call of c.componentEntry, of type from,
// that initializes an entry of a positional destructuring declaration
// whose declared type, to, it doesn't fit: kotlinc's
// COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH (FirDestructuringDeclarationChecker),
// not INITIALIZER_TYPE_MISMATCH.
func (c *Checker) componentMismatch(from, to types.Type) {
	if c.pclaSub != nil {
		from, to = c.pclaSub.Apply(from), c.pclaSub.Apply(to)
	}
	if from.K == types.Invalid || to.K == types.Invalid || c.subtype(from, to) {
		return
	}
	c.errorf(c.componentAt, "COMPONENT_FUNCTION_RETURN_TYPE_MISMATCH", "operator call '%s()' returns '%s', but '%s' is expected", c.componentEntry, from, to)
}

// componentPos returns where kotlinc reports the mismatch of the type of
// entry vs of destructuring declaration s: at the entry of a lambda's
// destructured parameter, at the range of a for loop, at the initializer
// otherwise.
func (c *Checker) componentPos(s *syntax.Destructure, vs *syntax.VarStmt) syntax.Pos {
	if id, ok := s.Init.(*syntax.Ident); ok && strings.HasPrefix(id.Name, "<destructured") {
		return vs.P
	}
	if p, ok := c.loopRanges[s]; ok {
		return p
	}
	return s.Init.Pos()
}

// componentMissing renames the errors reported since the n-th that the
// call of operator function component, which initializes entry vs of
// destructuring declaration s, isn't resolved, as kotlinc's
// COMPONENT_FUNCTION_MISSING, where kotlinc reports it (see
// componentPos), and that it is ambiguous, as COMPONENT_FUNCTION_AMBIGUITY.
func (c *Checker) componentMissing(s *syntax.Destructure, vs *syntax.VarStmt, component string, n int) {
	var t types.Type
	if v := s.Stmts[0].Sym; v != nil {
		t = v.Type
	}
	for _, e := range c.errs[n:] {
		if e.Name == "UNSAFE_CALL" && strings.HasPrefix(e.Msg, "only safe (?.) or non-null asserted (!!.) calls are allowed") {
			// componentN of a nullable value, which only a safe call
			// could make: kotlinc's COMPONENT_FUNCTION_ON_NULLABLE.
			e.Name, e.Pos = "COMPONENT_FUNCTION_ON_NULLABLE", c.componentPos(s, vs)
			e.Msg = fmt.Sprintf("operator call '%s()' cannot be applied to destructuring of nullable type '%s'", component, t)
			continue
		}
		if e.Name == "OVERLOAD_RESOLUTION_AMBIGUITY" && strings.HasSuffix(e.Msg, " candidates for '"+component+"' take ()") {
			// Several componentN that take nothing, as conflicting
			// overloads: kotlinc's COMPONENT_FUNCTION_AMBIGUITY.
			e.Name, e.Pos = "COMPONENT_FUNCTION_AMBIGUITY", c.componentPos(s, vs)
			e.Msg = fmt.Sprintf("operator function '%s()' is ambiguous for destructuring of type '%s'", component, t)
			continue
		}
		if e.Name != "UNRESOLVED_REFERENCE" || e.Msg != "unresolved reference: "+component {
			continue
		}
		e.Name, e.Pos = "COMPONENT_FUNCTION_MISSING", c.componentPos(s, vs)
		if t.K != types.Invalid {
			e.Msg = fmt.Sprintf("destructuring of type '%s' requires operator function '%s()'", t, component)
		} else {
			e.Msg = fmt.Sprintf("destructuring requires operator function '%s()'", component)
		}
	}
}
