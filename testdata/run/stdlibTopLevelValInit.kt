// A top-level val declared without a value can be assigned by an
// initializer after it, in a lambda run in place, as in kotlinc.
val g: Int
var v: String
val h = 1.also { g = 2 }
val q = run { v = "a"; g + 1 }

fun main() {
    println("$g $h $v $q")
    v = "b"
    println(v)
}
