// A lambda's parameter of its call's variable R that only a builder's
// variable S below it gives a type keeps R unfixed, as K2 checks the
// lambda: its members are unresolved, and S, which only bounds from above
// give a type, isn't fixed for them, but inferred from what comes after.
// With S above R, R is fixed to S's bound; with a lower bound S is fixed
// on demand.

class Controller<T> {
    fun yield(t: T): Boolean = true
    fun get(): T = TODO()
}

fun <S> generate(g: Controller<S>.() -> Unit): S = TODO()

fun bar(x: CharSequence) {}
fun bar2(x: String) {}
fun <R> myWith(r: R, b: (R) -> Unit) {}
fun <R> foo(w: R, x: (R) -> R): R = TODO()
fun <Q> materialize(): Q = TODO()

fun below() {
    generate {
        bar(get())
        myWith(get()) { it.length } // ERROR unresolved reference: length
        yield("")
    }.length
}

fun memberFirst() {
    generate {
        bar(get())
        get().length // fixes S on demand, to CharSequence
        myWith(get()) { it.length }
        yield("")
    }.length
}

fun noBounds() {
    generate {
        myWith(get()) { it.hashCode() } // ERROR the type of a receiver hasn't been inferred yet
        yield("")
    }.length
}

fun above() {
    generate {
        bar2(get())
        yield(foo(materialize()) { it.length.toString() })
    }
}

fun fixedOnDemand() {
    generate {
        yield(1)
        myWith(get()) { it.inc() }
        yield("") // ERROR type mismatch: inferred type is String but Int was expected
    }
}
