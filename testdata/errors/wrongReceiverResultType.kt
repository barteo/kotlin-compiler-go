// A call or read whose one candidate fails only on its receiver has that
// candidate's type, as in K2, so what uses it is checked: unless the type
// depends on the candidate's own type parameters, which nothing infers.
class C
class Other

fun Other.foo(): Int = 4
val Other.bar: Int get() = 4
fun <T> Other.gen(): T = TODO()
fun req(s: String) {}

fun t() {
    req(C().foo()) // ERROR which needs a receiver of type Other
    req(C().foo()) // ERROR inferred type is Int but String was expected
    req(C().bar) // ERROR inferred type is Int but String was expected
    req(C().gen()) // ERROR which needs a receiver of type Other
}
