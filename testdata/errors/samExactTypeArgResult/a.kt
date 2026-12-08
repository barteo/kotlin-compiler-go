// A lambda or reference converted to a Java SAM interface whose type
// argument is the Kotlin function's own type parameter returns it, as
// K2 has it, not the Java method's flexible T!: tp<String> can't take a
// String?, though a Producer<String> written so, a receiver's or one
// whose variable is inferred can.
fun nullable(): String? = null
fun <T> tp(producer: Producer<T>) {}
fun <T> tp2(t: T, producer: Producer<T>) {}
fun sp(producer: Producer<String>) {}
class Box<T> { fun tp(p: Producer<T>) {} }

fun main() {
    tp<String>(::nullable) // ERROR inferred type is String? but String was expected
    tp<String> { nullable() } // ERROR inferred type is String? but String was expected
    tp2<String>("", ::nullable) // ERROR inferred type is String? but String was expected
    tp(::nullable)
    tp<String?>(::nullable)
    sp(::nullable)
    sp { nullable() }
    Box<String>().tp(::nullable)
}
