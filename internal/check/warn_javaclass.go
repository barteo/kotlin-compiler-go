package check

import (
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// javaClassOnCompanion reports kotlinc's JAVA_CLASS_ON_COMPANION
// (FirJavaClassOnCompanionChecker) on x, if it is A.javaClass for a
// class A named for its companion object: the standard library's
// javaClass of the companion, Class<A.Companion>, not A's class.
func (c *Checker) javaClassOnCompanion(x *syntax.Member) {
	if x.Name != "javaClass" || x.Getter == nil || x.Getter.Facade != "kotlin/jvm/JvmClassMappingKt" {
		return
	}
	var name string
	var obj *types.ClassSym
	switch r := x.X.(type) {
	case *syntax.Ident:
		name, obj = r.Name, r.Object
	case *syntax.Member:
		name, obj = r.Name, r.Object
	}
	if obj == nil {
		return
	}
	var class string
	switch {
	case obj.CompanionOf != nil:
		// Named for the companion itself, A.Companion, it is the object.
		if name == obj.Name[strings.LastIndexAny(obj.Name, "/$")+1:] {
			return
		}
		class = obj.CompanionOf.DisplayName()
		if n := len(obj.CompanionOf.TypeParams); n > 0 {
			class += "<" + strings.Repeat("*, ", n-1) + "*>"
		}
	case builtinCompanions[obj.Name]:
		// Int.javaClass, of IntCompanionObject: the built-in types'
		// companions are only named for their classes.
		for k, jc := range companionJVM {
			if jc == obj.Name {
				class = strings.TrimSuffix(strings.TrimPrefix(k, "kotlin/"), ".Companion")
			}
		}
		if name != class && !c.aliasOfBuiltin(name, class) {
			return
		}
		class = name
	default:
		return
	}
	c.warnf(x.P, "JAVA_CLASS_ON_COMPANION", "the resulting type of this 'javaClass' call is '%s' and not 'Class<%s>'; use '::class.java' to avoid confusion", x.Type(), class)
}

// aliasOfBuiltin reports whether name is a typealias of the built-in
// class kotlin.<class>, MyInt of typealias MyInt = Int, whose companion
// Int's is.
func (c *Checker) aliasOfBuiltin(name, class string) bool {
	a := c.lookupAlias(name)
	if a == nil {
		return false
	}
	c.resolveAlias(a)
	return !a.Type.N && a.Type.String() == class
}

// javaClassRef reports kotlinc's JAVA_CLASS_PROPERTY_REFERENCE_WARNING
// (an error from Kotlin 2.6, ForbidJavaClassPropertyReferences) on
// reference lambda l if it is ::javaClass, x::javaClass or T::javaClass of
// the standard library's extension property: a KProperty, not the class,
// which x.javaClass and x::class.java are.
func (c *Checker) javaClassRef(l *syntax.Lambda) {
	if l.Ref.Name != "javaClass" {
		return
	}
	var g *types.FunSym
	if l.KProp != nil {
		g = l.KProp.Getter
	}
	if g == nil && l.Body != nil && len(l.Body.Stmts) == 1 {
		if s, ok := l.Body.Stmts[0].(*syntax.ExprStmt); ok {
			switch x := s.X.(type) {
			case *syntax.Member:
				g = x.Getter
			case *syntax.Ident:
				// ::javaClass of an implicit receiver.
				g = x.Getter
				if g == nil && x.Member != nil {
					g = x.Member.Getter
				}
			}
		}
	}
	if g == nil || !g.Ext || g.Facade != "kotlin/jvm/JvmClassMappingKt" {
		return
	}
	c.warnf(l.Ref.NameP, "JAVA_CLASS_PROPERTY_REFERENCE_WARNING", "'::javaClass' returns a property reference and is error-prone. Use '.javaClass' or '::class.java' to access the Java class of the receiver. This will become an error in language version 2.6. See: https://youtrack.jetbrains.com/issue/KTLC-375")
}
