// References to static-like members whose left side is a generic class
// or typealias with its type arguments, which the member ignores, a
// nullable typealias, or written with ?: a nested class's constructor,
// an enum's values and valueOf, a companion's member and extension.
class G<A> {
    class Nested(val n: Int) {
        override fun toString() = "Nested($n)"
    }
}

class NG {
    companion object {
        fun member() = "member"
    }
}

fun NG.Companion.ext() = "ext"

enum class E { X, Y }

typealias GtoNG<C> = E
typealias TAtoNG = NG?

fun main() {
    val make: (Int) -> G.Nested = G<*>::Nested
    println(make(1))
    println((G<String>::Nested)(2))
    val values = GtoNG<Any>::values
    println(values().size)
    println((E?::valueOf)("Y"))
    println((NG?::member)())
    val ext = NG::ext
    println(ext())
    println((TAtoNG::ext)())
}
