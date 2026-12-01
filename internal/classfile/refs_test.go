package classfile

import (
	"slices"
	"testing"
)

func TestRefs(t *testing.T) {
	c := NewClass(AccPublic|AccSuper, "p/A", "java/lang/Object")
	c.Method("java/util/List", "size", "()I")
	c.InterfaceMethod("java/util/Map", "get", "(Ljava/lang/Object;)Ljava/lang/Object;")
	c.Field("java/lang/System", "out", "Ljava/io/PrintStream;")
	c.Class("[Ljava/lang/String;")
	self, refs, err := Refs(c.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if self != "p/A" {
		t.Errorf("class %q, want p/A", self)
	}
	for _, want := range []Ref{
		{Kind: 'C', Owner: "p/A"},
		{Kind: 'C', Owner: "java/lang/Object"},
		{Kind: 'M', Owner: "java/util/List", Name: "size", Desc: "()I"},
		{Kind: 'M', Owner: "java/util/Map", Name: "get", Desc: "(Ljava/lang/Object;)Ljava/lang/Object;"},
		{Kind: 'F', Owner: "java/lang/System", Name: "out", Desc: "Ljava/io/PrintStream;"},
	} {
		if !slices.Contains(refs, want) {
			t.Errorf("no %+v in %+v", want, refs)
		}
	}
	for _, r := range refs {
		if r.Owner[0] == '[' {
			t.Errorf("array class %s listed", r.Owner)
		}
	}
}
