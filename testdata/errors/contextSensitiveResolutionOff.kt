enum class Color { RED, GREEN }

sealed class Shape {
    object Circle : Shape()
    class Square(val side: Int) : Shape()
}

fun color(c: Color) = c

// Without -Xcontext-sensitive-resolution, the expected type resolves no
// name.
fun test(s: Shape) {
    val a: Color = RED // ERROR unresolved reference: RED
    color(GREEN) // ERROR unresolved reference: GREEN
    val b: Shape = Circle // ERROR unresolved reference: Circle
    when (s) {
        is Square -> 1 // ERROR unresolved or unsupported type: Square
        else -> 0
    }
}
