package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// tailrecOnVirtual reports tailrec member function d of class cls if it
// may be overridden (FirTailrecFunctionChecker's
// TAILREC_ON_VIRTUAL_MEMBER_ERROR): an open or abstract function, with a
// body or not, at its tailrec modifier. An abstract one, without a body,
// has no tail calls either, which kotlinc warns of too
// (NO_TAIL_CALLS_FOUND); tailCalls judges those with a body.
func (c *Checker) tailrecOnVirtual(d *syntax.FunDecl, cls *types.ClassSym) {
	if !d.Tailrec || cls == nil || d.Sym == nil || d.Sym.Final || cls.Final && cls.Entries == nil {
		return
	}
	p := d.PosOf("tailrec", d.P)
	if d.Body == nil && d.ExprBody == nil && d.Sym.Abstract {
		c.warnf(p, "NO_TAIL_CALLS_FOUND", "a function is marked as tail-recursive but no tail calls are found")
	}
	c.errorf(p, "TAILREC_ON_VIRTUAL_MEMBER_ERROR", "tailrec is prohibited on open and abstract members")
}
