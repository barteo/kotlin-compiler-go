// x += v on a parameter, a val or a stable property that a smart cast
// makes non-null calls plusAssign on it.
class Bag(val names: MutableList<String>?) {
    fun own(name: String) {
        if (names != null) names += name
        if (this.names != null) this.names -= "gone"
    }
}

class Total {
    var n = 0
    operator fun plusAssign(k: Int) { n += k }
}

fun param(out: MutableSet<String>?, s: String) {
    if (out != null) out += s
}

fun returned(out: MutableList<String>?, more: List<String>) {
    if (out == null) return
    out += more
}

fun <K> branches(m: MutableMap<K, Int>?, k: K) {
    if (m != null) m += k to 1 else println("none")
}

fun local(source: MutableCollection<Int>?) {
    val out = source
    if (out != null) out += 7
}

fun other(b: Bag) {
    if (b.names != null) b.names += "other"
}

fun cast(x: Any) {
    if (x is Total) x += 5
}

fun main() {
    val set = mutableSetOf<String>()
    param(set, "a")
    param(null, "b")
    println(set)
    val list = mutableListOf<String>()
    returned(list, listOf("x", "y"))
    returned(null, listOf("z"))
    println(list)
    val map = mutableMapOf<String, Int>()
    branches(map, "k")
    branches(null, "k")
    println(map)
    val ints = arrayListOf(1)
    local(ints)
    println(ints)
    val bag = Bag(mutableListOf("gone"))
    bag.own("own")
    other(bag)
    println(bag.names)
    val total = Total()
    cast(total)
    println(total.n)
}
