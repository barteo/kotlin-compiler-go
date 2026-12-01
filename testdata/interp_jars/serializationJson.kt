// JARS: kotlinx-serialization-json-jvm-1.6.2.jar kotlinx-serialization-core-jvm-1.6.2.jar
import kotlinx.serialization.json.*

fun main() {
    val e = Json.parseToJsonElement("""{"name":"kc","tags":["a","b"],"n":3.5,"ok":true}""")
    val o = e.jsonObject
    println(o["name"]!!.jsonPrimitive.content)
    println(o["tags"]!!.jsonArray.size)
    println(o["n"]!!.jsonPrimitive.double)
    println(e)
    val built = buildJsonObject { put("x", 1); putJsonArray("y") { add("z") } }
    println(built)
}
