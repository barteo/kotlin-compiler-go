package lambdaclasses

// Lambdas that LambdaMetafactory can't create, which kotlinc compiles to
// classes of their own that implement the interface directly: those whose
// interface method, as the expected type instantiates it, takes or
// returns Nothing or Nothing?, or a value class over a non-null reference,
// and those converted to an interface whose method declares a value
// class. The class's method takes the lambda's own types, Void for
// Nothing and the underlying types of value classes, under a mangled
// name, and a bridge with the interface method's erased types calls it.

@JvmInline value class Name(val s: String)
@JvmInline value class Meters(val m: Int)
@JvmInline value class NMeters(val m: Int?)
@JvmInline value class Box<T>(val t: T)
@JvmInline value class AnyBox(val a: Any)

fun interface NameOp { fun op(n: Name): Name }
fun interface RetName { fun op(s: String): Name }
fun interface TakeName { fun op(n: Name): Int }
fun interface MOp { fun op(n: Meters): Meters }
fun interface GenOp<T> { fun op(t: T): T }
fun interface G2<A, B> { fun op(a: A): B }
fun interface NothingOp { fun op(): Nothing }

fun nothingRet(): () -> Nothing = { throw Exception() }
fun nothingParam(): (Nothing?) -> Int = { 1 }
fun nothingOnly(): (Nothing) -> Int = { 1 }
fun nullRet(): () -> Nothing? = { null }
fun intToNull(): (Int) -> Nothing? = { null }
fun unitToNothing(): (Unit) -> Nothing = { throw Exception() }
fun capNothing(k: Int): () -> Nothing = { throw Exception("$k") }
fun nameParam(): (Name) -> Int = { it.s.length }
fun nameRet(): (String) -> Name = { Name(it) }
fun maybeName(): (Name?) -> Int = { it?.s?.length ?: 0 }
fun maybeNameRet(): () -> Name? = { null }
fun nameExt(): Name.() -> Int = { s.length }
fun nameAndInt(): (Name, Int) -> Int = { _, i -> i }
fun nameToMeters(): (Name) -> Meters = { Meters(it.s.length) }
fun nMetersToName(): (NMeters) -> Name = { Name("") }
fun intAndName(): (Int, Name?) -> Unit = { _, _ -> }
fun capName(n: Name): () -> Name = { n }

// LambdaMetafactory creates these: a value class over a primitive or a
// nullable type, or in a type argument, and Nothing? captured.
fun names(): (List<Name>) -> Int = { it.size }
fun boxed(): (Box<String>) -> Int = { 1 }
fun anyRet(): () -> AnyBox = { AnyBox(1) }
fun anyParam(): (AnyBox) -> Any = { it.a }
fun anyOp(): GenOp<AnyBox> = GenOp { it }
fun nMeters(): (NMeters) -> Int = { 1 }
fun maybeMeters(): (Meters?) -> Int = { 1 }
fun metersRet(): () -> Meters = { Meters(1) }
fun runnable(): Runnable = Runnable { throw Exception() }
fun unitThrows(): (String) -> Unit = { throw Exception() }
fun capNull(x: Nothing?): () -> Int = { if (x == null) 1 else 2 }

fun nameOp(): NameOp = NameOp { Name(it.s + "!") }
fun retName(): RetName = RetName { Name(it) }
fun takeName(): TakeName = TakeName { it.s.length }
fun mOp(): MOp = MOp { it }
fun nothingOp(): NothingOp = NothingOp { throw Exception() }
fun genName(): GenOp<Name> = GenOp { it }
fun g2Nothing(): G2<Int, Nothing> = G2 { throw Exception() }
fun supplyNothing(): java.util.function.Supplier<Nothing> = java.util.function.Supplier { throw Exception() }
fun supplyName(): java.util.function.Supplier<Name> = java.util.function.Supplier { Name("") }
fun applyName(): java.util.function.Function<Name, Int> = java.util.function.Function { it.s.length }

class Holder(val k: Int) {
    fun fail(): () -> Nothing = { throw Exception("$k") }
    fun name(): (Name) -> String = { it.s + k }
}
