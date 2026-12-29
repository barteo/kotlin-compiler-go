package check

import (
	"slices"
	"testing"
)

// TestPostponedOrderErrorNames checks a call's lambdas checked in K2's
// order: next the first whose input types a lambda checked before made
// known, which kotlinc 2.5.0 accepts.
func TestPostponedOrderErrorNames(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"each lambda gives the next one's input", `
fun <A, B, C> g(y: (B) -> C, x: (A) -> B, z: () -> A): C = y(x(z()))
fun <T, R> pipe(sink: (R) -> Unit, map: (T) -> R, src: () -> T) {}
fun <A, B> r(f: B.() -> Unit, m: A.() -> B, s: () -> A) {}
fun <T, R, S> p3(c: (S) -> Unit, b: (R) -> S, a: (T) -> R, s: T) {}
fun <A, B> mix(y: (B) -> Unit, x: (A) -> B, z: A) {}
fun f() {
    val s: String = g({ b -> b.toString() }, { a -> a + 1 }, { 1 })
    pipe({ r -> println(r.size) }, { t -> listOf(t) }, { "a" })
    r({ length }, { toString() }, { 1 })
    p3({ it.length }, { it.toString() }, { it * 2 }, 3)
    mix({ it.length }, fun(a) = a.toString(), 1)
}
`, nil},
		{"nested, named and in a builder", `
fun <A, B, C> g(y: (B) -> C, x: (A) -> B, z: () -> A): C = y(x(z()))
fun f() {
    val l: List<String> = listOf(g({ b -> b.toString() }, { a -> a + 1 }, { 1 }))
    val n: String = g(z = { 1 }, y = { b -> b.toString() }, x = { a -> a + 1 })
    val b: List<String> = buildList { add(g({ b -> b.toString() }, { a -> a + 1 }, { 1 })) }
}
`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkErrors(t, tc.src, true)
			if !slices.Equal(got, tc.want) {
				t.Errorf("errors\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}
