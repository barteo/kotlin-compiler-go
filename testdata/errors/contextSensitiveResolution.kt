// kotlinc: -Xcontext-sensitive-resolution
enum class Color { RED, GREEN, BLUE }
enum class Shade { RED, DARK }

sealed class Shape {
    object Circle : Shape()
    class Square(val side: Int) : Shape()
    companion object {
        val unit: Shape = Square(1)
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
