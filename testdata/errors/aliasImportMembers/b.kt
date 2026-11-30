// A nested class imported through a typealias is accepted, as by kotlinc,
// but imports nothing; a member imported through one is an error that
// still imports it, as in K2, so its uses resolve.
package b

import a.CAlias.Nested
import a.HostAlias.foo // ERROR typealias 'HostAlias' cannot be used as a qualifier of a callable in an import

val x: Nested? = null // ERROR unresolved or unsupported type: Nested
fun test() {
    foo()
}
