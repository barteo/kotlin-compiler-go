// kotlinc inlines the lambda, which kc's backend doesn't: the function
// uses its parameter other than by invoking it. The suspend call in it is
// a feature kc doesn't support, not an error.
inline fun test(c: () -> Unit) {
    c.invoke()
}

suspend fun calculate() = "OK"

suspend fun box() {
    test {
        calculate() // ERROR kc doesn't inline the lambda
    }
}
