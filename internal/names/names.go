// Package names interns identifiers: a Name is a small number that
// stands for a spelling, the same number for the same spelling wherever
// it is written, so that a table of what is known of names is keyed by
// a number and doesn't hash and compare strings at every lookup.
//
// The lexer interns each identifier as it reads it, and the syntax
// tree's nodes hold the interned spelling: one string for all the places
// an identifier is written. Names are the process's: they are never
// forgotten, and each spelling is stored once.
package names

import (
	"hash/maphash"
	"strings"
	"sync"
	"sync/atomic"
)

// Name is an interned spelling. The zero Name is no name: Of never
// returns it.
type Name uint32

const (
	chunkBits = 10
	chunkSize = 1 << chunkBits
	maxChunks = 1 << 14 // 16 million names
)

// table is an open-addressing hash table of the names, read without a
// lock: a slot holds a Name and, above it, the hash of its spelling, or
// 0 if it is free. A lookup reads the spellings of the names with its
// hash only. The table is replaced, never rehashed in place, when it
// fills up.
type table struct {
	mask  uint32
	slots []atomic.Uint64
}

var (
	seed = maphash.MakeSeed()
	// chunks hold the spellings by Name. A spelling is written before
	// its Name is stored in a slot, and never changed.
	chunks [maxChunks]atomic.Pointer[[chunkSize]string]
	tab    atomic.Pointer[table]

	mu    sync.Mutex // held to intern a new spelling
	count uint32     // the last Name given
)

func init() {
	tab.Store(&table{mask: 1<<12 - 1, slots: make([]atomic.Uint64, 1<<12)})
}

func spelling(n Name) *string {
	return &chunks[n>>chunkBits].Load()[n&(chunkSize-1)]
}

// find returns the Name of s in t, whose hash is h, or 0 and the slot
// that would hold it.
func (t *table) find(s string, h uint32) (Name, uint32) {
	for i := h & t.mask; ; i = (i + 1) & t.mask {
		v := t.slots[i].Load()
		if v == 0 {
			return 0, i
		}
		if uint32(v>>32) == h && *spelling(Name(v)) == s {
			return Name(v), i
		}
	}
}

// Of returns the Name of s, which it interns if it is new. It may be
// called by any number of goroutines.
func Of(s string) Name {
	h := uint32(maphash.String(seed, s))
	if n, _ := tab.Load().find(s, h); n != 0 {
		return n
	}
	mu.Lock()
	defer mu.Unlock()
	t := tab.Load()
	n, i := t.find(s, h)
	if n != 0 {
		return n
	}
	count++
	n = Name(count)
	c := &chunks[n>>chunkBits]
	if c.Load() == nil {
		c.Store(new([chunkSize]string))
	}
	// A copy: s may be part of a source file, which the name would keep.
	*spelling(n) = strings.Clone(s)
	v := uint64(h)<<32 | uint64(n)
	if count > t.mask/2 {
		// Twice the size, with the names so far and this one.
		g := &table{mask: t.mask*2 + 1, slots: make([]atomic.Uint64, 2*len(t.slots))}
		add := func(v uint64) {
			j := uint32(v>>32) & g.mask
			for g.slots[j].Load() != 0 {
				j = (j + 1) & g.mask
			}
			g.slots[j].Store(v)
		}
		for j := range t.slots {
			if old := t.slots[j].Load(); old != 0 {
				add(old)
			}
		}
		add(v)
		tab.Store(g)
		return n
	}
	t.slots[i].Store(v)
	return n
}

// Find returns the Name of s if it has been interned, and 0 if not: no
// table keyed by names has an entry for such a spelling.
func Find(s string) Name {
	n, _ := tab.Load().find(s, uint32(maphash.String(seed, s)))
	return n
}

// String returns the spelling of n, "" for the zero Name. The string is
// the same one for every use of the name.
func (n Name) String() string {
	if n == 0 {
		return ""
	}
	return *spelling(n)
}
