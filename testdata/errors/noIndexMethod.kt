// An index of a value whose type has no get or set operator, as
// kotlinc's NO_GET_METHOD and NO_SET_METHOD.
class X

class G {
    operator fun get(i: Int) = i
}

fun test(x: X, g: G) {
    x[0] // ERROR no get method providing array access
    x[0] = 1 // ERROR no set method providing array access
    x[0] += 1 // ERROR no get method providing array access
    g[0] = 1 // ERROR no set method providing array access
}
