// An inner typealias of a generic class, named through the class outside
// it, lacks the class's type arguments, as an inner class does.
class O<T> {
    inner class I
    inner typealias IA = I // ERROR modifier 'inner' is not applicable to 'typealias'
    fun inside(x: IA) = x
}

fun f(x: O.IA) = x // ERROR one type argument expected for class O
fun g(x: O<Int>.I) = x
