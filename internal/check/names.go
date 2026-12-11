package check

import (
	"unsafe"

	"github.com/barteo/kotlin-compiler-go/internal/names"
	"github.com/barteo/kotlin-compiler-go/internal/types"
)

// fileNames holds what a file's lookups of simple names found, by name:
// the scopes around a file's code are the same wherever the name is
// written in it, so each is searched once for a name. The names are
// interned (package names), and the syntax tree's strings are the
// interned ones, so the facts of a name written in the file are found
// by where its string is, without hashing its text. The tables start
// small and grow with the names the file asks about.
type fileNames struct {
	// slots are the facts of the strings asked about last, by where the
	// strings are.
	slots []factSlot
	index []uint32 // open addressing: 1 + the position in facts of a name, 0 if free
	facts []*[factChunk]nameFacts
	n     int
}

const (
	factChunk    = 16
	factSlotsMin = 64
	factSlotsMax = 1024
)

// factSlot is the facts of the name spelled by the n bytes at p, which
// the slot keeps from being freed.
type factSlot struct {
	p     *byte
	n     int
	facts *nameFacts
}

// nameFacts are the results of the lookups of one name in a file's
// scopes. have says which were made, and has the answers that are yes
// or no.
type nameFacts struct {
	id   names.Name
	have uint16
	// defaults has a bit for each of the default imports' packages, in
	// defaultRefs' order, that declares a function, a property or a
	// typealias of the name (factDefaults).
	defaults pkgSet
	cls      classifier      // findClassifier1's (factClassifier)
	topVar   *types.VarSym   // topVar1's (factTopVar)
	pkgFuns  []*types.FunSym // funsOf's, for the file's package (factPkgFuns)
}

const (
	factClassifier = 1 << iota
	factTopVar
	factDefaults
	factPkgFuns
	factNoTopExts // noTopExts was asked
	factNoAlias   // noAlias was asked
	// isNoTopExts is set if no extension function of the name is
	// declared at the top level of the program or the class path where
	// the file's code sees it.
	isNoTopExts
	// isNoAlias is set if no typealias of the name is declared where
	// the file's code may find one by the simple name.
	isNoAlias
)

// nameID returns the Name of name.
func (c *Checker) nameID(name string) names.Name { return c.nameFacts(name).id }

// nameFacts returns the file's facts of a name, which stay where they
// are: a lookup that makes others keeps its own.
func (c *Checker) nameFacts(name string) *nameFacts {
	t := &c.names
	p := unsafe.StringData(name)
	if len(t.slots) == 0 {
		t.slots = make([]factSlot, factSlotsMin)
	}
	slot := &t.slots[uint64(uintptr(unsafe.Pointer(p)))*0x9E3779B97F4A7C15>>32&uint64(len(t.slots)-1)]
	if slot.p == p && slot.n == len(name) && p != nil {
		return slot.facts
	}
	f := t.find(names.Of(name))
	if n := len(t.slots); t.n > n && n < factSlotsMax {
		// As many names as slots: more slots, which fill again.
		t.slots = make([]factSlot, 2*n)
		slot = &t.slots[uint64(uintptr(unsafe.Pointer(p)))*0x9E3779B97F4A7C15>>32&uint64(2*n-1)]
	}
	if p != nil {
		*slot = factSlot{p, len(name), f}
	}
	return f
}

// find returns the facts of the name id, new ones if it has none.
func (t *fileNames) find(id names.Name) *nameFacts {
	if len(t.index) == 0 {
		t.index = make([]uint32, 2*factChunk)
	}
	mask := uint32(len(t.index) - 1)
	i := uint32(id) * 0x9E3779B1 >> 7 & mask
	for ; t.index[i] != 0; i = (i + 1) & mask {
		p := t.index[i] - 1
		if f := &t.facts[p/factChunk][p%factChunk]; f.id == id {
			return f
		}
	}
	if t.n%factChunk == 0 {
		t.facts = append(t.facts, new([factChunk]nameFacts))
	}
	f := &t.facts[t.n/factChunk][t.n%factChunk]
	f.id = id
	t.n++
	t.index[i] = uint32(t.n)
	if 2*t.n > len(t.index) {
		index := make([]uint32, 2*len(t.index))
		mask := uint32(len(index) - 1)
		for p := range t.n {
			i := uint32(t.facts[p/factChunk][p%factChunk].id) * 0x9E3779B1 >> 7 & mask
			for index[i] != 0 {
				i = (i + 1) & mask
			}
			index[i] = uint32(p + 1)
		}
		t.index = index
	}
	return f
}

// noTopExts reports whether no extension function named name is
// declared at the top level where the file's code sees it: in the
// program, by an import or in the file's package, or on the class path,
// by an import or in the default imports. A call x.name() then has only
// the extensions declared in classes and in functions to look at. It
// answers for the class path by the names its packages declare, so a
// function that is no extension counts too.
func (c *Checker) noTopExts(name string) bool {
	if !c.u.scopesFixed {
		return false
	}
	facts := c.nameFacts(name)
	if facts.have&factNoTopExts == 0 {
		facts.have |= factNoTopExts
		if c.noTopExts1(name) {
			facts.have |= isNoTopExts
		}
	}
	return facts.have&isNoTopExts != 0
}

func (c *Checker) noTopExts1(name string) bool {
	if len(c.userFuns[name]) > 0 || len(c.funImports[name]) > 0 || len(c.funsOf(c.pkg, name)) > 0 {
		return false
	}
	for _, p := range c.userStars {
		if len(c.funsOf(p, name)) > 0 {
			return false
		}
	}
	ext := c.u.ext
	if !ext.kotlin {
		return true
	}
	if c.defaultsNamed(name) != 0 {
		return false
	}
	for _, r := range c.starPkgs() {
		if ext.declaresNamed(r, name) {
			return false
		}
	}
	return true
}

// noAlias reports whether the simple name name is certainly no
// typealias's anywhere in the file: findClassifier finds none for it,
// whatever class encloses the code. Most names asked about are those of
// functions called on a receiver, x.name(), which may be the constructor
// of an inner class that a typealias stands for. It answers for the
// program by the names of all its typealiases, and for the class path
// as noTopExts does. It leaves the question to findClassifier where the
// lookups are recorded, which is where they are reported.
func (c *Checker) noAlias(name string) bool {
	if !c.u.scopesFixed || c.lateAlias || c.u.lookups != nil {
		return false
	}
	facts := c.nameFacts(name)
	if facts.have&factNoAlias == 0 {
		facts.have |= factNoAlias
		if c.noAlias1(name) {
			facts.have |= isNoAlias
		}
	}
	return facts.have&isNoAlias != 0
}

func (c *Checker) noAlias1(name string) bool {
	if _, ok := c.aliasImports[name]; ok || c.u.aliasNames[name] {
		return false
	}
	for _, owner := range c.starOwners {
		// import p.Owner.* of a class of the class path: its nested
		// typealiases.
		if owner.Ensure(); owner.Aliases[name] != nil {
			return false
		}
	}
	ext := c.u.ext
	if !ext.kotlin {
		return true
	}
	if c.defaultsNamed(name) != 0 {
		return false
	}
	for _, r := range c.starPkgs() {
		if ext.declaresNamed(r, name) {
			return false
		}
	}
	return true
}

// defaultsNamed returns the default imports' packages that declare a
// function, a property or a typealias named name: see
// classTable.defaultNamed.
func (c *Checker) defaultsNamed(name string) pkgSet {
	facts := c.nameFacts(name)
	if facts.have&factDefaults == 0 {
		facts.defaults, facts.have = c.u.ext.defaultNamed(facts.id), facts.have|factDefaults
	}
	return facts.defaults
}
