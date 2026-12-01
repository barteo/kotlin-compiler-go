package vm

import (
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"
)

// Object is a Java object or array.
type Object struct {
	class  *Class
	fields []Value // instance fields, by Field.slot
	// native is a Go payload: an array's elements ([]int32, []*Object,
	// ...), a String's chars ([]uint16), a Class's *Class, and the state
	// of the runtime library's classes, whose methods are natives.
	native any
	hash   atomic.Int32 // identity hash, once taken: 0 if not yet
	mon    atomic.Pointer[monitor]
}

// Class returns the object's class.
func (o *Object) Class() *Class { return o.class }

// Native returns the object's Go payload.
func (o *Object) Native() any { return o.native }

var nextHash atomic.Int32

// IdentityHash returns the object's identity hash code.
func (o *Object) IdentityHash() int32 {
	if h := o.hash.Load(); h != 0 {
		return h
	}
	h := nextHash.Add(0x61c88647) // spread, as Fibonacci hashing
	if h == 0 {
		h = 1
	}
	if o.hash.CompareAndSwap(0, h) {
		return h
	}
	return o.hash.Load()
}

// ArrayLength returns the length of an array.
func (o *Object) ArrayLength() int {
	switch a := o.native.(type) {
	case []*Object:
		return len(a)
	case []int32:
		return len(a)
	case []int8:
		return len(a)
	case []uint16:
		return len(a)
	case []int16:
		return len(a)
	case []int64:
		return len(a)
	case []float32:
		return len(a)
	case []float64:
		return len(a)
	case []bool:
		return len(a)
	}
	return 0
}

// monitor is an object's lock, for synchronized and wait/notify.
type monitor struct {
	mu      sync.Mutex
	cond    *sync.Cond
	owner   *Thread
	count   int
	waiters []chan struct{} // the wait set
}

func (o *Object) monitor() *monitor {
	if m := o.mon.Load(); m != nil {
		return m
	}
	m := &monitor{}
	m.cond = sync.NewCond(&m.mu)
	if o.mon.CompareAndSwap(nil, m) {
		return m
	}
	return o.mon.Load()
}

func (m *monitor) enter(t *Thread) {
	m.mu.Lock()
	for m.owner != nil && m.owner != t {
		m.cond.Wait()
	}
	m.owner = t
	m.count++
	m.mu.Unlock()
}

func (m *monitor) exit(t *Thread) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.owner != t {
		return false
	}
	m.count--
	if m.count == 0 {
		m.owner = nil
		m.cond.Broadcast()
	}
	return true
}

// NewString returns a new java.lang.String of a Go string.
func (vm *VM) NewString(s string) *Object {
	return &Object{class: vm.stringClass, native: toUTF16(s)}
}

// NewStringUTF16 returns a new java.lang.String of UTF-16 chars, which
// it keeps.
func (vm *VM) NewStringUTF16(chars []uint16) *Object {
	return &Object{class: vm.stringClass, native: chars}
}

func toUTF16(s string) []uint16 {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		cs := make([]uint16, len(s))
		for i := 0; i < len(s); i++ {
			cs[i] = uint16(s[i])
		}
		return cs
	}
	// Go strings from class files may hold surrogates encoded one by one
	// (CESU-8, as modified UTF-8 has them), which utf8 decodes as errors:
	// decode those by hand.
	cs := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 && i+2 < len(s) && s[i] == 0xED {
			cs = append(cs, uint16(s[i]&0x0F)<<12|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F))
			i += 3
			continue
		}
		if r >= 0x10000 {
			a, b := utf16.EncodeRune(r)
			cs = append(cs, uint16(a), uint16(b))
		} else {
			cs = append(cs, uint16(r))
		}
		i += n
	}
	return cs
}

// GoString returns the Go string of a java.lang.String, or "null".
func GoString(o *Object) string {
	if o == nil {
		return "null"
	}
	cs, _ := o.native.([]uint16)
	ascii := true
	for _, c := range cs {
		if c >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		b := make([]byte, len(cs))
		for i, c := range cs {
			b[i] = byte(c)
		}
		return string(b)
	}
	return string(utf16.Decode(cs))
}

// chars returns a java.lang.String's chars.
func chars(o *Object) []uint16 {
	cs, _ := o.native.([]uint16)
	return cs
}

// stringHash is String.hashCode.
func stringHash(cs []uint16) int32 {
	var h int32
	for _, c := range cs {
		h = 31*h + int32(c)
	}
	return h
}
