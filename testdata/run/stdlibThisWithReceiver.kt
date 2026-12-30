// Calls of this, a function with a receiver, with an explicit receiver:
// 1.this() in an extension of Int.() -> Int, as (this)(1).

fun (Int.() -> Int).p3() = 1.this()
fun (Int.(Int) -> Int).p4() = 2.this(3)
fun (Int.() -> Int).p5(): Int = with("s") { 4.this@p5() }
fun (Int.() -> Int).p6(x: Int?) = x?.this()
fun (Int.() -> Int).p7() = 1
    .this()
class C(val f: Int.() -> String) {
    operator fun invoke(): String = "C"
}
fun main() {
    println({ i: Int -> i + 1 }.p3())
    println({ i: Int, j: Int -> i * j }.p4())
    println({ i: Int -> i * 10 }.p5())
    println({ i: Int -> i + 5 }.p6(null))
    println({ i: Int -> i + 5 }.p6(1))
    println({ i: Int -> i + 7 }.p7())
}
