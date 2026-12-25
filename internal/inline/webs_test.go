package inline

import (
	"fmt"
	"testing"

	cf "github.com/barteo/kotlin-compiler-go/internal/classfile"
	"github.com/barteo/kotlin-compiler-go/internal/classpath"
)

// TestWebs checks the webs (see Web) of standard library functions: the
// values that a copy can keep as primitives where kotlinc's inliner does,
// and none where it doesn't.
func TestWebs(t *testing.T) {
	jar, err := classpath.FindStdlib()
	if err != nil {
		t.Skip(err)
	}
	cp, err := classpath.Open("", []string{jar})
	if err != nil {
		t.Fatal(err)
	}
	defer cp.Close()
	webs := func(class, name, desc string) string {
		t.Helper()
		data, err := cp.Bytes(class)
		if err != nil {
			t.Fatal(err)
		}
		read := func(name, desc string) (*cf.Method, error) { return cf.ReadMethod(data, name, desc) }
		m, err := read(name, desc)
		if err != nil {
			t.Fatal(err)
		}
		b, err := Analyze(m, read)
		if err != nil {
			t.Fatal(err)
		}
		s := ""
		for _, w := range b.Webs {
			s += fmt.Sprintf("slots %v params %v sources %d args %d compares %d unboxes %d returns %v stack %d\n",
				w.Slots, w.Params, len(w.Sources), len(w.Args), len(w.Compares), len(w.Unboxes), w.Returns, len(w.Stack))
		}
		return s
	}
	for _, c := range []struct{ class, name, desc, want string }{
		// The accumulator: initial, each lambda's result, and the result.
		{"kotlin/collections/ArraysKt___ArraysKt", "fold", "([ILjava/lang/Object;Lkotlin/jvm/functions/Function2;)Ljava/lang/Object;",
			"slots [1 4] params [1] sources 1 args 1 compares 0 unboxes 0 returns true stack 0\n"},
		// The maximum, which compareTo compares with each lambda's result.
		{"kotlin/collections/ArraysKt___ArraysKt", "maxOf", "([ILkotlin/jvm/functions/Function1;)Ljava/lang/Comparable;",
			"slots [2 5] params [] sources 2 args 0 compares 1 unboxes 0 returns true stack 0\n"},
		// The receiver, passed to the lambda, and the lambda's result.
		{"kotlin/StandardKt__StandardKt", "let", "(Ljava/lang/Object;Lkotlin/jvm/functions/Function1;)Ljava/lang/Object;",
			"slots [0] params [0] sources 0 args 1 compares 0 unboxes 0 returns false stack 0\n" +
				"slots [] params [] sources 1 args 0 compares 0 unboxes 0 returns true stack 0\n"},
		// The receiver, passed to the lambda and returned.
		{"kotlin/StandardKt__StandardKt", "also", "(Ljava/lang/Object;Lkotlin/jvm/functions/Function1;)Ljava/lang/Object;",
			"slots [0] params [0] sources 0 args 1 compares 0 unboxes 0 returns true stack 0\n"},
		// The lambda's results, where onSuccess's and onFailure's meet.
		{"kotlin/ResultKt", "fold", "(Ljava/lang/Object;Lkotlin/jvm/functions/Function1;Lkotlin/jvm/functions/Function1;)Ljava/lang/Object;",
			"slots [] params [] sources 2 args 0 compares 0 unboxes 0 returns true stack 1\n"},
	} {
		if got := webs(c.class, c.name, c.desc); got != c.want {
			t.Errorf("%s.%s%s:\n%s\nwant:\n%s", c.class, c.name, c.desc, got, c.want)
		}
	}
	// takeIf returns the receiver or null: its receiver stays boxed, as
	// kotlinc's does.
	if got := webs("kotlin/StandardKt__StandardKt", "takeIf", "(Ljava/lang/Object;Lkotlin/jvm/functions/Function1;)Ljava/lang/Object;"); got != "slots [] params [] sources 1 args 0 compares 0 unboxes 1 returns false stack 0\n" {
		t.Errorf("takeIf:\n%s", got)
	}
}
