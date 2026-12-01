// Benchmark strings: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=strings n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 300000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=strings n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// String building: StringBuilder appends of ints, chars and strings, and
// string templates; ops are loop iterations.
fun work(n: Int): Long {
    val sb = StringBuilder()
    var total = 0L
    for (i in 0 until n) {
        sb.append(i).append(',').append("x")
        val t = "item $i of ${n - i}"
        total += t.length
        if (sb.length > 10000) {
            total += sb.length
            sb.setLength(0)
        }
    }
    return total + sb.toString().hashCode()
}
