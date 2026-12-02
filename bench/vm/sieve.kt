// Primitive array loops: a sieve of Eratosthenes to 2M, five times, and
// the sum of a 1M-element IntArray, twenty times.
fun sieve(n: Int): Int {
    val composite = BooleanArray(n + 1)
    var count = 0
    for (i in 2..n) {
        if (composite[i]) continue
        count++
        var j = i.toLong() * i
        while (j <= n) {
            composite[j.toInt()] = true
            j += i
        }
    }
    return count
}

fun main() {
    val start = System.nanoTime()
    var primes = 0
    repeat(5) { primes += sieve(2_000_000) }
    val a = IntArray(1_000_000) { it % 1000 }
    var sum = 0L
    repeat(20) {
        for (i in a.indices) {
            a[i] = a[i] + 1
            sum += a[i]
        }
    }
    val ns = System.nanoTime() - start
    println("$primes $sum")
    System.err.println("bench-ns $ns")
}
