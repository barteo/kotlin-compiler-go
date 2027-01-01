package classfile

import (
	"encoding/binary"
	"math"
	"slices"
	"sort"
)

// Edits of code already emitted.
//
// Code is emitted in one pass, but some of it depends on what comes later:
// the dispatch of a suspend function's state machine, at its start, needs
// the resume points, and a suspension point clears the continuation's
// fields that the points that may run before it fill, which a backward
// branch can make later ones. Insert and Delete queue such edits at
// offsets of the code, and Relayout applies them at once, when the method
// is complete: it lays the code out again, moving what follows an edit,
// padding switches again for their new offsets and recomputing every
// branch, and moves the labels, handlers, lines and ranges of locals with
// it. Offsets recorded before Relayout refer to the old layout.

// Snippet is code that Insert queues: loads, stores, field accesses and
// static calls, a switch, and labels placed in it. It tracks the stack
// only to raise the method's max_stack.
type Snippet struct {
	c          *Code
	items      []snipItem
	depth, max int
}

type snipItem struct {
	bytes []byte      // a plain instruction
	sw    *snipSwitch // or a tableswitch
	place *Label      // or a label placed here
}

type snipSwitch struct {
	low     int32
	dflt    *Label
	targets []*Label
}

func (s *Snippet) add(b []byte, pop, push int) {
	s.items = append(s.items, snipItem{bytes: b})
	s.depth += push - pop
	s.max = max(s.max, s.depth)
}

// Local loads or stores a local.
func (s *Snippet) Local(op byte, slot int) {
	var b []byte
	if slot > 255 {
		b = []byte{WIDE, op, byte(slot >> 8), byte(slot)}
	} else {
		b = []byte{op, byte(slot)}
	}
	size := 1
	if op == LLOAD || op == DLOAD || op == LSTORE || op == DSTORE {
		size = 2
	}
	if op >= ISTORE && op <= ASTORE {
		s.add(b, size, 0)
	} else {
		s.add(b, 0, size)
	}
}

// Op emits an instruction without operands that pushes a reference or
// an int, as aconst_null, pops one, or nop.
func (s *Snippet) Op(op byte) {
	switch op {
	case NOP:
		s.add([]byte{op}, 0, 0)
	case POP:
		s.add([]byte{op}, 1, 0)
	default:
		s.add([]byte{op}, 0, 1)
	}
}

// Iconst pushes an int.
func (s *Snippet) Iconst(v int32) {
	switch {
	case v >= -1 && v <= 5:
		s.add([]byte{byte(ICONST_0 + v)}, 0, 1)
	case v >= math.MinInt8 && v <= math.MaxInt8:
		s.add([]byte{BIPUSH, byte(int8(v))}, 0, 1)
	default:
		s.add([]byte{SIPUSH, byte(v >> 8), byte(v)}, 0, 1)
	}
}

// FieldInsn accesses an instance field.
func (s *Snippet) FieldInsn(op byte, owner, name, desc string) {
	idx := s.c.pool.Field(owner, name, desc)
	size := typeOf(desc).size()
	b := []byte{op, byte(idx >> 8), byte(idx)}
	switch op {
	case GETFIELD:
		s.add(b, 1, size)
	case PUTFIELD:
		s.add(b, 1+size, 0)
	case GETSTATIC:
		s.add(b, 0, size)
	case PUTSTATIC:
		s.add(b, size, 0)
	}
}

// InvokeStatic calls a static method of a class.
func (s *Snippet) InvokeStatic(owner, name, desc string) {
	idx := s.c.pool.Method(owner, name, desc)
	_, slots, ret := scanDesc(desc)
	push := 0
	if ret != "V" {
		push = typeOf(ret).size()
	}
	s.add([]byte{INVOKESTATIC, byte(idx >> 8), byte(idx)}, slots, push)
}

// TableSwitch switches on the int on the stack: keys low, low+1, ... go
// to targets, others to dflt. The targets get frames.
func (s *Snippet) TableSwitch(low int32, dflt *Label, targets []*Label) {
	s.items = append(s.items, snipItem{sw: &snipSwitch{low, dflt, slices.Clone(targets)}})
	s.depth--
	dflt.jumped = true
	for _, l := range targets {
		l.jumped = true
	}
}

// Place moves label l, placed where the snippet goes or not at all, to
// here: l must have the frame of this point of the snippet.
func (s *Snippet) Place(l *Label) {
	s.items = append(s.items, snipItem{place: l})
}

// edit is an insertion of snip at pos, or a deletion of n bytes there.
type edit struct {
	pos, n int
	snip   *Snippet
	// lead is set on an insertion that leads the code at pos: the labels,
	// lines and ranges that start there start with it. Otherwise it
	// trails the code before: they start after it, and ranges that end
	// at pos cover it.
	lead bool
}

// Insert queues code to insert at offset pos, an instruction's start,
// where depth slots are on the operand stack: build emits it. See edit's
// lead.
func (c *Code) Insert(pos int, lead bool, depth int, build func(s *Snippet)) {
	s := &Snippet{c: c}
	build(s)
	c.max = max(c.max, depth+s.max)
	c.edits = append(c.edits, edit{pos: pos, snip: s, lead: lead})
}

// Delete queues the removal of the n bytes of instructions at offset pos,
// which no branch targets but the code after them.
func (c *Code) Delete(pos, n int) {
	c.edits = append(c.edits, edit{pos: pos, n: n})
}

// Unassign takes a local out of the frames of the code's labels, for code
// that no longer stores it (see Delete).
func (c *Code) Unassign(slot int) {
	for _, l := range c.placed {
		if l.frame != nil {
			l.frame.assigned.clear(slot)
		}
	}
	for _, h := range c.handlers {
		if h.handler.frame != nil {
			h.handler.frame.assigned.clear(slot)
		}
	}
}

// insnLen returns the length of the instruction at offset off of code
// laid out with its first byte at offset at.
func insnLen(code []byte, off, at int) int {
	op := code[off]
	switch op {
	case TABLESWITCH, LOOKUPSWITCH:
		pad := 3 - off%4
		body := off + 1 + pad
		if op == TABLESWITCH {
			low, high := int32(binary.BigEndian.Uint32(code[body+4:])), int32(binary.BigEndian.Uint32(code[body+8:]))
			return 1 + (3 - at%4) + 12 + 4*int(high-low+1)
		}
		n := int(binary.BigEndian.Uint32(code[body+4:]))
		return 1 + (3 - at%4) + 8 + 8*n
	case WIDE:
		if code[off+1] == IINC {
			return 6
		}
		return 4
	}
	return int(opTable[op].len)
}

// Relayout applies the edits that Insert and Delete queued.
func (c *Code) Relayout() {
	if len(c.edits) == 0 {
		return
	}
	edits := c.edits
	c.edits = nil
	// By offset, a deletion after the insertions at its offset.
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].pos != edits[j].pos {
			return edits[i].pos < edits[j].pos
		}
		return edits[i].n == 0 && edits[j].n > 0
	})
	old := c.buf
	n := len(old)
	// at maps an old offset to the new offset of what starts there: the
	// instruction, or the insertions that lead it; end, to the new offset
	// where what ends there ends. -1: not an instruction's start.
	at, end := make([]int, n+1), make([]int, n+1)
	for i := range at {
		at[i], end[i] = -1, -1
	}
	// The new layout, piece by piece: an old instruction, or an item of a
	// snippet.
	type piece struct {
		old, len int // old >= 0: the old instruction's offset
		item     *snipItem
		pos      int
	}
	var pieces []piece
	placed := map[*Label]int{} // labels that snippets place, at new offsets
	pos, e := 0, 0
	lay := func(s *Snippet) {
		for i := range s.items {
			it := &s.items[i]
			switch {
			case it.place != nil:
				placed[it.place] = pos
			case it.sw != nil:
				k := 1 + (3 - pos%4) + 12 + 4*len(it.sw.targets)
				pieces = append(pieces, piece{old: -1, len: k, item: it, pos: pos})
				pos += k
			default:
				pieces = append(pieces, piece{old: -1, len: len(it.bytes), item: it, pos: pos})
				pos += len(it.bytes)
			}
		}
	}
	for off := 0; off <= n; {
		// The insertions here: those that trail the code before, then
		// those that lead the code here.
		var leads []*Snippet
		for ; e < len(edits) && edits[e].pos == off && edits[e].n == 0; e++ {
			if edits[e].lead {
				leads = append(leads, edits[e].snip)
			} else {
				lay(edits[e].snip)
			}
		}
		end[off], at[off] = pos, pos
		for _, s := range leads {
			lay(s)
		}
		if len(leads) == 0 {
			at[off] = pos
		}
		if off == n {
			break
		}
		if e < len(edits) && edits[e].pos == off && edits[e].n > 0 {
			// Deleted: what starts in it starts where the code after it
			// does, or with the insertions that lead it, which replace
			// it.
			stop := off + edits[e].n
			e++
			for o := off; o < stop; {
				if o > off || len(leads) == 0 {
					at[o], end[o] = pos, pos
				}
				o += insnLen(old, o, o)
			}
			off = stop
			continue
		}
		k := insnLen(old, off, pos)
		pieces = append(pieces, piece{old: off, len: k, pos: pos})
		pos += k
		off += insnLen(old, off, off)
	}
	if e != len(edits) {
		c.fail("an edit of the code at offset %d isn't at an instruction", edits[e].pos)
		return
	}
	labelPos := func(l *Label) int {
		if p, ok := placed[l]; ok {
			return p
		}
		return at[l.pos]
	}
	// Emit the new code.
	buf := make([]byte, 0, pos)
	branch16 := func(from, to int) {
		off := to - from
		if off < math.MinInt16 || off > math.MaxInt16 {
			c.fail("method too large: branch offset %d", off)
		}
		buf = binary.BigEndian.AppendUint16(buf, uint16(int16(off)))
	}
	for _, p := range pieces {
		if p.old < 0 {
			if sw := p.item.sw; sw != nil {
				buf = append(buf, TABLESWITCH)
				for len(buf)%4 != 0 {
					buf = append(buf, 0)
				}
				buf = binary.BigEndian.AppendUint32(buf, uint32(int32(labelPos(sw.dflt)-p.pos)))
				buf = binary.BigEndian.AppendUint32(buf, uint32(sw.low))
				buf = binary.BigEndian.AppendUint32(buf, uint32(sw.low+int32(len(sw.targets))-1))
				for _, l := range sw.targets {
					buf = binary.BigEndian.AppendUint32(buf, uint32(int32(labelPos(l)-p.pos)))
				}
				continue
			}
			buf = append(buf, p.item.bytes...)
			continue
		}
		o := p.old
		target := func(rel int) int {
			t := o + rel
			if t < 0 || t > n || at[t] < 0 {
				c.fail("branch at offset %d to offset %d, not an instruction", o, t)
				return p.pos
			}
			return at[t]
		}
		switch op := old[o]; {
		case IFEQ <= op && op <= GOTO || op == IFNULL || op == IFNONNULL:
			buf = append(buf, op)
			branch16(p.pos, target(int(int16(binary.BigEndian.Uint16(old[o+1:])))))
		case op == GOTO_W:
			buf = append(buf, op)
			buf = binary.BigEndian.AppendUint32(buf, uint32(int32(target(int(int32(binary.BigEndian.Uint32(old[o+1:]))))-p.pos)))
		case op == TABLESWITCH || op == LOOKUPSWITCH:
			body := o + 1 + (3 - o%4)
			buf = append(buf, op)
			for len(buf)%4 != 0 {
				buf = append(buf, 0)
			}
			word := func(i int) int32 { return int32(binary.BigEndian.Uint32(old[body+4*i:])) }
			rel := func(i int) { buf = binary.BigEndian.AppendUint32(buf, uint32(int32(target(int(word(i)))-p.pos))) }
			raw := func(i int) { buf = binary.BigEndian.AppendUint32(buf, uint32(word(i))) }
			rel(0)
			if op == TABLESWITCH {
				raw(1)
				raw(2)
				for i := range int(word(2) - word(1) + 1) {
					rel(3 + i)
				}
			} else {
				raw(1)
				for i := range int(word(1)) {
					raw(2 + 2*i)
					rel(3 + 2*i)
				}
			}
		default:
			buf = append(buf, old[o:o+insnLen(old, o, o)]...)
		}
	}
	if len(buf) != pos {
		c.fail("relayout: %d bytes laid out, %d emitted", pos, len(buf))
		return
	}
	c.buf = buf

	// Move what refers to offsets.
	mapAt := func(o int) int {
		if o < 0 || o > n || at[o] < 0 {
			return o
		}
		return at[o]
	}
	mapEnd := func(o int) int {
		if o < 0 || o > n || end[o] < 0 {
			return o
		}
		return end[o]
	}
	seen := map[*Label]bool{}
	moveLabel := func(l *Label) {
		if l == nil || seen[l] || l.pos < 0 {
			return
		}
		seen[l] = true
		if p, ok := placed[l]; ok {
			l.pos = p
		} else {
			l.pos = mapAt(l.pos)
		}
		if l.frame != nil {
			moveUninit(l.frame.stack, mapAt)
		}
	}
	for _, l := range c.placed {
		moveLabel(l)
	}
	for i := range c.handlers {
		h := &c.handlers[i]
		h.start, h.end = mapAt(h.start), mapEnd(h.end)
		moveLabel(h.handler)
	}
	sort.SliceStable(c.placed, func(i, j int) bool { return c.placed[i].pos < c.placed[j].pos })
	lines := c.lines[:0]
	prev := -1 // the offset of the entry before, before relayout
	for _, l := range c.lines {
		pc := l.pc
		l.pc = mapAt(l.pc)
		// An entry that starts where the next one does goes, but one that
		// LineKept added before it at the same offset.
		if k := len(lines); k > 0 && lines[k-1].pc == l.pc && !(lines[k-1].kept && prev == pc) {
			lines = lines[:k-1]
		}
		lines = append(lines, l)
		prev = pc
	}
	c.lines = lines
	for i := range c.vars {
		v := &c.vars[i]
		if v.start >= 0 {
			v.start = mapAt(v.start)
		}
		if v.end >= 0 {
			v.end = mapEnd(v.end)
		}
	}
	for i := range c.boxes {
		c.boxes[i].pos = mapAt(c.boxes[i].pos)
	}
	c.lastLabel = int32(mapAt(int(c.lastLabel)))
	moveUninit(c.stack, mapAt)
	moveUninit(c.locals, mapAt)
	// Liveness was for the old layout.
	c.lt = nil
}

// moveUninit moves the offsets of the new instructions of uninitialized
// types.
func moveUninit(ts []vtype, move func(int) int) {
	for i := range ts {
		if ts[i].tag == tUninit {
			ts[i].off = move(ts[i].off)
		}
	}
}
