// The annotations written before a local class are its own: its class
// file keeps them, and its metadata says it has annotations.

package a

@Retention(AnnotationRetention.RUNTIME)
annotation class Mark

@Retention(AnnotationRetention.RUNTIME)
annotation class Named(val name: String, val n: Int = 1)

@Retention(AnnotationRetention.BINARY)
annotation class Binary

@Retention(AnnotationRetention.SOURCE)
annotation class Source

fun shown(o: Any) = o.javaClass.annotations.filter { it !is Metadata }.toString()

fun plain(): Any {
    @Mark class L
    return L()
}

fun withArgs(): Any {
    @Named("x", 2) @Binary @Source class L
    return L()
}

fun mixed(): Any {
    @Mark @Named("d") data class P(val x: Int)
    return P(1)
}

fun none(): Any {
    class N
    return N()
}

class Holder {
    fun member(): Any {
        @Named("member")
        class InMember
        return InMember()
    }

    val inLambda: () -> Any = {
        @Mark class InLambda
        InLambda()
    }
}

fun main() {
    println(shown(plain()))
    println(shown(withArgs()))
    println(shown(mixed()))
    println(shown(none()))
    println(shown(Holder().member()))
    println(shown(Holder().inLambda()))
}
