package check

import (
	"slices"
	"testing"
)

// TestDynamicReceiver checks an extension on Kotlin/JS's dynamic type,
// which kotlinc reports on the JVM, and the calls in it, which K2 resolves
// against the dynamic receiver
// (tests/dynamicTypes/withInvisibleSynthesized.kt).
func TestDynamicReceiver(t *testing.T) {
	got := checkErrorNames(t, `open class C {
    private fun sam(s: Runnable?) {}
}

class K : C() {
    fun dynamic.test() {
        sam(null)
        sam(
            name = null,
            name = null
        )
    }

    fun test() {
        sam(null)
    }
}

val dynamic.p: Int get() = 1
`)
	want := []string{
		"10:ARGUMENT_PASSED_TWICE",
		"15:INVISIBLE_REFERENCE",
		"19:DYNAMIC_RECEIVER_NOT_ALLOWED",
		"19:UNSUPPORTED",
		"6:DYNAMIC_RECEIVER_NOT_ALLOWED",
		"6:UNSUPPORTED",
		"8:NONE_APPLICABLE",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestDynamicValue checks calls and reads on a value of Kotlin/JS's
// dynamic type, whose members K2 finds in its dynamic scope, one of every
// name, as kotlinc 2.5.0 reports them on the JVM: the type, the arguments
// alone, and the increment of a dynamic member, or a dynamic variable's
// postfix one.
func TestDynamicValue(t *testing.T) {
	got := checkErrorNames(t, `fun use(d: dynamic) = d.f(undefinedName)
fun use2(d: dynamic) = d.g(1).h("").p
fun use3(d: dynamic) = d?.f { it.x }
fun use4(d: dynamic) = d.zzq(1, a = 2, a = 3)
fun use5(d: dynamic) { d.p = 1; d.q += 1; d[0] = 1; d[0]++ }
fun use6(d: dynamic) { d.r++ }
fun use7(d: dynamic) { var x = d; --x }
fun use8(d: dynamic) { var x = d; x-- }
fun use9(d: dynamic) = --d.r
`)
	want := []string{
		"1:UNRESOLVED_REFERENCE",
		"1:UNSUPPORTED",
		"2:UNSUPPORTED",
		"3:UNRESOLVED_REFERENCE",
		"3:UNSUPPORTED",
		"4:ARGUMENT_PASSED_TWICE",
		"4:NONE_APPLICABLE",
		"4:UNSUPPORTED",
		"5:UNSUPPORTED",
		"6:UNSUPPORTED",
		"6:UNSUPPORTED",
		"7:UNSUPPORTED",
		"8:UNSUPPORTED",
		"8:UNSUPPORTED",
		"9:UNSUPPORTED",
		"9:UNSUPPORTED",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
