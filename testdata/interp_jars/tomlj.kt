// JARS: tomlj-1.0.0.jar antlr4-runtime-4.7.2.jar
import org.tomlj.Toml

const val DOC = """
# A config file.
title = "TOML example"
version = 3
ratio = 0.75
enabled = true

[owner]
name = "Tom"
langs = ["kotlin", "go", "java"]

[database]
ports = [8000, 8001, 8002]
limits = { cpu = 2, mem = "4G" }
server.host = "10.0.0.1"

[[fruits]]
name = "apple"
varieties = ["red", "green"]

[[fruits]]
name = "banana"
"""

fun main() {
    val r = Toml.parse(DOC)
    println("errors: " + r.errors().size)
    println(r.getString("title") + " " + r.getLong("version") + " " + r.getDouble("ratio") + " " + r.getBoolean("enabled"))
    println(r.getString("owner.name") + " " + r.getArray("owner.langs")!!.toList())
    println(r.getArray("database.ports")!!.getLong(1).toString() + " " + r.getTable("database.limits")!!.getString("mem"))
    println(r.getString("database.server.host") + " " + r.contains("database.server") + " " + r.contains("nope"))
    val fruits = r.getArray("fruits")!!
    for (i in 0 until fruits.size()) {
        val f = fruits.getTable(i)
        println("fruit " + f.getString("name") + " " + f.getArray("varieties")?.toList())
    }
    println(r.keySet().sorted())
    println(r.dottedKeySet().sorted())
    println(r.getTable("database.limits")!!.toJson().trim())
    println(r.inputPositionOf("version"))

    val bad = Toml.parse("a = 1\na = 2\nb = [1, \n c = \"unterminated\n")
    for (e in bad.errors()) println("error: " + e.toString())
}
