// @JvmSerializableLambda: a lambda of a class of its own that extends
// kotlin.jvm.internal.Lambda, Serializable, with the lambda's annotations
// on invoke and its metadata, which reflect() reads.
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.ObjectInputStream
import java.io.ObjectOutputStream
import java.io.Serializable
import kotlin.reflect.jvm.reflect

annotation class Tag(val value: String)

fun <T> roundTrip(x: T): T {
    val bytes = ByteArrayOutputStream()
    ObjectOutputStream(bytes).use { it.writeObject(x) }
    @Suppress("UNCHECKED_CAST")
    return ObjectInputStream(ByteArrayInputStream(bytes.toByteArray())).use { it.readObject() as T }
}

fun adder(n: Int): (Int) -> Int = @JvmSerializableLambda { it + n }

fun counter(): () -> Int {
    var count = 0
    val f = @JvmSerializableLambda { ++count }
    return f
}

val tagged = @JvmSerializableLambda @Tag("t") { s: String -> s.length }
val times: String.(Int) -> String = @JvmSerializableLambda { n -> this.repeat(n) }
val anon = @JvmSerializableLambda fun(a: Int, b: Int): Int = a * b

@OptIn(kotlin.reflect.jvm.ExperimentalReflectionOnLambdas::class)
fun main() {
    val add = adder(2)
    println(add is Serializable)
    println(roundTrip(add)(40))
    val count = counter()
    println(count())
    val copy = roundTrip(count)
    println("${copy()} ${count()}")
    println(tagged)
    println(roundTrip(tagged)("abc"))
    println("ab".times(3))
    println(roundTrip(times)("x", 2))
    println(roundTrip(anon)(6, 7))
    val invoke = tagged.javaClass.declaredMethods.first { it.name == "invoke" && it.parameterTypes[0] == String::class.java }
    println(invoke.getAnnotation(Tag::class.java)?.value)
    println(tagged.reflect()?.parameters?.map { it.name })
    println(add.javaClass.superclass.name)
    val plain = { x: Int -> x }
    println(plain is Serializable)
}
