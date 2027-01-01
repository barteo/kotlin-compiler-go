// Lambdas that LambdaMetafactory can't create, which are objects of
// classes of their own: of Nothing, null, value classes over references,
// and interfaces whose methods declare value classes. Their bridges box
// and unbox the values, and they print as their classes' objects do.

@JvmInline value class Name(val s: String)
@JvmInline value class Meters(val m: Int)
@JvmInline value class AnyBox(val a: Any)

fun interface NameOp { fun op(n: Name): Name }
fun interface GenOp<T> { fun op(t: T): T }
fun interface MOp { fun op(m: Meters): Meters }

fun fail(msg: String): () -> Nothing = { throw IllegalStateException(msg) }
fun nothing(): (Nothing?) -> Int = { if (it == null) 7 else 8 }
fun nullRet(): () -> Nothing? = { null }
fun nameLength(): (Name) -> Int = { it.s.length }
fun toName(): (String) -> Name = { Name(it + "!") }
fun maybeName(): (Name?) -> String = { it?.s ?: "none" }
fun ext(): Name.(Int) -> String = { n -> s.repeat(n) }
fun nameToMeters(k: Int): (Name) -> Meters = { Meters(it.s.length * k) }

fun anyBox(): () -> AnyBox = { AnyBox("any") }
fun unAnyBox(): (AnyBox) -> Any = { it.a }

fun <T, R> apply(f: (T) -> R, t: T): R = f(t)

fun main() {
    try {
        fail("boom")()
    } catch (e: IllegalStateException) {
        println("caught ${e.message}")
    }
    println(nothing()(null))
    println(nullRet()())
    println(nameLength()(Name("four")))
    println(toName()("hi"))
    println(maybeName()(Name("x")) + " " + maybeName()(null))
    println(Name("ab").(ext())(3))
    println(nameToMeters(2)(Name("abc")))
    println(apply(nameLength(), Name("generic")))
    println(apply(toName(), "g").s)
    println(anyBox()().a.toString() + " " + unAnyBox()(AnyBox(3)))
    println(apply(unAnyBox(), AnyBox("generic any")))
    println(GenOp<AnyBox> { AnyBox(it.a.toString() + "?") }.op(AnyBox("op")).a)
    println(NameOp { Name(it.s.uppercase()) }.op(Name("up")))
    println(GenOp<Name> { Name(it.s + it.s) }.op(Name("dd")))
    println(MOp { Meters(it.m + 1) }.op(Meters(41)))
    val supplier = java.util.function.Supplier { Name("supplied") }
    println(supplier.get())
    val f: java.util.function.Function<Name, Int> = java.util.function.Function { it.s.length }
    println(f.apply(Name("java")))
    val any: Any = nameLength()
    println(any is Function1<*, *>)
    println(any.toString().substringBefore('@'))
    println(fail("x").javaClass.name + " " + NameOp { it }.javaClass.name)
    @Suppress("UNCHECKED_CAST")
    println((any as (Any?) -> Any?)(Name("erased")))
}
