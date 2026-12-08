// kotlinc: -Xcompanion-blocks -Xcollection-literals
// Collection literals: [a, b] calls the operator of of its expected
// type's companion object or companion block, or a stdlib factory, and
// listOf where neither is.

class Bag(val items: String) {
    companion object {
        operator fun of(): Bag = Bag("empty")
        operator fun of(one: String): Bag = Bag("one:$one")
        operator fun of(vararg all: String): Bag = Bag(all.joinToString("+"))
    }
}

class Box<T>(val items: List<T>) {
    companion object {
        operator fun <T> of(vararg ts: T): Box<T> = Box(ts.toList())
    }
}

class Sum(val total: Int) {
    companion {
        operator fun of(vararg ns: Int): Sum = Sum(ns.sum())
    }
}

enum class Kind {
    CHARS, STRINGS;

    companion object {
        operator fun of(vararg cs: CharSequence): Kind = CHARS
        fun of(vararg ss: String): Kind = STRINGS // not an operator
    }
}

fun listOf(vararg xs: Int): String = "shadowed"

fun takeBag(b: Bag) = b.items

fun bags(): Bag = ["r", "s"]

fun main() {
    val empty: Bag = []
    val one: Bag = ["x"]
    val many: Bag = ["x", "y", "z"]
    println("${empty.items} ${one.items} ${many.items} ${takeBag(["a", "b"])} ${bags().items}")

    val box: Box<Int> = [1, 2, 3]
    println(box.items)
    val sum: Sum = [1, 2, 3, 4]
    println(sum.total)
    val kind: Kind = ["k"]
    println(kind)

    val list: List<Int> = [1, 2]
    val mutableList: MutableList<String> = []
    mutableList.add("m")
    val set: Set<Int> = [1, 1, 2]
    val mutableSet: MutableSet<Int> = [3, 3]
    mutableSet.add(4)
    val seq: Sequence<Char> = ['a', 'b']
    println("$list $mutableList $set $mutableSet ${seq.toList()}")

    val ints: IntArray = [1, 2, 3]
    val longs: LongArray = []
    val chars: CharArray = ['c']
    val strings: Array<String> = ["s", "t"]
    println("${ints.sum()} ${longs.size} ${chars[0]} ${strings.joinToString()}")

    val any: Any = [1, 2, 3]
    val iterable: Iterable<Number> = [1, 2.5]
    val collection: Collection<String>? = ["c"]
    println("$any $iterable $collection")

    // No expected type: listOf, not the program's.
    for (i in [10, 20]) print("$i ")
    println([1, 2].size)
}
