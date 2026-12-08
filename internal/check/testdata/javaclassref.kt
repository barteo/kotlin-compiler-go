// JAVA_CLASS_PROPERTY_REFERENCE_WARNING: a reference to the standard
// library's javaClass is a KProperty, not the class (an error in 2.6).
package test

class K {
    fun m() = ::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
    fun n() = this::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
    fun o() = javaClass
}

fun f(x: Any) = x::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
fun g(x: Any) = x::javaClass.get() // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
val a = Any::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
val b = String::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
val c: (Any) -> Class<Any> = Any::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
val d = 2::javaClass // JAVA_CLASS_PROPERTY_REFERENCE_WARNING
val e = "x".javaClass
val h = Any::class.java

class L {
    val javaClass = 1
    fun p() = ::javaClass
}
