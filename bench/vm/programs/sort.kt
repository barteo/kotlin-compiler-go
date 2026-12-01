// Benchmark sort: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=sort n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 300000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=sort n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// A hand-written quicksort of an IntArray: ops are elements sorted.
fun quicksort(a: IntArray, lo: Int, hi: Int) {
    var l = lo
    var h = hi
    while (l < h) {
        val p = a[(l + h) ushr 1]
        var i = l
        var j = h
        while (i <= j) {
            while (a[i] < p) i++
            while (a[j] > p) j--
            if (i <= j) {
                val t = a[i]; a[i] = a[j]; a[j] = t
                i++; j--
            }
        }
        if (j - l < h - i) {
            quicksort(a, l, j); l = i
        } else {
            quicksort(a, i, h); h = j
        }
    }
}

fun work(n: Int): Long {
    val a = IntArray(n)
    var x = 12345
    for (i in 0 until n) {
        x = x * 1103515245 + 12345
        a[i] = x ushr 1
    }
    quicksort(a, 0, n - 1)
    var s = 0L
    for (i in 0 until n step 1000) s += a[i]
    for (i in 1 until n) if (a[i - 1] > a[i]) return -1
    return s
}
