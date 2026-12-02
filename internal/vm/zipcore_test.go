package vm

import (
	"bytes"
	"compress/zlib"
	"io"
	"math/rand"
	"testing"
)

func zipTestData() []byte {
	r := rand.New(rand.NewSource(1))
	var b bytes.Buffer
	for b.Len() < 200000 {
		if r.Intn(3) == 0 {
			b.WriteByte(byte(r.Intn(256)))
		} else {
			b.WriteString("the quick brown fox ")
		}
	}
	return b.Bytes()
}

// inflateChunked feeds src to an inflater in chunks of in bytes and reads
// output in chunks of out bytes, as InflaterInputStream does.
func inflateChunked(t *testing.T, z *inflater, src []byte, in, out int) []byte {
	t.Helper()
	var res []byte
	buf := make([]byte, out)
	for i := 0; i < 1e7; i++ {
		n, err := z.inflate(buf)
		if err != nil {
			t.Fatal(err)
		}
		res = append(res, buf[:n]...)
		if z.finished() {
			return res
		}
		if n == 0 && z.needsInput() {
			if len(src) == 0 {
				t.Fatal("input ran out")
			}
			k := min(in, len(src))
			z.setInput(src[:k])
			src = src[k:]
		}
	}
	t.Fatal("no progress")
	return nil
}

func TestInflaterZlib(t *testing.T) {
	data := zipTestData()
	var c bytes.Buffer
	w := zlib.NewWriter(&c)
	w.Write(data)
	w.Close()
	comp := append(c.Bytes(), "trailing"...)
	for _, sz := range [][2]int{{1, 7}, {13, 512}, {512, 1}, {1 << 20, 1 << 20}} {
		z := newInflater(false)
		got := inflateChunked(t, z, comp, sz[0], sz[1])
		if !bytes.Equal(got, data) {
			t.Fatalf("chunks %v: output differs", sz)
		}
		if z.read != int64(c.Len()) || z.written != int64(len(data)) {
			t.Fatalf("chunks %v: read %d written %d", sz, z.read, z.written)
		}
		if string(z.in) != "trailing"[len("trailing")-len(z.in):] {
			t.Fatalf("chunks %v: remaining %q", sz, z.in)
		}
		z.end()
	}
}

func TestDeflaterRoundTrip(t *testing.T) {
	data := zipTestData()
	for _, nowrap := range []bool{false, true} {
		d := newDeflater(6, nowrap)
		var comp []byte
		buf := make([]byte, 100)
		for i := 0; i < len(data); i += 1000 {
			d.setInput(data[i:min(i+1000, len(data))])
			for !d.needsInput() {
				n := d.deflate(buf, 0)
				comp = append(comp, buf[:n]...)
			}
		}
		d.finishReq = true
		for !d.finished() {
			n := d.deflate(buf, 0)
			comp = append(comp, buf[:n]...)
		}
		if !nowrap {
			r, err := zlib.NewReader(bytes.NewReader(comp))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("zlib reader: %v", err)
			}
		}
		z := newInflater(nowrap)
		if got := inflateChunked(t, z, comp, 333, 4096); !bytes.Equal(got, data) {
			t.Fatalf("nowrap %v: round trip differs", nowrap)
		}
		z.end()
	}
}

func TestInflaterDictionary(t *testing.T) {
	dict := []byte("the quick brown fox ")
	data := zipTestData()[:5000]
	d := newDeflater(9, false)
	d.dict = dict
	d.setInput(data)
	d.finishReq = true
	var comp []byte
	buf := make([]byte, 4096)
	for !d.finished() {
		n := d.deflate(buf, 0)
		comp = append(comp, buf[:n]...)
	}
	z := newInflater(false)
	z.setInput(comp)
	if n, err := z.inflate(buf); n != 0 || err != nil || !z.needDict {
		t.Fatalf("want a dictionary request, got %d %v", n, err)
	}
	if z.setDictionary([]byte("wrong")) {
		t.Fatal("wrong dictionary accepted")
	}
	if !z.setDictionary(dict) {
		t.Fatal("dictionary refused")
	}
	if got := inflateChunked(t, z, nil, 1, 4096); !bytes.Equal(got, data) {
		t.Fatal("dictionary round trip differs")
	}
}

func TestInflaterBadHeader(t *testing.T) {
	z := newInflater(false)
	z.setInput([]byte{0x78, 0x00, 1, 2, 3})
	if _, err := z.inflate(make([]byte, 10)); err == nil || err.Error() != "incorrect header check" {
		t.Fatalf("got %v", err)
	}
}
