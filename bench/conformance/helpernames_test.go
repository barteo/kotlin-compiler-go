package main

import (
	"slices"
	"testing"
)

// The helpers' reserved names are left out of every test's errors, and
// UNDERSCORE_USAGE_WITHOUT_BACKTICKS out of those of a test with
// CHECK_TYPE, as the test infrastructure filters it out of all its files.
func TestDropHelperNames(t *testing.T) {
	usage := diag{file: "t.kt", line: 3, msg: underscoreUsage + " (`_`, `__`, `___`, ...)"}
	helper := diag{file: "helpers/checkType.kt", line: 1, msg: "names _, __, ___, ... are reserved in Kotlin"}
	other := diag{file: "t.kt", line: 4, msg: "unresolved reference: x"}
	ds := []diag{usage, helper, other}
	for _, c := range []struct {
		src  string
		want []diag
	}{
		{"// CHECK_TYPE\nfun f() {}\n", []diag{other}},
		{"// CHECK_TYPE_WITH_EXACT\nfun f() {}\n", []diag{usage, other}},
		{"fun f() {}\n", []diag{usage, other}},
	} {
		if got := dropHelperNames(readTestString(t, c.src), ds); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.src, got, c.want)
		}
	}
}
