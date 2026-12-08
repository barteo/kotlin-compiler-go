// kotlinc: -Xcontext-sensitive-resolution
enum class Color { RED, GREEN, BLUE }
enum class Shade { RED, DARK }

sealed class Shape {
    object Circle : Shape()
    class Square(val side: Int) : Shape()
    companion object {
        val unit: Shape = Square(1)
        val label: String = ""
        fun make(): Shape = Circle
    }
}

class Plain {
    object Inner
}

val GREEN: Any = Shade.DARK

fun color(c: Color) = c
fun pick(c: Color) = c
fun pick(s: Shade) = s
fun <T> id(t: T): T = t
fun <T> receive(t: T) {}
fun <T> run1(b: () -> T): T = b()

fun test(c: Color, s: Shape) {
    val a: Color = RED
    val b: Shape = make() // ERROR unresolved reference
    val d: Shape = Circle
    val e: Shape = unit
    if (RED == c) {} // ERROR unresolved reference
    if (c == RED) {}
    if (c == color(BLUE)) {}
    if (c == GREEN) {} // ERROR ambiguity between candidates
    pick(DARK)
    pick(RED) // ERROR unresolved reference
    val f: Plain = Inner // ERROR type mismatch
    when (s) {
        is Square -> s.side
        Circle -> 0
        else -> 1
    }
    val g = if (c == BLUE) Shape.Circle else unit
}

fun branches(b: Boolean) {
    receive<Shape>(if (b) Circle else label) // ERROR argument type mismatch
    val x: Shape = try { Circle } catch (e: Exception) { label } // ERROR argument type mismatch
    run1<Shape> { label } // ERROR argument type mismatch
    val y: Shape = if (b) Circle else label // ERROR type mismatch: inferred type is Any
    pick(id(DARK)) // ERROR cannot infer type
    pick(id(RED)) // ERROR unresolved reference
}
