// A callable reference to a function with a vararg, passed where an array
// is in the vararg's place, takes the array as the vararg's whole value,
// as kotlinc 2.5 does (KT-90169): also when the function is overloaded,
// a member, a constructor, a library function or a built-in one, and when
// the array's type is a type variable's. kotlinc 2.4 passed the array as
// one element where the type was a type variable's.
fun <T> applyIt(t: T, f: (T) -> Int): Int = f(t)
fun <T, R> applyR(t: T, f: (T) -> R): R = f(t)
fun <T, R> applyRev(f: (T) -> R, t: T): R = f(t)

class G<E> { fun c(vararg xs: E): Int = xs.size }
class K { fun <E> countM(vararg xs: E): Int = xs.size }
object O { fun <E> countM(vararg xs: E): Int = xs.size }
class Box<E>(vararg val xs: E)
fun <E> countG(vararg xs: E): Int = xs.size
fun <E> countG(a: Int, b: Int): Int = a + b
fun <E> firstG(vararg xs: E): E = xs[0]
fun uints(vararg xs: UInt): UInt = xs.sum()

fun main() {
    val arr = arrayOf("a", "b")
    val f1: (Array<String>) -> List<Any> = ::listOf
    println("expected type, listOf: " + f1(arr).size)
    val f2: (Array<String>) -> Int = K()::countM
    println("expected type, member: " + f2(arr))
    println("let listOf: " + arr.let(::listOf).size)
    println("let arrayOf: " + arr.let(::arrayOf).size)
    println("let firstG: " + arr.let(::firstG))
    println("G<Any?>: " + applyIt(arr, G<Any?>()::c))
    println("G<String>: " + applyIt(arr, G<String>()::c))
    println("member: " + applyIt(arr, K()::countM))
    println("object member: " + applyIt(arr, O::countM))
    println("constructor: " + applyR(arr, ::Box).xs.size)
    println("overloaded: " + applyIt(arr, ::countG))
    println("flatMap: " + listOf(arr).flatMap(::listOf).size)
    println("map: " + listOf(arr).map(::setOf).single().size)
    println("string: " + applyIt("x", ::countG))
    println("IntArray: " + applyIt(intArrayOf(1, 2), ::countG))
    println("unsigned: " + applyRev(::uints, uintArrayOf(1u, 2u)))
    val u: (UIntArray) -> UInt = ::uints
    println("unsigned, expected type: " + u(uintArrayOf(4u, 5u)))
}
