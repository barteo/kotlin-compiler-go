// kotlinc: -Xsam-conversions=class
// The classes of lambdas and references converted to Java and Kotlin fun
// interfaces have kotlinc's shape: a generic interface's method takes the
// instantiated types, and a bridge the erased ones; a reference's class is
// synthetic, and keeps its bound receiver in $tmp0.
package stdlibsamshapesclass

import java.util.function.Consumer
import java.util.function.IntUnaryOperator
import java.util.function.Predicate
import java.util.function.Supplier

fun interface GI<T> { fun run(x: T): T }
fun interface P<T> { fun test(x: T): Boolean }
fun interface U<T> { fun use(x: T) }
fun interface Two<A, B> { fun go(a: A, b: B): A }

class C(val k: Int) { fun m(x: Int) = x * k }
class Box(val s: String)
val top = "t"
class Pre(val p: String) { fun add(x: CharSequence) = p + x }

fun gs(x: String) = x + "!"
fun gi(x: Int) = x + 1
fun pr(x: String) = x.isEmpty()
fun us(x: String) { println("used $x") }

fun shape(o: Any): String {
    val k = o.javaClass
    val methods = k.declaredMethods.filter { it.name !in setOf("equals", "hashCode", "getFunctionDelegate", "toString") }.map {
        "${it.name}(${it.parameterTypes.joinToString { t -> t.simpleName }}):${it.returnType.simpleName}" +
            (if (it.isBridge) " bridge" else "")
    }.sorted()
    val fields = k.declaredFields.map { it.name }.sorted()
    return "synthetic=${k.isSynthetic} super=${k.superclass?.simpleName} ifs=${k.interfaces.map { it.simpleName }} $methods $fields"
}

fun main() {
    val c = C(3)
    val s = "q"
    val pre = Pre("p")
    val objs = listOf(
        "giStr" to GI<String> { it + "x" },
        "giInt" to GI<Int> { it * 2 },
        "giNull" to GI<String?> { it },
        "giList" to GI<List<String>> { it + "l" },
        "pStr" to P<String> { it.isEmpty() },
        "uStr" to U<String> { println("u $it") },
        "two" to Two<String, Int> { a, b -> a + b },
        "supplier" to Supplier<Int> { 1 },
        "comparator" to Comparator<String> { a, b -> a.length - b.length },
        "predicate" to Predicate<String> { it.isEmpty() },
        "consumer" to Consumer<String> { println("c $it") },
        "giRef" to GI<String>(::gs),
        "giIntRef" to GI<Int>(::gi),
        "pRef" to P<String>(::pr),
        "uRef" to U<String>(::us),
        "giBound" to GI<String>(pre::add),
        "opRef" to IntUnaryOperator(::gi),
        "opBound" to IntUnaryOperator(c::m),
        "fnCtor" to java.util.function.Function<String, Box>(::Box),
        "supBound" to Supplier<String>(s::uppercase),
        "predRef" to Predicate<String>(::pr),
        "consRef" to Consumer<String>(::us),
    )
    for ((name, o) in objs) println("$name: ${shape(o)}")
    @Suppress("UNCHECKED_CAST")
    run {
        println((objs[0].second as GI<Any?>).run("a"))
        println((objs[1].second as GI<Any?>).run(4))
        println((objs[3].second as GI<Any?>).run(listOf("k")))
        println((objs[4].second as P<Any?>).test(""))
        (objs[5].second as U<Any?>).use("v")
        println((objs[6].second as Two<Any?, Any?>).go("a", 1))
        println((objs[7].second as Supplier<Any?>).get())
        println((objs[8].second as Comparator<Any?>).compare("aa", "b"))
        println((objs[11].second as GI<Any?>).run("r"))
        println((objs[12].second as GI<Any?>).run(9))
        println((objs[15].second as GI<Any?>).run("b"))
        println((objs[15].second as GI<Any?>).run(StringBuilder("sb")))
        println((objs[16].second as IntUnaryOperator).applyAsInt(1))
        println((objs[17].second as IntUnaryOperator).applyAsInt(2))
        println((objs[18].second as java.util.function.Function<Any?, Box>).apply("box").s)
        println((objs[19].second as Supplier<Any?>).get())
        (objs[21].second as Consumer<Any?>).accept("w")
    }
    // A property's reference is a function value that a wrapper of the
    // interface holds, as kotlinc's.
    for (o in listOf(Supplier(pre::p), Supplier(::top))) println("${shape(o)} ${o.get()}")
    try {
        (objs[0].second as GI<Any?>).run(1)
    } catch (e: ClassCastException) {
        println("ClassCastException")
    }
}
