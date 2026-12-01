// Benchmark fib: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=fib n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 32
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=fib n=" + n + " ops=" + (calls(n)) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Recursive calls: one static call per op.
fun fib(n: Int): Int = if (n < 2) n else fib(n - 1) + fib(n - 2)

fun calls(n: Int): Long = if (n < 2) 1L else 1L + calls(n - 1) + calls(n - 2)

fun work(n: Int): Int = fib(n)
