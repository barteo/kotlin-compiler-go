package check

import (
	"fmt"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// javaPrivateKotlin reports call n, at p, of a constructor or method of
// a Java class that extends a private Kotlin class of the program, or on
// such a class's instance, as kotlinc's
// FirJavaClassInheritsKtPrivateClassExpressionChecker
// (JAVA_CLASS_INHERITS_KT_PRIVATE_CLASS): the JVM doesn't let code
// outside the private class's file use it. kotlinc reports both J()
// and J().foo(), which start at the same place.
func (w *optWalker) javaPrivateKotlin(n *syntax.Call, p syntax.Pos) {
	// cls is the Java class whose member n calls, and owner the class
	// that declares it, which kotlinc names.
	var cls, owner *types.ClassSym
	switch {
	case n.Ctor != nil:
		cls, owner = n.Ctor, n.Ctor
	case n.Sym != nil && !n.Invoke && n.Sym.Owner != nil:
		cls, owner = n.Sym.Owner, n.Sym.Owner
		if m, ok := n.Fun.(*syntax.Member); ok {
			if r := m.X.Type().NonNull(); r.K == types.Class && r.C != nil && w.c.privateKotlinSuper(r.C) != nil {
				cls = r.C // the Java class's own fake override of a Kotlin member
			}
		}
	}
	priv := w.c.privateKotlinSuper(cls)
	if priv == nil {
		return
	}
	msg := fmt.Sprintf("Java class '%s' declaring this member directly or indirectly extends the private Kotlin class '%s'.", javaClassID(owner), priv.DisplayName())
	k := optErrKey{w.c.file.Path, p.Line, fmt.Sprintf("%d:%s", p.Col, msg)}
	if w.seen[k] {
		return
	}
	w.seen[k] = true
	w.c.errorf(p, "JAVA_CLASS_INHERITS_KT_PRIVATE_CLASS", "%s", msg)
}

// privateKotlinSuper returns the first supertype of cls, a class of the
// program's Java sources, that is a Kotlin class of the program whose
// effective visibility is private: a private class, or one nested in a
// private class. kotlinc's SignatureEnhancement marks the members of
// such a Java class with it (inheritedKtPrivateCls). It returns nil for
// other classes.
func (c *Checker) privateKotlinSuper(cls *types.ClassSym) *types.ClassSym {
	if cls == nil || !c.u.ext.javaSource(cls) {
		return nil
	}
	var priv *types.ClassSym
	cls.Supertypes(func(s *types.ClassSym) bool {
		if s != cls && !s.External && privateKotlinClass(s) {
			priv = s
			return false
		}
		return true
	})
	return priv
}

// privateKotlinClass reports whether s, a Kotlin class of the program, or
// a class it is nested in is private.
func privateKotlinClass(s *types.ClassSym) bool {
	for ; s != nil; s = s.Outer {
		if d, ok := s.Decl.(*syntax.ClassDecl); ok && d.Visibility == syntax.Private {
			return true
		}
	}
	return false
}

// javaClassID renders cls as kotlinc renders a ClassId: its package with
// slashes, a slash, then its name with dots between nested classes, as
// /J1 of the root package's J1.
func javaClassID(cls *types.ClassSym) string {
	id := strings.ReplaceAll(cls.Name, "$", ".")
	if !strings.Contains(id, "/") {
		id = "/" + id
	}
	return id
}
