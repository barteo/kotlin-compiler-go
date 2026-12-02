// Double arithmetic and field access: the n-body simulation of five
// planets, stepped 200k times.
import kotlin.math.sqrt

class Body(var x: Double, var y: Double, var z: Double, var vx: Double, var vy: Double, var vz: Double, val mass: Double)

const val PI = 3.141592653589793
const val SOLAR_MASS = 4 * PI * PI
const val DAYS_PER_YEAR = 365.24

fun bodies(): Array<Body> = arrayOf(
    Body(0.0, 0.0, 0.0, 0.0, 0.0, 0.0, SOLAR_MASS),
    Body(4.84143144246472090e+00, -1.16032004402742839e+00, -1.03622044471123109e-01,
        1.66007664274403694e-03 * DAYS_PER_YEAR, 7.69901118419740425e-03 * DAYS_PER_YEAR, -6.90460016972063023e-05 * DAYS_PER_YEAR,
        9.54791938424326609e-04 * SOLAR_MASS),
    Body(8.34336671824457987e+00, 4.12479856412430479e+00, -4.03523417114321381e-01,
        -2.76742510726862411e-03 * DAYS_PER_YEAR, 4.99852801234917238e-03 * DAYS_PER_YEAR, 2.30417297573763929e-05 * DAYS_PER_YEAR,
        2.85885980666130812e-04 * SOLAR_MASS),
    Body(1.28943695621391310e+01, -1.51111514016986312e+01, -2.23307578892655734e-01,
        2.96460137564761618e-03 * DAYS_PER_YEAR, 2.37847173959480950e-03 * DAYS_PER_YEAR, -2.96589568540237556e-05 * DAYS_PER_YEAR,
        4.36624404335156298e-05 * SOLAR_MASS),
    Body(1.53796971148509165e+01, -2.59193146099879641e+01, 1.79258772950371181e-01,
        2.68067772490389322e-03 * DAYS_PER_YEAR, 1.62824170038242295e-03 * DAYS_PER_YEAR, -9.51592254519715870e-05 * DAYS_PER_YEAR,
        5.15138902046611451e-05 * SOLAR_MASS),
)

fun offset(bs: Array<Body>) {
    var px = 0.0
    var py = 0.0
    var pz = 0.0
    for (b in bs) {
        px += b.vx * b.mass
        py += b.vy * b.mass
        pz += b.vz * b.mass
    }
    bs[0].vx = -px / SOLAR_MASS
    bs[0].vy = -py / SOLAR_MASS
    bs[0].vz = -pz / SOLAR_MASS
}

fun energy(bs: Array<Body>): Double {
    var e = 0.0
    for (i in bs.indices) {
        val b = bs[i]
        e += 0.5 * b.mass * (b.vx * b.vx + b.vy * b.vy + b.vz * b.vz)
        for (j in i + 1 until bs.size) {
            val c = bs[j]
            val dx = b.x - c.x
            val dy = b.y - c.y
            val dz = b.z - c.z
            e -= b.mass * c.mass / sqrt(dx * dx + dy * dy + dz * dz)
        }
    }
    return e
}

fun advance(bs: Array<Body>, dt: Double) {
    for (i in bs.indices) {
        val b = bs[i]
        for (j in i + 1 until bs.size) {
            val c = bs[j]
            val dx = b.x - c.x
            val dy = b.y - c.y
            val dz = b.z - c.z
            val d2 = dx * dx + dy * dy + dz * dz
            val mag = dt / (d2 * sqrt(d2))
            b.vx -= dx * c.mass * mag
            b.vy -= dy * c.mass * mag
            b.vz -= dz * c.mass * mag
            c.vx += dx * b.mass * mag
            c.vy += dy * b.mass * mag
            c.vz += dz * b.mass * mag
        }
    }
    for (b in bs) {
        b.x += dt * b.vx
        b.y += dt * b.vy
        b.z += dt * b.vz
    }
}

fun main() {
    val start = System.nanoTime()
    val bs = bodies()
    offset(bs)
    val before = energy(bs)
    repeat(200_000) { advance(bs, 0.01) }
    val after = energy(bs)
    val ns = System.nanoTime() - start
    println(String.format("%.9f %.9f", before, after))
    System.err.println("bench-ns $ns")
}
