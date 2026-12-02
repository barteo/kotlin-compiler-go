// The overloads that kotlinc 2.5 writes for the older versions of a
// function or constructor with @IntroducedAt parameters clash with
// declarations of their JVM signature.
class Clash(val value: Int, @IntroducedAt("1") val suffix: String = "K") { // ERROR same JVM signature (<init>(I)V)
    constructor(value: Int) : this(value, "K") // ERROR same JVM signature (<init>(I)V)
    fun f(a: Int, @IntroducedAt("1") b: String = "") {} // ERROR same JVM signature (f(I)V)
    fun f(a: Int) {} // ERROR same JVM signature (f(I)V)
}

fun g(a: Int, @IntroducedAt("1") b: String = "", @IntroducedAt("2") c: Long = 0) {} // ERROR same JVM signature (g(ILjava/lang/String;)V)
fun g(a: Int, b: String) {} // ERROR same JVM signature (g(ILjava/lang/String;)V)

// Wrappers aren't checked against a different-arity declaration.
class NoClash(val value: Int, @IntroducedAt("1") val suffix: String = "K") {
    constructor(value: Long) : this(value.toInt(), "K")
}

// A @JvmOverloads constructor's overloads clash with those of the
// versions, at the constructor, and with other constructors, at both.
@Suppress("CONFLICT_VERSION_AND_JVM_OVERLOADS_ANNOTATION")
class Both @JvmOverloads constructor(val x: Int, @IntroducedAt("1") val y: String = "y") // ERROR same JVM signature (<init>(I)V)

class Overloads(val x: Int) { // ERROR same JVM signature (<init>(I)V)
    @JvmOverloads constructor(x: Int, y: String = "y", z: Long = 2) : this(x) // ERROR same JVM signature (<init>(I)V)
}

class Outer {
    inner class Inner(val x: Int, @IntroducedAt("1") val y: String = "y") { // ERROR same JVM signature (<init>(LOuter;I)V)
        constructor(x: Int) : this(x, "") // ERROR same JVM signature (<init>(LOuter;I)V)
    }
}

enum class E(val x: Int, @IntroducedAt("1") val y: String = "y") { // ERROR same JVM signature (<init>(Ljava/lang/String;II)V)
    A(1);

    constructor(x: Int) : this(x, "") // ERROR same JVM signature (<init>(Ljava/lang/String;II)V)
}
