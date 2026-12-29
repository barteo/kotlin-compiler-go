class Response(val size: Int?, val headers: Long?)

fun total(r: Response?): Long = (r?.size ?: 0) + (r?.headers ?: 0)

fun orZero(l: Long?): Long = l ?: 0

fun plusOne(l: Long?) = 1 + (l ?: -1)

fun shorts(s: Short?) = (s ?: 2) * 3

// An Int?'s literal stays an Int where a Long is expected.
fun mixed(sum: Long, o: String?): Long = sum * 31 + (o?.length ?: 0)

fun newer(v: Long, kept: Int?): Boolean = v >= (kept ?: 0)

fun main() {
    println(total(Response(3, 4)))
    println(total(null))
    println(orZero(null))
    println(plusOne(5))
    println(plusOne(null))
    println(shorts(null))
    println(mixed(2, null))
    println(mixed(2, "abc"))
    println(newer(3, null))
    println(newer(3, 4))
}
