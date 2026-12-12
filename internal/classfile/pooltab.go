package classfile

import (
	"encoding/binary"
	"hash/maphash"
	"slices"
	"strings"
	"sync"
)

// utf8Const is a Utf8 constant of a pool and what the pool knows of it.
type utf8Const struct {
	s    string
	hash uint32
	i    uint16 // its index in the pool
	// The Class and String constants of it, or 0.
	class, str uint16
	// nests is set if the string, as a class's name, a descriptor or a
	// generic signature, may name a nested class: see scanUtf8.
	nests bool
}

// poolTab holds what a pool needs only while it is built: the tables
// that find its Utf8 constants by their strings, and its numbers,
// NameAndType and member reference constants by what they hold, and the
// buffers the constants are written to. A class file has a few dozen to
// a few thousand constants, and a compile writes hundreds of class
// files, so these are kept and used again for the next class: they stay
// in the processor's cache and don't grow from nothing each time. A pool
// has them from its first Utf8 constant until Bytes has written it:
// after that the pool is its bytes in the class file.
type poolTab struct {
	// utf8 is an open-addressing table: a slot has 1 + the position in
	// Pool.utf8 of a constant in its low half and the top of the
	// string's hash in its high half, or 0 if it is free. The slots
	// past its length, which it has after a larger class, are free too.
	utf8 []uint32
	// last are the constants of the strings asked for last, by where
	// the strings are: most strings are asked for again and again as
	// the same string, a symbol's name or a literal of the compiler's,
	// and such a one is found without reading it.
	last [lastSlots]lastSlot
	ints intTab // Integer and Float: tag<<32 | bits
	nat  intTab // NameAndType: name<<16 | desc
	refs intTab // Fieldref, Methodref, InterfaceMethodref: tag<<32 | class<<16 | nat
	// buf and consts are Pool.buf and Pool.utf8 of the pool that has
	// the tables.
	buf    []byte
	consts []utf8Const
}

// lastSlot is the constant at position n-1 of Pool.utf8 for the string
// of size bytes at p, which the slot keeps from being freed.
type lastSlot struct {
	p    *byte
	size uint32
	n    uint32
}

const (
	utf8SlotsMin = 512
	intSlotsMin  = 256
	lastBits     = 8
	lastSlots    = 1 << lastBits
	// The buffers a table keeps for the next class are no larger: a
	// quarter of a megabyte for both, where few classes need more.
	keepBuf    = 1 << 17
	keepConsts = 1 << 12
)

var (
	poolTabs sync.Pool
	poolSeed = maphash.MakeSeed()
)

// tab returns the pool's tables, which it takes if it has none: new
// ones for a new pool, and for a pool that has constants, as one that
// Bytes has written, ones that know them.
func (p *Pool) tab() *poolTab {
	if p.t != nil {
		return p.t
	}
	t, _ := poolTabs.Get().(*poolTab)
	if t == nil {
		t = &poolTab{utf8: make([]uint32, utf8SlotsMin)}
		t.ints.slots = make([]uint64, intSlotsMin)
		t.nat.slots = make([]uint64, intSlotsMin)
		t.refs.slots = make([]uint64, intSlotsMin)
	}
	p.t = t
	// The pool writes to the tables' buffers.
	t.buf = append(t.buf[:0], p.buf...)
	p.buf, p.utf8 = t.buf, t.consts[:0]
	p.read()
	return t
}

// release gives the pool's tables back, empty. in is the pool's part of
// the class file that Bytes wrote: the pool keeps its bytes there, and
// takes tables again if more constants are added.
func (p *Pool) release(in []byte) {
	t := p.t
	if t == nil {
		return
	}
	clear(p.utf8) // the strings aren't the tables' to keep
	t.buf, t.consts = p.buf[:0], p.utf8[:0]
	if cap(t.buf) > keepBuf {
		t.buf = nil
	}
	if cap(t.consts) > keepConsts {
		t.consts = nil
	}
	p.t, p.buf, p.utf8 = nil, in[:len(in):len(in)], nil
	// A class with many constants leaves large tables, which the next
	// class doesn't pay to clear: it starts with the smallest again.
	if len(t.utf8) > 16*utf8SlotsMin {
		t.utf8 = make([]uint32, utf8SlotsMin)
	} else {
		clear(t.utf8)
		t.utf8 = t.utf8[:utf8SlotsMin]
	}
	clear(t.last[:])
	t.ints.reset()
	t.nat.reset()
	t.refs.reset()
	poolTabs.Put(t)
}

// read fills the pool's new tables from its bytes, with the constants
// it has.
func (p *Pool) read() {
	t := p.t
	for i, b := uint16(1), p.buf; len(b) > 0; {
		slots, size := uint16(1), 0
		switch b[0] {
		case tagUtf8:
			size = 2 + (int(b[1])<<8 | int(b[2]))
			s, ok := p.invalid[i]
			if !ok {
				s = decodeModifiedUTF8(b[3 : 1+size])
			}
			_, nests := scanUtf8(s)
			h := uint32(maphash.String(poolSeed, s))
			p.utf8 = append(p.utf8, utf8Const{s: s, hash: h, i: i, nests: nests})
			if 2*len(p.utf8) > len(t.utf8) {
				t.growUtf8(p.utf8)
			} else {
				t.putUtf8(h, len(p.utf8)-1)
			}
		case tagClass:
			size = 2
			p.utf8At(uint16(b[1])<<8 | uint16(b[2])).class = i
		case tagString:
			size = 2
			p.utf8At(uint16(b[1])<<8 | uint16(b[2])).str = i
		case tagMethodType:
			size = 2
		case tagMethodHandle:
			size = 3
		case tagInteger, tagFloat:
			size = 4
			t.ints.put(uint64(b[0])<<32|uint64(binary.BigEndian.Uint32(b[1:])), i)
		case tagDynamic, tagInvokeDynamic:
			size = 4
		case tagLong, tagDouble:
			slots, size = 2, 8
		case tagNameAndType:
			size = 4
			t.nat.put(uint64(binary.BigEndian.Uint32(b[1:])), i)
		case tagFieldref, tagMethodref, tagInterfaceMethodref:
			size = 4
			t.refs.put(uint64(b[0])<<32|uint64(binary.BigEndian.Uint32(b[1:])), i)
		default:
			panic("classfile: a constant pool with an unknown constant")
		}
		i += slots
		b = b[1+size:]
	}
}

// utf8At returns the pool's Utf8 constant of index i, which it has.
func (p *Pool) utf8At(i uint16) *utf8Const {
	n, ok := slices.BinarySearchFunc(p.utf8, i, func(u utf8Const, i uint16) int { return int(u.i) - int(i) })
	if !ok {
		panic("classfile: no Utf8 constant at the index")
	}
	return &p.utf8[n]
}

// putUtf8 adds the constant at position n of Pool.utf8, whose string
// hashes to h, to a table with room for it.
func (t *poolTab) putUtf8(h uint32, n int) {
	mask := uint32(len(t.utf8) - 1)
	i := h & mask
	for t.utf8[i] != 0 {
		i = (i + 1) & mask
	}
	t.utf8[i] = h&^0xFFFF | uint32(n+1)
}

// growUtf8 doubles the table of Utf8 constants, which are consts.
func (t *poolTab) growUtf8(consts []utf8Const) {
	if n := 2 * len(t.utf8); n <= cap(t.utf8) {
		clear(t.utf8)
		t.utf8 = t.utf8[:n] // the slots past the length are free
	} else {
		t.utf8 = make([]uint32, n)
	}
	for n := range consts {
		t.putUtf8(consts[n].hash, n)
	}
}

// intTab is an open-addressing table from a number of 48 bits at most
// to a constant's index: a slot is key<<16 | index, or 0 if it is free.
// The slots past its length, which it has after a larger class, are
// free too.
type intTab struct {
	slots   []uint64
	n       int
	scratch []uint64 // the slots' contents, while the table grows
}

func (t *intTab) reset() {
	if len(t.slots) > 16*intSlotsMin {
		t.slots = make([]uint64, intSlotsMin)
	} else {
		clear(t.slots)
		t.slots = t.slots[:intSlotsMin]
	}
	t.n = 0
}

func intHash(key uint64) uint64 { return key * 0x9E3779B97F4A7C15 >> 32 }

// get returns the index of key, or 0.
func (t *intTab) get(key uint64) uint16 {
	mask := uint64(len(t.slots) - 1)
	for i := intHash(key) & mask; ; i = (i + 1) & mask {
		v := t.slots[i]
		if v == 0 {
			return 0
		}
		if v>>16 == key {
			return uint16(v)
		}
	}
}

// put adds key, which the table doesn't have, with its index.
func (t *intTab) put(key uint64, index uint16) {
	if t.n++; 2*t.n > len(t.slots) {
		t.scratch = t.scratch[:0]
		for _, v := range t.slots {
			if v != 0 {
				t.scratch = append(t.scratch, v)
			}
		}
		if n := 2 * len(t.slots); n <= cap(t.slots) {
			clear(t.slots)
			t.slots = t.slots[:n]
		} else {
			t.slots = make([]uint64, n)
		}
		for _, v := range t.scratch {
			t.insert(v)
		}
	}
	t.insert(key<<16 | uint64(index))
}

func (t *intTab) insert(v uint64) {
	mask := uint64(len(t.slots) - 1)
	i := intHash(v>>16) & mask
	for t.slots[i] != 0 {
		i = (i + 1) & mask
	}
	t.slots[i] = v
}

// scanUtf8 reports two things about a string that becomes a Utf8
// constant, reading it once, eight bytes at a time.
//
// plain is set if it has no NUL and nothing outside ASCII: its modified
// UTF-8 is then the string's own bytes.
//
// nests is set if it may name a nested class where a class file names
// classes: as the name of a class, or in a descriptor or a generic
// signature. A nested class's name has a $, and a signature also names
// one as Outer<...>.Inner. Most constants do neither, and InnerClasses
// has nothing to read in them.
func scanUtf8(s string) (plain, nests bool) {
	const lo, hi = 0x0101010101010101, 0x8080808080808080
	var high, zero, dollar, gt uint64
	i := 0
	for ; i+8 <= len(s); i += 8 {
		// One load of eight bytes, as the compiler makes it.
		v := uint64(s[i]) | uint64(s[i+1])<<8 | uint64(s[i+2])<<16 | uint64(s[i+3])<<24 |
			uint64(s[i+4])<<32 | uint64(s[i+5])<<40 | uint64(s[i+6])<<48 | uint64(s[i+7])<<56
		high |= v
		// (x - lo) &^ x & hi has a bit set if a byte of x is 0.
		zero |= (v - lo) &^ v
		d := v ^ lo*'$'
		dollar |= (d - lo) &^ d
		g := v ^ lo*'>'
		gt |= (g - lo) &^ g
	}
	for ; i < len(s); i++ {
		c := s[i]
		high |= uint64(c)
		if c == 0 {
			zero = hi
		}
		if c == '$' {
			dollar = hi
		}
		if c == '>' {
			gt = hi
		}
	}
	plain = (high|zero)&hi == 0
	nests = dollar&hi != 0 || gt&hi != 0 && strings.Contains(s, ">.")
	return plain, nests
}
