package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The warnings of the copy() of a data class whose primary constructor
// isn't public, which Kotlin will give the constructor's visibility
// (KT-11914). In Kotlin 2.5 ErrorAboutDataClassCopyVisibilityChange and
// DataClassCopyRespectsConstructorVisibility are off by default, so they
// are warnings: the _WARNING forms of kotlinc's deprecation diagnostics.

// copyVisibilityWillChange warns of data class d's non-public primary
// constructor, which its copy() exposes, unless @ConsistentCopyVisibility
// or @ExposedCopyVisibility says which visibility copy() has
// (DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED,
// FirDataClassNonPublicConstructorChecker).
func (c *Checker) copyVisibilityWillChange(d *syntax.ClassDecl) {
	if !d.Data || d.Object || d.Interface || d.CtorMods.Visibility == syntax.Public {
		return
	}
	if d.Find("", "ConsistentCopyVisibility") != nil || d.Find("", "ExposedCopyVisibility") != nil {
		return
	}
	p := d.P
	for _, w := range d.CtorMods.Written {
		if w.Name == "private" || w.Name == "internal" || w.Name == "protected" {
			p = w.P
		}
	}
	c.warnf(p, "DATA_CLASS_COPY_VISIBILITY_WILL_BE_CHANGED_WARNING", "Non-public primary constructor is exposed via the generated 'copy()' method of the 'data' class.\n\nThe generated 'copy()' will change its visibility in future releases.\n\nTo suppress the warning do one of the following:\n- Annotate the data class with the '@ConsistentCopyVisibility' annotation.\n- Use the '-Xconsistent-data-class-copy-visibility' compiler flag.\n- Annotate the data class with the '@ExposedCopyVisibility' annotation \n  (Discouraged, but can be used to keep binary compatibility).\n\nTo learn more, see the documentation of the '@ConsistentCopyVisibility' and '@ExposedCopyVisibility' annotations.\n\nThis will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-11914")
}

// dataCopy returns the data class whose generated copy() f is, as
// kotlinc's isDataClassCopy tells, or nil: a copy of a data class, not an
// object, whose parameters are those of its primary constructor.
func dataCopy(f *types.FunSym) *types.ClassSym {
	cls := f.Owner
	if f.Name != "copy" || cls == nil || !cls.Data || cls.Object || f.Ext || len(f.TypeParams) > 0 || len(f.Contexts) > 0 {
		return nil
	}
	var params []*types.VarSym
	switch {
	case cls.HiddenPrimary != nil:
		params = cls.HiddenPrimary.Params
	case cls.Decl != nil:
		params = cls.CtorParams
	default:
		return nil
	}
	if len(params) != len(f.Params) {
		return nil
	}
	for i, p := range params {
		if p.Vararg != f.Params[i].Vararg || p.Type.String() != f.Params[i].Type.String() {
			return nil
		}
	}
	return cls
}

// primaryCtorVisibility returns the visibility of the primary constructor
// of program class cls, and whether cls has @ConsistentCopyVisibility,
// which gives copy() that visibility.
func primaryCtorVisibility(cls *types.ClassSym) (vis syntax.Visibility, consistent bool) {
	d, ok := cls.Decl.(*syntax.ClassDecl)
	if !ok {
		return syntax.Public, false
	}
	return d.CtorMods.Visibility, d.Find("", "ConsistentCopyVisibility") != nil
}

// lexicallyIn reports whether position p of the file being checked is in
// the body of program class cls, where its private members are visible.
func (c *Checker) lexicallyIn(cls *types.ClassSym, p syntax.Pos) bool {
	d, ok := cls.Decl.(*syntax.ClassDecl)
	if !ok || c.file == nil || cls.File != c.file.Class() || d.End.Line == 0 {
		return false
	}
	after := func(a, b syntax.Pos) bool { return a.Line > b.Line || a.Line == b.Line && a.Col >= b.Col }
	return after(p, d.P) && after(d.End, p)
}

// invisibleCopyUse warns of call or callable reference x, at p, of the
// generated copy() f of a data class whose primary constructor the code
// can't see, though it sees f (DATA_CLASS_INVISIBLE_COPY_USAGE,
// FirDataClassCopyUsageWillBecomeInaccessibleChecker). @ExposedCopyVisibility
// doesn't matter: the code is to migrate all the same.
func (c *Checker) invisibleCopyUse(f *types.FunSym, p syntax.Pos) {
	cls := dataCopy(f)
	if cls == nil {
		return
	}
	if cls.HiddenPrimary == nil {
		vis, consistent := primaryCtorVisibility(cls)
		// With @ConsistentCopyVisibility copy() is as visible as the
		// constructor. An internal constructor is the module's.
		if consistent || vis == syntax.Public || vis == syntax.Internal || c.lexicallyIn(cls, p) {
			return
		}
	}
	if c.file != nil && c.file.SuppressInvisible {
		return
	}
	c.warnf(p, "DATA_CLASS_INVISIBLE_COPY_USAGE_WARNING", "This 'copy()' exposes the non-public primary constructor of a 'data class'. See the appropriate 'data class' documentation or contact the 'data class' author for migration guidance. This will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-11914")
}

// dataCopyUses reports the uses of data classes' copy() in node n of the
// file's code, a call or a callable reference, whose calls refCalls are.
func (c *Checker) dataCopyUses(n any, refCalls map[*syntax.Call]bool) {
	switch n := n.(type) {
	case *syntax.Call:
		if n.Sym != nil && !refCalls[n] {
			c.invisibleCopyUse(n.Sym, calleePos(n))
		}
	case *syntax.Lambda:
		if n.Ref != nil && n.Ref.Name == "copy" {
			if f := refCallee(n); f != nil {
				c.invisibleCopyUse(f, n.P)
			}
		}
	}
}

// refCallee returns the function callable reference l calls, or nil.
func refCallee(l *syntax.Lambda) *types.FunSym {
	var f *types.FunSym
	syntax.Inspect(l.Body, func(m any) bool {
		if x, ok := m.(*syntax.Call); ok && f == nil && x.Sym != nil && x.Sym.Name == l.Ref.Name {
			f = x.Sym
		}
		return f == nil
	})
	return f
}

// nonPublicCopyInInline warns of the uses in public-API inline function
// d, a member of cls or not, of the generated copy() of a public-API data
// class whose primary constructor is private or internal, even
// @PublishedApi: copies of the function couldn't call it once copy() has
// the constructor's visibility (NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE,
// FirInlineDeclarationChecker).
func (c *Checker) nonPublicCopyInInline(d *syntax.FunDecl, cls *types.ClassSym) {
	if !publicAPIInline(d, cls) {
		return
	}
	what := "function"
	if d.Property != "" {
		what = "property accessor"
	}
	report := func(f *types.FunSym, p syntax.Pos) {
		k := dataCopy(f)
		if k == nil || k.HiddenPrimary != nil || !publicAPIClass(k) {
			return
		}
		if vis, consistent := primaryCtorVisibility(k); consistent || vis != syntax.Private && vis != syntax.Internal {
			return
		}
		c.warnf(p, "NON_PUBLIC_DATA_COPY_CALL_FROM_PUBLIC_INLINE_WARNING", "This 'copy' usage exposes the non-public primary constructor of a 'data class'. The 'copy' will change its visibility in future versions of Kotlin. The public-API inline %s will not be able to access non-public-API 'copy'. See https://youtrack.jetbrains.com/issue/KT-11914. This will become an error in a future release. See: https://youtrack.jetbrains.com/issue/KT-11914", what)
	}
	inspectInline(d, func(n any) bool {
		switch n := n.(type) {
		case *syntax.Lambda:
			if n.Ref != nil && n.Ref.Name == "copy" {
				if f := refCallee(n); f != nil {
					report(f, n.P)
				}
				return false
			}
		case *syntax.Call:
			if n.Sym != nil {
				report(n.Sym, calleePos(n))
			}
		}
		return true
	})
}
