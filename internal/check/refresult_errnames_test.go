package check

import (
	"strings"
	"testing"

	"github.com/barteo/kotlin-compiler-go/internal/langfeat"
)

// TestRefResultErrorNames checks the errors of callable references to
// overloads that only their expected type's result tells apart, as
// kotlinc 2.5.0 reports them: Z::d for a () -> Int is X.d of X.d(): Int
// and Y.d(): Long, Z being both an X and a Y, also as an element of a
// collection literal passed to overloads.
func TestRefResultErrorNames(t *testing.T) {
	cl := Options{Features: langfeat.Set(0).With(langfeat.CollectionLiterals, true)}
	for _, tc := range []struct {
		name, src string
		opts      Options
		want      []string
	}{
		{"expected type", `
interface X
interface Y
object Z : X, Y
fun X.d(): Int = 0
fun Y.d(): Long = 0
fun h(x: List<() -> Int>) { }
fun test() {
    val f: () -> Int = Z::d
    val g: List<() -> Long> = listOf(Z::d)
    h(listOf(Z::d))
    val s: () -> String = Z::d
}
`, Options{}, []string{"12:NONE_APPLICABLE"}},
		{"collection literal elements", `
interface X
interface Y
object Z : X, Y
class LC<T> {
    companion object {
        operator fun <T> of(vararg block: () -> LC<T>) = LC<T>()
    }
}
fun X.c(): LC<String> = []
fun Y.c(): LC<Y> = []
fun X.d(): Int = 0
fun Y.d(): Long = 0
fun g1(x: LC<Int>) { }
fun f1(x: LC<Int>) { }
fun f1(x: LC<String>) { }
fun f2(x: List<() -> Int>) { }
fun f2(x: List<() -> String>) { }
fun test() {
    f1([Z::c])
    f2([Z::d])
    g1([Z::c])
}
`, cl, []string{"22:NONE_APPLICABLE"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkErrorNamesWith(t, tc.src, tc.opts); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}
