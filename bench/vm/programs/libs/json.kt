// JARS: kotlinx-serialization-json-jvm-1.6.2.jar kotlinx-serialization-core-jvm-1.6.2.jar
// Benchmark json: kotlinx-serialization-json, a Kotlin library: parse a
// generated JSON document of <n> records into a JsonElement tree, walk
// it, build a new tree with the builders and print both back to text.
// Args: [n] [reps]; each rep prints
// bench=json n=<n> ops=<records> ns=<time> result=<checksum>.
import kotlinx.serialization.json.*

fun document(n: Int): String {
    val sb = StringBuilder("{\"version\":3,\"records\":[")
    for (i in 0 until n) {
        if (i > 0) sb.append(',')
        sb.append("{\"id\":").append(i)
            .append(",\"name\":\"user ").append(i).append(" \\\"q\\\"\"")
            .append(",\"score\":").append(i * 0.25)
            .append(",\"active\":").append(i % 3 != 0)
            .append(",\"tags\":[\"t").append(i % 5).append("\",\"g").append(i % 11).append("\"]")
            .append(",\"address\":{\"city\":\"C").append(i % 50).append("\",\"zip\":").append(10000 + i).append(",\"geo\":null}}")
    }
    sb.append("]}")
    return sb.toString()
}

fun work(text: String): Long {
    val root = Json.parseToJsonElement(text).jsonObject
    val records = root["records"]!!.jsonArray
    var sum = root["version"]!!.jsonPrimitive.int.toLong()
    val byCity = HashMap<String, Int>()
    for (r in records) {
        val o = r.jsonObject
        sum += o["id"]!!.jsonPrimitive.long
        sum += o["name"]!!.jsonPrimitive.content.length
        sum += (o["score"]!!.jsonPrimitive.double * 4).toLong()
        if (o["active"]!!.jsonPrimitive.boolean) sum++
        sum += o["tags"]!!.jsonArray.size
        val city = o["address"]!!.jsonObject["city"]!!.jsonPrimitive.content
        byCity[city] = (byCity[city] ?: 0) + 1
    }
    val summary = buildJsonObject {
        put("count", records.size)
        putJsonArray("cities") {
            for ((c, k) in byCity.entries.sortedBy { it.key }) addJsonObject { put("city", c); put("n", k) }
        }
    }
    sum += summary.toString().length
    sum += root.toString().length
    return sum
}

fun main(args: Array<String>) {
    val n = if (args.isNotEmpty()) args[0].toInt() else 5000
    val reps = if (args.size > 1) args[1].toInt() else 1
    val text = document(n)
    for (r in 0 until reps) {
        val t0 = System.nanoTime()
        val res = work(text)
        val t1 = System.nanoTime()
        println("bench=json n=" + n + " ops=" + n + " ns=" + (t1 - t0) + " result=" + res)
    }
}
