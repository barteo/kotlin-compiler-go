// Java's mutability annotations make a Java collection type, which is
// both the mutable collection and the read-only one, the read-only one,
// @Unmodifiable List<String> a List<String>, or the mutable one: at their
// default report level, strict, errors.
fun use(j: J, b: B<*>) {
    J.unmodifiable().add("") // ERROR unresolved reference
    J.unmodifiable().size
    for (x in J.unmodifiable()) {}
    takeMutable(J.unmodifiable()) // ERROR type mismatch
    takeReadOnly(J.unmodifiable())
    takeMutable(J.view()) // ERROR type mismatch
    J.readOnlyMap().put("", "") // ERROR unresolved reference
    j.kotlinReadOnly().add("") // ERROR unresolved reference
    j.field.add("") // ERROR unresolved reference
    J.consume { it.add("") } // ERROR unresolved reference
    b.t.add("") // ERROR unresolved reference
    b.kotlinReadOnly().add("") // ERROR unresolved reference
    J.mutable().add("")
    takeMutable(J.mutable())
    J.takeMutable(mutableListOf())
    J.takeMutable(listOf()) // ERROR type mismatch
    j.plain().add("")
    takeMutable(j.plain())
    takeReadOnly(j.plain())
}

fun takeMutable(l: MutableList<String>) {}
fun takeReadOnly(l: List<String>) {}

abstract class K : J() {
    override fun plain(): List<String> = listOf()
}
