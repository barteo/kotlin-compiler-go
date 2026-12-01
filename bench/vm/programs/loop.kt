// Benchmark loop: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=loop n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 20000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=loop n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// A tight int loop: about 10 bytecodes per iteration.
fun work(n: Int): Long {
    var s = 0L
    var i = 0
    while (i < n) {
        s += (i xor (i ushr 3)).toLong()
        i++
    }
    return s
}
