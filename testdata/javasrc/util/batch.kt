package util

import java.util.function.Consumer

// A Java List<Object[]> parameter takes a List<Array<Long>>, as Spring's
// JdbcTemplate.batchUpdate does, and an invariant Consumer<Object[]> a
// Consumer<Array<Any>> or a Consumer<Array<out Any>>.
fun batchDemo() {
    val ids = listOf(1L, 2L, 3L)
    val rows: List<Array<Long>> = ids.map { arrayOf(it, it * 10) }
    print(Batch.run(rows))
    print(" " + Batch.run(ids.map { arrayOf(it) }))
    print(" " + Batch.names(listOf(arrayOf("a", "b"), arrayOf("c"))))
    print(" " + Batch.grid(listOf(arrayOf(arrayOf("p", "q")))))
    print(" " + Batch.sizes(mapOf("a" to arrayOf(1, 2, 3))))
    Batch.each(Consumer<Array<Any>> { print(" " + it.size) })
    Batch.each(Consumer<Array<out Any>> { print(" " + it[0]) })
    println()
}
