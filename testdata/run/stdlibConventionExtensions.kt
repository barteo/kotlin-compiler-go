// A member that isn't an operator gives way to an operator extension for
// the calls that conventions make, a[i] and componentN(); and the
// contracts of the operators' extensions narrow their receivers.
import kotlin.contracts.*

open class Example {
    fun get(i: Int) = 0
    fun component1() = 0
    fun component2() = 0
}

operator fun Example.get(i: Int) = "get$i"
operator fun Example.component1() = "c1"
operator fun Example.component2() = "c2"

class PairList<T>(val items: List<T>)

@OptIn(ExperimentalContracts::class)
operator fun <T> PairList<T>?.component1(): T {
    contract { returns() implies (this@component1 != null) }
    if (this == null) throw IllegalStateException()
    return items[0]
}

operator fun <T> PairList<T>?.component2(): T {
    if (this == null) throw IllegalStateException()
    return items[1]
}

@OptIn(ExperimentalContracts::class)
operator fun <T> PairList<T>?.iterator(): Iterator<T> {
    contract { returns() implies (this@iterator != null) }
    if (this == null) throw IllegalStateException()
    return items.iterator()
}

fun destructure(pair: PairList<String>?): String {
    val (first, second) = pair
    return "$first $second ${pair.items.size}"
}

fun iterate(pair: PairList<String>?): String {
    var s = ""
    for (x in pair) {
        s += x + pair.items.size
    }
    return s
}

fun main() {
    val e = Example()
    val s: String = e[1]
    val (x, y) = e
    println("$s $x $y ${e.get(2)}")
    println(destructure(PairList(listOf("a", "b"))))
    println(iterate(PairList(listOf("a", "b"))))
}
