package kaops

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/kcabi"
	"github.com/barteo/kotlin-compiler-go/internal/kcabi/wire"
)

// decoded is a file's facts as the JVM reads them.
type decoded struct {
	status uint64 // ka.FactStatus
	types  []dtype
	syms   map[uint64]dsym
	facts  map[uint64]dfact // by node
}

type dtype struct {
	name  string
	flags uint64
	args  []uint64
}

type dsym struct {
	kind uint64
	name string
	typ  uint64
	decl [2]uint64
}

type dfact struct {
	role, typ, sym uint64
	call           *dcall
	flags          uint64
	ret            [2]uint64
}

type dcall struct {
	name    string
	decl    [2]uint64
	params  []string
	mapping []int64
	ret     uint64
	targets []*dcall
}

func readElem(r *wire.Reader) [2]uint64 {
	f := r.Uint()
	if f == 0 {
		return [2]uint64{}
	}
	return [2]uint64{f, r.Uint()}
}

func readStrs(r *wire.Reader) []string {
	var out []string
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		out = append(out, r.String())
	}
	return out
}

func readCall(r *wire.Reader) *dcall {
	c := &dcall{name: r.String()}
	_ = r.String() // owner class id
	c.decl = readElem(r)
	r.Uint()    // cflags
	r.Uint()    // declared receiver
	r.Uint()    // receiver
	readElem(r) // implicit receiver
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		r.Uint()
		c.params = append(c.params, r.String())
		r.Uint()
	}
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		c.mapping = append(c.mapping, r.Int())
	}
	c.ret = r.Uint()
	r.Uint()    // declared return type
	r.Uint()    // type parameters
	readStrs(r) // type parameter names
	readStrs(r) // annotations
	readStrs(r) // owner annotations
	readStrs(r) // package annotations
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		c.targets = append(c.targets, readCall(r))
	}
	return c
}

func decode(t *testing.T, msg []byte) decoded {
	t.Helper()
	r := wire.NewReader(msg)
	d := decoded{syms: map[uint64]dsym{}, facts: map[uint64]dfact{}}
	d.status = r.Uint()
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		ty := dtype{name: r.String()}
		_ = r.String() // class id
		ty.flags = r.Uint()
		readElem(r)
		r.Uint() // projection
		for m := r.Uint(); m > 0 && r.Err() == nil; m-- {
			a := r.Uint()
			if int(a) >= len(d.types) {
				t.Fatalf("type argument %d refers forward", a)
			}
			ty.args = append(ty.args, a)
		}
		readStrs(r)
		d.types = append(d.types, ty)
	}
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		id := r.Uint()
		s := dsym{kind: r.Uint(), name: r.String()}
		_ = r.String()
		_ = r.String()
		s.typ = r.Uint()
		s.decl = readElem(r)
		readStrs(r)
		r.Uint()
		d.syms[id] = s
	}
	for n := r.Uint(); n > 0 && r.Err() == nil; n-- {
		node, mask := r.Uint(), r.Uint()
		var f dfact
		has := func(bit int) bool { return mask&(1<<bit) != 0 }
		if has(0) {
			f.role = r.Uint()
		}
		if has(1) {
			f.typ = r.Uint() + 1
		}
		if has(2) {
			f.sym = r.Uint()
		}
		if has(3) {
			f.call = readCall(r)
		}
		for bit := 4; bit <= 6; bit++ {
			if has(bit) {
				_ = r.String()
			}
		}
		if has(7) {
			r.Bool()
			_ = r.String()
			readStrs(r)
		}
		if has(8) {
			r.Bool()
		}
		if has(9) {
			for m := r.Uint(); m > 0 && r.Err() == nil; m-- {
				r.Uint()
			}
		}
		if has(10) {
			f.ret = readElem(r)
		}
		if has(11) {
			readElem(r)
		}
		if has(12) {
			readElem(r)
		}
		if has(13) {
			r.Uint()
		}
		for bit := 14; bit <= 15; bit++ {
			if has(bit) {
				for m := r.Uint(); m > 0 && r.Err() == nil; m-- {
					readCall(r)
				}
			}
		}
		if has(16) {
			_ = r.String()
		}
		if has(17) {
			f.flags = r.Uint()
		}
		d.facts[node] = f
	}
	if r.Err() != nil || r.Len() != 0 {
		t.Fatalf("decode: err %v, %d bytes left", r.Err(), r.Len())
	}
	return d
}

func TestFacts(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.kt")
	b := filepath.Join(dir, "b.kt")
	if err := os.WriteFile(a, []byte("package p\nfun f(x: Int): Int = g(x, 1)\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("package p\nfun g(a: Int, b: Int): Int {\n    return a\n}\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	var w wire.Writer
	w.String("")
	w.Bool(true) // no JDK
	w.String("m")
	w.Uint(1)
	w.Uint(0)    // no class path
	w.Uint(0)    // no friend paths
	w.Bool(true) // facts
	w.Uint(0)    // no opt-ins
	resp, err := kcabi.Call(OpKaOpen, w.Message())
	if err != nil {
		t.Fatal(err)
	}
	session := wire.NewReader(resp).Int()
	w = wire.Writer{}
	w.Int(session)
	w.Uint(2)
	w.String(a)
	w.String(b)
	w.Uint(0) // nothing kept
	resp, err = kcabi.Call(OpKaUpdate, w.Message())
	if err != nil {
		t.Fatal(err)
	}
	h := wire.NewReader(resp).Int()

	file := func(i uint64) decoded {
		var w wire.Writer
		w.Int(h)
		w.Uint(i)
		resp, err := kcabi.Call(OpKaFacts, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		return decode(t, resp)
	}
	da := file(0)
	var call *dcall
	for _, f := range da.facts {
		if f.call != nil && f.call.name == "p.g" {
			call = f.call
		}
	}
	if call == nil {
		t.Fatalf("no call of p.g in %+v", da.facts)
	}
	if call.decl[0] != 2 || len(call.params) != 2 || call.params[1] != "b" || len(call.mapping) != 2 || call.mapping[1] != 1 {
		t.Fatalf("call %+v", call)
	}
	if call.ret == 0 || da.types[call.ret-1].name != "kotlin.Int" {
		t.Fatalf("call returns %d", call.ret)
	}
	db := file(1)
	var ret bool
	for _, f := range db.facts {
		if f.ret[0] == 2 {
			ret = true
		}
	}
	if !ret {
		t.Fatal("no return target in b.kt")
	}

	for _, x := range []int64{h, session} {
		w = wire.Writer{}
		w.Int(x)
		if _, err := kcabi.Call(OpKaClose, w.Message()); err != nil {
			t.Fatal(err)
		}
	}
	w = wire.Writer{}
	w.Int(h)
	w.Uint(0)
	if _, err := kcabi.Call(OpKaFacts, w.Message()); err == nil {
		t.Fatal("facts of a closed model")
	}
}

// TestFactsWithErrors checks that errors in the sources don't stop the
// facts: a file without errors has all of its own, one with errors the
// checker found has those of what kc resolved, and one with a syntax
// error none, as package analysis has. A session without facts has none.
func TestFactsWithErrors(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i, src := range []string{
		"package p\nfun g(): Int = 2\n",
		"package p\nfun f(): Int = g()\nfun h(): Int = nope()\n",
		"package p\nfun k(: Int = 3\n",
	} {
		path := filepath.Join(dir, string(rune('a'+i))+".kt")
		if err := os.WriteFile(path, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	for _, withFacts := range []bool{false, true} {
		var w wire.Writer
		w.String("")
		w.Bool(true)
		w.String("m")
		w.Uint(1)
		w.Uint(0)
		w.Uint(0)
		w.Bool(withFacts)
		w.Uint(0)
		resp, err := kcabi.Call(OpKaOpen, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		session := wire.NewReader(resp).Int()
		w = wire.Writer{}
		w.Int(session)
		w.Uint(uint64(len(paths)))
		for _, p := range paths {
			w.String(p)
		}
		w.Uint(0)
		resp, err = kcabi.Call(OpKaUpdate, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		model := wire.NewReader(resp).Int()
		var ds []decoded
		for i := range paths {
			w = wire.Writer{}
			w.Int(model)
			w.Uint(uint64(i))
			resp, err = kcabi.Call(OpKaFacts, w.Message())
			if err != nil {
				t.Fatal(err)
			}
			ds = append(ds, decode(t, resp))
		}
		if !withFacts {
			for i, d := range ds {
				if d.status != 0 || len(d.facts) != 0 {
					t.Errorf("no facts: file %d has status %d and %d facts", i, d.status, len(d.facts))
				}
			}
		} else {
			for i, want := range []uint64{1, 2, 0} {
				if ds[i].status != want {
					t.Errorf("file %d: status %d, want %d", i, ds[i].status, want)
				}
			}
			if len(ds[0].facts) == 0 {
				t.Error("a.kt has no facts")
			}
			if len(ds[2].facts) != 0 {
				t.Errorf("c.kt, with a syntax error, has %d facts", len(ds[2].facts))
			}
			// b.kt's call of g, next to the unresolved nope(), resolves to
			// a.kt's g.
			var call *dcall
			for _, f := range ds[1].facts {
				if f.call != nil && f.call.name == "p.g" {
					call = f.call
				}
			}
			if call == nil || call.decl[0] != 1 {
				t.Errorf("b.kt's call of g: %+v", call)
			}
			// nope() is unresolved (flag 256), of an error type (128).
			unresolved := 0
			for _, f := range ds[1].facts {
				if f.flags&256 != 0 {
					unresolved++
					if f.typ == 0 || ds[1].types[f.typ-1].flags&128 == 0 || f.sym != 0 {
						t.Errorf("unresolved fact %+v", f)
					}
				}
			}
			if unresolved != 2 {
				t.Errorf("%d unresolved facts in b.kt, want nope and nope()", unresolved)
			}
		}
		for _, x := range []int64{model, session} {
			w = wire.Writer{}
			w.Int(x)
			if _, err := kcabi.Call(OpKaClose, w.Message()); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// TestOpenFragments checks OpKaOpen's fragments: given them, a call in
// common code of a member of an expect class calls the expect member, and
// without them the actual one.
func TestOpenFragments(t *testing.T) {
	dir := t.TempDir()
	common, jvm := filepath.Join(dir, "common"), filepath.Join(dir, "jvm")
	a, b := filepath.Join(common, "a.kt"), filepath.Join(jvm, "b.kt")
	for p, text := range map[string]string{
		a: "package p\nexpect class Box() {\n    fun size(): Int\n}\nfun f(): Int = Box().size()\n",
		b: "package p\nactual class Box actual constructor() {\n    actual fun size(): Int = 0\n}\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, fragments := range []bool{false, true} {
		var w wire.Writer
		w.String("")
		w.Bool(true) // no JDK
		w.String("m")
		w.Uint(1)
		w.Uint(0)    // no class path
		w.Uint(0)    // no friend paths
		w.Bool(true) // facts
		w.Uint(0)    // no opt-ins
		w.String("") // JVM target
		w.String("") // explicit API mode
		if fragments {
			w.Uint(2)
			w.String("common")
			w.Uint(1)
			w.String(common)
			w.Uint(0)
			w.String("jvm")
			w.Uint(1)
			w.String(jvm)
			w.Uint(1)
			w.String("common")
		} else {
			w.Uint(0)
		}
		resp, err := kcabi.Call(OpKaOpen, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		session := wire.NewReader(resp).Int()
		w = wire.Writer{}
		w.Int(session)
		w.Uint(2)
		w.String(a)
		w.String(b)
		w.Uint(0) // nothing kept
		resp, err = kcabi.Call(OpKaUpdate, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		h := wire.NewReader(resp).Int()
		w = wire.Writer{}
		w.Int(h)
		w.Uint(0)
		resp, err = kcabi.Call(OpKaFacts, w.Message())
		if err != nil {
			t.Fatal(err)
		}
		var call *dcall
		for _, f := range decode(t, resp).facts {
			if f.call != nil && f.call.name == "p.Box.size" {
				call = f.call
			}
		}
		// The declaring file, 1-based: the expect member's is the first.
		want := uint64(2)
		if fragments {
			want = 1
		}
		if call == nil || call.decl[0] != want {
			t.Errorf("fragments %v: call %+v, want it declared in file %d", fragments, call, want)
		}
		for _, x := range []int64{h, session} {
			w = wire.Writer{}
			w.Int(x)
			if _, err := kcabi.Call(OpKaClose, w.Message()); err != nil {
				t.Fatal(err)
			}
		}
	}
}
