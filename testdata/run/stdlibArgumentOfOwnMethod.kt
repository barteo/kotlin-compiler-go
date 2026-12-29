// String(f(...)) of a method f of this class that returns a ByteArray is
// the standard library's String(ByteArray), not String(CharArray), also
// where an argument of f has a lambda.
class Sheet {
    private fun css(vararg faces: Pair<String, Int>) = faces.joinToString(";") { (name, weight) -> "$name:$weight" }.toByteArray()
    private fun chars(vararg cs: Char) = cs
    fun one() = String(css("a" to 400))
    fun many() = String(css(*Array(3) { "f$it" to 100 * it }))
    fun plain() = String(chars('o', 'k'))
}

open class Base { protected fun bytes(xs: List<Int>): ByteArray = ByteArray(xs.size) { (65 + xs[it]).toByte() } }
class Derived : Base() {
    fun text() = String(bytes(List(4) { it * 2 }))
}

fun main() {
    println(Sheet().one())
    println(Sheet().many())
    println(Sheet().plain())
    println(Derived().text())
}
