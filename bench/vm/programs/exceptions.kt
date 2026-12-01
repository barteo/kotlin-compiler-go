// Benchmark exceptions: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=exceptions n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 200000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=exceptions n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Exceptions thrown three frames deep and caught; ops are throws.
class Oops(val code: Int) : Exception("oops")

fun level3(i: Int): Int {
    if (i >= 0) throw Oops(i)
    return i
}
fun level2(i: Int) = level3(i) + 1
fun level1(i: Int) = level2(i) + 1

fun work(n: Int): Long {
    var s = 0L
    for (i in 0 until n) {
        try {
            s += level1(i)
        } catch (e: Oops) {
            s += e.code
        }
    }
    return s
}
