// Benchmark lambdas: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=lambdas n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 2000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=lambdas n=" + n + " ops=" + (n.toLong() * 2) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Lambdas: calls of a capturing function value through a non-inline
// higher-order function, then stdlib map/filter/sum over a list.
fun applyN(f: (Int) -> Int, x: Int): Int = f(x)

fun work(n: Int): Long {
    var s = 0L
    val k = 3
    val f: (Int) -> Int = { it * k + 1 }
    for (i in 0 until n) s += applyN(f, i)
    val xs = (0 until n).toList()
    s += xs.map { it * 2 }.filter { it % 3 == 0 }.sumOf { it.toLong() }
    return s
}
