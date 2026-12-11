// The branches of an if or a when assigned to a property of a builder's
// variable's type join its inference, as in K2: their calls' variables
// are inferred with the builder's.

interface Box<T> {
    var x: T
}

fun <Z> buildBox(block: Box<Z>.() -> Unit): Box<Z> = TODO()

fun ifValue(c: Boolean): Box<Collection<Int>> = buildBox {
    x = if (c) listOf() else emptySet()
    x = setOf(42)
}

fun whenValue(c: Boolean) = buildBox {
    x = when {
        c -> listOf()
        else -> emptyList()
    }
    x = listOf(42)
}

fun mismatch(c: Boolean): Box<List<Int>> = buildBox {
    x = if (c) listOf() else emptySet() // ERROR type mismatch: inferred type is Collection<Int> but List<Int> was expected
}
