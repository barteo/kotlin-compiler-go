// Values read from a stable receiver through its projection go back
// into the same receiver, as K2 captures its projections once.
class Box<T>(var v: T) { fun get(): T = v; fun set(x: T) { v = x } }

fun roundTrip(b: Box<in Int>): Any? {
    b.set(b.get())
    return b.get()
}

fun swap(l: MutableList<*>, a: Array<*>) {
    l.add(l[0])
    l[0] = l[1]
    a[0] = a[1]
}

fun main() {
    val b: Box<Number> = Box(2.5)
    println(roundTrip(b))
    val l = mutableListOf("x", "y")
    val a = arrayOf(1, 2)
    swap(l, a)
    println(l)
    println(a.toList())
}
