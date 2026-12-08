package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// Rich errors (KT-68296), experimental in Kotlin 2.5 and test-only: error
// classes and objects, error class E, which extend kotlin.RichError; the
// union types of a value's type and errors, String | E, whose values are
// either; the error-safe call x|.f(), which calls f on the value and
// passes an error on; and kotlin.NonError, the supertype of the types
// that hold no error.
//
// A union type is, as an intersection type is, a synthetic type
// parameter (types.TypeParamSym.Union), whose Bounds are its primary
// type, which may be nullable or Nothing, and its error types. Subtyping
// sees its components (unionSubtype).

// richErrors reports whether the RichErrors feature is on.
func (c *Checker) richErrors() bool { return c.u.features.On(langfeat.RichErrors) }

// richErrorsFeature reports the use, at p, of rich errors with the
// feature off.
func (c *Checker) richErrorsFeature(p syntax.Pos) {
	if !c.richErrors() {
		c.unsupportedFeature(p, "rich errors")
	}
}

// Diagnostics of union types kotlinc's type resolution gives as error
// types, which their type references report.
const (
	nonErrorWrongPosition   = "NON_ERROR_COMPONENT_WRONG_POSITION_IN_UNION_TYPE"
	nullableErrorComponent  = "NULLABLE_ERROR_COMPONENT_IN_UNION_TYPE"
	nullableNestedUnion     = "NULLABLE_NESTED_UNION_TYPE"
	nonErrorInNestedUnion   = "NON_ERROR_COMPONENT_IN_NESTED_UNION_TYPE"
	multipleParamsHoldError = "MULTIPLE_TYPE_PARAMETERS_CAN_HOLD_ERROR"
)

var unionMsgs = map[string]string{
	nonErrorWrongPosition:   "Non-error component must appear first in union type.",
	nullableErrorComponent:  "Error component of union type cannot be nullable.",
	nullableNestedUnion:     "Nested union types cannot be nullable.",
	nonErrorInNestedUnion:   "Nested union type cannot have a non-error component.",
	multipleParamsHoldError: "Multiple type parameters in union type can be inferred to an error class.",
}

// resolveUnion resolves a union type reference, A | E1 | E2, as kotlinc's
// FirTypeResolverImpl and FirUnionTypeChecker do, and reports what is
// wrong with it.
func (c *Checker) resolveUnion(ref *syntax.TypeRef) types.Type {
	t, diag := c.resolveUnion1(ref)
	if diag != "" {
		c.errorf(ref.P, diag, "%s", unionMsgs[diag])
	}
	return t
}

// resolveUnion1 is resolveUnion, which returns the diagnostic of the
// error type kotlinc resolves the reference to, instead of reporting it.
// A nested union passes its diagnostic on, as an error type does.
func (c *Checker) resolveUnion1(ref *syntax.TypeRef) (types.Type, string) {
	c.richErrorsFeature(ref.P)
	comps := make([]types.Type, len(ref.Union))
	inner := ""
	for i, r := range ref.Union {
		if r.Union != nil && r.Known == nil {
			// A nested union, (E1 | E2), reports its own diagnostic too.
			t, d := c.resolveUnion1(r)
			t = c.typeMarkers(r, t)
			if d != "" {
				c.errorf(r.P, d, "%s", unionMsgs[d])
				if inner == "" {
					inner = d
				}
			}
			comps[i] = t
			continue
		}
		comps[i] = c.resolveType(r)
	}
	first := comps[0]
	var prim types.Type
	errs := comps
	switch {
	case c.nonRichError(first):
		prim, errs = first, comps[1:]
		if ref.Nullable {
			prim = prim.Nullable()
		}
	case ref.Nullable:
		prim = types.NothingType.Nullable()
	default:
		prim = types.NothingType
	}
	t, diag := c.unifyUnion(prim, errs)
	if diag == "" && inner != "" && t.K == types.Invalid {
		diag = inner
	}
	for _, e := range errs {
		if c.nonRichError(e) {
			return types.InvalidType, nonErrorWrongPosition
		}
	}
	if diag == "" && t.IsUnion() && c.multipleErrorParams(t) {
		diag = multipleParamsHoldError
	}
	return t, diag
}

// unifyUnion returns the union type of primary type prim and error types errs,
// as kotlinc's ConeTypeUnifier: nested unions are flattened, a single
// error of a Nothing primary type is the error type itself, and
// duplicates are dropped. It returns the diagnostic of an error type.
func (c *Checker) unifyUnion(prim types.Type, errs []types.Type) (types.Type, string) {
	if prim.IsUnion() {
		p, es := types.UnionParts(prim)
		return c.unifyUnion(p, append(append([]types.Type(nil), es...), errs...))
	}
	var flat []types.Type
	diag := ""
	var walk func(t types.Type)
	walk = func(t types.Type) {
		if !t.IsUnion() {
			flat = append(flat, t)
			return
		}
		p, es := types.UnionParts(t)
		if p.K != types.Nothing || p.N {
			if diag == "" {
				if isNothing(p) {
					diag = nullableNestedUnion
				} else {
					diag = nonErrorInNestedUnion
				}
			}
			flat = append(flat, types.InvalidType)
			return
		}
		for _, e := range es {
			walk(e)
		}
	}
	for _, e := range errs {
		walk(e)
	}
	if len(flat) == 1 && isNothing(prim) {
		e := flat[0]
		if prim.N {
			e = e.Nullable()
		}
		return e, ""
	}
	for _, e := range flat {
		if e.K == types.Invalid {
			return types.InvalidType, diag
		}
		if e.N {
			return types.InvalidType, nullableErrorComponent
		}
	}
	var distinct []types.Type
	seen := map[any]bool{}
	for _, e := range flat {
		var k any = e
		switch {
		case e.K == types.Class:
			k = e.C
		case e.IsParam():
			k = e.Param()
		}
		if !seen[k] {
			seen[k] = true
			distinct = append(distinct, e)
		}
	}
	return c.internUnion(prim, distinct), ""
}

// isNothing reports whether t is Nothing or Nothing?.
func isNothing(t types.Type) bool { return t.K == types.Nothing || t.K == types.Null }

// nonRichError reports whether t, a component of a union type, is a
// value's type rather than an error type: a type of a class but an
// error class or kotlin.RichError, of a typealias of one, or of a type
// parameter not bounded by one of those or by a union of errors alone, as
// kotlinc's isNonRichError.
func (c *Checker) nonRichError(t types.Type) bool {
	return c.nonRichError1(t, map[*types.TypeParamSym]bool{})
}

func (c *Checker) nonRichError1(t types.Type, seen map[*types.TypeParamSym]bool) bool {
	switch {
	case t.K == types.Invalid, t.IsUnion():
		return false
	case t.K == types.Class:
		return !isRichError(t.C)
	case t.K == types.TypeParam && !t.IsIntersection():
		p := t.Param()
		if seen[p] || c.unresolvedBounds[p] {
			return false // a cycle, which the bounds report
		}
		seen[p] = true
		for _, b := range p.Bounds {
			if b.IsUnion() {
				if prim, _ := types.UnionParts(b); prim.K == types.Nothing && !prim.N {
					return false
				}
				continue
			}
			if !c.nonRichError1(b, seen) {
				return false
			}
		}
		return true
	}
	return true
}

// isRichError reports whether cls is an error class or kotlin.RichError.
func isRichError(cls *types.ClassSym) bool {
	return cls.ErrorClass || cls.Name == "kotlin/RichError"
}

// multipleErrorParams reports whether more than one component of union
// type t is a type parameter that can be an error type, as kotlinc's
// FirResolvedUnionTypeRefChecker: an error component, or the primary
// type unless it is bounded by NonError?.
func (c *Checker) multipleErrorParams(t types.Type) bool {
	prim, errs := types.UnionParts(t)
	n := 0
	plain := func(t types.Type) bool {
		return t.K == types.TypeParam && !t.D && !t.IsIntersection() && !t.IsUnion() && !t.Param().Captured
	}
	for _, e := range errs {
		if plain(e) {
			n++
		}
	}
	if plain(prim) && !c.isNonError(prim.NonNull()) {
		n++
	}
	return n > 1
}

// unionKey identifies a union type by its components, the last of a long
// one standing for the union of the rest.
type unionKey struct {
	comps [4]types.Type
	n     int
}

// internUnion returns the one union type of primary type prim and error
// types errs, none of them a union.
func (c *Checker) internUnion(prim types.Type, errs []types.Type) types.Type {
	comps := append([]types.Type{prim}, errs...)
	k := unionKey{n: len(comps)}
	if len(comps) > 4 {
		copy(k.comps[:3], comps)
		k.comps[3] = c.internUnion(types.NothingType, comps[3:])
	} else {
		copy(k.comps[:], comps)
	}
	cache := c.u.cache(comps...)
	if v, ok := cache.inters.Load(k); ok {
		return v.(types.Type)
	}
	p := &types.TypeParamSym{Name: types.UnionString(prim, errs), Bounds: comps, Union: true}
	v, _ := cache.inters.LoadOrStore(k, types.ParamType(p))
	return v.(types.Type)
}

// unionSubtype reports whether t is a subtype of u, one of which is a
// union type, as kotlinc's AbstractTypeChecker: a union is a subtype of
// what each of its components is, and a supertype of what its primary
// type or one of its errors is a supertype of. Null fits a union of a
// nullable primary type, whatever its errors.
func (c *Checker) unionSubtype(t, u types.Type) bool {
	if t.IsUnion() {
		prim, errs := types.UnionParts(t)
		if !c.subtype(prim, u) {
			return false
		}
		for _, e := range errs {
			if !c.subtype(e, u) {
				return false
			}
		}
		return true
	}
	prim, errs := types.UnionParts(u)
	if c.subtype(t, prim) {
		return true
	}
	nn := t
	if types.MayBeNull(t) {
		if !types.AcceptsNull(prim) {
			return false
		}
		nn = nonNullOf(t)
	}
	for _, e := range errs {
		if c.subtype(nn, e) {
			return true
		}
	}
	return false
}

// nonNullOf returns t without null: T & Any of a type parameter T.
func nonNullOf(t types.Type) types.Type {
	t = t.Flex().NonNull()
	if t.IsParam() && !t.IsUnion() {
		t.D = true
	}
	return t
}

// nonErrorClass returns kotlin.NonError, the supertype of what can't be
// an error, an interface that only the RichErrors feature declares.
func (c *Checker) nonErrorClass() *types.ClassSym {
	c.u.nonErrorOnce.Do(func() {
		cls := &types.ClassSym{Name: "kotlin/NonError", KotlinName: "kotlin/NonError", Interface: true, Abstract: true,
			Methods: map[string][]*types.FunSym{}, Supers: []types.Type{}}
		cls.Super = c.u.ext.class("java/lang/Object")
		c.u.nonError = cls
	})
	return c.u.nonError
}

// isNonError reports whether t, a non-null type, is a subtype of
// kotlin.NonError: one of its supertypes is a class or interface other
// than Any, kotlin.RichError and the error classes, as kotlinc's
// subtyping of NonError has it.
func (c *Checker) isNonError(t types.Type) bool {
	return c.isNonError1(t, 0)
}

func (c *Checker) isNonError1(t types.Type, depth int) bool {
	if depth > 32 {
		return false
	}
	t = t.Flex()
	switch {
	case t.K == types.Invalid, t.K == types.Nothing:
		return true
	case t.IsUnion():
		prim, errs := types.UnionParts(t)
		if !c.isNonError1(prim, depth+1) {
			return false
		}
		for _, e := range errs {
			if !c.isNonError1(e, depth+1) {
				return false
			}
		}
		return true
	case t.IsParam():
		for _, b := range t.Param().Bounds {
			if c.isNonError1(b.NonNull(), depth+1) {
				return true
			}
		}
		return false
	case t.K == types.Any, t.K == types.Null:
		return false
	case t.K == types.Class:
		return !isRichError(t.C)
	}
	return true // the built-in types: String, Int
}

// richErrorClass returns kotlin.RichError, the superclass of error
// classes: the program's, as Kotlin 2.5's standard library has none, or
// the class path's.
func (c *Checker) richErrorClass() *types.ClassSym {
	if p := c.u.Pkgs["kotlin"]; p != nil {
		if cls := p.Classes["RichError"]; cls != nil {
			return cls
		}
	}
	return c.u.ext.class("kotlin/RichError")
}

// errorClassDecl checks an error class or object declaration cd, as
// kotlinc's FirErrorClassChecker: the feature must be on, it can't have
// type parameters, and an enum class's supertype is one it can't have.
func (c *Checker) errorClassDecl(cd *syntax.ClassDecl) {
	if !c.richErrors() && !cd.Interface && !cd.Annotation && !cd.Enum {
		for _, w := range cd.Modifiers.Written {
			if w.Name == "error" {
				c.richErrorsFeature(w.P)
			}
		}
	}
	if cd.Enum {
		c.errorf(cd.P, "ERROR_CLASS_HAS_SUPERTYPE", "Error class cannot have any explicit supertypes except 'RichError'.")
	}
	for _, tp := range cd.TypeParams {
		c.errorf(tp.P, "ERROR_CLASS_HAS_TYPE_PARAMETER", "Error class cannot have type parameters.")
	}
}

// richErrorSuper checks supertype st of class cd, of type t, as
// kotlinc's FirErrorClassChecker and FirRichErrorSuperTypeChecker: an
// error class extends only kotlin.RichError, which only error classes
// extend, and kotlin.NonError is no class's explicit supertype.
func (c *Checker) richErrorSuper(cd *syntax.ClassDecl, st *syntax.SuperType, t types.Type) {
	rich := t.K == types.Class && t.C.Name == "kotlin/RichError"
	switch {
	case cd.Error && !cd.Interface && !cd.Annotation && !rich && t.K != types.Invalid:
		c.errorf(st.Type.P, "ERROR_CLASS_HAS_SUPERTYPE", "Error class cannot have any explicit supertypes except 'RichError'.")
	case rich && !(cd.Error && !cd.Interface && !cd.Annotation && !cd.Enum):
		c.errorf(st.Type.P, "NON_ERROR_CLASS_EXTENDS_RICH_ERROR", "Non-error class cannot extend 'RichError'.")
	case t.K == types.Class && t.C == c.u.nonError:
		c.errorf(st.Type.P, "NON_ERROR_SUPERTYPE", "'NonError' cannot be used as explicit supertype.")
	}
}

// unionView returns the type that member access m sees its receiver as,
// of type t, if t is a union type: an error-safe call, x|.f(), sees the
// primary type, and any other access sees it nullable, so that it is
// reported as kotlinc reports a call on a union receiver, as an unsafe
// call on a nullable one. A safe call, x?.f(), on a union is such too.
// An error-safe call on what isn't a union is reported unnecessary.
func (c *Checker) unionView(m *syntax.Member, t types.Type) (types.Type, bool) {
	if m.ErrorSafe {
		c.richErrorsFeature(m.Dot)
	}
	if !t.IsUnion() {
		// A call's receiver comes here twice (callReceiver, member1),
		// the second time as the first left it.
		if _, seen := c.errorSafeErrs[m]; m.ErrorSafe && t.K != types.Invalid && !seen {
			c.warnf(m.Dot, "UNNECESSARY_SAFE_CALL", "unnecessary error-safe call on a receiver of non-union type %s", t)
		}
		if m.ErrorSafe {
			c.noteErrorSafe(m, nil)
		}
		return t, false
	}
	prim, errs := types.UnionParts(t)
	switch {
	case m.ErrorSafe:
		c.noteErrorSafe(m, errs)
		return prim, true
	case m.Safe:
		kind := "union type"
		if types.AcceptsNull(prim) {
			kind = "nullable union type"
		}
		c.errorf(m.Dot, "UNSAFE_CALL", "unsafe call on receiver of %s '%s'", kind, t)
	}
	return prim.Nullable(), true
}

// noteErrorSafe records the errors of the union receiver of error-safe
// call m, or nil for a receiver of another type.
func (c *Checker) noteErrorSafe(m *syntax.Member, errs []types.Type) {
	if c.errorSafeErrs == nil {
		c.errorSafeErrs = map[*syntax.Member][]types.Type{}
	}
	if _, ok := c.errorSafeErrs[m]; !ok || errs != nil {
		c.errorSafeErrs[m] = errs
	}
}

// errorSafeResult returns the type of error-safe call m, x|.f(), whose
// selector is of type t: the union of t and the receiver's errors.
func (c *Checker) errorSafeResult(m *syntax.Member, t types.Type) types.Type {
	errs := c.errorSafeErrs[m]
	if errs == nil || t.K == types.Invalid {
		return t
	}
	u, _ := c.unifyUnion(t, errs)
	return u
}

// unionSignatures reports the first function or property of the
// program whose signature mentions a union type. kotlinc 2.5.0's JVM
// back end fails on it ("Should not be here: ConeUnionType") when it
// writes the declaration's metadata, so kc rejects it rather than write
// class files no Kotlin compiler could read. Like the back end's errors,
// the error is dropped if there are others (dropBackendErrors).
func unionSignatures(checkers []*Checker) {
	if len(checkers) == 0 || !checkers[0].richErrors() {
		return
	}
	for _, c := range checkers {
		if c.unionSignature() {
			return
		}
	}
}

// unionSignature reports the first function or property of the file
// and its classes whose signature mentions a union type, if any.
func (c *Checker) unionSignature() bool {
	hasUnion := func(t types.Type) bool {
		return t.Has(func(t types.Type) bool { return t.IsUnion() })
	}
	report := func(p syntax.Pos, what string) bool {
		c.errorf(p, "", unionSignatureMsg+" in the signature of %s", what)
		return true
	}
	fun := func(d *syntax.FunDecl) bool {
		f := d.Sym
		if f == nil {
			return false
		}
		bad := hasUnion(f.Ret) || f.Ext && hasUnion(f.Recv)
		for _, p := range f.Params {
			bad = bad || hasUnion(p.Type)
		}
		return bad && report(d.P, "function '"+d.Name+"'")
	}
	prop := func(p syntax.Pos, v *types.VarSym) bool {
		if v == nil {
			return false
		}
		ensureVar(v)
		return hasUnion(v.Type) && report(p, "property '"+v.Name+"'")
	}
	decls := func(ds []syntax.Decl) bool {
		for _, d := range ds {
			switch d := d.(type) {
			case *syntax.FunDecl:
				if fun(d) {
					return true
				}
			case *syntax.PropDecl:
				if prop(d.P, d.Sym) {
					return true
				}
			}
		}
		return false
	}
	// kotlinc writes a file's classes before its facade.
	for _, d := range c.classes {
		for _, cp := range d.CtorParams {
			if prop(cp.P, cp.PropSym) {
				return true
			}
		}
		if decls(d.Members) {
			return true
		}
	}
	return decls(c.file.Decls)
}

// unionSignatureMsg starts the message of unionSignature's error, one of
// backendErrorPrefixes.
const unionSignatureMsg = "the JVM back end can't write a union type"
