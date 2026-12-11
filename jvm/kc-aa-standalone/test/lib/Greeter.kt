package fixture.lib

/** The test's library: a class of a jar on the source module's class path. */
class Greeter(private val name: String) {
    fun greet(): String = "Hello, $name"
}

/** A declaration only a friend module sees. */
internal fun secret(): Int = 42
