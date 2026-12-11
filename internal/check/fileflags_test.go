package check

import (
	"strings"
	"testing"
)

// TestFileFlagChecks checks what the passes that skip a file by the
// parser's flags (syntax.File.NoVarMods, NoContract) still find in the
// files that the flags don't let them skip: a local variable's
// modifiers, in a string template too, and a contract called by a
// quoted, qualified name.
func TestFileFlagChecks(t *testing.T) {
	for _, tt := range []struct{ name, src, want string }{
		{"no code to check", `
class C { lateinit var s: String }
fun f(x: Int) = x + 1
`, ""},
		{"local variable modifiers", `
fun f() {
    open var z = 1
    val s = "${{ lateinit val q: String }}"
}
`, "3:WRONG_MODIFIER_TARGET 4:INAPPLICABLE_LATEINIT_MODIFIER"},
		{"quoted contract", `
import kotlin.contracts.ExperimentalContracts

@OptIn(ExperimentalContracts::class)
fun f(x: Any?) {
    kotlin.contracts.'contract' { returns() implies (x != null) }
}

fun g(x: String?, y: String?): Int {
    f(x)
    return x.length + y.length
}
`, "11:UNSAFE_CALL"},
		{"misplaced contract", `
import kotlin.contracts.*

@OptIn(ExperimentalContracts::class)
fun f(x: Any?) {
    println()
    contract { returns() implies (x != null) }
}
`, "7:CONTRACT_NOT_ALLOWED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.ReplaceAll(tt.src, "'", "`")
			if got := strings.Join(checkErrorNames(t, src), " "); got != tt.want {
				t.Errorf("got  %v\nwant %v", got, tt.want)
			}
		})
	}
}
