// Arguments that are calls with lambdas, next to a trailing lambda, choose
// between a member and an extension by the class they return: the member
// items(count: Int) can't take list.filter { }.
class Row(val id: String, val tags: List<String> = emptyList())

class Scope {
    val out = StringBuilder()
    fun items(count: Int, key: ((Int) -> Any)? = null, content: (Int) -> Unit) {
        for (i in 0 until count) { out.append("#$i ${key?.invoke(i)};"); content(i) }
    }
    fun group(name: String, content: () -> Unit) { out.append("group $name;"); content() }
}

fun <T> Scope.items(items: List<T>, key: ((T) -> Any)? = null, content: (T) -> Unit) {
    for (t in items) { out.append("${key?.invoke(t)};"); content(t) }
}
fun Scope.group(rows: Map<String, Row>, content: () -> Unit) { out.append("map ${rows.size};"); content() }

class Holder(val rows: List<Row>)

fun explicit(s: Scope, h: Holder) {
    s.items(h.rows.filter { it.id != "b" }, key = { "k" + it.id }) { r -> s.out.append(r.id + ",") }
}
fun Scope.implicit(rows: List<Row>) {
    items(rows.distinctBy { it.id }) { r -> out.append(r.id + ",") }
    items(rows.filter { it.id > "a" }.map { it.id.length }) { n -> out.append("${n + 1},") }
    items(rows.flatMap { it.tags }.sortedBy { it }, key = { it }) { t -> out.append(t.uppercase() + ",") }
}
fun member(s: Scope, rows: List<Row>) {
    s.items(rows.count { it.id == "a" }) { i -> s.out.append("${i + 1},") }
    s.items(rows.sumOf { it.id.length }, key = { it * 2 }) { i -> s.out.append("$i,") }
    s.group(rows.joinToString { it.id }) { s.out.append("in,") }
    s.group(rows.associateBy { it.id }) { s.out.append("in,") }
}

fun main() {
    val rows = listOf(Row("a", listOf("y", "x")), Row("b"), Row("a"))
    for (f in listOf<(Scope) -> Unit>({ explicit(it, Holder(rows)) }, { it.implicit(rows) }, { member(it, rows) })) {
        val s = Scope()
        f(s)
        println(s.out)
    }
}
