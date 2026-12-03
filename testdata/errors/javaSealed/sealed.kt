// Java's sealed classes and interfaces in Kotlin 2.5: a when over a
// sealed class that isn't abstract must cover the class itself, which
// can be instantiated; an abstract one can't; a sealed interface isn't
// a functional interface.

fun open(o: Open) {
    when (o) { // ERROR 'when' expression must be exhaustive
        is Open.Sub -> {}
        is Open.Sub2 -> {}
    }
    when (o) {
        is Open.Sub -> {}
        is Open -> {}
    }
}

fun abstract(a: Abstract) {
    when (a) {
        is Abstract.Sub -> {}
    }
}

fun accept(f: Face) {}

fun test() {
    Open()
    Abstract() // ERROR sealed types cannot be instantiated
    accept(Face {}) // ERROR Face
    accept({}) // ERROR Face
}
