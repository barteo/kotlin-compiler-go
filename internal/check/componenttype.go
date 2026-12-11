package check

import (
	"fmt"
	"slices"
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
	call, _ := vs.Init.(*syntax.Call)
	var at syntax.Pos
	if call != nil {
		at = calleePos(call)
	}
	missing := false
	for _, e := range c.errs[n:] {
		switch {
		case e.Name == "UNRESOLVED_REFERENCE_WRONG_RECEIVER" && strings.HasPrefix(e.Msg, "unresolved reference: "+component+","),
			e.Name == "NONE_APPLICABLE" && strings.Contains(e.Msg, " candidates for '"+component+"'"),
			e.Name == "OVERLOAD_RESOLUTION_AMBIGUITY" && strings.HasSuffix(e.Msg, " candidates for '"+component+"' take ()") && t.K != types.Invalid && !c.operatorNamed(t, component),
			e.Name == "CANNOT_INFER_PARAMETER_TYPE" && (e.Pos == at || call != nil && e.Pos == call.P):
			// As K2, for which a componentN that doesn't resolve to a
			// call of an operator it infers is missing: of another
			// receiver, or that aren't operators, or whose type
			// parameter only the result could infer.
			if missing {
				e.Name = ""
				continue
			}
			missing = true
			e.Name, e.Msg = "UNRESOLVED_REFERENCE", "unresolved reference: "+component
		}
	}
	c.errs = append(c.errs[:n], slices.DeleteFunc(slices.Clone(c.errs[n:]), func(e *syntax.Error) bool { return e.Name == "" })...)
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

// operatorNamed reports whether a member or an extension named name that
// a value of type t may call is an operator.
func (c *Checker) operatorNamed(t types.Type, name string) bool {
	if cls := c.classOf(t); cls != nil && slices.ContainsFunc(c.javaMethods(cls, name), func(f *types.FunSym) bool { return f.Operator }) {
		return true
	}
	return slices.ContainsFunc(c.extCalleesFor(name, t, nil), func(cl callee) bool { return cl.f.Operator })
}
