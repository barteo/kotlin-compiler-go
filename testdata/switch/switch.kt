// The whens that kotlinc compiles to tableswitch and lookupswitch, and
// the enum ones it maps through $WhenMappings (see TestWhenSwitches).
package sw

enum class E { A, B, C, D }
enum class F { X, Y }

const val K1 = 5

fun ints(x: Int) = when (x) { 1 -> "a"; 2 -> "b"; 3 -> "c"; else -> "d" }
fun oneInt(x: Int) = when (x) { 1 -> "a"; else -> "d" }
fun sparse(x: Int) = when (x) { 1 -> "a"; 100 -> "b"; -7 -> "c"; else -> "d" }
fun negative(x: Int) = when (x) { -1 -> 0; -2 -> 1; Int.MIN_VALUE -> 2; else -> 3 }
fun several(x: Int) = when (x) { 1, 2 -> "a"; 3, 4, 5 -> "b"; else -> "c" }
fun repeated(x: Int) = when (x) { 1 -> "a"; 1 -> "b"; 2 -> "c"; 2, 3 -> "d"; else -> "e" }
fun consts(x: Int) = when (x) { K1 -> 1; K1 + 1 -> 2; 3 * 3 -> 3; else -> 4 }
fun noElse(x: Int) { when (x) { 1 -> println(1); 2 -> println(2) } }
fun chars(x: Char) = when (x) { 'a' -> 1; 'b', 'c' -> 2; else -> 3 }
fun longs(x: Long) = when (x) { 1L -> 1; 2L -> 2; else -> 3 }
fun bytes(x: Byte) = when (x) { 1.toByte() -> 1; 2.toByte() -> 2; else -> 3 }
fun nullableInt(x: Int?) = when (x) { 1 -> 1; 2 -> 2; else -> 3 }
fun withIn(x: Int) = when (x) { 1 -> 1; in 5..9 -> 2; 3 -> 3; else -> 4 }
fun withGuard(x: Int, b: Boolean) = when (x) { 1 if b -> 1; 2 -> 2; 3 -> 3; else -> 4 }
fun subjectless(x: Int) = when { x == 1 -> "a"; x == 2 -> "b"; else -> "c" }
fun subjectlessMixed(x: Int, y: Int) = when { x == 1 -> "a"; y == 2 -> "b"; else -> "c" }
fun named(x: Int) = when (val y = x + 1) { 1 -> y; 2 -> -y; else -> 0 }

fun strings(x: String) = when (x) { "a" -> 1; "b" -> 2; "c" -> 3; else -> 4 }
fun twoBuckets(x: String) = when (x) { "Aa" -> 1; "BB" -> 2; "c" -> 3; else -> 4 }
fun collisions(x: String) = when (x) { "Aa" -> 1; "BB" -> 2; "c" -> 3; "d" -> 4; else -> 5 }
fun nullableString(x: String?) = when (x) { "a" -> 1; "b" -> 2; null -> 5; "c" -> 3; else -> 4 }
fun literalSubject() = when ("x") { "x" -> 1; else -> 2 }
fun stringsSubjectless(s: String) = when { s == "a" -> 1; s == "b" -> 2; s == "c" -> 3; else -> 0 }

fun enums(x: E) = when (x) { E.A -> 1; E.C -> 2; else -> 3 }
fun nullableEnum(x: E?) = when (x) { E.B -> 1; null -> 2; E.A -> 3; else -> 4 }
fun nested(x: E, y: F) = when (x) { E.D -> when (y) { F.Y -> 1; F.X -> 2 }; else -> 3 }
fun oneEntry(x: E) = when (x) { E.A -> 1; else -> 3 }
fun exhaustive(x: E) = when (x) { E.A -> 1; E.B -> 2; E.C -> 3; E.D -> 4 }
fun enumGuard(x: E, b: Boolean) = when (x) { E.A if b -> 1; E.B -> 2; else -> 3 }
fun enumIs(x: E) = when (x) { is Comparable<*> -> 0; E.C -> 1; else -> 2 }
fun enumLocal(x: E, y: E) = when (x) { y -> 0; E.D -> 1; E.B -> 2; else -> 3 }
fun javaEnum(x: JEnum) = when (x) { JEnum.BLUE -> 1; JEnum.RED -> 2; else -> 3 }
fun imported(x: E) = with(x) { when (this) { E.B -> 1; E.D -> 2; else -> 0 } }
fun inLambda(x: E) = run { { when (x) { E.C -> 1; E.A -> 2; else -> 0 } } }()
inline fun inlineEnum(x: F) = when (x) { F.Y -> 1; F.X -> 2 }
fun callsInline(x: F) = inlineEnum(x)

val topProp = when (E.values()[0]) { E.D -> 1; E.C -> 2; else -> 0 }

class K(val e: E) {
    val prop = when (e) { E.B -> 1; E.A -> 2; else -> 0 }
    fun m(x: E) = when (x) { E.C -> 1; E.A -> 2; else -> 0 }
    fun local(x: E): Int {
        class L { fun g() = when (x) { E.A -> 1; E.B -> 2; else -> 0 } }
        return L().g()
    }
    fun anon(x: F) = object { fun g() = when (x) { F.Y -> 1; F.X -> 2 } }.g()
    companion object {
        fun c(x: E) = when (x) { E.D -> 1; E.B -> 2; else -> 0 }
    }
    inner class I { fun i(x: E) = when (x) { E.C -> 1; E.D -> 2; else -> 0 } }
}

object O { fun o(x: F) = when (x) { F.X -> "x"; F.Y -> "y" } }

interface Iface { fun d(x: E) = when (x) { E.B -> 1; E.C -> 2; else -> 0 } }

enum class G {
    P { override fun f(x: E) = when (x) { E.A -> 1; E.D -> 2; else -> 0 } },
    Q { override fun f(x: E) = 0 };
    abstract fun f(x: E): Int
    fun self() = when (this) { P -> 1; Q -> 2 }
}

suspend fun suspending(x: E): Int = when (x) { E.A -> 1; E.B -> 2; else -> 0 }
val suspendLambda: suspend (E) -> Int = { x -> suspending(x) + when (x) { E.B -> 1; E.C -> 2; else -> 0 } }
