// A @JvmSerializableLambda lambda in the program's inline function, as
// kotlinc copies it: the copies create objects of the function's own
// class, which deserializes them, unless the lambda uses the function's
// reified type parameters, when each copy regenerates the class,
// Caller$method$$inlined$f$1.

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.ObjectInputStream
import java.io.ObjectOutputStream

inline fun plain(): () -> String = @JvmSerializableLambda { "plain" }
inline fun capturing(x: String): () -> String = @JvmSerializableLambda { "cap $x" }
inline fun <reified T> reified(): () -> String = @JvmSerializableLambda { "reified " + T::class.java.simpleName }
inline fun <reified T> unusedReified(n: Int): () -> String = @JvmSerializableLambda { "unused $n" }

@Suppress("UNCHECKED_CAST")
fun roundTrip(f: () -> String): String {
    val bytes = ByteArrayOutputStream()
    ObjectOutputStream(bytes).use { it.writeObject(f) }
    val g = ObjectInputStream(ByteArrayInputStream(bytes.toByteArray())).use { it.readObject() } as () -> String
    return f() + " | " + f.javaClass.name + " | " + g() + " | " + g.javaClass.name
}

class User {
    fun use(): List<String> = listOf(roundTrip(plain()), roundTrip(capturing("m")), roundTrip(reified<Long>()))
}

fun main() {
    println(roundTrip(plain()))
    println(roundTrip(capturing("a")))
    println(roundTrip(reified<Int>()))
    println(roundTrip(reified<String>()))
    println(roundTrip(unusedReified<Int>(3)))
    User().use().forEach(::println)
}
