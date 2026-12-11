package classfile

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// modelPool is a constant pool that finds its constants by reading all
// of them: what Pool must agree with, index for index and byte for byte.
type modelPool struct {
	buf   []byte
	keys  []string // a constant's tag and contents, by index; "" for no constant
	count uint16
}

func (m *modelPool) add(entry []byte, slots uint16) uint16 {
	if m.count == 0 {
		m.count, m.keys = 1, []string{""}
	}
	if i := slices.Index(m.keys, string(entry)); i > 0 {
		return uint16(i)
	}
	i := m.count
	m.buf = append(m.buf, entry...)
	m.keys = append(m.keys, string(entry))
	for range slots - 1 {
		m.keys = append(m.keys, "")
	}
	m.count += slots
	return i
}

func (m *modelPool) utf8(s string) uint16 {
	e := modifiedUTF8(s)
	return m.add(append(u2([]byte{tagUtf8}, uint16(len(e))), e...), 1)
}
func (m *modelPool) class(s string) uint16          { return m.add(u2([]byte{tagClass}, m.utf8(s)), 1) }
func (m *modelPool) str(s string) uint16            { return m.add(u2([]byte{tagString}, m.utf8(s)), 1) }
func (m *modelPool) word(tag byte, v uint32) uint16 { return m.add(u4([]byte{tag}, v), 1) }
func (m *modelPool) long(tag byte, v uint64) uint16 {
	return m.add(binary.BigEndian.AppendUint64([]byte{tag}, v), 2)
}
func (m *modelPool) nat(name, desc string) uint16 {
	n, d := m.utf8(name), m.utf8(desc)
	return m.add(u2(u2([]byte{tagNameAndType}, n), d), 1)
}
func (m *modelPool) ref(tag byte, owner, name, desc string) uint16 {
	c, nt := m.class(owner), m.nat(name, desc)
	return m.add(u2(u2([]byte{tag}, c), nt), 1)
}

// poolOp adds one constant, chosen by r, to a pool and to its model, and
// reports whether they gave it the same index.
func poolOp(r *rand.Rand, words []string, p *Pool, m *modelPool) (string, bool) {
	// A word, as the same string or as an equal one somewhere else.
	word := func() string {
		s := words[r.Intn(len(words))]
		if r.Intn(3) == 0 {
			return strings.Clone(s)
		}
		return s
	}
	switch op := r.Intn(11); op {
	case 0, 1:
		s := word()
		return "Utf8 " + s, p.Utf8(s) == m.utf8(s)
	case 2:
		s := word()
		return "Class " + s, p.Class(s) == m.class(s)
	case 3:
		s := word()
		return "String " + s, p.String(s) == m.str(s)
	case 4:
		v := int32(r.Intn(40) - 20)
		return fmt.Sprint("Int ", v), p.Int(v) == m.word(tagInteger, uint32(v))
	case 5:
		v := float32(r.Intn(40)) / 4
		return fmt.Sprint("Float ", v), p.Float(v) == m.word(tagFloat, math.Float32bits(v))
	case 6:
		v := int64(r.Intn(40)) << 30
		return fmt.Sprint("Long ", v), p.Long(v) == m.long(tagLong, uint64(v))
	case 7:
		v := float64(r.Intn(40)) / 8
		return fmt.Sprint("Double ", v), p.Double(v) == m.long(tagDouble, math.Float64bits(v))
	case 8:
		n, d := word(), word()
		return "NameAndType " + n + " " + d, p.NameAndType(n, d) == m.nat(n, d)
	default:
		tag := []byte{tagFieldref, tagMethodref, tagInterfaceMethodref}[r.Intn(3)]
		o, n, d := word(), word(), word()
		var i uint16
		switch tag {
		case tagFieldref:
			i = p.Field(o, n, d)
		case tagMethodref:
			i = p.Method(o, n, d)
		default:
			i = p.InterfaceMethod(o, n, d)
		}
		return fmt.Sprintf("ref %d %s %s %s", tag, o, n, d), i == m.ref(tag, o, n, d)
	}
}

func poolWords(n int) []string {
	words := []string{"", "a", "java/lang/Object", "<init>", "()V", "p/A$B", "Lp/A<TT;>.B;", "nul\x00", "żółw", "😀", "\xff"}
	for i := len(words); i < n; i++ {
		words = append(words, fmt.Sprintf("w%d/%d", i%7, i))
	}
	return words
}

// TestPool checks the constants of pools of a few and of many strings
// against a model that has no tables: each constant's index, and the
// pool's bytes. The pools follow one another, so each has the tables
// that the one before gave back, and each is written and then given
// more constants, which it must find among those it wrote.
func TestPool(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for round, size := range []int{20, 3000, 40, 700, 20} {
		words := poolWords(size)
		c := NewClass(AccPublic, fmt.Sprintf("p/C%d", round), "java/lang/Object")
		m := &modelPool{}
		check := func(ops int) {
			t.Helper()
			for range ops {
				if what, ok := poolOp(r, words, &c.Pool, m); !ok {
					t.Fatalf("round %d: %s: the pool and its model give different indexes", round, what)
				}
			}
		}
		check(6 * size)
		// What Bytes adds, to the model too.
		m.class(c.Name)
		m.class(c.Super)
		data := c.Bytes()
		if c.t != nil || c.utf8 != nil {
			t.Errorf("round %d: the pool kept its tables", round)
		}
		at := 10
		if got := data[at : at+len(m.buf)]; !bytes.Equal(got, m.buf) {
			t.Fatalf("round %d: the class file's pool isn't the model's", round)
		}
		if got := binary.BigEndian.Uint16(data[8:]); got != m.count {
			t.Errorf("round %d: constant_pool_count %d, want %d", round, got, m.count)
		}
		if again := c.Bytes(); !bytes.Equal(again, data) {
			t.Errorf("round %d: Bytes gives other bytes the second time", round)
		}
		// More constants, old and new, for the written pool.
		words = append(words, fmt.Sprintf("late%d", round), "late/$")
		check(2 * size)
		data = c.Bytes()
		if got := data[at : at+len(m.buf)]; !bytes.Equal(got, m.buf) {
			t.Fatalf("round %d: the pool isn't the model's after more constants", round)
		}
		if _, err := Parse(data); err != nil {
			t.Errorf("round %d: %v", round, err)
		}
	}
}

// TestCopyConst checks that a facade copies a part's constants of each
// kind from its pool, before and after the part is written.
func TestCopyConst(t *testing.T) {
	part := NewClass(AccPublic, "p/Part", "java/lang/Object")
	part.Utf8("some other constant")
	consts := []uint16{
		part.Int(-7), part.Float(1.5), part.Long(1 << 40), part.Double(-2.25),
		part.String("plain"), part.String("żółw \x00 😀"), part.Int(0), part.String(""),
	}
	for _, written := range []bool{false, true} {
		if written {
			part.Bytes()
		}
		var to, want Pool
		for _, i := range consts {
			to.copyConst(&part.Pool, i)
		}
		want.Int(-7)
		want.Float(1.5)
		want.Long(1 << 40)
		want.Double(-2.25)
		want.String("plain")
		want.String("żółw \x00 😀")
		want.Int(0)
		want.String("")
		if !bytes.Equal(to.buf, want.buf) {
			t.Errorf("written %v: the copied constants are\n%q, want\n%q", written, to.buf, want.buf)
		}
	}
}

// TestScanUtf8 checks scanUtf8 against the definitions of what it
// reports, for strings of every length around its eight-byte steps.
func TestScanUtf8(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	alphabet := []byte{'a', 'L', ';', '/', '$', '>', '.', '<', 0, 0x80, 0xC3, 0xFF, '#', '%', '=', '?'}
	for n := range 60 {
		for range 400 {
			b := make([]byte, n)
			for i := range b {
				if r.Intn(4) == 0 {
					b[i] = alphabet[r.Intn(len(alphabet))]
				} else {
					b[i] = 'a' + byte(r.Intn(26))
				}
			}
			s := string(b)
			plain, nests := scanUtf8(s)
			ascii := !slices.ContainsFunc(b, func(c byte) bool { return c == 0 || c >= 0x80 })
			if plain != ascii || plain && string(modifiedUTF8(s)) != s {
				t.Fatalf("scanUtf8(%q): plain %v, want %v", s, plain, ascii)
			}
			if want := strings.Contains(s, "$") || strings.Contains(s, ">."); nests != want {
				t.Fatalf("scanUtf8(%q): nests %v, want %v", s, nests, want)
			}
		}
	}
}

// TestInnerClassesOfConstants checks that Bytes lists the nested classes
// that the class file's constants name, in each place a class file
// names a class, and no others.
func TestInnerClassesOfConstants(t *testing.T) {
	nested := map[string]bool{
		"p/A$B": true, "p/A$B$C": true, "p/D$E": true, "p/F$G": true, "p/H$I": true, "p/J$K": true, "p/L$M": true,
		"p/Unused$N": true,
	}
	c := NewClass(AccPublic, "p/Host", "java/lang/Object")
	c.Nested = func(name string) (InnerClassEntry, bool) {
		if !nested[name] {
			return InnerClassEntry{}, false
		}
		i := strings.LastIndexByte(name, '$')
		return InnerClassEntry{Inner: name, Outer: name[:i], Simple: name[i+1:], Access: AccPublic}, true
	}
	c.Class("p/A$B$C")                                 // a class, and the class it is nested in
	c.AddField(AccPublic, "f", "Lp/D$E;")              // a descriptor
	c.AddAbstractMethod(AccPublic, "m", "([Lp/F$G;)V") // an array's element, in a method's
	c.Utf8("Lp/H<TT;>.I;")                             // a generic signature's Outer<...>.Inner
	c.Class("[Lp/J$K;")                                // an array class
	c.String("Lp/L$M;")                                // a string constant reads as a descriptor too
	c.Utf8("p/Top$Level")                              // a name with a $ that no nested class has
	c.Utf8("Lp/Plain;")
	d, err := ParseDetails(c.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range d.InnerClasses {
		got = append(got, e.Inner)
	}
	want := []string{"p/A$B", "p/A$B$C", "p/D$E", "p/F$G", "p/H$I", "p/J$K", "p/L$M"}
	if !slices.Equal(got, want) {
		t.Errorf("InnerClasses %v, want %v", got, want)
	}
}

func BenchmarkPool(b *testing.B) {
	words := poolWords(200)
	for b.Loop() {
		c := NewClass(AccPublic, "p/C", "java/lang/Object")
		for i := range 600 {
			c.Method(words[i%200], words[(i*7)%200], words[(i*13)%200])
		}
		c.Bytes()
	}
}

// TestPoolSameString checks the lookup by a string's address: strings
// that start at one address and differ in length are different
// constants, and equal strings at different addresses are one.
func TestPoolSameString(t *testing.T) {
	var p Pool
	whole := "kotlinx/coroutines/channels/BufferedChannel"
	index := map[string]uint16{}
	for range 3 {
		for n := 0; n <= len(whole); n++ {
			s := whole[:n]
			i := p.Utf8(s)
			if j, ok := index[s]; ok && j != i {
				t.Fatalf("Utf8(%q) = %d, then %d", s, j, i)
			}
			index[s] = i
			if j := p.Utf8(strings.Clone(s)); j != i {
				t.Fatalf("Utf8(%q) = %d, and %d for an equal string", s, i, j)
			}
		}
	}
	if len(index) != len(whole)+1 || int(p.count) != len(whole)+2 {
		t.Fatalf("%d constants for %d strings", p.count-1, len(index))
	}
}

// TestPoolLarge checks a class with more constants than the tables are
// kept for, and the class that gets the tables after it.
func TestPoolLarge(t *testing.T) {
	for _, n := range []int{keepConsts + keepConsts/4, 10} {
		c := NewClass(AccPublic, "p/C", "java/lang/Object")
		var m modelPool
		for i := range n {
			s := fmt.Sprint("name", i)
			if a, b := c.Utf8(s), m.utf8(s); a != b {
				t.Fatalf("Utf8(%q) = %d, want %d", s, a, b)
			}
			if a, b := c.Field("p/C", s, "I"), m.ref(tagFieldref, "p/C", s, "I"); a != b {
				t.Fatalf("Field(%q) = %d, want %d", s, a, b)
			}
			if a, b := c.Int(int32(i)), m.word(tagInteger, uint32(i)); a != b {
				t.Fatalf("Int(%d) = %d, want %d", i, a, b)
			}
		}
		want := slices.Clone(m.buf)
		if !bytes.Equal(c.buf, want) {
			t.Fatalf("%d names: the pool differs from the model's", n)
		}
		if _, err := Parse(c.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
}
