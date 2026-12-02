// A function or constructor with @IntroducedAt parameters keeps an
// overload for each older version, for Java callers, deprecated at level
// ERROR and left out of the metadata; a final override whose parameters
// inherit their default values has them too (Kotlin 2.5). Java reflection
// lists and calls them.
import java.lang.reflect.Modifier

class Q {
    fun x(a: Int, @IntroducedAt("1") b: String = "b", @IntroducedAt("2") c: Long = 2L, d: () -> String = { "d" }): String = "$a$b$c${d()}"
}

fun top(a: Int = 5, @IntroducedAt("1.1") b: Int = a + 1): Int = a + b

class K(val p: Int, @IntroducedAt("1") val q: Int = 7) {
    constructor(s: String, @IntroducedAt("1") t: Int = 1) : this(s.length, t)
}

open class B {
    open fun r(a: String = "O", b: String = "K"): String = a + b
}

class F : B() {
    override fun r(a: String, @IntroducedAt("1") b: String): String = "F" + a + b
}

class Equivalent {
    fun e(@IntroducedAt("1") a: Int = 1, @IntroducedAt("1.0") b: Int = 2, @IntroducedAt("1.1") c: Int = 3) = a + b + c
}

// The initial version's overload is the constructor without parameters
// that a class whose parameters all have default values has.
class AllOptional(@IntroducedAt("1") val a: Int = 4)

// @JvmOverloads only adds the overloads that the versions' aren't.
class Both {
    @Suppress("CONFLICT_VERSION_AND_JVM_OVERLOADS_ANNOTATION")
    @JvmOverloads
    fun j(a: Int = 1, @IntroducedAt("1") b: Int = 2, @IntroducedAt("2") c: Int = 3): Int = a * 100 + b * 10 + c
}

fun describe(c: Class<*>, name: String) {
    val ms = c.declaredMethods.filter { it.name == name && !it.isSynthetic }.sortedBy { it.parameterCount }
    for (m in ms) {
        val d = m.getAnnotation(Deprecated::class.java)
        val ps = m.parameterTypes.joinToString { it.simpleName }
        println("$name($ps) final=${Modifier.isFinal(m.modifiers)} deprecated=${d?.level} ${d?.message ?: ""}")
    }
}

fun main() {
    describe(Q::class.java, "x")
    describe(Class.forName("StdlibVersionOverloadWrappersKt"), "top")
    describe(F::class.java, "r")
    describe(Equivalent::class.java, "e")
    describe(Both::class.java, "j")
    for (k in AllOptional::class.java.declaredConstructors.filter { !it.isSynthetic }.sortedBy { it.parameterCount }) {
        println("AllOptional(${k.parameterTypes.joinToString { it.simpleName }}) deprecated=${k.getAnnotation(Deprecated::class.java)?.level}")
    }
    for (k in K::class.java.declaredConstructors.filter { !it.isSynthetic }.sortedBy { it.parameterCount.toString() + it.parameterTypes.joinToString { t -> t.simpleName } }) {
        val d = k.getAnnotation(Deprecated::class.java)
        println("K(${k.parameterTypes.joinToString { it.simpleName }}) deprecated=${d?.level}")
    }

    val q = Q()
    println(Q::class.java.getMethod("x", Int::class.java, String::class.java, Function0::class.java).invoke(q, 1, "B", { "D" }))
    println(Q::class.java.getMethod("x", Int::class.java, Function0::class.java).invoke(q, 1, { "D" }))
    println(Class.forName("StdlibVersionOverloadWrappersKt").getMethod("top", Int::class.java).invoke(null, 3))
    println(F::class.java.getMethod("r", String::class.java).invoke(F(), "O"))
    val k1 = K::class.java.getConstructor(Int::class.java).newInstance(3)
    println("${k1.p} ${k1.q}")
    val k2 = K::class.java.getConstructor(String::class.java).newInstance("abc")
    println("${k2.p} ${k2.q}")
    println(AllOptional::class.java.getConstructor().newInstance().a)
    println(Both::class.java.getMethod("j").invoke(Both()))
    println(Both::class.java.getMethod("j", Int::class.java).invoke(Both(), 5))
}
