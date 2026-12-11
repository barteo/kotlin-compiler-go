// A builder's lambda whose variables nothing infers: the calls in it
// report theirs, as in K2, and the elvis's own variable is left
// uninferred, not an internal error.

interface Box<T> {
    var x: T
}

fun <Z> buildBox(block: Box<Z>.() -> Unit): Box<Z> = TODO()
fun <R> runIf(c: Boolean, f: () -> R): R? = null

fun valid(): Box<List<Int>> = buildBox {
    x = runIf(true) { listOf(1) } ?: listOf()
}

fun uninferred() {
    buildBox { // ERROR cannot infer type for type parameter 'Z'
        x = runIf(true) { listOf() } ?: listOf() // ERROR cannot infer type for type parameter
    }
}
