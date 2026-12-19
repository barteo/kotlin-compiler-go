package check

import (
	"slices"
	"strings"
	"testing"
)

// TestOverrideErrorNames checks, as kotlinc 2.5.0 reports them, the
// errors of overrides whose modifiers conflict.
func TestOverrideErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		// A private override is INCOMPATIBLE_MODIFIERS, but still
		// overrides, weakening the access of what it overrides
		// (kt151.kt).
		{"a private override", `
open class C {
    internal open fun foo() {}
}
interface T {
    fun foo() {}
}
class F : C(), T {
    private override fun foo() {}
}
`, []string{
			"9:INCOMPATIBLE_MODIFIERS", "9:INCOMPATIBLE_MODIFIERS",
			"9:CANNOT_WEAKEN_ACCESS_PRIVILEGE", "9:CANNOT_WEAKEN_ACCESS_PRIVILEGE",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := slices.Sorted(slices.Values(tc.want))
			if got := checkErrorNames(t, tc.src); strings.Join(got, " ") != strings.Join(want, " ") {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}
