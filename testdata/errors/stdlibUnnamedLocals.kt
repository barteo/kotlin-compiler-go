fun g(): Boolean = false

fun f() {
    val _ = g()
    val _ = g()
    var _ = g() // ERROR 'var' properties require a name
    val _ by lazy { 10 } // ERROR delegated properties require a name
    val _: Int // ERROR property must be initialized
    val `_` = 1 // ERROR conflicting declarations
    val `_` = 2 // ERROR conflicting declarations
    val y = _ // ERROR can be used only in back-ticks
}
