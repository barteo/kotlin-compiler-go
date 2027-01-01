// The program's own inline getValue and setValue get a KProperty only if
// they read it, as kotlinc's: a delegated property whose operators don't
// has no place in $$delegatedProperties, and they get null. The
// operators are in another file, whose bodies are checked apart.
@file:Suppress("NOTHING_TO_INLINE")

import kotlin.reflect.KProperty

class Here(val v: Int) {
    inline operator fun getValue(t: Any?, p: KProperty<*>): Int = v
}

class C {
    val a by Plain(1)
    var b by Plain(2)
    val c by Named("x")
    val d by "s"
    val e by Here(5)
    val f by Passed()
}

val top by Plain(3)
val named by Named("n")

fun slots(c: String): Int? =
    Class.forName(c).declaredFields.firstOrNull { it.name == "\$\$delegatedProperties" }?.let {
        it.isAccessible = true
        (it.get(null) as Array<*>).size
    }

fun main() {
    val c = C()
    println(c.a + c.b + top + c.e)
    c.b = 7
    println(c.c + c.d + named + c.f)
    println(slots("C"))
    println(slots("MainKt"))
}
