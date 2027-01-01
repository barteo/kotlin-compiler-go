@file:Suppress("NOTHING_TO_INLINE")

import kotlin.reflect.KProperty

class Plain(var v: Int) {
    inline operator fun getValue(t: Any?, p: KProperty<*>): Int = v
    inline operator fun setValue(t: Any?, p: KProperty<*>, x: Int) {
        v = x
        println("set $x")
    }
}

class Named(val v: String) {
    inline operator fun getValue(t: Any?, p: KProperty<*>): String = v + p.name
}

inline operator fun String.getValue(t: Any?, p: KProperty<*>): String = this

fun nameOf(p: KProperty<*>) = p.name

class Passed {
    inline operator fun getValue(t: Any?, p: KProperty<*>): String = { nameOf(p) }()
}
