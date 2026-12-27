// kotlinc: -Xlambdas=class -Xsam-conversions=class
// Lambdas, references and function values converted to interfaces that
// extend java.io.Serializable are serializable, as kotlinc compiles them:
// LambdaMetafactory.altMetafactory and the class's $deserializeLambda$.
package stdlibserializablesamclass

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.ObjectInputStream
import java.io.ObjectOutputStream
import java.io.Serializable

fun interface SerOp : Serializable { fun run(x: Int): Int }
fun interface SerMap<T> : Serializable { fun map(x: T): T }
fun interface SerText : Serializable { fun text(): String }
fun interface PlainOp { fun run(x: Int): Int }

fun roundTrip(o: Any): Any {
    val bytes = ByteArrayOutputStream()
    ObjectOutputStream(bytes).use { it.writeObject(o) }
    return ObjectInputStream(ByteArrayInputStream(bytes.toByteArray())).readObject()
}

fun inc(x: Int) = x + 1

class Scale(val k: Int) : Serializable {
    fun times(x: Int) = x * k
    fun op(): SerOp = SerOp { it * k }
    fun nested(): SerText = SerText { listOf(1, 2).map { SerOp { x -> x + k } }.joinToString { it.run(1).toString() } }
}

interface Maker {
    fun maker(k: Int): SerOp = SerOp { it - k }
}

object Registry {
    val base = 100
    fun op(): SerOp = SerOp { it + base }
}

inline fun copied(k: Int): SerOp = SerOp { it + k * 2 }

fun fromValue(f: (Int) -> Int): SerOp = SerOp(f)

fun serOp(op: SerOp) = op
fun plainOp(op: PlainOp) = op

fun shape(o: Any) = "super=${o.javaClass.superclass.name} synthetic=${o.javaClass.isSynthetic} serializable=${o is Serializable}"

fun check(name: String, o: Any, call: (Any) -> Any) {
    val result = try {
        call(roundTrip(o)).toString()
    } catch (e: Exception) {
        e.javaClass.simpleName
    }
    println("$name: $result")
}

fun main() {
    val k = 7
    val s = "!"
    val scale = Scale(3)
    check("lambda", SerOp { it + 1 }) { (it as SerOp).run(1) }
    check("captures an Int", SerOp { it + k }) { (it as SerOp).run(1) }
    check("captures a String", SerText { "x$s" }) { (it as SerText).text() }
    check("captures two", SerText { "$k$s" }) { (it as SerText).text() }
    check("generic", SerMap<String> { it + s }) { @Suppress("UNCHECKED_CAST") (it as SerMap<String>).map("a") }
    check("reference", SerOp(::inc)) { (it as SerOp).run(1) }
    check("bound reference", SerOp(scale::times)) { (it as SerOp).run(2) }
    check("this", scale.op()) { (it as SerOp).run(5) }
    check("nested", scale.nested()) { (it as SerText).text() }
    check("interface", object : Maker {}.maker(4)) { (it as SerOp).run(10) }
    check("object", Registry.op()) { (it as SerOp).run(1) }
    check("inline copy", copied(5)) { (it as SerOp).run(1) }
    check("function value", fromValue(@JvmSerializableLambda { x: Int -> x * 9 })) { (it as SerOp).run(2) }
    check("not serializable", PlainOp { it }) { (it as PlainOp).run(1) }
    var counter = 0
    check("captured var", SerOp { counter += it; counter }) { (it as SerOp).run(3) }
    println(counter)
    check("@JvmSerializableLambda", serOp(@JvmSerializableLambda { it + k })) { (it as SerOp).run(1) }
    println(shape(serOp(@JvmSerializableLambda { it + k })))
    println(shape(plainOp(@JvmSerializableLambda { it + k })))
}
