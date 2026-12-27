package interop

// Kotlin classes whose supertypes' type arguments are a function type, an
// array and a typealias, which Java subclasses extend: they see the member
// classes inherited through them (FnHandlers, ArrayHandlers, AliasHandlers),
// and the Kotlin properties of function type, invoked on them, written or
// implicit receivers.
open class Handlers<T>(val value: T) {
    open class Entry(val name: String) {
        fun describe() = "entry $name"
    }
    inner class Slot {
        fun get(): T = value
    }
}

typealias Callback = (String) -> Int

open class KotlinFnHandlers : Handlers<(Int) -> String>({ "fn $it" })
open class KotlinArrayHandlers : Handlers<Array<String>>(arrayOf("a", "b"))
open class KotlinAliasHandlers : Handlers<Callback>({ it.length })

fun genericSupersDemo() {
    val f = FnHandlers()
    println(f.entry().describe() + " " + f.value(1))
    val a = ArrayHandlers()
    println(a.entry().describe() + " " + a.slot().get().joinToString())
    val c = AliasHandlers()
    println(c.entry().describe() + " " + c.value("abc"))
    with(f) { println(value(2)) }
    println(c.run { value("abcd") })
}
