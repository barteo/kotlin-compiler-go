inline value class C(val a: A)

value inline class D(val b: B)

fun takeC(c: C): Int = takeA(c.a)
fun takeD(d: D): String = takeB(d.b)

fun main() {
    val c = C(A(1))
    println(takeC(c))
    println((c as Any) == C(A(1)))
    println(c)
    println(takeD(D(B("O"))) + D(B("K")).b.s)
    println(W(2L).x + 1)
    for (k in listOf(A::class.java, B::class.java, W::class.java, C::class.java, D::class.java)) {
        println(k.simpleName + " " + k.isAnnotationPresent(JvmInline::class.java))
    }
    val boxed: Any = A(3)
    println(boxed is A)
}
