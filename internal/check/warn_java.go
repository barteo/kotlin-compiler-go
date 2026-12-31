package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The warnings of the nullability that Java annotations kotlinc only
// warns by give platform types (types.WarnNull, see jsr305.go): where a
// value that is nullable by them is used as a receiver that can't be
// null (RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS), or
// passed or assigned where null can't go
// (TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS), as a Java parameter or
// field that is not null by them.
//
// As the other warnings, each is reported only where kc's types make it
// certain: a receiver of a member or of an extension on a type that
// isn't nullable, an argument of a parameter of such a type. A value of
// a type parameter, which may stand for a nullable type, is never judged,
// nor an implicit receiver but a lambda's that a call gives such a value
// (see warn_javaflow.go).

// warnOfExpr returns the nullability, for warnings, of the value of e:
// that of the Java method it calls, of the Java field it reads, or of the
// initializer of the val it reads, whose type kotlinc infers with it. A
// value whose type isn't a platform type, as a smart cast makes it, has
// none.
func (c *Checker) warnOfExpr(e syntax.Expr) types.WarnNull {
	if e == nil {
		return types.WarnNone
	}
	// The expression of a Checked, the receiver of an operator call, may
	// have no type of its own, which the Checked has as the operator sees
	// it, not null: J.staticN of the invoke() call J.staticN() makes. Its
	// symbol says it.
	_, checked := e.(*syntax.Checked)
	e = unchecked(e)
	if t := e.Type(); !t.P && !(checked && t.K == types.Invalid) {
		return types.WarnNone
	}
	switch e := e.(type) {
	case *syntax.Call:
		if e.Sym != nil && !e.Invoke && e.Value == nil {
			if w := e.Sym.WarnRet; w != types.WarnNone || e.Sym.Ret.K != types.TypeParam {
				return w
			}
			if w := c.warnOfArgRet(e); w != types.WarnNone {
				return w
			}
			return c.warnOfGenericRet(e)
		}
	case *syntax.Member:
		switch {
		case e.Safe:
		case e.Field != nil:
			return c.warnOfVar(e.Field)
		case e.Getter != nil:
			if w := e.Getter.WarnRet; w != types.WarnNone {
				return w
			}
			return c.warnOfMemberType(e)
		case e.Prop != nil:
			if w := c.warnOfVar(e.Prop); w != types.WarnNone {
				return w
			}
			return c.warnOfMemberType(e)
		}
	case *syntax.Ident:
		switch {
		case e.Member != nil:
			return c.warnOfExpr(e.Member)
		case e.Getter != nil:
			return e.Getter.WarnRet
		case e.Sym != nil:
			return c.warnOfVar(e.Sym)
		}
	case *syntax.This:
		if e.Recv != nil && e.Label == "" {
			return c.warnOfVar(e.Recv)
		}
	case *syntax.Index:
		// a[i] is a.get(i).
		if e.Call != nil {
			return c.warnOfExpr(e.Call)
		}
	}
	return types.WarnNone
}

// warnOfMemberType returns the nullability, for warnings, of read m of a
// generic class's property of its type parameter's type, by the type for
// warnings of its receiver (warnTypeOfMember): nullable for the value of
// a Map.Entry<String, String?>.
func (c *Checker) warnOfMemberType(m *syntax.Member) types.WarnNull {
	if !m.T.P {
		return types.WarnNone
	}
	if t := c.warnTypeOfMember(m); t != nil && t.N && !t.P {
		return types.WarnNullable
	}
	return types.WarnNone
}

// warnMutOfExpr returns the mutability, for warnings, of the value of e,
// a Java collection: that of the Java method it calls or of the Java
// field it reads (see types.WarnMut).
func (c *Checker) warnMutOfExpr(e syntax.Expr) types.WarnMut {
	e = unchecked(e)
	if e == nil {
		return types.WarnMutNone
	}
	if v := smartCastMutVar(e); v != nil {
		return v.WarnMut
	}
	switch e := e.(type) {
	case *syntax.NotNull:
		return c.warnMutOfExpr(e.X)
	case *syntax.If:
		if e.Else != nil {
			return c.warnMutOfBranches([]*syntax.Block{e.Then, e.Else})
		}
		return types.WarnMutNone
	case *syntax.When:
		var bs []*syntax.Block
		exhaustive := e.NoMatch != ""
		for _, b := range e.Branches {
			bs = append(bs, b.Body)
			exhaustive = exhaustive || b.Else
		}
		if exhaustive {
			return c.warnMutOfBranches(bs)
		}
		return types.WarnMutNone
	case *syntax.Try:
		bs := []*syntax.Block{e.Body}
		for _, k := range e.Catches {
			bs = append(bs, k.Body)
		}
		return c.warnMutOfBranches(bs)
	}
	if t := e.Type(); !javaCollection(t) || !t.P && !t.F {
		return types.WarnMutNone
	}
	switch e := e.(type) {
	case *syntax.Call:
		if e.Sym != nil && !e.Invoke && e.Value == nil {
			return e.Sym.WarnRetMut
		}
	case *syntax.Member:
		switch {
		case e.Field != nil:
			return e.Field.WarnMut
		case e.Getter != nil:
			if e.Getter.WarnRetMut == types.WarnMutNone && !e.Safe && e.X != nil {
				return c.warnMutOfStarRet(e.X, e.Getter)
			}
			return e.Getter.WarnRetMut
		case e.Prop != nil:
			return e.Prop.WarnMut
		}
	case *syntax.Ident:
		switch {
		case e.Member != nil:
			return c.warnMutOfExpr(e.Member)
		case e.Getter != nil:
			return e.Getter.WarnRetMut
		case e.Sym != nil:
			return e.Sym.WarnMut
		}
	case *syntax.This:
		// A lambda's receiver (noteLambdaWarns).
		if e.Recv != nil && e.Label == "" {
			return e.Recv.WarnMut
		}
	}
	return types.WarnMutNone
}

// noteSAMWarnMuts gives the parameters of the lambdas that call x
// converts to Java functional interfaces the mutability, for warnings,
// that the annotations on the type arguments of f's parameter give them
// (types.VarSym.WarnArgMuts): arg of J.foo { arg -> } for a
// foo(Consumer<@Unmodifiable List<String>>) is read-only.
func (c *Checker) noteSAMWarnMuts(x *syntax.Call, f *types.FunSym) {
	for k, a := range x.Args {
		l, ok := unchecked(a).(*syntax.Lambda)
		if !ok || l.SAM == nil || l.T.K != types.Class {
			continue
		}
		p := callParam(x, f, k)
		if p == nil || p.WarnArgMuts == nil {
			continue
		}
		for i, lp := range l.Params {
			if i >= len(l.SAM.Params) || lp.Sym == nil || lp.Type != nil {
				continue
			}
			st := l.SAM.Params[i].Type
			if st.K != types.TypeParam || st.Param().Owner != any(l.T.C) || st.Param().Index >= len(p.WarnArgMuts) {
				continue
			}
			if w := p.WarnArgMuts[st.Param().Index]; w != types.WarnMutNone && lp.Sym.Type.P {
				lp.Sym.WarnMut = w
			}
		}
	}
}

// warnMutOfStarRet returns the mutability, for warnings, of the result
// of Java method f, of its class's type parameter's type, called on recv,
// whose type's argument for it is *: that of the parameter's bound
// (types.TypeParamSym.WarnBoundMut).
func (c *Checker) warnMutOfStarRet(recv syntax.Expr, f *types.FunSym) types.WarnMut {
	if f.Ret.K != types.TypeParam {
		return types.WarnMutNone
	}
	tp := f.Ret.Param()
	cls, ok := tp.Owner.(*types.ClassSym)
	rt := unchecked(recv).Type()
	if !ok || tp.WarnBoundMut == types.WarnMutNone || rt.K != types.Class {
		return types.WarnMutNone
	}
	sup, found := c.asSuper(rt.NonNull(), cls)
	if !found || sup.A == nil || tp.Index >= sup.A.Len() || sup.A.List[tp.Index].V != types.Star {
		return types.WarnMutNone
	}
	return tp.WarnBoundMut
}

// readOnlyAs returns t, a Java collection type, as the read-only
// collection type, as kotlinc's enhanced type for warnings renders it.
func readOnlyAs(t types.Type) types.Type {
	t.C, t.F = t.C.ReadOnly, false
	return t
}

// kotlinMutable reports whether t is a Kotlin mutable collection type,
// MutableList<T>, which a read-only list isn't of: not a Java collection,
// which is both.
// warnMutOfBranches returns the mutability, for warnings, that the
// values of the branches bs of an if, a when or a try agree on, those
// that jump left out, as K2's common supertype keeps the attribute.
func (c *Checker) warnMutOfBranches(bs []*syntax.Block) types.WarnMut {
	w, any := types.WarnMutNone, false
	for _, b := range bs {
		x := lastExpr(b)
		if x == nil {
			return types.WarnMutNone
		}
		if x.Type().K == types.Nothing {
			continue
		}
		v := c.warnMutOfExpr(x)
		if any && v != w {
			return types.WarnMutNone
		}
		w, any = v, true
	}
	return w
}

// smartCastMutVar returns the local variable e reads, if its type is a
// Java collection that a mutability annotation kotlinc only warns by
// makes read-only or mutable, and a smart cast after an assignment, of a
// var = mutableListOf(), gives it a Kotlin collection type: kotlinc's
// type of the variable keeps the annotation's mutability there too.
func smartCastMutVar(e syntax.Expr) *types.VarSym {
	id, ok := e.(*syntax.Ident)
	if !ok || id.Member != nil || id.Getter != nil || id.Sym == nil || id.Sym.Kind != types.Local || id.Sym.WarnMut == types.WarnMutNone {
		return nil
	}
	if t := id.Type(); javaCollection(id.Sym.Type) && !t.P && !t.F && t.K == types.Class && t.C.ReadOnly != nil {
		return id.Sym
	}
	return nil
}

// warnMutType returns the type of x, a value whose mutability Java
// annotations give (warnMutOfExpr), as kotlinc renders it: of a variable
// smart cast to a Kotlin collection, its own type, not null.
func warnMutType(x syntax.Expr) types.Type {
	x = unchecked(x)
	if v := smartCastMutVar(x); v != nil {
		return v.Type.NonNull()
	}
	return x.Type()
}

func kotlinMutable(t types.Type) bool {
	return t.K == types.Class && t.C.ReadOnly != nil && !t.P && !t.F
}

// mutabilityMismatchWarning warns of value x, passed or assigned where
// Kotlin type t is expected, if a mutability annotation that kotlinc
// only warns by makes it read-only and t is a mutable collection type,
// as TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS, at the start of at. It
// reports whether it did.
func (c *Checker) mutabilityMismatchWarning(x syntax.Expr, t types.Type, at syntax.Expr) bool {
	if x == nil || !kotlinMutable(t) || c.warnMutOfExpr(x) != types.WarnReadOnly {
		return false
	}
	c.warnf(syntax.StartPos(unchecked(at)), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred type is '%s', but '%s' was expected.", readOnlyAs(warnMutType(x)), t)
	return true
}

// extRecvOf returns the receiver type of extension f of a collection
// type, MutableCollection<in T> of plusAssign, with its type parameters
// as receiver x's type gives them: MutableCollection<in String>, and
// MutableMap<String!, String!> of set.
func (c *Checker) extRecvOf(x syntax.Expr, f *types.FunSym) types.Type {
	r := f.Recv
	if r.K != types.Class || r.A == nil {
		return r
	}
	sup := c.memberSubst(unchecked(x).Type().Flex(), r.C)
	if sup == nil {
		return r
	}
	s := types.Subst{}
	for i, a := range r.A.List {
		if a.T.K == types.TypeParam && i < len(r.C.TypeParams) {
			if b, ok := sup[r.C.TypeParams[i]]; ok {
				if a.V != types.Inv {
					// T of MutableCollection<in T>, which the call
					// fixes to the element's Kotlin type: the
					// receiver's invariant K and V of MutableMap<K, V>
					// keep their platform types.
					b.T = b.T.Flex()
				}
				s[a.T.Param()] = b
			}
		}
	}
	return s.Apply(r)
}

// kotlinClassName returns the fully qualified name of class c as kotlinc
// renders its class ID: kotlin.collections.MutableList of a Java List
// that is the mutable collection.
func kotlinClassName(c *types.ClassSym) string {
	name := c.Name
	if c.KotlinName != "" {
		name = c.KotlinName
	}
	return strings.ReplaceAll(strings.ReplaceAll(name, "/", "."), "$", ".")
}

// readOnlyOverload reports whether extension f is a function of
// kotlin.collections that has an overload on a type x's read-only
// collection type is of, as asReversed of List for asReversed of
// MutableList.
func (c *Checker) readOnlyOverload(x syntax.Expr, f *types.FunSym) bool {
	pkg := f.Pkg
	if pkg == "" {
		if i := strings.LastIndexByte(f.Facade, '/'); i >= 0 {
			pkg = strings.ReplaceAll(f.Facade[:i], "/", ".")
		}
	}
	xt := unchecked(x).Type()
	if pkg != "kotlin.collections" || !javaCollection(xt) {
		return false
	}
	ro := xt.C.ReadOnly
	return slices.ContainsFunc(c.u.ext.pkgFuns(pkg, f.Name), func(g *types.FunSym) bool {
		return g.Ext && g.Recv.K == types.Class && ro.IsSubclassOf(g.Recv.C)
	})
}

// receiverMutabilityWarning warns of receiver x of a call of member f,
// at the start of at, a safe call's if safe, if a mutability annotation
// that kotlinc only warns by makes it read-only and f is a member of the mutable collection that
// the read-only one doesn't have, as add of a MutableList
// (RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS).
func (c *Checker) receiverMutabilityWarning(x syntax.Expr, f *types.FunSym, at syntax.Expr, safe bool) {
	if f.Ext || f.Static || f.Owner == nil || f.Owner.ReadOnly == nil {
		return
	}
	if c.warnMutOfExpr(x) != types.WarnReadOnly {
		return
	}
	xt := warnMutType(x)
	if safe {
		xt = xt.NonNull() // x?.add(v), on x not null
	}
	found := false
	xt.C.ReadOnly.Supertypes(func(s *types.ClassSym) bool {
		for _, g := range s.Methods[f.Name] {
			if !g.Static && len(g.Params) == len(f.Params) {
				found = true
			}
		}
		return !found
	})
	if found {
		return
	}
	c.warnf(syntax.StartPos(at), "RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred receiver type is '%s', but a member from '%s' is called on it.", readOnlyAs(xt),
		kotlinClassName(xt.C))
}

// warnOfArgRet returns the nullability, for warnings, of the result of
// call x of a Java method whose result type is its class's type
// parameter T, by the type argument for T of the call's explicit
// receiver's type, as Java annotations kotlinc only warns by make it
// (see receiverArg): nullable for Box<@Nullable String>, and for
// ? super String, a raw type and, in null-marked code, ? extends
// @Nullable Object, where T's bound is nullable for warnings
// (types.TypeParamSym.WarnBound). Not for *, which null-marked code
// bounds by its own default.
func (c *Checker) warnOfArgRet(x *syntax.Call) types.WarnNull {
	tp := x.Sym.Ret.Param()
	if _, ok := tp.Owner.(*types.ClassSym); !ok || x.Sym.Ret.N && !x.Sym.Ret.P {
		return types.WarnNone
	}
	arg, platform, ok := c.receiverArg(x, tp)
	if !ok {
		if m, isMember := x.Fun.(*syntax.Member); isMember && !m.Safe && m.X != nil && m.Static == nil && rawReceiver(unchecked(m.X).Type()) && tp.WarnBound == types.WarnNullable {
			return types.WarnNullable
		}
		return types.WarnNone
	}
	nullable := !platform && arg.T.N && !arg.T.P
	switch {
	case arg.V == types.Inv && nullable, arg.V == types.Out && nullable && x.Sym.WarnRetArg:
		return types.WarnNullable
	case arg.V == types.In && tp.WarnBound == types.WarnNullable:
		return types.WarnNullable
	case arg.V == types.Star && tp.WarnBound == types.WarnNotNull:
		// The captured star of ConcreteBuilder<*>, whose B's bound is
		// not null in null-marked code: b.name("x") is (KT-86319).
		return types.WarnNotNull
	}
	return types.WarnNone
}

// rawReceiver reports whether t, a receiver's type, is a raw type, or
// the substitution of one.
func rawReceiver(t types.Type) bool {
	return isRaw(t.NonNull()) || t.K == types.Class && t.A != nil && t.A.Len() > 0 && t.A.List[0].Raw
}

// warnOfVar returns the nullability, for warnings, of variable v: a Java
// field's, or that of the initializer of a val or a property of the
// file without a declared type (noteWarnVar).
func (c *Checker) warnOfVar(v *types.VarSym) types.WarnNull {
	if v.WarnNull != types.WarnNone {
		return v.WarnNull
	}
	return c.warnVars[v]
}

// noteWarnVar records the nullability, for warnings, of the value of
// init, which variable v is initialized with and has the type of, and
// its mutability. A local var's nullability isn't: kotlinc's smart casts
// after its assignments may give it another type.
func (c *Checker) noteWarnVar(v *types.VarSym, ref *syntax.TypeRef, init syntax.Expr) {
	if v == nil || ref != nil || init == nil {
		return
	}
	if v.WarnMut == types.WarnMutNone {
		// The mutability of its type, which a var keeps after its
		// assignments too, as kotlinc's declared type keeps it.
		v.WarnMut = c.warnMutOfExpr(init)
	}
	if v.Kind == types.Local && v.Mutable {
		return
	}
	if w := c.warnOfExpr(init); w != types.WarnNone {
		if c.warnVars == nil {
			c.warnVars = map[*types.VarSym]types.WarnNull{}
		}
		c.warnVars[v] = w
	}
	t := c.warnTypeOfExpr(init)
	if t == nil {
		t = c.lambdaWarnType(init)
	}
	if t != nil {
		if c.warnTypes == nil {
			c.warnTypes = map[*types.VarSym]types.Type{}
		}
		c.warnTypes[v] = *t
	}
}

// noteWarnProps records the nullability, for warnings, of the file's
// properties without declared types (noteWarnVar), and the mutability of
// the results of its functions whose expression bodies give their types,
// before the code that reads them is walked.
func (c *Checker) noteWarnProps(decls []syntax.Decl) {
	for _, d := range decls {
		switch d := d.(type) {
		case *syntax.PropDecl:
			if !d.Generated && d.Getter == nil && d.DelegateOf == nil {
				c.noteWarnVar(d.Sym, d.Type, d.Init)
			}
		case *syntax.FunDecl:
			if f := d.Sym; f != nil && d.Ret == nil && d.ExprBody != nil && f.WarnRetMut == types.WarnMutNone {
				f.WarnRetMut = c.warnMutOfExpr(d.ExprBody)
			}
		case *syntax.ClassDecl:
			c.noteWarnProps(d.Members)
		}
	}
}

// nullableForWarning reports whether the value of e is nullable by Java
// annotations kotlinc only warns by.
func (c *Checker) nullableForWarning(e syntax.Expr) bool {
	return c.warnOfExpr(e) == types.WarnNullable
}

// receiverWarning warns of receiver x of a call or a property read that
// can't take null, if it is nullable by Java annotations.
func (c *Checker) receiverWarning(x syntax.Expr) {
	if x != nil && c.nullableForWarning(x) {
		c.receiverWarningAt(x, syntax.StartPos(x))
	}
}

// receiverWarningAt reports RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
// of receiver x, nullable by Java annotations, at p.
func (c *Checker) receiverWarningAt(x syntax.Expr, p syntax.Pos) {
	c.warnf(p, "RECEIVER_NULLABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"unsafe call on receiver of nullable type '%s'. Consider using a safe call '?.' or non-null asserted call '!!.'.", x.Type().Nullable())
}

// typeMismatchWarning warns of value x, passed or assigned to a Java
// parameter or field of nullability w for warnings or to a declaration of
// Kotlin type t, if it can be null where the annotations or t say it
// can't.
func (c *Checker) typeMismatchWarning(x syntax.Expr, w types.WarnNull, t types.Type) {
	c.typeMismatchWarningIn(x, w, kotlinNonNull(t), t, x)
}

// typeMismatchWarningAt is typeMismatchWarning, reported at the start of
// at: the call an implicit context argument x is passed by.
func (c *Checker) typeMismatchWarningAt(x syntax.Expr, w types.WarnNull, t types.Type, at syntax.Expr) {
	c.typeMismatchWarningIn(x, w, kotlinNonNull(t), t, at)
}

// declMismatchWarning is typeMismatchWarning for value x of a declaration
// of type t, a variable's or a function's, whose type parameters are
// fixed there: a T, which may stand for a nullable type, still doesn't
// take a nullable value.
func (c *Checker) declMismatchWarning(x syntax.Expr, w types.WarnNull, t types.Type) {
	c.typeMismatchWarningIn(x, w, kotlinNonNull(t) || t.IsParam() && !t.N && !t.P, t, x)
}

// typeMismatchWarningIn is typeMismatchWarning, where nonNull says
// whether the Kotlin type t is one null isn't of, reported at the start
// of at.
func (c *Checker) typeMismatchWarningIn(x syntax.Expr, w types.WarnNull, nonNull bool, t types.Type, at syntax.Expr) {
	if l, ok := unchecked(x).(*syntax.Lambda); ok && l.KProp != nil && w == types.WarnNone && t.K == types.Class && kpropTypes[t.C.Name] {
		// A property reference keeps its own KPropertyN type, not the
		// one expected, which it is judged against here.
		c.refNullWarning(l, t, syntax.Pos{})
		return
	}
	if x == nil || c.hasErrorAt(syntax.StartPos(at), "") || c.mutabilityMismatchWarning(x, t, at) {
		// Not of a value already reported as a mismatch, as K2 reports
		// one diagnostic of an argument: a @ReadOnly @Nullable list
		// passed for a MutableList<String>, whose read-only type is
		// strict and whose nullability only warns.
		return
	}
	if w == types.WarnNone && c.typeArgsMismatchWarning(x, t, at) {
		return
	}
	bad := false
	switch {
	case w == types.WarnNotNull:
		xt := unchecked(x).Type()
		// A T? too, which null is of, unlike T & Any.
		bad = c.nullableForWarning(x) || !xt.P && xt.N && xt.K != types.Invalid
	case w == types.WarnNone && nonNull:
		bad = c.nullableForWarning(x)
	}
	if bad {
		// The types as the annotations make them: kotlinc's enhanced
		// types for warnings.
		actual := x.Type()
		if actual.P {
			actual = actual.Nullable()
		}
		c.warnf(syntax.StartPos(at), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
			"Java type mismatch: inferred type is '%s', but '%s' was expected.", actual, t.NonNull())
	}
}

// typeMismatchWarningText warns of x, passed where Java annotations
// kotlinc only warns by want a value that isn't null, if it may be null,
// as typeMismatchWarningIn does, where want names the type expected.
func (c *Checker) typeMismatchWarningText(x syntax.Expr, want string) {
	xt := unchecked(x).Type()
	if !c.nullableForWarning(x) && (xt.P || !xt.N || xt.K == types.Invalid) {
		return
	}
	actual := x.Type()
	if actual.P {
		actual = actual.Nullable()
	}
	c.warnf(syntax.StartPos(x), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred type is '%s', but '%s' was expected.", actual, want)
}

// kotlinNonNull reports whether t is a Kotlin type that null isn't of: not
// a platform type or one of a type parameter, which may stand for a
// nullable type.
func kotlinNonNull(t types.Type) bool {
	return t.K != types.Invalid && !t.IsParam() && definitelyNonNull(t)
}

// nonNullBuiltins are the builtin functions and properties, which calls
// may have no FunSym of, that are members of their receivers' classes, or
// extensions of types that aren't nullable.
var nonNullBuiltins = map[types.Builtin]bool{
	types.StrLength: true, types.StrIsEmpty: true, types.StrUppercase: true, types.StrLowercase: true,
	types.StrSubstring: true, types.ToInt: true, types.ToLong: true, types.ToDouble: true, types.ToChar: true,
	types.ToFloat: true, types.ToByte: true, types.ToShort: true, types.StrGet: true, types.StrToCharArray: true,
	types.CharCode: true, types.CharMethod: true, types.EntryKey: true, types.EntryValue: true, types.Bitwise: true,
	types.OperatorFun: true, types.StrPlus: true, types.ArrayGet: true, types.ArraySet: true, types.ArraySize: true, types.ArrayClone: true,
	types.MapSet: true,
}

// takesNonNullReceiver reports whether f, called on an explicit
// receiver, needs one that isn't null: a member, Any's too, which a
// platform type's value calls, as K2 does, or an extension on a type
// that isn't nullable.
func takesNonNullReceiver(f *types.FunSym) bool {
	if f == nil {
		return false
	}
	if f.Ext {
		return kotlinNonNull(f.Recv)
	}
	return !f.Static
}

// callTakesNonNull reports whether call x, of an operator, needs a
// receiver that isn't null: see takesNonNullReceiver.
func callTakesNonNull(x *syntax.Call) bool {
	if x.Sym == nil {
		return nonNullBuiltins[x.Builtin]
	}
	return takesNonNullReceiver(x.Sym)
}

// javaNullWarnings warns of node n of the walk by Java annotations that
// kotlinc only warns by.
func (c *Checker) javaNullWarnings(n any, callees map[*syntax.Member]bool) {
	switch n := n.(type) {
	case *syntax.LocalFun:
		c.javaNullFunWarnings(n.Decl)
	case *syntax.VarStmt:
		c.noteWarnVar(n.Sym, n.Type, n.Init)
		if n.Delegate != nil {
			c.delegateWarnType(n)
		}
		if n.Type != nil && n.Sym != nil && n.Delegate == nil {
			c.declMismatchWarning(n.Init, types.WarnNone, n.Sym.Type)
		}
	case *syntax.When:
		// when (val x: J = e): a declaration of type J, as a val's.
		if n.SubjType != nil && n.SubjSym != nil && n.Subject != nil {
			c.noteWarnVar(n.SubjSym, n.SubjType, n.Subject)
			c.declMismatchWarning(n.Subject, types.WarnNone, n.SubjSym.Type)
		}
	case *syntax.Call:
		c.callNullWarnings(n)
	case *syntax.Member:
		if !callees[n] && n.X != nil {
			c.memberNullWarning(n, syntax.StartPos(n.X))
		}
	case *syntax.Ident:
		// A property read through an implicit receiver, length in
		// with(j) { length }, which kotlinc reports at the name.
		if m := n.Member; m != nil && n.Call == nil {
			if this, ok := m.X.(*syntax.This); ok && this.Implicit {
				c.memberNullWarning(m, syntax.StartPos(n))
			}
		}
	case *syntax.Destructure:
		c.destructureNullWarnings(n)
	case *syntax.Lambda:
		if n.Ref != nil {
			c.refNullWarning(n, n.Type(), syntax.Pos{})
		}
		c.lambdaResultWarning(n)
	case *syntax.Index:
		if n.Call == nil || callTakesNonNull(n.Call) {
			c.receiverWarning(n.X)
		}
		if n.Call != nil && n.Call.Sym != nil && n.Call.Value == nil {
			// a[i] and a[i] = v, whose call the walk doesn't meet.
			c.mutReceiverWarning(n.X, n.Call.Sym, n.X)
			c.argNullWarnings(n.Call, n.Call.Sym)
		}
	case *syntax.Unary:
		switch n.Op {
		case syntax.MINUS, syntax.PLUS, syntax.NOT, syntax.INC, syntax.DEC:
			if n.Call == nil && n.X.Type().NonNull().IsPrimitive() || n.Call != nil && callTakesNonNull(n.Call) {
				c.receiverWarning(n.X)
			}
		}
	case *syntax.Binary:
		c.binaryNullWarnings(n)
	case *syntax.Assign:
		c.assignNullWarnings(n)
	case *syntax.If:
		c.typeMismatchWarning(n.Cond, types.WarnNone, types.BoolType)
	case *syntax.While:
		c.typeMismatchWarning(n.Cond, types.WarnNone, types.BoolType)
	case *syntax.Jump:
		switch {
		case n.Kind == syntax.THROW:
			c.typeMismatchWarning(n.X, types.WarnNone, n.X.Type().NonNull())
		case n.Kind == syntax.RETURN && n.X != nil:
			c.returnNullWarning(n)
		}
	case *syntax.For:
		if n.Iter == nil || takesNonNullReceiver(n.Iter) {
			c.receiverWarning(n.Range)
		}
		c.noteLoopWarnType(n)
	}
}

// memberNullWarning warns of the receiver of m, a read of a property
// that can't take null, if it is nullable by Java annotations, at p.
func (c *Checker) memberNullWarning(m *syntax.Member, p syntax.Pos) {
	if m.Safe || m.X == nil || m.Static != nil {
		return
	}
	switch {
	case m.Builtin != types.NotBuiltin:
		// A builtin property of a String, a Char or an array.
		if !nonNullBuiltins[m.Builtin] {
			return
		}
	case m.Getter != nil:
		if !takesNonNullReceiver(m.Getter) {
			return
		}
	case m.Prop != nil && m.Prop.Kind == types.Prop && m.Prop.Owner != nil:
		if d, ok := m.Prop.Decl.(*syntax.PropDecl); ok && d.Recv != nil {
			return
		}
	default:
		return
	}
	if c.nullableForWarning(m.X) {
		c.receiverWarningAt(m.X, p)
	}
}

// returnNullWarning warns of the value of return x, if it may be null by
// Java annotations where the function or the lambda it leaves returns a
// type null isn't of. Only the value itself is judged, as kotlinc's
// enhanced type for warnings doesn't reach past an if or a when.
func (c *Checker) returnNullWarning(x *syntax.Jump) {
	switch {
	case x.Lambda != nil:
		c.lambdaValueWarning(x.Lambda, x.X)
	case x.Target != nil && x.Target.Sym != nil:
		c.declMismatchWarning(x.X, types.WarnNone, x.Target.Sym.Ret)
	}
}

// lambdaResultWarning warns of the value lambda l ends with, as of a
// return from it: that of an anonymous function with an expression body,
// or a lambda's last expression.
func (c *Checker) lambdaResultWarning(l *syntax.Lambda) {
	if l.Ref != nil || l.Anon && !l.AnonExpr {
		return
	}
	if x := lastExpr(l.Body); x != nil {
		if j, ok := unchecked(x).(*syntax.Jump); !ok || j.Kind != syntax.RETURN {
			c.lambdaValueWarning(l, x)
		}
	}
}

// refNullWarning warns of callable reference l to a Java method or field
// whose nullability Java annotations only warn by, where the function
// type ft it is checked against returns a type null isn't of and the
// annotations say the result may be null, or takes null for a parameter
// they say can't be: kotlinc reports the reference's own kotlin.reflect
// type, KFunction0<String?>, at its start. A reference whose types
// mention type parameters isn't judged, nor one that adapts the
// function's call, as a Unit-coerced one. It is reported at at, if set.
func (c *Checker) refNullWarning(l *syntax.Lambda, ft types.Type, at syntax.Pos) {
	// A function type, or the KFunctionN or KPropertyN that is one.
	if ft.K != types.Class || ft.A == nil || ft.A.Len() == 0 || ft.HasParams() ||
		!ft.IsFunc() && !kpropTypes[ft.C.Name] && !(ft.C.KFunctionN() && strings.HasPrefix(ft.C.KotlinName, "kotlin/reflect/KFunction")) {
		return
	}
	// A reference adapted only to a suspend function type keeps the call.
	suspend := l.KFunAdapted && l.KFunFlags == 4
	if l.Body == nil || len(l.Body.Stmts) != 1 || l.KFunAdapted && !suspend {
		return
	}
	es, ok := l.Body.Stmts[0].(*syntax.ExprStmt)
	if !ok {
		return
	}
	body := unchecked(es.X)
	want := make([]types.Type, ft.A.Len())
	for i, a := range ft.A.List {
		want[i] = a.T
	}
	r := want[len(want)-1]
	bad := r.K != types.Unit && r.K != types.Nothing && kotlinNonNull(r) && c.warnOfExpr(body) == types.WarnNullable
	var args []string
	var name string
	switch b := body.(type) {
	case *syntax.Call:
		f := b.Sym
		if f == nil || b.Invoke || b.Value != nil || len(b.Args) != len(f.Params) || len(f.Params) >= len(want) {
			return
		}
		off := len(want) - 1 - len(f.Params) // the receiver of an unbound reference
		for i, p := range f.Params {
			if p.Vararg || p.Type.HasParams() {
				return
			}
			if at := want[off+i]; p.WarnNull == types.WarnNotNull && at.N && !at.P {
				bad = true
			}
			args = append(args, warnEnhanced(p.Type, p.WarnNull))
		}
		ret := f.Ret
		if ret.HasParams() {
			// A generic method's result, T of <T> T gen(), as the call
			// infers it.
			ret = b.Type()
		}
		args = append(args, warnEnhanced(ret, f.WarnRet))
		switch {
		case off == 1 && !f.Static && f.Owner != nil && l.Ref.BoundExpr == nil && !suspend:
			args = append([]string{l.Ref.Recv.String()}, args...)
		case off != 0:
			return
		}
		name = fmt.Sprintf("KFunction%d", len(args)-1)
	case *syntax.Member:
		v := b.Field
		if v == nil || b.Safe || v.Type.HasParams() || suspend {
			return
		}
		args = []string{warnEnhanced(v.Type, c.warnOfVar(v))}
		if len(want) == 2 && v.Kind != types.Static && l.Ref.BoundExpr == nil {
			args = append([]string{l.Ref.Recv.String()}, args...)
		} else if len(want) != 1 {
			return
		}
		name = "KProperty"
		if v.Mutable {
			name = "KMutableProperty"
		}
		name = fmt.Sprintf("%s%d", name, len(args)-1)
	default:
		return
	}
	if !bad || slices.ContainsFunc(args, func(a string) bool { return a == "" }) {
		return
	}
	if at == (syntax.Pos{}) {
		at = l.P
		if l.Ref.X != nil {
			at = syntax.StartPos(l.Ref.X)
		}
	}
	if c.hasErrorAt(at, "") {
		return
	}
	actual := name + "<" + strings.Join(args, ", ") + ">"
	if suspend {
		// The function type it is adapted to, as kotlinc's.
		n := len(args) - 1
		actual = "suspend (" + strings.Join(args[:n], ", ") + ") -> " + args[n]
	}
	c.warnf(at, "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred type is '%s', but '%s' was expected.", actual, ft)
}

// warnEnhanced renders t, a Java declaration's type, as its nullability
// w for warnings makes it, as kotlinc renders its enhanced type for
// warnings: a Java collection stays both the mutable collection and the
// read-only one, (Mutable)List<String!>?. It is "" for an invalid type.
func warnEnhanced(t types.Type, w types.WarnNull) string {
	if t.K == types.Invalid {
		return ""
	}
	if !t.P {
		return t.String()
	}
	var e types.Type
	switch w {
	case types.WarnNullable:
		e = t.Nullable()
	case types.WarnNotNull:
		e = t.NonNull()
	default:
		return t.String()
	}
	s := e.String()
	if javaCollection(t) && strings.HasPrefix(s, "Mutable") {
		s = "(Mutable)" + strings.TrimPrefix(s, "Mutable")
	}
	return s
}

// lambdaValueWarning warns of x, a value lambda l returns, if it may be
// null by Java annotations where l's function type returns a type null
// isn't of: not Unit, which its value is coerced to.
func (c *Checker) lambdaValueWarning(l *syntax.Lambda, x syntax.Expr) {
	if r := l.Ret; r.K != types.Unit && r.K != types.Nothing {
		c.typeMismatchWarning(x, types.WarnNone, r)
	}
}

// destructureNullWarnings warns of the value d destructures, if it is
// nullable by Java annotations, at each entry whose componentN() can't
// take null, as kotlinc reports the calls there. The calls themselves,
// whose receiver is d's temporary, aren't judged again
// (callNullWarnings).
func (c *Checker) destructureNullWarnings(d *syntax.Destructure) {
	if d.Form.NameBased() || len(d.Stmts) == 0 || !c.nullableForWarning(d.Init) {
		return
	}
	stmts, skipped := d.Stmts[1:], d.Skipped
	for i := range d.Names {
		var vs *syntax.VarStmt
		if d.Form.Unnamed(d.Names, i) {
			if len(skipped) == 0 {
				continue
			}
			vs, skipped = skipped[0], skipped[1:]
		} else {
			if len(stmts) == 0 {
				return
			}
			vs, stmts = stmts[0], stmts[1:]
		}
		call, ok := vs.Init.(*syntax.Call)
		if ok && takesNonNullReceiver(call.Sym) && i < len(d.NamesP) {
			c.receiverWarningAt(d.Init, d.NamesP[i])
		}
	}
}

// callNullWarnings warns of call x's receiver and arguments.
func (c *Checker) callNullWarnings(x *syntax.Call) {
	f := x.Sym
	if x.Value != nil || x.FromRef {
		return
	}
	if f == nil {
		if m, ok := x.Fun.(*syntax.Member); ok && !m.Safe && m.X != nil && (nonNullBuiltins[x.Builtin] || x.Builtin == types.ToString && len(x.Args) == 0) {
			// x.toString() of a platform type, which K2 resolves to Any's
			// member, not to the extension of Any?.
			c.receiverWarning(m.X)
			if x.Builtin == types.OperatorFun && len(x.Args) == 1 && x.Args[0].Type().NonNull().IsPrimitive() {
				// 1.plus(x), which takes a number.
				c.typeMismatchWarning(x.Args[0], types.WarnNone, x.Args[0].Type().NonNull())
			}
		}
		return
	}
	if x.Invoke {
		// The value of a function type that is called.
		if !x.Recv {
			c.receiverWarning(x.Fun)
		}
		return
	}
	c.noteArgCalls(x)
	c.noteLambdaWarns(x, f)
	c.noteLambdaWarnTypes(x, f)
	c.noteSAMWarnMuts(x, f)
	c.contextWarnings(x, f)
	c.concurrentMapWarnings(x, f)
	if len(x.TypeArgs) == 0 && x.Ctor == nil {
		c.inferredBoundWarnings(x, f)
	}
	if m, ok := x.Fun.(*syntax.Member); ok && !m.Safe && m.X != nil && m.Static == nil && takesNonNullReceiver(f) {
		if c.componentCalls[x] {
			// destructureNullWarnings'.
		} else if this, ok := m.X.(*syntax.This); ok && this.Implicit {
			// An implicit receiver, which kotlinc reports the call of.
			if c.nullableForWarning(this) {
				c.receiverWarningAt(this, syntax.StartPos(x))
			}
		} else {
			c.receiverWarning(m.X)
		}
	}
	if m, ok := x.Fun.(*syntax.Member); ok && m.X != nil && m.Static == nil {
		c.mutReceiverWarning(m.X, f, x)
	}
	c.argNullWarnings(x, f)
}

// mutReceiverWarning warns of receiver x of call of f, if a mutability
// annotation kotlinc only warns by makes it read-only where f needs the
// mutable collection: at x, or at the call where x is implicit.
func (c *Checker) mutReceiverWarning(x syntax.Expr, f *types.FunSym, call syntax.Expr) {
	at := x
	if this, ok := x.(*syntax.This); ok && this.Implicit {
		at = call
	}
	if f.Ext {
		// An extension of a mutable collection, as plusAssign, but
		// for one of kotlin.collections that an overload of the
		// read-only collection has, as asReversed: as kotlinc's
		// shouldSuppressWarningForExtensionReceiver.
		if !c.readOnlyOverload(x, f) {
			c.mutabilityMismatchWarning(x, c.extRecvOf(x, f), at)
		}
	} else {
		safe := false
		if x, ok := call.(*syntax.Call); ok {
			m, ok := x.Fun.(*syntax.Member)
			safe = ok && m.Safe
		}
		c.receiverMutabilityWarning(x, f, at, safe)
	}
}

// readOnlyArgWarning warns of argument a of a Java parameter p that a
// mutability annotation kotlinc only warns by makes the mutable
// collection, @Mutable List<String>, if a is a Kotlin read-only
// collection, as TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS. It reports
// whether it did.
func (c *Checker) readOnlyArgWarning(a syntax.Expr, p *types.VarSym) bool {
	if p.WarnMut != types.WarnMutable {
		return false
	}
	at := unchecked(a).Type()
	if at.K != types.Class || at.C.Mutable == nil || at.P || at.F || c.hasErrorAt(syntax.StartPos(a), "") {
		return false
	}
	c.warnf(syntax.StartPos(a), "TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS",
		"Java type mismatch: inferred type is '%s', but '%s' was expected.", at, p.Type)
	return true
}

// argNullWarnings warns of the arguments of call x of f.
func (c *Checker) argNullWarnings(x *syntax.Call, f *types.FunSym) {
	for k, a := range x.Args {
		i := k
		if x.ArgMap != nil {
			if k >= len(x.ArgMap) {
				break
			}
			i = x.ArgMap[k]
		}
		if i < 0 || i >= len(f.Params) || f.Params[i].Vararg {
			continue
		}
		p := f.Params[i]
		if p.WarnArg && p.Type.Param().WarnBound == types.WarnNotNull && !c.warnNullableSuperArg(x, p) {
			// T & Any: no nullable argument, whatever T stands for.
			c.nonNullParamWarning(x, f, p, a)
			continue
		}
		if p.WarnArg || classParamOf(f, p) && c.nullableForWarning(a) {
			// T of l.add(x) for an l of type MutableList<String>.
			c.warnArgWarning(x, p, a)
			continue
		}
		if p.WarnElems != nil {
			c.elemsWarning(a, p)
		}
		if c.readOnlyArgWarning(a, p) {
			continue
		}
		c.typeMismatchWarning(a, p.WarnNull, c.explicitArgType(x, f, p.Type))
	}
	if len(x.TypeArgs) == 0 {
		c.inferredArgWarnings(x, f)
	}
}

// binaryNullWarnings warns of the operands of x: those of an operator
// call, of arithmetic and comparisons of primitives, and of && and ||.
func (c *Checker) binaryNullWarnings(x *syntax.Binary) {
	switch x.Op {
	case syntax.AND, syntax.OR:
		c.typeMismatchWarning(x.X, types.WarnNone, types.BoolType)
		c.typeMismatchWarning(x.Y, types.WarnNone, types.BoolType)
		return
	}
	if x.Call != nil {
		if x.Call.Sym == nil {
			if callTakesNonNull(x.Call) {
				c.receiverWarning(x.X)
			}
			return
		}
		// The receiver is x.X, but of in and !in, x.Y.
		recv, arg := x.X, x.Y
		if x.Op == syntax.IN || x.Op == syntax.NOT_IN {
			recv, arg = x.Y, x.X
		}
		if takesNonNullReceiver(x.Call.Sym) {
			c.receiverWarning(recv)
		}
		if f := x.Call.Sym; len(f.Params) == 1 && !f.Params[0].Vararg {
			c.typeMismatchWarning(arg, f.Params[0].WarnNull, f.Params[0].Type)
		}
		return
	}
	if x.Op == syntax.PLUS && x.X.Type().K == types.String {
		// String's plus, s + v.
		c.receiverWarning(x.X)
		return
	}
	switch x.Op {
	case syntax.PLUS, syntax.MINUS, syntax.STAR, syntax.SLASH, syntax.PERCENT, syntax.LT, syntax.GT, syntax.LE, syntax.GE:
		if x.OpType.IsPrimitive() && x.X.Type().NonNull().IsPrimitive() && x.Y.Type().NonNull().IsPrimitive() {
			c.receiverWarning(x.X)
			c.typeMismatchWarning(x.Y, types.WarnNone, x.Y.Type().NonNull())
		}
	}
}

// assignNullWarnings warns of assignment x's value, assigned to a Java
// field or a Kotlin variable, or of its target, the receiver of a
// compound assignment's operator.
func (c *Checker) assignNullWarnings(x *syntax.Assign) {
	if x.Op != syntax.ASSIGN {
		if x.OpType.IsPrimitive() && x.Target.Type().NonNull().IsPrimitive() {
			c.receiverWarning(x.Target)
			c.typeMismatchWarning(x.Value, types.WarnNone, x.Value.Type().NonNull())
		}
		return
	}
	switch t := unchecked(x.Target).(type) {
	case *syntax.Member:
		switch {
		case t.Safe:
		case t.Field != nil:
			c.typeMismatchWarning(x.Value, t.Field.WarnNull, t.Field.Type)
		case t.Setter != nil:
			if len(t.Setter.Params) == 1 {
				c.typeMismatchWarning(x.Value, t.Setter.Params[0].WarnNull, t.Setter.Params[0].Type)
			}
		case t.Prop != nil && t.Call == nil:
			c.typeMismatchWarning(x.Value, t.Prop.WarnNull, c.memberPropType(t))
		}
	case *syntax.Ident:
		if t.Sym != nil && t.Member == nil && t.Call == nil {
			c.declMismatchWarning(x.Value, t.Sym.WarnNull, t.Sym.Type)
		}
	case *syntax.Index:
		if t.Call == nil || callTakesNonNull(t.Call) {
			c.receiverWarning(t.X)
		}
	}
}

// javaNullDeclWarnings warns of the declarations' values, the
// initializers of properties, the default values of parameters and the
// bodies of functions, of declared types that null isn't of.
func (c *Checker) javaNullDeclWarnings(decls []syntax.Decl) {
	for _, d := range decls {
		switch d := d.(type) {
		case *syntax.PropDecl:
			if !d.Generated && d.Type != nil && d.Sym != nil && d.DelegateOf == nil {
				c.declMismatchWarning(d.Init, types.WarnNone, d.Sym.Type)
			}
			if !d.Generated {
				c.delegateWarnings(d)
			}
			c.javaNullFunWarnings(d.Getter)
			if g := d.Getter; g != nil && !g.Generated && g.ExprBody != nil && g.Ret == nil && d.Type != nil && d.Sym != nil {
				// get() = e of a property of a declared type.
				c.declMismatchWarning(g.ExprBody, types.WarnNone, d.Sym.Type)
			}
		case *syntax.FunDecl:
			c.javaNullFunWarnings(d)
		case *syntax.ClassDecl:
			c.javaNullDeclWarnings(d.Members)
		}
	}
}

// javaNullFunWarnings warns of function d's parameters' default values
// and expression body.
func (c *Checker) javaNullFunWarnings(d *syntax.FunDecl) {
	if d == nil || d.Generated || d.Sym == nil {
		return
	}
	for i, p := range d.Params {
		if p.Default != nil && i < len(d.Sym.Params) {
			c.declMismatchWarning(p.Default, types.WarnNone, d.Sym.Params[i].Type)
		}
	}
	if d.ExprBody != nil && d.Ret != nil {
		c.declMismatchWarning(d.ExprBody, types.WarnNone, d.Sym.Ret)
	}
}
