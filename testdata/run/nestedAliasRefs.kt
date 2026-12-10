// Nested typealiases through another typealias, on a callable reference's
// left side, and in a companion object.
class G<A> {
    class Other { override fun toString() = "Other" }
    typealias Nested = Other
}

typealias GtoG<B> = G<B>

class TopLevel { override fun toString() = "TopLevel" }

class NG {
    typealias Nested = TopLevel
    companion object {
        typealias NestedCompanionTA = NG
        val companionProp = "prop"
    }
    fun test() = NestedCompanionTA.companionProp
}

typealias GtoNG<C> = NG

fun main() {
    val a: () -> Any = GtoG<Any>::Nested
    val b: () -> Any = GtoNG<Nothing>::Nested
    val c: () -> Any = G<*>::Nested
    println(a())
    println(b())
    println(c())
    println(NG().test())
}
