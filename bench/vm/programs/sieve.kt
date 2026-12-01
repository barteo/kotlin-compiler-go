// Benchmark sieve: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=sieve n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 2000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=sieve n=" + n + " ops=" + (n.toLong() * 5) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Sieve of Eratosthenes over a BooleanArray, 5 times: ops are cells.
fun work(n: Int): Int {
    var count = 0
    repeat(5) {
        val composite = BooleanArray(n + 1)
        count = 0
        var i = 2
        while (i <= n) {
            if (!composite[i]) {
                count++
                var j = i.toLong() * i
                while (j <= n) {
                    composite[j.toInt()] = true
                    j += i
                }
            }
            i++
        }
    }
    return count
}
