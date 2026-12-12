// Receivers of a builder's lambda that aren't inferred yet, as K2
// reports them.

fun <R> a(lambda: List<R>.(R) -> Unit) {}
fun <R> b(lambda: R.(List<R>) -> Unit) {}
fun <R> c(lambda: R.() -> Unit) {}
fun <T> T.extension() {}
fun <R> List<R>.add2(r: R) {}
val <T> T.genericLambda: T.((T) -> Unit) -> Unit get() = {}
fun use(p: Any?) {}

fun valid() {
    // The package's use, not the standard library's Closeable.use on
    // the unfixed List<R> receiver, which can't take it.
    a {
        use(1)
        add2("")
    }
}

fun stubReceiver() {
    a { // ERROR cannot infer type for type parameter 'R'
        this.get(0).extension() // ERROR the type of a receiver hasn't been inferred yet
        use(this.get(0)::extension) // ERROR the type of a receiver hasn't been inferred yet
        use(it::extension) // ERROR the type of a receiver hasn't been inferred yet
    }
}

fun unknownReceiver() {
    // R in List<R> too: K2's unknown type for the receiver parameter,
    // which a written this is reported as and an implicit one isn't.
    b { // ERROR cannot infer type for receiver parameter
        hashCode()
        this.hashCode() // ERROR cannot infer type for receiver parameter
        extension() // ERROR unresolved reference: extension
        genericLambda { } // ERROR unresolved reference: genericLambda
    }
    // R fixed first: its type parameter isn't inferred.
    c { // ERROR cannot infer type for type parameter 'R'
        hashCode()
        this.hashCode() // ERROR cannot infer type for type parameter 'R'
    }
}
