// Benchmark nbody: see bench/vm/README.md. Args: [n] [reps]. Each rep prints
// bench=nbody n=<n> ops=<logical ops> ns=<time> result=<checksum>.
fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 200000
    val reps = if (args.size > 1) args[1].toInt() else 1
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(n)
        val t1 = System.nanoTime()
        println("bench=nbody n=" + n + " ops=" + (n.toLong()) + " ns=" + (t1 - t0) + " result=" + res)
    }
}

// N-body: double arithmetic and field access on five bodies; ops are
// steps.
class Body(var x: Double, var y: Double, var z: Double, var vx: Double, var vy: Double, var vz: Double, val m: Double)

fun work(n: Int): Long {
    val bs = arrayOf(
        Body(0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 39.47),
        Body(4.84, -1.16, -0.10, 0.60, 2.81, -0.02, 0.037),
        Body(8.34, 4.12, -0.40, -1.01, 1.82, 0.008, 0.011),
        Body(12.89, -15.11, -0.22, 1.08, 0.86, -0.01, 0.0017),
        Body(15.37, -25.91, 0.17, 0.97, 0.59, -0.03, 0.002),
    )
    val dt = 0.01
    repeat(n) {
        for (i in bs.indices) {
            val a = bs[i]
            for (j in i + 1 until bs.size) {
                val b = bs[j]
                val dx = a.x - b.x
                val dy = a.y - b.y
                val dz = a.z - b.z
                val d2 = dx * dx + dy * dy + dz * dz
                val mag = dt / (d2 * Math.sqrt(d2))
                a.vx -= dx * b.m * mag; a.vy -= dy * b.m * mag; a.vz -= dz * b.m * mag
                b.vx += dx * a.m * mag; b.vy += dy * a.m * mag; b.vz += dz * a.m * mag
            }
        }
        for (b in bs) {
            b.x += dt * b.vx; b.y += dt * b.vy; b.z += dt * b.vz
        }
    }
    var e = 0.0
    for (b in bs) e += 0.5 * b.m * (b.vx * b.vx + b.vy * b.vy + b.vz * b.vz)
    return (e * 1e9).toLong()
}
