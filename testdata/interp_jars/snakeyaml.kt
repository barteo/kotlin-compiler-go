// JARS: snakeyaml-2.0.jar
import org.yaml.snakeyaml.DumperOptions
import org.yaml.snakeyaml.LoaderOptions
import org.yaml.snakeyaml.Yaml
import org.yaml.snakeyaml.constructor.Constructor

class Server {
    var host: String = ""
    var port: Int = 0
    var tags: List<String> = emptyList()
}

fun main() {
    val doc = """
        name: kc
        version: 2.4
        enabled: true
        servers:
          - host: a.example
            port: 80
          - {host: b.example, port: 8080}
        notes: |
          two
          lines
        empty: ~
    """.trimIndent()
    val data = Yaml().load<Map<String, Any?>>(doc)
    println(data)
    println(data["servers"])
    println(data["version"]!!::class.simpleName)

    val opts = DumperOptions()
    opts.defaultFlowStyle = DumperOptions.FlowStyle.BLOCK
    print(Yaml(opts).dump(linkedMapOf("a" to 1, "b" to listOf("x", "y"), "c" to mapOf("d" to null))))
    println(Yaml().dump(listOf(1, 2.5, "s")).trim())

    val server = Yaml(Constructor(Server::class.java, LoaderOptions())).load<Server>("host: c.example\nport: 9000\ntags: [x, y]\n")
    println("${server.host}:${server.port} ${server.tags}")
    for (d in Yaml().loadAll("--- 1\n--- [2, 3]\n")) println(d)
}
