package check

import (
	"fmt"
	"strings"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// The operator of of collection literals (CollectionLiterals): [a, b]
// where a C is expected calls C's operator fun of(a, b), a member of C's
// companion object or companion block (see collectionliteral.go).

// checkOperatorOf checks the declaration of operator fun of, owner's
// member or a companion block's (static), as kotlinc's
// OperatorFunctionChecks do: with collection literals off, the modifier
// is an unsupported feature.
func (c *Checker) checkOperatorOf(d *syntax.FunDecl, owner *types.ClassSym, static bool) {
	p := d.PosOf("operator", d.P)
	if !c.u.features.On(langfeat.CollectionLiterals) {
		c.experimentalFeature(p, "collection literals", "-Xcollection-literals")
		return
	}
	inapplicable := func(why string) {
		c.errorf(p, "INAPPLICABLE_OPERATOR_MODIFIER", "'operator' modifier is inapplicable on this function: %s", why)
	}
	if d.Recv != nil || d.CompanionRecv != nil {
		inapplicable("must not have an extension receiver")
	}
	if d.Contexts != nil {
		inapplicable("must not have context parameters")
	}
	for i, q := range d.Params {
		if q.Default != nil {
			inapplicable("must not have parameters with default values")
			break
		}
		if q.Vararg && i < len(d.Params)-1 {
			inapplicable("must not have vararg parameters other than the last one")
			break
		}
	}
	if ofOuter(d, owner, static) == nil {
		inapplicable("must be a member of companion")
		return
	}
	if d.Sym.Resolved {
		c.operatorOfReturn(d, owner, static)
	}
}

// ofOuter returns the class whose collection literals operator fun of d
// makes: the class of the companion object owner it is a member of, or
// of the companion block it is declared in.
func ofOuter(d *syntax.FunDecl, owner *types.ClassSym, static bool) *types.ClassSym {
	switch {
	case owner == nil || d.CompanionRecv != nil:
		return nil
	case static:
		return owner
	default:
		return owner.CompanionOf
	}
}

// operatorOfReturn checks the return type of operator fun of d, once it
// is known: it must be its outer class, not nullable.
func (c *Checker) operatorOfReturn(d *syntax.FunDecl, owner *types.ClassSym, static bool) {
	outer := ofOuter(d, owner, static)
	if outer == nil || !c.u.features.On(langfeat.CollectionLiterals) {
		return
	}
	p := d.NameP
	if d.Ret != nil {
		p = d.Ret.P
	}
	if p.Line == 0 {
		p = d.P
	}
	ret := d.Sym.Ret
	switch {
	case ret.K == types.Invalid:
	case ret.K != types.Class || ret.C != outer:
		c.errorf(p, "RETURN_TYPE_MISMATCH_OF_OPERATOR_OF", "return type of operator 'of' must be '%s'", outer.DisplayName())
	case ret.N && !ret.P:
		c.errorf(p, "NULLABLE_RETURN_TYPE_OF_OPERATOR_OF", "return type of operator 'of' must not be nullable")
	case ret.P:
		c.errorf(p, "POTENTIALLY_NULLABLE_RETURN_TYPE_OF_OPERATOR_OF", "return type of operator 'of' must not be potentially nullable")
	}
}

// ofOverload is an operator fun of of a class, and its vararg parameter,
// if it has one (the main overload's).
type ofOverload struct {
	f    *types.FunSym
	d    *syntax.FunDecl
	main *types.VarSym
}

// checkOfOverloads checks the operator of functions of class d, of its
// companion object and its companion blocks, together, as kotlinc's
// FirOperatorOfChecker does: exactly one takes a vararg, and the others
// take its element type and agree with it on type parameters, return
// type, visibility, suspend and where they are declared.
func (c *Checker) checkOfOverloads(d *syntax.ClassDecl) {
	if !c.u.features.On(langfeat.CollectionLiterals) || d.Sym == nil {
		return
	}
	var all []ofOverload
	add := func(fs []*types.FunSym) {
		for _, f := range fs {
			fd, ok := f.Decl.(*syntax.FunDecl)
			if !ok || !f.Operator || f.Hidden || f.Ext || fd.Contexts != nil {
				continue
			}
			o := ofOverload{f: f, d: fd}
			for _, q := range f.Params {
				if q.Vararg {
					o.main = q
					break
				}
			}
			all = append(all, o)
		}
	}
	if comp := d.Sym.Companion; comp != nil {
		add(comp.Methods["of"])
	}
	add(d.Sym.Statics["of"])
	if len(all) == 0 {
		return
	}
	var main *ofOverload
	n := 0
	for i := range all {
		if all[i].main != nil {
			main = &all[i]
			n++
		}
	}
	switch {
	case n == 0:
		for _, o := range all {
			c.errorf(ofPos(o.d), "NO_VARARG_OVERLOAD_OF_OPERATOR_OF", "operator 'of' overloads must include exactly one vararg overload")
		}
		return
	case n > 1:
		for _, o := range all {
			if o.main != nil {
				c.errorf(ofPos(o.d), "MULTIPLE_VARARG_OVERLOADS_OF_OPERATOR_OF", "operator 'of' overloads must include exactly one vararg overload")
			}
		}
		return
	}
	for _, o := range all {
		c.checkOfOverload(main, o)
	}
}

// ofPos is where kotlinc reports an operator of overload: its
// declaration, from its modifiers.
func ofPos(d *syntax.FunDecl) syntax.Pos { return d.Start(d.P) }

// checkOfOverload checks overload o of operator of against main, the
// vararg one, which may be o itself.
func (c *Checker) checkOfOverload(main *ofOverload, o ofOverload) {
	sub, ok := c.ofTypeParamSubst(main.f, o.f)
	if !ok {
		c.errorf(ofPos(o.d), "INCONSISTENT_TYPE_PARAMETERS_IN_OF_OVERLOADS", "type parameters of operator 'of' overloads must be consistent with those of '%s'", main.f.Name)
		return
	}
	elem := types.VarargElem(main.main.Type)
	for i, q := range o.f.Params {
		if q == main.main {
			continue
		}
		// As kotlinc, a type that doesn't resolve matches no type, not
		// even one written alike.
		differ := hasErrorType(elem) || hasErrorType(q.Type) || !c.sameType(sub.Apply(q.Type), elem)
		if differ {
			p := o.d.P
			if i < len(o.d.Params) {
				p = o.d.Params[i].P
			}
			c.errorf(p, "INCONSISTENT_PARAMETER_TYPES_IN_OF_OVERLOADS", "parameter types of operator 'of' overloads must be '%s'", elem)
		}
	}
	if o.f == main.f {
		return
	}
	mret, oret := ensuredRet(main.f), ensuredRet(o.f)
	differ := mret.K != types.Invalid && oret.K != types.Invalid && !c.sameType(sub.Apply(oret), mret)
	if hasErrorType(mret) || hasErrorType(oret) {
		// As kotlinc, a type that doesn't resolve is only the type
		// written alike: Unresolved isn't ErrorInMain, nor Unresolved2.
		differ = main.d.Ret == nil || o.d.Ret == nil || typeRefText(main.d.Ret) != typeRefText(o.d.Ret)
	}
	if differ {
		p := o.d.NameP
		if o.d.Ret != nil {
			p = o.d.Ret.P
		}
		if p.Line == 0 {
			p = o.d.P
		}
		c.errorf(p, "INCONSISTENT_RETURN_TYPES_IN_OF_OVERLOADS", "return types of operator 'of' overloads must be '%s'", mret)
	}
	if memberVisibility(main.f) != memberVisibility(o.f) {
		// An override's without a modifier is the overridden one's.
		// kotlinc reports the modifier, or the name without one.
		p := ofPos(o.d)
		if !o.d.Explicit && o.d.NameP.Line > 0 {
			p = o.d.NameP
		}
		c.errorf(p, "INCONSISTENT_VISIBILITY_IN_OF_OVERLOADS", "operator 'of' overloads must have the same visibility")
	}
	if main.f.Suspend != o.f.Suspend {
		c.errorf(ofPos(o.d), "INCONSISTENT_SUSPEND_IN_OF_OVERLOADS", "operator 'of' overloads must all be suspend or not")
	}
	if main.f.CompanionBlock != o.f.CompanionBlock {
		c.errorf(ofPos(o.d), "OF_OVERLOADS_IN_BLOCK_AND_OBJECT", "operator 'of' overloads must be all in the companion block or all in the companion object")
	}
}

// ofTypeParamSubst returns the substitution of g's type parameters by
// f's, which correspond by position, if they are as many, alike reified
// and alike bounded.
func (c *Checker) ofTypeParamSubst(f, g *types.FunSym) (types.Subst, bool) {
	if len(f.TypeParams) != len(g.TypeParams) {
		return nil, false
	}
	sub := types.Subst{}
	for i, q := range g.TypeParams {
		sub[q] = types.Arg{T: types.ParamType(f.TypeParams[i])}
	}
	for i, p := range f.TypeParams {
		q := g.TypeParams[i]
		if p.Reified != q.Reified {
			return nil, false
		}
		pb, qb := boundsOf(p), boundsOf(q)
		if len(pb) != len(qb) {
			return nil, false
		}
		for j := range pb {
			if !c.sameType(pb[j], sub.Apply(qb[j])) {
				return nil, false
			}
		}
	}
	return sub, true
}

// hasErrorType reports whether t, or a type in it, didn't resolve.
func hasErrorType(t types.Type) bool {
	return t.K == types.Invalid || t.Has(func(u types.Type) bool { return u.K == types.Invalid })
}

// typeRefText returns type r as written, without positions.
func typeRefText(r *syntax.TypeRef) string {
	if r == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(r.Name)
	if r.Ret != nil {
		b.WriteString("(")
		for _, p := range r.Params {
			b.WriteString(typeRefText(p) + ",")
		}
		b.WriteString(")->" + typeRefText(r.Ret))
	}
	if len(r.Args) > 0 {
		b.WriteString("<")
		for _, a := range r.Args {
			if a.Type == nil {
				b.WriteString("*,")
				continue
			}
			fmt.Fprintf(&b, "%d %s,", a.Variance, typeRefText(a.Type))
		}
		b.WriteString(">")
	}
	if r.Nullable {
		b.WriteString("?")
	}
	return b.String()
}
