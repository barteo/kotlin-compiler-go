// A call in a builder's lambda whose constraints contradict the others'
// is that call's error: the builder's variable is still inferred, and the
// calls after it are checked without it.

class Controller<T> {
    fun yield(t: T): Boolean = true
}
fun <S> generate(g: Controller<S>.() -> Unit): S = TODO()
interface A<E>
interface B : A<Int>
fun <F> Controller<F>.baz(a: A<F>, f: F) {}

fun <T> bar(a: A<T>, w: T) {
    val s: T = generate {
        baz(a, w)
        if (a is B) {
            baz(a, 1) // ERROR type mismatch
            baz(a, w)
        }
    }
    generate {
        baz(a, w)
        if (a is B) {
            baz(a, 1) // ERROR type mismatch
        }
        if (a is B) {
            baz(a, w)
        }
    }
}
