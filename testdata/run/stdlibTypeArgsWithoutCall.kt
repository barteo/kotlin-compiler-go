// Type arguments without a call, which kotlinc compiles with warnings
// (KTLC-390): an object, a static member and a nested class's qualifier.

class Box<T> {
    fun interface Action {
        fun run(): String
    }

    companion object {
        const val NAME = "box"
    }
}

object Registry {
    val size = 3
}

fun show(x: Any?) = println(x)

fun main() {
    Unit<Int>
    show(Unit<Int>)
    println(Unit<String>?.toString())
    println(Box<Int>.Action { "action" }.run())
    println(Box<*>.Action { "star" }.run())
    println(java.lang.Integer<String>.MAX_VALUE)
    println(Box.NAME)
    println(Registry.size)
}
