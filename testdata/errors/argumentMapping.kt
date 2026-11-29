// Calls with named arguments that their only candidate doesn't take,
// reported as K2 maps them: each argument without a place where it is,
// the parameters left without a value, and the others checked.
package mapping

fun foo(i: Int) {}
fun two(i: Int, s: String) {}
fun bar(x: Int, vararg y: String, z: Boolean) {}
fun baz(f: () -> Unit, other: Boolean = true) {}

fun calls() {
    foo(1, i = 2) // ERROR an argument is already passed for this parameter: i
    two(i = 1, i = 1, s = 11) // ERROR an argument is already passed for this parameter: i
    two(i = 1, s = "", 33) // ERROR too many arguments for 'two'
    two(r = 1, i = "", s = "") // ERROR type mismatch: inferred type is String but Int was expected
    bar(0, z = false, y = "", y = "other") // ERROR assigning single elements to varargs in named form is prohibited
    baz(other = false) {} // ERROR too many arguments for 'baz'
    bar(0, "", true) // ERROR type mismatch: inferred type is Boolean but String was expected
}
