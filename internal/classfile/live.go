package classfile

import (
	"slices"
	"sort"
)

// Liveness of locals.
//
// When TraceLiveness is on, the code records, as it is emitted, what
// liveness needs of each instruction: the local it reads or writes, the
// labels it jumps to, and whether control falls through. LiveAt then
// tells whether a local's value may still be read after a point, for the
// state machines of suspend functions, which don't keep dead values.

// traceKind is what a traced instruction does.
type traceKind uint8

const (
	traceUse    traceKind = iota // reads the local
	traceDef                     // writes the local
	traceUseDef                  // reads and writes it: iinc
	traceBranch                  // may jump to its labels, or fall through
	traceGoto                    // jumps to its labels
	traceEnd                     // returns or throws
	traceMark                    // does nothing: a point Preceding asks about
)

// A traceEntry is small and has no pointers, as a traced method has one
// for most of its instructions: its labels are liveTrace.labels[lab:lab+nlab].
type traceEntry struct {
	pos  int32
	slot int32
	lab  int32
	nlab uint16
	kind traceKind
}

// liveTrace is the trace of a Code that TraceLiveness asked for: its
// entries, their labels, and the locals live at each entry, once
// liveness has computed them.
type liveTrace struct {
	entries []traceEntry
	labels  []*Label
	live    []bitset
}

// TraceLiveness makes the code record what LiveAt needs.
func (c *Code) TraceLiveness() {
	if c.lt == nil {
		c.lt = &liveTrace{}
	}
}

// traced returns the code's trace, nil if it has none.
func (c *Code) traced() []traceEntry {
	if c.lt == nil {
		return nil
	}
	return c.lt.entries
}

func (c *Code) trace(kind traceKind, slot int, labels ...*Label) {
	if lt := c.lt; lt != nil {
		lt.entries = append(lt.entries, traceEntry{pos: int32(len(c.buf)), kind: kind, slot: int32(slot), lab: int32(len(lt.labels)), nlab: uint16(len(labels))})
		lt.labels = append(lt.labels, labels...)
	}
}

// LocalToSave loads the reference in local slot for a state machine to
// save. LiveAt doesn't take it as a read: if none follows, null is saved,
// also at the points before.
func (c *Code) LocalToSave(slot int) {
	lt := c.lt
	c.lt = nil
	c.Local(ALOAD, slot)
	c.lt = lt
}

// traceEnd records a return or a throw, which Op has emitted: at its
// opcode, not after it, where a jump target may start.
func (c *Code) traceEnd() {
	if lt := c.lt; lt != nil {
		lt.entries = append(lt.entries, traceEntry{pos: int32(len(c.buf) - 1), kind: traceEnd, slot: -1})
	}
}

// TraceMark records a node of the control flow graph at the current
// position, whose index Preceding takes, or -1 if the code doesn't trace.
func (c *Code) TraceMark() int {
	if c.lt == nil || !c.reachable {
		return -1
	}
	c.trace(traceMark, -1)
	return len(c.lt.entries) - 1
}

// Preceding returns, for each mark of begins, the indexes of the marks of
// ends from which a path reaches it without passing another mark of
// begins: the suspension points that run last before one, which tell the
// fields of the continuation it must clear. A mark of -1 has none, and
// reaches none. The code must be complete.
func (c *Code) Preceding(begins, ends []int) [][]int {
	first, succ := c.successors()
	at := map[int]int{} // begins' indexes, by their marks
	for k, b := range begins {
		if b >= 0 {
			at[b] = k
		}
	}
	out := make([][]int, len(begins))
	seen := make([]int, len(c.traced())) // the end that visited it, plus one
	for j, e := range ends {
		if e < 0 {
			continue
		}
		work := []int32{int32(e)}
		for len(work) > 0 {
			i := work[len(work)-1]
			work = work[:len(work)-1]
			if seen[i] == j+1 {
				continue
			}
			seen[i] = j + 1
			if k, ok := at[int(i)]; ok && int(i) != e {
				if !slices.Contains(out[k], j) {
					out[k] = append(out[k], j)
				}
				continue
			}
			work = append(work, succ[first[i]:first[i+1]]...)
		}
	}
	return out
}

// successors returns the edges of the traced instructions: those of
// instruction i are succ[first[i]:first[i+1]].
func (c *Code) successors() (first, succ []int32) {
	tr := c.traced()
	n := len(tr)
	// at returns the first traced instruction at or after offset pos.
	at := func(pos int) int {
		return sort.Search(n, func(i int) bool { return int(tr[i].pos) >= pos })
	}
	first = make([]int32, n+1)
	succ = make([]int32, 0, n+n/2)
	for i, e := range tr {
		first[i] = int32(len(succ))
		if e.kind != traceGoto && e.kind != traceEnd && i+1 < n {
			succ = append(succ, int32(i+1))
		}
		for _, l := range c.lt.labels[e.lab : e.lab+int32(e.nlab)] {
			if l.pos < 0 {
				continue // never placed: a jump that was turned into nops
			}
			if t := at(l.pos); t < n {
				succ = append(succ, int32(t))
			}
		}
		for _, h := range c.handlers {
			if h.start <= int(e.pos) && int(e.pos) < h.end {
				if t := at(h.handler.pos); t < n {
					succ = append(succ, int32(t))
				}
			}
		}
	}
	first[n] = int32(len(succ))
	return first, succ
}

// LiveAt reports whether the value of local slot at code offset pos may
// be read later: on some path from pos, a load of the local comes before
// a store to it. Exceptions thrown in a handler's range go to the
// handler. The code must be complete.
func (c *Code) LiveAt(pos, slot int) bool {
	lt := c.lt
	if lt == nil {
		return false // nothing is traced
	}
	if lt.live == nil {
		c.liveness()
	}
	i := sort.Search(len(lt.entries), func(i int) bool { return int(lt.entries[i].pos) >= pos })
	return i < len(lt.live) && lt.live[i].has(slot)
}

// liveness computes the locals live before each traced instruction.
func (c *Code) liveness() {
	tr := c.lt.entries
	n := len(tr)
	// The successors of instruction i are succ[first[i]:first[i+1]], and
	// words is the number of words a set of the traced locals takes.
	first, succ := c.successors()
	words := 1
	for _, e := range tr {
		words = max(words, int(e.slot)/64+1)
	}
	// The sets, and the one being computed, share one array.
	all := make([]uint64, (n+2)*words)
	live := make([]bitset, n+1)
	for i := range live {
		live[i] = all[i*words : (i+1)*words : (i+1)*words]
	}
	out := bitset(all[(n+1)*words:])
	for changed := true; changed; {
		changed = false
		for i := n - 1; i >= 0; i-- {
			clear(out)
			for _, s := range succ[first[i]:first[i+1]] {
				for k, w := range live[s] {
					out[k] |= w
				}
			}
			e := tr[i]
			switch e.kind {
			case traceDef:
				out.clear(int(e.slot))
			case traceUse, traceUseDef:
				out[e.slot/64] |= 1 << (e.slot % 64)
			}
			if !slices.Equal(live[i], out) {
				copy(live[i], out)
				changed = true
			}
		}
	}
	c.lt.live = live
}

func (b *bitset) or(o bitset) {
	for len(*b) < len(o) {
		*b = append(*b, 0)
	}
	for i, w := range o {
		(*b)[i] |= w
	}
}

func (b bitset) clear(i int) {
	if i/64 < len(b) {
		b[i/64] &^= 1 << (i % 64)
	}
}

// Patch replaces n bytes of code at offset pos with nops: an instruction
// that turned out not to be needed.
func (c *Code) Patch(pos, n int) {
	for i := range n {
		c.buf[pos+i] = NOP
	}
}

// Retire records that a temporary local is dead: the code doesn't read
// it again.
func (c *Code) Retire(slot int) {
	if slot >= 0 {
		c.retired.set(slot)
	}
}

// RetireTemps retires the temporaries allocated since MaxLocals returned
// from: the locals without a name.
func (c *Code) RetireTemps(from int) {
	named := map[int]bool{}
	for _, v := range c.vars {
		named[v.slot] = true
	}
	for s := from; s < c.maxLocals; s++ {
		if s < len(c.descs) && c.descs[s] != "" && !named[s] {
			c.retired.set(s)
		}
	}
}

// MaxLocals returns the number of local slots allocated so far.
func (c *Code) MaxLocals() int { return c.maxLocals }

// Unretire undoes Retire: code that follows reads the local again.
func (c *Code) Unretire(slot int) {
	if slot >= 0 {
		c.retired.clear(slot)
	}
}

// Retired reports whether Retire was called for a local.
func (c *Code) Retired(slot int) bool { return c.retired.has(slot) }

// Named returns the name of a local, "" if it is a temporary, and
// whether its scope is open here.
func (c *Code) Named(slot int) (name string, inScope bool) {
	for i := len(c.vars) - 1; i >= 0; i-- {
		if v := c.vars[i]; v.slot == slot {
			return v.name, v.start >= 0 && v.end < 0
		}
	}
	return "", false
}

// NextLine returns the line of the first entry of the line table after
// code offset pos whose line isn't line, or -1.
func (c *Code) NextLine(pos, line int) int {
	for _, e := range c.lines {
		if e.pc > pos && e.line != line {
			return e.line
		}
	}
	return -1
}
