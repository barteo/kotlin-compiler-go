package check

import (
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// strictJavaTypeArg returns t, parameter type raw substituted with sub,
// the call's explicit type arguments, but where raw is the use of a Java
// method's type parameter whose only bound is Object annotated nullable,
// <E extends @Nullable Object> bar(E e), with that type argument as it is
// written, not made flexible: K2 makes an explicit type argument
// flexible only for a parameter with a flexible bound, so bar<T>(null)
// for a T : Any is ARGUMENT_TYPE_MISMATCH, though bar<T?>(null) and
// bar(null) aren't.
func strictJavaTypeArg(raw, t types.Type, tparams []*types.TypeParamSym, sub types.Subst, explicit bool) types.Type {
	if !explicit || !strictJavaTypeParam(raw, tparams) {
		return t
	}
	p := raw.Param()
	a, ok := sub[p]
	if !ok || a.V != types.Inv || a.T.P || a.T.K == types.Invalid {
		return t
	}
	return a.T
}

// markedJavaTypeArg returns t, parameter type raw substituted with sub,
// the call's explicit type arguments, but non-null where raw is the use
// of one of tparams, a Java method's type parameter that jSpecify's
// null-marked code bounds non-null, <E> bar(E e) in a @NullMarked class,
// whose explicit type argument is nullable: K2 reports the bound
// violated (UPPER_BOUND_VIOLATED) and holds the argument to the bound,
// so null for bar<T?>(null) is NULL_FOR_NONNULL_TYPE (see
// markedBoundOnly).
func markedJavaTypeArg(raw, t types.Type, tparams []*types.TypeParamSym, sub types.Subst, explicit bool) types.Type {
	if !explicit || raw.K != types.TypeParam || raw.N || raw.P || !slices.Contains(tparams, raw.Param()) || !raw.Param().JavaMarked {
		return t
	}
	if a, ok := sub[raw.Param()]; !ok || a.V != types.Inv || !a.T.N || a.T.K == types.Invalid {
		return t
	}
	return t.NonNull()
}

// markedBoundOnly reports whether type argument t is out of bound b of
// p only by its nullability, where p is a Java method's type parameter
// that jSpecify's null-marked code bounds non-null: K2 still applies the
// candidate to the arguments then (see markedJavaTypeArg), where it
// doesn't for another bound.
func (c *Checker) markedBoundOnly(p *types.TypeParamSym, t, b types.Type) bool {
	return p.JavaMarked && t.N && c.subtype(t.NonNull(), b)
}

// strictJavaTypeParam reports whether raw is the platform use of one of
// tparams, a Java method's, whose only bound is Object annotated
// nullable: one strictJavaTypeArg keeps an explicit type argument for as
// it is written. K2 names null passed for it ARGUMENT_TYPE_MISMATCH, not
// NULL_FOR_NONNULL_TYPE.
func strictJavaTypeParam(raw types.Type, tparams []*types.TypeParamSym) bool {
	return raw.K == types.TypeParam && raw.P && raw.Param().JavaNullableBound && slices.Contains(tparams, raw.Param())
}

// flexSamTypeArgs returns param, the interface type that the SAM
// constructor of a Java interface cls takes, as its explicit type
// arguments give it, with those that K2 makes flexible platform types:
// an argument, nullable or not, of a parameter whose bound is a platform type, as
// a Java type parameter's Object is (see CreateFreshTypeVariable-
// SubstitutorStage). So Supplier<String> { nullableString() } converts
// the lambda to a () -> String!, which takes the String?, while the call
// is still a Supplier<String>. declared tells whether the lambda converted
// declares its parameters' types.
func flexSamTypeArgs(cls *types.ClassSym, param types.Type, declared bool) types.Type {
	if param.K != types.Class || param.C != cls || param.A == nil || param.A.Len() != len(cls.TypeParams) ||
		!(cls.External || cls.Source) || cls.KotlinName != "" || cls.Java != nil || cls.FromKotlin {
		return param
	}
	var args []types.Arg
	for i, p := range cls.TypeParams {
		a := param.A.Get(i)
		// J<String?>'s String!, as for J<String>, where the lambda declares
		// its parameters' types: K2 takes J<String?> { x: String -> x },
		// but types the x of J<String?> { x -> x } a String?. Not a type
		// parameter's.
		nullable := declared && a.T.N && a.T.K != types.Null && a.T.K != types.Nothing && a.T.K != types.TypeParam && a.T.K != types.TypeVar
		if p.JavaNotNull || p.JavaNullableBound || a.V != types.Inv || a.T.P || a.T.K == types.Invalid || types.MayBeNull(a.T) && !nullable {
			continue
		}
		if args == nil {
			args = slices.Clone(param.A.List)
		}
		args[i].T = a.T.NonNull().Platform()
	}
	if args == nil {
		return param
	}
	return types.GenericType(cls, args)
}
