// MUTABLE_PROPERTY_WITH_CAPTURED_TYPE: a reference to a var through a
// receiver that projects a type parameter the var's type mentions.
class Generic<T>
class Klass<T> {
    var mutableProperty: Generic<T> = Generic()
    val ro: Generic<T> = Generic()
    var plain: Int = 0
    var t: T? = null
}
class Two<A, B> { var b: B? = null }
fun test(k: Klass<*>) {
    val a = Klass<*>::mutableProperty // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val b = Klass<out Number>::mutableProperty // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val c = Klass<in Int>::mutableProperty // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val d = Klass<*>::t // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val e = k::mutableProperty // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val f = Two<Int, *>::b // MUTABLE_PROPERTY_WITH_CAPTURED_TYPE
    val g = Two<*, Int>::b
    val h = Klass<*>::ro
    val i = Klass<*>::plain
    val j = Klass<Int>::mutableProperty
    @Suppress("MUTABLE_PROPERTY_WITH_CAPTURED_TYPE")
    val l = Klass<*>::mutableProperty
    println(listOf(a, b, c, d, e, f, g, h, i, j, l))
}
