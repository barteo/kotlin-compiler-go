// kotlinc: -Xcontext-sensitive-resolution
enum class Color { RED, GREEN, BLUE }

sealed class Either<out E, out A> {
    data class Left<E>(val error: E) : Either<E, Nothing>()
    data class Right<A>(val value: A) : Either<Nothing, A>()
}

sealed interface Shape {
    object Circle : Shape
    data class Square(val side: Int) : Shape
    companion object {
        val unit: Shape = Square(1)
    }
}

class Limits(val max: Int) {
    companion object {
        val DEFAULT = Limits(10)
    }
}

fun describe(c: Color): String = when (c) {
    RED -> "red"
    GREEN -> "green"
    BLUE -> "blue"
}

fun area(s: Shape): Int = when (s) {
    Circle -> 3
    is Square -> s.side * s.side
}

fun <E, A> fold(e: Either<E, A>): String = when (e) {
    is Left -> "left ${e.error}"
    is Right -> "right ${e.value}"
}

fun <T> id(x: T): T = x
fun <T> run1(f: () -> T): T = f()

fun pick(c: Color) = "color ${describe(c)}"
fun pick(s: Shape) = "shape ${area(s)}"

fun main() {
    val c: Color = GREEN
    println(describe(c))
    println(describe(BLUE))
    println(c == GREEN)
    println(c != RED)

    val s: Shape = unit
    println(area(s))
    println(area(Circle))
    println(s is Square)
    println((s as Square).side)

    val l: Limits = DEFAULT
    println(l.max)

    println(fold(Either.Left("oops")))
    println(fold(Either.Right(42)))

    println(pick(RED))
    println(pick(Circle))
    val i: Color = id(BLUE)
    println(i)
    val r: Shape = run1 { Circle }
    println(area(r))
    val b = c == RED
    val e: Color = if (b) RED else BLUE
    println(e)
    val n: Color? = null
    println(n ?: RED)
}
