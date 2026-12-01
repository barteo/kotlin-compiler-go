// Benchmark iface: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=iface n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 5000000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=iface n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// Interface calls: three implementations called in turn, and a
// monomorphic site; ops are calls.
interface Op {
    fun apply(x: Int): Int
}
class Add(val k: Int) : Op {
    override fun apply(x: Int) = x + k
}
class Mul(val k: Int) : Op {
    override fun apply(x: Int) = x * k
}
class Xor(val k: Int) : Op {
    override fun apply(x: Int) = x xor k
}

fun work(n: Int): Long {
    val ops = arrayOf<Op>(Add(3), Mul(5), Xor(7))
    val mono: Op = Add(1)
    var s = 0L
    var i = 0
    while (i < n) {
        s += ops[i % 3].apply(i)
        s += mono.apply(i)
        i += 2
    }
    return s
}
