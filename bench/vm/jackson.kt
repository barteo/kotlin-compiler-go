// JARS: jackson-databind-2.16.1.jar jackson-core-2.16.1.jar jackson-annotations-2.16.1.jar
// A real library: jackson-databind writing and reading a list of POJOs,
// and parsing it as a tree, repeatedly.
import com.fasterxml.jackson.core.type.TypeReference
import com.fasterxml.jackson.databind.ObjectMapper

class Item {
    var id: Int = 0
    var name: String = ""
    var price: Double = 0.0
    var tags: List<String> = emptyList()
    var active: Boolean = false
}

fun main() {
    val start = System.nanoTime()
    val mapper = ObjectMapper()
    val items = (0 until 200).map { i ->
        Item().apply { id = i; name = "item$i"; price = i * 1.25; tags = listOf("t${i % 5}", "u${i % 3}"); active = i % 2 == 0 }
    }
    var check = 0L
    repeat(100) {
        val json = mapper.writeValueAsString(items)
        val back: List<Item> = mapper.readValue(json, object : TypeReference<List<Item>>() {})
        val tree = mapper.readTree(json)
        check += json.length + back.sumOf { it.id } + tree.size() + tree.get(7).get("name").asText().length
    }
    val ns = System.nanoTime() - start
    println(check)
    System.err.println("bench-ns $ns")
}
