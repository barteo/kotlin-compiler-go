// Boxed collections: HashMap put and get, ArrayList growth, iteration
// and sorting.
fun main() {
    val start = System.nanoTime()
    val m = HashMap<Int, Int>()
    for (i in 0 until 200_000) m[i * 7] = i
    var hits = 0L
    for (i in 0 until 400_000) {
        val v = m[i * 7 / 2]
        if (v != null) hits += v
    }
    val words = HashMap<String, Int>()
    for (i in 0 until 100_000) {
        val k = "k" + (i % 5000)
        words[k] = (words[k] ?: 0) + 1
    }
    val list = ArrayList<Int>()
    var x = 12345
    for (i in 0 until 200_000) {
        x = x * 1103515245 + 12345
        list.add(x ushr 8)
    }
    list.sort()
    var ordered = true
    for (i in 1 until list.size) if (list[i - 1] > list[i]) ordered = false
    val evens = list.filter { it % 2 == 0 }.map { it / 2 }.sum()
    val ns = System.nanoTime() - start
    println("${m.size} $hits ${words.size} ${words["k42"]} $ordered ${list[100_000]} $evens")
    System.err.println("bench-ns $ns")
}
