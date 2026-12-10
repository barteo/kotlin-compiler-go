package check

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
)

// TestCollectionLiteralShapeErrorNames checks, as kotlinc 2.5.0 reports
// them, the errors of collection literals whose class comes from what
// is around them: a builder's variable's declared bound.
func TestCollectionLiteralShapeErrorNames(t *testing.T) {
	cl := Options{Features: langfeat.Set(0).With(langfeat.CollectionLiterals, true)}
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"a builder's variable with a declared bound", `
interface Box<T> {
    var x: T
}
fun <Z : Set<Int>> buildBox(block: Box<Z>.() -> Unit): Box<Z> = TODO()
fun <Z : MutableCollection<Int>> buildBox2(block: Box<Z>.() -> Unit): Box<Z> = TODO()
fun test() {
    buildBox { x = [] }
    buildBox { x = ["!"] }
    buildBox { x = [42] }
    buildBox2 { x = [] }
    buildBox2 {
        x = mutableSetOf()
        x = []
    }
    buildBox2 {
        x = mutableSetOf()
        x = ["!"]
    }
}
`, []string{
			"11:CANNOT_INFER_PARAMETER_TYPE", "11:UNRESOLVED_COLLECTION_LITERAL",
			"18:ARGUMENT_TYPE_MISMATCH", "9:ARGUMENT_TYPE_MISMATCH",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, cl); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
