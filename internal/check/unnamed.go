package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// This file reports kotlinc's UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE
// (FirUnnamedPropertyChecker): an unnamed local, val _ = e, for (_ in xs)
// or when (val _ = e), without a declared type, whose inferred type is
// Unit or java.lang.Void, not nullable: its value tells nothing, and e is
// likely meant to be of another type. The checker's varStmt reports the
// errors of unnamed locals, UNNAMED_VAR_PROPERTY and
// UNNAMED_DELEGATED_PROPERTY.

// unnamedLocalWarnings reports the file's unnamed locals of an implicit
// ignorable type.
func (c *Checker) unnamedLocalWarnings() {
	report := func(p syntax.Pos, sym *types.VarSym) {
		if sym == nil {
			return
		}
		if name, ok := ignorableUnnamedType(sym.Type); ok {
			c.warnf(p, "UNNAMED_PROPERTY_WITH_IMPLICIT_IGNORABLE_TYPE", "type of underscore property is inferred to ignorable type '%s'", name)
		}
	}
	walkCode(c.file.Decls, func(n any) bool {
		switch n := n.(type) {
		case *syntax.VarStmt:
			if n.Unnamed && n.Type == nil {
				report(n.NameP, n.Sym)
			}
		case *syntax.For:
			if n.Unnamed && !n.Typed && n.Names == nil {
				report(n.VarP, n.Sym)
			}
		case *syntax.When:
			if n.SubjUnnamed && n.SubjType == nil {
				report(n.SubjVarP, n.SubjSym)
			}
		}
		return true
	})
}

// ignorableUnnamedType reports whether t is a type an unnamed local
// mustn't be inferred to have, and returns its name: Unit or Void,
// platform types too, but not nullable ones.
func ignorableUnnamedType(t types.Type) (string, bool) {
	if t.N && !t.P {
		return "", false
	}
	switch {
	case t.K == types.Unit, t.K == types.Class && t.C != nil && t.C.Name == "kotlin/Unit":
		return "Unit", true
	case t.K == types.Class && t.C != nil && t.C.Name == "java/lang/Void":
		return "Void", true
	}
	return "", false
}
