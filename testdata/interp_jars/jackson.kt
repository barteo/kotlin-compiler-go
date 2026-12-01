// JARS: jackson-databind-2.16.1.jar jackson-core-2.16.1.jar jackson-annotations-2.16.1.jar
import com.fasterxml.jackson.annotation.JsonProperty
import com.fasterxml.jackson.core.type.TypeReference
import com.fasterxml.jackson.databind.ObjectMapper
import com.fasterxml.jackson.databind.SerializationFeature

class Item {
    var id: Int = 0
    @JsonProperty("label") var name: String = ""
    var price: Double = 0.0
    var tags: List<String> = emptyList()
    var active: Boolean = false
}

fun main() {
    val mapper = ObjectMapper()
    val tree = mapper.readTree("""{"a":[1,2.5,"s",null,true],"b":{"c":-7,"d":"x"}}""")
    println(tree.get("a").size())
    println(tree.get("a").get(1).asDouble())
    println(tree.path("b").path("c").asInt())
    println(tree.path("b").path("missing").isMissingNode)
    println(tree)
    println(tree.fieldNames().asSequence().toList())

    val item = Item().apply { id = 7; name = "widget"; price = 9.5; tags = listOf("x", "y"); active = true }
    val json = mapper.writeValueAsString(item)
    println(json)
    val back = mapper.readValue(json, Item::class.java)
    println("${back.id} ${back.name} ${back.price} ${back.tags} ${back.active}")

    val items: List<Item> = mapper.readValue("""[{"id":1,"label":"a"},{"id":2,"label":"b","tags":["t"]}]""", object : TypeReference<List<Item>>() {})
    println(items.joinToString { "${it.id}:${it.name}:${it.tags}" })

    println(mapper.writeValueAsString(mapOf("k" to listOf(1, 2), "n" to null, "s" to "q\"<")))
    println(mapper.writerWithDefaultPrettyPrinter().writeValueAsString(mapOf("a" to 1, "b" to mapOf("c" to true))))
    val m: Map<String, Any?> = mapper.readValue("""{"i":1,"big":12345678901,"d":2.5,"l":[true],"n":null}""", object : TypeReference<Map<String, Any?>>() {})
    println("$m ${m["big"]!!::class.simpleName}")
    val node = mapper.createObjectNode().put("x", 1).put("y", "z")
    node.putArray("arr").add(1).add("two")
    println(mapper.writeValueAsString(node))
    println(mapper.copy().enable(SerializationFeature.INDENT_OUTPUT).writeValueAsString(listOf(1)))
    try {
        mapper.readTree("{bad")
    } catch (e: Exception) {
        println(e::class.simpleName)
    }
}
