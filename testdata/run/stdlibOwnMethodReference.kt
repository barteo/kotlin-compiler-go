// A member that takes a fun interface gives way to an extension that takes
// a function where a reference to a method of this class fits only that.
open class Node(val name: String)
class Leaf(name: String) : Node(name)
enum class Verdict { Keep, Skip }
fun interface NodeFilter { fun head(node: Node, depth: Int): Verdict }

class Nodes(vararg leaves: Leaf) : ArrayList<Leaf>(leaves.toList()) {
    fun filter(f: NodeFilter): Nodes = Nodes(*mapIndexed { i, l -> l to f.head(l, i) }.filter { it.second == Verdict.Keep }.map { it.first }.toTypedArray())
}

open class Base { protected fun long(node: Node): Boolean = node.name.length > 1 }

class Query(private val prefix: String) : Base() {
    private fun matches(node: Node): Boolean = node.name.startsWith(prefix)
    private fun even(node: Node, depth: Int): Verdict = if (depth % 2 == 0) Verdict.Keep else Verdict.Skip
    fun extension(nodes: Nodes): List<String> = nodes.filter(::matches).map { it.name }
    fun inherited(nodes: Nodes): List<String> = nodes.filter(::long).map { it.name }
    private fun isShort(node: Node): Boolean = node.name.length == 1
    fun named(nodes: Nodes): List<String> = nodes.filter(::isShort).map { it.name }
    fun member(nodes: Nodes): List<String> = nodes.filter(::even).map { it.name }
}

fun main() {
    val nodes = Nodes(Leaf("a"), Leaf("ab"), Leaf("b"), Leaf("ba"), Leaf("a"))
    val q = Query("a")
    println(q.extension(nodes))
    println(q.inherited(nodes))
    println(q.named(nodes))
    println(q.member(nodes))
}
