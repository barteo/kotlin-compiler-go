// Kotlin 2.5 suspend converts a callable reference passed as an argument,
// but not one used as a receiver (KT-46288), as kotlinc 2.5.0 reports.

fun (suspend () -> Unit).extensionFunc() {}
fun parameterFunc(func: suspend () -> Unit) {}
fun testFunc() {}

fun main() {
    parameterFunc(::testFunc)
    (::testFunc).extensionFunc() // ERROR unresolved reference: extensionFunc, which needs a receiver of type suspend () -> Unit
}
