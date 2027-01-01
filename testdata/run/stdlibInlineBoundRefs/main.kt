// A copy of the program's inline function creates the objects of its
// function references, bound or not, of the function's own classes, as
// kotlinc's copies do: no copy has classes of its own for them.
import lib.*

fun main() {
    val b = Box("ab")
    println(boundRef(b)(1))
    println(boundInLambda(Box("abc")) { it * 2 })
    println(unbound()(Box("a"), 0))
    println(boundExt("xy")(2))
    println(boundValue(Meters(3))(4))
    println(b.self()(10))
    println(b.viaLambda()()(20))
    println("q".boundThis()(3))
    println(boundRef(b) == boundRef(b))
    println(boundRef(b) == boundRef(Box("ab")))
    println(boundRef(b)::class.java.name)
    println(b.self()::class.java.name)
    println(unbound()::class.java.name)
    val own = Class.forName("MainKt").declaredClasses.map { it.name } +
        listOf(1, 2, 3).mapNotNull { runCatching { Class.forName("MainKt\$main\$$it").name }.getOrNull() }
    println(own)
}
