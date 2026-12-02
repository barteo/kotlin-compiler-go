// The version overloads of an inner class's constructors take the outer
// instance first, and those of an enum class's, which are private, the
// entry's name and ordinal, as kotlinc 2.5 writes them. Java reflection
// lists and calls them.
class Outer(val base: Int) {
    inner class Inner(val a: Int, @IntroducedAt("1") val b: String = "B", @IntroducedAt("2") val c: Long = 3L) {
        constructor(x: String, @IntroducedAt("1") y: Int = 7) : this(y, x)

        override fun toString() = "Inner($base, $a, $b, $c)"
    }
}

enum class E(val a: Int, @IntroducedAt("1") val b: String = "eb") {
    X(1), Y(2, "y"), Z("z");

    constructor(s: String, @IntroducedAt("1") n: Int = 5) : this(n, s)
}

fun describe(c: Class<*>) {
    val ks = c.declaredConstructors.filter { !it.isSynthetic }
        .sortedBy { it.parameterCount.toString() + it.parameterTypes.joinToString { t -> t.simpleName } }
    for (k in ks) {
        val d = k.getAnnotation(Deprecated::class.java)
        println("${c.simpleName}(${k.parameterTypes.joinToString { it.simpleName }}) private=${java.lang.reflect.Modifier.isPrivate(k.modifiers)} deprecated=${d?.level}")
    }
}

fun main() {
    describe(Outer.Inner::class.java)
    describe(E::class.java)
    val o = Outer(9)
    println(o.Inner(1))
    println(o.Inner("s"))
    println(E.entries.joinToString { "${it.name} ${it.a} ${it.b}" })
    val inner = Outer.Inner::class.java
    println(inner.getConstructor(Outer::class.java, Int::class.java, String::class.java).newInstance(o, 2, "x"))
    println(inner.getConstructor(Outer::class.java, Int::class.java).newInstance(o, 3))
    println(inner.getConstructor(Outer::class.java, String::class.java).newInstance(o, "t"))
}
