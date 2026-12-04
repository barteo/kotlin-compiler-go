package classfile

import (
	"strings"
	"testing"
)

// kotlincSMAP is the SMAP kotlinc 2.5 writes for p/MainKt of
//
//	Main.kt (18 lines): forEach on line 10, a same-file inline function
//	twice on line 13, which invokes its lambda twice, and on line 16 a
//	let whose lambda calls inline function other of Other.kt
//
// The lines it maps are in the order kc maps them too.
const kotlincSMAP = `SMAP
Main.kt
Kotlin
*S Kotlin
*F
+ 1 Main.kt
p/MainKt
+ 2 _Collections.kt
kotlin/collections/CollectionsKt___CollectionsKt
+ 3 fake.kt
kotlin/jvm/internal/FakeKt
+ 4 Other.kt
p/OtherKt
*L
1#1,19:1
4#1,3:22
2203#2,2:20
1#3:25
4#4,2:26
*S KotlinDebug
*F
+ 1 Main.kt
p/MainKt
*L
13#1:22,3
10#1:20,2
16#1:26,2
*E
`

func TestSMAPMap(t *testing.T) {
	s := NewSMAP("Main.kt", "p/MainKt", 19)
	main := SMAPFile{"Main.kt", "p/MainKt"}
	coll := SMAPFile{"_Collections.kt", "kotlin/collections/CollectionsKt___CollectionsKt"}
	fake := SMAPFile{FakeFile, FakePath}
	other := SMAPFile{"Other.kt", "p/OtherKt"}
	steps := []struct {
		f          SMAPFile
		line, call int
		want       int
	}{
		{coll, 2203, 10, 20},
		{coll, 2203, 10, 20},
		{coll, 2204, 10, 21},
		{main, 4, 13, 22},
		{main, 5, 13, 23},
		{main, 4, 13, 22},
		{main, 5, 13, 23},
		{main, 6, 13, 24},
		{fake, 1, 0, 25},
		{other, 4, 16, 26},
		{other, 5, 16, 27},
	}
	for _, st := range steps {
		if got := s.Map(st.f, st.line, st.call); got != st.want {
			t.Errorf("Map(%s, %d, %d) = %d, want %d", st.f.Name, st.line, st.call, got, st.want)
		}
	}
	if got := s.String(); got != kotlincSMAP {
		t.Errorf("String:\n%s\nwant:\n%s", got, kotlincSMAP)
	}
}

func TestSMAPReuse(t *testing.T) {
	// A range is reused for its file's lines it covers, and the class's
	// last one extended by up to 10 lines; another call gets its own.
	s := NewSMAP("A.kt", "AKt", 9)
	f := SMAPFile{"B.kt", "BKt"}
	for _, st := range []struct{ line, call, want int }{
		{1751, 6, 10},
		{1826, 6, 11},
		{1828, 6, 13}, // extends the last range by 2
		{1751, 6, 10}, // the first range of the file
		{1840, 6, 14}, // too far from the last: a new range
		{1826, 7, 15}, // another call
	} {
		if got := s.Map(f, st.line, st.call); got != st.want {
			t.Errorf("Map(%d, %d) = %d, want %d", st.line, st.call, got, st.want)
		}
	}
}

func TestParseSMAP(t *testing.T) {
	s, err := ParseSMAP(kotlincSMAP)
	if err != nil {
		t.Fatal(err)
	}
	if s.Lines() != 19 || len(s.Files) != 4 || len(s.Ranges) != 5 {
		t.Fatalf("parsed %d lines, %d files, %d ranges", s.Lines(), len(s.Files), len(s.Ranges))
	}
	for _, c := range []struct {
		out        int
		file       string
		line, call int
	}{
		{3, "Main.kt", 3, 0},
		{21, "_Collections.kt", 2204, 10},
		{24, "Main.kt", 6, 13},
		{25, FakeFile, 1, 0},
		{27, "Other.kt", 5, 16},
	} {
		f, l := s.Resolve(c.out)
		if f.Name != c.file || l != c.line {
			t.Errorf("Resolve(%d) = %s:%d, want %s:%d", c.out, f.Name, l, c.file, c.line)
		}
	}
	if got := s.String(); got != kotlincSMAP {
		t.Errorf("round trip:\n%s\nwant:\n%s", got, kotlincSMAP)
	}
}

func TestSMAPAttribute(t *testing.T) {
	c := NewClass(AccPublic, "p/MainKt", "java/lang/Object")
	c.SourceFile = "Main.kt"
	c.SMAP = NewSMAP("Main.kt", "p/MainKt", 19)
	c.SMAP.Map(SMAPFile{"Other.kt", "p/OtherKt"}, 4, 16)
	b := c.Bytes()
	r, err := NewMethodReader(b)
	if err != nil {
		t.Fatal(err)
	}
	if r.source != "Main.kt" || r.debug == nil || r.debug.text != c.SMAP.String() {
		t.Fatalf("read SourceFile %q, SourceDebugExtension %v", r.source, r.debug)
	}
	if !strings.Contains(string(b), "Lkotlin/jvm/internal/SourceDebugExtension;") {
		t.Error("no @SourceDebugExtension annotation")
	}
}

func TestSMAPChunks(t *testing.T) {
	s := strings.Repeat("é", 40000) // 80000 bytes
	chunks := smapChunks(s)
	if len(chunks) != 2 || strings.Join(chunks, "") != s || len(chunks[0]) > 65535 || len(chunks[0])%2 != 0 {
		t.Errorf("chunks of %d bytes: %d", len(s), len(chunks))
	}
}
