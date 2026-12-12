package check

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
)

// TestEagerLambdaTailErrorNames checks, as kotlinc 2.5.0 reports them
// with EagerLambdaAnalysis, the lambdas of overloaded calls that end with
// a generic call that can't be inferred on its own: their other results
// give it its type, whichever comes first.
func TestEagerLambdaTailErrorNames(t *testing.T) {
	ela := Options{Features: langfeat.Set(0).With(langfeat.EagerLambdaAnalysis, true)}
	cl := Options{Features: ela.Features.With(langfeat.CollectionLiterals, true)}
	for _, tc := range []struct {
		name, src string
		opts      Options
		want      []string
	}{
		{"a call after a return", `
fun test() {
    listOf(1, 2, 3).flatMap {
        if (it % 2 == 0) return@flatMap listOf(it)
        listOf()
    }
}
`, ela, nil},
		{"a call before a return", `
fun test() {
    listOf(1, 2, 3).flatMap {
        if (it % 2 == 0) return@flatMap listOf()
        listOf(it)
    }
}
`, ela, nil},
		{"a call alone", `
fun test() {
    listOf(1, 2, 3).flatMap { listOf() }
}
`, ela, []string{"3:CANNOT_INFER_PARAMETER_TYPE", "3:CANNOT_INFER_PARAMETER_TYPE"}},
		{"a call after a collection literal", `
fun test() {
    listOf(1, 2, 3).flatMap {
        if (it % 2 == 0) return@flatMap [it]
        listOf()
    }
    listOf(1, 2, 3).flatMap {
        if (it % 2 == 0) return@flatMap []
        sequenceOf(it)
    }
}
`, cl, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, tc.opts); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
