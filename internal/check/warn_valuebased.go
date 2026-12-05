package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// This file reports kotlinc's warnings about operations that rely on the
// identity of a value that has none to rely on, which kotlinc 2.5 reports
// by default (its DisableWarningsForValueBasedJavaClasses and
// DisableWarningsForIdentitySensitiveOperationsOnValueClassesAndPrimitives
// are off): IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE and
// SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS, as its
// FirJvmIdentitySensitiveCallWithValueTypeObjectChecker and
// FirJvmIdentityEqualsOnJavaValueBasedClass have them. A value type is a
// primitive, nullable or not or a platform one, a value class, or a Java
// class annotated @jdk.internal.ValueBased, such as java.time.LocalDate
// and java.util.Optional, whose instances a future JVM may make values.

// identityFirstArg are the functions and constructors whose first
// argument is used by its identity, by owner's internal name and name
// (<init> for a constructor).
var identityFirstArg = map[[2]string]bool{
	{"java/lang/System", "identityHashCode"}:     true,
	{"java/lang/ref/Cleaner", "register"}:        true,
	{"java/lang/ref/PhantomReference", "<init>"}: true,
	{"java/lang/ref/SoftReference", "<init>"}:    true,
	{"java/lang/ref/WeakReference", "<init>"}:    true,
}

// identityFirstTypeArg are the classes whose constructors make a map that
// tells its keys, the first type argument, apart by their identity.
var identityFirstTypeArg = map[string]bool{
	"java/util/IdentityHashMap": true,
	"java/util/WeakHashMap":     true,
}

const identitySensitiveMsg = "identity-sensitive operation on an instance of value type '%s' may cause unexpected behavior or errors"

// javaValueBased reports whether t's class is annotated
// @jdk.internal.ValueBased. A platform type's is its class's.
func javaValueBased(t types.Type) bool {
	return t.K == types.Class && t.C != nil && !t.C.Missing && ensured(t.C).ValueBased
}

// valueType reports whether t is a type of values without a consistent
// identity: a primitive, nullable or not or a platform one, a value class,
// or a Java value-based class.
func valueType(t types.Type) bool {
	if hasInvalid(t, 0) || t.IsParam() {
		return false
	}
	return noIdentity(t) || javaValueBased(t)
}

// valueTypeCall reports the call x if it passes a value type where its
// callee relies on identity.
func (c *Checker) valueTypeCall(x *syntax.Call) {
	if x.Invoke {
		return
	}
	switch {
	case x.Ctor != nil && identityFirstTypeArg[x.Ctor.Name]:
		t := x.Type()
		if t.K != types.Class || t.C != x.Ctor || t.A.Len() == 0 {
			return
		}
		a := t.A.Get(0)
		if a.V == types.Star || !valueType(a.T) {
			return
		}
		at := calleePos(x)
		if len(x.TypeArgs) > 0 {
			at = x.TypeArgs[0].P
		}
		c.warnf(at, "IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE", identitySensitiveMsg, a.T)
		return
	case x.Ctor != nil:
		if !identityFirstArg[[2]string{x.Ctor.Name, "<init>"}] {
			return
		}
	case x.Sym != nil && x.Sym.Owner != nil:
		if !identityFirstArg[[2]string{x.Sym.Owner.Name, x.Sym.Name}] {
			return
		}
	case x.Sym != nil && x.Sym.Name == "synchronized" && strings.HasPrefix(x.Sym.Facade, "kotlin/StandardKt"):
		c.synchronizedValueBased(x)
		return
	default:
		return
	}
	if len(x.Args) == 0 || x.Args[0] == nil {
		return
	}
	if t := x.Args[0].Type(); valueType(t) {
		c.warnf(syntax.StartPos(x.Args[0]), "IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE", identitySensitiveMsg, t)
	}
}

// synchronizedValueBased reports the lock of a call of kotlin's
// synchronized that is of a Java value-based class, which the JVM may
// refuse to lock, or a platform primitive, a box that may be cached.
// synchronizedLocks reports the other primitives and value classes.
func (c *Checker) synchronizedValueBased(x *syntax.Call) {
	for i, a := range x.Args {
		if callParamIndex(x, i) != 0 || a == nil {
			continue
		}
		t := a.Type()
		if hasInvalid(t, 0) {
			continue
		}
		switch {
		case javaValueBased(t):
			c.warnf(syntax.StartPos(a), "SYNCHRONIZED_BLOCK_ON_JAVA_VALUE_BASED_CLASS", "synchronizing on an instance of Java value-based class '%s' will produce a runtime exception in future JVM releases", t)
		case t.P && types.IsPrimitiveKind(t.K):
			c.warnf(syntax.StartPos(a), "IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE", identitySensitiveMsg, t)
		}
	}
}

// valueBasedIdentity reports the operands of the identity comparison x,
// a === b or a !== b, that are of a Java value-based class, unless the
// other is null.
func (c *Checker) valueBasedIdentity(x *syntax.Binary) {
	if x.X == nil || x.Y == nil {
		return
	}
	xt, yt := x.X.Type(), x.Y.Type()
	if nullNothing(xt) || nullNothing(yt) {
		return
	}
	for _, e := range []syntax.Expr{x.X, x.Y} {
		if t := e.Type(); javaValueBased(t) && !hasInvalid(t, 0) {
			c.warnf(syntax.StartPos(e), "IDENTITY_SENSITIVE_OPERATIONS_WITH_VALUE_TYPE", identitySensitiveMsg, t)
		}
	}
}

// nullNothing reports whether t is Nothing?, the type of null.
func nullNothing(t types.Type) bool {
	return t.K == types.Null || t.K == types.Nothing && t.N
}
