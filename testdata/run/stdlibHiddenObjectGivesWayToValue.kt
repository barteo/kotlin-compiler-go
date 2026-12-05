// Since Kotlin 2.4 (SkipHiddenObjectsInResolution, KT-82555) an object
// or companion deprecated with level HIDDEN gives way to a value further
// out: an object of its name, or its qualifier's property.

class Outer {
    class C {
        @Deprecated("", level = DeprecationLevel.HIDDEN)
        companion object

        val obj = C
    }

    typealias Alias = C

    val alias = Alias
}

object C {
    override fun toString() = "top-level C"
}

object Alias {
    override fun toString() = "top-level Alias"
}

class P {
    companion object {
        const val A: Int = 42
    }

    @Deprecated("", level = DeprecationLevel.HIDDEN)
    object A
}

annotation class Anno(val x: Int)

@Anno(P.A)
fun main() {
    println(Outer.C().obj)
    println(Outer().alias)
    println(P.A)
    println(P.A.toLong() + 1)
    val f = P.A::toLong
    println(f())
}
