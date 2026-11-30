// An extension property imported from an object, read with another
// receiver, is UNRESOLVED_REFERENCE_WRONG_RECEIVER, as K2 reports.

import Obj.ext

object Obj {
    val String.ext: String get() = this
}

fun test() {
    val r = Obj::ext // ERROR unresolved reference: ext, which needs a receiver of type String
    val s = "a".ext
}
