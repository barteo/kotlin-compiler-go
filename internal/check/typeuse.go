package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Nullability inside the types of Java declarations, under
// Library.JavaTypes: the type annotations on type arguments, array
// elements and wildcards' bounds (classfile.TypeNull), as
// List<@Nullable String> or @NotNull T [], and jSpecify's null-marked
// code (@NullMarked), whose types are not platform types where they
// aren't annotated: a class type isn't null and a type parameter's use is
// as its argument is, as K2 reads them.

// nullKind is what nullability annotations make a type.
type nullKind uint8

const (
	nullNone        nullKind = iota // no annotation, or conflicting ones
	nullNotNull                     // @NotNull
	nullNullable                    // @Nullable
	nullUnspecified                 // jSpecify's @NullnessUnspecified: a platform type
)

// javaUnspecified are the descriptors of jSpecify's @NullnessUnspecified,
// of its 1.0 release's package and its earlier versions'.
var javaUnspecified = map[string]bool{
	"Lorg/jspecify/annotations/NullnessUnspecified;": true,
	"Lorg/jspecify/nullness/NullnessUnspecified;":    true,
}

// nullKindOf returns what the nullability annotations among as make a type.
func nullKindOf(as []string) nullKind {
	notNull, nullable, unspecified := false, false, false
	for _, a := range as {
		if nn, ok := javaNullability[a]; ok {
			notNull, nullable = notNull || nn, nullable || !nn
		}
		unspecified = unspecified || javaUnspecified[a]
	}
	switch {
	case notNull && !nullable:
		return nullNotNull
	case nullable && !notNull:
		return nullNullable
	case unspecified && !notNull && !nullable:
		return nullUnspecified
	}
	return nullNone
}

// typeUse enhances the type of a Java declaration, or of a class's
// supertype, by the nullability type annotations inside it and the
// defaults of null-marked code.
type typeUse struct {
	// nulls are the declaration's type's annotations: their descriptors,
	// by path.
	nulls map[string][]string
	// marked is set for a type in jSpecify's null-marked code.
	marked bool
	// topKind is what the declaration's annotations make the top of its
	// type, which they have already made it (see apply).
	topKind nullKind
}

// pathKey returns a map key for a type annotation's path.
func pathKey(path []classfile.PathStep) string {
	var b strings.Builder
	for _, s := range path {
		b.WriteByte('0' + s.Kind)
		b.WriteByte(s.Arg)
	}
	return b.String()
}

// add records annotation descriptor d at path, with the leading array
// step of a vararg parameter's path, whose type is its element's, cut:
// one on the array itself is left out.
func (u *typeUse) add(path []classfile.PathStep, d string, vararg bool) {
	if vararg {
		if len(path) == 0 || path[0].Kind != classfile.PathArray {
			return
		}
		path = path[1:]
	}
	if u.nulls == nil {
		u.nulls = map[string][]string{}
	}
	k := pathKey(path)
	u.nulls[k] = append(u.nulls[k], d)
}

// active reports whether u changes any type.
func (u *typeUse) active() bool { return u.marked || len(u.nulls) > 0 }

// apply returns t, the type of a Java declaration read from its signature
// (or a part of it at path), enhanced by u. The top of a declaration's
// type is left to its declaration annotations (enhance), but for
// null-marked code's default, which top sets: a type that annotations
// made non-null or nullable there is no longer a platform type, and keeps
// what they made it.
func (u *typeUse) apply(t types.Type, path []classfile.PathStep, top bool) types.Type {
	if t.K == types.Class && t.A != nil {
		args := slices.Clone(t.A.List)
		changed := false
		for i, a := range args {
			if a.V == types.Star || a.Raw {
				continue
			}
			p := append(slices.Clip(path), classfile.PathStep{Kind: classfile.PathTypeArg, Arg: byte(i)})
			if t.C == types.ArrayClass {
				p = append(slices.Clip(path), classfile.PathStep{Kind: classfile.PathArray})
			} else if a.V != types.Inv {
				p = append(p, classfile.PathStep{Kind: classfile.PathWildcard})
			}
			if n := u.apply(a.T, p, false); n != a.T {
				args[i].T, changed = n, true
			}
		}
		if changed {
			t.A = types.MakeArgs(args)
		}
	}
	if top {
		if u.marked && u.topKind == nullNone {
			return nullMarkedType(t)
		}
		return t
	}
	switch nullKindOf(u.nulls[pathKey(path)]) {
	case nullNotNull:
		if !javaCollection(t) || !t.P {
			return t.NonNull()
		}
		return t
	case nullNullable:
		return nullableJava(t)
	case nullUnspecified:
		if javaCollection(t) || t.N && !t.P {
			return t
		}
		return t.Platform()
	}
	if u.marked {
		return nullMarkedType(t)
	}
	return t
}

// nullMarkedType returns t, a platform type in null-marked code that no
// annotation says the nullability of, as K2 reads it: a type parameter's
// use as its argument is, another type non-null, but a Java collection,
// which stays a platform type, being both the mutable collection and the
// read-only one.
func nullMarkedType(t types.Type) types.Type {
	switch {
	case !t.P || javaCollection(t):
		return t
	case t.K == types.TypeParam:
		return types.ParamType(t.Param())
	}
	return t.NonNull()
}

// typeUseOf returns the typeUse of a Java declaration's type: the type
// annotations of member m with target and index, those of its declaration
// annotations decl whose classes are type annotations too where the type
// is an array, which javac writes on its element type and K2 reads there,
// as jSpecify's and the JetBrains annotations' of Java 8 and later
// (array is the number of array types around the element, which a vararg
// parameter's, whose type is the element's, counts), and null-marked code
// as marked says.
func (t *classTable) typeUseOf(nulls []classfile.TypeNull, target byte, index int, decl []string, array int, vararg, marked bool) typeUse {
	u := typeUse{marked: marked}
	for _, n := range nulls {
		if n.Target == target && n.Index == index && len(n.Path) > 0 {
			u.add(n.Path, n.Desc, vararg)
		}
	}
	if array > 0 {
		elem := make([]classfile.PathStep, array)
		for _, d := range decl {
			if _, ok := javaNullability[d]; (ok || javaUnspecified[d]) && t.typeAnnotationClass(d) {
				u.add(elem, d, vararg)
			}
		}
	}
	return u
}

// topTypeNulls returns the descriptors of those of nulls with target and
// index that are at the top of the type, which a class file has as type
// annotations only for annotation classes that are only type annotations,
// as jSpecify's: they are as the declaration's annotations are.
func topTypeNulls(nulls []classfile.TypeNull, target byte, index int) []string {
	var out []string
	for _, n := range nulls {
		if n.Target == target && n.Index == index && len(n.Path) == 0 {
			out = append(out, n.Desc)
		}
	}
	return out
}

// typeAnnotationClass reports whether the annotation class of descriptor d
// applies to types (TYPE_USE), as the class path has it, or, where it
// doesn't have it, as jSpecify's and the Checker Framework's do.
func (t *classTable) typeAnnotationClass(d string) bool {
	name := d[1 : len(d)-1]
	if t.cp != nil && t.cp.Has(name) {
		// Read from its class file rather than loaded, which a class's
		// loading mustn't do of another (see sigParser).
		if info, err := t.cp.Load(name); err == nil {
			return slices.Contains(info.JavaTargets, "TYPE_USE") || slices.Contains(info.KotlinTargets, "TYPE")
		}
	}
	return strings.HasPrefix(name, "org/jspecify/") || strings.HasPrefix(name, "org/checkerframework/checker/nullness/qual/")
}

// arrayDepth returns the number of array types around the element of t,
// a type read from a Java signature.
func arrayDepth(t types.Type) int {
	n := 0
	for t.K == types.Class && t.C == types.ArrayClass && t.A != nil {
		n++
		t = t.A.Get(0).T
	}
	if t.K == types.Class && t.C != nil && t.C.Array {
		n++ // a primitive array: its element is the primitive
	}
	return n
}

// withoutTypeAnnotations returns those of declaration annotations as that
// apply to the declaration's type itself, of an array, array levels deep:
// not those whose classes are type annotations, which apply to its
// element type (see typeUseOf).
func (t *classTable) withoutTypeAnnotations(as []string, array int) []string {
	if array == 0 {
		return as
	}
	var out []string
	for _, a := range as {
		if _, ok := javaNullability[a]; ok && t.typeAnnotationClass(a) {
			continue
		}
		out = append(out, a)
	}
	return out
}

// nullMarkedClass reports whether the members of Java class cls, read
// from info, are in jSpecify's null-marked code by default: the nearest
// of the class, the classes it is in and its package annotated
// @NullMarked or @NullUnmarked is @NullMarked.
func (t *classTable) nullMarkedClass(cls *types.ClassSym, info *classfile.Info) bool {
	if info.NullMarked != 0 {
		return info.NullMarked > 0
	}
	if info.Inner != nil && info.Inner.Outer != "" {
		if o := t.class(info.Inner.Outer); o != nil {
			if oi, err := t.cp.Load(info.Inner.Outer); err == nil {
				return t.nullMarkedClass(o, oi)
			}
		}
	}
	return t.nullMarkedPackage(cls.Name)
}

// nullMarkedPackage reports whether the package of class name is annotated
// @NullMarked, in its package-info.
func (t *classTable) nullMarkedPackage(name string) bool {
	i := strings.LastIndexByte(name, '/')
	if i < 0 || t.cp == nil {
		return false
	}
	pi := name[:i+1] + "package-info"
	if !t.cp.Has(pi) {
		return false
	}
	info, err := t.cp.Load(pi)
	return err == nil && info.NullMarked > 0
}
