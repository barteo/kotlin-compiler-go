// kotlinc: -Xnullability-annotations=@org.jetbrains.annotations.Unmodifiable:warn,@org.jetbrains.annotations.Mutable:warn
// At report level warn, Java's mutability annotations leave a Java
// collection type both the mutable collection and the read-only one, and
// only warn where it is used as the mutable one.
fun use(j: J, b: B) {
    takeMutable(J.foo()) // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.foo().add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.foo() += "" // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.foo().size
    J.foo().iterator()
    J.foo().toString()
    for (x in J.foo()) {}
    takeReadOnly(J.foo())
    j.field.add("") // WARNING RECEIVER_MUTABILITY_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    val list: MutableList<String> = b.inherited() // WARNING TYPE_MISMATCH_BASED_ON_JAVA_ANNOTATIONS
    J.foo().asReversed().add("")
}

fun takeMutable(l: MutableList<String>) {}
fun takeReadOnly(l: List<String>) {}

abstract class K : J() {
    abstract override fun mutable(): List<String> // WARNING WRONG_TYPE_FOR_JAVA_OVERRIDE
}
