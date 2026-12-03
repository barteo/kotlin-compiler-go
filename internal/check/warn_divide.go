package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// divisionWarning reports n if it divides an integer by zero written as
// a literal, as kotlinc's FirDivisionByZeroChecker does: a call of one of
// package kotlin's div, rem, mod and floorDiv functions of an integer
// type, x / 0, x % 0, x /= 0, x %= 0 or x.rem(0), whose argument is an
// integer literal 0, 0L or 0u, -0 or +0. -0L isn't zero for kotlinc, nor
// is a constant that is 0, and a floating-point division isn't reported.
func (c *Checker) divisionWarning(n any) {
	var p syntax.Pos
	switch n := n.(type) {
	case *syntax.Binary:
		if n.Op != syntax.SLASH && n.Op != syntax.PERCENT || n.X == nil || !zeroLiteral(n.Y) {
			return
		}
		if n.Call != nil && !kotlinDivision(n.Call.Sym, n.X.Type()) || n.Call == nil && !integerType(n.OpType) {
			return
		}
		p = syntax.StartPos(n)
	case *syntax.Assign:
		if n.Op != syntax.SLASH_EQ && n.Op != syntax.PERCENT_EQ || n.Stmts != nil || !integerType(n.OpType) || !zeroLiteral(n.Value) {
			return
		}
		p = syntax.StartPos(n.Target)
	case *syntax.Call:
		fn, ok := n.Fun.(*syntax.Member)
		if !ok || !divisionNames[fn.Name] || len(n.Args) != 1 || !zeroLiteral(n.Args[0]) || fn.X == nil {
			return
		}
		if n.Builtin == types.OperatorFun {
			if !integerType(fn.X.Type()) {
				return
			}
		} else if !fn.Written || !kotlinDivision(n.Sym, fn.X.Type()) {
			return
		}
		p = syntax.StartPos(n)
	default:
		return
	}
	c.warnf(p, "DIVISION_BY_ZERO", "division by zero")
}

// constDivisionWarning reports n, in an annotation's argument, if it
// divides an integer by a const val that is 0, as kotlinc does there: its
// argument is evaluated, the const val read as its value, before
// FirDivisionByZeroChecker sees it. A literal 0 is divisionWarning's.
func constDivisionWarning(c *Checker, n any) {
	var y, recv syntax.Expr
	switch n := n.(type) {
	case *syntax.Binary:
		if n.Op != syntax.SLASH && n.Op != syntax.PERCENT || n.X == nil || n.Call != nil && !kotlinDivision(n.Call.Sym, n.X.Type()) {
			return
		}
		y, recv = n.Y, n.X
	case *syntax.Call:
		fn, ok := n.Fun.(*syntax.Member)
		if !ok || !divisionNames[fn.Name] || len(n.Args) != 1 || fn.X == nil || n.Builtin != types.OperatorFun && (!fn.Written || !kotlinDivision(n.Sym, fn.X.Type())) {
			return
		}
		y, recv = n.Args[0], fn.X
	default:
		return
	}
	if y == nil || zeroLiteral(y) || !integralConst(recv.Type()) || !integralConst(y.Type()) {
		return
	}
	switch uncheck(y).(type) {
	case *syntax.Ident, *syntax.Member:
		if zeroDivisor(y) {
			c.warnf(syntax.StartPos(n.(syntax.Expr)), "DIVISION_BY_ZERO", "division by zero")
		}
	}
}

// divisionNames are the names of the division functions kotlinc judges.
var divisionNames = map[string]bool{"div": true, "rem": true, "mod": true, "floorDiv": true}

// kotlinDivision reports whether f is one of package kotlin's division
// functions (divisionNames), a member of a class of the package, as
// UInt's, or an extension in it, called on a receiver of type recv, an
// integer type.
func kotlinDivision(f *types.FunSym, recv types.Type) bool {
	if f == nil || !divisionNames[f.Name] || !integerType(recv) {
		return false
	}
	owner := f.Facade
	if f.Owner != nil {
		owner = f.Owner.Name
	}
	rest, ok := strings.CutPrefix(owner, "kotlin/")
	return ok && !strings.Contains(rest, "/")
}

// integerType reports whether t, maybe nullable, is a signed or unsigned
// integer type: Int, Long, Short, Byte, UInt, ULong, UShort or UByte.
func integerType(t types.Type) bool {
	switch t.K {
	case types.Int, types.Long, types.Short, types.Byte:
		return true
	}
	return isUnsigned(t.NonNull())
}

// zeroLiteral reports whether x is an integer literal whose value kotlinc
// takes for 0: 0, -0 or +0, but not -0L.
func zeroLiteral(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.IntLit:
		return x.Val == 0
	case *syntax.Unary:
		if x.Op == syntax.MINUS || x.Op == syntax.PLUS {
			// kotlinc takes -0 and -(0) for the literal 0, but not -0L.
			if l, ok := x.X.(*syntax.IntLit); ok && x.Call == nil {
				return l.Val == 0 && !l.Long && !l.Unsigned
			}
		}
	}
	return false
}
