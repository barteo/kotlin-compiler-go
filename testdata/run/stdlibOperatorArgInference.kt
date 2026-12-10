// An arithmetic operator's call of a generic operator function, as the
// argument of another generic call, is inferred with that call: T of
// id(z + newA()) for an A<Z>.
class A<T>(val v: String) { override fun toString() = "A($v)" }

fun <T> newA(): A<T> = A("new")

interface Z
object ZZ : Z

fun <T> id(t: T): T = t
fun <T> pair(a: T, b: T) = "$a,$b"

operator fun <T> Z.plus(a: A<T>): A<T> = A("plus " + a.v)
operator fun <T> Z.minus(a: A<T>): List<T> = emptyList()

fun main() {
    val z: Z = ZZ
    val c: A<Z> = id(z + newA())
    println(c)
    val l: List<String> = id(z - newA())
    println(l.size)
    val n = 2
    println(id(n + 1))
    println(id("s" + n))
    println(pair(n * 2, 3L))
    println(maxOf(n + 1, n * 3))
    println(listOf(n + 1, n % 2).sum())
    val d: Double = id(1.5 + n)
    println(d)
}
