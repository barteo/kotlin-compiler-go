package check

import (
	"fmt"
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/syntax"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// noteRedundantElse records, for localWarnings, whether the else branch
// of when x, whose subject is of type st and whose other branches cover
// cov, is redundant: kotlinc's REDUNDANT_ELSE_IN_WHEN, of a when that
// is exhaustive without it. A platform type is covered only with null,
// as kotlinc has it.
func (c *Checker) noteRedundantElse(x *syntax.When, st types.Type, cov *coverage, hasElse, covered bool) {
	redundant := hasElse && covered && x.Subject != nil && (enumerable(st) || singleton(st)) && !hasInvalid(st, 0)
	if hasElse && covered && x.Subject != nil && !redundant && st.K != types.TypeVar && !st.HasVars() && !hasInvalid(st, 0) {
		// An is check of a type the subject is of covers it all, with
		// null if it may be null: is Any of an Int, is Int and null of
		// an Int?, is Any? of anything; null alone covers a Nothing?.
		redundant = !slices.ContainsFunc(cov.types, func(t types.Type) bool {
			return t.K == types.Invalid || t.P || hasInvalid(t, 0)
		}) && (st.K != types.Nothing || st.N && cov.null)
		if redundant && (st.P || st.F) {
			// A Java collection is the read-only one, which is Map<*, *>
			// but not MutableMap<*, *>.
			up, _ := readOnlyView(st)
			up.N = up.N || up.P
			up.P, up.F = false, false
			redundant = c.covers(up, cov)
		}
		if c.redundantElses == nil {
			c.redundantElses = map[*syntax.When]bool{}
		}
		c.redundantElses[x] = redundant
		return
	}
	if redundant && st.K == types.Class {
		cls := st.C
		redundant = !cls.External || cls.FromKotlin || cls.Entries != nil || cls.JavaSealed
		// covers takes an entry of another enum, of the same name, for
		// the subject's in code with an incompatible enum comparison.
		if cls.Entries != nil && !slices.ContainsFunc(cov.classes, cls.IsSubclassOf) {
			for _, e := range cls.Entries {
				redundant = redundant && cov.owned[cls][e]
			}
		}
	}
	if redundant && st.P {
		up := st
		up.P, up.N = false, true
		redundant = c.covers(up, cov)
	}
	if c.redundantElses == nil {
		c.redundantElses = map[*syntax.When]bool{}
	}
	c.redundantElses[x] = redundant
}

// singleton reports whether t, nullable or not, is Unit or an object's
// type, whose one value a when's branch can cover.
func singleton(t types.Type) bool {
	t = t.NonNull()
	return t.K == types.Unit || t.K == types.Class && t.C != nil && t.C.Object && t.A == nil
}

// redundantElseWarning reports the else branch of when x if
// noteRedundantElse found it redundant.
func (c *Checker) redundantElseWarning(x *syntax.When) {
	if !c.redundantElses[x] {
		return
	}
	for _, br := range x.Branches {
		if br.Else && br.Guard == nil {
			c.warnf(br.P, "REDUNDANT_ELSE_IN_WHEN", "'when' is exhaustive so 'else' is redundant here")
		}
	}
}

// whenNullWarnings reports a null condition of when x that never or
// always holds: SENSELESS_NULL_IN_WHEN if the subject can't be null,
// SENSELESS_COMPARISON if it's of type Nothing? and so always null.
func (c *Checker) whenNullWarnings(x *syntax.When) {
	if x.Subject == nil {
		return
	}
	t := x.Subject.Type()
	if x.SubjType != nil {
		if x.SubjSym == nil {
			return
		}
		t = x.SubjSym.Type
	}
	for _, br := range x.Branches {
		for i := range br.Conds {
			cond := &br.Conds[i]
			if cond.Is || cond.NotIs || cond.In || cond.NotIn || cond.X == nil {
				continue
			}
			if !isNullLit(cond.X) {
				// A value that is always null, as a variable smart cast
				// to Nothing?.
				if ct := cond.X.Type(); ct.K == types.Null && definitelyNonNull(t) {
					c.warnf(cond.X.Pos(), "SENSELESS_NULL_IN_WHEN", "Expression under 'when' is never equal to null.")
				}
				continue
			}
			null, noted := c.nullConds[cond]
			switch {
			case definitelyNonNull(t), noted && !null, x.SubjType == nil && c.notNullColl(x.Subject):
				c.warnf(cond.X.Pos(), "SENSELESS_NULL_IN_WHEN", "Expression under 'when' is never equal to null.")
			case t.K == types.Null, null:
				c.warnf(cond.X.Pos(), "SENSELESS_COMPARISON", "condition is always 'true'")
			}
		}
	}
}

// duplicateWhenConditions reports, of when x with a subject, a branch's
// condition that a branch before has, as kotlinc's
// DUPLICATE_BRANCH_CONDITION_IN_WHEN: an equality to the same literal
// (1 and 1L are the same value, 1 and 1.0 or 'a' and "a" aren't), enum
// entry or object, or an is or !is check of the same type. As kotlinc,
// only branches of one condition without a guard count.
func (c *Checker) duplicateWhenConditions(x *syntax.When) {
	if x.Subject == nil {
		return
	}
	type isKey struct {
		t   types.Type
		not bool
	}
	var checked []isKey
	values := map[string]bool{}
	for _, br := range x.Branches {
		if br.Else || br.Guard != nil || len(br.Conds) != 1 {
			continue
		}
		cond := &br.Conds[0]
		switch {
		case cond.Is || cond.NotIs:
			t := cond.Target
			if t.K == types.Invalid || hasInvalid(t, 0) || c.bareErrs[cond.Type] {
				// Nor an erroneous bare type, is Map, which K2 doesn't
				// compare with the conditions after it.
				continue
			}
			k := isKey{t, cond.NotIs}
			if slices.ContainsFunc(checked, func(o isKey) bool {
				return o.not == k.not && o.t.N == t.N && c.sameType(o.t, t) && sameProjections(o.t, t)
			}) {
				c.warnf(cond.P, "DUPLICATE_BRANCH_CONDITION_IN_WHEN", "duplicate branch condition in 'when'")
				continue
			}
			checked = append(checked, k)
		case cond.X != nil && !cond.In && !cond.NotIn:
			v, ok := whenConstant(unchecked(cond.X))
			if !ok {
				continue
			}
			if values[v] {
				c.warnf(syntax.StartPos(cond.X), "DUPLICATE_BRANCH_CONDITION_IN_WHEN", "duplicate branch condition in 'when'")
				continue
			}
			values[v] = true
		}
	}
}

// whenConstant returns a key of x, a when condition, if it is a literal,
// an enum entry or an object, which kotlinc compares conditions by.
func whenConstant(x syntax.Expr) (string, bool) {
	neg := ""
	if u, ok := x.(*syntax.Unary); ok && u.Op == syntax.MINUS {
		// kotlinc folds -1 into a literal.
		switch u.X.(type) {
		case *syntax.IntLit, *syntax.DoubleLit, *syntax.FloatLit:
			neg, x = "-", u.X
		}
	}
	switch x := x.(type) {
	case *syntax.IntLit:
		if x.Unsigned {
			return fmt.Sprintf("u%s%d", neg, uint64(x.Val)), true
		}
		return fmt.Sprintf("i%s%d", neg, x.Val), true
	case *syntax.DoubleLit:
		return fmt.Sprintf("d%s%v", neg, x.Val), true
	case *syntax.FloatLit:
		return fmt.Sprintf("f%s%v", neg, x.Val), true
	case *syntax.CharLit:
		return fmt.Sprintf("c%d", x.Val), true
	case *syntax.BoolLit:
		return fmt.Sprint("b", x.Val), true
	case *syntax.NullLit:
		return "null", true
	case *syntax.StringLit:
		s := ""
		for _, p := range x.Parts {
			if p.X != nil {
				return "", false
			}
			s += p.Lit
		}
		return "s" + s, true
	case *syntax.Ident:
		if x.Member != nil {
			return whenConstant(x.Member) // an imported entry
		}
		if x.Object != nil {
			return "o" + x.Object.Name, true
		}
		if x.Sym != nil && x.Sym.Kind == types.Static && x.Sym.Owner != nil && isEnumEntry(x.Sym.Owner, x.Sym.Name) {
			return "e" + x.Sym.Owner.Name + "." + x.Sym.Name, true
		}
	case *syntax.Member:
		if x.Object != nil {
			return "o" + x.Object.Name, true
		}
		if x.Field != nil && x.Field.Owner != nil && isEnumEntry(x.Field.Owner, x.Field.Name) {
			return "e" + x.Field.Owner.Name + "." + x.Field.Name, true
		}
	}
	return "", false
}

// sameProjections reports whether t and u, types that are subtypes of each
// other, project their type arguments alike, at every depth: K2 compares
// the conditions' types as written, so Map<*, *> isn't
// Map<out Any?, Any?>.
func sameProjections(t, u types.Type) bool {
	if t.A.Len() != u.A.Len() {
		return false
	}
	for i := range t.A.Len() {
		a, b := t.A.Get(i), u.A.Get(i)
		if a.V != b.V || a.V != types.Star && !sameProjections(a.T, b.T) {
			return false
		}
	}
	return true
}
