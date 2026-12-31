package app

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// Properties of Collection, which the plugin writes with the
// ArrayListSerializer whatever the collection is, and reads as a list.
@Serializable
class CollectionProps(
    val c: Collection<Int>,
    val n: Collection<String>? = null,
    val nested: List<Collection<Long>> = emptyList(),
)

fun gaps7() {
    println(CollectionProps.serializer().descriptor)
    val c = CollectionProps(linkedSetOf(3, 1, 2), ArrayDeque(listOf("a", "b")), listOf(setOf(4L), listOf(5L)))
    val s = Json.encodeToString(CollectionProps.serializer(), c)
    println("collections: $s")
    val back = Json.decodeFromString(CollectionProps.serializer(), s)
    println("collections: ${back.c} ${back.c::class.simpleName} ${back.n} ${back.nested}")
    println("collections: " + Json.encodeToString(CollectionProps.serializer(), CollectionProps(emptyList())))
}
