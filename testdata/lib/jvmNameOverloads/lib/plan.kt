package plan

class Item(val name: String)
class Entry(val item: Item)

// The one that keeps its name is declared first.
object Plan {
    fun matches(items: List<Item>, query: String): List<String> = items.map { it.name }.filter { query in it }

    @JvmName("matchesEntries")
    fun matches(entries: List<Entry>, query: String): List<String> = matches(entries.map { it.item }, query).map { "entry $it" }
}
