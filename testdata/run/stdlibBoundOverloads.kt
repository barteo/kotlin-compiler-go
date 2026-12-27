// The declared bound of a generic call's type parameter, passed to an
// overloaded function, rules out the candidates whose parameter can't meet
// it, as K2 counts every type variable's bounds: println(text()) is
// println(Any?), not println(Int), for fun <T : CharSequence> text(): T.
@Suppress("UNCHECKED_CAST")
fun <T : CharSequence> text(): T = "text" as T

@Suppress("UNCHECKED_CAST")
fun <T : Number> number(): T = 42 as T

interface Shape { fun name(): String }
class Circle : Shape { override fun name() = "circle" }

@Suppress("UNCHECKED_CAST")
fun <T : Shape> shape(): T = Circle() as T

fun pick(x: Int) = "Int $x"
fun pick(x: CharSequence) = "CharSequence $x"

fun take(x: String) = "String $x"
fun take(x: Number) = "Number $x"

fun draw(x: Shape) = "Shape ${x.name()}"
fun draw(x: Int) = "Int $x"
fun draw(x: Boolean) = "Boolean $x"

fun main() {
    println(text())
    println(pick(text()))
    println(take(number()))
    println(draw(shape()))
    println(StringBuilder().append(text<String>()).append(number<Int>()))
}
