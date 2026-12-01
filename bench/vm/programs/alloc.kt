// Benchmark alloc: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=alloc n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 3000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=alloc n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Object allocation: n small objects, kept in a ring so they outlive the
// loop; ops are objects.
class Point(val x: Int, val y: Int) {
    fun plus(o: Point) = Point(x + o.x, y + o.y)
}

fun work(n: Int): Long {
    val ring = arrayOfNulls<Point>(1024)
    var acc = Point(0, 0)
    for (i in 0 until n) {
        val p = Point(i, i shr 1)
        ring[i and 1023] = p
        if (i and 7 == 0) acc = acc.plus(p)
    }
    var s = acc.x.toLong() + acc.y
    for (p in ring) s += p!!.x
    return s
}
