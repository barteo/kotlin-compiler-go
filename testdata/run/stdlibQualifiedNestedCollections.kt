// The nested types of the standard library's collection types, by their
// qualified names: kotlin.collections.Map.Entry and MutableMap.MutableEntry.
fun first(m: Map<String, Int>): kotlin.collections.Map.Entry<String, Int> = m.entries.first()

fun main() {
    val e = first(mapOf("a" to 1))
    println("${e.key} ${e.value}")
    val any: Any = e
    println((any as kotlin.collections.Map.Entry<*, *>).key)
    val m: kotlin.collections.MutableMap.MutableEntry<String, Int> = hashMapOf("b" to 2).entries.first()
    m.setValue(3)
    println(m)
    println(kotlin.collections.Map.Entry::class.java.name)
    println(kotlin.collections.MutableMap.MutableEntry::class.java.name)
    println(any is kotlin.collections.Map.Entry<*, *>)
}
