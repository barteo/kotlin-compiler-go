package p

import p.Color.Companion.EXT
import p.Holder.OTHER

class Color(val name: String) {
    companion object {
        val Color.Companion.EXT: Color get() = Color("ext")
    }
}

object Holder {
    val Color.Companion.OTHER: Color get() = Color("other")
}

// An extension property declared in an object takes the object as its
// dispatch receiver; its extension receiver is still needed.
val a = EXT // ERROR unresolved reference: EXT
val b = OTHER // ERROR unresolved reference: OTHER
fun Color.Companion.c() = EXT
fun Color.Companion.d() = OTHER
val e = Color.EXT
