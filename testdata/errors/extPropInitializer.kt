// An extension property can't have an initializer, but is still declared,
// with the initializer's type, as kotlinc does: its uses resolve.
val String.bd = this + "!" // ERROR 'this' is not defined
var Int.counter = 0 // ERROR extension property cannot be initialized
val String.typed: Int = "" // ERROR type mismatch
class K {
    val String.member = 1 // ERROR extension property cannot be initialized
    fun use() = "x".member + 1
}
interface Descriptor
val Descriptor.name = "123" // ERROR extension property cannot be initialized
fun <D : Descriptor> use(d: D) {
    1.counter = 2
    val n: Int = 3.counter
    val i: Int = "s".typed
    d.name.length
}
