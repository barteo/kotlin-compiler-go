// kotlinc: -Xcollection-literals
// Collection literals passed to generic and overloaded calls: the class
// of the parameter's type, or of its type variable's bounds, chooses the
// operator of, and a candidate whose class can't take the literal isn't
// applicable.

class MyList<T>(val items: List<T>) {
    override fun toString() = "MyList$items"

    companion object {
        operator fun <T> of(vararg ts: T): MyList<T> = MyList(ts.toList())
    }
}

class Names(val names: List<String>) {
    override fun toString() = "Names$names"

    companion object {
        operator fun of(vararg ns: String): Names = Names(ns.toList())
    }
}

fun <T> first(l: MyList<T>): T = l.items.first()
fun <T> id(t: T): T = t
fun <T : Comparable<T>> largest(l: Set<T>): T = l.max()

fun describe(n: Names) = "names ${n.names.size}"
fun describe(i: IntArray) = "ints ${i.sum()}"

fun <U> pair(a: U, b: MyList<U>): String = "$a ${b.items}"

fun main() {
    println(first([1, 2, 3]))
    val l: MyList<String> = id(["a", "b"])
    println(l)
    println(largest(["pear", "apple", "zucchini"]))
    println(describe(["x", "y"]))
    println(describe([1, 2, 3]))
    println(pair("s", []))
    val nested: MyList<MyList<Int>> = [[1], [2, 3]]
    println(nested)
    val s: Set<Number> = id([1, 2.5])
    println(s)
    // A when's literal branch takes its class from the branches before it.
    val w = when (s.size) {
        0 -> 42
        1 -> intArrayOf(1)
        else -> [7, 8]
    }
    println((w as IntArray).sum())
}
