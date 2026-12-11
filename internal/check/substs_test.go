package check

import (
	"maps"
	"reflect"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// TestClassSubstKept checks which substitutions a checker keeps while it
// checks bodies: those that are a type's arguments, not those that have
// a parameter's bound.
func TestClassSubstKept(t *testing.T) {
	k := &types.TypeParamSym{Name: "K"}
	v := &types.TypeParamSym{Name: "V", Var: types.Out}
	m := &types.ClassSym{Name: "M", TypeParams: []*types.TypeParamSym{k, v}}
	of := func(args ...types.Arg) types.Type {
		return types.Type{K: types.Class, C: m, A: types.MakeArgs(args)}
	}
	full := of(types.Arg{T: types.StringType}, types.Arg{T: types.IntType})
	star := of(types.Arg{T: types.StringType}, types.Arg{V: types.Star})
	raw := types.ClassType(m)

	c := &Checker{keepSubsts: true}
	s := c.classSubst(full)
	if !maps.Equal(s, classSubst(full)) {
		t.Errorf("kept %v, want %v", s, classSubst(full))
	}
	if again := c.classSubst(full); reflect.ValueOf(again).Pointer() != reflect.ValueOf(s).Pointer() {
		t.Error("the substitution of the same type was made again")
	}
	for _, u := range []types.Type{star, raw} {
		if got := c.classSubst(u); !maps.Equal(got, classSubst(u)) {
			t.Errorf("%v: %v, want %v", u, got, classSubst(u))
		}
	}
	if len(c.substs) != 1 {
		t.Errorf("%d substitutions kept, want the one without a bound", len(c.substs))
	}

	c = &Checker{}
	c.classSubst(full)
	if c.substs != nil {
		t.Error("a substitution kept outside the checking of bodies")
	}
}
