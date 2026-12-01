package krt

import (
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
