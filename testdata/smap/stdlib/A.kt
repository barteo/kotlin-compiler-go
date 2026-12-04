fun f(s: String): Int {
    val a = s.let {
        it.length
    }
    val b = s.run { length }
    val c = listOf(1).map { it + 1 }
    return a + b + c.size
}
