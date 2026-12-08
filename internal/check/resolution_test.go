package check

import "testing"

// TestResolutionCases checks the warnings, and no errors, of valid code
// from Kotlin's diagnostics tests that kc rejected: when exhaustiveness,
// inference, reification and resolution of names.
func TestResolutionCases(t *testing.T) {
	for _, f := range []string{
		"testdata/inference_select.kt",
		"testdata/aliascompanion.kt",
		"testdata/packageargs.kt",
		"testdata/packageargs_error.kt",
		"testdata/aliasedlevel.kt",
		"testdata/lambdaresult_error.kt",
	} {
		t.Run(f, func(t *testing.T) {
			checkReference(t, f, Options{Warnings: true})
		})
	}
}
