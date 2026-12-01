package krt

import (
	"bytes"
	"os"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
)

// TestClasses checks that every declared class builds and reads back.
func TestClasses(t *testing.T) {
	cs, err := Classes()
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) < 50 {
		t.Fatalf("only %d classes", len(cs))
	}
	for name, data := range cs {
		info, err := cf.Parse(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if info.Name != name {
			t.Errorf("%s: class file names %s", name, info.Name)
		}
	}
	info, _ := cf.Parse(cs["java/lang/String"])
	found := false
	for _, m := range info.Methods {
		if m.Name == "length" && m.Desc == "()I" && m.Access&cf.AccNative != 0 {
			found = true
		}
	}
	if !found {
		t.Error("String.length()I is not native")
	}
}

// TestArchive checks that classes.bin holds the class files of the
// declarations under java/ and javax/: go run ./tools/krtarchive updates it.
func TestArchive(t *testing.T) {
	built, err := Build(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(Archive(built), archive) {
		t.Fatal("classes.bin is out of date with the declarations: run go run ./tools/krtarchive")
	}
	back, err := ReadArchive(Archive(built))
	if err != nil {
		t.Fatal(err)
	}
	if len(back) != len(built) {
		t.Fatalf("read back %d classes of %d", len(back), len(built))
	}
	for n, b := range built {
		if !bytes.Equal(back[n], b) {
			t.Errorf("%s reads back different", n)
		}
	}
	if _, err := ReadArchive(archive[:len(archive)-1]); err == nil {
		t.Error("a truncated archive reads")
	}
}
