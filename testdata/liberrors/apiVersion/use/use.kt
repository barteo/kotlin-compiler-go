// kotlinc: -api-version 2.3
import av.*

fun use(h: Holder) {
    println(newFun()) // the other overload
    println(oldFun())
    println(h.newMember()) // ERROR unresolved reference
    println(h.newProp) // ERROR unresolved reference
    println(newTop) // ERROR unresolved reference
    println(Holder(1)) // ERROR takes 1
    println(Holder())
}

fun types(c: NewClass): NewAlias = "" // ERROR only available in Kotlin 2.4

fun ctor() = NewClass() // ERROR only available in Kotlin 2.4

fun alias(): Any = listOf<NewAlias>() // ERROR only available in Kotlin 2.4

// A standard library annotation class newer than the API version.
class Eq {
    override fun equals(@EqualityBound(Eq::class) other: Any?) = false // ERROR only available in Kotlin 2.5
}

val eqLit = EqualityBound::class // ERROR only available in Kotlin 2.5
