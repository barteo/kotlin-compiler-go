import java.util.TreeMap
import java.util.function.BiConsumer

// A map's forEach given a function value of two parameters is Java's,
// which takes a BiConsumer: the extension takes one of an entry.
fun each(m: Map<Long, String>, f: (Long, String) -> Unit) = m.forEach(f)
fun eachMutable(m: MutableMap<Long, String>, f: (Long, String) -> Unit) = m.forEach(f)
fun eachTree(m: TreeMap<Long, String>, f: (Long, String) -> Unit) = m.forEach(f)
fun entries(m: Map<Long, String>, f: (Map.Entry<Long, String>) -> Unit) = m.forEach(f)
fun consumer(m: Map<Long, String>, f: BiConsumer<Long, String>) = m.forEach(f)
fun <K, V> generic(m: Map<K, V>, f: (K, V) -> Unit) = m.forEach(f)
fun list(xs: List<String>, f: (String) -> Unit) = xs.forEach(f)

class Table(private val rows: Map<Long, String>) {
    private val visit: (Long, String) -> Unit = { k, v -> println("row $k $v") }
    fun visitAll() = rows.forEach(visit)
}

fun main() {
    val m = mapOf(1L to "a", 2L to "b")
    each(m) { k, v -> println("each $k $v") }
    eachMutable(m.toMutableMap()) { k, v -> println("mutable $k $v") }
    eachTree(TreeMap(m)) { k, v -> println("tree $k $v") }
    entries(m) { println("entry ${it.key} ${it.value}") }
    consumer(m) { k, v -> println("consumer $k $v") }
    generic(m) { k, v -> println("generic $k $v") }
    list(listOf("x")) { println("list $it") }
    Table(m).visitAll()
}
