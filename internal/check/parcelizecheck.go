package check

import (
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The checks of kotlinc's parcelize plugin (-parcelize): its FIR checkers
// of classes, constructors, properties, functions and annotations, with
// their names, positions and messages. A class they report an error of
// gets no code from the plugin (parcelBad). The annotations of the
// deprecated package kotlinx.android.parcel are the plugin's too: its
// @Parcelize, @RawValue and @IgnoredOnParcel are warned of
// (DEPRECATED_ANNOTATION), and its @TypeParceler, @WriteWith and Parceler
// are errors. @PolymorphicSealed and @ParcelTag, which are experimental,
// aren't checked.

const (
	parcelPkg    = "kotlinx/parcelize/"
	parcelOldPkg = "kotlinx/android/parcel/"
)

// parcelAnno returns the simple name of the class of annotation a if it is
// one of the plugin's, and whether it is of the deprecated package.
func (c *Checker) parcelAnno(a *syntax.Annotation) (name string, old bool) {
	if !strings.Contains(a.Name, "parcel") && !c.parcelImported(a.Name) {
		return "", false
	}
	cls := a.Class
	if cls == nil {
		cls = c.lookupClass(a.Name)
	}
	if cls == nil {
		return "", false
	}
	if n, ok := strings.CutPrefix(cls.Name, parcelPkg); ok {
		return n, false
	}
	if n, ok := strings.CutPrefix(cls.Name, parcelOldPkg); ok {
		return n, true
	}
	return "", false
}

// parcelImported reports whether the file imports a name of the plugin's
// packages that annotation name, as written, starts with.
func (c *Checker) parcelImported(name string) bool {
	first, _, _ := strings.Cut(name, ".")
	for _, imp := range c.file.Imports {
		if !strings.HasPrefix(imp.Path, "kotlinx.parcelize") && !strings.HasPrefix(imp.Path, "kotlinx.android.parcel") {
			continue
		}
		if imp.Star {
			return true
		}
		alias := imp.Alias
		if alias == "" {
			alias = imp.Path[strings.LastIndexByte(imp.Path, '.')+1:]
		}
		if alias == first {
			return true
		}
	}
	return c.file.Package == "kotlinx.parcelize" || c.file.Package == "kotlinx.android.parcel"
}

// parcelizeOf reports whether class d is one the plugin makes Parcelable:
// annotated @Parcelize, or a direct subclass of a sealed class that is.
func (c *Checker) parcelizeOf(d *syntax.ClassDecl) bool {
	if c.u.parcelDecls[d] || c.parcelLocal[d] {
		return true
	}
	for _, s := range d.Supers {
		if s.T.K == types.Class {
			if sd, ok := s.T.C.Decl.(*syntax.ClassDecl); ok && sd.Sealed && c.u.parcelDecls[sd] {
				return true
			}
		}
	}
	return false
}

// markParcelLocal records that local class or object expression d is
// annotated @Parcelize.
func (c *Checker) markParcelLocal(d *syntax.ClassDecl) {
	if c.parcelLocal == nil {
		c.parcelLocal = map[*syntax.ClassDecl]bool{}
	}
	c.parcelLocal[d] = true
}

// parcelHasAnnotation reports whether annotations as have the plugin's
// annotation of simple name name, of either package.
func (c *Checker) parcelHasAnnotation(as []syntax.Annotation, name string) bool {
	for i := range as {
		if n, _ := c.parcelAnno(&as[i]); n == name {
			return true
		}
	}
	return false
}

// parcelReport reports an error of the plugin's on class d, which then
// gets no code from it.
func (c *Checker) parcelReport(d *syntax.ClassDecl, p syntax.Pos, name, msg string, args ...any) {
	c.errorf(p, name, msg, args...)
	if d != nil {
		if c.parcelBad == nil {
			c.parcelBad = map[*syntax.ClassDecl]bool{}
		}
		c.parcelBad[d] = true
	}
}

// parcelizeChecks checks class d as the plugin's checkers do.
func (c *Checker) parcelizeChecks(d *syntax.ClassDecl) {
	if !c.u.parcelize || d.Sym == nil {
		return
	}
	c.parcelerCompanion(d)
	c.parcelAnnotations(d)
	c.parcelCreatorProperty(d)
	if !c.parcelizeOf(d) {
		return
	}
	if !c.parcelClass(d) {
		return
	}
	c.parcelConstructor(d)
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.PropDecl:
			c.parcelProperty(d, m)
		case *syntax.FunDecl:
			if !m.Plugin && m.Override && parcelWriteToParcelShape(m) {
				c.parcelReport(d, m.PosOf("override", m.P), "OVERRIDING_WRITE_TO_PARCEL_IS_NOT_ALLOWED",
					"overriding 'writeToParcel' is not allowed. Use 'Parceler' companion object instead.")
			}
		}
	}
	for _, p := range d.CtorParams {
		if p.IsProp {
			c.parcelCtorProperty(d, p)
		}
	}
}

// parcelClass checks a class the plugin makes Parcelable, as its class
// checker does. It returns false where the checker stops.
func (c *Checker) parcelClass(d *syntax.ClassDecl) bool {
	name := d.NameP
	if name == (syntax.Pos{}) {
		name = d.P
	}
	switch {
	case d.Anonymous:
		c.parcelReport(d, d.P, "PARCELABLE_CANT_BE_ANONYMOUS_OBJECT", "'Parcelable' cannot be an anonymous object.")
		return false
	case d.Annotation:
		c.parcelReport(d, name, "PARCELABLE_CANT_BE_ANNOTATION_CLASS", "'Parcelable' cannot be an 'annotation class'.")
		// The plugin declares its members in it too.
		c.errorf(name, "ANNOTATION_CLASS_MEMBER", "members are prohibited in annotation classes")
		return false
	case d.Interface && !d.Sealed:
		c.parcelReport(d, name, "PARCELABLE_CANT_BE_NON_SEALED_INTERFACE", "'Parcelable' cannot be a non-sealed interface.")
		return false
	}
	for _, m := range d.Members {
		if cd, ok := m.(*syntax.ClassDecl); ok && cd.Companion && cd.Name == "CREATOR" {
			c.parcelReport(d, cd.NameP, "CREATOR_DEFINITION_IS_NOT_ALLOWED", "'CREATOR' definition is not allowed. Use 'Parceler' companion object instead.")
		}
	}
	if d.Inner {
		c.parcelReport(d, d.PosOf("inner", d.P), "PARCELABLE_CANT_BE_INNER_CLASS", "'Parcelable' cannot be an inner class.")
	}
	if d.Local {
		c.parcelReport(d, name, "PARCELABLE_CANT_BE_LOCAL_CLASS", "'Parcelable' cannot be a local class.")
	}
	if !d.Interface && !d.Enum && !d.Object && d.Abstract {
		c.parcelReport(d, d.PosOf("abstract", d.P), "PARCELABLE_SHOULD_BE_INSTANTIABLE", "'Parcelable' cannot be an abstract class.")
	}
	parcelable := c.u.ext.class("android/os/Parcelable")
	if parcelable == nil || !d.Sym.IsSubclassOf(parcelable) {
		c.parcelReport(d, name, "NO_PARCELABLE_SUPERTYPE", "no 'Parcelable' supertype.")
	}
	for _, s := range d.Supers {
		if s.Delegate != nil && parcelable != nil && s.T.K == types.Class && s.T.C.IsSubclassOf(parcelable) {
			c.parcelReport(d, s.ByP, "PARCELABLE_DELEGATE_IS_NOT_ALLOWED", "delegating 'Parcelable' is not allowed.")
		}
	}
	if !d.HasPrimary && !d.Object && !d.Interface {
		for _, m := range d.Members {
			if _, ok := m.(*syntax.SecondaryCtor); ok {
				c.parcelReport(d, name, "PARCELABLE_SHOULD_HAVE_PRIMARY_CONSTRUCTOR", "'Parcelable' must have a primary constructor.")
				break
			}
		}
	}
	return true
}

// parcelCustomParceler reports whether class d's companion object is a
// Parceler: of kotlinx.parcelize, or of either package (old).
func (c *Checker) parcelCustomParceler(d *syntax.ClassDecl, old bool) bool {
	comp := d.Sym.Companion
	if comp == nil {
		return false
	}
	for _, n := range []string{parcelPkg + "Parceler", parcelOldPkg + "Parceler"} {
		if pc := c.u.ext.class(n); pc != nil && comp.IsSubclassOf(pc) {
			return true
		}
		if !old {
			break
		}
	}
	return false
}

// parcelConstructor checks the primary constructor of a class the plugin
// makes Parcelable, as its constructor checker does.
func (c *Checker) parcelConstructor(d *syntax.ClassDecl) {
	if !d.WrittenPrimary || d.Object || d.Interface || c.parcelCustomParceler(d, true) {
		return
	}
	if len(d.CtorParams) == 0 {
		c.warnf(d.NameP, "PARCELABLE_PRIMARY_CONSTRUCTOR_IS_EMPTY", "the primary constructor is empty, no data will be serialized to 'Parcel'.")
		return
	}
	for _, p := range d.CtorParams {
		if !p.IsProp {
			c.parcelReport(d, p.P, "PARCELABLE_CONSTRUCTOR_PARAMETER_SHOULD_BE_VAL_OR_VAR", "'Parcelable' constructor parameter must be 'val' or 'var'.")
			continue
		}
		if p.Default != nil {
			continue
		}
		for i := range p.Modifiers.Annotations {
			a := &p.Modifiers.Annotations[i]
			if a.Target != "" && a.Target != "property" {
				continue
			}
			if n, _ := c.parcelAnno(a); n == "IgnoredOnParcel" {
				c.warnf(a.P, "INAPPLICABLE_IGNORED_ON_PARCEL_CONSTRUCTOR_PROPERTY", "'@IgnoredOnParcel' is inapplicable to properties without default value declared in the primary constructor.")
				break
			}
		}
	}
}

// parcelIgnored reports whether property annotations as, or its getter's
// gas, have @IgnoredOnParcel.
func (c *Checker) parcelIgnored(as []syntax.Annotation, gas []syntax.Annotation) bool {
	return c.parcelHasAnnotation(as, "IgnoredOnParcel") || c.parcelHasAnnotation(gas, "IgnoredOnParcel")
}

// parcelProperty checks a property in the body of a class the plugin
// makes Parcelable, which it doesn't write.
func (c *Checker) parcelProperty(d *syntax.ClassDecl, pd *syntax.PropDecl) {
	if pd.Recv != nil || !serialHasField(pd) && pd.DelegateOf == nil || c.parcelCustomParceler(d, false) {
		return
	}
	var gas []syntax.Annotation
	if pd.Getter != nil {
		gas = pd.Getter.Annotations
	}
	if c.parcelIgnored(pd.Annotations, gas) {
		return
	}
	c.warnf(pd.NameP, "PROPERTY_WONT_BE_SERIALIZED", "property will not be serialized into a 'Parcel'. Add '@IgnoredOnParcel' annotation to remove the warning.")
}

// parcelCtorProperty checks the type of a constructor property of a class
// the plugin makes Parcelable, as its property checker does: one it
// can't write, but with writeValue, which needs @RawValue.
func (c *Checker) parcelCtorProperty(d *syntax.ClassDecl, p *syntax.CtorParam) {
	if p.Sym == nil || p.Sym.Type.K == types.Invalid || p.Type == nil || c.parcelCustomParceler(d, false) {
		return
	}
	if c.parcelHasAnnotation(p.Modifiers.Annotations, "IgnoredOnParcel") {
		return
	}
	custom := c.parcelCustomTypes(p.Modifiers.Annotations)
	custom = append(custom, c.parcelCustomTypes(d.Annotations)...)
	t := p.Sym.Type
	unsupported := c.parcelUnsupported(t, p.Type, custom, false, map[*types.ClassSym]bool{})
	at := p.Type.P
	for _, a := range p.Type.Annotations {
		if a.P.Line < at.Line || a.P.Line == at.Line && a.P.Col < at.Col {
			at = a.P
		}
	}
	if slices.ContainsFunc(unsupported, func(u types.Type) bool { return c.sameType(u, t) }) {
		c.parcelReport(d, at, "PARCELABLE_TYPE_NOT_SUPPORTED", "type is not directly supported by 'Parcelize'. Annotate the parameter type with '@RawValue' if you want it to be serialized using 'writeValue()'.")
		return
	}
	for _, u := range unsupported {
		c.parcelReport(d, at, "PARCELABLE_TYPE_CONTAINS_NOT_SUPPORTED", "type is not directly supported by 'Parcelize' because it contains an instance of %s. Add the '@TypeParceler<%s, ...>' annotation to provide the missing serialization logic.", u, u)
	}
}

// parcelCustomTypes returns the types that the @TypeParceler annotations
// among as name.
func (c *Checker) parcelCustomTypes(as []syntax.Annotation) []types.Type {
	var ts []types.Type
	for i := range as {
		a := &as[i]
		if n, _ := c.parcelAnno(a); n != "TypeParceler" || len(a.TypeArgs) != 2 || a.TypeArgs[0].Type == nil {
			continue
		}
		ts = append(ts, c.resolveType(a.TypeArgs[0].Type))
	}
	return ts
}

// parcelBaseTypes are the classes the plugin writes as they are, and
// parcelContainers those it writes by their type arguments, as its
// BuiltinParcelableTypes lists them.
var (
	parcelBaseTypes = setOf(
		"android.os.Bundle", "android.os.PersistableBundle", "android.text.SpannableString", "android.util.Size", "android.util.SizeF",
		"android.util.SparseBooleanArray", "android.util.SparseIntArray", "android.util.SparseLongArray", "java.io.FileDescriptor",
		"java.lang.Boolean", "java.lang.Byte", "java.lang.CharSequence", "java.lang.Character", "java.lang.Double", "java.lang.Float",
		"java.lang.Integer", "java.lang.Long", "java.lang.Short", "java.lang.String",
		"kotlin.Boolean", "kotlin.BooleanArray", "kotlin.Byte", "kotlin.ByteArray", "kotlin.Char", "kotlin.CharArray", "kotlin.CharSequence",
		"kotlin.Double", "kotlin.DoubleArray", "kotlin.Float", "kotlin.FloatArray", "kotlin.Int", "kotlin.IntArray", "kotlin.Long",
		"kotlin.LongArray", "kotlin.Short", "kotlin.String", "kotlin.UByte", "kotlin.UByteArray", "kotlin.UInt", "kotlin.UIntArray",
		"kotlin.ULong", "kotlin.ULongArray", "kotlin.UShort", "kotlin.UShortArray",
		"android.os.Parcelable", "android.os.IBinder", "java.io.Serializable",
		"kotlin.time.Duration", "kotlin.ranges.CharRange", "kotlin.ranges.IntRange", "kotlin.ranges.LongRange", "kotlin.uuid.Uuid")
	parcelContainers = setOf(
		"android.util.SparseArray", "java.util.ArrayDeque", "java.util.ArrayList", "java.util.HashMap", "java.util.HashSet",
		"java.util.LinkedHashMap", "java.util.LinkedHashSet", "java.util.List", "java.util.Map", "java.util.NavigableMap",
		"java.util.NavigableSet", "java.util.Set", "java.util.SortedMap", "java.util.SortedSet", "java.util.TreeMap",
		"java.util.concurrent.ConcurrentHashMap", "kotlin.Array", "kotlin.collections.ArrayDeque", "kotlin.collections.ArrayList",
		"kotlin.collections.HashMap", "kotlin.collections.HashSet", "kotlin.collections.LinkedHashMap", "kotlin.collections.LinkedHashSet",
		"kotlin.collections.List", "kotlin.collections.Map", "kotlin.collections.MutableList", "kotlin.collections.MutableMap",
		"kotlin.collections.MutableSet", "kotlin.collections.Set",
		"kotlinx.collections.immutable.PersistentList", "kotlinx.collections.immutable.ImmutableList",
		"kotlinx.collections.immutable.PersistentSet", "kotlinx.collections.immutable.ImmutableSet",
		"kotlinx.collections.immutable.PersistentMap", "kotlinx.collections.immutable.ImmutableMap")
)

func setOf(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

// parcelKindNames are the qualified names of the built-in types.
var parcelKindNames = map[types.Kind]string{
	types.Bool: "kotlin.Boolean", types.Int: "kotlin.Int", types.Long: "kotlin.Long", types.Double: "kotlin.Double",
	types.Char: "kotlin.Char", types.Float: "kotlin.Float", types.Byte: "kotlin.Byte", types.Short: "kotlin.Short",
	types.String: "kotlin.String", types.Any: "kotlin.Any", types.Unit: "kotlin.Unit",
}

// parcelUnsupported returns the types in type t, written as ref if it is
// known, that the plugin can't write but with writeValue: t itself, or
// those of its type arguments where it is a container it writes by them,
// as its checkParcelableType finds them. custom are the types that
// @TypeParceler annotations name. seen guards against data classes
// that hold themselves.
func (c *Checker) parcelUnsupported(t types.Type, ref *syntax.TypeRef, custom []types.Type, inData bool, seen map[*types.ClassSym]bool) []types.Type {
	if ref != nil && (c.parcelHasAnnotation(ref.Annotations, "RawValue") || c.parcelHasAnnotation(ref.Annotations, "WriteWith")) {
		return nil
	}
	for _, ct := range custom {
		if c.sameType(ct, t) || t.N && c.sameType(ct, t.NonNull()) {
			return nil
		}
	}
	upper := t
	for upper.IsParam() {
		if upper.K != types.TypeParam || upper.Param() == nil {
			return []types.Type{t}
		}
		upper = c.parcelErasedBound(upper.Param())
	}
	var fq string
	var cls *types.ClassSym
	switch upper.K {
	case types.Class:
		cls = upper.C
		cls.Ensure()
		fq = fqName(cls)
	case types.Invalid, types.Nothing, types.Null, types.Range, types.TypeVar:
		return []types.Type{t}
	default:
		fq = parcelKindNames[upper.K]
	}
	if cls != nil && (cls.Object || cls.Entries != nil) {
		return nil
	}
	if parcelBaseTypes[fq] {
		return nil
	}
	if parcelContainers[fq] {
		var out []types.Type
		n := 0
		if upper.A != nil {
			n = upper.A.Len()
		}
		if cls != nil && cls.Array && n == 0 {
			// kotlin.Array<T>, whose element kc keeps apart.
			e := types.ArrayElem(upper)
			return c.parcelUnsupported(e, parcelArgRef(ref, upper, 0), custom, false, seen)
		}
		for i := range n {
			e := parcelArg(upper, i)
			for _, u := range c.parcelUnsupported(e, parcelArgRef(ref, upper, i), custom, false, seen) {
				if !slices.ContainsFunc(out, func(o types.Type) bool { return c.sameType(o, u) }) {
					out = append(out, u)
				}
			}
		}
		return out
	}
	if cls == nil {
		return []types.Type{t}
	}
	if upper.IsFunc() {
		return nil
	}
	for _, n := range []string{"android/os/Parcelable", "android/os/IBinder"} {
		if s := c.u.ext.class(n); s != nil && cls.IsSubclassOf(s) {
			return nil
		}
	}
	if cls.Data && (inData || ref != nil && c.parcelHasAnnotation(ref.Annotations, "DataClass")) {
		cd, ok := cls.Decl.(*syntax.ClassDecl)
		if !ok {
			return nil // kotlinc's plugin finds no properties of another module's
		}
		if seen[cls] {
			return nil
		}
		seen[cls] = true
		if cd.CtorMods.Visibility == syntax.Private || cd.CtorMods.Visibility == syntax.Protected {
			return []types.Type{t}
		}
		var out []types.Type
		for _, p := range cd.CtorParams {
			if !p.IsProp {
				continue
			}
			if p.Visibility == syntax.Private || p.Visibility == syntax.Protected {
				return []types.Type{t}
			}
			if p.Sym == nil {
				continue
			}
			pt := p.Sym.Type
			if upper.A != nil && upper.A.Len() == len(cls.TypeParams) {
				sub := types.Subst{}
				for i, tp := range cls.TypeParams {
					sub[tp] = upper.A.Get(i)
				}
				pt = sub.Apply(pt)
			}
			for _, u := range c.parcelUnsupported(pt, nil, custom, true, seen) {
				if !slices.ContainsFunc(out, func(o types.Type) bool { return c.sameType(o, u) }) {
					out = append(out, u)
				}
			}
		}
		return out
	}
	if s := c.u.ext.class("java/io/Serializable"); s != nil && cls.IsSubclassOf(s) || cls.Array {
		return nil // arrays are Serializable on the JVM
	}
	return []types.Type{t}
}

// parcelErasedBound returns the bound of type parameter p that the plugin
// erases it to: its first bound that is a class rather than an interface,
// or else its first.
func (c *Checker) parcelErasedBound(p *types.TypeParamSym) types.Type {
	if len(p.Bounds) == 0 {
		return types.AnyType.Nullable()
	}
	for _, b := range p.Bounds {
		if b.K != types.Class {
			if b.K != types.TypeParam {
				return b
			}
			continue
		}
		b.C.Ensure()
		if !b.C.Interface && !b.C.Annotation {
			return b
		}
	}
	return p.Bounds[0]
}

// parcelWriteToParcelShape reports whether function f has the shape the
// plugin's function checker takes for writeToParcel, whatever its name:
// two parameters, the second an Int, and Unit as its result.
func parcelWriteToParcelShape(f *syntax.FunDecl) bool {
	if len(f.TypeParams) > 0 || len(f.Params) != 2 || f.Recv != nil {
		return false
	}
	if t := f.Params[1].Type; t == nil || t.Name != "Int" && t.Name != "kotlin.Int" || t.Nullable {
		return false
	}
	if f.Ret != nil {
		return f.Ret.Name == "Unit" || f.Ret.Name == "kotlin.Unit"
	}
	return f.ExprBody == nil
}

// parcelCreatorProperty reports a @JvmField property CREATOR of companion
// object d of a class the plugin makes Parcelable, which writes its own.
func (c *Checker) parcelCreatorProperty(d *syntax.ClassDecl) {
	if !d.Companion || d.Sym.Outer == nil {
		return
	}
	outer, ok := d.Sym.Outer.Decl.(*syntax.ClassDecl)
	if !ok || !c.parcelizeOf(outer) {
		return
	}
	for _, m := range d.Members {
		if pd, ok := m.(*syntax.PropDecl); ok && pd.Name == "CREATOR" && c.findAnnotation(pd.Annotations, "", "JvmField", "kotlin/jvm/JvmField") != nil {
			c.parcelReport(outer, pd.NameP, "CREATOR_DEFINITION_IS_NOT_ALLOWED", "'CREATOR' definition is not allowed. Use 'Parceler' companion object instead.")
		}
	}
}

// parcelerCompanion reports a companion object of class d that is the
// deprecated package's Parceler.
func (c *Checker) parcelerCompanion(d *syntax.ClassDecl) {
	for _, m := range d.Members {
		cd, ok := m.(*syntax.ClassDecl)
		if !ok || !cd.Companion || cd.Sym == nil {
			continue
		}
		if old := c.u.ext.class(parcelOldPkg + "Parceler"); old != nil && cd.Sym != old && cd.Sym.IsSubclassOf(old) {
			p := cd.NameP
			if p == (syntax.Pos{}) {
				p = cd.PosOf("object", cd.P)
			}
			c.errorf(p, "DEPRECATED_PARCELER", "'kotlinx.android.parcel.Parceler' is deprecated. Use 'kotlinx.parcelize.Parceler' instead.")
		}
	}
}

// parcelAnnotations checks the plugin's annotations on class d and on its
// constructor's parameters and their types, as its annotation checker
// does.
func (c *Checker) parcelAnnotations(d *syntax.ClassDecl) {
	c.parcelAnnotationList(d, d, d.Annotations, false)
	if as, ok := c.file.Annotated[d]; ok && d.Anonymous {
		c.parcelAnnotationList(d, d, as, false)
	}
	c.parcelAnnotationList(d, d, d.StmtAnnotations, false)
	for _, p := range d.CtorParams {
		c.parcelAnnotationList(d, nil, p.Modifiers.Annotations, p.IsProp)
		c.parcelTypeAnnotations(d, p.Type)
	}
	for _, m := range d.Members {
		switch m := m.(type) {
		case *syntax.PropDecl:
			c.parcelAnnotationList(d, nil, m.Annotations, false)
			c.parcelTypeAnnotations(d, m.Type)
		case *syntax.FunDecl:
			if m.Plugin {
				continue
			}
			c.parcelAnnotationList(d, nil, m.Annotations, false)
			for _, p := range m.Params {
				c.parcelAnnotationList(d, nil, p.Annotations, false)
				c.parcelTypeAnnotations(d, p.Type)
			}
			c.parcelTypeAnnotations(d, m.Ret)
		}
	}
}

// parcelTypeAnnotations checks the plugin's annotations in type ref, of
// a declaration in class d: @WriteWith, on the type it is on.
func (c *Checker) parcelTypeAnnotations(d *syntax.ClassDecl, ref *syntax.TypeRef) {
	if ref == nil {
		return
	}
	for i := range ref.Annotations {
		a := &ref.Annotations[i]
		name, old := c.parcelAnno(a)
		switch name {
		case "WriteWith":
			if old {
				c.errorf(a.P, "FORBIDDEN_DEPRECATED_ANNOTATION", "parceler-related annotations from package 'kotlinx.android.parcel' are forbidden. Change package to 'kotlinx.parcelize'.")
				continue
			}
			c.parcelWriteWith(d, a, ref)
		case "TypeParceler":
			if old {
				c.errorf(a.P, "FORBIDDEN_DEPRECATED_ANNOTATION", "parceler-related annotations from package 'kotlinx.android.parcel' are forbidden. Change package to 'kotlinx.parcelize'.")
				continue
			}
			c.parcelShouldBeParcelize(d, a)
		case "RawValue", "IgnoredOnParcel", "Parcelize":
			if old {
				c.warnf(a.P, "DEPRECATED_ANNOTATION", "parcelize annotations from package 'kotlinx.android.parcel' are deprecated. Change package to 'kotlinx.parcelize'.")
			}
		}
	}
	for _, r := range ref.Args {
		c.parcelTypeAnnotations(d, r.Type)
	}
	for _, r := range append([]*syntax.TypeRef{ref.Ret, ref.Recv}, ref.Params...) {
		c.parcelTypeAnnotations(d, r)
	}
}

// parcelCallee returns the position of the name of annotation a, after
// its @ and use-site target.
func parcelCallee(a *syntax.Annotation) syntax.Pos {
	p := a.P
	if a.Implicit {
		return p
	}
	p.Col++
	if a.Target != "" {
		p.Col += len(a.Target) + 1
	}
	return p
}

// parcelShouldBeParcelize reports @TypeParceler or @WriteWith a in class
// d that isn't made Parcelable.
func (c *Checker) parcelShouldBeParcelize(d *syntax.ClassDecl, a *syntax.Annotation) {
	if c.parcelizeOf(d) {
		return
	}
	c.errorf(parcelCallee(a), "CLASS_SHOULD_BE_PARCELIZE", "'%s' must be annotated with '@Parcelize'.", parcelClassName(d))
}

// parcelClassName names class d as the plugin's messages quote it.
func parcelClassName(d *syntax.ClassDecl) string {
	if d.Anonymous || d.Name == "" {
		return "<anonymous>"
	}
	return d.Name
}

// parcelAnnotationList checks the plugin's annotations among as, on class
// cls (a class's own), or on a declaration of class d: on a constructor
// property if ctorProp.
func (c *Checker) parcelAnnotationList(d, cls *syntax.ClassDecl, as []syntax.Annotation, ctorProp bool) {
	for i := range as {
		a := &as[i]
		name, old := c.parcelAnno(a)
		switch name {
		case "TypeParceler", "WriteWith":
			if old {
				c.errorf(a.P, "FORBIDDEN_DEPRECATED_ANNOTATION", "parceler-related annotations from package 'kotlinx.android.parcel' are forbidden. Change package to 'kotlinx.parcelize'.")
				continue
			}
			if name == "WriteWith" {
				c.parcelShouldBeParcelize(d, a)
				continue
			}
			c.parcelTypeParceler(d, a, as, ctorProp)
		case "RawValue", "IgnoredOnParcel", "Parcelize":
			if old {
				c.warnf(a.P, "DEPRECATED_ANNOTATION", "parcelize annotations from package 'kotlinx.android.parcel' are deprecated. Change package to 'kotlinx.parcelize'.")
			}
		}
	}
}

// parcelTypeParceler checks @TypeParceler a among the annotations as of
// a declaration of class d, a constructor property if ctorProp: it maps
// a type once, in a class made Parcelable, and isn't the class's own
// again on a property.
func (c *Checker) parcelTypeParceler(d *syntax.ClassDecl, a *syntax.Annotation, as []syntax.Annotation, ctorProp bool) {
	if len(a.TypeArgs) != 2 || a.TypeArgs[0].Type == nil {
		return
	}
	t := c.resolveType(a.TypeArgs[0].Type)
	n := 0
	for i := range as {
		b := &as[i]
		if name, _ := c.parcelAnno(b); name != "TypeParceler" || len(b.TypeArgs) != 2 || b.TypeArgs[0].Type == nil {
			continue
		}
		if c.sameType(c.resolveType(b.TypeArgs[0].Type), t) {
			n++
		}
	}
	if n > 1 {
		c.parcelReport(d, a.TypeArgs[0].P, "DUPLICATING_TYPE_PARCELERS", "duplicating 'TypeParceler' annotations.")
		return
	}
	c.parcelShouldBeParcelize(d, a)
	if !ctorProp || a.TypeArgs[1].Type == nil {
		return
	}
	p := c.resolveType(a.TypeArgs[1].Type)
	for i := range d.Annotations {
		b := &d.Annotations[i]
		if name, old := c.parcelAnno(b); name != "TypeParceler" || old || len(b.TypeArgs) != 2 || b.TypeArgs[0].Type == nil || b.TypeArgs[1].Type == nil {
			continue
		}
		if c.sameType(c.resolveType(b.TypeArgs[0].Type), t) && c.sameType(c.resolveType(b.TypeArgs[1].Type), p) {
			c.warnf(parcelCallee(a), "REDUNDANT_TYPE_PARCELER", "this 'TypeParceler' is already provided for '%s'.", parcelClassName(d))
			return
		}
	}
}

// parcelWriteWith checks @WriteWith<P> a on type ref, in class d: P is an
// object, a Parceler of a supertype of the type.
func (c *Checker) parcelWriteWith(d *syntax.ClassDecl, a *syntax.Annotation, ref *syntax.TypeRef) {
	c.parcelShouldBeParcelize(d, a)
	if len(a.TypeArgs) != 1 || a.TypeArgs[0].Type == nil {
		return
	}
	at := a.TypeArgs[0].P
	pt := c.resolveType(a.TypeArgs[0].Type)
	if pt.K != types.Class || !pt.C.Object {
		c.parcelReport(d, at, "PARCELER_SHOULD_BE_OBJECT", "parceler must be an object.")
	}
	if pt.K != types.Class {
		return
	}
	pc := c.u.ext.class(parcelPkg + "Parceler")
	if pc == nil {
		return
	}
	sup, ok := c.asSuper(pt, pc)
	if !ok || sup.A == nil || sup.A.Len() != 1 {
		return
	}
	want := parcelArg(sup, 0)
	target := c.resolveType(ref)
	if target.K == types.Invalid {
		return
	}
	if !c.subtype(target.NonNull(), want) {
		c.parcelReport(d, at, "PARCELER_TYPE_INCOMPATIBLE", "parceler type %s is incompatible with %s.", pt, target)
	}
}
