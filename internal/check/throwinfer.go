package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// inferThrowableBounds marks the variables of candidate cd, of a call x
// of a Java method or constructor, that are inferred to their declared
// bound, as K2 does with InferThrowableTypeParameterToUpperBound
// (KT-82961): a type parameter bounded by Throwable that the call isn't
// given, whose only use is in a fun interface that an argument is
// converted to, and that interface's method doesn't mention, as E of
// <T, E extends Throwable> T compute(ThrowableComputable<T, E> action)
// throws E, whose compute() returns T and only throws E. Kotlin doesn't
// see the throws clause, so nothing else would infer it.
func (c *Checker) inferThrowableBounds(cd *candidate, args []syntax.Expr) {
	if !c.u.features.On(langfeat.InferThrowableTypeParameterToUpperBound) || len(cd.sys.vars) == 0 {
		return
	}
	f := cd.f
	if f.Owner == nil || !isJavaClass(f.Owner) {
		return
	}
	thr := c.u.ext.class("java/lang/Throwable")
	if thr == nil {
		return
	}
	nullThr := types.ClassType(thr).Nullable()
	for _, p := range cd.tparams {
		v := cd.sub[p].T
		if v.K != types.TypeVar {
			continue // given
		}
		tv := cd.sys.byVar[v.Param()]
		if tv == nil || tv.fixed {
			continue
		}
		// The first declared bound that is a Throwable, proper.
		bound := types.InvalidType
		for _, b := range tv.v.Bounds {
			if b = cd.sys.apply(b); !b.HasVars() && c.subtype(b, nullThr) {
				bound = b
				break
			}
		}
		if bound.K == types.Invalid || !c.throwableHidden(cd, tv, args) {
			continue
		}
		tv.throwUp = true
		cd.sys.sub(v, bound)
	}
}

// throwableHidden reports whether variable tv of candidate cd is used,
// among the types of its call, only in a fun interface type that an
// argument is converted to, whose function type doesn't mention it, and
// in no other variable's constraints.
func (c *Checker) throwableHidden(cd *candidate, tv *tvar, args []syntax.Expr) bool {
	has := func(t types.Type) bool {
		return cd.sys.apply(t).Has(func(u types.Type) bool { return u.K == types.TypeVar && u.Param() == tv.v })
	}
	f := cd.f
	ret := f.Ret
	if f.Name == "<init>" {
		ret = f.Owner.This()
	}
	if has(cd.sub.Apply(ret)) {
		return false
	}
	if f.Ext && has(cd.sub.ApplyIn(f.Recv)) {
		return false
	}
	for _, q := range f.Contexts {
		if has(cd.sub.Apply(q.Type)) {
			return false
		}
	}
	hidden := false
	for i := range args {
		if i >= len(cd.params) {
			break
		}
		p := cd.params[i]
		if !has(p) {
			continue
		}
		_, lambda := args[i].(*syntax.Lambda)
		if !lambda && cd.sams[i] == nil || !samInterface(p.NonNull()) {
			return false
		}
		m, ft := c.samTarget(p)
		if m == nil || has(ft) {
			return false
		}
		hidden = true
	}
	if !hidden {
		return false
	}
	for _, o := range cd.sys.vars {
		if o == tv || o.fixed {
			continue
		}
		if slices.ContainsFunc(o.lower, has) || slices.ContainsFunc(o.upper, has) {
			return false
		}
	}
	return true
}
