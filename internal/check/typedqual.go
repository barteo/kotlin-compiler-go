package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// A qualifier written with type arguments, C<Int>.x in a file with syntax
// errors (File.QualifierTypeArgs), is a class qualifier to K2 that keeps
// them: no companion object is its value, so its members, and those of
// its companion written out, C<Int>.Companion.x, are unresolved, and a
// nested class through it is reported, as through an instance.

// typedQualifier returns the class that x names if x is a class
// qualifier with type arguments: C<Int>, or C<Int>.Companion.
func (c *Checker) typedQualifier(x syntax.Expr) *types.ClassSym {
	if _, ok := c.file.QualifierTypeArgs[x]; ok {
		return c.classRef(x)
	}
	if m, ok := x.(*syntax.Member); ok && !m.Safe {
		if outer := c.typedQualifier(m.X); outer != nil {
			if cls := c.classRef(m); cls != nil && cls == ensured(outer).Companion {
				return cls
			}
		}
	}
	return nil
}

// typedMember checks x if its receiver is a class qualifier with type
// arguments (see typedQualifier), and reports whether it did.
func (c *Checker) typedMember(x *syntax.Member) (types.Type, bool) {
	outer := c.typedQualifier(x.X)
	if outer == nil {
		return types.Type{}, false
	}
	if cls := c.classRef(x); cls != nil {
		if _, direct := c.file.QualifierTypeArgs[x.X]; direct && cls == ensured(outer).Companion {
			// C<Int>.Companion: the arguments are those of an outer
			// class of a nested one.
			c.errorf(rootPos(x), "TYPE_ARGUMENTS_FOR_OUTER_CLASS_WHEN_NESTED_REFERENCED", "type arguments are only allowed on an outer class of an inner class: %s", outer.DisplayName())
			return objectValue(x, cls), true
		}
		c.typedReceiver(x.X)
		c.errorf(x.P, "NESTED_CLASS_ACCESSED_VIA_INSTANCE_REFERENCE", "nested %s accessed via an instance reference", cls.DisplayName())
		return c.member1(x), true
	}
	c.typedReceiver(x.X)
	c.errorf(x.P, "UNRESOLVED_REFERENCE", "unresolved reference: %s", x.Name)
	return types.InvalidType, true
}

// typedCall checks call x of a member of a class qualifier with type
// arguments, C<Int>.f(), and reports whether it did: the member is
// unresolved. A nested class's constructor, Outer<Int>.Nested(), is
// reported, and left to the call's checks.
func (c *Checker) typedCall(x *syntax.Call) (types.Type, bool) {
	fn, ok := x.Fun.(*syntax.Member)
	if !ok || fn.Paren || fn.Grouped || c.typedQualifier(fn.X) == nil {
		return types.Type{}, false
	}
	if cls := c.classRef(fn); cls != nil {
		c.errorf(fn.P, "NESTED_CLASS_ACCESSED_VIA_INSTANCE_REFERENCE", "nested %s accessed via an instance reference", cls.DisplayName())
		return types.Type{}, false
	}
	c.typedReceiver(fn.X)
	c.errorf(fn.P, "UNRESOLVED_REFERENCE", "unresolved reference: %s", fn.Name)
	c.args(x, nil)
	return types.InvalidType, true
}

// typedReceiver checks x, a class qualifier with type arguments, as a
// receiver: C<Int>.Companion reports its arguments; C<Int> has nothing
// to check.
func (c *Checker) typedReceiver(x syntax.Expr) {
	if m, ok := x.(*syntax.Member); ok {
		c.expr(m, noWant)
	}
}
