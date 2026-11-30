// Values read from the same stable receiver whose type is projected are
// of the same captured type, as in K2, so they can be passed back to it.
class Box<T>(var v: T) {
    fun take(): T = v
    fun put(t: T) { v = t }
}

fun swap(a: Array<*>) {
    val first = a[0]
    a[0] = a[1]
    println("array: ${a[0]} (was $first)")
}

fun again(l: MutableList<*>) {
    l.add(l[0])
    l[0] = l[1]
    println("list: $l")
}

fun roundTrip(b: Box<*>) {
    b.put(b.take())
    with(b) { put(take()) }
    println("box: ${b.v}")
}

fun outBox(b: Box<out CharSequence>) {
    b.put(b.take())
    println("out box: ${b.v}")
}

fun main() {
    swap(arrayOf("x", "y"))
    again(mutableListOf(1, 2))
    roundTrip(Box("b"))
    outBox(Box(StringBuilder("sb")))
}
