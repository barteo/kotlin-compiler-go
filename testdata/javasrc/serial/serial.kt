package serial

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.ObjectInputStream
import java.io.ObjectOutputStream

// Lambdas, references and function values converted to a Java interface
// that extends Serializable survive serialization, as kotlinc's do.
private fun roundTrip(o: Any): Any {
    val bytes = ByteArrayOutputStream()
    ObjectOutputStream(bytes).use { it.writeObject(o) }
    return ObjectInputStream(ByteArrayInputStream(bytes.toByteArray())).readObject()
}

private fun twice(x: Int) = x * 2

class Suffix(val s: String) : java.io.Serializable {
    fun add(x: String) = x + s
}

private fun <T, R> check(f: SerFn<T, R>, value: T): R {
    @Suppress("UNCHECKED_CAST")
    return SerFn.call(roundTrip(f) as SerFn<T, R>, value)
}

fun serialDemo() {
    val k = 3
    val suffix = Suffix("?")
    val f: (Int) -> Int = @JvmSerializableLambda { it + 100 }
    println(listOf(
        check(SerFn<Int, Int> { it + 1 }, 1),
        check(SerFn<Int, Int> { it * k }, 2),
        check(SerFn(::twice), 4),
        check(SerFn(suffix::add), "a"),
        check(SerFn(f), 5),
    ))
}
