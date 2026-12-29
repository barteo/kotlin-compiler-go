// A call on an intersection, or on a type parameter with several bounds,
// calls the most specific of its components' members that take the
// arguments, as K2 does, whichever component x is cast to first.
interface A { fun f(x: Any): String = "A" }
interface B { fun f(x: String): String = "B" }
interface G<T : CharSequence> { fun f(x: T): String = "G" }
interface Same1 { fun g(x: String): String = "S1" }
interface Same2 { fun g(x: String): String = "S2" }
class C : A, B
class D : A, G<String>
class E : A, B
class S : Same1, Same2 { override fun g(x: String) = "S" }

fun ab(x: Any) = if (x is B && x is A) x.f("") else "-"
fun ba(x: Any) = if (x is A && x is B) x.f("") else "-"
fun anyArg(x: Any) = if (x is B && x is A) x.f(1) else "-"
fun <T> bounded(x: T): String where T : A, T : G<String> = x.f("")
fun same(x: Any) = if (x is Same1 && x is Same2) x.g("") else "-"

fun main() {
    println(ab(C()))
    println(ba(C()))
    println(anyArg(C()))
    println(bounded(D()))
    println(same(S()))
}
