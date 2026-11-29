package check

import (
	"fmt"
	"os"
	"slices"

	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// schedule keeps, while complete fixes a system's variables one at a
// time, each unfixed variable's score and readiness (see scoreOf and
// readinessOf) from one fix to the next, and which variable has the
// greatest of each. Recomputing every variable before each fix took time
// quadratic in the number of variables, which a call with N nested
// generic calls, listOf(listOf(..), ...) of N elements, has about N+1 of;
// fixing one changes few: those its fix adds bounds to, which the fix
// touches (see system.touch), and those with a bound that mentions it.
//
// An entry (see schedEntry) keeps each of its variable's bounds with the
// substitution of fixed variables applied (boundMemo), and their shares
// of what the score and readiness count (boundSum). A touched variable's
// entry is computed again, keeping the memos that still hold; fixing a
// variable computes again only the memos of the bounds that mention it
// (users), and replaces their shares. The outer listOf's T, with a bound
// List<Ti> for each element, then costs about the same for each fix.
type schedule struct {
	s    *system
	iter int // updates so far; a memo's at
	// The shape of the system when last updated: a fix that replaces its
	// variables (resolveForks), adds some (merge), or adds values other
	// than of the variables it fixes starts the schedule over.
	vars0                *tvar
	nvars, nbyVar, nvals int
	// touched are the variables whose bounds or flags changed since the
	// last update, or that were fixed (see system.touch).
	touched []*tvar
	queue   []*tvar // entries to compute again
	// users are, for each unfixed variable, the bounds whose memos
	// mention it, which its fixing changes.
	users map[*types.TypeParamSym][]boundRef
	// upperRefs counts, for each variable, the unfixed variables it is
	// an upper bound of (see isUpperOf).
	upperRefs map[*types.TypeParamSym]int
	tree      pickTree
	nmemos    int // bound memos computed, for tests (see schedDone)
}

// boundRef is the i-th upper or lower bound of tv, as of tv's entry's
// epoch: a bound's index doesn't hold once tv is touched.
type boundRef struct {
	tv    *tvar
	epoch int
	upper bool
	i     int
}

// schedEntry is what a schedule keeps of a variable.
type schedEntry struct {
	st        *schedule // the schedule it is of, nil if none
	index     int       // in the system's variables
	seenFixed bool
	fixedAt   int // the update that first saw the variable fixed
	epoch     int // counts the times the entry was computed in full
	queued    bool
	full      bool  // to compute in full: the variable was touched
	dirtyLow  []int // the lower bounds whose memos to compute again
	dirtyUp   []int // and the upper ones
	lower     []boundMemo
	upper     []boundMemo
	sum       boundSum
	// ups are the variables among the variable's upper bounds that
	// upperRefs counts for it.
	ups          []*types.TypeParamSym
	upperOf      bool
	score, ready int
}

// boundMemo is a bound of a variable with the substitution of fixed
// variables applied, and what scoreOf and readinessOf ask of it. It holds
// until one of uses, the system's unfixed variables that the bound
// mentions before or after the substitution, is fixed.
type boundMemo struct {
	raw, app types.Type
	at       int // the update it was computed at; 0 if none
	uses     []*tvar
	proper   bool // app mentions no unfixed variable
	isVar    bool // app is an unfixed variable of the system, or its nullable
	deps     bool // app has another unfixed variable in a type argument (dependsOnOthers)
	safe     bool // app is another unfixed variable made nullable (safeResult)
}

// schedCheck, from $KC_SCHED_CHECK, has complete recompute every
// variable's score and readiness before each fix and panic where the
// schedule's differ.
var schedCheck = os.Getenv("KC_SCHED_CHECK") != ""

// schedDone, if set, is called when complete is done with a schedule.
var schedDone func(*schedule)

// touch records that tv's bounds or flags that complete's scores read
// changed, or that tv was fixed.
func (s *system) touch(tv *tvar) {
	if s.sched != nil {
		s.sched.touched = append(s.sched.touched, tv)
	}
}

func newSchedule(s *system) *schedule {
	st := &schedule{s: s}
	st.reset()
	return st
}

// reset computes every entry anew.
func (st *schedule) reset() {
	s := st.s
	s.sched = st
	st.iter++
	st.touched, st.queue = st.touched[:0], st.queue[:0]
	clear(st.users)
	clear(st.upperRefs)
	st.vars0 = nil
	if len(s.vars) > 0 {
		st.vars0 = s.vars[0]
	}
	st.nvars, st.nbyVar, st.nvals = len(s.vars), len(s.byVar), len(s.vals)
	st.drop()
	st.tree.size = 0 // built once the entries are
	entries := make([]schedEntry, len(s.vars))
	for i, tv := range s.vars {
		entries[i] = schedEntry{st: st, index: i, seenFixed: tv.fixed}
		tv.sched = &entries[i]
	}
	for _, tv := range s.vars {
		if !tv.fixed {
			tv.sched.full = true
			st.enqueue(tv)
		}
	}
	st.computeQueued()
	st.tree.build(s.vars)
}

// drop takes the schedule's entries off the variables the system had
// when it was last reset, those a fix replaced too.
func (st *schedule) drop() {
	for _, tv := range st.tree.vars {
		if st.ours(tv) {
			tv.sched = nil
		}
	}
}

// release lets go of what the schedule keeps, once complete is done.
func (st *schedule) release() {
	st.drop()
	if st.s.sched == st {
		st.s.sched = nil
	}
	*st = schedule{s: st.s}
}

// ours reports whether tv has an entry of st.
func (st *schedule) ours(tv *tvar) bool { return tv.sched != nil && tv.sched.st == st }

// update takes in what the last fix changed.
func (st *schedule) update() {
	s := st.s
	if s.sched != st || len(s.vars) != st.nvars || len(s.byVar) != st.nbyVar || len(s.vars) > 0 && s.vars[0] != st.vars0 {
		st.reset()
		return
	}
	st.iter++
	newly := 0
	for _, tv := range st.touched {
		e := tv.sched
		if !st.ours(tv) {
			// Not a variable of the system as the schedule knows it.
			st.reset()
			return
		}
		if !tv.fixed {
			e.full = true
			st.enqueue(tv)
			continue
		}
		if e.seenFixed {
			continue
		}
		e.seenFixed, e.fixedAt = true, st.iter
		newly++
		st.uncountUppers(tv)
		for _, r := range st.users[tv.v] {
			st.mark(r)
		}
		delete(st.users, tv.v)
		st.tree.set(e.index)
	}
	st.touched = st.touched[:0]
	if len(s.vals) != st.nvals+newly {
		// A value that isn't a newly fixed variable's.
		st.reset()
		return
	}
	st.nvals = len(s.vals)
	st.computeQueued()
}

// computeQueued computes the entries queued, and those that computing
// them queues.
func (st *schedule) computeQueued() {
	for i := 0; i < len(st.queue); i++ {
		if tv := st.queue[i]; !tv.fixed {
			st.compute(tv)
		} else {
			tv.sched.queued = false
		}
	}
	st.queue = st.queue[:0]
}

func (st *schedule) enqueue(tv *tvar) {
	if e := tv.sched; !e.queued {
		e.queued = true
		st.queue = append(st.queue, tv)
	}
}

// mark has the memo of the bound r refers to computed again.
func (st *schedule) mark(r boundRef) {
	e := r.tv.sched
	if !st.ours(r.tv) || e.epoch != r.epoch || r.tv.fixed {
		return
	}
	if r.upper {
		e.dirtyUp = append(e.dirtyUp, r.i)
	} else {
		e.dirtyLow = append(e.dirtyLow, r.i)
	}
	st.enqueue(r.tv)
}

// countUppers counts the variables among tv's upper bounds in upperRefs.
func (st *schedule) countUppers(tv *tvar) {
	e := tv.sched
	for _, u := range tv.upper {
		if u.K == types.TypeVar && u.Param() != tv.v {
			if st.upperRefs == nil {
				st.upperRefs = map[*types.TypeParamSym]int{}
			}
			e.ups = append(e.ups, u.Param())
			if st.upperRefs[u.Param()]++; st.upperRefs[u.Param()] == 1 {
				st.upperOfChanged(u.Param())
			}
		}
	}
}

// uncountUppers takes back countUppers.
func (st *schedule) uncountUppers(tv *tvar) {
	e := tv.sched
	for _, p := range e.ups {
		if st.upperRefs[p]--; st.upperRefs[p] == 0 {
			st.upperOfChanged(p)
		}
	}
	e.ups = e.ups[:0]
}

// upperOfChanged has the entry of p's variable computed again if its
// score or readiness asks whether it is another's upper bound.
func (st *schedule) upperOfChanged(p *types.TypeParamSym) {
	if tv := st.s.byVar[p]; tv != nil && !tv.fixed && (tv.star || tv.starArg) && st.ours(tv) {
		tv.sched.full = true
		st.enqueue(tv)
	}
}

// compute computes tv's entry again: in full if tv was touched, else
// the memos marked.
func (st *schedule) compute(tv *tvar) {
	s := st.s
	e := tv.sched
	e.queued = false
	switch {
	case e.full:
		st.uncountUppers(tv)
		st.countUppers(tv)
		e.epoch++
		e.lower = st.memos(tv, tv.lower, e.lower, false)
		e.upper = st.memos(tv, tv.upper, e.upper, true)
		e.sum = s.boundSum(tv, e.lower, e.upper)
	case len(e.dirtyUp) > 0:
		// The lower bounds' shares depend on the upper bounds.
		for _, i := range e.dirtyUp {
			st.refresh(tv, e.upper, i, true)
		}
		for _, i := range e.dirtyLow {
			st.refresh(tv, e.lower, i, false)
		}
		e.sum = s.boundSum(tv, e.lower, e.upper)
	default:
		for _, i := range e.dirtyLow {
			old := e.lower[i]
			if st.refresh(tv, e.lower, i, false) {
				e.sum.add(s.lowerShare(tv, old, e.upper), -1)
				e.sum.add(s.lowerShare(tv, e.lower[i], e.upper), 1)
			}
		}
	}
	e.full, e.dirtyLow, e.dirtyUp = false, e.dirtyLow[:0], e.dirtyUp[:0]
	e.upperOf = (tv.star || tv.starArg) && st.upperRefs[tv.v] > 0
	e.score, e.ready = s.scoreOf(tv, &e.sum, e.upperOf), s.readinessOf(tv, &e.sum, e.upperOf)
	st.tree.set(e.index)
}

// memos returns the memos of bounds, tv's lower bounds or its upper
// ones, keeping those of old that hold.
func (st *schedule) memos(tv *tvar, bounds []types.Type, old []boundMemo, upper bool) []boundMemo {
	ms := old
	if cap(ms) < len(bounds) {
		ms = make([]boundMemo, len(bounds))
		copy(ms, old)
	} else {
		ms = ms[:len(bounds)]
	}
	for i, b := range bounds {
		if m := &ms[i]; i >= len(old) || !st.holds(m, b) {
			*m = st.s.boundMemo(tv, b, !upper)
			m.at = st.iter
			st.nmemos++
		}
		st.use(tv, ms, i, upper)
	}
	return ms
}

// refresh computes the memo of the i-th of ms, tv's lower or upper
// bounds, again, unless that was done in this update, and reports
// whether it was.
func (st *schedule) refresh(tv *tvar, ms []boundMemo, i int, upper bool) bool {
	if ms[i].at == st.iter {
		return false
	}
	b := tv.lower
	if upper {
		b = tv.upper
	}
	ms[i] = st.s.boundMemo(tv, b[i], !upper)
	ms[i].at = st.iter
	st.nmemos++
	st.use(tv, ms, i, upper)
	return true
}

// use records the i-th of ms among the users of the variables it
// mentions.
func (st *schedule) use(tv *tvar, ms []boundMemo, i int, upper bool) {
	for _, w := range ms[i].uses {
		if st.users == nil {
			st.users = map[*types.TypeParamSym][]boundRef{}
		}
		st.users[w.v] = append(st.users[w.v], boundRef{tv, tv.sched.epoch, upper, i})
	}
}

// holds reports whether m is still the memo of bound b.
func (st *schedule) holds(m *boundMemo, b types.Type) bool {
	if m.at == 0 || m.raw != b {
		return false
	}
	for _, w := range m.uses {
		if !st.ours(w) || w.sched.fixedAt > m.at {
			return false
		}
	}
	return true
}

// boundMemo computes the memo of bound b of tv, a lower bound or an
// upper one.
func (s *system) boundMemo(tv *tvar, b types.Type, lower bool) boundMemo {
	m := boundMemo{raw: b, app: s.apply(b)}
	use := func(u types.Type) bool {
		if u.K == types.TypeVar {
			if w := s.byVar[u.Param()]; w != nil && !w.fixed && !slices.Contains(m.uses, w) {
				m.uses = append(m.uses, w)
			}
		}
		return false
	}
	b.Has(use)
	m.app.Has(use)
	m.proper = !m.app.HasVars()
	m.isVar = s.isVarApplied(m.app)
	m.deps = s.dependsOnOthers(tv, m.app)
	if lower {
		m.safe = s.safeResult(tv, m.app)
	}
	return m
}

// freshMemos computes the memos of bounds without a schedule.
func (s *system) freshMemos(tv *tvar, bounds []types.Type, lower bool) []boundMemo {
	ms := make([]boundMemo, len(bounds))
	for i, b := range bounds {
		ms[i] = s.boundMemo(tv, b, lower)
	}
	return ms
}

// The shares of a variable's bounds in what scoreOf and readinessOf
// count: of the lower bounds,
const (
	shProperLow  = iota // the proper ones
	shLooseLow          // those not proper, except a captured star's variables
	shNestedLow         // of those, the ones that are no variable
	shFlexLow           // the proper ones of a flexible type, as written
	shNontrivLow        // the proper ones other than Nothing and Nothing?
	shFlexAppLow        // the proper ones of a flexible type, substituted
	shNothingLow        // Nothing
	shSafeLow           // those of a safe call's result (safeResult)
	shEqualLow          // the proper ones that an upper bound is equal to
	shProperUp          // of the upper bounds, the proper ones
	shBoundUp           // the proper ones from another's declared bound (tvar.boundUp)
	shVarUp             // those that are variables
	shOtherUp           // the others not proper
	shCountedUp         // the proper ones not declared (tvar.declUp)
	shNontrivUp         // of those, the ones other than Any?
	shNotDeclUp         // of those, the ones not incorporated from a declared bound
	shDeps              // the bounds with another variable in a type argument
	nShares
)

// boundSum is what a variable's bounds count toward its score and
// readiness, indexed by the share constants.
type boundSum [nShares]int

func (a *boundSum) add(b boundSum, sign int) {
	for i := range a {
		a[i] += sign * b[i]
	}
}

// boundSum sums the shares of tv's bounds from their memos.
func (s *system) boundSum(tv *tvar, low, up []boundMemo) boundSum {
	var sum boundSum
	for _, l := range low {
		sum.add(s.lowerShare(tv, l, up), 1)
	}
	for _, u := range up {
		sum.add(s.upperShare(tv, u), 1)
	}
	return sum
}

// lowerShare is the share of lower bound l of tv, whose upper bounds
// are up.
func (s *system) lowerShare(tv *tvar, l boundMemo, up []boundMemo) boundSum {
	var sh boundSum
	if l.proper {
		sh[shProperLow] = 1
		if l.app.K != types.Nothing && l.app.K != types.Null {
			sh[shNontrivLow] = 1
		}
		if l.raw.P {
			sh[shFlexLow] = 1
		}
		if l.app.P {
			sh[shFlexAppLow] = 1
		}
		if slices.ContainsFunc(up, func(u boundMemo) bool { return u.app == l.app }) {
			sh[shEqualLow] = 1
		}
	} else if !(tv.starArg && l.isVar) {
		// A captured star is known whatever the variables it is equal
		// to: A of id's Inv<A> for a star() of Inv<*> in hh(id(star())),
		// which hh's A then is.
		sh[shLooseLow] = 1
		if !l.isVar {
			sh[shNestedLow] = 1
		}
	}
	if l.app.K == types.Nothing && !l.app.N {
		sh[shNothingLow] = 1
	}
	if l.safe {
		sh[shSafeLow] = 1
	}
	if l.deps {
		sh[shDeps] = 1
	}
	return sh
}

// upperShare is the share of upper bound u of tv.
func (s *system) upperShare(tv *tvar, u boundMemo) boundSum {
	var sh boundSum
	switch {
	case u.proper:
		sh[shProperUp] = 1
		if slices.Contains(tv.boundUp, u.raw) {
			sh[shBoundUp] = 1
		}
		if !slices.Contains(tv.declUp, u.raw) {
			sh[shCountedUp] = 1
			if !(u.app.K == types.Any && u.app.N) {
				sh[shNontrivUp] = 1
				if !slices.Contains(tv.boundUp, u.raw) {
					sh[shNotDeclUp] = 1
				}
			}
		}
	case u.isVar:
		sh[shVarUp] = 1
	default:
		sh[shOtherUp] = 1
	}
	if u.deps {
		sh[shDeps] = 1
	}
	return sh
}

// pickTree finds, among a system's unfixed variables, the first with
// the greatest score and the first with the greatest readiness: each
// node has the best leaf below it, a leaf being a variable's index.
type pickTree struct {
	vars         []*tvar
	size         int
	score, ready []int32 // the best leaf below each node, -1 if none
}

func (t *pickTree) build(vars []*tvar) {
	t.vars = vars
	t.size = 1
	for t.size < len(vars) {
		t.size *= 2
	}
	t.score = slices.Grow(t.score[:0], 2*t.size)[:2*t.size]
	t.ready = slices.Grow(t.ready[:0], 2*t.size)[:2*t.size]
	for i := range t.size {
		t.score[t.size+i], t.ready[t.size+i] = -1, -1
		if i < len(vars) && !vars[i].fixed {
			t.score[t.size+i], t.ready[t.size+i] = int32(i), int32(i)
		}
	}
	for n := t.size - 1; n > 0; n-- {
		t.pull(n)
	}
}

// set takes in a change of the i-th variable's entry.
func (t *pickTree) set(i int) {
	if t.size == 0 || i >= len(t.vars) {
		return // not built yet: build takes it in
	}
	n := t.size + i
	t.score[n], t.ready[n] = -1, -1
	if !t.vars[i].fixed {
		t.score[n], t.ready[n] = int32(i), int32(i)
	}
	for n /= 2; n > 0; n /= 2 {
		t.pull(n)
	}
}

func (t *pickTree) pull(n int) {
	a, b := t.score[2*n], t.score[2*n+1]
	if a < 0 || b >= 0 && t.vars[b].sched.score > t.vars[a].sched.score {
		a = b
	}
	t.score[n] = a
	a, b = t.ready[2*n], t.ready[2*n+1]
	if a < 0 || b >= 0 && t.vars[b].sched.ready > t.vars[a].sched.ready {
		a = b
	}
	t.ready[n] = a
}

// best returns the first unfixed variable with the greatest score and
// the first with the greatest readiness, nil if none is unfixed.
func (t *pickTree) best() (pick, k2 *tvar) {
	if t.size == 0 || t.score[1] < 0 {
		return nil, nil
	}
	return t.vars[t.score[1]], t.vars[t.ready[1]]
}

// check panics if the schedule differs from what the system's
// variables give now (see schedCheck).
func (st *schedule) check() {
	s := st.s
	var pick, k2 *tvar
	best, bestR := -2, -1
	for _, tv := range s.vars {
		if tv.fixed {
			continue
		}
		low, up := s.freshMemos(tv, tv.lower, true), s.freshMemos(tv, tv.upper, false)
		sum := s.boundSum(tv, low, up)
		upperOf := (tv.star || tv.starArg) && s.isUpperOf(tv)
		score, ready := s.scoreOf(tv, &sum, upperOf), s.readinessOf(tv, &sum, upperOf)
		if e := tv.sched; score != e.score || ready != e.ready {
			panic(fmt.Sprintf("schedule of %s at %s: score %d, readiness %d; recomputed %d, %d", tv.v.Name, tv.pos, e.score, e.ready, score, ready))
		}
		if score > best {
			pick, best = tv, score
		}
		if ready > bestR {
			k2, bestR = tv, ready
		}
	}
	if p, k := st.tree.best(); p != pick || k != k2 {
		name := func(tv *tvar) string { return fmt.Sprintf("%s at %s", tv.v.Name, tv.pos) }
		panic(fmt.Sprintf("schedule picks %s and %s; recomputed %s and %s", name(p), name(k), name(pick), name(k2)))
	}
}
