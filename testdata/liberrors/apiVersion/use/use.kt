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
