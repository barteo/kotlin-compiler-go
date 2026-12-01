// JARS: gson-2.10.jar
import com.google.gson.GsonBuilder
import com.google.gson.Gson
import com.google.gson.JsonParser
import com.google.gson.annotations.SerializedName
import com.google.gson.reflect.TypeToken

class Point(val x: Int, val y: Int)

class Shape(
    val name: String,
    @SerializedName("pts") val points: List<Point>,
    val tags: Map<String, Int>,
    val closed: Boolean,
    val area: Double?,
)

fun main() {
    val gson = Gson()
    val shape = Shape("tri", listOf(Point(0, 0), Point(4, 0), Point(0, 3)), linkedMapOf("a" to 1, "b" to 2), true, null)
    val json = gson.toJson(shape)
    println(json)

    val back = gson.fromJson(json, Shape::class.java)
    println("${back.name} ${back.points.size} ${back.points[2].y} ${back.tags} ${back.closed} ${back.area}")

    val listType = object : TypeToken<List<Point>>() {}.type
    val pts: List<Point> = gson.fromJson("""[{"x":1,"y":2},{"x":3,"y":4}]""", listType)
    println(pts.joinToString { "(${it.x},${it.y})" })

    val tree = JsonParser.parseString("""{"a":[1,2.5,"s",null,true],"b":{"c":-7}}""").asJsonObject
    println(tree.getAsJsonArray("a").size())
    println(tree.getAsJsonObject("b").get("c").asInt)
    println(tree)

    val pretty = GsonBuilder().setPrettyPrinting().serializeNulls().create()
    println(pretty.toJson(mapOf("k" to listOf(1, 2), "n" to null)))

    println(gson.toJson(arrayOf(1L, Long.MAX_VALUE)))
    println(gson.toJson("quote\" <tag> & é"))
    val m: Map<String, Any> = gson.fromJson("""{"i":1,"d":2.5,"l":[true]}""", object : TypeToken<Map<String, Any>>() {}.type)
    println(m)
}
