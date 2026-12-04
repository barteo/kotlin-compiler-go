// A lambda receiver's extensions that don't take the arguments give way
// to the class's members that do: apply(r) in a lambda with a receiver is
// the class's apply(result: R), not the standard library's apply on the
// lambda's receiver, which takes a block. Ones that take them come first.

class R

class Scope

fun Scope.go(block: Scope.() -> Unit) = block()

fun Scope.pick(a: Any) = println("extension pick")

fun <T> T.generic(a: Any) = println("extension generic")

fun take(f: (R) -> Unit) = f(R())

fun interface Collector<T> {
    fun emit(value: T)
}

fun collect(c: Collector<R>) = c.emit(R())

class Owner(val s: Scope) {
    fun call() = s.go { apply(R()) }

    fun ref() = s.go { take(::apply) }

    fun sam() = s.go { collect(::apply) }

    fun fits() = s.go {
        pick(R())
        generic(R())
    }

    private fun apply(result: R) = println("member apply")

    private fun pick(result: R) = println("member pick")

    private fun generic(result: R) = println("member generic")
}

fun main() {
    val o = Owner(Scope())
    o.call()
    o.ref()
    o.sam()
    o.fits()
}
