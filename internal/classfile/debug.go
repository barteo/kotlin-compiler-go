package classfile

import "slices"

// Debug information: the LineNumberTable and LocalVariableTable
// attributes of a method's code.

// lineEntry is an entry of the LineNumberTable. forced is set on one
// that ForceLine added, which isn't the source's line: NextLine and
// DefinitelyHitLine skip it. kept is set on one that LineKept added,
// which an entry at its offset follows rather than replaces.
type lineEntry struct {
	pc, line     int
	forced, kept bool
}

// localVar is an entry of the LocalVariableTable: a named local, from the
// instruction after its first store (or the method's start, for this and
// the parameters) to the end of its scope. end is -1 while the scope is
// open, and start is -1 until the first store.
type localVar struct {
	start, end, slot int
	name             string
	desc             string // the descriptor named, if not the slot's
}

// Line records that the code from here on comes from source line n. A
// line of 0 (a node without a position) and lines in unreachable code
// are ignored. After LineAfterInline, n is recorded even if the code
// before has it too.
func (c *Code) Line(n int) {
	if n <= 0 || !c.reachable {
		return
	}
	if c.reline != 0 {
		c.reline = 0
		c.LineAgain(n)
		return
	}
	pc := len(c.buf)
	if k := len(c.lines); k > 0 && c.lines[k-1].pc == pc && !c.lines[k-1].kept {
		if c.lines[k-1].forced && n == c.LastLine() {
			// The source line doesn't repeat: the entry stays ForceLine's.
			return
		}
		// The code at pc has line n instead, and the entry goes if the one
		// before has n too.
		c.lines[k-1] = lineEntry{pc: pc, line: n}
		if k > 1 && !c.lines[k-2].forced && c.lines[k-2].line == n {
			c.lines = c.lines[:k-1]
		}
		return
	}
	// The source lines don't repeat: as kotlinc's, the lines ForceLine
	// adds don't count.
	if n == c.LastLine() {
		return
	}
	c.lines = append(c.lines, lineEntry{pc: pc, line: n})
}

// LineAgain records that the code from here on comes from source line n,
// even if the code before it does too: kotlinc's line after the code of an
// inlined call or lambda, whose lines are the inlined function's, where
// its inliner and codegen mark the line again without comparing it with
// the line before. At the offset of an entry, it replaces its line.
func (c *Code) LineAgain(n int) {
	if n <= 0 || !c.reachable {
		return
	}
	c.reline = 0
	pc := len(c.buf)
	if k := len(c.lines); k > 0 && c.lines[k-1].pc == pc && !c.lines[k-1].kept {
		c.lines[k-1] = lineEntry{pc: pc, line: n}
		return
	}
	c.lines = append(c.lines, lineEntry{pc: pc, line: n})
}

// KeepLine keeps the entry of the line the code is at, if it starts at
// this offset: a line marked next here follows it rather than replacing
// it, as the line of kotlinc's suspend call before its receiver.
func (c *Code) KeepLine() {
	if k := len(c.lines); k > 0 && c.lines[k-1].pc == len(c.buf) {
		c.lines[k-1].kept = true
	}
}

// LineKept is LineAgain for kotlinc's inliner's line after an inlined
// lambda, which it marks whatever follows: a line marked next at the same
// offset, the inlined function's own, follows it in the table rather than
// replacing it.
func (c *Code) LineKept(n int) {
	if n <= 0 || !c.reachable {
		return
	}
	c.LineAgain(n)
	c.lines[len(c.lines)-1].kept = true
}

// LineAfterInline records that the code after an inlined call comes from
// line n again, as kotlinc's codegen, which forgets its last line after
// the call (markLineNumberAfterInlineIfNeeded), so that the next
// expression it generates marks its line even if it is n: the next Line,
// or else the next instruction, but for the pop of a discarded value and
// a goto, which it marks no line for, has line n again.
func (c *Code) LineAfterInline(n int) {
	if n > 0 && c.reachable {
		c.reline = int32(n)
	}
}

// relineAt marks the pending line of LineAfterInline before instruction
// op.
func (c *Code) relineAt(op byte) {
	switch op {
	case POP, POP2, GOTO, GOTO_W:
		return
	}
	n := int(c.reline)
	c.reline = 0
	c.LineAgain(n)
}

// Unused pushes null for an argument of an inlined call that the copy
// doesn't read, as an inlined lambda: code that kotlinc doesn't generate,
// which takes no line of LineAfterInline.
func (c *Code) Unused() {
	c.Unmarked(func() { c.Op(ACONST_NULL) })
}

// Unmarked generates code with f that kotlinc's codegen generates without
// marking a line, as a try's store of its value: the line that
// LineAfterInline left to mark goes to the code after it.
func (c *Code) Unmarked(f func()) {
	n := c.reline
	c.reline = 0
	f()
	if c.reachable {
		c.reline = n
	}
}

// LineHere reports whether the line table has an entry at the current
// offset: a line that no instruction has yet.
func (c *Code) LineHere() bool {
	k := len(c.lines)
	return k > 0 && c.lines[k-1].pc == len(c.buf) && !c.lines[k-1].forced
}

// ForceLine records that the code from here on has line n, even if the
// code before it does too: the line the debugger stops at where a suspend
// function returns COROUTINE_SUSPENDED, as kotlinc's state machines give
// it. It replaces an entry at the same offset.
func (c *Code) ForceLine(n int) {
	if n <= 0 || !c.reachable {
		return
	}
	pc := len(c.buf)
	if k := len(c.lines); k > 0 && c.lines[k-1].pc == pc {
		c.lines = c.lines[:k-1]
	}
	c.lines = append(c.lines, lineEntry{pc: pc, line: n, forced: true})
}

// lineAt returns the index of the entry of the line table at offset pc,
// or -1.
func (c *Code) lineAt(pc int) int {
	for i, e := range c.lines {
		if e.pc == pc {
			return i
		}
	}
	return -1
}

// LineAt returns the line of the entry of the line table at offset pc, or
// 0.
func (c *Code) LineAt(pc int) int {
	if i := c.lineAt(pc); i >= 0 {
		return c.lines[i].line
	}
	return 0
}

// SetLine changes the line of the entry at offset pc to n, the source's
// line from there on: DefinitelyHitLine no longer skips it.
func (c *Code) SetLine(pc, n int) {
	if i := c.lineAt(pc); i >= 0 {
		c.lines[i].line, c.lines[i].forced = n, false
	}
}

// DropLine removes the entry of the line table at offset pc: the code
// there has the line of the code before it.
func (c *Code) DropLine(pc int) {
	if i := c.lineAt(pc); i >= 0 {
		c.lines = slices.Delete(c.lines, i, i+1)
	}
}

// DefinitelyHitLine returns the offset of the first entry of the line
// table, from offset pos on, before any branch or call, as kotlinc's
// nextDefinitelyHitLineNumber, or -1. Entries ForceLine added don't count.
// op is the opcode at pos, or -1 if an entry starts there.
func (c *Code) DefinitelyHitLine(pos int) (pc, op int) {
	op = -1
	if i := c.lineAt(pos); (i < 0 || c.lines[i].forced) && pos < len(c.buf) {
		op = int(c.buf[pos])
	}
	li := 0
	for off := pos; off < len(c.buf); off += insnLen(c.buf, off, off) {
		for li < len(c.lines) && c.lines[li].pc < off {
			li++
		}
		for j := li; j < len(c.lines) && c.lines[j].pc == off; j++ {
			if !c.lines[j].forced {
				return off, op
			}
		}
		switch o := c.buf[off]; {
		case IFEQ <= o && o <= GOTO, o == IFNULL, o == IFNONNULL, o == GOTO_W, o == TABLESWITCH, o == LOOKUPSWITCH,
			INVOKEVIRTUAL <= o && o <= INVOKEINTERFACE:
			return -1, op
		}
	}
	return -1, op
}

// LineBefore returns the source line recorded last but for line n, where
// the last lines recorded are n, and lines past last, those of inlined
// code, or 0: not one that ForceLine added.
func (c *Code) LineBefore(n, last int) int {
	for i := len(c.lines) - 1; i >= 0; i-- {
		if e := c.lines[i]; !e.forced && e.line != n && e.line <= last {
			return e.line
		}
	}
	return 0
}

// LastLine returns the source line recorded last, or 0: not one that
// ForceLine added.
func (c *Code) LastLine() int {
	for i := len(c.lines) - 1; i >= 0; i-- {
		if !c.lines[i].forced {
			return c.lines[i].line
		}
	}
	return 0
}

// NameLocal gives an allocated local a name in the LocalVariableTable.
// Its range starts now if it holds a value (this and the parameters),
// otherwise after its next store, and ends with the scope it is named in
// (see Scope and EndScope), or with the method.
func (c *Code) NameLocal(slot int, name string) {
	c.NameLocalAs(slot, name, "")
}

// NameLocalAs is NameLocal, with the LocalVariableTable's descriptor desc
// in place of the one the local was allocated with, if it isn't empty:
// the type the source declares, where the code keeps a narrower one.
func (c *Code) NameLocalAs(slot int, name, desc string) {
	if name == "" || slot >= len(c.descs) || c.descs[slot] == "" {
		return
	}
	start := -1
	if c.assigned.has(slot) {
		start = len(c.buf)
	}
	if c.vars == nil {
		// Most locals are named: room for those there are, and a few.
		c.vars = make([]localVar, 0, len(c.locals)+2)
	}
	c.vars = append(c.vars, localVar{start: start, end: -1, slot: slot, name: name, desc: desc})
}

// stored starts the range of a named local that had no value yet.
func (c *Code) stored(slot int) {
	for i := len(c.vars) - 1; i >= 0; i-- {
		v := &c.vars[i]
		if v.slot == slot {
			if v.start < 0 && v.end < 0 {
				v.start = len(c.buf)
			}
			return
		}
	}
}

// EndLocal ends the range of the local in slot named last, if it is open.
func (c *Code) EndLocal(slot int) {
	for i := len(c.vars) - 1; i >= 0; i-- {
		if v := &c.vars[i]; v.slot == slot {
			if v.end < 0 {
				v.end = len(c.buf)
			}
			return
		}
	}
}

// Scope returns a mark for EndScope: the locals named after it belong to
// the scope that EndScope closes.
func (c *Code) Scope() int {
	c.scopes = append(c.scopes, len(c.vars))
	return len(c.vars)
}

// EndScope ends the ranges of the locals named since mark.
func (c *Code) EndScope(mark int) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if c.scopes[i] == mark {
			c.scopes = c.scopes[:i]
			break
		}
	}
	for i := mark; i < len(c.vars); i++ {
		if c.vars[i].end < 0 {
			c.vars[i].end = len(c.buf)
		}
	}
}

// NamedLocal is a local in scope: its slot and name.
type NamedLocal struct {
	Slot int
	Name string
}

// InScope returns the named locals whose ranges are open here, as
// kotlinc's LocalVariableTable lists them: by scope, innermost first, as
// kotlinc writes a scope's entries when it closes, and in each scope in
// the order they were named. this, if it isn't named, comes first of
// the outermost scope's.
func (c *Code) InScope() []NamedLocal {
	type entry struct {
		NamedLocal
		depth, index int
	}
	var es []entry
	if c.hasThis && !slices.ContainsFunc(c.vars, func(v localVar) bool { return v.slot == 0 }) {
		es = append(es, entry{NamedLocal{0, "this"}, 0, -1})
	}
	for i, v := range c.vars {
		if v.start < 0 || v.end >= 0 {
			continue
		}
		depth := 0
		for _, m := range c.scopes {
			if m <= i {
				depth++
			}
		}
		es = append(es, entry{NamedLocal{v.slot, v.name}, depth, i})
	}
	slices.SortStableFunc(es, func(a, b entry) int {
		if a.depth != b.depth {
			return b.depth - a.depth
		}
		return a.index - b.index
	})
	out := make([]NamedLocal, len(es))
	for i, e := range es {
		out[i] = e.NamedLocal
	}
	return out
}

// debugAttrs returns the encoded LineNumberTable and LocalVariableTable
// entries (without the attribute headers), each nil if it has none.
func (c *Code) debugAttrs() (lines, vars []byte, nlines, nvars int) {
	if nlines = c.numLines(); nlines > 0 {
		lines = c.appendLines(nil)
	}
	vars, nvars = c.appendVars(nil)
	return
}

// numLines returns the number of LineNumberTable entries.
func (c *Code) numLines() int {
	n := 0
	for _, e := range c.lines {
		if e.pc >= len(c.buf) {
			break
		}
		n++
	}
	return n
}

// appendLines appends the LineNumberTable entries.
func (c *Code) appendLines(b []byte) []byte {
	for _, e := range c.lines {
		if e.pc >= len(c.buf) {
			break
		}
		b = u2(u2(b, uint16(e.pc)), uint16(e.line))
	}
	return b
}

// appendVars appends the LocalVariableTable entries and returns their
// number.
func (c *Code) appendVars(vars []byte) ([]byte, int) {
	n, nvars := len(c.buf), 0
	vs := c.vars
	if c.hasThis && n > 0 && !slices.ContainsFunc(vs, func(v localVar) bool { return v.slot == 0 }) {
		vs = append([]localVar{{start: 0, end: n, slot: 0, name: "this"}}, vs...)
	}
	thisDesc := "" // "L" + c.class + ";", built once if needed
	for _, v := range vs {
		var desc string
		if v.desc != "" {
			desc = v.desc
		} else if v.slot < len(c.descs) && c.descs[v.slot] != "" {
			desc = c.descs[v.slot]
		} else {
			if thisDesc == "" {
				thisDesc = "L" + c.class + ";"
			}
			desc = thisDesc
		}
		end := v.end
		if end < 0 || end > n {
			end = n
		}
		if v.start < 0 || v.start >= end {
			continue
		}
		vars = u2(vars, uint16(v.start))
		vars = u2(vars, uint16(end-v.start))
		vars = u2(vars, c.pool.Utf8(v.name))
		vars = u2(vars, c.pool.Utf8(desc))
		vars = u2(vars, uint16(v.slot))
		nvars++
	}
	return vars, nvars
}

// LineNumbers returns the method's line table as pairs of a code offset
// and a line, for tests.
func (c *Code) LineNumbers() [][2]int {
	var out [][2]int
	for _, e := range c.lines {
		if e.pc < len(c.buf) {
			out = append(out, [2]int{e.pc, e.line})
		}
	}
	return out
}
