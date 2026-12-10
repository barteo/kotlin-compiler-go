// kotlinc's frontend takes a lambda passed for an inline function's
// parameter for inlined even when the function misuses the parameter:
// the suspend call in it is made where the code can suspend.
inline fun test(c: () -> Unit) {
    c()
    val o = object : Runnable {
        override fun run() {
            c() // ERROR non-local returns
        }
    }
    val l = { c() } // ERROR non-local returns
    c.toString() // ERROR illegal usage
}

suspend fun calculate() = "OK"

fun builder(c: suspend () -> Unit) {}

fun box() {
    builder {
        test {
            calculate()
        }
    }
}
