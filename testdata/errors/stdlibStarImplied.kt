// Arguments that the star projection implies need no check: Map's V is
// out, Comparable's T in.
fun starImplied(x: Any) {
    x is Map<out Any?, Any?>
    x is Comparable<Nothing>
    x is Map<out Any?, String> // ERROR cannot check for instance of erased type: Map<out Any?, String>
    x is MutableList<Any?> // ERROR cannot check for instance of erased type: MutableList<Any?>
}

// An is check that can't be made is still a smart cast, as in K2.
fun erasedSmartCast(x: Any) {
    if (x is MutableList<String>) { // ERROR cannot check for instance of erased type
        val s: String = x[0]
        val l = x as List<Any>
    }
}
