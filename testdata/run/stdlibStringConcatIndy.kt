// kotlinc: -jvm-target 17
// String concatenations: templates, String +, plus, += and toString
// calls, with constants, value classes, Unit, nulls and generic values,
// a constant longer than a constant pool string, and more arguments than
// a StringConcatFactory call takes.

@JvmInline value class V(val x: Int)
@JvmInline value class W(val s: String)
data class D(val a: Int, val b: String?, val v: V, val l: LongArray, val w: W?, val c: Char, val by: Byte)
class C { override fun toString() = "C!" }
class Bx<T>(val v: T)
annotation class Ann(val q: Int, val s: String, val a: IntArray)

const val K = 5

fun <T : Int> gen(t: T, a: Int) = "$t$a"
fun <T> any(t: T) = "<$t>"
@Suppress("UNCHECKED_CAST")
fun <T> unsafe(x: Any?): T = x as T

fun main() {
    val i = 42; val l = 7L; val b: Byte = -3; val c = 'x'; val s = "str"; val sn: String? = null
    val z = true; val d = 2.5; val f = 1.5f; val sh: Short = 300
    println("i=$i l=$l b=$b c=$c s=$s sn=$sn z=$z d=$d f=$f sh=$sh")
    val u = Unit; val v = V(1); val vn: V? = null; val w = W("w"); val wn: W? = null; val wn2: W? = W("y")
    println("u=$u v=$v vn=$vn w=$w wn=$wn wn2=$wn2")
    println("$v" + "$wn" + "$u" + "$i" + "$sn")
    println(s + null + 1 + 'c' + 2.0 + V(3))
    println(sn + i)
    println(sn?.plus(i) ?: "none")
    println("${"$s$i"}!" + "[$s]")
    println("\u0001$s\u0002".map { it.code })
    var r = "r"; r += i; r += "x$i"; r += 'c'; r += null; println(r)
    var rn: String? = null; rn += i; println(rn)
    println("k=$K ${null} ${1.5}${1e10}${2.0f}${true}${'q'}${10L}")
    println(gen(3, 4) + any(null) + any(5) + any("t"))
    val list = listOf(1, 2); val map = mapOf("a" to 9)
    println("${list[0]} ${map["a"]} ${map["b"]} ${list.first()} ${Pair("p", 1).second}")
    val nullInt: Int = unsafe<Int?>(null) ?: 0
    println("n=$nullInt")
    println("x" + C().toString() + (null as Any?).toString() + i.toString() + "y")
    println(D(1, null, V(2), longArrayOf(3, 4), W("w"), 'c', 5))
    println(V(6).toString() + W("q"))
    println(Bx(1).v.toString() + "${Bx("s").v}${Bx(2).v}")
    println(Ann(1, "s", intArrayOf(2, 3)))
    println("${(1..30).joinToString("") { "$it" }}|" + (1..30).map { "$i" }.joinToString(""))
    val big = "a".repeat(70000) + "$i" + "é".repeat(30000) + "$l"
    println("${big.length} ${big.hashCode()}")
    val ll = 1L
    val many = "$ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll " +
        "$ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll " +
        "$ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll " +
        "$ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll " +
        "$ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $ll $i"
    println(many.length)
    try { for (k in 0..3 step -i) println(k) } catch (e: IllegalArgumentException) { println(e.message) }
    try { TODO("t$i") } catch (e: NotImplementedError) { println(e.message) }
}
