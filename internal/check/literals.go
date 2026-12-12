package check

import (
	"math"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// intLit returns the type of an integer literal of value v: Long with an
// L suffix, or the expected type if it is Long, or Byte or Short and v
// fits it; otherwise Int.
func intLit(x *syntax.IntLit, v int64, want types.Type) types.Type {
	if x.Long {
		return types.LongType
	}
	switch want.NonNull() {
	case types.LongType:
		return types.LongType
	case types.ByteType:
		if math.MinInt8 <= v && v <= math.MaxInt8 {
			return types.ByteType
		}
	case types.ShortType:
		if math.MinInt16 <= v && v <= math.MaxInt16 {
			return types.ShortType
		}
	}
	return types.IntType
}

// unsignedLit returns the type of an unsigned literal: UInt, or ULong if
// it doesn't fit or ends in L, or the unsigned type expected if it fits.
func (c *Checker) unsignedLit(x *syntax.IntLit, want types.Type) types.Type {
	name := "kotlin/UInt"
	if x.Long {
		name = "kotlin/ULong"
	}
	v := uint64(x.Val)
	if w := want.NonNull(); types.IsValue(w) && !x.Long {
		switch w.C.Name {
		case "kotlin/ULong":
			name = w.C.Name
		case "kotlin/UByte":
			if v <= math.MaxUint8 {
				name = w.C.Name
			}
		case "kotlin/UShort":
			if v <= math.MaxUint16 {
				name = w.C.Name
			}
		}
	}
	cls := c.u.ext.class(name)
	if cls == nil {
		// As kotlinc, without the standard library's unsigned types.
		c.errorf(x.P, "UNSIGNED_LITERAL_WITHOUT_DECLARATIONS_ON_CLASSPATH", "type of the constant expression cannot be resolved. Please make sure you have the required dependencies for unsigned types in the classpath")
		return types.InvalidType
	}
	if !cls.Value {
		return types.InvalidType
	}
	return types.ClassType(cls)
}

// fitsLit reports whether an integer literal argument can be passed for a
// parameter of type p, once Int doesn't fit: as a Long, Byte or Short,
// or, unsigned and once UInt doesn't, as a ULong, UByte or UShort.
func fitsLit(lit *syntax.IntLit, p types.Type) bool {
	if lit.Unsigned {
		w := p.NonNull()
		if lit.Long || !types.IsValue(w) {
			return false
		}
		switch v := uint64(lit.Val); w.C.Name {
		case "kotlin/ULong":
			return true
		case "kotlin/UByte":
			return v <= math.MaxUint8
		case "kotlin/UShort":
			return v <= math.MaxUint16
		}
		return false
	}
	switch p.NonNull() {
	case types.LongType, types.ByteType, types.ShortType:
		return intLit(lit, lit.Val, p) == p.NonNull()
	}
	return false
}

// literalArith reports whether x is arithmetic of integer literals
// without a type of their own: 8 * 1024 or -1, or 2.plus(1) or 1.shl(3),
// operator functions called by name, but not 1L or 1u, nor 1.inc().
func literalArith(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.IntLit:
		return !x.Long && !x.Unsigned
	case *syntax.Unary:
		return (x.Op == syntax.MINUS || x.Op == syntax.PLUS) && literalArith(x.X)
	case *syntax.Binary:
		switch x.Op {
		case syntax.PLUS, syntax.MINUS, syntax.STAR, syntax.SLASH, syntax.PERCENT:
			return literalArith(x.X) && literalArith(x.Y)
		}
	case *syntax.Call:
		_, ok := literalOpCall(x)
		return ok
	}
	return false
}

// literalOpCall returns the receiver of x if it is an operator function
// of integer literals called by name, 2.plus(1) or (1 + 2).inv(), which
// is a literal's type, as 2 + 1 is.
func literalOpCall(x *syntax.Call) (*syntax.Member, bool) {
	m, ok := x.Fun.(*syntax.Member)
	if !ok || m.Safe || x.Invoke || len(x.TypeArgs) > 0 || !intLiteralOps[m.Name] || len(x.Args) > 1 || !literalArith(m.X) {
		return nil, false
	}
	unary := m.Name == "inv" || m.Name == "unaryPlus" || m.Name == "unaryMinus"
	if unary != (len(x.Args) == 0) {
		return nil, false
	}
	for _, a := range x.Args {
		if !literalArith(a) {
			return nil, false
		}
	}
	return m, true
}

// intLitExpr reports whether x is an integer literal without a suffix,
// possibly negated.
func intLitExpr(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.IntLit:
		return !x.Long && !x.Unsigned
	case *syntax.Unary:
		return x.Op == syntax.MINUS && intLitExpr(x.X)
	}
	return false
}

// signedIntLit reports whether x is an integer literal, with a sign or
// not, which only an expected type makes another type than Int or Long.
func signedIntLit(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.IntLit:
		return !x.Unsigned
	case *syntax.Unary:
		return (x.Op == syntax.MINUS || x.Op == syntax.PLUS) && signedIntLit(x.X)
	}
	return false
}
