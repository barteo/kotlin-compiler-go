// A Kotlin override of a Java collection's mapped member is the one a
// call finds, not ambiguous with the member it overrides.
abstract class KC : IC {
    override fun contains(element: String) = false
}

fun test(kc: KC) {
    kc.contains("")
    kc.contains(1) // ERROR type mismatch
}
