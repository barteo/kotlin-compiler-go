package check

import (
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// K2's readiness of a variable for fixation
// (VariableReadinessCalculator.TypeVariableFixationReadinessQuality):
// qualities in priority order, each a bit, earlier ones higher.
const (
	rdProper      = 1 << (12 - iota) // a proper constraint (not only declared bounds)
	rdNoDeps                         // no constraint with another variable in a type argument
	rdNonTrivial                     // a proper constraint other than >: Nothing
	rdNotDeclared                    // one not incorporated from a declared bound
	rdReified                        // a reified type parameter's
	rdFlexLower                      // a proper flexible lower constraint
	rdNonLit                         // a proper constraint other than an integer literal's
	rdNoNothing                      // no explicit lower Nothing
	rdEquality                       // a proper equality: the same type above and below
	rdLower                          // a proper lower constraint other than Nothing
)

// readiness returns tv's readiness for fixation as K2 orders it: a
// variable with a greater one is fixed first, and of equal ones the
// first in the call.
func (s *system) readiness(tv *tvar) int {
	sum := s.boundSum(tv, s.freshMemos(tv, tv.lower, true), s.freshMemos(tv, tv.upper, false))
	return s.readinessOf(tv, &sum, tv.starArg && s.isUpperOf(tv))
}

// readinessOf is tv's readiness from what its bounds count (see
// boundSum); upperOf is whether it is an upper bound of another unfixed
// variable (see isUpperOf), which only a captured star asks.
func (s *system) readinessOf(tv *tvar, sum *boundSum, upperOf bool) int {
	r := 0
	// A proper constraint; one other than >: Nothing; one not
	// incorporated from a declared bound. A declared bound itself doesn't
	// count, nor does an upper bound Any? as a nontrivial one.
	proper := sum[shProperLow] > 0 || sum[shCountedUp] > 0
	nonLit := proper
	nonTrivial := sum[shNontrivLow] > 0 || sum[shNontrivUp] > 0
	notDecl := sum[shNontrivLow] > 0 || sum[shNotDeclUp] > 0
	lower := sum[shNontrivLow] > 0
	if sum[shFlexAppLow] > 0 {
		r |= rdFlexLower
	}
	if len(tv.lits) > 0 {
		proper, nonTrivial, notDecl, lower = true, true, true, true
	}
	if tv.starArg && (len(tv.lower) > 0 || len(tv.upper) > 0 || upperOf) {
		// A captured star of an argument's type: K2's equality with the
		// captured type, a proper one. Not one only in another's bound,
		// ER of ED : EventData<ER>, which that one's fixing gives.
		proper, nonTrivial, notDecl, nonLit = true, true, true, true
		r |= rdEquality
	}
	if proper {
		r |= rdProper
	}
	if sum[shDeps] == 0 && sum[shSafeLow] == 0 {
		r |= rdNoDeps
	}
	if nonTrivial {
		r |= rdNonTrivial
	}
	if notDecl || !nonTrivial {
		r |= rdNotDeclared
	}
	if tv.v.Origin != nil && tv.v.Origin.Reified {
		r |= rdReified
	}
	if nonLit {
		r |= rdNonLit
	}
	if sum[shNothingLow] == 0 {
		r |= rdNoNothing
	}
	if sum[shEqualLow] > 0 {
		// A proper equality: the same type above and below.
		r |= rdEquality
	}
	if lower {
		r |= rdLower
	}
	return r
}

// dependsOnOthers reports whether t, a constraint of tv with the
// substitution of fixed variables applied, has another unfixed variable
// in a type argument (hasDependencyToOtherTypeVariable).
func (s *system) dependsOnOthers(tv *tvar, t types.Type) bool {
	if t.A == nil || t.A.Len() == 0 {
		return false
	}
	return t.Has(func(u types.Type) bool {
		if u.K != types.TypeVar || u.Param() == tv.v {
			return false
		}
		o := s.byVar[u.Param()]
		return o != nil && !o.fixed
	})
}

// safeResult reports whether t, a lower constraint of tv with the
// substitution of fixed variables applied, is another unfixed variable
// made nullable, the result of a safe call: K2 completes a safe call's
// selector on its own, before the call it is an argument of.
func (s *system) safeResult(tv *tvar, t types.Type) bool {
	if t.K != types.TypeVar || !t.N || t.Param() == tv.v {
		return false
	}
	o := s.byVar[t.Param()]
	return o != nil && !o.fixed
}
