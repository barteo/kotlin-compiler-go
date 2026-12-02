// Calls: naive recursive fib(30), three times.
fun fib(n: Int): Int = if (n < 2) n else fib(n - 1) + fib(n - 2)

fun main() {
    val start = System.nanoTime()
    var sum = 0
    repeat(3) { sum += fib(30) }
    val ns = System.nanoTime() - start
    println(sum)
    System.err.println("bench-ns $ns")
}
