package check

import (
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
// destructured parameter, at the initializer otherwise.
func componentPos(s *syntax.Destructure, vs *syntax.VarStmt) syntax.Pos {
	if id, ok := s.Init.(*syntax.Ident); ok && strings.HasPrefix(id.Name, "<destructured") {
		return vs.P
	}
	return s.Init.Pos()
}
