// A Java method without nullability annotations has the nullability its
// result has in a method it overrides, as K2 reads it: B's name() isn't
// null-safe, as A's @Nullable name() isn't, nor C's, which overrides B's.
// A Java List annotated nullable is (Mutable)List<String>?, which is
// still both the mutable list and the read-only one.

fun results(b: B, c: C) {
    b.name().length // ERROR only safe
    c.name().length // ERROR only safe
    b.get().length // ERROR only safe
    b.id().length
    val s: String = b.id()
    b.list().size // ERROR only safe
    val l: List<String>? = b.list()
    val m: MutableList<String>? = b.list()
}

class K : B() {
    override fun list(): MutableList<String>? = mutableListOf()
}

class L : A<String>() {
    override fun list(): List<String> = listOf()
}
