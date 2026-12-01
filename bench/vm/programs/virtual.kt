// Benchmark virtual: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=virtual n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 5000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=virtual n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Virtual calls on an abstract class with three subclasses, called in
// turn (a megamorphic site); ops are calls.
abstract class Shape {
    abstract fun area(k: Int): Int
}
class Square(val s: Int) : Shape() {
    override fun area(k: Int) = s * s + k
}
class Rect(val w: Int, val h: Int) : Shape() {
    override fun area(k: Int) = w * h - k
}
class Tri(val b: Int, val h: Int) : Shape() {
    override fun area(k: Int) = (b * h shr 1) xor k
}

fun work(n: Int): Long {
    val shapes = arrayOf(Square(3), Rect(2, 5), Tri(4, 7))
    var s = 0L
    for (i in 0 until n) s += shapes[i % 3].area(i)
    return s
}
