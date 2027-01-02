// kotlinc: -Xsam-conversions=class
// With -Xsam-conversions=class, the class of a reference to a function
// the compiler builds in takes the function's own parameter types, as
// kotlinc's: String's plus(Any?) converted to F's f(String) is an
// f(Object), which a bridge with the interface's descriptor calls.

fun interface F { fun f(a: String): String }
fun interface G { fun g(a: Int): Int }
fun interface P { fun p(a: String): Boolean }

fun use(f: F) = f.f("x")
fun useG(g: G) = g.g(2)
fun useP(p: P) = p.p("a")

fun methods(o: Any) = o.javaClass.declaredMethods
    .filter { it.name.length == 1 }
    .map { m -> (if (m.isBridge) "bridge " else "") + m.name + "(" + m.parameterTypes.joinToString { it.simpleName } + "): " + m.returnType.simpleName }
    .sorted()

fun main() {
    val s = "a"
    val f = F(s::plus)
    println(use(s::plus) + " " + f.f("y"))
    println(methods(f))
    val n = 3
    println(useG(n::times))
    println(methods(G(n::times)))
    println(useP(s::equals))
    println(methods(P(s::equals)))
    println(use(String::uppercase))
    println(methods(F(String::uppercase)))
}
