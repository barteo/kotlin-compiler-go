package check

import (
	"strings"
	"testing"
)

// TestCallNamesErrorNames checks the names of errors of calls, overload
// resolution, callable references and SAM conversions as kotlinc 2.5.0
// reports them.
func TestCallNamesErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"property reference for a KProperty it isn't", `
import kotlin.reflect.*
class B { val one: Int = 1; val three: Int = 3; fun four() = 1; val four: Int = 4 }
val String.one: Int get() = 1
val <T> T.three: Int get() = 1
fun B.four(x: Int) = 1
val top: Int = 1
fun top(): Int = 1
val top2: Int = 1
fun p0(property: KProperty0<Int>) = 1
fun s0(property: KProperty0<String>) = 1
fun t1() = p0(B::one)
fun t2() = p0(B::three)
fun t3() = p0(B::four)
fun t4(b: B) = s0(b::three)
fun t5() = s0(::top)
fun t6() = s0(::top2)
fun t7(): KProperty0<Int> = B::three
`, []string{"12:INAPPLICABLE_CANDIDATE", "13:NONE_APPLICABLE", "14:NONE_APPLICABLE", "15:NONE_APPLICABLE", "16:NONE_APPLICABLE", "17:INAPPLICABLE_CANDIDATE", "18:RETURN_TYPE_MISMATCH"}},
		{"property reference for a generic KProperty it isn't", `
import kotlin.reflect.*
object A
class B { val one: Int = 1; val three: Int = 3 }
val <T> T.three: Int get() = 1
val <K> K.key get() : A = property0(Map.Entry<K, *>::key)
fun <T> property0(property: KProperty0<T>) = A
fun <T> withValue(property: KProperty0<T>, x: T) = A
fun <T> property1(property: KProperty1<String, T>) = A
fun t1() = property0(B::one)
fun t2() = property0(B::three)
fun t3() = withValue(B::one, 1)
fun t4() = property1(B::one)
fun t5() = property1(String::length)
`, []string{
			"10:CANNOT_INFER_PARAMETER_TYPE", "10:INAPPLICABLE_CANDIDATE",
			"11:CANNOT_INFER_PARAMETER_TYPE", "11:NONE_APPLICABLE",
			"12:INAPPLICABLE_CANDIDATE",
			"13:CANNOT_INFER_PARAMETER_TYPE", "13:INAPPLICABLE_CANDIDATE",
			"6:CANNOT_INFER_PARAMETER_TYPE", "6:NONE_APPLICABLE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNames(t, tc.src); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
